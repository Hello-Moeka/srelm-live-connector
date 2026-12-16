import { Container, DestroyOptions, Filter, GlProgram, Rectangle, Sprite, Texture } from 'pixi.js';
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
  if (typeof document === 'undefined') return Texture.EMPTY;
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
  if (typeof document === 'undefined') return Texture.EMPTY;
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
const MAX_IDLE_PARTICLES = 320;
const FILTER_AREA_THRESHOLD = 24;

interface IdleParticleConfig {
  color: number;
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
  blend: 'add' | 'normal';
  x: number;
  y: number;
  vy: number;
  gravity: number;
  life: number;
  maxLife: number;
}

interface GlowBinding {
  sprite: Sprite;
  baseScale: number;
  baseAlpha: number;
}

export class LeafSprite extends Sprite {
  private state: 'entering' | 'landed' | 'collecting' = 'entering';
  private _kind: LeafKind;
  private readonly _dropId: string | null;
  private readonly _presetIndex: number;
  private dropTex: Texture | null;
  private baseScale: number;
  readonly displaySizePx: number;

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
  private _collectProgress = 0;
  private breathPhase = 0;

  constructor(spec: LeafTextureSpec, kind: LeafKind = 'normal') {
    super(spec.texture);
    this._kind = kind;
    this._dropId = spec.dropId ?? null;
    this._presetIndex = spec.dropId ? -1 : (spec.presetIndex ?? 0);
    this.dropTex = spec.dropId ? retainDropTexture(spec.dropId) : null;
    this.anchor.set(0.5);
    this.baseScale = spec.texture.width > 0 ? spec.displaySize / spec.texture.width : 1;
    this.displaySizePx = spec.displaySize;
    this.scale.set(this.baseScale);
    this.breathPhase = randRange(0, Math.PI * 2);
    this.tint = KIND_VISUALS[this._kind].tint;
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
    return this.state === 'entering' ? this.finalRotation : this.rotation;
  }

  get stateNow(): 'entering' | 'landed' | 'collecting' {
    return this.state;
  }

  get collectProgress(): number {
    return this._collectProgress;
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

  goldify(): void {
    if (this._kind !== 'gold') {
      this._kind = 'gold';
      this.tint = KIND_VISUALS.gold.tint;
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
    this.rotation = this.theta;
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
    this.rotation = this.theta;

    if (t >= 1) {
      this.land();
    }
  }

  land(): void {
    this.state = 'landed';
    this.scale.set(this.baseScale);
  }

  placeLanded(x: number, y: number, rotation: number): void {
    this.x = x;
    this.y = y;
    this.finalRotation = rotation;
    this.theta = rotation;
    this.omega = 0;
    this.rotation = rotation;
    this.land();
  }

  updateIdle(timeAngle: number, _dtMs?: number): void {
    if (this.state !== 'landed') return;
    const phase = timeAngle + this.breathPhase;
    this.scale.set(
      this.baseScale * (1 + BREATH_AMP * Math.cos(phase)),
      this.baseScale * (1 + BREATH_AMP * Math.sin(phase))
    );
  }

  startCollect(target: { x: number; y: number }): void {
    if (this.state === 'collecting') return;
    this.state = 'collecting';
    this.collectFromX = this.x;
    this.collectFromY = this.y;
    this.collectTargetX = target.x;
    this.collectTargetY = target.y;
    this.collectElapsed = 0;
    this._collectProgress = 0;
    this.scale.set(this.baseScale);
  }

  updateCollect(dtMs: number): boolean {
    if (this.state !== 'collecting') return false;
    this.collectElapsed += dtMs;
    const t = Math.min(1, this.collectElapsed / this.collectDuration);
    this._collectProgress = t;
    const eased = easeInCubic(t);
    this.x = this.collectFromX + (this.collectTargetX - this.collectFromX) * eased;
    this.y = this.collectFromY + (this.collectTargetY - this.collectFromY) * eased;
    this.rotation += (dtMs / 1000) * 6;
    const t2 = t * t;
    this.scale.set(this.baseScale * (1 - t2 * 0.4));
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
uniform vec4 uInputSize;
uniform float uTime;

const vec3 BOMB_CORE = vec3(0.937, 0.863, 0.463);
const vec3 BOMB_EDGE = vec3(0.733, 0.475, 0.475);
const float EDGE_RADIUS = 3.0;

void main( void ) {
  vec4 src = texture(uTexture, vTextureCoord);
  if (src.a <= 0.002) { finalColor = src; return; }

  vec2 tx = uInputSize.zw * EDGE_RADIUS;
  float amin = src.a;
  amin = min(amin, texture(uTexture, vTextureCoord + vec2(tx.x, 0.0)).a);
  amin = min(amin, texture(uTexture, vTextureCoord + vec2(-tx.x, 0.0)).a);
  amin = min(amin, texture(uTexture, vTextureCoord + vec2(0.0, tx.y)).a);
  amin = min(amin, texture(uTexture, vTextureCoord + vec2(0.0, -tx.y)).a);
  float mix_factor = smoothstep(0.05, 0.75, 1.0 - amin);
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

const LAYER_Z = {
  normal: 0,
  glow: 1,
  charged: 2,
  bomb: 3,
  gold: 4,
  idleNormal: 5,
  idleAdd: 6,
  collecting: 7,
} as const;

const SHADER_KINDS: Array<'gold' | 'charged' | 'bomb'> = ['gold', 'charged', 'bomb'];

export class LeafLayerManager {
  private stage: Container;
  private layers: Record<LeafKind, Container>;
  private glowLayer: Container;
  private idleNormalLayer: Container;
  private idleAddLayer: Container;
  private collectingLayer: Container;
  private filters: Record<'gold' | 'charged' | 'bomb', Filter>;
  private shadersEnabled = true;
  private timeSec = 0;
  private screenRect: Rectangle;

  private leafGlowMap = new Map<LeafSprite, GlowBinding>();
  private glowPool: Sprite[] = [];

  private idleParts: IdleParticle[] = [];
  private idlePoolNormal: Sprite[] = [];
  private idlePoolAdd: Sprite[] = [];
  private idleCursor = 0;
  private idleSpawnAccum = 0;

  constructor(
    stage: Container,
    width: number,
    height: number,
    filterFactory: (kind: 'gold' | 'charged' | 'bomb') => Filter = createKindFilter
  ) {
    this.stage = stage;
    this.screenRect = new Rectangle(0, 0, Math.max(1, width), Math.max(1, height));
    this.layers = {
      normal: this.createLayer(LAYER_Z.normal),
      charged: this.createLayer(LAYER_Z.charged),
      bomb: this.createLayer(LAYER_Z.bomb),
      gold: this.createLayer(LAYER_Z.gold),
    };
    this.glowLayer = this.createLayer(LAYER_Z.glow);
    this.idleNormalLayer = this.createLayer(LAYER_Z.idleNormal);
    this.idleAddLayer = this.createLayer(LAYER_Z.idleAdd);
    this.collectingLayer = this.createLayer(LAYER_Z.collecting);
    this.filters = {
      gold: filterFactory('gold'),
      charged: filterFactory('charged'),
      bomb: filterFactory('bomb'),
    };
  }

  private createLayer(zIndex: number): Container {
    const c = new Container();
    c.sortableChildren = false;
    c.zIndex = zIndex;
    c.eventMode = 'none';
    this.stage.addChild(c);
    return c;
  }

  resize(width: number, height: number): void {
    this.screenRect.width = Math.max(1, width);
    this.screenRect.height = Math.max(1, height);
    this.syncAllLayerFilters();
  }

  private syncLayerFilter(kind: 'gold' | 'charged' | 'bomb'): void {
    const layer = this.layers[kind];
    const count = layer.children.length;
    if (!this.shadersEnabled || count === 0) {
      if (layer.filters !== null) layer.filters = null;
      if (layer.filterArea !== undefined) layer.filterArea = undefined;
      return;
    }
    const want = this.filters[kind];
    if (!layer.filters || layer.filters[0] !== want) {
      layer.filters = [want];
    }
    const wantArea = count > FILTER_AREA_THRESHOLD ? this.screenRect : undefined;
    if (layer.filterArea !== wantArea) {
      layer.filterArea = wantArea;
    }
  }

  private syncAllLayerFilters(): void {
    for (const kind of SHADER_KINDS) {
      this.syncLayerFilter(kind);
    }
  }

  private assignGlow(leaf: LeafSprite): void {
    const vis = KIND_VISUALS[leaf.kind];
    if (vis.glowScale <= 0) {
      this.releaseGlow(leaf);
      return;
    }
    let binding = this.leafGlowMap.get(leaf);
    if (!binding) {
      let sprite = this.glowPool.pop();
      if (!sprite) {
        sprite = new Sprite(getGlowTexture());
        sprite.anchor.set(0.5);
        sprite.blendMode = 'add';
        sprite.eventMode = 'none';
        this.glowLayer.addChild(sprite);
      }
      binding = { sprite, baseScale: 1, baseAlpha: 0 };
      this.leafGlowMap.set(leaf, binding);
    }
    binding.baseScale = (leaf.displaySizePx * vis.glowScale) / 128;
    binding.baseAlpha = vis.glowAlpha;
    binding.sprite.tint = vis.glow;
    binding.sprite.alpha = binding.baseAlpha;
    binding.sprite.scale.set(binding.baseScale);
    binding.sprite.position.set(leaf.x, leaf.y);
    binding.sprite.visible = true;
  }

  private releaseGlow(leaf: LeafSprite): void {
    const binding = this.leafGlowMap.get(leaf);
    if (!binding) return;
    this.leafGlowMap.delete(leaf);
    binding.sprite.visible = false;
    this.glowPool.push(binding.sprite);
  }

  add(leaf: LeafSprite): void {
    this.layers[leaf.kind].addChild(leaf);
    if (leaf.kind !== 'normal') {
      this.assignGlow(leaf);
      this.syncLayerFilter(leaf.kind);
    }
  }

  syncLeafGlow(leaf: LeafSprite): void {
    const binding = this.leafGlowMap.get(leaf);
    if (!binding) return;
    binding.sprite.position.set(leaf.x, leaf.y);
    if (leaf.stateNow === 'collecting') {
      const t = leaf.collectProgress;
      const t2 = t * t;
      binding.sprite.scale.set(binding.baseScale * (1 - t2 * 0.9));
      binding.sprite.alpha = binding.baseAlpha * (1 - t);
    }
  }

  onLeafGoldified(leaf: LeafSprite): void {
    if (leaf.stateNow !== 'collecting' && leaf.parent !== this.layers.gold) {
      this.layers.gold.addChild(leaf);
      this.syncAllLayerFilters();
    }
    this.assignGlow(leaf);
  }

  moveToGold(leaf: LeafSprite): void {
    const goldLayer = this.layers.gold;
    if (leaf.parent !== goldLayer) {
      goldLayer.addChild(leaf);
      this.syncAllLayerFilters();
    }
  }

  moveToCollecting(leaf: LeafSprite): void {
    if (leaf.parent !== this.collectingLayer) {
      this.collectingLayer.addChild(leaf);
      this.syncAllLayerFilters();
    }
  }

  remove(leaf: LeafSprite): void {
    this.releaseGlow(leaf);
    const parent = leaf.parent;
    if (parent) {
      parent.removeChild(leaf);
      this.syncAllLayerFilters();
    }
  }

  getActiveIdleParticleCount(): number {
    return this.idleParts.length;
  }

  getLayerFilterCount(kind: 'gold' | 'charged' | 'bomb'): number {
    return this.layers[kind].filters?.length ?? 0;
  }

  update(dtMs: number, specialLanded: readonly LeafSprite[] = []): void {
    this.timeSec += dtMs / 1000;
    if (this.shadersEnabled) {
      for (const kind of SHADER_KINDS) {
        if (this.layers[kind].children.length === 0) continue;
        const uniforms = this.filters[kind].resources.leafTimeUniforms;
        if (uniforms) {
          uniforms.uniforms.uTime = this.timeSec;
        }
      }
    }
    this.updateIdleParticles(dtMs, specialLanded);
  }

  private updateIdleParticles(dtMs: number, specialLanded: readonly LeafSprite[]): void {
    const dtSec = dtMs / 1000;
    for (let i = this.idleParts.length - 1; i >= 0; i--) {
      const p = this.idleParts[i];
      p.life -= dtMs;
      if (p.life <= 0) {
        p.sprite.visible = false;
        if (p.blend === 'add') {
          this.idlePoolAdd.push(p.sprite);
        } else {
          this.idlePoolNormal.push(p.sprite);
        }
        const last = this.idleParts.length - 1;
        if (i !== last) this.idleParts[i] = this.idleParts[last];
        this.idleParts.pop();
        continue;
      }
      p.vy += p.gravity * dtSec;
      p.y += p.vy * dtSec;
      const ratio = Math.max(0, p.life / p.maxLife);
      p.sprite.position.set(p.x, p.y);
      p.sprite.alpha = Math.sin(Math.PI * ratio) * 0.9;
    }

    const specialCount = specialLanded.length;
    if (specialCount === 0 || this.idleParts.length >= MAX_IDLE_PARTICLES) {
      this.idleSpawnAccum = 0;
      return;
    }

    const ratePerSec = Math.min(specialCount * 8, 240);
    this.idleSpawnAccum += dtSec * ratePerSec;
    const toSpawn = Math.min(
      Math.floor(this.idleSpawnAccum),
      MAX_IDLE_PARTICLES - this.idleParts.length,
      24
    );
    if (toSpawn <= 0) return;
    this.idleSpawnAccum -= toSpawn;

    for (let i = 0; i < toSpawn; i++) {
      const leaf = specialLanded[this.idleCursor % specialCount];
      this.idleCursor = (this.idleCursor + 1) % specialCount;
      if (!leaf || leaf.stateNow !== 'landed') continue;
      const cfg = IDLE_PARTICLE_CONFIGS[leaf.kind];
      if (!cfg) continue;
      this.spawnIdleParticle(leaf, cfg);
    }
  }

  private spawnIdleParticle(leaf: LeafSprite, cfg: IdleParticleConfig): void {
    const pool = cfg.blend === 'add' ? this.idlePoolAdd : this.idlePoolNormal;
    const targetLayer = cfg.blend === 'add' ? this.idleAddLayer : this.idleNormalLayer;
    let sprite = pool.pop();
    if (!sprite) {
      sprite = new Sprite(getDotTexture());
      sprite.anchor.set(0.5);
      sprite.blendMode = cfg.blend;
      sprite.eventMode = 'none';
      targetLayer.addChild(sprite);
    }
    const half = leaf.displaySizePx * 0.32;
    const size = randRange(cfg.sizeMin, cfg.sizeMax);
    const scale = (size * 2) / 16;
    const x = leaf.x + randRange(-half, half);
    const y = leaf.y + randRange(-half, half);
    sprite.tint = cfg.color;
    sprite.scale.set(scale);
    sprite.position.set(x, y);
    sprite.alpha = 0;
    sprite.visible = true;

    this.idleParts.push({
      sprite,
      blend: cfg.blend,
      x,
      y,
      vy: cfg.speedMax <= 0 ? 0 : -randRange(cfg.speedMin, cfg.speedMax),
      gravity: cfg.gravity,
      life: cfg.lifeMs * randRange(0.7, 1),
      maxLife: cfg.lifeMs,
    });
  }

  clearEffects(): void {
    for (const p of this.idleParts) {
      p.sprite.visible = false;
      if (p.blend === 'add') {
        this.idlePoolAdd.push(p.sprite);
      } else {
        this.idlePoolNormal.push(p.sprite);
      }
    }
    this.idleParts.length = 0;
    this.idleSpawnAccum = 0;
  }

  setShadersEnabled(enabled: boolean): void {
    if (this.shadersEnabled === enabled) return;
    this.shadersEnabled = enabled;
    this.syncAllLayerFilters();
  }

  destroy(): void {
    this.clearEffects();
    this.leafGlowMap.clear();
    this.glowPool.length = 0;
    this.idlePoolNormal.length = 0;
    this.idlePoolAdd.length = 0;
    for (const kind of SHADER_KINDS) {
      this.filters[kind].destroy();
    }
    for (const kind of Object.keys(this.layers) as LeafKind[]) {
      const layer = this.layers[kind];
      this.stage.removeChild(layer);
      layer.destroy({ children: true });
    }
    this.stage.removeChild(this.glowLayer);
    this.glowLayer.destroy({ children: true });
    this.stage.removeChild(this.idleNormalLayer);
    this.idleNormalLayer.destroy({ children: true });
    this.stage.removeChild(this.idleAddLayer);
    this.idleAddLayer.destroy({ children: true });
    this.stage.removeChild(this.collectingLayer);
    this.collectingLayer.destroy({ children: true });
  }
}
