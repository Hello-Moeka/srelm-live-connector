import { Container, Graphics, Sprite, Texture } from 'pixi.js';

export type DirectionKey = 'up' | 'down' | 'left' | 'right';

export interface DirectionIcons {
  up: { filled: Texture; outline: Texture };
  down: { filled: Texture; outline: Texture };
  left: { filled: Texture; outline: Texture };
  right: { filled: Texture; outline: Texture };
}

const BAG_SPRITE_SIZE = 256;
const BAG_SCALE = 0.5;
const MARGIN_BOTTOM = 0;
const MARGIN_SIDE = 24;
const GRAVITY = 1500;
const LAUNCH_VX_MIN = 300;
const LAUNCH_VX_MAX = 600;
const LAUNCH_VY_MIN = -700;
const LAUNCH_VY_MAX = -500;
const BOUNCE_Y = 0.15;
const BOUNCE_X = 0.05;
const FRICTION_X = 0.5;
const STOP_VY = 30;
const STOP_VX = 30;
const FLING_WINDOW_MS = 200;
const MAX_FLING_SPEED = 2200;
const SEQ_ICON_SCALE = 1;
const SEQ_SPACING = 68;
const SEQ_OFFSET_Y = -100;
const SEQ_PAD = 8;
const SEQ_RADIUS = 16;
const SEQ_ACTIVE_COLOR = 0xffd24a;
const SEQ_FLASH_COLOR = 0xb23c3b;
const SEQ_FLASH_MS = 220;
const SEQ_PULSE_AMP = 0.04;
const SEQ_PULSE_MS = 280;
const DEGRADE_COLOR = 0xffd24a;
const DEGRADE_BASE_ALPHA = 0.38;
const DEGRADE_WARN_RATIO = 0.75;
const DEGRADE_WARN_AMP = 0.22;
const DEGRADE_WARN_MS = 220;

const DIRECTIONS: DirectionKey[] = ['up', 'down', 'left', 'right'];

export function computeSeqBoxGeometry(seqLen: number) {
  const len = Math.max(1, Math.min(6, seqLen));
  const halfIcon = 32 * SEQ_ICON_SCALE;
  return {
    offsetY: SEQ_OFFSET_Y,
    halfW: ((len - 1) / 2) * SEQ_SPACING + halfIcon + SEQ_PAD,
    halfH: halfIcon + SEQ_PAD,
  };
}

function randRange(min: number, max: number): number {
  return min + Math.random() * (max - min);
}

function clamp(v: number, min: number, max: number): number {
  return v < min ? min : v > max ? max : v;
}

export class ThrownBag extends Container {
  private sprite: Sprite;
  private vx = 0;
  private vy = 0;
  private state: 'flying' | 'settled' | 'dragging' = 'flying';
  private _leafCount: number;
  private dragOffsetX = 0;
  private dragOffsetY = 0;
  private flingHistory: Array<{ x: number; y: number; t: number }> = [];
  private icons: DirectionIcons;
  private seqLength: number;
  private sequence: DirectionKey[] = [];
  private progress = 0;
  private solved = false;
  private active = false;
  private resetFlashRemain = 0;
  private degrading = false;
  private degradeTotal = 0;
  private degradeRemain = 0;

  private seqLayer: Container;
  private seqBg: Graphics;
  private seqBar: Sprite;
  private seqBarMask: Graphics;
  private seqHalfW = 0;
  private seqHalfH = 0;
  private seqSprites: Sprite[] = [];

  constructor(tiedTex: Texture, icons: DirectionIcons, leafCount = 0, seqLen = 6) {
    super();
    this._leafCount = leafCount;
    this.icons = icons;
    this.seqLength = Math.max(1, Math.min(6, seqLen));

    this.sprite = new Sprite(tiedTex);
    this.sprite.anchor.set(0.5);
    this.sprite.scale.set(BAG_SCALE);
    this.addChild(this.sprite);

    for (let i = 0; i < this.seqLength; i++) {
      this.sequence.push(DIRECTIONS[Math.floor(Math.random() * DIRECTIONS.length)]);
    }

    this.seqLayer = new Container();
    this.seqBg = new Graphics();
    this.seqBarMask = new Graphics();
    this.seqBar = new Sprite(Texture.WHITE);
    this.seqBar.anchor.set(0, 0.5);
    this.seqBar.tint = DEGRADE_COLOR;
    this.seqBar.visible = false;
    this.seqBar.mask = this.seqBarMask;
    this.seqLayer.addChild(this.seqBg, this.seqBar, this.seqBarMask);

    for (let i = 0; i < this.seqLength; i++) {
      const s = new Sprite();
      s.anchor.set(0.5);
      s.scale.set(SEQ_ICON_SCALE);
      s.position.set(this.seqIconX(i), 0);
      this.seqSprites.push(s);
      this.seqLayer.addChild(s);
    }

    this.seqLayer.position.set(0, SEQ_OFFSET_Y);
    this.seqLayer.visible = false;
    this.addChild(this.seqLayer);
    this.updateSeqDisplay();
    this.eventMode = 'none';
  }

  get leafCount(): number {
    return this._leafCount;
  }

  static randomLaunchVelocity(): { vx: number; vy: number } {
    return {
      vx: randRange(LAUNCH_VX_MIN, LAUNCH_VX_MAX),
      vy: randRange(LAUNCH_VY_MIN, LAUNCH_VY_MAX),
    };
  }

  launch(x: number, y: number, vx: number, vy: number): void {
    this.position.set(x, y);
    this.vx = vx;
    this.vy = vy;
    this.state = 'flying';
  }

  placeSettled(x: number, y: number, screen: { width: number; height: number }): void {
    const bounds = this.calcBounds(screen);
    this.position.set(clamp(x, bounds.minX, bounds.maxX), clamp(bounds.maxY, bounds.minY, bounds.maxY));
    void y;
    this.vx = 0;
    this.vy = 0;
    this.state = 'settled';
  }

  update(dtMs: number, screen: { width: number; height: number }): 'expired' | null {
    if (this.state === 'flying') {
      const dtSec = dtMs / 1000;
      this.vy += GRAVITY * dtSec;
      this.x += this.vx * dtSec;
      this.y += this.vy * dtSec;

      const bounds = this.calcBounds(screen);
      if (this.x < bounds.minX) {
        this.x = bounds.minX;
        if (this.vx < 0) this.vx = -this.vx * BOUNCE_X;
      } else if (this.x > bounds.maxX) {
        this.x = bounds.maxX;
        if (this.vx > 0) this.vx = -this.vx * BOUNCE_X;
      }
      if (Math.abs(this.vx) < STOP_VX) this.vx = 0;

      if (this.y >= bounds.maxY) {
        this.y = bounds.maxY;
        this.vy = -this.vy * BOUNCE_Y;
        if (Math.abs(this.vy) < STOP_VY) this.vy = 0;
        this.vx *= FRICTION_X;
        if (Math.abs(this.vx) < STOP_VX) this.vx = 0;
        if (this.vy === 0 && this.vx === 0) {
          this.state = 'settled';
        }
      }
    }

    this.seqLayer.visible = (this.active || this.degrading) && !this.solved;
    if (this.degrading && !this.solved) {
      this.degradeRemain -= dtMs;
      if (this.degradeRemain <= 0) {
        this.degradeRemain = 0;
        this.degrading = false;
        this.solved = true;
        this.seqLayer.visible = false;
        this.updateSeqBar();
        return 'expired';
      }
      this.updateSeqBar();
    }

    if (this.resetFlashRemain > 0) {
      this.resetFlashRemain -= dtMs;
      this.updateSeqBg();
    }

    if (this.active && this.seqLayer.visible) {
      const cur = this.seqSprites[this.progress];
      if (cur) {
        const pulse = 1 + SEQ_PULSE_AMP * Math.sin((performance.now() / SEQ_PULSE_MS) * Math.PI * 2);
        cur.scale.set(SEQ_ICON_SCALE * pulse);
      }
    }

    return null;
  }

  setDegrading(enabled: boolean, totalSeconds: number): void {
    const active = enabled && totalSeconds > 0 && !this.solved;
    if (active && !this.degrading) {
      this.degradeTotal = totalSeconds * 1000;
      this.degradeRemain = totalSeconds * 1000;
    } else if (!active && this.degrading) {
      this.degradeTotal = 0;
      this.degradeRemain = 0;
    }
    if (this.degrading !== active) {
      this.degrading = active;
      this.seqLayer.visible = (this.active || this.degrading) && !this.solved;
      this.updateSeqBar();
    }
  }

  isDegrading(): boolean {
    return this.degrading;
  }

  isSettled(): boolean {
    return this.state === 'settled';
  }

  isSolved(): boolean {
    return this.solved;
  }

  setActive(active: boolean): void {
    if (this.active === active) return;
    this.active = active;
    this.seqLayer.visible = (this.active || this.degrading) && !this.solved;
    this.updateSeqBg();
  }

  press(dir: DirectionKey): 'advance' | 'complete' | 'reset' {
    if (this.solved) return 'reset';
    if (dir === this.sequence[this.progress]) {
      this.progress++;
      if (this.progress >= this.seqLength) {
        this.solved = true;
        this.degrading = false;
        this.degradeTotal = 0;
        this.degradeRemain = 0;
        this.seqLayer.visible = false;
        this.updateSeqDisplay();
        return 'complete';
      }
      this.updateSeqDisplay();
      return 'advance';
    }
    this.progress = 0;
    this.resetFlashRemain = SEQ_FLASH_MS;
    this.updateSeqDisplay();
    return 'reset';
  }

  startDrag(gx: number, gy: number): void {
    this.state = 'dragging';
    this.vx = 0;
    this.vy = 0;
    this.dragOffsetX = this.x - gx;
    this.dragOffsetY = this.y - gy;
    this.flingHistory.length = 0;
    this.flingHistory.push({ x: gx, y: gy, t: performance.now() });
  }

  moveTo(gx: number, gy: number, screen: { width: number; height: number }): void {
    if (this.state !== 'dragging') return;
    const b = this.calcBounds(screen);
    this.x = clamp(gx + this.dragOffsetX, b.minX, b.maxX);
    this.y = clamp(gy + this.dragOffsetY, b.minY, b.maxY);
    const now = performance.now();
    this.flingHistory.push({ x: gx, y: gy, t: now });
    const cutoff = now - FLING_WINDOW_MS;
    while (this.flingHistory.length > 1 && this.flingHistory[0].t < cutoff) {
      this.flingHistory.shift();
    }
  }

  endDrag(): void {
    let vx = 0;
    let vy = 0;
    const cutoff = performance.now() - FLING_WINDOW_MS;
    while (this.flingHistory.length > 1 && this.flingHistory[0].t < cutoff) {
      this.flingHistory.shift();
    }
    const first = this.flingHistory[0];
    const last = this.flingHistory[this.flingHistory.length - 1];
    if (first && last && last.t > first.t) {
      const dt = (last.t - first.t) / 1000;
      vx = (last.x - first.x) / dt;
      vy = (last.y - first.y) / dt;
      const spd = Math.hypot(vx, vy);
      if (spd > MAX_FLING_SPEED) {
        const s = MAX_FLING_SPEED / spd;
        vx *= s;
        vy *= s;
      }
    }
    this.vx = vx;
    this.vy = vy;
    this.state = 'flying';
    this.flingHistory.length = 0;
  }

  containsPoint(gx: number, gy: number): boolean {
    const local = this.toLocal({ x: gx, y: gy });
    const half = (BAG_SPRITE_SIZE * BAG_SCALE) / 2;
    return Math.abs(local.x) <= half && Math.abs(local.y) <= half;
  }

  private seqIconX(idx: number): number {
    return (idx - (this.seqLength - 1) / 2) * SEQ_SPACING;
  }

  private updateSeqDisplay(): void {
    for (let i = 0; i < this.seqLength; i++) {
      const sp = this.seqSprites[i];
      const iconSet = this.icons[this.sequence[i]];
      if (i < this.progress) {
        sp.texture = iconSet.filled;
        sp.tint = 0xffffff;
        sp.alpha = 1;
      } else if (i === this.progress) {
        sp.texture = iconSet.filled;
        sp.tint = SEQ_ACTIVE_COLOR;
        sp.alpha = 1;
      } else {
        sp.texture = iconSet.outline;
        sp.tint = 0xffffff;
        sp.alpha = 0.75;
      }
      sp.scale.set(SEQ_ICON_SCALE);
    }
    this.updateSeqBg();
  }

  private updateSeqBg(): void {
    const hw = ((this.seqLength - 1) / 2) * SEQ_SPACING + 32 * SEQ_ICON_SCALE + SEQ_PAD;
    const hh = 32 * SEQ_ICON_SCALE + SEQ_PAD;
    this.seqHalfW = hw;
    this.seqHalfH = hh;
    const flashing = this.resetFlashRemain > 0;
    this.seqBg.clear();
    this.seqBg
      .roundRect(-hw, -hh, hw * 2, hh * 2, SEQ_RADIUS)
      .fill({ color: flashing ? SEQ_FLASH_COLOR : 0, alpha: this.active ? 0.5 : 0.28 });
    this.seqBarMask.clear();
    this.seqBarMask.roundRect(-hw, -hh, hw * 2, hh * 2, SEQ_RADIUS).fill(0xffffff);
    this.seqBar.position.set(-hw, 0);
    this.seqBar.height = hh * 2;
    this.updateSeqBar();
  }

  private updateSeqBar(): void {
    if (!this.degrading || this.solved || this.degradeTotal <= 0) {
      this.seqBar.visible = false;
      return;
    }
    const ratio = clamp(1 - this.degradeRemain / this.degradeTotal, 0, 1);
    const w = this.seqHalfW * 2 * ratio;
    if (w <= 0.5) {
      this.seqBar.visible = false;
      return;
    }
    const pulse =
      ratio > DEGRADE_WARN_RATIO
        ? DEGRADE_WARN_AMP * (0.5 + 0.5 * Math.sin((performance.now() / DEGRADE_WARN_MS) * Math.PI * 2))
        : 0;
    this.seqBar.visible = true;
    this.seqBar.width = w;
    this.seqBar.alpha = DEGRADE_BASE_ALPHA + pulse;
  }

  private calcBounds(screen: { width: number; height: number }) {
    const half = (BAG_SPRITE_SIZE * BAG_SCALE) / 2;
    return {
      minX: MARGIN_SIDE + half,
      maxX: screen.width - MARGIN_SIDE - half,
      minY: MARGIN_SIDE + half,
      maxY: screen.height - MARGIN_BOTTOM - half,
    };
  }
}
