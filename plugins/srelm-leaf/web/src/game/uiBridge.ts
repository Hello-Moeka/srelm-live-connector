import { reactive } from 'vue';
import { leafPaceTracker } from './pace';
import { leafQueue } from './state';
import {
  createDefaultHudLayout,
  CustomDropMode,
  DEFAULT_CUSTOM_DROP_MODE,
  DEFAULT_HUD_FONT_SCALE,
  DEFAULT_HUD_LOCKED,
  DEFAULT_MASTER_VOLUME,
  DEFAULT_PROGRESS_MODE,
  DEFAULT_SHADERS_ENABLED,
  getCustomDropMode,
  getHudFontScale,
  getHudLayout,
  getHudLocked,
  getMasterVolume,
  getProgressBarMode,
  getShadersEnabled,
  HudLayout,
  ProgressBarMode,
} from './settings';
import type { TutorialSpot } from './tutorial';

export type UpgradeTabKey = 'skills' | 'settings' | 'leaderboard';
export type SrelmConnectionStatus = 'connecting' | 'connected' | 'reconnecting';
export type ControlBgStyle = 'dark' | 'checker';

export interface ScreenPoint {
  x: number;
  y: number;
}

export const uiState = reactive<{
  panelOpen: boolean;
  activeTab: UpgradeTabKey;
  endShiftModalOpen: boolean;
  srelmStatus: SrelmConnectionStatus;
  progressBarMode: ProgressBarMode;
  customDropMode: CustomDropMode;
  masterVolume: number;
  shadersEnabled: boolean;
  hudFontScale: number;
  hudLocked: boolean;
  hudLayout: HudLayout;
  hudEditMode: boolean;
  controlMode: boolean;
  controlBgStyle: ControlBgStyle;
  localMuted: boolean;
  intakeRate: number;
  intakeVisible: boolean;
  avgSpeedPerMin: number;
  etaSeconds: number | null;
  goldPulseSeq: number;
  settingsSyncSeq: number;
  customDropsSyncSeq: number;
}>({
  panelOpen: false,
  activeTab: 'skills',
  endShiftModalOpen: false,
  srelmStatus: 'connecting',
  progressBarMode: DEFAULT_PROGRESS_MODE,
  customDropMode: DEFAULT_CUSTOM_DROP_MODE,
  masterVolume: DEFAULT_MASTER_VOLUME,
  shadersEnabled: DEFAULT_SHADERS_ENABLED,
  hudFontScale: DEFAULT_HUD_FONT_SCALE,
  hudLocked: DEFAULT_HUD_LOCKED,
  hudLayout: createDefaultHudLayout(),
  hudEditMode: false,
  controlMode: false,
  controlBgStyle: 'dark',
  localMuted: false,
  intakeRate: 0,
  intakeVisible: false,
  avgSpeedPerMin: 0,
  etaSeconds: null,
  goldPulseSeq: 0,
  settingsSyncSeq: 0,
  customDropsSyncSeq: 0,
});

export function syncUiSettingsFromStorage(): void {
  uiState.progressBarMode = getProgressBarMode();
  uiState.customDropMode = getCustomDropMode();
  uiState.masterVolume = getMasterVolume();
  uiState.shadersEnabled = getShadersEnabled();
  uiState.hudFontScale = getHudFontScale();
  uiState.hudLocked = getHudLocked();
  uiState.hudLayout = getHudLayout();
  uiState.settingsSyncSeq += 1;
}

export function notifyCustomDropsSynced(): void {
  uiState.customDropsSyncSeq += 1;
}

export function syncPaceUiState(nowMs = Date.now()): void {
  const remaining = Math.max(0, leafQueue.state.onScreen + leafQueue.state.pending);
  const snap = leafPaceTracker.snapshot(remaining, nowMs);
  const roundedSpeed = Math.round(snap.avgPerMin * 10) / 10;
  if (uiState.avgSpeedPerMin !== roundedSpeed) {
    uiState.avgSpeedPerMin = roundedSpeed;
  }
  if (uiState.etaSeconds !== snap.etaSeconds) {
    uiState.etaSeconds = snap.etaSeconds;
  }
}

const RATE_WINDOW_MS = 1000;
const RATE_BUCKET_COUNT = 20;
const RATE_BUCKET_MS = RATE_WINDOW_MS / RATE_BUCKET_COUNT;
const RATE_HIDE_DELAY_MS = 1000;
const RATE_SMOOTH_MS = 140;
const RATE_FLOOR = 0.05;

export class IntakeTracker {
  private buckets = new Int32Array(RATE_BUCKET_COUNT);
  private bucketSum = 0;
  private lastBucketIdx = -1;
  private zeroSince = 0;
  private lastTick = 0;
  private displayed = 0;
  private lastEmittedRate = -1;
  private lastEmittedVisible = false;

  private advanceTo(now: number): number {
    const idx = Math.floor(now / RATE_BUCKET_MS);
    if (this.lastBucketIdx < 0) {
      this.lastBucketIdx = idx;
      return idx;
    }
    const delta = idx - this.lastBucketIdx;
    if (delta <= 0) {
      return this.lastBucketIdx;
    }
    if (delta >= RATE_BUCKET_COUNT) {
      this.buckets.fill(0);
      this.bucketSum = 0;
    } else {
      for (let step = 1; step <= delta; step++) {
        const slot = (((this.lastBucketIdx + step) % RATE_BUCKET_COUNT) + RATE_BUCKET_COUNT) % RATE_BUCKET_COUNT;
        this.bucketSum -= this.buckets[slot];
        this.buckets[slot] = 0;
      }
    }
    this.lastBucketIdx = idx;
    return idx;
  }

  noteIntake(count = 1): void {
    if (count <= 0) return;
    const idx = this.advanceTo(performance.now());
    const slot = ((idx % RATE_BUCKET_COUNT) + RATE_BUCKET_COUNT) % RATE_BUCKET_COUNT;
    this.buckets[slot] += count;
    this.bucketSum += count;
  }

  update(): void {
    const now = performance.now();
    const dt = this.lastTick === 0 ? 16.7 : Math.min(64, now - this.lastTick);
    this.lastTick = now;

    this.advanceTo(now);
    const rate = this.bucketSum;
    if (rate === 0 && this.displayed < RATE_FLOOR) {
      this.displayed = 0;
    } else {
      this.displayed += (rate - this.displayed) * Math.min(1, dt / RATE_SMOOTH_MS);
    }

    let visible: boolean;
    if (rate > 0) {
      this.zeroSince = 0;
      visible = true;
    } else {
      if (this.zeroSince === 0) this.zeroSince = now;
      visible = now - this.zeroSince < RATE_HIDE_DELAY_MS;
    }

    const rounded = Math.round(this.displayed * 10) / 10;
    if (rounded !== this.lastEmittedRate) {
      this.lastEmittedRate = rounded;
      uiState.intakeRate = rounded;
    }
    if (visible !== this.lastEmittedVisible) {
      this.lastEmittedVisible = visible;
      uiState.intakeVisible = visible;
    }
  }

  reset(): void {
    this.buckets.fill(0);
    this.bucketSum = 0;
    this.lastBucketIdx = -1;
    this.zeroSince = 0;
    this.lastTick = 0;
    this.displayed = 0;
    this.lastEmittedRate = 0;
    this.lastEmittedVisible = false;
    uiState.intakeRate = 0;
    uiState.intakeVisible = false;
  }
}

let goldTargetGetter: (() => ScreenPoint | null) | null = null;
let goldSpotGetter: (() => TutorialSpot | null) | null = null;
let skillNodeSpotGetter: ((id: string) => TutorialSpot | null) | null = null;

export function registerGoldTargetGetter(fn: (() => ScreenPoint | null) | null): void {
  goldTargetGetter = fn;
}

export function getGoldTarget(): ScreenPoint | null {
  return goldTargetGetter ? goldTargetGetter() : null;
}

export function registerGoldSpotGetter(fn: (() => TutorialSpot | null) | null): void {
  goldSpotGetter = fn;
}

export function getGoldSpot(): TutorialSpot | null {
  return goldSpotGetter ? goldSpotGetter() : null;
}

export function registerSkillNodeSpotGetter(
  fn: ((id: string) => TutorialSpot | null) | null
): void {
  skillNodeSpotGetter = fn;
}

export function getSkillNodeSpot(id: string): TutorialSpot | null {
  return skillNodeSpotGetter ? skillNodeSpotGetter(id) : null;
}
