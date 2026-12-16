import { Container, Graphics, Rectangle, Sprite, Text, Texture } from 'pixi.js';

const FRAME_SIZE = 256;
const BAG_SCALE = 0.5;
const MARGIN_LEFT = 24;
const MARGIN_BOTTOM = 64;
const COUNT_GAP = 8;
const PULSE_MS = 280;
const FULL_PULSE_MS = 600;
const PULSE_SCALE = 0.08;
const FULL_PULSE_SCALE = 0.6;
const PULSE_ROT = 0.08;
const SHAKE_MS = 400;
const SHAKE_AMP = 12;
const SHAKE_CYCLES = 2;
const CONSUME_MS = 200;
const AUTOPACK_CONSUME_MS = 100;
const HINT_ICON_SCALE = 36 / 64;
const HINT_X = 60;
const HINT_Y = -38;
const HINT_HALF = 23;
const HINT_RADIUS = 12;
const HINT_BG_ALPHA = 0.5;
const HINT_POP_MS = 260;
const HINT_POP_SCALE = 0.35;

function easeOutCubic(t: number): number {
  return 1 - (1 - t) ** 3;
}

function randRange(min: number, max: number): number {
  return min + Math.random() * (max - min);
}

export class LeafBag extends Container {
  private capacity: number;
  private emptySprite: Sprite;
  private fullSprite: Sprite;
  private progressMask: Graphics;
  private capacityText: Text;
  private countText: Text;
  private tiedTexture: Texture;
  private fullHint: Container;
  private hintIcon: Sprite;
  private hintPopActive = false;
  private hintPopStart = 0;
  private bagCount = 0;
  private pulseActive = false;
  private pulseStart = 0;
  private pulseRotTarget = 0;
  private pulseScaleAmp = PULSE_SCALE;
  private shakeActive = false;
  private shakeStart = 0;
  private baseX = 0;
  private consumeActive = false;
  private consumeStart = 0;
  private consumeFromFill = 0;
  private consumeDuration = CONSUME_MS;
  private autoPack = false;

  constructor(sheetTex: Texture, rightClickIcon: Texture, capacity: number) {
    super();
    this.capacity = capacity;
    const src = sheetTex.source;

    const emptyTex = new Texture({
      source: src,
      frame: new Rectangle(0, 0, FRAME_SIZE, FRAME_SIZE),
    });
    const fullTex = new Texture({
      source: src,
      frame: new Rectangle(FRAME_SIZE, 0, FRAME_SIZE, FRAME_SIZE),
    });
    this.tiedTexture = new Texture({
      source: src,
      frame: new Rectangle(FRAME_SIZE * 2, 0, FRAME_SIZE, FRAME_SIZE),
    });

    this.fullHint = new Container();
    this.fullHint.position.set(HINT_X, HINT_Y);
    this.fullHint.visible = false;
    const hintBg = new Graphics();
    hintBg.roundRect(-HINT_HALF, -HINT_HALF, HINT_HALF * 2, HINT_HALF * 2, HINT_RADIUS);
    hintBg.fill({ color: 0, alpha: HINT_BG_ALPHA });
    this.hintIcon = new Sprite(rightClickIcon);
    this.hintIcon.anchor.set(0.5);
    this.hintIcon.scale.set(HINT_ICON_SCALE);
    this.fullHint.addChild(hintBg, this.hintIcon);
    this.fullHint.eventMode = 'none';

    this.emptySprite = new Sprite(emptyTex);
    this.emptySprite.anchor.set(0.5);
    this.emptySprite.scale.set(BAG_SCALE);

    this.fullSprite = new Sprite(fullTex);
    this.fullSprite.anchor.set(0.5);
    this.fullSprite.scale.set(BAG_SCALE);

    const half = (FRAME_SIZE * BAG_SCALE) / 2;
    const size = FRAME_SIZE * BAG_SCALE;
    this.progressMask = new Graphics();
    this.progressMask.rect(-half, -size, size, size).fill(0xffffff);
    this.progressMask.position.set(0, half);
    this.fullSprite.mask = this.progressMask;

    this.capacityText = new Text({
      text: String(capacity),
      style: { fontFamily: 'Special Elite', fontSize: 36, fontWeight: '400', fill: 0 },
    });
    this.capacityText.anchor.set(0.5);

    this.countText = new Text({
      text: '0',
      style: {
        fontFamily: 'Special Elite',
        fontSize: 60,
        fontWeight: '400',
        fill: 0xffffff,
        dropShadow: { color: 0, alpha: 1, blur: 0, angle: Math.PI * 0.75, distance: 3 },
      },
    });
    this.countText.anchor.set(0, 0.5);

    this.addChild(
      this.emptySprite,
      this.fullSprite,
      this.progressMask,
      this.capacityText,
      this.countText,
      this.fullHint
    );
    this.layoutTexts();
    this.updateProgress(0);
  }

  containsPoint(gx: number, gy: number): boolean {
    const local = this.toLocal({ x: gx, y: gy });
    const half = (FRAME_SIZE * BAG_SCALE) / 2;
    return Math.abs(local.x) <= half && Math.abs(local.y) <= half;
  }

  getTiedTexture(): Texture {
    return this.tiedTexture;
  }

  collect(): boolean {
    if (this.consumeActive || this.bagCount >= this.capacity) return false;
    this.bagCount++;
    this.emit('intake', 1);
    this.countText.text = String(this.bagCount);
    this.updateProgress(this.capacity > 0 ? this.bagCount / this.capacity : 0);
    const full = this.isFull();
    if (full && !this.autoPack) this.showFullHint();
    return full;
  }

  fillToFull(): void {
    if (this.consumeActive || this.capacity <= 0) return;
    this.bagCount = this.capacity;
    this.countText.text = String(this.bagCount);
    this.updateProgress(1);
    this.pulseCollect(true);
    if (!this.autoPack) this.showFullHint();
  }

  showFullHint(): void {
    this.fullHint.visible = true;
    this.fullHint.scale.set(1 - HINT_POP_SCALE);
    this.fullHint.alpha = 0;
    this.hintPopActive = true;
    this.hintPopStart = performance.now();
  }

  hideFullHint(): void {
    this.fullHint.visible = false;
    this.hintPopActive = false;
    this.fullHint.scale.set(1);
    this.fullHint.alpha = 1;
  }

  setCapacity(cap: number): void {
    this.capacity = cap;
    this.capacityText.text = String(cap);
    this.bagCount = Math.min(this.bagCount, this.capacity);
    this.countText.text = String(this.bagCount);
    this.updateProgress(this.capacity > 0 ? this.bagCount / this.capacity : 0);
  }

  resetCount(): void {
    this.bagCount = 0;
    this.countText.text = '0';
    this.updateProgress(0);
    this.consumeActive = false;
    this.pulseActive = false;
    this.shakeActive = false;
    this.scale.set(1);
    this.rotation = 0;
    this.x = this.baseX;
    this.hideFullHint();
  }

  refreshFonts(): void {
    this.capacityText.onViewUpdate();
    this.countText.onViewUpdate();
  }

  pulseCollect(isFull = false): void {
    if (this.pulseActive) {
      if (isFull) {
        this.pulseStart = performance.now();
        this.pulseRotTarget = randRange(-PULSE_ROT, PULSE_ROT);
        this.pulseScaleAmp = FULL_PULSE_SCALE;
      }
      return;
    }
    this.pulseActive = true;
    this.pulseStart = performance.now();
    this.pulseRotTarget = randRange(-PULSE_ROT, PULSE_ROT);
    this.pulseScaleAmp = isFull ? FULL_PULSE_SCALE : PULSE_SCALE;
  }

  isFull(): boolean {
    return this.bagCount >= this.capacity;
  }

  getCapacity(): number {
    return this.capacity;
  }

  getCount(): number {
    return this.bagCount;
  }

  restoreCount(count: number): void {
    const safe = Number.isFinite(count) ? Math.max(0, Math.min(this.capacity, Math.floor(count))) : 0;
    this.bagCount = safe;
    this.countText.text = String(safe);
    this.updateProgress(this.capacity > 0 ? safe / this.capacity : 0);
    this.consumeActive = false;
    this.pulseActive = false;
    this.shakeActive = false;
    this.scale.set(1);
    this.rotation = 0;
    this.x = this.baseX;
    if (this.isFull() && !this.autoPack) {
      this.showFullHint();
    } else {
      this.hideFullHint();
    }
  }

  isPulseActive(): boolean {
    return this.pulseActive;
  }

  shake(): void {
    if (this.shakeActive || this.pulseActive) return;
    this.shakeActive = true;
    this.shakeStart = performance.now();
  }

  consume(durMs = CONSUME_MS): void {
    if (this.bagCount === 0 || this.consumeActive) return;
    this.consumeActive = true;
    this.consumeStart = performance.now();
    this.consumeFromFill = this.bagCount;
    this.consumeDuration = Math.max(1, durMs);
    this.hideFullHint();
  }

  isConsuming(): boolean {
    return this.consumeActive;
  }

  autoPackNow(): void {
    this.consume(AUTOPACK_CONSUME_MS);
  }

  setAutoPack(enabled: boolean): void {
    this.autoPack = enabled;
    if (enabled && this.fullHint.visible) {
      this.hideFullHint();
    }
  }

  update(): void {
    if (this.consumeActive) {
      const t = (performance.now() - this.consumeStart) / this.consumeDuration;
      if (t >= 1) {
        this.consumeActive = false;
        this.bagCount = 0;
        this.countText.text = '0';
        this.updateProgress(0);
        this.emit('consumed', this.consumeFromFill);
        return;
      }
      const n = this.consumeFromFill * (1 - easeOutCubic(t));
      this.countText.text = String(Math.round(n));
      this.updateProgress(this.capacity > 0 ? n / this.capacity : 0);
      return;
    }

    if (this.hintPopActive) {
      const t = (performance.now() - this.hintPopStart) / HINT_POP_MS;
      if (t >= 1) {
        this.hintPopActive = false;
        this.fullHint.scale.set(1);
        this.fullHint.alpha = 1;
      } else {
        this.fullHint.scale.set(1 + HINT_POP_SCALE * Math.sin(Math.PI * t));
        this.fullHint.alpha = Math.min(1, t * 2);
      }
    }

    if (this.shakeActive) {
      const t = (performance.now() - this.shakeStart) / SHAKE_MS;
      if (t >= 1) {
        this.shakeActive = false;
        this.x = this.baseX;
        return;
      }
      this.x = this.baseX + SHAKE_AMP * Math.sin(2 * Math.PI * SHAKE_CYCLES * t) * (1 - t);
      return;
    }

    if (!this.pulseActive) return;
    const dur = this.pulseScaleAmp === FULL_PULSE_SCALE ? FULL_PULSE_MS : PULSE_MS;
    const t = (performance.now() - this.pulseStart) / dur;
    if (t >= 1) {
      this.pulseActive = false;
      this.scale.set(1);
      this.rotation = 0;
      return;
    }
    const wave = Math.sin(Math.PI * t);
    this.scale.set(1 + this.pulseScaleAmp * wave);
    this.rotation = this.pulseRotTarget * wave;
  }

  relayout(screenH: number): void {
    const half = (FRAME_SIZE * BAG_SCALE) / 2;
    this.baseX = MARGIN_LEFT + half;
    this.position.set(this.baseX, screenH - MARGIN_BOTTOM - half);
  }

  getCollectTarget(): { x: number; y: number } {
    return { x: this.x, y: this.y };
  }

  private layoutTexts(): void {
    const half = (FRAME_SIZE * BAG_SCALE) / 2;
    this.capacityText.position.set(0, 14);
    this.countText.position.set(half + COUNT_GAP + 8, 14);
  }

  private updateProgress(ratio: number): void {
    const clamped = Math.min(1, Math.max(0, ratio));
    this.progressMask.scale.y = clamped;
  }
}
