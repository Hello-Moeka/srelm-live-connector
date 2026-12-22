import { clearSaveOnBackend, isHydrating, isReadonlyMode, scheduleStateSync } from '../bridge/persistence';
import { Decimal } from './decimal';
import { leafPaceTracker, type SavedPaceWindow } from './pace';
import { LeafKind, progressState, SKILLS } from './skills';
import { leafQueue, MAX_ON_SCREEN, PendingSegment } from './state';
import { syncPaceUiState } from './uiBridge';

const MAX_SEEN_EVENT_IDS_IN_SAVE = 256;
let seenEventIdsProvider: (() => string[]) | null = null;
let seenEventIdsHydrator: ((ids: string[]) => void) | null = null;
let seenEventIdsResetter: (() => void) | null = null;

export function setSeenEventIdsHooks(
  provider: (() => string[]) | null,
  hydrator: ((ids: string[]) => void) | null,
  resetter?: (() => void) | null
): void {
  seenEventIdsProvider = provider;
  seenEventIdsHydrator = hydrator;
  if (resetter !== undefined) {
    seenEventIdsResetter = resetter;
  }
}

export function resetSeenEventIds(): void {
  seenEventIdsResetter?.();
}

export const SAVE_STORAGE_KEY = 'srelm-leaf2-save-v1';
export const SAVE_VERSION = 3;
export const AUTOSAVE_INTERVAL_MS = 5000;
export const BOARD_LEAF_STRIDE = 7;
export const BOARD_LEAF_KINDS: readonly LeafKind[] = ['normal', 'gold', 'charged', 'bomb'];

export interface SavedBoardState {
  screenW: number;
  screenH: number;
  dropIds: string[];
  leaves: number[];
}

export interface SavedBagState {
  bagCount: number;
  thrownBags: number[];
}

let tutorialDoneFlag = false;
let pendingBoardRestore: SavedBoardState | null = null;
let pendingBagRestore: SavedBagState | null = null;
let boardSnapshotProvider: (() => SavedBoardState | null) | null = null;
let bagSnapshotProvider: (() => SavedBagState | null) | null = null;
let liveSaveSyncHandler: ((cleared: boolean) => void) | null = null;
let saveDirty = false;
let dirtyEpoch = 0;
let lastSavedFingerprint = '';
let autoSaveTimer: ReturnType<typeof setInterval> | null = null;
let saveDebounceTimer: ReturnType<typeof setTimeout> | null = null;
let saveMaxWaitTimer: ReturnType<typeof setTimeout> | null = null;
let suppressSaveOnUnload = false;

export interface SaveDataV3 {
  version: number;
  savedAt?: number;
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
  pendingSegs?: PendingSegment[];
  remainingLeaves?: number;
  paceWindow?: SavedPaceWindow;
  board?: SavedBoardState;
  bagCount?: number;
  thrownBags?: number[];
  seenEventIds?: string[];
}

export function sanitizeBoardState(raw: unknown): SavedBoardState | null {
  if (!raw || typeof raw !== 'object') return null;
  const candidate = raw as {
    screenW?: unknown;
    screenH?: unknown;
    dropIds?: unknown;
    leaves?: unknown;
  };
  if (
    typeof candidate.screenW !== 'number' ||
    !Number.isFinite(candidate.screenW) ||
    candidate.screenW <= 0 ||
    typeof candidate.screenH !== 'number' ||
    !Number.isFinite(candidate.screenH) ||
    candidate.screenH <= 0
  ) {
    return null;
  }
  if (!Array.isArray(candidate.leaves) || candidate.leaves.length < BOARD_LEAF_STRIDE) {
    return null;
  }

  const dropIds = Array.isArray(candidate.dropIds)
    ? candidate.dropIds.filter((id): id is string => typeof id === 'string' && id.length > 0)
    : [];

  const maxEntries = MAX_ON_SCREEN * BOARD_LEAF_STRIDE;
  const rawLeaves = candidate.leaves;
  const outLeaves: number[] = [];

  for (
    let i = 0;
    i + BOARD_LEAF_STRIDE <= rawLeaves.length && outLeaves.length < maxEntries;
    i += BOARD_LEAF_STRIDE
  ) {
    const x = rawLeaves[i];
    const y = rawLeaves[i + 1];
    const col = rawLeaves[i + 2];
    const row = rawLeaves[i + 3];
    const rot100 = rawLeaves[i + 4];
    const kindRaw = rawLeaves[i + 5];
    const texRaw = rawLeaves[i + 6];
    if (
      typeof x !== 'number' ||
      !Number.isFinite(x) ||
      typeof y !== 'number' ||
      !Number.isFinite(y) ||
      typeof col !== 'number' ||
      !Number.isFinite(col) ||
      typeof row !== 'number' ||
      !Number.isFinite(row) ||
      typeof rot100 !== 'number' ||
      !Number.isFinite(rot100) ||
      typeof kindRaw !== 'number' ||
      !Number.isFinite(kindRaw) ||
      typeof texRaw !== 'number' ||
      !Number.isFinite(texRaw)
    ) {
      continue;
    }

    const kindInt = Math.trunc(kindRaw);
    const kindIdx = kindInt >= 0 && kindInt < BOARD_LEAF_KINDS.length ? kindInt : 0;
    let texCode = Math.trunc(texRaw);
    if (texCode < 0 && -texCode - 1 >= dropIds.length) {
      texCode = 0;
    }

    outLeaves.push(
      Math.round(x),
      Math.round(y),
      Math.trunc(col),
      Math.trunc(row),
      Math.round(rot100),
      kindIdx,
      texCode
    );
  }

  if (outLeaves.length === 0) return null;
  return {
    screenW: Math.round(candidate.screenW),
    screenH: Math.round(candidate.screenH),
    dropIds,
    leaves: outLeaves,
  };
}

function computeSaveFingerprint(): string {
  let levelSum = 0;
  let unlockBits = 0;
  const levelVals = Object.values(progressState.levels);
  for (let i = 0; i < levelVals.length; i++) {
    levelSum += levelVals[i] ?? 0;
  }
  const unlockVals = Object.values(progressState.unlocks);
  for (let i = 0; i < unlockVals.length; i++) {
    if (unlockVals[i]) unlockBits |= 1 << (i % 30);
  }
  const q = leafQueue.state;
  return [
    progressState.gold.toString(),
    progressState.pp,
    progressState.ppProgress.toString(),
    progressState.shiftCount,
    progressState.shiftPpEarned,
    progressState.peakIncomeRate.toString(),
    levelSum,
    unlockBits,
    progressState.stats.lifetimeGold.toString(),
    progressState.stats.lifetimeLeaves,
    progressState.stats.lifetimePp,
    progressState.stats.shiftGold.toString(),
    q.collected,
    q.onScreen,
    q.pending,
    q.shiftLeaves,
    q.shiftCollected,
    leafQueue.pendingSegmentCount,
    Object.keys(leafQueue.audience).length,
    tutorialDoneFlag ? 1 : 0,
    bagSnapshotProvider ? bagSnapshotProvider()?.bagCount ?? 0 : pendingBagRestore?.bagCount ?? 0,
    bagSnapshotProvider ? (bagSnapshotProvider()?.thrownBags ?? []).join(',') : (pendingBagRestore?.thrownBags ?? []).join(','),
  ].join('|');
}

export function setBoardSnapshotProvider(provider: (() => SavedBoardState | null) | null): void {
  boardSnapshotProvider = provider;
}

export function setBagSnapshotProvider(provider: (() => SavedBagState | null) | null): void {
  bagSnapshotProvider = provider;
}

export function setLiveSaveSyncHandler(handler: ((cleared: boolean) => void) | null): void {
  liveSaveSyncHandler = handler;
}

export function notifyLiveSaveSync(cleared = false): void {
  liveSaveSyncHandler?.(cleared);
}

export function consumePendingBoardRestore(): SavedBoardState | null {
  const pending = pendingBoardRestore;
  pendingBoardRestore = null;
  return pending;
}

export function consumePendingBagRestore(): SavedBagState | null {
  const pending = pendingBagRestore;
  pendingBagRestore = null;
  return pending;
}

export function peekPendingBoardRestore(): SavedBoardState | null {
  return pendingBoardRestore;
}

export function markSaveDirty(): void {
  saveDirty = true;
  dirtyEpoch++;
}

export function getDirtyEpoch(): number {
  return dirtyEpoch;
}

export function syncSavedFingerprint(): void {
  saveDirty = false;
  lastSavedFingerprint = computeSaveFingerprint();
}

export function isSaveDirty(): boolean {
  return saveDirty || computeSaveFingerprint() !== lastSavedFingerprint;
}

export function setSuppressSaveOnUnload(value: boolean): void {
  suppressSaveOnUnload = value;
}

export function isSaveSuppressedOnUnload(): boolean {
  return suppressSaveOnUnload;
}

export function buildSavePayload(): SaveDataV3 {
  const pendingSegs = leafQueue.getPendingSegmentsSnapshot();
  const board = boardSnapshotProvider ? boardSnapshotProvider() : pendingBoardRestore;
  const bagSnap = bagSnapshotProvider ? bagSnapshotProvider() : pendingBagRestore;
  const remainingLeaves = Math.max(0, leafQueue.state.onScreen + leafQueue.state.pending);
  const paceWindow = leafPaceTracker.exportSnapshot();
  const payload: SaveDataV3 = {
    version: SAVE_VERSION,
    savedAt: Date.now(),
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
    pendingSegs,
    remainingLeaves,
  };
  if (paceWindow) {
    payload.paceWindow = paceWindow;
  }
  if (board && board.leaves.length > 0) {
    payload.board = board;
  }
  if (bagSnap) {
    if (bagSnap.bagCount > 0) payload.bagCount = Math.max(0, Math.floor(bagSnap.bagCount));
    if (bagSnap.thrownBags.length > 0) payload.thrownBags = bagSnap.thrownBags.slice();
  }
  const seenIds = seenEventIdsProvider?.();
  if (seenIds && seenIds.length > 0) {
    payload.seenEventIds = seenIds.slice(-MAX_SEEN_EVENT_IDS_IN_SAVE);
  }
  return payload;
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

function safeNonNegDecimal(raw: unknown): Decimal {
  try {
    const d = new Decimal((raw as string | number) ?? 0);
    if (!Number.isFinite(d.mag) || !Number.isFinite(d.layer) || d.lt(0)) {
      return new Decimal(0);
    }
    return d;
  } catch {
    return new Decimal(0);
  }
}

function safeNonNegInt(raw: unknown): number {
  return typeof raw === 'number' && Number.isFinite(raw) && raw > 0 ? Math.floor(raw) : 0;
}

export function applySavePayload(data: SaveDataV3): void {
  progressState.gold = safeNonNegDecimal(data.gold);
  progressState.pp = safeNonNegInt(data.pp);
  progressState.ppProgress = safeNonNegDecimal(data.ppProgress);
  progressState.shiftCount = safeNonNegInt(data.shiftCount);
  progressState.shiftPpEarned = safeNonNegInt(data.shiftPpEarned);
  progressState.peakIncomeRate = safeNonNegDecimal(data.peakIncomeRate);

  for (const id of Object.keys(progressState.levels)) {
    const maxLv = SKILLS[id]?.maxLevel ?? Number.MAX_SAFE_INTEGER;
    const lv = Math.min(maxLv, safeNonNegInt(data.levels?.[id]));
    const maxUnlocked = Math.min(maxLv, Math.max(lv, safeNonNegInt(data.unlockedMax?.[id])));
    progressState.levels[id] = lv;
    progressState.unlockedMax[id] = maxUnlocked;
  }
  for (const id of Object.keys(progressState.unlocks)) {
    progressState.unlocks[id] = Boolean(data.unlocks?.[id]);
  }
  progressState.unlocks.autoPick = true;

  progressState.stats.lifetimeGold = safeNonNegDecimal(data.stats?.lifetimeGold);
  progressState.stats.lifetimeLeaves = safeNonNegInt(data.stats?.lifetimeLeaves);
  progressState.stats.lifetimePp = safeNonNegInt(data.stats?.lifetimePp);
  progressState.stats.shiftGold = safeNonNegDecimal(data.stats?.shiftGold);

  leafQueue.state.shiftLeaves = safeNonNegInt(data.shiftLeaves);
  leafQueue.state.shiftCollected = safeNonNegInt(data.shiftCollected);
  leafQueue.state.collected = leafQueue.state.shiftCollected;
  leafQueue.restorePendingSegments(data.pendingSegs);
  leafPaceTracker.importSnapshot(data.paceWindow);
  syncPaceUiState();

  for (const key of Object.keys(leafQueue.audience)) {
    delete leafQueue.audience[key];
  }
  if (data.audience && typeof data.audience === 'object') {
    for (const [k, v] of Object.entries(data.audience)) {
      if (!v || typeof v !== 'object') continue;
      leafQueue.audience[k] = {
        name: typeof v.name === 'string' && v.name ? v.name : '匿名观众',
        leaves: safeNonNegInt(v.leaves),
      };
    }
  }

  tutorialDoneFlag = data.tutorialDone === true;
  if (Array.isArray(data.seenEventIds)) {
    const validSeen = data.seenEventIds.filter((id): id is string => typeof id === 'string' && id.length > 0);
    if (validSeen.length > 0) {
      seenEventIdsHydrator?.(validSeen.slice(-MAX_SEEN_EVENT_IDS_IN_SAVE));
    }
  }
  pendingBoardRestore = sanitizeBoardState(data.board);
  const bagCount = safeNonNegInt(data.bagCount);
  const thrownBags = Array.isArray(data.thrownBags)
    ? data.thrownBags.map(safeNonNegInt).filter((n) => n > 0)
    : [];
  pendingBagRestore = bagCount > 0 || thrownBags.length > 0 ? { bagCount, thrownBags } : null;
  saveDirty = false;
  lastSavedFingerprint = computeSaveFingerprint();
}

export function readLocalSavePayload(): SaveDataV3 | null {
  try {
    if (typeof localStorage === 'undefined') return null;
    return parseSavePayload(localStorage.getItem(SAVE_STORAGE_KEY));
  } catch {
    return null;
  }
}

export function hasLocalSave(): boolean {
  return readLocalSavePayload() !== null;
}

export function loadSaveFromStorage(): boolean {
  const data = readLocalSavePayload();
  if (!data) return false;
  applySavePayload(data);
  return true;
}

export function saveToStorage(): void {
  if (saveDebounceTimer !== null) {
    clearTimeout(saveDebounceTimer);
    saveDebounceTimer = null;
  }
  if (saveMaxWaitTimer !== null) {
    clearTimeout(saveMaxWaitTimer);
    saveMaxWaitTimer = null;
  }
  if (isReadonlyMode()) return;
  const payload = buildSavePayload();
  try {
    if (typeof localStorage !== 'undefined') {
      localStorage.setItem(SAVE_STORAGE_KEY, JSON.stringify(payload));
    }
  } catch {
    // ignore storage quota errors
  }
  saveDirty = false;
  lastSavedFingerprint = computeSaveFingerprint();
  scheduleStateSync({ save: payload });
}

export function cancelScheduledSave(): void {
  if (saveDebounceTimer !== null) {
    clearTimeout(saveDebounceTimer);
    saveDebounceTimer = null;
  }
  if (saveMaxWaitTimer !== null) {
    clearTimeout(saveMaxWaitTimer);
    saveMaxWaitTimer = null;
  }
  saveDirty = false;
}

export function scheduleSaveToStorage(delayMs = 250, maxWaitMs = 0): void {
  saveDirty = true;
  if (isReadonlyMode() || isHydrating() || suppressSaveOnUnload) return;
  if (saveDebounceTimer !== null) {
    clearTimeout(saveDebounceTimer);
  }
  saveDebounceTimer = setTimeout(() => {
    saveDebounceTimer = null;
    if (saveMaxWaitTimer !== null) {
      clearTimeout(saveMaxWaitTimer);
      saveMaxWaitTimer = null;
    }
    if (isHydrating() || suppressSaveOnUnload || isReadonlyMode()) return;
    saveToStorage();
  }, Math.max(0, delayMs));
  if (maxWaitMs > 0 && saveMaxWaitTimer === null) {
    saveMaxWaitTimer = setTimeout(() => {
      saveMaxWaitTimer = null;
      if (saveDebounceTimer !== null) {
        clearTimeout(saveDebounceTimer);
        saveDebounceTimer = null;
      }
      if (isHydrating() || suppressSaveOnUnload || isReadonlyMode()) return;
      saveToStorage();
    }, Math.max(0, maxWaitMs));
  }
}

export function flushScheduledSave(): void {
  if (saveDebounceTimer !== null || saveMaxWaitTimer !== null) {
    if (saveDebounceTimer !== null) {
      clearTimeout(saveDebounceTimer);
      saveDebounceTimer = null;
    }
    if (saveMaxWaitTimer !== null) {
      clearTimeout(saveMaxWaitTimer);
      saveMaxWaitTimer = null;
    }
    if (!suppressSaveOnUnload && !isReadonlyMode()) {
      saveToStorage();
    }
  }
}

export async function clearSaveStorage(): Promise<void> {
  if (saveDebounceTimer !== null) {
    clearTimeout(saveDebounceTimer);
    saveDebounceTimer = null;
  }
  if (saveMaxWaitTimer !== null) {
    clearTimeout(saveMaxWaitTimer);
    saveMaxWaitTimer = null;
  }
  try {
    if (typeof localStorage !== 'undefined') {
      localStorage.removeItem(SAVE_STORAGE_KEY);
    }
  } catch {
    // ignore
  }
  pendingBoardRestore = null;
  pendingBagRestore = null;
  saveDirty = false;
  lastSavedFingerprint = computeSaveFingerprint();
  await clearSaveOnBackend();
}

export function startAutoSave(intervalMs = AUTOSAVE_INTERVAL_MS): () => void {
  stopAutoSave();
  if (isReadonlyMode()) {
    return stopAutoSave;
  }
  autoSaveTimer = setInterval(() => {
    if (isHydrating() || suppressSaveOnUnload) return;
    if (!isSaveDirty()) return;
    saveToStorage();
  }, intervalMs);
  return stopAutoSave;
}

export function stopAutoSave(): void {
  if (saveDebounceTimer !== null) {
    clearTimeout(saveDebounceTimer);
    saveDebounceTimer = null;
  }
  if (saveMaxWaitTimer !== null) {
    clearTimeout(saveMaxWaitTimer);
    saveMaxWaitTimer = null;
  }
  if (autoSaveTimer !== null) {
    clearInterval(autoSaveTimer);
    autoSaveTimer = null;
  }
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

lastSavedFingerprint = computeSaveFingerprint();
