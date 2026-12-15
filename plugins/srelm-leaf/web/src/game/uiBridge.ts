import { reactive } from 'vue';
import {
  DEFAULT_MASTER_VOLUME,
  DEFAULT_PROGRESS_MODE,
  DEFAULT_SHADERS_ENABLED,
  getMasterVolume,
  getProgressBarMode,
  getShadersEnabled,
  ProgressBarMode,
} from './settings';
import type { TutorialSpot } from './tutorial';

export type UpgradeTabKey = 'skills' | 'settings' | 'leaderboard';
export type SrelmConnectionStatus = 'connecting' | 'connected' | 'reconnecting';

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
  masterVolume: number;
  shadersEnabled: boolean;
  intakeRate: number;
  intakeVisible: boolean;
  goldPulseSeq: number;
}>({
  panelOpen: false,
  activeTab: 'skills',
  endShiftModalOpen: false,
  srelmStatus: 'connecting',
  progressBarMode: DEFAULT_PROGRESS_MODE,
  masterVolume: DEFAULT_MASTER_VOLUME,
  shadersEnabled: DEFAULT_SHADERS_ENABLED,
  intakeRate: 0,
  intakeVisible: false,
  goldPulseSeq: 0,
});

export function syncUiSettingsFromStorage(): void {
  uiState.progressBarMode = getProgressBarMode();
  uiState.masterVolume = getMasterVolume();
  uiState.shadersEnabled = getShadersEnabled();
}

const RATE_WINDOW_MS = 1000;
const RATE_HIDE_DELAY_MS = 1000;
const RATE_SMOOTH_MS = 140;
const RATE_FLOOR = 0.05;

export class IntakeTracker {
  private times: number[] = [];
  private zeroSince = 0;
  private lastTick = 0;
  private displayed = 0;
  private lastEmittedRate = -1;
  private lastEmittedVisible = false;

  noteIntake(count = 1): void {
    if (count <= 0) return;
    const now = performance.now();
    for (let i = 0; i < count; i++) {
      this.times.push(now);
    }
  }

  update(): void {
    const now = performance.now();
    const dt = this.lastTick === 0 ? 16.7 : Math.min(64, now - this.lastTick);
    this.lastTick = now;

    const cutoff = now - RATE_WINDOW_MS;
    let drop = 0;
    while (drop < this.times.length && this.times[drop] < cutoff) drop++;
    if (drop > 0) this.times.splice(0, drop);

    const rate = this.times.length;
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
    this.times.length = 0;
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
