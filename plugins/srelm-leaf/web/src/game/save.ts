import { clearSaveOnBackend, scheduleStateSync } from '../bridge/persistence';
import { Decimal } from './decimal';
import { progressState } from './skills';
import { leafQueue } from './state';

export const SAVE_STORAGE_KEY = 'srelm-leaf2-save-v1';
export const SAVE_VERSION = 3;

let tutorialDoneFlag = false;

export interface SaveDataV3 {
  version: number;
  gold: string;
  pp: number;
  ppProgress: string;
  shiftCount: number;
  shiftPpEarned: number;
  peakIncomeRate: string;
  levels: Record<string, number>;
  unlockedMax: Record<string, number>;
  unlocks: Record<string, boolean>;
  stats: {
    lifetimeGold: string;
    lifetimeLeaves: number;
    lifetimePp: number;
    shiftGold: string;
  };
  shiftLeaves: number;
  shiftCollected: number;
  audience: Record<string, { name: string; leaves: number }>;
  tutorialDone: boolean;
}

export function buildSavePayload(): SaveDataV3 {
  return {
    version: SAVE_VERSION,
    gold: progressState.gold.toString(),
    pp: progressState.pp,
    ppProgress: progressState.ppProgress.toString(),
    shiftCount: progressState.shiftCount,
    shiftPpEarned: progressState.shiftPpEarned,
    peakIncomeRate: progressState.peakIncomeRate.toString(),
    levels: { ...progressState.levels },
    unlockedMax: { ...progressState.unlockedMax },
    unlocks: { ...progressState.unlocks },
    stats: {
      lifetimeGold: progressState.stats.lifetimeGold.toString(),
      lifetimeLeaves: progressState.stats.lifetimeLeaves,
      lifetimePp: progressState.stats.lifetimePp,
      shiftGold: progressState.stats.shiftGold.toString(),
    },
    shiftLeaves: leafQueue.state.shiftLeaves,
    shiftCollected: leafQueue.state.shiftCollected,
    audience: Object.fromEntries(
      Object.entries(leafQueue.audience).map(([k, v]) => [k, { name: v.name, leaves: v.leaves }])
    ),
    tutorialDone: tutorialDoneFlag,
  };
}

export function parseSavePayload(raw: string | null): SaveDataV3 | null {
  if (!raw) return null;
  try {
    const parsed = JSON.parse(raw) as Partial<SaveDataV3>;
    if (parsed.version !== SAVE_VERSION || typeof parsed.gold !== 'string' || typeof parsed.pp !== 'number') {
      return null;
    }
    return parsed as SaveDataV3;
  } catch {
    return null;
  }
}

export function applySavePayload(data: SaveDataV3): void {
  progressState.gold = new Decimal(data.gold);
  progressState.pp = data.pp ?? 0;
  progressState.ppProgress = new Decimal(data.ppProgress ?? 0);
  progressState.shiftCount = data.shiftCount ?? 0;
  progressState.shiftPpEarned = data.shiftPpEarned ?? 0;
  progressState.peakIncomeRate = new Decimal(data.peakIncomeRate ?? 0);

  for (const id of Object.keys(progressState.levels)) {
    progressState.levels[id] = data.levels?.[id] ?? 0;
    progressState.unlockedMax[id] = data.unlockedMax?.[id] ?? data.levels?.[id] ?? 0;
  }
  for (const id of Object.keys(progressState.unlocks)) {
    progressState.unlocks[id] = data.unlocks?.[id] ?? false;
  }
  progressState.unlocks.autoPick = true;

  progressState.stats.lifetimeGold = new Decimal(data.stats?.lifetimeGold ?? 0);
  progressState.stats.lifetimeLeaves = data.stats?.lifetimeLeaves ?? 0;
  progressState.stats.lifetimePp = data.stats?.lifetimePp ?? 0;
  progressState.stats.shiftGold = new Decimal(data.stats?.shiftGold ?? 0);

  leafQueue.state.shiftLeaves = data.shiftLeaves ?? 0;
  leafQueue.state.shiftCollected = data.shiftCollected ?? 0;

  for (const key of Object.keys(leafQueue.audience)) {
    delete leafQueue.audience[key];
  }
  if (data.audience) {
    for (const [k, v] of Object.entries(data.audience)) {
      leafQueue.audience[k] = {
        name: v.name ?? '匿名观众',
        leaves: v.leaves ?? 0,
      };
    }
  }

  tutorialDoneFlag = data.tutorialDone === true;
}

export function hasLocalSave(): boolean {
  try {
    return parseSavePayload(localStorage.getItem(SAVE_STORAGE_KEY)) !== null;
  } catch {
    return false;
  }
}

export function loadSaveFromStorage(): boolean {
  try {
    const data = parseSavePayload(localStorage.getItem(SAVE_STORAGE_KEY));
    if (!data) return false;
    applySavePayload(data);
    return true;
  } catch {
    return false;
  }
}

export function saveToStorage(): void {
  const payload = buildSavePayload();
  try {
    localStorage.setItem(SAVE_STORAGE_KEY, JSON.stringify(payload));
  } catch {
    // ignore storage quota errors
  }
  scheduleStateSync({ save: payload });
}

export async function clearSaveStorage(): Promise<void> {
  try {
    localStorage.removeItem(SAVE_STORAGE_KEY);
  } catch {
    // ignore
  }
  await clearSaveOnBackend();
}

export function isTutorialDone(): boolean {
  return tutorialDoneFlag;
}

export function syncTutorialDoneFromStorage(): void {
  try {
    const raw = localStorage.getItem(SAVE_STORAGE_KEY);
    tutorialDoneFlag = raw ? JSON.parse(raw)?.tutorialDone === true : false;
  } catch {
    tutorialDoneFlag = false;
  }
}

export function markTutorialDone(): void {
  if (!tutorialDoneFlag) {
    tutorialDoneFlag = true;
    saveToStorage();
  }
}

export function resetTutorialDoneFlag(): void {
  tutorialDoneFlag = false;
}

export function resetProgressState(): void {
  progressState.gold = new Decimal(0);
  progressState.pp = 0;
  progressState.ppProgress = new Decimal(0);
  progressState.shiftCount = 0;
  progressState.shiftPpEarned = 0;
  progressState.peakIncomeRate = new Decimal(0);
  for (const id of Object.keys(progressState.levels)) {
    progressState.levels[id] = 0;
    progressState.unlockedMax[id] = 0;
  }
  for (const id of Object.keys(progressState.unlocks)) {
    progressState.unlocks[id] = false;
  }
  progressState.unlocks.autoPick = true;
  progressState.stats.lifetimeGold = new Decimal(0);
  progressState.stats.lifetimeLeaves = 0;
  progressState.stats.lifetimePp = 0;
  progressState.stats.shiftGold = new Decimal(0);
}
