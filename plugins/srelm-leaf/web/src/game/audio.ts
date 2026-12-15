const PITCH_MIN = 0.9;
const PITCH_MAX = 1.15;
const MAX_DECODE_CONCURRENCY = 4;
const LEAF_SFX_MIN_INTERVAL_MS = 28;

function clampVolume01(v: number): number {
  if (!Number.isFinite(v)) return 0;
  return Math.max(0, Math.min(1, v));
}

type AudioContextCtor = typeof AudioContext;

let sharedCtx: AudioContext | null = null;
let unlockListenersAttached = false;
const bufferCache = new Map<string, AudioBuffer>();
const inflightLoads = new Map<string, Promise<AudioBuffer | null>>();

interface LoadJob {
  url: string;
  resolve: (buf: AudioBuffer | null) => void;
}
const pendingQueue: LoadJob[] = [];
let activeLoads = 0;

function getAudioContext(): AudioContext | null {
  if (sharedCtx) return sharedCtx;
  if (typeof window === 'undefined') return null;
  const win = window as unknown as {
    AudioContext?: AudioContextCtor;
    webkitAudioContext?: AudioContextCtor;
  };
  const Ctor = win.AudioContext ?? win.webkitAudioContext;
  if (!Ctor) return null;
  try {
    sharedCtx = new Ctor();
    attachUnlockListeners();
    return sharedCtx;
  } catch {
    return null;
  }
}

function resumeSharedContext(): void {
  const ctx = sharedCtx;
  if (ctx && ctx.state === 'suspended') {
    void ctx.resume().catch(() => undefined);
  }
}

function attachUnlockListeners(): void {
  if (unlockListenersAttached || typeof window === 'undefined') return;
  unlockListenersAttached = true;
  const unlock = () => {
    resumeSharedContext();
    if (sharedCtx && sharedCtx.state === 'running') {
      window.removeEventListener('pointerdown', unlock, true);
      window.removeEventListener('keydown', unlock, true);
    }
  };
  window.addEventListener('pointerdown', unlock, { capture: true, passive: true });
  window.addEventListener('keydown', unlock, { capture: true, passive: true });
}

function pumpLoadQueue(): void {
  while (activeLoads < MAX_DECODE_CONCURRENCY && pendingQueue.length > 0) {
    const job = pendingQueue.shift()!;
    activeLoads++;
    void fetchAndDecode(job.url)
      .then(job.resolve)
      .finally(() => {
        activeLoads--;
        pumpLoadQueue();
      });
  }
}

async function fetchAndDecode(url: string): Promise<AudioBuffer | null> {
  const cached = bufferCache.get(url);
  if (cached) return cached;
  const ctx = getAudioContext();
  if (!ctx || typeof fetch === 'undefined') return null;
  try {
    const resp = await fetch(url);
    if (!resp.ok) return null;
    const raw = await resp.arrayBuffer();
    const decoded = await ctx.decodeAudioData(raw);
    bufferCache.set(url, decoded);
    return decoded;
  } catch {
    return null;
  }
}

function loadSharedAudioBuffer(url: string): Promise<AudioBuffer | null> {
  const cached = bufferCache.get(url);
  if (cached) return Promise.resolve(cached);
  const existing = inflightLoads.get(url);
  if (existing) return existing;

  const promise = new Promise<AudioBuffer | null>((resolve) => {
    pendingQueue.push({ url, resolve });
    pumpLoadQueue();
  }).finally(() => {
    inflightLoads.delete(url);
  });
  inflightLoads.set(url, promise);
  return promise;
}

function playDecodedBuffer(url: string, gainVal: number, playbackRate = 1): void {
  if (gainVal <= 0) return;
  const ctx = getAudioContext();
  if (!ctx) return;
  if (ctx.state === 'suspended') {
    void ctx.resume().catch(() => undefined);
  }
  const buf = bufferCache.get(url);
  if (!buf) {
    void loadSharedAudioBuffer(url);
    return;
  }
  try {
    const src = ctx.createBufferSource();
    src.buffer = buf;
    if (playbackRate !== 1) src.playbackRate.value = playbackRate;
    const gain = ctx.createGain();
    gain.gain.value = clampVolume01(gainVal);
    src.connect(gain);
    gain.connect(ctx.destination);
    src.onended = () => {
      src.disconnect();
      gain.disconnect();
    };
    src.start(0);
  } catch {
    // ignore transient audio graph errors
  }
}

export class LeafSoundPool {
  private urls: string[];
  private masterVolume = 0.6;
  private lastPlayMs = 0;
  private disposed = false;

  constructor(urls: string[], _copiesPerSound = 4, masterVolumePercent = 60) {
    this.urls = [...urls];
    this.masterVolume = clampVolume01(masterVolumePercent / 100);
    for (const url of this.urls) {
      void loadSharedAudioBuffer(url);
    }
  }

  setMasterVolume(percent: number): void {
    this.masterVolume = clampVolume01(percent / 100);
  }

  playRandom(): void {
    if (this.disposed || this.masterVolume <= 0 || this.urls.length === 0) return;
    const now = typeof performance !== 'undefined' ? performance.now() : Date.now();
    if (now - this.lastPlayMs < LEAF_SFX_MIN_INTERVAL_MS) return;
    this.lastPlayMs = now;
    const url = this.urls[Math.floor(Math.random() * this.urls.length)];
    if (!url) return;
    const rate = PITCH_MIN + Math.random() * (PITCH_MAX - PITCH_MIN);
    playDecodedBuffer(url, this.masterVolume, rate);
  }

  dispose(): void {
    this.disposed = true;
    this.urls = [];
  }
}

const DEFAULT_MASTER_VOLUME = 60;

export interface UiSoundBankOptions {
  masterVolumePercent?: number;
  poolSize?: number;
  gains?: Record<string, number>;
}

export class UiSoundBank {
  private entries = new Map<string, { url: string; baseGain: number }>();
  private masterVolume: number;
  private disposed = false;

  constructor(sounds: Record<string, string>, opts?: UiSoundBankOptions) {
    this.masterVolume = clampVolume01((opts?.masterVolumePercent ?? DEFAULT_MASTER_VOLUME) / 100);
    const gains = opts?.gains;

    for (const [rawKey, url] of Object.entries(sounds)) {
      const key = rawKey.toLowerCase();
      const baseGain = clampVolume01(gains?.[key] ?? 1);
      this.entries.set(key, { url, baseGain });
      void loadSharedAudioBuffer(url);
    }
  }

  setMasterVolume(percent: number): void {
    this.masterVolume = clampVolume01(percent / 100);
  }

  play(name: string): void {
    if (this.disposed || this.masterVolume <= 0) return;
    const entry = this.entries.get(name.toLowerCase());
    if (!entry) return;
    playDecodedBuffer(entry.url, entry.baseGain * this.masterVolume, 1);
  }

  has(name: string): boolean {
    return this.entries.has(name.toLowerCase());
  }

  dispose(): void {
    this.disposed = true;
    this.entries.clear();
  }
}
