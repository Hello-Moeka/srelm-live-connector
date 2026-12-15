import { beforeEach, describe, expect, it } from 'vitest';
import { processIncomingLeafEvent } from '../../bridge/srelmClient';
import { formatDecimal, formatWholeDecimal } from '../decimal';
import {
  applySavePayload,
  buildSavePayload,
  isTutorialDone,
  markTutorialDone,
  parseSavePayload,
  resetProgressState,
  resetTutorialDoneFlag,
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

describe('Leaf game formulas and Srelm bridge', () => {
  beforeEach(() => {
    resetProgressState();
    leafQueue.resetAll();
    setGiftFilterRaw('*');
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
});
