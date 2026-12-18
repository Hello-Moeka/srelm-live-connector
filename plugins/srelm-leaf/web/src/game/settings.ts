import { scheduleStateSync } from '../bridge/persistence';

export type ProgressBarMode = 'none' | 'bar' | 'count' | 'both';
export type CustomDropMode = 'replace' | 'mix' | 'customOnly';
export type IncomingEventKind = 'gift' | 'superchat' | 'guard' | string;

export const SETTINGS_STORAGE_KEY = 'srelm-leaf2-settings-v1';
export const DEFAULT_PROGRESS_MODE: ProgressBarMode = 'both';
export const PROGRESS_MODES: ProgressBarMode[] = ['none', 'bar', 'count', 'both'];
export const DEFAULT_CUSTOM_DROP_MODE: CustomDropMode = 'replace';
export const CUSTOM_DROP_MODES: CustomDropMode[] = ['replace', 'mix', 'customOnly'];
export const DEFAULT_MASTER_VOLUME = 60;
export const DEFAULT_SHADERS_ENABLED = true;

export const WILDCARD_TOKEN = '*';
export const GUARD_ALIASES = ['大航海', '航海'];
export const GUARD_LEVEL_NAMES: Record<number, string> = {
  3: '舰长',
  2: '提督',
  1: '总督',
};

export function normalizeProgressMode(mode: unknown): ProgressBarMode {
  return typeof mode === 'string' && PROGRESS_MODES.includes(mode as ProgressBarMode)
    ? (mode as ProgressBarMode)
    : DEFAULT_PROGRESS_MODE;
}

export function normalizeCustomDropMode(mode: unknown): CustomDropMode {
  return typeof mode === 'string' && CUSTOM_DROP_MODES.includes(mode as CustomDropMode)
    ? (mode as CustomDropMode)
    : DEFAULT_CUSTOM_DROP_MODE;
}

const settingsState = {
  giftFilterRaw: WILDCARD_TOKEN,
  progressBarMode: DEFAULT_PROGRESS_MODE as ProgressBarMode,
  customDropMode: DEFAULT_CUSTOM_DROP_MODE as CustomDropMode,
  masterVolume: DEFAULT_MASTER_VOLUME,
  shadersEnabled: DEFAULT_SHADERS_ENABLED,
};

export function normalizeMasterVolume(volume: unknown): number {
  if (typeof volume !== 'number' || !Number.isFinite(volume)) return DEFAULT_MASTER_VOLUME;
  return Math.max(0, Math.min(100, Math.round(volume)));
}

let cachedRaw: string | null = null;
let cachedFilterSet: Set<string> | null = null;

export function getGiftFilterRaw(): string {
  return settingsState.giftFilterRaw;
}

export function normalizeToken(value: string): string {
  return value.trim().toLowerCase();
}

export function eventMatchTokens(
  kind: IncomingEventKind,
  giftName?: string,
  guardLevel?: number,
  blindGiftName?: string
): string[] {
  if (kind === 'gift') {
    const out: string[] = [];
    if (giftName) out.push(normalizeToken(giftName));
    if (blindGiftName) out.push(normalizeToken(blindGiftName));
    return out;
  }
  if (kind === 'superchat') {
    return [normalizeToken('SC')];
  }
  if (kind === 'guard') {
    const out = GUARD_ALIASES.map((a) => normalizeToken(a));
    const levelLabel = guardLevel === undefined ? undefined : GUARD_LEVEL_NAMES[guardLevel];
    if (levelLabel !== undefined) out.push(normalizeToken(levelLabel));
    return out;
  }
  return [];
}

export function parseGiftWhitelist(raw = settingsState.giftFilterRaw): Set<string> | null {
  if (raw === cachedRaw) return cachedFilterSet;
  const parts = raw
    .split(/[,，]/)
    .map(normalizeToken)
    .filter((s) => s.length > 0);
  const set = parts.length === 0 || parts.includes(WILDCARD_TOKEN) ? null : new Set(parts);
  cachedRaw = raw;
  cachedFilterSet = set;
  return set;
}

export function matchesPresetWhitelist(
  kind: IncomingEventKind,
  giftName?: string,
  guardLevel?: number,
  blindGiftName?: string
): boolean {
  const whitelist = parseGiftWhitelist();
  if (whitelist === null) return true;
  if (kind === 'gift' || kind === 'superchat' || kind === 'guard') {
    return eventMatchTokens(kind, giftName, guardLevel, blindGiftName).some((tok) =>
      whitelist.has(tok)
    );
  }
  return true;
}

export function setGiftFilterRaw(raw: string): void {
  if (settingsState.giftFilterRaw !== raw) {
    settingsState.giftFilterRaw = raw;
    cachedRaw = null;
    cachedFilterSet = null;
    saveSettingsToStorage();
  }
}

export function getGiftFilterPreview(): string {
  return parseGiftWhitelist() === null ? `所有礼物（${WILDCARD_TOKEN}）` : settingsState.giftFilterRaw.trim();
}

export function getProgressBarMode(): ProgressBarMode {
  return settingsState.progressBarMode;
}

export function setProgressBarMode(mode: ProgressBarMode): void {
  const next = normalizeProgressMode(mode);
  if (settingsState.progressBarMode !== next) {
    settingsState.progressBarMode = next;
    saveSettingsToStorage();
  }
}

export function getMasterVolume(): number {
  return settingsState.masterVolume;
}

export function setMasterVolume(volume: number): void {
  const next = normalizeMasterVolume(volume);
  if (settingsState.masterVolume !== next) {
    settingsState.masterVolume = next;
    saveSettingsToStorage();
  }
}

export function getShadersEnabled(): boolean {
  return settingsState.shadersEnabled;
}

export function setShadersEnabled(enabled: boolean): void {
  const next = Boolean(enabled);
  if (settingsState.shadersEnabled !== next) {
    settingsState.shadersEnabled = next;
    saveSettingsToStorage();
  }
}

export function getCustomDropMode(): CustomDropMode {
  return settingsState.customDropMode;
}

export function setCustomDropMode(mode: CustomDropMode): void {
  const next = normalizeCustomDropMode(mode);
  if (settingsState.customDropMode !== next) {
    settingsState.customDropMode = next;
    saveSettingsToStorage();
  }
}

export interface SettingsSnapshot {
  giftFilterRaw: string;
  progressBarMode: ProgressBarMode;
  customDropMode: CustomDropMode;
  masterVolume: number;
  shadersEnabled: boolean;
}

export function getSettingsSnapshot(): SettingsSnapshot {
  return {
    giftFilterRaw: settingsState.giftFilterRaw,
    progressBarMode: settingsState.progressBarMode,
    customDropMode: settingsState.customDropMode,
    masterVolume: settingsState.masterVolume,
    shadersEnabled: settingsState.shadersEnabled,
  };
}

export function hasLocalSettings(): boolean {
  try {
    return Boolean(localStorage.getItem(SETTINGS_STORAGE_KEY));
  } catch {
    return false;
  }
}

export function applySettingsData(rawData: unknown): void {
  if (!rawData || typeof rawData !== 'object') return;
  const data = rawData as {
    giftFilterRaw?: unknown;
    progressBarMode?: unknown;
    customDropMode?: unknown;
    masterVolume?: unknown;
    shadersEnabled?: unknown;
  };
  if (typeof data.giftFilterRaw === 'string') {
    settingsState.giftFilterRaw = data.giftFilterRaw;
    cachedRaw = null;
    cachedFilterSet = null;
  }
  if (data.progressBarMode !== undefined) {
    settingsState.progressBarMode = normalizeProgressMode(data.progressBarMode);
  }
  if (data.customDropMode !== undefined) {
    settingsState.customDropMode = normalizeCustomDropMode(data.customDropMode);
  }
  if (data.masterVolume !== undefined) {
    settingsState.masterVolume = normalizeMasterVolume(data.masterVolume);
  }
  if (typeof data.shadersEnabled === 'boolean') {
    settingsState.shadersEnabled = data.shadersEnabled;
  }
}

export function loadSettingsFromStorage(): void {
  try {
    const raw = localStorage.getItem(SETTINGS_STORAGE_KEY);
    if (!raw) return;
    applySettingsData(JSON.parse(raw));
  } catch {
    // ignore
  }
}

export function saveSettingsToStorage(): void {
  const snapshot = getSettingsSnapshot();
  try {
    localStorage.setItem(SETTINGS_STORAGE_KEY, JSON.stringify(snapshot));
  } catch {
    // ignore
  }
  scheduleStateSync({ settings: snapshot });
}
