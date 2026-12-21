import { Container, Graphics, Sprite, Texture } from 'pixi.js';
import { getGlowTexture } from './leaf';

const FX_COLORS = {
  boltOuter: 0x7a949c,
  boltGlow: 0xaed7b9,
  boltCore: 0xffffff,
  blastOuter: 0xbb7979,
  blastInner: 0xefdc76,
  blastBloom: 0xffffff,
  blastFire: 0xaf6567,
  blastSpark: 0xdd9a7e,
  blastSmoke: 0x262626,
  gold: 0xffd24a,
  goldFill: 0xe1ad56,
};

const BOLT_DUR_MS = 200;
const BLAST_DUR_MS = 320;
const BLOOM_DUR_MS = 120;
const RING_DUR_MS = 260;
const BOLT_SEGMENTS = 5;
const BOLT_ORIGIN_JITTER = 18;
const BOLT_OUTER_W = 24;
const BOLT_GLOW_W = 12;
const BOLT_CORE_W = 4;

const MAX_ACTIVE_FX = 48;
const MAX_BLAST_PARTICLES = 320;
const MAX_GOLD_PARTICLES = 180;
const MAX_CURSOR_RINGS = 24;

let solidCircleTexCache: Texture | null = null;
let ringTexCache: Texture | null = null;

function getSolidCircleTexture(): Texture {
  if (solidCircleTexCache) return solidCircleTexCache;
  if (typeof document === 'undefined') return Texture.EMPTY;
  const canvas = document.createElement('canvas');
  canvas.width = 32;
  canvas.height = 32;
  const ctx = canvas.getContext('2d');
  if (!ctx) return Texture.EMPTY;
  ctx.fillStyle = '#ffffff';
  ctx.beginPath();
  ctx.arc(16, 16, 15, 0, Math.PI * 2);
  ctx.fill();
  solidCircleTexCache = Texture.from(canvas);
  return solidCircleTexCache;
}

function getRingTexture(): Texture {
  if (ringTexCache) return ringTexCache;
  if (typeof document === 'undefined') return Texture.EMPTY;
  const canvas = document.createElement('canvas');
  canvas.width = 64;
  canvas.height = 64;
  const ctx = canvas.getContext('2d');
  if (!ctx) return Texture.EMPTY;
  ctx.strokeStyle = '#ffffff';
  ctx.lineWidth = 5;
  ctx.beginPath();
  ctx.arc(32, 32, 27, 0, Math.PI * 2);
  ctx.stroke();
  ringTexCache = Texture.from(canvas);
  return ringTexCache;
}

export function resetEffectsTextures(): void {
  solidCircleTexCache = null;
  ringTexCache = null;
}

function easeOutQuad(t: number): number {
  return 1 - (1 - t) * (1 - t);
}

function randRange(min: number, max: number): number {
  return min + Math.random() * (max - min);
}

interface ActiveEffect {
  kind: 'bolt' | 'blast' | 'ring';
  x0: number;
  y0: number;
  x1: number;
  y1: number;
  radius: number;
  jittersByLayer: number[][];
  elapsed: number;
  duration: number;
  outerRing?: Sprite;
  innerRing?: Sprite;
  fill?: Sprite;
  fillScale?: number;
}

interface BlastParticle {
  sprite: Sprite;
  x: number;
  y: number;
  vx: number;
  vy: number;
  life: number;
  maxLife: number;
  baseScale: number;
  gravity: number;
  shrink: boolean;
  alpha: number;
}

export class FXLayer extends Container {
  private fx: ActiveEffect[] = [];
  private blastParticles: BlastParticle[] = [];
  private particlePool: Sprite[] = [];
  private ringPool: Sprite[] = [];
  private glowPool: Sprite[] = [];
  private boltGraphics: Graphics;
  private particleContainer: Container;
  private flickerAccum = 0;

  constructor() {
    super();
    this.eventMode = 'none';
    this.particleContainer = new Container();
    this.particleContainer.eventMode = 'none';
    this.boltGraphics = new Graphics();
    this.boltGraphics.eventMode = 'none';
    this.boltGraphics.blendMode = 'add';
    this.addChild(this.particleContainer, this.boltGraphics);
  }

  private acquireRingSprite(): Sprite {
    let s = this.ringPool.pop();
    if (!s) {
      s = new Sprite(getRingTexture());
      s.anchor.set(0.5);
      s.eventMode = 'none';
      this.addChild(s);
    }
    s.visible = true;
    return s;
  }

  private releaseRingSprite(s: Sprite | undefined): void {
    if (!s) return;
    s.visible = false;
    this.ringPool.push(s);
  }

  private acquireGlowSprite(): Sprite {
    let s = this.glowPool.pop();
    if (!s) {
      s = new Sprite(getGlowTexture());
      s.anchor.set(0.5);
      s.blendMode = 'add';
      s.eventMode = 'none';
      this.addChild(s);
    }
    s.visible = true;
    return s;
  }

  private releaseGlowSprite(s: Sprite | undefined): void {
    if (!s) return;
    s.visible = false;
    this.glowPool.push(s);
  }

  private evictOldestEffectIfNeeded(): void {
    while (this.fx.length >= MAX_ACTIVE_FX) {
      const old = this.fx.shift();
      if (!old) break;
      this.destroyEffect(old);
    }
  }

  private destroyEffect(item: ActiveEffect): void {
    this.releaseRingSprite(item.outerRing);
    this.releaseRingSprite(item.innerRing);
    this.releaseGlowSprite(item.fill);
  }

  lightning(x0: number, y0: number, x1: number, y1: number): void {
    this.evictOldestEffectIfNeeded();
    const ox = x0 + randRange(-BOLT_ORIGIN_JITTER, BOLT_ORIGIN_JITTER);
    const oy = y0 + randRange(-BOLT_ORIGIN_JITTER, BOLT_ORIGIN_JITTER);
    this.fx.push({
      kind: 'bolt',
      x0: ox,
      y0: oy,
      x1,
      y1,
      radius: 0,
      jittersByLayer: this.makeLayerJitters(),
      elapsed: 0,
      duration: BOLT_DUR_MS,
    });
    this.addParticleGroup(x1, y1, FX_COLORS.boltGlow, 10, 1.5, 3, 0, 300, 50, 150, 1, false);
  }

  shockwave(x: number, y: number, radius: number): void {
    this.evictOldestEffectIfNeeded();
    const r = Math.max(24, radius);
    this.spawnBlastParticles(x, y);

    const outerRing = this.acquireRingSprite();
    outerRing.tint = FX_COLORS.blastOuter;
    outerRing.blendMode = 'normal';
    outerRing.position.set(x, y);
    outerRing.scale.set(0);
    outerRing.alpha = 0.5;

    const innerRing = this.acquireRingSprite();
    innerRing.tint = FX_COLORS.blastInner;
    innerRing.blendMode = 'normal';
    innerRing.position.set(x, y);
    innerRing.scale.set(0);
    innerRing.alpha = 0.8;

    const fill = this.acquireGlowSprite();
    fill.tint = FX_COLORS.blastBloom;
    fill.position.set(x, y);
    fill.scale.set((r * 1.5) / 64);
    fill.alpha = 0.55;

    this.fx.push({
      kind: 'blast',
      x0: x,
      y0: y,
      x1: x,
      y1: y,
      radius: r,
      jittersByLayer: [],
      elapsed: 0,
      duration: BLAST_DUR_MS,
      outerRing,
      innerRing,
      fill,
    });
  }

  goldRing(x: number, y: number, radius: number): void {
    this.evictOldestEffectIfNeeded();
    const r = Math.max(30, radius);
    const fill = this.acquireGlowSprite();
    fill.tint = FX_COLORS.goldFill;
    fill.position.set(x, y);
    fill.scale.set(0);
    fill.alpha = 0.85;

    const outerRing = this.acquireRingSprite();
    outerRing.tint = FX_COLORS.gold;
    outerRing.blendMode = 'add';
    outerRing.position.set(x, y);
    outerRing.scale.set(0);
    outerRing.alpha = 0.85;

    this.fx.push({
      kind: 'ring',
      x0: x,
      y0: y,
      x1: x,
      y1: y,
      radius: r,
      jittersByLayer: [],
      elapsed: 0,
      duration: RING_DUR_MS,
      outerRing,
      fill,
      fillScale: (r * 2) / 128,
    });
  }

  update(dtMs: number): void {
    this.flickerAccum += dtMs;
    const flicker = this.flickerAccum >= 60;
    if (flicker) this.flickerAccum = 0;

    let hasBolts = false;
    this.boltGraphics.clear();

    for (let i = this.fx.length - 1; i >= 0; i--) {
      const item = this.fx[i];
      item.elapsed += dtMs;
      const t = Math.min(1, item.elapsed / item.duration);
      const fade = 1 - t;
      if (item.kind === 'bolt') {
        if (flicker) {
          item.jittersByLayer = this.makeLayerJitters();
        }
        hasBolts = true;
        this.drawBolt(item, fade);
      } else if (item.kind === 'blast') {
        this.drawBlast(item, t, fade);
      } else {
        this.drawRing(item, t, fade);
      }
      if (t >= 1) {
        this.destroyEffect(item);
        const last = this.fx.length - 1;
        if (i !== last) this.fx[i] = this.fx[last];
        this.fx.pop();
      }
    }
    this.boltGraphics.visible = hasBolts;
    this.updateParticles(dtMs);
  }

  clearEffects(): void {
    for (const item of this.fx) {
      this.destroyEffect(item);
    }
    this.fx.length = 0;
    this.boltGraphics.clear();
    this.boltGraphics.visible = false;
    for (const p of this.blastParticles) {
      p.sprite.visible = false;
      this.particlePool.push(p.sprite);
    }
    this.blastParticles.length = 0;
  }

  private makeJitters(): number[] {
    const arr: number[] = [];
    for (let i = 1; i < BOLT_SEGMENTS; i++) {
      arr.push(randRange(-36, 36));
    }
    return arr;
  }

  private makeLayerJitters(): number[][] {
    return [this.makeJitters(), this.makeJitters(), this.makeJitters()];
  }

  private drawBolt(item: ActiveEffect, fade: number): void {
    const dx = item.x1 - item.x0;
    const dy = item.y1 - item.y0;
    const len = Math.hypot(dx, dy) || 1;
    const nx = -dy / len;
    const ny = dx / len;
    const g = this.boltGraphics;

    const strokePath = (jitters: number[]) => {
      g.moveTo(item.x0, item.y0);
      for (let i = 1; i < BOLT_SEGMENTS; i++) {
        const ratio = i / BOLT_SEGMENTS;
        const off = jitters[i - 1] ?? 0;
        g.lineTo(item.x0 + dx * ratio + nx * off, item.y0 + dy * ratio + ny * off);
      }
      g.lineTo(item.x1, item.y1);
    };

    strokePath(item.jittersByLayer[0] ?? []);
    g.stroke({ width: BOLT_OUTER_W, color: FX_COLORS.boltOuter, alpha: 0.5 * fade });
    strokePath(item.jittersByLayer[1] ?? []);
    g.stroke({ width: BOLT_GLOW_W, color: FX_COLORS.boltGlow, alpha: 0.7 * fade });
    strokePath(item.jittersByLayer[2] ?? []);
    g.stroke({ width: BOLT_CORE_W, color: FX_COLORS.boltCore, alpha: 0.95 * fade });
  }

  private drawBlast(item: ActiveEffect, t: number, fade: number): void {
    const r = item.radius * easeOutQuad(t);
    if (item.outerRing) {
      item.outerRing.scale.set(r / RING_TEX_RADIUS);
      item.outerRing.alpha = 0.5 * fade;
    }
    if (item.innerRing) {
      item.innerRing.scale.set((r * 0.7) / RING_TEX_RADIUS);
      item.innerRing.alpha = 0.8 * fade;
    }
    if (item.fill) {
      const bt = item.elapsed / BLOOM_DUR_MS;
      const ba = Math.max(0, 1 - bt) * 0.55;
      item.fill.visible = ba > 0;
      item.fill.alpha = ba;
    }
  }

  private drawRing(item: ActiveEffect, t: number, fade: number): void {
    const r = item.radius * easeOutQuad(t);
    if (item.fill && item.fillScale) {
      item.fill.scale.set(item.fillScale * easeOutQuad(t) * 1.1);
      item.fill.alpha = 0.85 * Math.max(0, 1 - item.elapsed / (item.duration * 0.8));
    }
    if (item.outerRing) {
      item.outerRing.scale.set(r / RING_TEX_RADIUS);
      item.outerRing.alpha = 0.85 * fade;
    }
  }

  private spawnBlastParticles(x: number, y: number): void {
    this.addParticleGroup(x, y, FX_COLORS.blastFire, 16, 8, 15, 0, 150, 100, 200, 1, true);
    this.addParticleGroup(x, y, FX_COLORS.blastSpark, 40, 2, 4, 300, 150, 300, 500, 1, true);
    this.addParticleGroup(x, y, FX_COLORS.blastSmoke, 30, 4, 10, -50, 600, 80, 200, 0.9, true);
  }

  private addParticleGroup(
    x: number,
    y: number,
    color: number,
    count: number,
    sizeMin: number,
    sizeMax: number,
    gravity: number,
    lifeMs: number,
    speedMin: number,
    speedMax: number,
    alpha: number,
    shrink: boolean
  ): void {
    const room = Math.max(0, MAX_BLAST_PARTICLES - this.blastParticles.length);
    const spawnCount = Math.min(count, room);
    if (spawnCount <= 0) return;

    const tex = getSolidCircleTexture();
    for (let i = 0; i < spawnCount; i++) {
      let sprite = this.particlePool.pop();
      if (!sprite) {
        sprite = new Sprite(tex);
        sprite.anchor.set(0.5);
        sprite.eventMode = 'none';
        this.particleContainer.addChild(sprite);
      }
      const ang = Math.random() * Math.PI * 2;
      const spd = randRange(speedMin, speedMax);
      const size = randRange(sizeMin, sizeMax);
      const baseScale = size / 15;
      const px = x + randRange(-8, 8);
      const py = y + randRange(-8, 8);

      sprite.tint = color;
      sprite.alpha = alpha;
      sprite.scale.set(baseScale);
      sprite.position.set(px, py);
      sprite.visible = true;

      this.blastParticles.push({
        sprite,
        x: px,
        y: py,
        vx: Math.cos(ang) * spd,
        vy: Math.sin(ang) * spd,
        life: lifeMs * randRange(0.85, 1),
        maxLife: lifeMs,
        baseScale,
        gravity,
        shrink,
        alpha,
      });
    }
  }

  private updateParticles(dtMs: number): void {
    if (this.blastParticles.length === 0) return;
    const dtSec = dtMs / 1000;
    for (let i = this.blastParticles.length - 1; i >= 0; i--) {
      const p = this.blastParticles[i];
      p.life -= dtMs;
      if (p.life <= 0) {
        p.sprite.visible = false;
        this.particlePool.push(p.sprite);
        const last = this.blastParticles.length - 1;
        if (i !== last) this.blastParticles[i] = this.blastParticles[last];
        this.blastParticles.pop();
        continue;
      }
      p.vy += p.gravity * dtSec;
      p.x += p.vx * dtSec;
      p.y += p.vy * dtSec;
      p.sprite.position.set(p.x, p.y);
      if (p.shrink) {
        const ratio = Math.max(0.08, p.life / p.maxLife);
        p.sprite.scale.set(p.baseScale * ratio);
      }
    }
  }
}

const GOLD_PARTICLE_COLOR = 0xffd24a;
const GOLD_PARTICLE_RADIUS = 16;
const GOLD_PARTICLE_BASE_SCALE = GOLD_PARTICLE_RADIUS / 15;
const GOLD_PARTICLE_SPREAD = 48;
const GOLD_PARTICLE_DUR_MIN = 480;
const GOLD_PARTICLE_DUR_MAX = 860;
const GOLD_PARTICLE_DELAY_MAX = 140;

interface GoldParticle {
  sprite: Sprite;
  fromX: number;
  fromY: number;
  targetX: number;
  targetY: number;
  elapsed: number;
  duration: number;
  delay: number;
}

export class GoldParticles extends Container {
  private particles: GoldParticle[] = [];
  private pool: Sprite[] = [];

  constructor() {
    super();
    this.eventMode = 'none';
  }

  burst(fromX: number, fromY: number, targetX: number, targetY: number, count: number): void {
    const room = Math.max(0, MAX_GOLD_PARTICLES - this.particles.length);
    const spawnCount = Math.min(count, room);
    if (spawnCount <= 0) return;

    const tex = getSolidCircleTexture();
    for (let i = 0; i < spawnCount; i++) {
      let sprite = this.pool.pop();
      if (!sprite) {
        sprite = new Sprite(tex);
        sprite.anchor.set(0.5);
        sprite.tint = GOLD_PARTICLE_COLOR;
        sprite.eventMode = 'none';
        this.addChild(sprite);
      }
      sprite.position.set(fromX, fromY);
      sprite.scale.set(GOLD_PARTICLE_BASE_SCALE);
      sprite.alpha = 1;
      sprite.visible = true;

      this.particles.push({
        sprite,
        fromX: fromX + (Math.random() * 2 - 1) * GOLD_PARTICLE_SPREAD,
        fromY: fromY + (Math.random() * 2 - 1) * GOLD_PARTICLE_SPREAD,
        targetX,
        targetY,
        elapsed: 0,
        duration:
          GOLD_PARTICLE_DUR_MIN + Math.random() * (GOLD_PARTICLE_DUR_MAX - GOLD_PARTICLE_DUR_MIN),
        delay: Math.random() * GOLD_PARTICLE_DELAY_MAX,
      });
    }
  }

  update(dtMs: number): void {
    for (let i = this.particles.length - 1; i >= 0; i--) {
      const p = this.particles[i];
      p.elapsed += dtMs;
      const t = Math.max(0, Math.min(1, (p.elapsed - p.delay) / p.duration));
      const eased = t * t * t;
      p.sprite.position.set(
        p.fromX + (p.targetX - p.fromX) * eased,
        p.fromY + (p.targetY - p.fromY) * eased
      );
      p.sprite.scale.set(GOLD_PARTICLE_BASE_SCALE * (1 - t * 0.6));
      if (t >= 1) {
        p.sprite.visible = false;
        this.pool.push(p.sprite);
        const last = this.particles.length - 1;
        if (i !== last) this.particles[i] = this.particles[last];
        this.particles.pop();
      }
    }
  }

  clear(): void {
    for (const p of this.particles) {
      p.sprite.visible = false;
      this.pool.push(p.sprite);
    }
    this.particles.length = 0;
  }
}

const RING_START_R = 6;
const RING_END_R = 26;
const RING_LIFE_MS = 320;
const RING_TEX_RADIUS = 27;

interface CursorRing {
  sprite: Sprite;
  elapsed: number;
}

export class CursorFX {
  private stage: Container;
  private dotEl: HTMLDivElement | null = null;
  private ringLayer: Container;
  private rings: CursorRing[] = [];
  private pool: Sprite[] = [];

  constructor(stage: Container, overlayContainer?: HTMLElement) {
    this.stage = stage;
    this.ringLayer = new Container();
    this.ringLayer.zIndex = 150;
    this.ringLayer.eventMode = 'none';
    stage.addChild(this.ringLayer);

    if (overlayContainer && typeof document !== 'undefined') {
      const dot = document.createElement('div');
      dot.className = 'leaf-cursor-dot';
      overlayContainer.appendChild(dot);
      this.dotEl = dot;
    }
  }

  moveTo(x: number, y: number): void {
    if (this.dotEl) {
      this.dotEl.style.transform = `translate3d(${x}px, ${y}px, 0)`;
    }
  }

  setVisible(visible: boolean): void {
    if (this.dotEl) {
      this.dotEl.style.display = visible ? 'block' : 'none';
    }
  }

  trigger(x: number, y: number): void {
    if (this.rings.length >= MAX_CURSOR_RINGS) {
      const oldest = this.rings.shift();
      if (oldest) {
        oldest.sprite.visible = false;
        this.pool.push(oldest.sprite);
      }
    }
    let sprite = this.pool.pop();
    if (!sprite) {
      sprite = new Sprite(getRingTexture());
      sprite.anchor.set(0.5);
      sprite.eventMode = 'none';
      this.ringLayer.addChild(sprite);
    }
    sprite.position.set(x, y);
    sprite.scale.set(RING_START_R / RING_TEX_RADIUS);
    sprite.alpha = 1;
    sprite.visible = true;
    this.rings.push({ sprite, elapsed: 0 });
  }

  update(dtMs: number): void {
    for (let i = this.rings.length - 1; i >= 0; i--) {
      const ring = this.rings[i];
      ring.elapsed += dtMs;
      const t = Math.min(1, ring.elapsed / RING_LIFE_MS);
      const r = RING_START_R + (RING_END_R - RING_START_R) * t;
      ring.sprite.scale.set(r / RING_TEX_RADIUS);
      ring.sprite.alpha = 1 - t;
      if (t >= 1) {
        ring.sprite.visible = false;
        this.pool.push(ring.sprite);
        const last = this.rings.length - 1;
        if (i !== last) this.rings[i] = this.rings[last];
        this.rings.pop();
      }
    }
  }

  destroy(): void {
    if (this.dotEl) {
      this.dotEl.remove();
      this.dotEl = null;
    }
    this.stage.removeChild(this.ringLayer);
    this.ringLayer.destroy({ children: true });
    this.rings.length = 0;
    this.pool.length = 0;
  }
}
