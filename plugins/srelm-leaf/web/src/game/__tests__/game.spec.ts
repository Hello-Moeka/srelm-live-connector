import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { hydrateFromBackend } from '../../bridge/hydrate';
import { setBackendPersistenceEnabled, setHydrating } from '../../bridge/persistence';
import { processIncomingLeafEvent } from '../../bridge/srelmClient';
import { formatDecimal, formatWholeDecimal } from '../decimal';
import {
  applySavePayload,
  buildSavePayload,
  clearSaveStorage,
  consumePendingBoardRestore,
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
  SavedBoardState,
  saveToStorage,
  setBoardSnapshotProvider,
  setSuppressSaveOnUnload,
  startAutoSave,
  stopAutoSave,
} from '../save';
import {
  getMasterVolume,
  getShadersEnabled,
  loadSettingsFromStorage,
  setGiftFilterRaw,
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

  beforeEach(() => {
    resetProgressState();
    leafQueue.resetAll();
    setGiftFilterRaw('*');
    setBoardSnapshotProvider(null);
    setSuppressSaveOnUnload(false);
    setBackendPersistenceEnabled(false);
    setHydrating(false);
    stopAutoSave();
  });

  afterEach(async () => {
    stopAutoSave();
    vi.useRealTimers();
    setBoardSnapshotProvider(null);
    setSuppressSaveOnUnload(false);
    setBackendPersistenceEnabled(false);
    setHydrating(false);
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
});
