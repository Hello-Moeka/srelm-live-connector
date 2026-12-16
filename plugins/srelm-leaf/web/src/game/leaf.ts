import { Container, DestroyOptions, Filter, GlProgram, Sprite, Texture } from 'pixi.js';
import { releaseDropTexture, retainDropTexture } from './dropDb';
import type { LeafKind } from './skills';

export interface LeafTextureSpec {
  texture: Texture;
  displaySize: number;
  dropId?: string;
  presetIndex?: number;
}

const KIND_VISUALS: Record<
  LeafKind,
  { tint: number; glow: number; glowScale: number; glowAlpha: number }
> = {
  normal: { tint: 0xffffff, glow: 0xffffff, glowScale: 0, glowAlpha: 0 },
  gold: { tint: 0xe1ad56, glow: 0xffd24a, glowScale: 2.6, glowAlpha: 0.55 },
  charged: { tint: 0xaed7b9, glow: 0xaed7b9, glowScale: 2.2, glowAlpha: 0.4 },
  bomb: { tint: 0xefdc76, glow: 0xbb7979, glowScale: 2.4, glowAlpha: 0.45 },
};

let glowTexCache: Texture | null = null;
let dotTexCache: Texture | null = null;

export function getGlowTexture(): Texture {
  if (glowTexCache) return glowTexCache;
  const canvas = document.createElement('canvas');
  canvas.width = 128;
  canvas.height = 128;
  const ctx = canvas.getContext('2d');
  if (!ctx) return Texture.EMPTY;
  const grad = ctx.createRadialGradient(64, 64, 0, 64, 64, 64);
  grad.addColorStop(0, 'rgba(255,255,255,1)');
  grad.addColorStop(0.35, 'rgba(255,255,255,0.5)');
  grad.addColorStop(1, 'rgba(255,255,255,0)');
  ctx.fillStyle = grad;
  ctx.fillRect(0, 0, 128, 128);
  glowTexCache = Texture.from(canvas);
  return glowTexCache;
}

export function getDotTexture(): Texture {
  if (dotTexCache) return dotTexCache;
  const canvas = document.createElement('canvas');
  canvas.width = 16;
  canvas.height = 16;
  const ctx = canvas.getContext('2d');
  if (!ctx) return Texture.EMPTY;
  ctx.fillStyle = '#ffffff';
  ctx.beginPath();
  ctx.arc(8, 8, 7, 0, Math.PI * 2);
  ctx.fill();
  dotTexCache = Texture.from(canvas);
  return dotTexCache;
}

export function resetGlowTexture(): void {
  glowTexCache = null;
  dotTexCache = null;
}

function easeInCubic(t: number): number {
  return t * t * t;
}

function randRange(min: number, max: number): number {
  return min + Math.random() * (max - min);
}

function randInt(min: number, max: number): number {
  return min + Math.floor(Math.random() * (max - min + 1));
}

function randGaussian(): number {
  let u = 0;
  let v = 0;
  while (u === 0) u = Math.random();
  while (v === 0) v = Math.random();
  return Math.sqrt(-2 * Math.log(u)) * Math.cos(2 * Math.PI * v);
}

const INIT_THETA_RANGE = 10;
const SWAY_X_MAX = 160;
const SWAY_X_WAVES_MIN = 1;
const SWAY_X_WAVES_MAX = 2;
const SWAY_Y_MAX = 4;
const SWAY_Y_WAVES_MIN = 2;
const SWAY_Y_WAVES_MAX = 4;
const ROT_DAMPING = 3;
const ROT_SPRING = 8;
const ROT_NOISE = 6;
const INIT_OMEGA_RANGE = 2;
const MAX_RELOCATES = 2;
export const BREATH_PERIOD_MS = 2400;
const BREATH_AMP = 0.04;

interface IdleParticleConfig {
  color: number;
  count: number;
  lifeMs: number;
  speedMin: number;
  speedMax: number;
  gravity: number;
  sizeMin: number;
  sizeMax: number;
  blend: 'add' | 'normal';
}

const IDLE_PARTICLE_CONFIGS: Partial<Record<LeafKind, IdleParticleConfig>> = {
  charged: {
    color: 0xaed7b9,
    count: 8,
    lifeMs: 400,
    speedMin: 0,
    speedMax: 0,
    gravity: 0,
    sizeMin: 1.5,
    sizeMax: 3.5,
    blend: 'add',
  },
  bomb: {
    color: 0xc37b6b,
    count: 6,
    lifeMs: 800,
    speedMin: 10,
    speedMax: 50,
    gravity: -20,
    sizeMin: 1.5,
    sizeMax: 4,
    blend: 'normal',
  },
  gold: {
    color: 0xefdc76,
    count: 4,
    lifeMs: 1200,
    speedMin: 5,
    speedMax: 15,
    gravity: -10,
    sizeMin: 1.5,
    sizeMax: 2.8,
    blend: 'add',
  },
};

interface IdleParticle {
  sprite: Sprite;
  x: number;
  y: number;
  vy: number;
  life: number;
  maxLife: number;
  baseScale: number;
}

export class LeafSprite extends Container {
  private state: 'entering' | 'landed' | 'collecting' = 'entering';
  private _kind: LeafKind;
  readonly sprite: Sprite;
  private readonly _dropId: string | null;
  private readonly _presetIndex: number;
  private dropTex: Texture | null;
  private baseScale: number;
  private displaySize: number;
  private glow: Sprite | null = null;
  private glowBaseScale = 1;
  private glowBaseAlpha = 0;
  private idleFxContainer: Container | null = null;
  private idleConfig: IdleParticleConfig | null = null;
  private idleParts: IdleParticle[] = [];
  private idleFreeSprites: Sprite[] = [];
  private idleSpawnAccum = 0;

  private enterFromX = 0;
  private enterFromY = 0;
  private enterTargetX = 0;
  private enterTargetY = 0;
  private enterElapsed = 0;
  private enterDuration = 1800;
  private finalRotation = 0;
  private relocateCount = 0;
  private swayAmpX = 0;
  private swayWavesX = 1;
  private swayAmpY = 0;
  private swayWavesY = 2;
  private swayPhaseY = 0;
  private theta = 0;
  private omega = 0;

  private collectFromX = 0;
  private collectFromY = 0;
  private collectTargetX = 0;
  private collectTargetY = 0;
  private collectElapsed = 0;
  private collectDuration = 600;
  private breathPhase = 0;

  constructor(spec: LeafTextureSpec, kind: LeafKind = 'normal') {
    super();
    this._kind = kind;
    this._dropId = spec.dropId ?? null;
    this._presetIndex = spec.dropId ? -1 : (spec.presetIndex ?? 0);
    this.dropTex = spec.dropId ? retainDropTexture(spec.dropId) : null;
    this.sprite = new Sprite(spec.texture);
    this.sprite.anchor.set(0.5);
    this.baseScale = spec.texture.width > 0 ? spec.displaySize / spec.texture.width : 1;
    this.displaySize = spec.displaySize;
    this.sprite.scale.set(this.baseScale);
    this.breathPhase = randRange(0, Math.PI * 2);
    this.addChild(this.sprite);
    this.applyKindVisual();
    this.eventMode = 'none';
  }

  get kind(): LeafKind {
    return this._kind;
  }

  get dropId(): string | null {
    return this._dropId;
  }

  get presetIndex(): number {
    return this._presetIndex;
  }

  get savedX(): number {
    return this.state === 'entering' ? this.enterTargetX : this.x;
  }

  get savedY(): number {
    return this.state === 'entering' ? this.enterTargetY : this.y;
  }

  get savedRotation(): number {
    return this.state === 'entering' ? this.finalRotation : this.sprite.rotation;
  }

  get stateNow(): 'entering' | 'landed' | 'collecting' {
    return this.state;
  }

  isPickable(): boolean {
    return this.state === 'landed';
  }

  get enterRemainMs(): number {
    return Math.max(0, this.enterDuration - this.enterElapsed);
  }

  get canRelocate(): boolean {
    return this.relocateCount < MAX_RELOCATES;
  }

  private applyKindVisual(): void {
    const vis = KIND_VISUALS[this._kind];
    this.sprite.tint = vis.tint;
    this.rebuildIdleFx();
    if (vis.glowScale <= 0) {
      if (this.glow) {
        this.removeChild(this.glow);
        this.glow.destroy();
        this.glow = null;
      }
      return;
    }
    if (!this.glow) {
      const g = new Sprite(getGlowTexture());
      g.anchor.set(0.5);
      g.blendMode = 'add';
      g.eventMode = 'none';
      this.addChildAt(g, 0);
      this.glow = g;
    }
    this.glow.tint = vis.glow;
    this.glowBaseAlpha = vis.glowAlpha;
    this.glowBaseScale = (this.displaySize * vis.glowScale) / 128;
    this.glow.alpha = this.glowBaseAlpha;
    this.glow.scale.set(this.glowBaseScale);
  }

  private rebuildIdleFx(): void {
    const cfg = IDLE_PARTICLE_CONFIGS[this._kind] ?? null;
    this.idleConfig = cfg;
    this.clearIdleFx();
    if (!cfg) return;
    const container = new Container();
    container.eventMode = 'none';
    this.addChild(container);
    this.idleFxContainer = container;
  }

  private clearIdleFx(): void {
    for (const p of this.idleParts) {
      p.sprite.visible = false;
      this.idleFreeSprites.push(p.sprite);
    }
    this.idleParts.length = 0;
    this.idleSpawnAccum = 0;
    if (this.idleFxContainer) {
      this.removeChild(this.idleFxContainer);
      this.idleFxContainer.destroy({ children: true });
      this.idleFxContainer = null;
    }
    this.idleFreeSprites.length = 0;
  }

  setKindFilter(filter: Filter | null): void {
    this.sprite.filters = filter ? [filter] : [];
  }

  goldify(): void {
    if (this._kind !== 'gold') {
      this._kind = 'gold';
      this.setKindFilter(null);
      this.applyKindVisual();
    }
  }

  startEnter(fromX: number, fromY: number, toX: number, toY: number, durationMs: number): void {
    this.state = 'entering';
    this.enterFromX = fromX;
    this.enterFromY = fromY;
    this.enterTargetX = toX;
    this.enterTargetY = toY;
    this.enterElapsed = 0;
    this.enterDuration = durationMs;
    this.x = fromX;
    this.y = fromY;
    this.finalRotation = randRange(-Math.PI, Math.PI);
    this.theta = this.finalRotation + randRange(-INIT_THETA_RANGE, INIT_THETA_RANGE);
    this.omega = randRange(-INIT_OMEGA_RANGE, INIT_OMEGA_RANGE);
    this.sprite.rotation = this.theta;
    this.swayAmpX = randRange(0, SWAY_X_MAX);
    this.swayWavesX = randInt(SWAY_X_WAVES_MIN, SWAY_X_WAVES_MAX);
    this.swayAmpY = randRange(0, SWAY_Y_MAX);
    this.swayWavesY = randInt(SWAY_Y_WAVES_MIN, SWAY_Y_WAVES_MAX);
    this.swayPhaseY = randRange(0, Math.PI * 2);
  }

  retarget(toX: number, toY: number, durationMs: number): void {
    this.enterFromX = this.x;
    this.enterFromY = this.y;
    this.enterTargetX = toX;
    this.enterTargetY = toY;
    this.enterElapsed = 0;
    this.enterDuration = Math.max(120, durationMs);
    this.relocateCount++;
  }

  updateEnter(dtMs: number): void {
    if (this.state !== 'entering') return;
    this.enterElapsed += dtMs;
    const t = Math.min(1, this.enterElapsed / this.enterDuration);
    const baseX = this.enterFromX + (this.enterTargetX - this.enterFromX) * t;
    const baseY = this.enterFromY + (this.enterTargetY - this.enterFromY) * t;
    this.x = baseX + this.swayAmpX * Math.sin(Math.PI * this.swayWavesX * t);
    this.y = baseY + this.swayAmpY * Math.sin(Math.PI * this.swayWavesY * t + this.swayPhaseY);

    const dtSec = dtMs / 1000;
    const accel = ROT_SPRING * (this.finalRotation - this.theta);
    this.omega += (-ROT_DAMPING * this.omega + accel) * dtSec + ROT_NOISE * Math.sqrt(dtSec) * randGaussian();
    this.theta += this.omega * dtSec;
    this.sprite.rotation = this.theta;

    if (t >= 1) {
      this.land();
    }
  }

  land(): void {
    this.state = 'landed';
    this.sprite.scale.set(this.baseScale);
  }

  placeLanded(x: number, y: number, rotation: number): void {
    this.x = x;
    this.y = y;
    this.finalRotation = rotation;
    this.theta = rotation;
    this.omega = 0;
    this.sprite.rotation = rotation;
    this.land();
  }

  updateIdle(timeAngle: number, dtMs: number): void {
    if (this.state !== 'landed') return;
    const phase = timeAngle + this.breathPhase;
    this.sprite.scale.set(
      this.baseScale * (1 + BREATH_AMP * Math.cos(phase)),
      this.baseScale * (1 + BREATH_AMP * Math.sin(phase))
    );
    if (this.idleConfig) {
      this.updateIdleFx(dtMs);
    }
  }

  private updateIdleFx(dtMs: number): void {
    const cfg = this.idleConfig;
    const container = this.idleFxContainer;
    if (!cfg || !container) return;

    this.idleSpawnAccum += dtMs;
    const interval = cfg.lifeMs / cfg.count;
    while (this.idleSpawnAccum >= interval && this.idleParts.length < cfg.count) {
      this.idleSpawnAccum -= interval;
      this.spawnIdleParticle(cfg, container);
    }
    this.idleSpawnAccum = Math.min(this.idleSpawnAccum, interval);

    const dtSec = dtMs / 1000;
    for (let i = this.idleParts.length - 1; i >= 0; i--) {
      const p = this.idleParts[i];
      p.life -= dtMs;
      if (p.life <= 0) {
        p.sprite.visible = false;
        this.idleFreeSprites.push(p.sprite);
        const last = this.idleParts.length - 1;
        if (i !== last) this.idleParts[i] = this.idleParts[last];
        this.idleParts.pop();
        continue;
      }
      p.vy += cfg.gravity * dtSec;
      p.y += p.vy * dtSec;
      const ratio = Math.max(0, p.life / p.maxLife);
      p.sprite.position.set(p.x, p.y);
      p.sprite.alpha = Math.sin(Math.PI * ratio) * 0.9;
    }
  }

  private spawnIdleParticle(cfg: IdleParticleConfig, container: Container): void {
    const half = this.displaySize * 0.32;
    let sprite = this.idleFreeSprites.pop();
    if (!sprite) {
      sprite = new Sprite(getDotTexture());
      sprite.anchor.set(0.5);
      sprite.eventMode = 'none';
      container.addChild(sprite);
    }
    const size = randRange(cfg.sizeMin, cfg.sizeMax);
    const scale = (size * 2) / 16;
    sprite.tint = cfg.color;
    sprite.blendMode = cfg.blend;
    sprite.scale.set(scale);
    sprite.visible = true;
    const x = randRange(-half, half);
    const y = randRange(-half, half);
    sprite.position.set(x, y);
    sprite.alpha = 0;

    this.idleParts.push({
      sprite,
      x,
      y,
      vy: cfg.speedMax <= 0 ? 0 : -randRange(cfg.speedMin, cfg.speedMax),
      life: cfg.lifeMs * randRange(0.7, 1),
      maxLife: cfg.lifeMs,
      baseScale: scale,
    });
  }

  startCollect(target: { x: number; y: number }): void {
    if (this.state === 'collecting') return;
    this.state = 'collecting';
    this.clearIdleFx();
    this.collectFromX = this.x;
    this.collectFromY = this.y;
    this.collectTargetX = target.x;
    this.collectTargetY = target.y;
    this.collectElapsed = 0;
    this.sprite.scale.set(this.baseScale);
    if (this.glow) {
      this.glow.scale.set(this.glowBaseScale);
      this.glow.alpha = this.glowBaseAlpha;
    }
  }

  updateCollect(dtMs: number): boolean {
    if (this.state !== 'collecting') return false;
    this.collectElapsed += dtMs;
    const t = Math.min(1, this.collectElapsed / this.collectDuration);
    const eased = easeInCubic(t);
    this.x = this.collectFromX + (this.collectTargetX - this.collectFromX) * eased;
    this.y = this.collectFromY + (this.collectTargetY - this.collectFromY) * eased;
    this.sprite.rotation += (dtMs / 1000) * 6;
    const t2 = t * t;
    this.sprite.scale.set(this.baseScale * (1 - t2 * 0.4));
    if (this.glow) {
      this.glow.scale.set(this.glowBaseScale * (1 - t2 * 0.9));
      this.glow.alpha = this.glowBaseAlpha * (1 - t);
    }
    if (t >= 1) {
      this.state = 'entering';
      return true;
    }
    return false;
  }

  override destroy(options?: DestroyOptions): void {
    if (!this.destroyed && this.dropTex) {
      releaseDropTexture(this.dropTex);
    }
    super.destroy(options);
  }
}

const LEAF_VERT = `
in vec2 aPosition;
out vec2 vTextureCoord;

uniform vec4 uInputSize;
uniform vec4 uOutputFrame;
uniform vec4 uOutputTexture;

vec4 filterVertexPosition( void ) {
  vec2 position = aPosition * uOutputFrame.zw + uOutputFrame.xy;
  position.x = position.x * (2.0 / uOutputTexture.x) - 1.0;
  position.y = position.y * (2.0 * uOutputTexture.z / uOutputTexture.y) - uOutputTexture.z;
  return vec4(position, 0.0, 1.0);
}

vec2 filterTextureCoord( void ) {
  return aPosition * (uOutputFrame.zw * uInputSize.zw);
}

void main( void ) {
  gl_Position = filterVertexPosition();
  vTextureCoord = filterTextureCoord();
}
`;

const LEAF_FRAGS: Record<'gold' | 'charged' | 'bomb', string> = {
  gold: `#version 300 es
in vec2 vTextureCoord;
out vec4 finalColor;

uniform sampler2D uTexture;
uniform vec4 uInputSize;
uniform float uTime;

const vec3 GOLD_BASE = vec3(0.882, 0.678, 0.337);
const vec3 GOLD_SHIMMER = vec3(0.973, 0.812, 0.557);
const float BAND_PERIOD = 32.0;
const float BAND_SPEED = 0.75;

void main( void ) {
  vec4 src = texture(uTexture, vTextureCoord);
  if (src.a <= 0.002) { finalColor = src; return; }

  vec2 px = vTextureCoord * uInputSize.xy;
  float line = fract((px.x * 0.5 + px.y) / BAND_PERIOD - uTime * BAND_SPEED);
  float shimmer = smoothstep(0.0, 0.15, line) * (1.0 - smoothstep(0.15, 0.32, line));

  vec3 rgb = src.rgb / max(src.a, 1e-4);
  rgb = rgb * mix(vec3(1.0), GOLD_BASE, 0.65);
  rgb += shimmer * 0.8 * GOLD_SHIMMER;
  finalColor = vec4(rgb * src.a, src.a);
}
`,
  charged: `#version 300 es
in vec2 vTextureCoord;
out vec4 finalColor;

uniform sampler2D uTexture;
uniform vec4 uInputSize;
uniform float uTime;

const vec3 ELEC_COL = vec3(0.478, 0.580, 0.612);
const vec3 ELEC_HIGH = vec3(0.682, 0.843, 0.725);
const float EDGE_RADIUS = 2.0;

float hash( vec2 p ) {
  return fract(sin(dot(p, vec2(41.317, 289.113))) * 43758.5453);
}

void main( void ) {
  vec4 src = texture(uTexture, vTextureCoord);
  if (src.a <= 0.002) { finalColor = src; return; }

  vec2 tx = uInputSize.zw * EDGE_RADIUS;
  float amax = src.a;
  amax = max(amax, texture(uTexture, vTextureCoord + vec2(tx.x, 0.0)).a);
  amax = max(amax, texture(uTexture, vTextureCoord + vec2(-tx.x, 0.0)).a);
  amax = max(amax, texture(uTexture, vTextureCoord + vec2(0.0, tx.y)).a);
  amax = max(amax, texture(uTexture, vTextureCoord + vec2(0.0, -tx.y)).a);
  float edge = smoothstep(0.12, 0.55, amax - src.a);

  float t = uTime * 3.0;
  float pulse = hash(vec2(floor(t * 6.0), 1.73)) * 0.5 + 0.5;
  float band = hash(vec2(floor(vTextureCoord.y * uInputSize.y / 7.0), floor(t * 12.0)));
  float glitch = step(0.82, band) * 0.4;

  vec3 rgb = src.rgb / max(src.a, 1e-4);
  rgb *= mix(vec3(1.0), ELEC_COL, 0.7);
  rgb += ELEC_HIGH * glitch * pulse;
  rgb += ELEC_HIGH * edge * pulse * 0.6;
  finalColor = vec4(rgb * src.a, src.a);
}
`,
  bomb: `#version 300 es
in vec2 vTextureCoord;
out vec4 finalColor;

uniform sampler2D uTexture;
uniform float uTime;

const vec3 BOMB_CORE = vec3(0.937, 0.863, 0.463);
const vec3 BOMB_EDGE = vec3(0.733, 0.475, 0.475);

void main( void ) {
  vec4 src = texture(uTexture, vTextureCoord);
  if (src.a <= 0.002) { finalColor = src; return; }

  float dist = length(vTextureCoord - vec2(0.5));
  float mix_factor = smoothstep(0.05, 0.5, dist);
  float pulse = sin(uTime * 3.0) * 0.1 + 0.9;

  vec3 rgb = src.rgb / max(src.a, 1e-4);
  rgb *= mix(BOMB_CORE, BOMB_EDGE, mix_factor) * pulse;
  finalColor = vec4(rgb * src.a, src.a);
}
`,
};

function createKindFilter(kind: 'gold' | 'charged' | 'bomb'): Filter {
  const filter = new Filter({
    glProgram: new GlProgram({
      name: `leaf-${kind}`,
      vertex: LEAF_VERT,
      fragment: LEAF_FRAGS[kind],
      preferredFragmentPrecision: 'highp',
    }),
    resources: {
      leafTimeUniforms: {
        uTime: { value: 0, type: 'f32' },
      },
    },
  });
  filter.padding = 3;
  return filter;
}

const LAYER_Z: Record<LeafKind | 'collecting', number> = {
  normal: 0,
  charged: 1,
  bomb: 2,
  gold: 3,
  collecting: 4,
};

const SHADER_KINDS: Array<'gold' | 'charged' | 'bomb'> = ['gold', 'charged', 'bomb'];

export class LeafLayerManager {
  private stage: Container;
  private layers: Record<LeafKind, Container>;
  private collectingLayer: Container;
  private filters: Record<'gold' | 'charged' | 'bomb', Filter>;
  private shadersEnabled = true;
  private timeSec = 0;

  constructor(stage: Container, _width: number, _height: number) {
    this.stage = stage;
    this.layers = {
      normal: this.createLayer('normal'),
      charged: this.createLayer('charged'),
      bomb: this.createLayer('bomb'),
      gold: this.createLayer('gold'),
    };
    this.collectingLayer = this.createLayer('collecting');
    this.filters = {
      gold: createKindFilter('gold'),
      charged: createKindFilter('charged'),
      bomb: createKindFilter('bomb'),
    };
  }

  private createLayer(kind: LeafKind | 'collecting'): Container {
    const c = new Container();
    c.sortableChildren = false;
    c.zIndex = LAYER_Z[kind];
    c.eventMode = 'none';
    this.stage.addChild(c);
    return c;
  }

  add(leaf: LeafSprite): void {
    this.layers[leaf.kind].addChild(leaf);
    if (this.shadersEnabled && leaf.kind !== 'normal') {
      leaf.setKindFilter(this.filters[leaf.kind]);
    }
  }

  moveToGold(leaf: LeafSprite): void {
    const goldLayer = this.layers.gold;
    if (leaf.parent !== goldLayer) {
      goldLayer.addChild(leaf);
    }
  }

  moveToCollecting(leaf: LeafSprite): void {
    if (leaf.parent !== this.collectingLayer) {
      this.collectingLayer.addChild(leaf);
    }
  }

  update(dtMs: number): void {
    this.timeSec += dtMs / 1000;
    if (!this.shadersEnabled) return;
    for (const kind of SHADER_KINDS) {
      if (this.layers[kind].children.length === 0 && this.collectingLayer.children.length === 0) {
        continue;
      }
      const uniforms = this.filters[kind].resources.leafTimeUniforms;
      if (uniforms) {
        uniforms.uniforms.uTime = this.timeSec;
      }
    }
  }

  setShadersEnabled(enabled: boolean): void {
    if (this.shadersEnabled === enabled) return;
    this.shadersEnabled = enabled;
    for (const kind of SHADER_KINDS) {
      const f = enabled ? this.filters[kind] : null;
      for (const child of this.layers[kind].children) {
        if (child instanceof LeafSprite) {
          child.setKindFilter(f);
        }
      }
    }
    for (const child of this.collectingLayer.children) {
      if (child instanceof LeafSprite && child.kind !== 'normal') {
        child.setKindFilter(enabled ? this.filters[child.kind] : null);
      }
    }
  }

  destroy(): void {
    for (const kind of SHADER_KINDS) {
      this.filters[kind].destroy();
    }
    for (const kind of Object.keys(this.layers) as LeafKind[]) {
      const layer = this.layers[kind];
      this.stage.removeChild(layer);
      layer.destroy({ children: true });
    }
    this.stage.removeChild(this.collectingLayer);
    this.collectingLayer.destroy({ children: true });
  }
}
