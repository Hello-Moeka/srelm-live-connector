import { scheduleStateSync } from '../bridge/persistence';
import {
  eventMatchTokens,
  getCustomDropMode,
  IncomingEventKind,
  matchesPresetWhitelist,
} from './settings';
import { DropPoolSpec } from './state';

export const CUSTOM_DROPS_STORAGE_KEY = 'srelm-leaf2-custom-drops-v1';
export const CUSTOM_WILDCARD = '*';

export interface CustomDropItem {
  id: string;
  label: string;
  triggersRaw: string;
}

const dropsState: { drops: CustomDropItem[] } = {
  drops: [],
};

let versionCounter = 0;
const MAX_TRIGGER_CACHE_SIZE = 256;
const triggerCache = new Map<string, Set<string> | null>();

function parseTriggers(raw: string): Set<string> | null {
  const cached = triggerCache.get(raw);
  if (cached !== undefined) return cached;
  const parts = raw
    .split(/[,，]/)
    .map((s) => s.trim().toLowerCase())
    .filter((s) => s.length > 0);
  const set = parts.length === 0 || parts.includes(CUSTOM_WILDCARD) ? null : new Set(parts);
  if (triggerCache.size >= MAX_TRIGGER_CACHE_SIZE) {
    const oldestKey = triggerCache.keys().next().value;
    if (oldestKey !== undefined) triggerCache.delete(oldestKey);
  }
  triggerCache.set(raw, set);
  return set;
}

export function getCustomDrops(): CustomDropItem[] {
  return dropsState.drops;
}

export function getCustomDropsVersion(): number {
  return versionCounter;
}

export function matchCustomDrops(
  kind: IncomingEventKind,
  giftName?: string,
  guardLevel?: number,
  blindGiftName?: string
): CustomDropItem[] {
  if (dropsState.drops.length === 0) return [];
  const tokens = eventMatchTokens(kind, giftName, guardLevel, blindGiftName);
  const matched: CustomDropItem[] = [];
  for (const drop of dropsState.drops) {
    const triggers = parseTriggers(drop.triggersRaw);
    if (triggers === null || tokens.some((tok) => triggers.has(tok))) {
      matched.push(drop);
    }
  }
  return matched;
}

export function resolveDropPoolForEvent(
  kind: IncomingEventKind,
  giftName?: string,
  guardLevel?: number,
  blindGiftName?: string
): DropPoolSpec | null {
  const mode = getCustomDropMode();
  const custom = matchCustomDrops(kind, giftName, guardLevel, blindGiftName);
  let usePresets: boolean;
  if (mode === 'customOnly') {
    usePresets = false;
  } else if (mode === 'replace') {
    usePresets =
      custom.length === 0 && matchesPresetWhitelist(kind, giftName, guardLevel, blindGiftName);
  } else {
    usePresets = matchesPresetWhitelist(kind, giftName, guardLevel, blindGiftName);
  }
  if (!usePresets && custom.length === 0) return null;
  return {
    usePresets,
    customIds: custom.map((item) => item.id),
  };
}

export function addCustomDrop(item: CustomDropItem): void {
  dropsState.drops.push(item);
  bumpCustomDropsVersion();
}

export function removeCustomDrop(id: string): void {
  const idx = dropsState.drops.findIndex((d) => d.id === id);
  if (idx >= 0) {
    const removed = dropsState.drops[idx];
    triggerCache.delete(removed.triggersRaw);
    dropsState.drops.splice(idx, 1);
    bumpCustomDropsVersion();
  }
}

export function updateCustomDropTriggers(id: string, triggersRaw: string): void {
  const item = dropsState.drops.find((d) => d.id === id);
  if (item && item.triggersRaw !== triggersRaw) {
    triggerCache.delete(item.triggersRaw);
    item.triggersRaw = triggersRaw;
    bumpCustomDropsVersion();
  }
}

export function generateDropId(): string {
  const cryptoObj = globalThis.crypto;
  if (cryptoObj && typeof cryptoObj.randomUUID === 'function') {
    return cryptoObj.randomUUID();
  }
  return `d${Date.now().toString(36)}${Math.random().toString(36).slice(2, 10)}`;
}

function bumpCustomDropsVersion(): void {
  versionCounter++;
  saveCustomDropsToStorage();
}

export function applyCustomDropsData(arr: unknown): void {
  if (!Array.isArray(arr)) return;
  dropsState.drops = arr
    .filter(
      (d): d is CustomDropItem =>
        !!d &&
        typeof d.id === 'string' &&
        typeof d.label === 'string' &&
        typeof d.triggersRaw === 'string'
    )
    .map((d) => ({
      id: d.id,
      label: d.label,
      triggersRaw: d.triggersRaw,
    }));
  triggerCache.clear();
  versionCounter++;
}

export function loadCustomDropsFromStorage(): void {
  try {
    const raw = localStorage.getItem(CUSTOM_DROPS_STORAGE_KEY);
    if (!raw) return;
    applyCustomDropsData(JSON.parse(raw));
  } catch {
    // ignore
  }
}

export function saveCustomDropsToStorage(): void {
  try {
    localStorage.setItem(CUSTOM_DROPS_STORAGE_KEY, JSON.stringify(dropsState.drops));
  } catch {
    // ignore
  }
  scheduleStateSync({ customDrops: dropsState.drops });
}
