import { Container, Filter, Texture } from 'pixi.js';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { applyRemoteSyncState, hydrateFromBackend } from '../../bridge/hydrate';
import {
  flushStateSync,
  getAppliedResetRevision,
  getClientId,
  hasPendingStateSync,
  resetAppliedResetRevisionForTest,
  scheduleStateSync,
  setBackendPersistenceEnabled,
  setHydrating,
  setServerRevision,
  setServerSaveRevision,
  setStateSyncListener,
} from '../../bridge/persistence';
import { processIncomingLeafEvent } from '../../bridge/srelmClient';
import { LeafBag } from '../bag';
import {
  addCustomDrop,
  applyCustomDropsData,
  resolveDropPoolForEvent,
} from '../customDrops';
import { formatDecimal, formatWholeDecimal } from '../decimal';
import { loadAllDropImages } from '../dropDb';
import { LeafLayerManager, LeafSprite } from '../leaf';
import {
  formatEtaDuration,
  formatLeafAvgSpeed,
  leafPaceTracker,
  RollingPaceTracker,
} from '../pace';
import {
  applySavePayload,
  buildSavePayload,
  cancelScheduledSave,
  clearSaveStorage,
  consumePendingBagRestore,
  consumePendingBoardRestore,
  flushScheduledSave,
  isSaveDirty,
  isTutorialDone,
  markSaveDirty,
  markTutorialDone,
  parseSavePayload,
  peekPendingBoardRestore,
  resetProgressState,
  resetTutorialDoneFlag,
  sanitizeBoardState,
  SAVE_STORAGE_KEY,
  SavedBagState,
  SavedBoardState,
  saveToStorage,
  scheduleSaveToStorage,
  setBagSnapshotProvider,
  setBoardSnapshotProvider,
  setLiveSaveSyncHandler,
  setSuppressSaveOnUnload,
  startAutoSave,
  stopAutoSave,
} from '../save';
import {
  applySettingsData,
  getCustomDropMode,
  getHudFontScale,
  getHudLayout,
  getHudLocked,
  getMasterVolume,
  getShadersEnabled,
  loadSettingsFromStorage,
  normalizeHudFontScale,
  normalizeHudLayout,
  resetHudLayout,
  resetSettingsToDefaults,
  setCustomDropMode,
  setGiftFilterRaw,
  setHudFontScale,
  setHudLocked,
  setHudPosition,
  setMasterVolume,
  setShadersEnabled,
  SETTINGS_STORAGE_KEY,
} from '../settings';
import {
  addGold,
  buySkill,
  calcAutoBagReward,
  calcManualBagReward,
  getBagCapacity,
  getGoldLeafGoldValue,
  getLeafGoldValue,
  getLushMultiplier,
  progressState,
  skillCost,
  SKILLS,
  skillValue,
} from '../skills';
import { leafQueue } from '../state';
import { SpatialLeafGrid } from '../spatialGrid';
import { ThrownBag } from '../thrownBag';
import { IntakeTracker, syncPaceUiState, uiState } from '../uiBridge';

function installMemoryLocalStorage() {
  const store = new Map<string, string>();
  const mockStorage = {
    get length() {
      return store.size;
    },
    clear() {
      store.clear();
    },
    getItem(key: string) {
      return store.get(key) ?? null;
    },
    key(index: number) {
      return Array.from(store.keys())[index] ?? null;
    },
    removeItem(key: string) {
      store.delete(key);
    },
    setItem(key: string, value: string) {
      store.set(key, String(value));
    },
  };
  Object.defineProperty(globalThis, 'localStorage', {
    configurable: true,
    value: mockStorage,
  });
  return { store, mockStorage };
}

describe('Leaf game formulas and Srelm bridge', () => {
  const origLocalStorageDesc = Object.getOwnPropertyDescriptor(globalThis, 'localStorage');
  const origWindowDesc = Object.getOwnPropertyDescriptor(globalThis, 'window');
  const origFetchDesc = Object.getOwnPropertyDescriptor(globalThis, 'fetch');
  const origIndexedDbDesc = Object.getOwnPropertyDescriptor(globalThis, 'indexedDB');

  beforeEach(() => {
    resetProgressState();
    leafQueue.resetAll();
    setGiftFilterRaw('*');
    setCustomDropMode('replace');
    applyCustomDropsData([]);
    setBoardSnapshotProvider(null);
    setBagSnapshotProvider(null);
    setLiveSaveSyncHandler(null);
    setStateSyncListener(null);
    setSuppressSaveOnUnload(false);
    setBackendPersistenceEnabled(false);
    setHydrating(false);
    setServerRevision(0);
    setServerSaveRevision(0);
    stopAutoSave();
  });

  afterEach(async () => {
    stopAutoSave();
    vi.useRealTimers();
    setBoardSnapshotProvider(null);
    setBagSnapshotProvider(null);
    setLiveSaveSyncHandler(null);
    setStateSyncListener(null);
    setSuppressSaveOnUnload(false);
    setBackendPersistenceEnabled(false);
    setHydrating(false);
    setServerRevision(0);
    setServerSaveRevision(0);
    await clearSaveStorage();
    if (origLocalStorageDesc) {
      Object.defineProperty(globalThis, 'localStorage', origLocalStorageDesc);
    } else {
      delete (globalThis as Record<string, unknown>).localStorage;
    }
    if (origWindowDesc) {
      Object.defineProperty(globalThis, 'window', origWindowDesc);
    } else {
      delete (globalThis as Record<string, unknown>).window;
    }
    if (origFetchDesc) {
      Object.defineProperty(globalThis, 'fetch', origFetchDesc);
    } else {
      delete (globalThis as Record<string, unknown>).fetch;
    }
    if (origIndexedDbDesc) {
      Object.defineProperty(globalThis, 'indexedDB', origIndexedDbDesc);
    } else {
      delete (globalThis as Record<string, unknown>).indexedDB;
    }
  });

  it('defines all 25 skill nodes matching ver1.2.1', () => {
    expect(Object.keys(SKILLS).length).toBe(25);
    expect(skillValue(SKILLS.bag, 0).toNumber()).toBe(50);
    expect(skillValue(SKILLS.bag, 4).toNumber()).toBe(1000);
    expect(skillCost(SKILLS.lush1, 0)?.toNumber()).toBe(1);
    expect(skillValue(SKILLS.lush1, 4).toNumber()).toBe(200);
  });

  it('computes leaf gold value across price1 * price2 * price3 and 24K pure', () => {
    addGold(1e9);
    for (let i = 0; i < 5; i++) expect(buySkill(SKILLS.price1)).toBe(true);
    for (let i = 0; i < 5; i++) expect(buySkill(SKILLS.price2)).toBe(true);
    expect(buySkill(SKILLS.price3)).toBe(true);

    // price1 lv5 = 1 + 5*0.25 = 2.25
    // price2 lv5 = 1 + 5*0.30 = 2.50
    // price3 lv1 = 1.12
    const perLeaf = getLeafGoldValue().toNumber();
    expect(perLeaf).toBeCloseTo(2.25 * 2.5 * 1.12, 6);

    const manual = calcManualBagReward(100);
    const degraded = calcAutoBagReward(100);
    expect(manual.gold.toNumber()).toBeCloseTo(100 * perLeaf, 4);
    expect(degraded.gold.toNumber()).toBeCloseTo(manual.gold.toNumber() * 0.5, 4);

    // Unlock goldRate lv3 -> pure lv1 (x1.4)
    for (let i = 0; i < 5; i++) expect(buySkill(SKILLS.price1)).toBe(true);
    for (let i = 0; i < 3; i++) expect(buySkill(SKILLS.goldRate)).toBe(true);
    expect(buySkill(SKILLS.pure)).toBe(true);
    expect(getGoldLeafGoldValue().toNumber()).toBeCloseTo(
      getLeafGoldValue().toNumber() * 1.4,
      6
    );
  });

  it('computes lush multiplier and bag capacity', () => {
    expect(getLushMultiplier()).toBe(10);
    expect(getBagCapacity()).toBe(50);
    addGold(10000);
    expect(buySkill(SKILLS.bag)).toBe(true);
    expect(getBagCapacity()).toBe(100);
  });

  it('formats numbers accurately', () => {
    expect(formatDecimal(950)).toBe('950');
    expect(formatDecimal(1250)).toBe('1.3K');
    expect(formatWholeDecimal(1500)).toBe('1.5K');
  });

  it('processes Srelm events including blindGiftName and does NOT block 警告 gift', () => {
    setGiftFilterRaw('心动盲盒, SC, 舰长');

    expect(
      processIncomingLeafEvent({
        id: 'ev-blind-1',
        kind: 'gift',
        price: 10,
        giftName: '爱心抱枕',
        blindGiftName: '心动盲盒',
        userName: '观众A',
        uid: 1001,
      })
    ).toBe(true);
    expect(leafQueue.state.pending).toBe(100);

    // Filter out unmatched gift
    expect(
      processIncomingLeafEvent({
        id: 'ev-other-1',
        kind: 'gift',
        price: 5,
        giftName: '辣条',
        userName: '观众B',
        uid: 1002,
      })
    ).toBe(false);

    // Wildcard allows "警告" gift normally without blocking!
    setGiftFilterRaw('*');
    expect(
      processIncomingLeafEvent({
        id: 'ev-warn-1',
        kind: 'gift',
        price: 1,
        giftName: '警告',
        userName: '测试员',
        uid: 1003,
      })
    ).toBe(true);
    expect(leafQueue.state.pending).toBe(110);

    // Dedup rejects duplicate event ID
    expect(
      processIncomingLeafEvent({
        id: 'ev-warn-1',
        kind: 'gift',
        price: 1,
        giftName: '警告',
      })
    ).toBe(false);
  });

  it('serializes and restores save payload v3 including tutorialDone', () => {
    resetTutorialDoneFlag();
    markTutorialDone();
    addGold(12345);
    progressState.levels.agility = 3;
    progressState.unlockedMax.agility = 3;
    const raw = JSON.stringify(buildSavePayload());
    resetProgressState();
    resetTutorialDoneFlag();
    expect(isTutorialDone()).toBe(false);
    const parsed = parseSavePayload(raw);
    expect(parsed).not.toBeNull();
    applySavePayload(parsed!);
    expect(progressState.gold.toNumber()).toBe(12345);
    expect(progressState.levels.agility).toBe(3);
    expect(isTutorialDone()).toBe(true);
  });

  it('ignores extra unknown fields on incoming SSE leaf events', () => {
    const evWithExtra = {
      id: 'ev-extra-1',
      kind: 'gift',
      price: 6,
      giftName: '小花花',
      userName: '桃桃摩卡',
      uid: 10450385,
      face: 'https://i0.hdslb.com/bfs/face/example.jpg',
      extraNested: { ignored: true },
    } as Parameters<typeof processIncomingLeafEvent>[0];
    expect(processIncomingLeafEvent(evWithExtra)).toBe(true);
    expect(leafQueue.state.pending).toBe(60);
    expect(processIncomingLeafEvent(evWithExtra)).toBe(false);
  });

  it('persists masterVolume and shadersEnabled settings cleanly', () => {
    setMasterVolume(42);
    setShadersEnabled(false);
    expect(getMasterVolume()).toBe(42);
    expect(getShadersEnabled()).toBe(false);

    setMasterVolume(150);
    expect(getMasterVolume()).toBe(100);
    setMasterVolume(-5);
    expect(getMasterVolume()).toBe(0);

    // Simulate reload when localStorage is available
    if (typeof localStorage !== 'undefined') {
      setMasterVolume(77);
      setShadersEnabled(true);
      const raw = localStorage.getItem(SETTINGS_STORAGE_KEY);
      expect(raw).not.toBeNull();
      setMasterVolume(10);
      setShadersEnabled(false);
      loadSettingsFromStorage();
      expect(getMasterVolume()).toBe(77);
      expect(getShadersEnabled()).toBe(true);
    }
  });

  it('indexes and queries leaves via SpatialLeafGrid and batches collectMany', () => {
    const grid = new SpatialLeafGrid<{ x: number; y: number; id: number }>(64);
    const a = { x: 100, y: 100, id: 1 };
    const b = { x: 125, y: 110, id: 2 };
    const c = { x: 350, y: 350, id: 3 };
    grid.insert(a);
    grid.insert(b);
    grid.insert(c);
    expect(grid.size).toBe(3);

    const near = grid.queryRadius(110, 105, 40).map((x) => x.id).sort();
    expect(near).toEqual([1, 2]);

    grid.remove(a);
    expect(grid.size).toBe(2);
    expect(grid.queryRadius(110, 105, 40).map((x) => x.id)).toEqual([2]);

    leafQueue.confirmOnScreen(50);
    expect(leafQueue.collectMany(18)).toBe(18);
    expect(leafQueue.state.onScreen).toBe(32);
    expect(leafQueue.state.collected).toBe(18);
    expect(leafQueue.state.shiftCollected).toBe(18);
  });

  it('serializes and restores pendingSegs across pools and remains backward-compatible with old v3 saves', () => {
    leafQueue.addGift(2, { usePresets: true, customIds: [] }, '观众甲', 1);
    leafQueue.addGift(3, { usePresets: false, customIds: ['drop-a', 'drop-b'] }, '观众乙', 2);
    expect(leafQueue.state.pending).toBe(50);
    expect(leafQueue.pendingSegmentCount).toBe(2);

    const raw = JSON.stringify(buildSavePayload());
    leafQueue.resetAll();
    expect(leafQueue.state.pending).toBe(0);

    const parsed = parseSavePayload(raw);
    expect(parsed).not.toBeNull();
    applySavePayload(parsed!);
    expect(leafQueue.state.pending).toBe(50);
    expect(leafQueue.pendingSegmentCount).toBe(2);
    expect(leafQueue.getPendingSegmentsSnapshot()).toEqual([
      { count: 20, pool: { usePresets: true, customIds: [] } },
      { count: 30, pool: { usePresets: false, customIds: ['drop-a', 'drop-b'] } },
    ]);

    // Legacy v3 payload without pendingSegs or board
    const legacy = parseSavePayload(
      JSON.stringify({
        version: 3,
        gold: '100',
        pp: 2,
        ppProgress: '0',
        shiftCount: 1,
        shiftPpEarned: 0,
        peakIncomeRate: '0',
        levels: {},
        unlockedMax: {},
        unlocks: {},
        stats: { lifetimeGold: '100', lifetimeLeaves: 10, lifetimePp: 2, shiftGold: '100' },
        shiftLeaves: 10,
        shiftCollected: 10,
        audience: {},
        tutorialDone: true,
      })
    );
    expect(legacy).not.toBeNull();
    applySavePayload(legacy!);
    expect(leafQueue.state.pending).toBe(0);
    expect(peekPendingBoardRestore()).toBeNull();
  });

  it('preserves pendingBoardRestore before engine mount, consumes once, and validates board state', () => {
    const sampleBoard: SavedBoardState = {
      screenW: 1920,
      screenH: 1080,
      dropIds: ['custom-1'],
      leaves: [
        100, 900, 3, 2, 150, 1, -1,
        220, 940, 8, 1, -45, 0, 2,
      ],
    };

    const payload = buildSavePayload();
    payload.board = sampleBoard;
    applySavePayload(payload);

    // Before engine mounts (no provider yet), buildSavePayload must preserve pendingBoardRestore
    expect(peekPendingBoardRestore()).toEqual(sampleBoard);
    expect(buildSavePayload().board).toEqual(sampleBoard);

    // Consuming clears pendingBoardRestore
    expect(consumePendingBoardRestore()).toEqual(sampleBoard);
    expect(consumePendingBoardRestore()).toBeNull();
    expect(buildSavePayload().board).toBeUndefined();

    // Registered provider takes precedence
    const liveBoard: SavedBoardState = {
      screenW: 1280,
      screenH: 720,
      dropIds: [],
      leaves: [64, 600, 1, 0, 0, 2, 4],
    };
    setBoardSnapshotProvider(() => liveBoard);
    expect(buildSavePayload().board).toEqual(liveBoard);

    // Sanitizer handles invalid/out-of-range fields cleanly
    expect(sanitizeBoardState(null)).toBeNull();
    expect(sanitizeBoardState({ screenW: 0, screenH: 720, dropIds: [], leaves: [1, 2, 3, 4, 5, 6, 7] })).toBeNull();
    const sanitized = sanitizeBoardState({
      screenW: 1920,
      screenH: 1080,
      dropIds: ['valid-drop'],
      leaves: [
        100.6, 500.2, 4, 1, 314, 99, -99, // invalid kindIdx -> 0, out-of-range negative texCode -> 0
      ],
    });
    expect(sanitized).toEqual({
      screenW: 1920,
      screenH: 1080,
      dropIds: ['valid-drop'],
      leaves: [101, 500, 4, 1, 314, 0, 0],
    });
  });

  it('auto-saves periodically only when dirty and resets dirty state after writing', () => {
    vi.useFakeTimers();
    const { store } = installMemoryLocalStorage();

    saveToStorage();
    const baselineRaw = store.get(SAVE_STORAGE_KEY);
    expect(baselineRaw).toBeDefined();
    expect(isSaveDirty()).toBe(false);

    const setItemSpy = vi.spyOn(globalThis.localStorage, 'setItem');
    startAutoSave(5000);

    // Idle interval: should NOT write
    vi.advanceTimersByTime(5000);
    expect(setItemSpy).not.toHaveBeenCalled();

    // Mutate gold / queue -> becomes dirty -> writes once at next interval
    addGold(500);
    markSaveDirty();
    expect(isSaveDirty()).toBe(true);

    vi.advanceTimersByTime(5000);
    expect(setItemSpy).toHaveBeenCalledTimes(1);
    expect(isSaveDirty()).toBe(false);

    // Subsequent idle interval: should NOT write again
    vi.advanceTimersByTime(5000);
    expect(setItemSpy).toHaveBeenCalledTimes(1);
    setItemSpy.mockRestore();
  });

  it('prefers newer local snapshot within 60s during hydrateFromBackend and syncs it back', async () => {
    const { store } = installMemoryLocalStorage();
    Object.defineProperty(globalThis, 'window', {
      configurable: true,
      value: { location: { protocol: 'http:' } },
    });

    // Prepare a local save saved 5 seconds later than remote
    const now = 1_700_000_000_000;
    addGold(9999);
    const localPayload = buildSavePayload();
    localPayload.savedAt = now;
    store.set(SAVE_STORAGE_KEY, JSON.stringify(localPayload));

    resetProgressState();
    addGold(100);
    const remotePayload = buildSavePayload();
    remotePayload.savedAt = now - 5000;

    // Reset memory state to local before hydrate, simulating main.ts bootstrap order
    applySavePayload(localPayload);

    const putPayloads: string[] = [];
    const fetchMock = vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
      const url = String(input);
      if (url === '/api/state' && (!init || !init.method || init.method === 'GET')) {
        return new Response(
          JSON.stringify({ enabled: true, hasState: true, save: remotePayload }),
          { status: 200, headers: { 'Content-Type': 'application/json' } }
        );
      }
      if (url === '/api/state' && init?.method === 'PUT') {
        putPayloads.push(String(init.body ?? ''));
        return new Response(JSON.stringify({ enabled: true, persisted: true }), { status: 200 });
      }
      if (url === '/api/drops') {
        return new Response(JSON.stringify({ enabled: true, drops: [] }), { status: 200 });
      }
      return new Response('{}', { status: 200 });
    });
    Object.defineProperty(globalThis, 'fetch', {
      configurable: true,
      value: fetchMock,
    });

    await hydrateFromBackend(1500);
    expect(progressState.gold.toNumber()).toBe(9999);
    expect(putPayloads.length).toBe(1);
    expect(JSON.parse(putPayloads[0]).save.gold).toBe('9999');

    // Now test when remote is newer -> remote wins
    const newerRemote = { ...remotePayload, gold: '77777', savedAt: now + 10_000 };
    fetchMock.mockImplementation(async (input: RequestInfo | URL, init?: RequestInit) => {
      const url = String(input);
      if (url === '/api/state' && (!init || !init.method || init.method === 'GET')) {
        return new Response(
          JSON.stringify({ enabled: true, hasState: true, save: newerRemote }),
          { status: 200, headers: { 'Content-Type': 'application/json' } }
        );
      }
      if (url === '/api/drops') {
        return new Response(JSON.stringify({ enabled: true, drops: [] }), { status: 200 });
      }
      return new Response('{}', { status: 200 });
    });

    await hydrateFromBackend(1500);
    expect(progressState.gold.toNumber()).toBe(77777);
  });

  it('restores HUD collected count, bag snapshot, clamps invalid save fields, and accepts local newer >60s', async () => {
    const { store } = installMemoryLocalStorage();
    Object.defineProperty(globalThis, 'window', {
      configurable: true,
      value: { location: { protocol: 'http:' } },
    });

    addGold(250);
    leafQueue.addGift(10);
    leafQueue.confirmOnScreen(5);
    leafQueue.collectMany(3);
    expect(progressState.stats.lifetimeLeaves).toBe(3);

    const snap = buildSavePayload();
    snap.bagCount = 42;
    snap.thrownBags = [50, 100];
    snap.levels = { agility: 9999, badSkill: -3 };
    snap.gold = 'NaN';
    applySavePayload(snap);

    expect(progressState.gold.toNumber()).toBe(0);
    expect(progressState.levels.agility).toBe(50);
    expect(leafQueue.state.collected).toBe(3);

    // Local save is 10 minutes newer than remote -> should still win after removing 60s cap
    const now = 1_700_000_000_000;
    resetProgressState();
    addGold(8888);
    const localNewer = buildSavePayload();
    localNewer.savedAt = now;
    store.set(SAVE_STORAGE_KEY, JSON.stringify(localNewer));
    applySavePayload(localNewer);

    const remoteOld = { ...localNewer, gold: '10', savedAt: now - 600_000 };
    const fetchMock = vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
      const url = String(input);
      if (url === '/api/state' && (!init || !init.method || init.method === 'GET')) {
        return new Response(JSON.stringify({ enabled: true, hasState: true, revision: 4, save: remoteOld }), {
          status: 200,
        });
      }
      if (url === '/api/drops') {
        return new Response(JSON.stringify({ enabled: true, drops: [] }), { status: 200 });
      }
      return new Response(JSON.stringify({ enabled: true, persisted: true, revision: 5 }), { status: 200 });
    });
    Object.defineProperty(globalThis, 'fetch', { configurable: true, value: fetchMock });

    await hydrateFromBackend(1500);
    expect(progressState.gold.toNumber()).toBe(8888);
  });

  it('keeps passive synced client clean (not dirty) even when live engine mutates onScreen during restore', () => {
    installMemoryLocalStorage();

    // Simulate a live engine whose bag snapshot reflects restored bags and whose board restore calls confirmOnScreen
    let liveBagState: SavedBagState | null = null;
    setBagSnapshotProvider(() => liveBagState);
    setLiveSaveSyncHandler((cleared) => {
      if (cleared) {
        liveBagState = null;
        return;
      }
      const restoredBoard = consumePendingBoardRestore();
      if (restoredBoard) {
        leafQueue.confirmOnScreen(1);
      }
      const restoredBag = consumePendingBagRestore();
      liveBagState = restoredBag;
    });

    const remoteSave = buildSavePayload();
    remoteSave.board = {
      screenW: 1280,
      screenH: 720,
      dropIds: [],
      leaves: [100, 500, 1, 0, 0, 0, 0],
    };
    remoteSave.thrownBags = [50];

    applyRemoteSyncState({
      enabled: true,
      hasState: true,
      revision: 3,
      saveRevision: 3,
      clientId: 'other-tab',
      save: remoteSave,
    });

    expect(liveBagState).toEqual({ bagCount: 0, thrownBags: [50] });
    // Crucial: passive receiver must NOT become dirty after restoring board/bags, otherwise it echoes stale state back
    expect(isSaveDirty()).toBe(false);
  });

  it('skips live engine save restore when only settings changed (saveRevision unchanged)', () => {
    installMemoryLocalStorage();
    setServerRevision(5);
    setServerSaveRevision(4);

    let syncCalls = 0;
    setLiveSaveSyncHandler(() => {
      syncCalls++;
    });

    const staleSave = buildSavePayload();
    staleSave.thrownBags = [50];

    applyRemoteSyncState({
      enabled: true,
      hasState: true,
      revision: 6,
      saveRevision: 4,
      clientId: 'other-tab',
      save: staleSave,
      settings: { masterVolume: 33 },
    });

    expect(syncCalls).toBe(0);
    expect(getMasterVolume()).toBe(33);
  });

  it('retries same-client 409 self-conflict with latest revision instead of rolling back solved bags', async () => {
    installMemoryLocalStorage();
    Object.defineProperty(globalThis, 'window', {
      configurable: true,
      value: { location: { protocol: 'http:' } },
    });

    setBackendPersistenceEnabled(true);
    setServerRevision(10);
    setServerSaveRevision(10);

    let conflictListenerCalled = 0;
    setStateSyncListener(() => {
      conflictListenerCalled++;
    });

    const myId = getClientId();
    const putRevisions: number[] = [];
    const putThrownBags: Array<number[] | undefined> = [];
    const fetchMock = vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
      const url = String(input);
      if (url === '/api/state' && init?.method === 'PUT') {
        const parsed = JSON.parse(String(init.body ?? '{}')) as {
          baseRevision?: number;
          save?: { thrownBags?: number[] };
        };
        putRevisions.push(parsed.baseRevision ?? -1);
        putThrownBags.push(parsed.save?.thrownBags);
        if (putRevisions.length === 1) {
          return new Response(
            JSON.stringify({
              enabled: true,
              persisted: false,
              conflict: true,
              revision: 11,
              saveRevision: 11,
              clientId: myId,
              save: { version: 3, gold: '50', pp: 0, thrownBags: [50] },
            }),
            { status: 409 }
          );
        }
        return new Response(
          JSON.stringify({ enabled: true, persisted: true, revision: 12, saveRevision: 12 }),
          { status: 200 }
        );
      }
      return new Response('{}', { status: 200 });
    });
    Object.defineProperty(globalThis, 'fetch', { configurable: true, value: fetchMock });

    const solvedSave = buildSavePayload();
    delete solvedSave.thrownBags;
    scheduleStateSync({ save: solvedSave });
    await flushStateSync(false);

    expect(conflictListenerCalled).toBe(0);
    expect(putRevisions).toEqual([10, 11]);
    expect(putThrownBags).toEqual([undefined, undefined]);
  });

  it('aborts in-progress bag consume animation when restoreCount is called', () => {
    const bag = new LeafBag(Texture.EMPTY, Texture.EMPTY, 50);
    for (let i = 0; i < 50; i++) {
      bag.collect();
    }
    let consumedCount = 0;
    bag.on('consumed', () => {
      consumedCount++;
    });

    bag.consume(10);
    expect(bag.isConsuming()).toBe(true);

    bag.restoreCount(0);
    expect(bag.isConsuming()).toBe(false);

    const start = performance.now();
    while (performance.now() - start < 20) {
      // wait past 10ms consume duration
    }
    bag.update();
    expect(consumedCount).toBe(0);
  });

  it('coalesces burst scheduleSaveToStorage calls and flushes cleanly via flushScheduledSave', () => {
    vi.useFakeTimers();
    const { store } = installMemoryLocalStorage();
    const setItemSpy = vi.spyOn(globalThis.localStorage, 'setItem');

    addGold(100);
    scheduleSaveToStorage(250);
    addGold(200);
    scheduleSaveToStorage(250);
    expect(setItemSpy).toHaveBeenCalledTimes(0);

    vi.advanceTimersByTime(250);
    expect(setItemSpy).toHaveBeenCalledTimes(1);
    expect(JSON.parse(store.get(SAVE_STORAGE_KEY)!).gold).toBe('300');

    addGold(50);
    scheduleSaveToStorage(250);
    flushScheduledSave();
    expect(setItemSpy).toHaveBeenCalledTimes(2);
    expect(JSON.parse(store.get(SAVE_STORAGE_KEY)!).gold).toBe('350');
    setItemSpy.mockRestore();
  });

  it('tracks intake rate in O(1) ring buckets and decays after 1 second window', () => {
    vi.useFakeTimers();
    const tracker = new IntakeTracker();
    tracker.reset();

    tracker.noteIntake(12);
    for (let i = 0; i < 10; i++) {
      vi.advanceTimersByTime(50);
      tracker.update();
    }
    expect(uiState.intakeVisible).toBe(true);
    expect(uiState.intakeRate).toBeGreaterThan(10);

    // Advance past 1s window + 1s hide delay
    for (let i = 0; i < 45; i++) {
      vi.advanceTimersByTime(50);
      tracker.update();
    }
    expect(uiState.intakeRate).toBe(0);
    expect(uiState.intakeVisible).toBe(false);
  });

  it('attaches layer-level shaders only when populated, bounds idle particles, and updates sprite masks', () => {
    const stage = new Container();
    const stubFilter = () =>
      ({
        resources: { leafTimeUniforms: { uniforms: { uTime: 0 } } },
        destroy: () => {},
      }) as unknown as Filter;
    const layers = new LeafLayerManager(stage, 1280, 720, stubFilter);

    expect(layers.getLayerFilterCount('gold')).toBe(0);
    expect(layers.getLayerFilterCount('charged')).toBe(0);
    expect(layers.getLayerFilterCount('bomb')).toBe(0);

    const specialLanded: LeafSprite[] = [];
    for (let i = 0; i < 100; i++) {
      const leaf = new LeafSprite({ texture: Texture.EMPTY, displaySize: 48 }, 'gold');
      leaf.placeLanded(100 + i, 200, 0);
      layers.add(leaf);
      specialLanded.push(leaf);
    }
    expect(layers.getLayerFilterCount('gold')).toBe(1);
    expect(layers.getLayerFilterCount('charged')).toBe(0);

    for (let tick = 0; tick < 60; tick++) {
      layers.update(50, specialLanded);
    }
    expect(layers.getActiveIdleParticleCount()).toBeLessThanOrEqual(320);
    expect(layers.getActiveIdleParticleCount()).toBeGreaterThan(0);

    for (const leaf of specialLanded) {
      layers.remove(leaf);
    }
    expect(layers.getLayerFilterCount('gold')).toBe(0);
    layers.destroy();

    const dirIcons = {
      up: { filled: Texture.EMPTY, outline: Texture.EMPTY },
      down: { filled: Texture.EMPTY, outline: Texture.EMPTY },
      left: { filled: Texture.EMPTY, outline: Texture.EMPTY },
      right: { filled: Texture.EMPTY, outline: Texture.EMPTY },
    };
    const thrown = new ThrownBag(Texture.EMPTY, dirIcons, 50, 4);
    thrown.setDegrading(true, 10);
    expect(thrown.update(500, { width: 1280, height: 720 })).toBeNull();
    thrown.destroy({ children: true });
  });

  it('resolves drop pool across replace (default), mix, and customOnly modes', () => {
    applyCustomDropsData([
      { id: 'drop-flower', label: '花花', triggersRaw: '小花花' },
      { id: 'drop-star', label: '星星', triggersRaw: '星星, SC' },
    ]);
    setGiftFilterRaw('小花花, 辣条');

    // Default mode: replace
    expect(getCustomDropMode()).toBe('replace');
    expect(resolveDropPoolForEvent('gift', '小花花')).toEqual({
      usePresets: false,
      customIds: ['drop-flower'],
    });
    expect(resolveDropPoolForEvent('gift', '辣条')).toEqual({
      usePresets: true,
      customIds: [],
    });
    expect(resolveDropPoolForEvent('gift', '未知礼物')).toBeNull();
    // Wildcard custom drop replaces built-in leaves for every gift
    applyCustomDropsData([{ id: 'drop-all', label: '全部', triggersRaw: '*' }]);
    setGiftFilterRaw('*');
    expect(resolveDropPoolForEvent('gift', '任意礼物')).toEqual({
      usePresets: false,
      customIds: ['drop-all'],
    });

    // mix mode: custom + built-in presets share the pool
    applyCustomDropsData([{ id: 'drop-flower', label: '花花', triggersRaw: '小花花' }]);
    setCustomDropMode('mix');
    setGiftFilterRaw('小花花, 辣条');
    expect(resolveDropPoolForEvent('gift', '小花花')).toEqual({
      usePresets: true,
      customIds: ['drop-flower'],
    });
    expect(resolveDropPoolForEvent('gift', '辣条')).toEqual({
      usePresets: true,
      customIds: [],
    });

    // customOnly mode: built-in presets completely disabled even when whitelist matches
    setCustomDropMode('customOnly');
    expect(resolveDropPoolForEvent('gift', '小花花')).toEqual({
      usePresets: false,
      customIds: ['drop-flower'],
    });
    expect(resolveDropPoolForEvent('gift', '辣条')).toBeNull();
  });

  it('persists customDropMode and falls back to replace for legacy settings without it', () => {
    installMemoryLocalStorage();
    setCustomDropMode('mix');
    expect(getCustomDropMode()).toBe('mix');
    setCustomDropMode('customOnly');
    expect(getCustomDropMode()).toBe('customOnly');

    // Reload from localStorage without overwriting stored value
    applySettingsData({ customDropMode: 'replace' });
    expect(getCustomDropMode()).toBe('replace');
    loadSettingsFromStorage();
    expect(getCustomDropMode()).toBe('customOnly');

    // Missing or invalid customDropMode falls back to default 'replace'
    applySettingsData({ customDropMode: 'invalid-mode' });
    expect(getCustomDropMode()).toBe('replace');
    setCustomDropMode('mix');
    applySettingsData({ masterVolume: 50 });
    expect(getCustomDropMode()).toBe('mix');
    applySettingsData({ customDropMode: null });
    expect(getCustomDropMode()).toBe('replace');
  });

  it('reports pending sync for custom drops/settings changes until flushed', async () => {
    vi.useFakeTimers();
    installMemoryLocalStorage();
    Object.defineProperty(globalThis, 'window', {
      configurable: true,
      value: { location: { protocol: 'http:' } },
    });
    const fetchMock = vi.fn(async () =>
      new Response(JSON.stringify({ enabled: true, persisted: true, revision: 1, saveRevision: 0 }), {
        status: 200,
      })
    );
    Object.defineProperty(globalThis, 'fetch', { configurable: true, value: fetchMock });

    setBackendPersistenceEnabled(true);
    expect(hasPendingStateSync()).toBe(false);

    addCustomDrop({ id: 'drop-sync-1', label: '测试', triggersRaw: '*' });
    expect(hasPendingStateSync()).toBe(true);

    await flushStateSync(false);
    expect(hasPendingStateSync()).toBe(false);

    setCustomDropMode('customOnly');
    expect(hasPendingStateSync()).toBe(true);

    await flushStateSync(true);
    expect(hasPendingStateSync()).toBe(false);
    expect(fetchMock).toHaveBeenCalledTimes(2);
  });

  it('prunes stale local IndexedDB drop images removed on backend during loadAllDropImages', async () => {
    Object.defineProperty(globalThis, 'window', {
      configurable: true,
      value: { location: { protocol: 'http:' } },
    });

    const idbData = new Map<string, Blob>([
      ['keep-id', new Blob([new Uint8Array([1, 2, 3])], { type: 'image/png' })],
      ['stale-id', new Blob([new Uint8Array([4, 5, 6])], { type: 'image/png' })],
    ]);
    const deletedKeys: string[] = [];

    const makeReq = <T,>(run: () => T, onDone?: () => void) => {
      const req: {
        result: T | undefined;
        error: Error | null;
        onsuccess: (() => void) | null;
        onerror: (() => void) | null;
        onupgradeneeded: (() => void) | null;
      } = { result: undefined, error: null, onsuccess: null, onerror: null, onupgradeneeded: null };
      queueMicrotask(() => {
        try {
          req.result = run();
          req.onsuccess?.();
        } catch (err) {
          req.error = err as Error;
          req.onerror?.();
        } finally {
          onDone?.();
        }
      });
      return req;
    };

    const mockDb = {
      objectStoreNames: { contains: () => true },
      createObjectStore: () => ({}),
      transaction: () => {
        const tx: { oncomplete: (() => void) | null; onerror: (() => void) | null; error: Error | null } = {
          oncomplete: null,
          onerror: null,
          error: null,
        };
        let pending = 0;
        const done = () => {
          pending--;
          if (pending === 0) tx.oncomplete?.();
        };
        const wrap = <T,>(fn: () => T) => {
          pending++;
          return makeReq(fn, done);
        };
        return {
          get oncomplete() {
            return tx.oncomplete;
          },
          set oncomplete(fn: (() => void) | null) {
            tx.oncomplete = fn;
          },
          get onerror() {
            return tx.onerror;
          },
          set onerror(fn: (() => void) | null) {
            tx.onerror = fn;
          },
          objectStore: () => ({
            getAllKeys: () => wrap(() => Array.from(idbData.keys())),
            getAll: () => wrap(() => Array.from(idbData.values())),
            put: (val: Blob, key: string) =>
              wrap(() => {
                idbData.set(key, val);
                return key;
              }),
            delete: (key: string) =>
              wrap(() => {
                deletedKeys.push(key);
                idbData.delete(key);
                return undefined;
              }),
          }),
        };
      },
    };

    Object.defineProperty(globalThis, 'indexedDB', {
      configurable: true,
      value: {
        open: () => makeReq(() => mockDb),
      },
    });

    const fetchMock = vi.fn(async (input: RequestInfo | URL, _init?: RequestInit) => {
      const url = String(input);
      if (url === '/api/drops') {
        return new Response(
          JSON.stringify({
            enabled: true,
            drops: [
              { id: 'keep-id', contentType: 'image/png', size: 3, updatedAt: '' },
              { id: 'remote-new', contentType: 'image/png', size: 2, updatedAt: '' },
            ],
          }),
          { status: 200 }
        );
      }
      if (url === '/api/drops/remote-new') {
        return new Response(new Uint8Array([7, 8]), {
          status: 200,
          headers: { 'Content-Type': 'image/png' },
        });
      }
      return new Response('{}', { status: 404 });
    });
    Object.defineProperty(globalThis, 'fetch', { configurable: true, value: fetchMock });

    setBackendPersistenceEnabled(true);
    const result = await loadAllDropImages();
    expect(Array.from(result.keys()).sort()).toEqual(['keep-id', 'remote-new']);
    expect(deletedKeys).toContain('stale-id');
    expect(idbData.has('stale-id')).toBe(false);
    expect(idbData.has('remote-new')).toBe(true);
  });

  it('persists seenEventIds in save payload and suppresses SSE replay double-counting', () => {
    const evId = 'persist-dedup-event-1';
    const beforeLeaves = leafQueue.state.shiftLeaves;
    expect(
      processIncomingLeafEvent({
        id: evId,
        kind: 'gift',
        price: 10,
        giftName: '小花花',
        userName: '测试观众',
      })
    ).toBe(true);
    const afterFirst = leafQueue.state.shiftLeaves;
    expect(afterFirst).toBeGreaterThan(beforeLeaves);

    const saved = buildSavePayload();
    expect(saved.seenEventIds).toContain(evId);

    // 模拟新标签页载入同一存档后再次收到 SSE 补发帧
    const freshId = 'persist-dedup-event-2';
    const rehydrated = parseSavePayload(
      JSON.stringify({ ...saved, seenEventIds: [freshId] })
    );
    expect(rehydrated).not.toBeNull();
    applySavePayload(rehydrated!);
    const countBeforeReplay = leafQueue.state.shiftLeaves;
    expect(
      processIncomingLeafEvent({
        id: freshId,
        kind: 'gift',
        price: 10,
        giftName: '小花花',
        userName: '测试观众',
      })
    ).toBe(false);
    expect(leafQueue.state.shiftLeaves).toBe(countBeforeReplay);
  });

  it('normalizes, persists, and resets HUD font scale, lock state, and positions', () => {
    installMemoryLocalStorage();
    resetSettingsToDefaults(false);

    expect(normalizeHudFontScale(20)).toBe(70);
    expect(normalizeHudFontScale(999)).toBe(180);
    expect(normalizeHudFontScale(NaN)).toBe(100);
    expect(normalizeHudFontScale(124.6)).toBe(125);

    expect(normalizeHudLayout({ progress: { x: -0.5, y: 1.5 }, topRight: { x: NaN, y: 0.2 } })).toEqual({
      progress: { x: 0, y: 1 },
      topRight: null,
      intake: null,
    });

    setHudFontScale(135);
    setHudLocked(true);
    setHudPosition('progress', { x: 0.25, y: 0.75 });
    setHudPosition('intake', { x: 0.1, y: 0.9 });

    // Backward compatible applySettingsData without HUD keys keeps existing defaults safely.
    applySettingsData({ masterVolume: 50 });
    expect(getHudFontScale()).toBe(135);
    expect(getHudLocked()).toBe(true);
    expect(getHudLayout().progress).toEqual({ x: 0.25, y: 0.75 });

    // Reload from localStorage.
    resetSettingsToDefaults(true);
    setHudFontScale(145);
    setHudLocked(true);
    setHudPosition('topRight', { x: 0.8, y: 0.1 });
    const raw = localStorage.getItem(SETTINGS_STORAGE_KEY);
    expect(raw).toBeTruthy();

    resetSettingsToDefaults(false);
    expect(getHudFontScale()).toBe(100);
    expect(getHudLocked()).toBe(false);
    expect(getHudLayout()).toEqual({ progress: null, topRight: null, intake: null });

    localStorage.setItem(SETTINGS_STORAGE_KEY, raw!);
    loadSettingsFromStorage();
    expect(getHudFontScale()).toBe(145);
    expect(getHudLocked()).toBe(true);
    expect(getHudLayout().topRight).toEqual({ x: 0.8, y: 0.1 });

    resetHudLayout();
    expect(getHudLayout()).toEqual({ progress: null, topRight: null, intake: null });
    resetSettingsToDefaults(false);
  });

  it('applies remote resetRevision without resurrecting stale localStorage data', async () => {
    const { store } = installMemoryLocalStorage();
    resetAppliedResetRevisionForTest();
    resetSettingsToDefaults(false);
    applyCustomDropsData([]);
    setServerRevision(1);
    setServerSaveRevision(1);
    setBackendPersistenceEnabled(true);

    // Seed local stale save, settings, and custom drops.
    addGold(500);
    saveToStorage();
    setHudFontScale(150);
    addCustomDrop({ id: 'old-drop', label: 'old', triggersRaw: '*' });
    expect(store.has(SAVE_STORAGE_KEY)).toBe(true);
    expect(store.has(SETTINGS_STORAGE_KEY)).toBe(true);

    let clearedArg: boolean | null = null;
    setLiveSaveSyncHandler((cleared) => {
      clearedArg = cleared;
    });

    // Live SSE reset event arrives.
    applyRemoteSyncState({
      enabled: true,
      hasState: true,
      revision: 5,
      saveRevision: 5,
      resetRevision: 5,
      clientId: 'server-reset',
      save: null,
      settings: {},
      customDrops: [],
    });

    expect(clearedArg).toBe(true);
    expect(progressState.gold.toNumber()).toBe(0);
    expect(getHudFontScale()).toBe(100);
    expect(getAppliedResetRevision()).toBe(5);
    expect(store.has(SAVE_STORAGE_KEY)).toBe(false);

    // Simulate an offline client restarting with stale localStorage after resetRevision bumped to 8.
    addGold(9999);
    store.set(SAVE_STORAGE_KEY, JSON.stringify({ ...buildSavePayload(), savedAt: Date.now() + 99999 }));
    store.set(SETTINGS_STORAGE_KEY, JSON.stringify({ hudFontScale: 170 }));
    const fetchMock = vi.fn(async (input: RequestInfo | URL, _init?: RequestInit) => {
      const url = String(input);
      if (url === '/api/state') {
        return new Response(
          JSON.stringify({
            enabled: true,
            hasState: true,
            revision: 8,
            saveRevision: 8,
            resetRevision: 8,
            clientId: 'server-reset',
            save: null,
            settings: {},
            customDrops: [],
          }),
          { status: 200 }
        );
      }
      if (url === '/api/drops') {
        return new Response(JSON.stringify({ enabled: true, drops: [] }), { status: 200 });
      }
      return new Response('{}', { status: 404 });
    });
    Object.defineProperty(globalThis, 'window', {
      configurable: true,
      value: { location: { protocol: 'http:', search: '' }, localStorage: globalThis.localStorage },
    });
    Object.defineProperty(globalThis, 'fetch', { configurable: true, value: fetchMock });

    await hydrateFromBackend();
    expect(progressState.gold.toNumber()).toBe(0);
    expect(getHudFontScale()).toBe(100);
    expect(getAppliedResetRevision()).toBe(8);
    expect(fetchMock.mock.calls.some((call) => call[1]?.method === 'PUT')).toBe(false);
    setLiveSaveSyncHandler(null);
    resetAppliedResetRevisionForTest();
  });

  it('flushes scheduled saves on maxWaitMs during continuous activity and supports cancelScheduledSave', () => {
    installMemoryLocalStorage();
    vi.useFakeTimers();
    try {
      setBackendPersistenceEnabled(false);
      addGold(10);
      scheduleSaveToStorage(300, 750);
      vi.advanceTimersByTime(200);
      scheduleSaveToStorage(300, 750);
      vi.advanceTimersByTime(200);
      scheduleSaveToStorage(300, 750);
      vi.advanceTimersByTime(200);
      // 600ms elapsed; debounce kept resetting, maxWaitMs=750 not yet reached
      expect(localStorage.getItem(SAVE_STORAGE_KEY)).toBeNull();

      vi.advanceTimersByTime(200);
      // 800ms elapsed; maxWaitMs timer must have flushed
      expect(localStorage.getItem(SAVE_STORAGE_KEY)).not.toBeNull();

      localStorage.removeItem(SAVE_STORAGE_KEY);
      addGold(5);
      scheduleSaveToStorage(300, 750);
      cancelScheduledSave();
      vi.advanceTimersByTime(1000);
      expect(localStorage.getItem(SAVE_STORAGE_KEY)).toBeNull();
    } finally {
      vi.useRealTimers();
    }
  });

  it('tracks rolling 10-minute pace, warmup window, expiry, and clock rollback', () => {
    const tracker = new RollingPaceTracker();
    const baseMs = 1_700_000_000_000;

    // Empty state
    const empty = tracker.snapshot(50, baseMs);
    expect(empty.avgPerMin).toBe(0);
    expect(empty.etaSeconds).toBeNull();

    // Warmup: 10 leaves over 20s => 30.0/min, ETA for 30 leaves => 60s
    tracker.record(10, baseMs);
    const warmup = tracker.snapshot(30, baseMs + 20_000);
    expect(warmup.avgPerMin).toBeCloseTo(30, 2);
    expect(warmup.etaSeconds).toBe(60);
    expect(formatLeafAvgSpeed(warmup.avgPerMin)).toBe('30.0叶/分');
    expect(formatEtaDuration(30, warmup.etaSeconds, true)).toBe('1分');

    // Backward clock shift preserves buckets
    const rolled = tracker.snapshot(30, baseMs + 5_000);
    expect(rolled.windowCount).toBe(10);

    // Export and import across restart after 10s elapsed
    const exported = tracker.exportSnapshot(baseMs + 20_000);
    expect(exported).toBeDefined();
    const restored = new RollingPaceTracker();
    restored.importSnapshot(exported, baseMs + 30_000);
    const afterRestore = restored.snapshot(20, baseMs + 30_000);
    expect(afterRestore.windowCount).toBe(10);
    expect(afterRestore.avgPerMin).toBeCloseTo(20, 1);

    // Expiry past 10 minutes
    const expired = tracker.snapshot(30, baseMs + 600_000);
    expect(expired.windowCount).toBe(0);
    expect(expired.avgPerMin).toBe(0);
    expect(expired.etaSeconds).toBeNull();

    // Restart after silence uses new activeSinceMs
    const laterMs = baseMs + 700_000;
    tracker.record(5, laterMs);
    const restarted = tracker.snapshot(10, laterMs + 5_000);
    expect(restarted.avgPerMin).toBeCloseTo(60, 2);
  });

  it('formats leaf average speed and ETA durations consistently with Go backend', () => {
    expect(formatLeafAvgSpeed(0)).toBe('--');
    expect(formatLeafAvgSpeed(0.05)).toBe('<0.1叶/分');
    expect(formatLeafAvgSpeed(12.34)).toBe('12.3叶/分');
    expect(formatLeafAvgSpeed(125.6)).toBe('126叶/分');
    expect(formatLeafAvgSpeed(1250)).toBe('1.3K叶/分');
    expect(formatLeafAvgSpeed(1_500_000)).toBe('1.5M叶/分');

    expect(formatEtaDuration(0, null, false)).toBe('--');
    expect(formatEtaDuration(0, 0, true)).toBe('已完成');
    expect(formatEtaDuration(10, null, true)).toBe('--');
    expect(formatEtaDuration(10, 45, true)).toBe('45秒');
    expect(formatEtaDuration(10, 125, true)).toBe('2分5秒');
    expect(formatEtaDuration(10, 3900, true)).toBe('1小时5分');
    expect(formatEtaDuration(10, 93600, true)).toBe('1天2小时');
    expect(formatEtaDuration(10, 86400 * 100, true)).toBe('>99天');
  });

  it('persists paceWindow and remainingLeaves across save/load and syncs collectMany', () => {
    leafQueue.resetAll();
    leafQueue.confirmOnScreen(10);
    const taken = leafQueue.collectMany(4);
    expect(taken).toBe(4);
    syncPaceUiState();
    expect(uiState.avgSpeedPerMin).toBeGreaterThan(0);
    expect(uiState.etaSeconds).not.toBeNull();

    const payload = buildSavePayload();
    expect(payload.remainingLeaves).toBe(6);
    expect(payload.paceWindow).toBeDefined();

    // Reset and restore via applySavePayload
    leafQueue.resetAll();
    syncPaceUiState();
    expect(uiState.avgSpeedPerMin).toBe(0);
    expect(leafPaceTracker.snapshot(6).windowCount).toBe(0);

    const parsed = parseSavePayload(JSON.stringify(payload));
    expect(parsed).not.toBeNull();
    applySavePayload(parsed!);
    expect(leafPaceTracker.snapshot(6).windowCount).toBe(4);
    expect(uiState.avgSpeedPerMin).toBeGreaterThan(0);
  });
});
