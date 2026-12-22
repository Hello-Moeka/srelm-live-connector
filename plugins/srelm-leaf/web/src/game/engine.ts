import { Application, Assets, FederatedPointerEvent, Texture } from 'pixi.js';
import { LeafSoundPool, UiSoundBank } from './audio';
import { LeafBag } from './bag';
import { clearAllDropTextures, getDropDisplayWidth, getDropTexture, syncDropTextures } from './dropDb';
import { getCustomDropsVersion, resolveDropPoolForEvent } from './customDrops';
import { Decimal } from './decimal';
import { CursorFX, FXLayer, GoldParticles, resetEffectsTextures } from './effects';
import {
  BREATH_PERIOD_MS,
  LeafLayerManager,
  LeafSprite,
  LeafTextureSpec,
  resetGlowTexture,
} from './leaf';
import { SpatialLeafGrid } from './spatialGrid';
import {
  BOARD_LEAF_KINDS,
  BOARD_LEAF_STRIDE,
  consumePendingBagRestore,
  consumePendingBoardRestore,
  getDirtyEpoch,
  markSaveDirty,
  resetProgressState,
  resetTutorialDoneFlag,
  type SavedBagState,
  type SavedBoardState,
  saveToStorage,
  scheduleSaveToStorage,
  setBagSnapshotProvider,
  setBoardSnapshotProvider,
  setLiveSaveSyncHandler,
  syncSavedFingerprint,
} from './save';
import {
  getMasterVolume,
  getShadersEnabled,
  setMasterVolume as saveMasterVolume,
  setShadersEnabled as saveShadersEnabled,
} from './settings';
import {
  calcAutoBagReward,
  calcCollectLeafReward,
  calcManualBagReward,
  calcThrowBagReward,
  getBagCapacity,
  getBombRadius,
  getBombTriggerChance,
  getChainTargets,
  getDegradeConcurrency,
  getDegradeSeconds,
  getHazardGoldChance,
  getPickupSpeed,
  getPickupStrength,
  getSeqLength,
  getTouch1Chance,
  getTouch2Radius,
  getTntCount,
  getVoltHits,
  hasAutoPack,
  hasContinuousPickup,
  hasHazardSkill,
  hasLinkSkill,
  hasTouch1,
  LeafKind,
  maxChainDepth,
  progressState,
  rollInteger,
  rollLeafKind,
  addGold,
  addPpProgress,
} from './skills';
import { DEFAULT_POOL, DropPoolSpec, leafQueue, MAX_ON_SCREEN } from './state';
import { computeSeqBoxGeometry, DirectionIcons, DirectionKey, ThrownBag } from './thrownBag';
import { syncTutorialOverlay, TutorialController, TutorialHost, TutorialSpot } from './tutorial';
import {
  getGoldSpot,
  getGoldTarget,
  getSkillNodeSpot,
  IntakeTracker,
  syncPaceUiState,
  uiState,
  UpgradeTabKey,
} from './uiBridge';

const LEAF_BASE_SCALE = 0.25;
const SPAWN_INTERVAL_MS = 60;
const MAX_BATCH = 40;
const CELL_SIZE = 24;
const MARGIN = 24;
const THROWN_Z = 90;
const GOLD_PARTICLE_Z = 105;
const FX_Z = 80;
const GOLD_PARTICLE_MANUAL = 24;
const GOLD_PARTICLE_AUTO = 12;
const CELL_JITTER = 0.28;
const FALL_SPEED = 500;
const RELOCATE_WINDOW_MS = 300;
const BREATH_MAX_PER_FRAME = 320;
const TWO_PI = Math.PI * 2;

function packGridCell(col: number, row: number): number {
  return ((col & 0xffff) << 16) | (row & 0xffff);
}

function unpackGridCol(key: number): number {
  return key >> 16;
}

function unpackGridRow(key: number): number {
  return key & 0xffff;
}

function swapPopRemove<T>(arr: T[], indexMap: Map<T, number>, item: T): boolean {
  const idx = indexMap.get(item);
  if (idx === undefined) return false;
  indexMap.delete(item);
  const lastIdx = arr.length - 1;
  if (idx !== lastIdx) {
    const moved = arr[lastIdx];
    arr[idx] = moved;
    indexMap.set(moved, idx);
  }
  arr.pop();
  return true;
}

function swapPopInsert<T>(arr: T[], indexMap: Map<T, number>, item: T): void {
  if (indexMap.has(item)) return;
  indexMap.set(item, arr.length);
  arr.push(item);
}

export interface DirectionIconUrls {
  up: { filled: string; outline: string };
  down: { filled: string; outline: string };
  left: { filled: string; outline: string };
  right: { filled: string; outline: string };
}

export class LeafEngine implements TutorialHost {
  private app: Application | null = null;
  private sound: LeafSoundPool | null = null;
  private presetTextures: Texture[] = [];
  private dropTexVersion = -1;
  private dropSyncBusy = false;
  private remoteSyncGen = 0;

  private leafBag: LeafBag | null = null;
  private cursorFX: CursorFX | null = null;
  private goldParticles: GoldParticles | null = null;
  private intakeTracker = new IntakeTracker();
  private lastPaceSyncMs = 0;
  private lastGold = new Decimal(-1);
  private uiSfx: UiSoundBank | null = null;
  private fxForcedOff = false;
  private dirIcons: DirectionIcons | null = null;

  private tutorial: TutorialController | null = null;
  private tutorialSpawned = new Set<LeafSprite>();
  private tutorialStats = { picks: 0, thrown: 0, solved: 0 };
  private pendingTutorialReplay = false;
  private boardProvider: (() => SavedBoardState | null) | null = null;

  private layers: LeafLayerManager | null = null;
  private fx: FXLayer | null = null;
  private lastScreenW = 0;
  private lastScreenH = 0;
  private lastBagCapacityLv = -1;
  private lastPackLv = -1;

  private leaves: LeafSprite[] = [];
  private leafIndex = new Map<LeafSprite, number>();
  private enteringLeaves: LeafSprite[] = [];
  private enteringIndex = new Map<LeafSprite, number>();
  private collectingLeaves: LeafSprite[] = [];
  private collectingIndex = new Map<LeafSprite, number>();
  private landedLeaves: LeafSprite[] = [];
  private landedIndex = new Map<LeafSprite, number>();
  private specialLanded: LeafSprite[] = [];
  private specialIndex = new Map<LeafSprite, number>();
  private landedGrid = new SpatialLeafGrid<LeafSprite>(64);
  private queryScratch: LeafSprite[] = [];
  private hitScratch: Array<{ leaf: LeafSprite; d2: number }> = [];
  private breathSlice = 0;

  private thrownBags: ThrownBag[] = [];
  private draggedBag: ThrownBag | null = null;
  private activeBag: ThrownBag | null = null;

  private occupiedCells = new Set<number>();
  private cellByLeaf = new Map<LeafSprite, number>();
  private columnTop: number[] = [];
  private openColumnCount = 0;
  private openColsScratch: number[] = [];
  private columnRows = new Map<number, Set<number>>();
  private cachedBoardSnapshot: SavedBoardState | null = null;
  private boardSnapshotDirty = true;

  private spawnAccum = 0;
  private pointerDown = false;
  private lastPickupTime = 0;
  private pickupAccum = 0;
  private lastPointerX = 0;
  private lastPointerY = 0;
  private tutorialSyntheticLeaves = 0;
  private tutorialSyntheticByBag = new WeakMap<ThrownBag, number>();

  async mount(
    container: HTMLElement,
    leafUrls: string[],
    leafSoundUrls: string[],
    bagSheetUrl: string,
    rightClickUrl: string,
    dirIconUrls: DirectionIconUrls,
    uiSoundMap: Record<string, string>
  ): Promise<void> {
    const app = new Application();
    await app.init({
      resizeTo: container,
      backgroundAlpha: 0,
      antialias: true,
      autoDensity: true,
      resolution: Math.min(window.devicePixelRatio || 1, 2),
      powerPreference: 'high-performance',
      preference: 'webgl',
    });
    this.app = app;

    const canvas = app.canvas;
    canvas.style.position = 'absolute';
    canvas.style.top = '0';
    canvas.style.left = '0';
    canvas.style.zIndex = '0';
    container.appendChild(canvas);

    const masterVol = getMasterVolume();
    this.presetTextures = await Promise.all(leafUrls.map((u) => Assets.load<Texture>(u)));
    this.sound = new LeafSoundPool(leafSoundUrls, 4, uiState.localMuted ? 0 : masterVol);
    await syncDropTextures();
    this.dropTexVersion = getCustomDropsVersion();
    this.dirIcons = await this.loadDirectionIcons(dirIconUrls);

    const bagSheet = await Assets.load<Texture>(bagSheetUrl);
    const rightClickTex = await Assets.load<Texture>(rightClickUrl);

    this.leafBag = new LeafBag(bagSheet, rightClickTex, getBagCapacity());
    this.leafBag.relayout(app.screen.height);
    this.lastBagCapacityLv = -1;
    this.lastPackLv = -1;
    this.syncBagSkills(true);

    this.lastScreenW = app.screen.width;
    this.lastScreenH = app.screen.height;
    app.stage.sortableChildren = true;
    this.leafBag.zIndex = 100;
    app.stage.addChild(this.leafBag);

    this.layers = new LeafLayerManager(app.stage, app.screen.width, app.screen.height);
    this.fxForcedOff = new URLSearchParams(window.location.search).get('fx') === 'off';
    const shadersOn = !this.fxForcedOff && getShadersEnabled();
    this.layers.setShadersEnabled(shadersOn);
    uiState.shadersEnabled = getShadersEnabled();
    uiState.masterVolume = masterVol;

    this.fx = new FXLayer();
    this.fx.zIndex = FX_Z;
    app.stage.addChild(this.fx);

    this.leafBag.on('consumed', this.spawnThrownBag);
    this.leafBag.on('intake', this.onBagIntake);

    app.canvas.addEventListener('contextmenu', this.onContextMenu);
    app.canvas.addEventListener('mousedown', this.onMouseDown);
    app.stage.eventMode = 'static';
    app.stage.hitArea = app.screen;
    app.stage.on('pointerdown', this.onPointerDown);
    app.stage.on('globalpointermove', this.onPointerMove);
    app.stage.on('pointerup', this.onPointerUp);
    app.stage.on('pointerupoutside', this.onPointerUp);

    this.cursorFX = new CursorFX(app.stage, container);
    this.cursorFX.moveTo(app.screen.width / 2, app.screen.height / 2);
    app.canvas.style.cursor = 'none';

    this.goldParticles = new GoldParticles();
    this.goldParticles.zIndex = GOLD_PARTICLE_Z;
    app.stage.addChild(this.goldParticles);

    this.uiSfx = new UiSoundBank(uiSoundMap, {
      masterVolumePercent: uiState.localMuted ? 0 : masterVol,
      gains: { explosion: 0.1 / 0.6, electric: 0.1 / 0.6 },
    });

    this.lastGold = progressState.gold;
    uiState.panelOpen = false;
    uiState.endShiftModalOpen = false;

    const savedBoard = consumePendingBoardRestore();
    if (savedBoard) {
      this.restoreBoard(savedBoard);
    }
    const savedBag = consumePendingBagRestore();
    if (savedBag) {
      if (savedBag.bagCount > 0) {
        this.leafBag.restoreCount(savedBag.bagCount);
      }
      const validBags = savedBag.thrownBags.filter((cnt) => cnt > 0);
      for (let i = 0; i < validBags.length; i++) {
        this.restoreThrownBag(validBags[i], i, validBags.length);
      }
    }
    this.boardProvider = () => this.captureBoardSnapshot();
    setBoardSnapshotProvider(this.boardProvider);
    setBagSnapshotProvider((): SavedBagState | null => {
      const bagCount = this.leafBag?.getCount() ?? 0;
      const thrownBags = this.thrownBags.filter((b) => !b.isSolved()).map((b) => b.leafCount);
      return bagCount > 0 || thrownBags.length > 0 ? { bagCount, thrownBags } : null;
    });
    syncSavedFingerprint();
    setLiveSaveSyncHandler((cleared) => this.applyRemoteStateToLiveEngine(cleared));

    window.addEventListener('keydown', this.onKeyDown);
    app.ticker.add(this.onTick);
  }

  private async loadDirectionIcons(urls: DirectionIconUrls): Promise<DirectionIcons> {
    const [uf, uo, df, do_, lf, lo, rf, ro] = await Promise.all([
      Assets.load<Texture>(urls.up.filled),
      Assets.load<Texture>(urls.up.outline),
      Assets.load<Texture>(urls.down.filled),
      Assets.load<Texture>(urls.down.outline),
      Assets.load<Texture>(urls.left.filled),
      Assets.load<Texture>(urls.left.outline),
      Assets.load<Texture>(urls.right.filled),
      Assets.load<Texture>(urls.right.outline),
    ]);
    return {
      up: { filled: uf, outline: uo },
      down: { filled: df, outline: do_ },
      left: { filled: lf, outline: lo },
      right: { filled: rf, outline: ro },
    };
  }

  private applyRemoteStateToLiveEngine(cleared: boolean): void {
    const app = this.app;
    if (!app) return;
    const gen = ++this.remoteSyncGen;

    this.layers?.clearEffects();
    for (const leaf of this.leaves) {
      this.layers?.remove(leaf);
      leaf.destroy({ children: true });
    }
    this.leaves = [];
    this.tutorialSpawned.clear();
    for (const bag of this.thrownBags) {
      app.stage.removeChild(bag);
      bag.destroy({ children: true });
    }
    this.thrownBags = [];
    this.draggedBag = null;
    this.activeBag = null;
    this.fx?.clearEffects();
    this.goldParticles?.clear();
    this.clearLeafIndexes();
    this.columnTop = [];
    this.openColumnCount = 0;
    this.columnRows.clear();
    this.invalidateBoardSnapshot();
    this.intakeTracker.reset();
    if (cleared) {
      syncPaceUiState();
    }
    leafQueue.state.onScreen = 0;
    this.pointerDown = false;
    this.pickupAccum = 0;
    this.spawnAccum = 0;

    if (cleared) {
      if (this.tutorial?.running) {
        this.tutorial = null;
        syncTutorialOverlay(null);
      }
      this.tutorialSyntheticLeaves = 0;
      consumePendingBoardRestore();
      consumePendingBagRestore();
      this.leafBag?.resetCount();
      this.syncBagSkills(true);
      this.syncRuntimePreferencesFromSettings();
      if (uiState.panelOpen || uiState.hudEditMode) {
        this.setPanelCursor();
      } else {
        this.setGameCursor();
      }
      this.lastGold = progressState.gold;
      return;
    }

    this.syncRuntimePreferencesFromSettings();
    this.syncBagSkills(false);
    const savedBoard = consumePendingBoardRestore();
    if (savedBoard) {
      const missingDropTex = savedBoard.dropIds.some((id) => !getDropTexture(id));
      if (!missingDropTex) {
        this.restoreBoard(savedBoard);
      } else {
        this.cachedBoardSnapshot = savedBoard;
        this.boardSnapshotDirty = false;
        const epochBeforeSync = getDirtyEpoch();
        void syncDropTextures().then(() => {
          if (!this.app || this.remoteSyncGen !== gen || getDirtyEpoch() !== epochBeforeSync) return;
          this.dropTexVersion = getCustomDropsVersion();
          this.restoreBoard(savedBoard);
          syncSavedFingerprint();
        });
      }
    }
    const savedBag = consumePendingBagRestore();
    this.leafBag?.restoreCount(savedBag?.bagCount ?? 0);
    if (savedBag) {
      const validBags = savedBag.thrownBags.filter((cnt) => cnt > 0);
      for (let i = 0; i < validBags.length; i++) {
        this.restoreThrownBag(validBags[i], i, validBags.length);
      }
    }
    this.lastGold = progressState.gold;
    syncPaceUiState();
  }

  dispose(): void {
    setLiveSaveSyncHandler(null);
    setBagSnapshotProvider(null);
    if (this.boardProvider) {
      setBoardSnapshotProvider(null);
      this.boardProvider = null;
    }
    this.tutorial = null;
    this.pendingTutorialReplay = false;
    this.tutorialSpawned.clear();
    syncTutorialOverlay(null);

    this.cursorFX?.destroy();
    this.cursorFX = null;
    this.fx?.clearEffects();
    this.fx?.destroy({ children: true });
    this.fx = null;
    this.layers?.destroy();
    this.layers = null;
    this.goldParticles?.clear();
    this.goldParticles?.destroy({ children: true });
    this.goldParticles = null;
    this.intakeTracker.reset();
    syncPaceUiState();
    uiState.panelOpen = false;
    uiState.endShiftModalOpen = false;

    window.removeEventListener('keydown', this.onKeyDown);
    if (this.app) {
      this.app.ticker.remove(this.onTick);
      this.app.stage.off('pointerdown', this.onPointerDown);
      this.app.stage.off('globalpointermove', this.onPointerMove);
      this.app.stage.off('pointerup', this.onPointerUp);
      this.app.stage.off('pointerupoutside', this.onPointerUp);
      this.app.canvas.removeEventListener('contextmenu', this.onContextMenu);
      this.app.canvas.removeEventListener('mousedown', this.onMouseDown);
      this.app.destroy({ removeView: true }, { children: true, texture: false });
      this.app = null;
      resetGlowTexture();
      resetEffectsTextures();
    }

    this.sound?.dispose();
    this.sound = null;
    this.uiSfx?.dispose();
    this.uiSfx = null;
    this.leafBag?.destroy({ children: true });
    this.leafBag = null;
    this.thrownBags = [];
    this.draggedBag = null;
    this.activeBag = null;
    this.clearLeafIndexes();
    this.columnTop = [];
    this.openColumnCount = 0;
    this.columnRows.clear();
    this.cachedBoardSnapshot = null;
    this.boardSnapshotDirty = true;
    this.presetTextures = [];
    clearAllDropTextures();
    this.dropTexVersion = -1;
    this.remoteSyncGen++;
  }

  private onBagIntake = (count: number) => {
    this.intakeTracker.noteIntake(count);
  };

  private onTick = () => {
    const app = this.app;
    if (!app) return;
    const dtMs = app.ticker.deltaMS;

    if (this.pendingTutorialReplay && !uiState.panelOpen) {
      this.pendingTutorialReplay = false;
      const tut = new TutorialController(this);
      this.tutorial = tut;
      tut.start();
      syncTutorialOverlay(tut);
    }

    this.tutorial?.tick(dtMs);
    syncTutorialOverlay(this.tutorial);
    this.pollDropTextures();
    this.dispatchSpawns(dtMs);

    if (app.screen.width !== this.lastScreenW || app.screen.height !== this.lastScreenH) {
      this.lastScreenW = app.screen.width;
      this.lastScreenH = app.screen.height;
      this.layers?.resize(app.screen.width, app.screen.height);
      this.leafBag?.relayout(app.screen.height);
      const nextCols = Math.max(1, Math.floor((app.screen.width - MARGIN * 2) / CELL_SIZE));
      const nextTop = Array(nextCols).fill(0);
      this.columnRows.forEach((rowsSet, col) => {
        if (col < 0 || col >= nextCols) return;
        let top = 0;
        rowsSet.forEach((r) => {
          if (r + 1 > top) top = r + 1;
        });
        nextTop[col] = top;
      });
      this.columnTop = nextTop;
      this.recomputeOpenColumnCount();
      this.invalidateBoardSnapshot();
    }

    this.layers?.update(dtMs, this.specialLanded);

    for (let i = this.enteringLeaves.length - 1; i >= 0; i--) {
      const leaf = this.enteringLeaves[i];
      if (leaf.enterRemainMs <= RELOCATE_WINDOW_MS) {
        this.maybeRelocate(leaf);
      }
      leaf.updateEnter(dtMs);
      if (leaf.kind !== 'normal') {
        this.layers?.syncLeafGlow(leaf);
      }
      if (leaf.stateNow === 'landed') {
        swapPopRemove(this.enteringLeaves, this.enteringIndex, leaf);
        this.registerLanded(leaf);
      }
    }

    for (let i = this.collectingLeaves.length - 1; i >= 0; i--) {
      const leaf = this.collectingLeaves[i];
      const done = leaf.updateCollect(dtMs);
      if (!done && leaf.kind !== 'normal') {
        this.layers?.syncLeafGlow(leaf);
      }
      if (done) {
        this.removeLeaf(leaf);
      }
    }

    const timeAngle = (app.ticker.lastTime / BREATH_PERIOD_MS) * TWO_PI;
    for (let i = this.specialLanded.length - 1; i >= 0; i--) {
      this.specialLanded[i].updateIdle(timeAngle);
    }

    if (!uiState.panelOpen) {
      const landedCount = this.landedLeaves.length;
      if (landedCount <= BREATH_MAX_PER_FRAME) {
        for (let i = 0; i < landedCount; i++) {
          const leaf = this.landedLeaves[i];
          if (leaf.kind === 'normal') {
            leaf.updateIdle(timeAngle);
          }
        }
      } else {
        const stride = Math.max(1, Math.ceil(landedCount / BREATH_MAX_PER_FRAME));
        this.breathSlice = (this.breathSlice + 1) % stride;
        for (let i = this.breathSlice; i < landedCount; i += stride) {
          const leaf = this.landedLeaves[i];
          if (leaf.kind === 'normal') {
            leaf.updateIdle(timeAngle);
          }
        }
      }
    }

    this.leafBag?.update();
    this.intakeTracker.update();
    const paceNowMs = Date.now();
    if (paceNowMs - this.lastPaceSyncMs >= 500) {
      this.lastPaceSyncMs = paceNowMs;
      syncPaceUiState(paceNowMs);
    }
    this.tickAutoPack();

    const screen = { width: app.screen.width, height: app.screen.height };
    this.tickThrownBags(dtMs, screen);
    if (!this.activeBag || !this.thrownBags.includes(this.activeBag) || this.activeBag.isSolved()) {
      this.refreshActiveBag();
    }

    if (this.pointerDown && hasContinuousPickup()) {
      this.tickContinuousPickup(dtMs);
    }

    if (!progressState.gold.eq(this.lastGold)) {
      this.lastGold = progressState.gold;
      uiState.goldPulseSeq += 1;
    }

    this.syncBagSkills();
    this.fx?.update(dtMs);
    this.goldParticles?.update(dtMs);
    this.cursorFX?.update(dtMs);
  };

  private tickContinuousPickup(dtMs: number): void {
    if (uiState.panelOpen || uiState.hudEditMode) return;
    const cd = this.pickupCooldownMs();
    if (!Number.isFinite(cd) || cd <= 0) return;
    this.pickupAccum += dtMs;
    let guard = 0;
    while (this.pickupAccum >= cd && guard++ < 10) {
      this.pickupAccum -= cd;
      this.tryPickupAt(this.lastPointerX, this.lastPointerY);
    }
  }

  private pollDropTextures(): void {
    const ver = getCustomDropsVersion();
    if (ver === this.dropTexVersion || this.dropSyncBusy) return;
    this.dropTexVersion = ver;
    this.dropSyncBusy = true;
    void syncDropTextures().finally(() => {
      this.dropSyncBusy = false;
    });
  }

  private dispatchSpawns(dtMs: number): void {
    if (this.tutorial?.running) return;
    this.spawnAccum += dtMs;
    while (this.spawnAccum >= SPAWN_INTERVAL_MS) {
      this.spawnAccum -= SPAWN_INTERVAL_MS;
      if (!this.canSpawnMore()) return;
      const batch = leafQueue.reserveBatch(this.batchSize());
      if (batch.length === 0) return;
      let spawnedTotal = 0;
      for (let i = 0; i < batch.length; i++) {
        const seg = batch[i];
        const count = this.spawnLeaves(seg.count, seg.pool);
        spawnedTotal += count;
        if (count < seg.count) {
          leafQueue.refundBatch([{ count: seg.count - count, pool: seg.pool }, ...batch.slice(i + 1)]);
          break;
        }
      }
      leafQueue.confirmOnScreen(spawnedTotal);
    }
  }

  private canSpawnMore(): boolean {
    return !(this.leaves.length >= MAX_ON_SCREEN || leafQueue.state.pending <= 0 || this.isGridFull());
  }

  private batchSize(): number {
    const est = (leafQueue.state.pending * SPAWN_INTERVAL_MS) / 2000;
    return Math.max(1, Math.min(MAX_BATCH, Math.round(est)));
  }

  private totalRows(): number {
    const h = this.app ? this.app.screen.height : 0;
    return Math.max(1, Math.floor((h - MARGIN * 2) / CELL_SIZE));
  }

  private invalidateBoardSnapshot(): void {
    this.boardSnapshotDirty = true;
  }

  private recomputeOpenColumnCount(): void {
    const rows = this.totalRows();
    let count = 0;
    for (let c = 0; c < this.columnTop.length; c++) {
      if (this.columnTop[c] < rows) count++;
    }
    this.openColumnCount = count;
  }

  private setColumnTop(col: number, nextTop: number): void {
    if (col < 0 || col >= this.columnTop.length) return;
    const rows = this.totalRows();
    const wasOpen = this.columnTop[col] < rows;
    const isOpen = nextTop < rows;
    this.columnTop[col] = nextTop;
    if (wasOpen !== isOpen) {
      this.openColumnCount += isOpen ? 1 : -1;
    }
  }

  private openColumns(): number[] {
    const out = this.openColsScratch;
    out.length = 0;
    if (this.columnTop.length === 0 || this.openColumnCount <= 0) return out;
    const rows = this.totalRows();
    for (let c = 0; c < this.columnTop.length; c++) {
      if (this.columnTop[c] < rows) out.push(c);
    }
    return out;
  }

  private isGridFull(): boolean {
    return this.columnTop.length > 0 && this.openColumnCount <= 0;
  }

  private spawnLeaves(count: number, pool: DropPoolSpec): number {
    const app = this.app;
    if (!app) return 0;
    const { width, height } = app.screen;
    const specs = this.resolvePoolTextures(pool);
    if (specs.length === 0) return 0;

    let spawned = 0;
    for (let i = 0; i < count && !(this.leaves.length >= MAX_ON_SCREEN || this.isGridFull()); i++) {
      const spec = specs[Math.floor(Math.random() * specs.length)];
      const leaf = new LeafSprite(spec, rollLeafKind());
      const target = this.pickScatterTarget(width, height);
      const startX = target.x + (Math.random() * 2 - 1) * 30;
      const startY = -spec.displaySize - 20 - Math.random() * 80;
      const dur = ((target.y - startY) / FALL_SPEED) * 1000;
      leaf.startEnter(startX, startY, target.x, target.y, dur);
      this.addActiveLeaf(leaf, app);
      this.cellByLeaf.set(leaf, target.cell);
      spawned++;
    }
    if (spawned > 0) {
      this.invalidateBoardSnapshot();
      markSaveDirty();
    }
    return spawned;
  }

  private resolvePoolTextures(pool: DropPoolSpec): LeafTextureSpec[] {
    const specs: LeafTextureSpec[] = [];
    if (pool.usePresets) {
      for (let i = 0; i < this.presetTextures.length; i++) {
        const tex = this.presetTextures[i];
        specs.push({
          texture: tex,
          displaySize: Math.round(tex.width * LEAF_BASE_SCALE),
          presetIndex: i,
        });
      }
    }
    for (const id of pool.customIds) {
      const tex = getDropTexture(id);
      if (tex) {
        specs.push({ texture: tex, displaySize: getDropDisplayWidth(tex), dropId: id });
      }
    }
    if (specs.length === 0) {
      for (let i = 0; i < this.presetTextures.length; i++) {
        const tex = this.presetTextures[i];
        specs.push({
          texture: tex,
          displaySize: Math.round(tex.width * LEAF_BASE_SCALE),
          presetIndex: i,
        });
      }
    }
    return specs;
  }

  private pickScatterTarget(screenW: number, screenH: number): { x: number; y: number; cell: number } {
    if (this.columnTop.length === 0) {
      const cols = Math.max(1, Math.floor((screenW - MARGIN * 2) / CELL_SIZE));
      this.columnTop = Array(cols).fill(0);
      this.openColumnCount = cols;
    }
    const cols = this.columnTop.length;
    const open = this.openColumns();
    const jitter = CELL_SIZE * CELL_JITTER;

    if (open.length === 0) {
      const rows = this.totalRows();
      const col = Math.floor(Math.random() * cols);
      const row = Math.min(this.columnTop[col], rows - 1);
      const x = MARGIN + col * CELL_SIZE + CELL_SIZE / 2 + (Math.random() * 2 - 1) * jitter;
      const y = screenH - MARGIN - row * CELL_SIZE - CELL_SIZE / 2 + (Math.random() * 2 - 1) * jitter;
      const cell = packGridCell(col, row);
      this.rowsFor(col).add(row);
      this.occupiedCells.add(cell);
      return { x, y, cell };
    }

    const chosenCol = open[Math.floor(Math.random() * open.length)];
    const settled = this.settleColumn(chosenCol);
    const x = MARGIN + settled.col * CELL_SIZE + CELL_SIZE / 2 + (Math.random() * 2 - 1) * jitter;
    const y = screenH - MARGIN - settled.row * CELL_SIZE - CELL_SIZE / 2 + (Math.random() * 2 - 1) * jitter;
    const cell = packGridCell(settled.col, settled.row);
    this.setColumnTop(settled.col, Math.max(this.columnTop[settled.col] ?? 0, settled.row + 1));
    this.rowsFor(settled.col).add(settled.row);
    this.occupiedCells.add(cell);
    return { x, y, cell };
  }

  private settleColumn(col: number): { col: number; row: number } {
    const totalCols = this.columnTop.length;
    let c = col;
    let r = this.columnTop[c];
    while (r > 0) {
      if (!this.isOccupied(c, r - 1)) {
        r--;
        continue;
      }
      const leftOpen = c - 1 >= 0 && !this.isOccupied(c - 1, r - 1);
      const rightOpen = c + 1 < totalCols && !this.isOccupied(c + 1, r - 1);
      if (leftOpen && rightOpen) {
        c += Math.random() < 0.5 ? -1 : 1;
        r--;
      } else if (leftOpen) {
        c--;
        r--;
      } else if (rightOpen) {
        c++;
        r--;
      } else {
        break;
      }
    }
    return { col: c, row: r };
  }

  private isOccupied(col: number, row: number): boolean {
    return this.occupiedCells.has(packGridCell(col, row));
  }

  private maybeRelocate(leaf: LeafSprite): void {
    const app = this.app;
    if (!app || !leaf.canRelocate) return;
    const cell = this.cellByLeaf.get(leaf);
    if (cell === undefined) return;
    const col = unpackGridCol(cell);
    const row = unpackGridRow(cell);
    if (row === 0 || this.rowsFor(col).has(row - 1)) {
      return;
    }

    this.freeCell(leaf);
    const next = this.settleColumn(col);
    if (next.row >= row) {
      this.rowsFor(col).add(row);
      let top = 0;
      this.rowsFor(col).forEach((r) => {
        if (r + 1 > top) top = r + 1;
      });
      this.setColumnTop(col, top);
      this.occupiedCells.add(cell);
      this.cellByLeaf.set(leaf, cell);
      return;
    }

    const jitter = CELL_SIZE * CELL_JITTER;
    const tx = MARGIN + next.col * CELL_SIZE + CELL_SIZE / 2 + (Math.random() * 2 - 1) * jitter;
    const ty = app.screen.height - MARGIN - next.row * CELL_SIZE - CELL_SIZE / 2 + (Math.random() * 2 - 1) * jitter;
    const nextCell = packGridCell(next.col, next.row);
    this.setColumnTop(next.col, Math.max(this.columnTop[next.col] ?? 0, next.row + 1));
    this.rowsFor(next.col).add(next.row);
    this.occupiedCells.add(nextCell);
    this.cellByLeaf.set(leaf, nextCell);
    const dist = Math.hypot(tx - leaf.x, ty - leaf.y);
    leaf.retarget(tx, ty, (dist / FALL_SPEED) * 1000);
    this.invalidateBoardSnapshot();
    markSaveDirty();
  }

  private freeCell(leaf: LeafSprite): void {
    const cell = this.cellByLeaf.get(leaf);
    if (cell === undefined) return;
    const col = unpackGridCol(cell);
    const row = unpackGridRow(cell);
    this.occupiedCells.delete(cell);
    const set = this.rowsFor(col);
    set.delete(row);
    let top = 0;
    set.forEach((r) => {
      if (r + 1 > top) top = r + 1;
    });
    this.setColumnTop(col, top);
    this.cellByLeaf.delete(leaf);
  }

  private rowsFor(col: number): Set<number> {
    let set = this.columnRows.get(col);
    if (!set) {
      set = new Set<number>();
      this.columnRows.set(col, set);
    }
    return set;
  }

  private onPointerDown = (e: FederatedPointerEvent) => {
    if (uiState.hudEditMode) return;
    if (e.button === 1) {
      if (!this.tutorialAllows('panelToggle')) return;
      this.togglePanelInternal();
      return;
    }
    if (uiState.panelOpen) return;
    if (e.button === 2) {
      if (!this.tutorialAllows('rightClick')) return;
      const bag = this.leafBag;
      if (bag?.isFull() && !bag.isConsuming() && bag.containsPoint(e.global.x, e.global.y)) {
        this.uiSfx?.play('currency');
        bag.consume();
        scheduleSaveToStorage(250, 500);
      }
      return;
    }
    if (e.button !== 0 || this.draggedBag) return;
    const thrown = this.pickThrownBag(e.global.x, e.global.y);
    if (thrown) {
      if (!this.tutorialAllows('drag')) return;
      this.startDrag(thrown, e.global.x, e.global.y);
      return;
    }
    if (this.tutorialAllows('pick')) {
      this.pointerDown = true;
      this.pickupAccum = 0;
      this.lastPointerX = e.global.x;
      this.lastPointerY = e.global.y;
      this.cursorFX?.moveTo(e.global.x, e.global.y);
      this.tryPickupAt(e.global.x, e.global.y);
    }
  };

  private onPointerMove = (e: FederatedPointerEvent) => {
    if (uiState.panelOpen || uiState.hudEditMode) return;
    const rawTarget = (e.originalEvent as Event | undefined)?.target;
    const overInteractiveDom =
      rawTarget != null && this.app != null && rawTarget !== this.app.canvas;
    this.cursorFX?.setVisible(!overInteractiveDom);
    this.lastPointerX = e.global.x;
    this.lastPointerY = e.global.y;
    this.cursorFX?.moveTo(e.global.x, e.global.y);
    if (this.draggedBag && this.app) {
      this.draggedBag.moveTo(e.global.x, e.global.y, {
        width: this.app.screen.width,
        height: this.app.screen.height,
      });
    }
  };

  private onPointerUp = () => {
    this.pointerDown = false;
    this.pickupAccum = 0;
    if (this.draggedBag) {
      this.draggedBag.endDrag();
      this.draggedBag = null;
    }
  };

  private pickThrownBag(gx: number, gy: number): ThrownBag | null {
    for (let i = this.thrownBags.length - 1; i >= 0; i--) {
      const b = this.thrownBags[i];
      if (b.containsPoint(gx, gy)) return b;
    }
    return null;
  }

  private addActiveLeaf(leaf: LeafSprite, app: Application): void {
    if (this.layers) {
      this.layers.add(leaf);
    } else {
      app.stage.addChild(leaf);
    }
    swapPopInsert(this.leaves, this.leafIndex, leaf);
    swapPopInsert(this.enteringLeaves, this.enteringIndex, leaf);
  }

  private registerLanded(leaf: LeafSprite, notifyDirty = true): void {
    swapPopInsert(this.landedLeaves, this.landedIndex, leaf);
    if (leaf.kind !== 'normal') {
      swapPopInsert(this.specialLanded, this.specialIndex, leaf);
    }
    this.landedGrid.insert(leaf);
    if (notifyDirty) {
      this.invalidateBoardSnapshot();
      markSaveDirty();
    }
  }

  private unregisterLanded(leaf: LeafSprite): void {
    swapPopRemove(this.landedLeaves, this.landedIndex, leaf);
    swapPopRemove(this.specialLanded, this.specialIndex, leaf);
    this.landedGrid.remove(leaf);
  }

  private beginCollectingLeaf(leaf: LeafSprite, target: { x: number; y: number }): void {
    this.freeCell(leaf);
    swapPopRemove(this.enteringLeaves, this.enteringIndex, leaf);
    this.unregisterLanded(leaf);
    swapPopInsert(this.collectingLeaves, this.collectingIndex, leaf);
    this.layers?.moveToCollecting(leaf);
    leaf.startCollect(target);
    this.invalidateBoardSnapshot();
  }

  private clearLeafIndexes(): void {
    this.leaves = [];
    this.leafIndex.clear();
    this.enteringLeaves = [];
    this.enteringIndex.clear();
    this.collectingLeaves = [];
    this.collectingIndex.clear();
    this.landedLeaves = [];
    this.landedIndex.clear();
    this.specialLanded = [];
    this.specialIndex.clear();
    this.landedGrid.clear();
    this.queryScratch.length = 0;
    this.cellByLeaf.clear();
    this.occupiedCells.clear();
  }

  private hitTestArea(gx: number, gy: number, skipSortIfCountAtMost = 1): LeafSprite[] {
    const candidates = this.landedGrid.queryRadius(gx, gy, 40, this.queryScratch);
    if (candidates.length === 0) return [];
    const hits = this.hitScratch;
    hits.length = 0;
    for (let i = 0; i < candidates.length; i++) {
      const leaf = candidates[i];
      if (!leaf.isPickable()) continue;
      const dx = leaf.x - gx;
      const dy = leaf.y - gy;
      hits.push({ leaf, d2: dx * dx + dy * dy });
    }
    if (hits.length > 1 && hits.length > skipSortIfCountAtMost) {
      hits.sort((a, b) => a.d2 - b.d2);
    }
    const out: LeafSprite[] = [];
    for (let i = 0; i < hits.length; i++) {
      out.push(hits[i].leaf);
    }
    return out;
  }

  private tryPickupAt(gx: number, gy: number): void {
    this.cursorFX?.trigger(gx, gy);
    const now = performance.now();
    if (now - this.lastPickupTime < this.pickupCooldownMs()) return;
    const strength = getPickupStrength();
    const bag = this.leafBag;
    let bagRoom = bag ? bag.getCapacity() - bag.getCount() : 0;
    const skipLimit = bagRoom >= strength ? strength : bagRoom > 0 ? bagRoom : 1;
    const candidates = this.hitTestArea(gx, gy, skipLimit);
    if (candidates.length === 0) return;

    let remStrength = strength;
    const picked: LeafSprite[] = [];
    for (const leaf of candidates) {
      if (remStrength <= 0) break;
      if (leaf.kind === 'gold') {
        picked.push(leaf);
        remStrength--;
        continue;
      }
      if (bagRoom > 0) {
        picked.push(leaf);
        remStrength--;
        bagRoom--;
      }
    }
    if (picked.length === 0) {
      if (bag?.isFull() && !bag.isPulseActive()) bag.shake();
      return;
    }
    this.lastPickupTime = now;
    for (const leaf of picked) {
      this.collectLeaf(leaf);
    }
  }

  private pickupCooldownMs(): number {
    const spd = getPickupSpeed();
    return !Number.isFinite(spd) || spd <= 0 ? Infinity : 1000 / spd;
  }

  private collectLeaf(leaf: LeafSprite): void {
    const isTutorialLeaf = this.tutorialSpawned.has(leaf);
    if (!isTutorialLeaf) {
      leafQueue.collectOne();
      syncPaceUiState();
    }
    if (this.tutorial?.running) {
      this.tutorialStats.picks += 1;
    }
    if (leaf.kind === 'gold') {
      this.collectGoldLeaf(leaf);
      return;
    }
    const kind = leaf.kind;
    const lx = leaf.x;
    const ly = leaf.y;
    const reward = calcCollectLeafReward(kind);
    for (let ex = 0; ex < reward.extraLeaves && this.leafBag && !this.leafBag.isFull(); ex++) {
      const full = this.leafBag.collect();
      this.leafBag.pulseCollect(full);
    }
    if (reward.gold.gt(0)) addGold(reward.gold);
    if (reward.pp.gt(0)) addPpProgress(reward.pp);
    this.sound?.playRandom();
    this.beginCollectingLeaf(leaf, this.leafBag?.getCollectTarget() ?? { x: 0, y: 0 });
    if (this.leafBag) {
      const full = this.leafBag.collect();
      this.leafBag.pulseCollect(full);
    }
    if (kind === 'charged') {
      this.collectPerformance('charged', lx, ly);
    } else if (kind === 'bomb') {
      this.collectPerformance('bomb', lx, ly);
    }
    if (!isTutorialLeaf) {
      scheduleSaveToStorage(300, 750);
    }
  }

  private collectGoldLeaf(leaf: LeafSprite): void {
    const reward = calcCollectLeafReward('gold');
    if (reward.gold.gt(0)) addGold(reward.gold);
    if (reward.pp.gt(0)) addPpProgress(reward.pp);
    this.sound?.playRandom();
    this.intakeTracker.noteIntake(1);
    leaf.goldify();
    this.layers?.onLeafGoldified(leaf);

    const fallbackTarget = {
      x: (this.app?.screen.width ?? 1280) - 80,
      y: 42,
    };
    const target = getGoldTarget() ?? fallbackTarget;
    const lx = leaf.x;
    const ly = leaf.y;
    this.beginCollectingLeaf(leaf, target);
    this.fx?.goldRing(lx, ly, 64);

    if (hasTouch1() && rollInteger(getTouch1Chance()) > 0) {
      this.aoeGoldify(lx, ly);
    }
    if (this.app) {
      uiState.goldPulseSeq += 1;
      this.goldParticles?.burst(lx, ly, target.x, target.y, 8);
    }
    scheduleSaveToStorage(500);
  }

  private aoeGoldify(cx: number, cy: number): void {
    const r = getTouch2Radius();
    const hits = this.landedGrid.queryRadius(cx, cy, r, this.queryScratch);
    if (hits.length === 0) return;
    const snapshot = hits.slice();
    const target = getGoldTarget() ?? { x: cx, y: cy };
    let collected = 0;
    for (let i = snapshot.length - 1; i >= 0; i--) {
      const leaf = snapshot[i];
      if (!leaf.isPickable()) continue;
      if (!this.tutorialSpawned.has(leaf)) {
        collected++;
      }
      const reward = calcCollectLeafReward('gold');
      if (reward.gold.gt(0)) addGold(reward.gold);
      this.intakeTracker.noteIntake(1);
      const lx = leaf.x;
      const ly = leaf.y;
      leaf.goldify();
      this.layers?.onLeafGoldified(leaf);
      this.beginCollectingLeaf(leaf, target);
      this.fx?.goldRing(lx, ly, 52);
      markSaveDirty();
    }
    if (collected > 0) {
      leafQueue.collectMany(collected);
      syncPaceUiState();
      scheduleSaveToStorage(500);
    }
  }

  private collectPerformance(kind: 'charged' | 'bomb', cx: number, cy: number, depth = 0): void {
    const bag = this.leafBag;
    if (!bag || bag.isFull() || (kind === 'bomb' && Math.random() >= getBombTriggerChance())) {
      return;
    }
    if (kind === 'bomb') {
      this.fx?.shockwave(cx, cy, getBombRadius());
      this.uiSfx?.play('explosion');
    } else {
      this.uiSfx?.play('electric');
    }

    const targets: LeafSprite[] = [];
    if (kind === 'bomb') {
      const nearby = this.landedGrid.queryRadius(cx, cy, getBombRadius(), this.queryScratch);
      for (let i = 0; i < nearby.length; i++) {
        if (nearby[i].isPickable()) targets.push(nearby[i]);
      }
      const limit = Math.min(getTntCount(), targets.length);
      for (let i = 0; i < limit; i++) {
        const j = i + Math.floor(Math.random() * (targets.length - i));
        const tmp = targets[i];
        targets[i] = targets[j];
        targets[j] = tmp;
      }
      targets.length = limit;
    } else {
      const total = this.landedLeaves.length;
      const limit = Math.min(getChainTargets() * getVoltHits(), total);
      if (limit > 0) {
        if (limit >= total * 0.5) {
          for (let i = 0; i < total; i++) {
            const leaf = this.landedLeaves[i];
            if (leaf.isPickable()) targets.push(leaf);
          }
          const capped = Math.min(limit, targets.length);
          for (let i = 0; i < capped; i++) {
            const j = i + Math.floor(Math.random() * (targets.length - i));
            const tmp = targets[i];
            targets[i] = targets[j];
            targets[j] = tmp;
          }
          targets.length = capped;
        } else {
          const pickedIdx = new Set<number>();
          let attempts = 0;
          const maxAttempts = limit * 4;
          while (pickedIdx.size < limit && attempts < maxAttempts) {
            attempts++;
            const idx = Math.floor(Math.random() * total);
            if (pickedIdx.has(idx)) continue;
            const leaf = this.landedLeaves[idx];
            if (leaf && leaf.isPickable()) {
              pickedIdx.add(idx);
              targets.push(leaf);
            }
          }
        }
      }
    }

    const bagTarget = bag.getCollectTarget();
    const collectedMeta: Array<{ x: number; y: number; kind: LeafKind }> = [];
    let realCollected = 0;
    for (let i = 0; i < targets.length; i++) {
      const leaf = targets[i];
      if (bag.isFull()) break;
      collectedMeta.push({ x: leaf.x, y: leaf.y, kind: leaf.kind });
      if (!this.tutorialSpawned.has(leaf)) {
        realCollected++;
      }
      this.beginCollectingLeaf(leaf, bagTarget);
      const full = bag.collect();
      bag.pulseCollect(full);
    }

    if (realCollected > 0) {
      leafQueue.collectMany(realCollected);
      syncPaceUiState();
      scheduleSaveToStorage(300, 750);
    }

    if (kind === 'charged') {
      const boltLimit = Math.min(collectedMeta.length, getChainTargets());
      for (let i = 0; i < boltLimit; i++) {
        const hit = collectedMeta[i];
        this.fx?.lightning(cx, cy, hit.x, hit.y);
      }
    }

    if (depth === 0 && hasHazardSkill() && rollInteger(getHazardGoldChance()) > 0) {
      this.aoeGoldify(cx, cy);
    }

    if (hasLinkSkill() && depth < maxChainDepth()) {
      for (const hit of collectedMeta) {
        if (kind === 'charged' && hit.kind === 'bomb') {
          this.collectPerformance('bomb', hit.x, hit.y, depth + 1);
        } else if (kind === 'bomb' && hit.kind === 'charged') {
          this.collectPerformance('charged', hit.x, hit.y, depth + 1);
        }
      }
    }
  }

  private removeLeaf(leaf: LeafSprite): void {
    this.freeCell(leaf);
    swapPopRemove(this.enteringLeaves, this.enteringIndex, leaf);
    swapPopRemove(this.collectingLeaves, this.collectingIndex, leaf);
    this.unregisterLanded(leaf);
    swapPopRemove(this.leaves, this.leafIndex, leaf);
    this.layers?.remove(leaf);
    leaf.destroy({ children: true });
    this.invalidateBoardSnapshot();
  }

  private onContextMenu = (e: Event) => {
    e.preventDefault();
  };

  private onMouseDown = (e: MouseEvent) => {
    if (e.button === 1) e.preventDefault();
  };

  private spawnThrownBag = (leafCount: number) => {
    const app = this.app;
    const bag = this.leafBag;
    if (!app || !bag || !this.dirIcons) return;
    if (this.tutorial?.running) {
      this.tutorialStats.thrown += 1;
    }
    const thrown = new ThrownBag(bag.getTiedTexture(), this.dirIcons, leafCount, getSeqLength());
    const start = bag.getCollectTarget();
    const vel = ThrownBag.randomLaunchVelocity();
    thrown.launch(start.x, start.y - 48, vel.vx, vel.vy);
    thrown.zIndex = THROWN_Z;
    app.stage.addChild(thrown);
    this.thrownBags.push(thrown);
    if (this.tutorialSyntheticLeaves > 0) {
      const synthetic = Math.min(leafCount, this.tutorialSyntheticLeaves);
      this.tutorialSyntheticLeaves -= synthetic;
      this.tutorialSyntheticByBag.set(thrown, synthetic);
    }

    const reward = calcThrowBagReward();
    if (reward.gold.gt(0)) addGold(reward.gold);
    if (reward.pp.gt(0)) addPpProgress(reward.pp);
    this.refreshActiveBag();
    if (this.tutorial?.running) {
      markSaveDirty();
    } else {
      scheduleSaveToStorage(250);
    }
  };

  private restoreThrownBag(leafCount: number, index: number, total: number): void {
    const app = this.app;
    const bag = this.leafBag;
    if (!app || !bag || !this.dirIcons) return;
    const thrown = new ThrownBag(bag.getTiedTexture(), this.dirIcons, leafCount, getSeqLength());
    const screen = { width: app.screen.width, height: app.screen.height };
    const minX = Math.min(Math.max(120, screen.width - 120), 260);
    const maxX = Math.max(minX, screen.width - 120);
    const ratio = total <= 1 ? 0.5 : index / (total - 1);
    const x = minX + (maxX - minX) * ratio;
    thrown.placeSettled(x, screen.height, screen);
    thrown.zIndex = THROWN_Z;
    app.stage.addChild(thrown);
    this.thrownBags.push(thrown);
    this.refreshActiveBag();
  }

  private mapDirection(key: string): DirectionKey | null {
    switch (key) {
      case 'ArrowUp':
        return 'up';
      case 'ArrowDown':
        return 'down';
      case 'ArrowLeft':
        return 'left';
      case 'ArrowRight':
        return 'right';
      default:
        return null;
    }
  }

  private onKeyDown = (e: KeyboardEvent) => {
    if (e.isComposing) return;
    const target = e.target as HTMLElement | null;
    const isInputTarget =
      !!target &&
      (target.tagName === 'INPUT' ||
        target.tagName === 'TEXTAREA' ||
        target.tagName === 'SELECT' ||
        target.isContentEditable);

    if (e.key === 'Escape') {
      if (uiState.hudEditMode) {
        e.preventDefault();
        this.exitHudEditMode();
        return;
      }
      if (uiState.endShiftModalOpen) {
        e.preventDefault();
        uiState.endShiftModalOpen = false;
        this.uiSfx?.play('menu_close');
        return;
      }
      if (uiState.panelOpen) {
        e.preventDefault();
        this.closePanel();
        return;
      }
    }

    if (isInputTarget) return;

    if (e.key === 'Tab') {
      e.preventDefault();
      if (!this.tutorialAllows('panelToggle')) return;
      this.togglePanelInternal();
      return;
    }

    if (uiState.panelOpen) {
      return;
    }

    const dir = this.mapDirection(e.key);
    if (!dir) return;
    e.preventDefault();
    if (!this.tutorialAllows('qte')) return;
    const bag = this.activeBag;
    if (!bag) return;
    const res = bag.press(dir);
    if (res === 'advance' || res === 'complete') {
      this.uiSfx?.play('dialogue_blip');
    } else if (res === 'reset') {
      this.uiSfx?.play('dialogue_expression');
    }
    if (res === 'complete') {
      this.solveBag(bag, 'manual');
    }
  };

  playUiSfx(name: string): void {
    this.uiSfx?.play(name);
  }

  setMasterVolume(percent: number): void {
    saveMasterVolume(percent);
    const v = getMasterVolume();
    uiState.masterVolume = v;
    const effective = uiState.localMuted ? 0 : v;
    this.sound?.setMasterVolume(effective);
    this.uiSfx?.setMasterVolume(effective);
  }

  setLocalMuted(muted: boolean): void {
    uiState.localMuted = Boolean(muted);
    const effective = uiState.localMuted ? 0 : getMasterVolume();
    this.sound?.setMasterVolume(effective);
    this.uiSfx?.setMasterVolume(effective);
  }

  syncRuntimePreferencesFromSettings(): void {
    const vol = getMasterVolume();
    uiState.masterVolume = vol;
    const effective = uiState.localMuted ? 0 : vol;
    this.sound?.setMasterVolume(effective);
    this.uiSfx?.setMasterVolume(effective);
    const shadersOn = getShadersEnabled();
    uiState.shadersEnabled = shadersOn;
    this.layers?.setShadersEnabled(!this.fxForcedOff && shadersOn);
  }

  setShadersEnabled(enabled: boolean): void {
    saveShadersEnabled(enabled);
    const v = getShadersEnabled();
    uiState.shadersEnabled = v;
    this.layers?.setShadersEnabled(!this.fxForcedOff && v);
  }

  enterHudEditMode(): void {
    if (this.draggedBag) {
      this.draggedBag.endDrag();
      this.draggedBag = null;
    }
    this.pointerDown = false;
    this.pickupAccum = 0;
    uiState.endShiftModalOpen = false;
    uiState.panelOpen = false;
    uiState.hudEditMode = true;
    this.setPanelCursor();
  }

  exitHudEditMode(): void {
    if (!uiState.hudEditMode) return;
    uiState.hudEditMode = false;
    if (!uiState.panelOpen) {
      this.setGameCursor();
    }
  }

  openPanel(tab?: UpgradeTabKey): void {
    if (tab) uiState.activeTab = tab;
    if (uiState.panelOpen) return;
    if (this.draggedBag) {
      this.draggedBag.endDrag();
      this.draggedBag = null;
    }
    this.pointerDown = false;
    this.pickupAccum = 0;
    uiState.panelOpen = true;
    this.uiSfx?.play('menu_open');
    this.setPanelCursor();
  }

  closePanel(): void {
    if (!uiState.panelOpen) return;
    uiState.endShiftModalOpen = false;
    uiState.panelOpen = false;
    this.uiSfx?.play('menu_close');
    this.setGameCursor();
  }

  togglePanel(): void {
    this.togglePanelInternal();
  }

  private togglePanelInternal(): void {
    if (uiState.panelOpen) {
      this.closePanel();
    } else {
      this.openPanel();
    }
  }

  private setGameCursor(): void {
    this.app?.canvas.style.setProperty('cursor', 'none');
    this.cursorFX?.setVisible(true);
  }

  private setPanelCursor(): void {
    this.app?.canvas.style.setProperty('cursor', 'default');
    this.cursorFX?.setVisible(false);
  }

  private syncBagSkills(force = false): void {
    if (force || progressState.levels.bag !== this.lastBagCapacityLv) {
      this.lastBagCapacityLv = progressState.levels.bag;
      this.leafBag?.setCapacity(getBagCapacity());
    }
    if (force || progressState.levels.pack !== this.lastPackLv) {
      this.lastPackLv = progressState.levels.pack;
      this.leafBag?.setAutoPack(hasAutoPack());
    }
  }

  private tickAutoPack(): void {
    const bag = this.leafBag;
    if (!bag || !hasAutoPack() || this.tutorial?.running || !bag.isFull() || bag.isConsuming()) {
      return;
    }
    this.uiSfx?.play('currency');
    bag.autoPackNow();
  }

  private tickThrownBags(dtMs: number, screen: { width: number; height: number }): void {
    const degradeSec = this.tutorial?.running ? 0 : getDegradeSeconds();
    const maxConcurrent = degradeSec > 0 ? getDegradeConcurrency() : 0;
    let activeDegrading = 0;
    const expired: ThrownBag[] = [];
    for (const bag of this.thrownBags) {
      const shouldDegrade = !bag.isSolved() && activeDegrading < maxConcurrent;
      bag.setDegrading(shouldDegrade, degradeSec);
      if (shouldDegrade) activeDegrading++;
      if (bag.update(dtMs, screen) === 'expired') {
        expired.push(bag);
      }
    }
    for (const bag of expired) {
      this.solveBag(bag, 'auto');
    }
  }

  private refreshActiveBag(): void {
    const next = this.thrownBags.find((b) => !b.isSolved()) ?? null;
    this.activeBag = next;
    for (const b of this.thrownBags) {
      b.setActive(b === next);
    }
  }

  private solveBag(bag: ThrownBag, mode: 'manual' | 'auto' = 'manual'): void {
    const app = this.app;
    if (!app) return;
    if (this.tutorial?.running) {
      this.tutorialStats.solved += 1;
    }
    const synthetic = this.tutorialSyntheticByBag.get(bag) ?? 0;
    const billableLeaves = Math.max(0, bag.leafCount - synthetic);
    if (billableLeaves > 0) {
      const reward =
        mode === 'auto' ? calcAutoBagReward(billableLeaves) : calcManualBagReward(billableLeaves);
      addGold(reward.gold);
      addPpProgress(reward.pp);
    }
    uiState.goldPulseSeq += 1;
    this.uiSfx?.play('sell');

    const target = getGoldTarget() ?? {
      x: app.screen.width - 80,
      y: 42,
    };
    this.goldParticles?.burst(
      bag.x,
      bag.y,
      target.x,
      target.y,
      mode === 'auto' ? GOLD_PARTICLE_AUTO : GOLD_PARTICLE_MANUAL
    );
    if (this.draggedBag === bag) this.draggedBag = null;
    const idx = this.thrownBags.indexOf(bag);
    if (idx >= 0) this.thrownBags.splice(idx, 1);
    app.stage.removeChild(bag);
    bag.destroy({ children: true });
    this.refreshActiveBag();
    if (this.tutorial?.running) {
      markSaveDirty();
    } else {
      scheduleSaveToStorage(250);
    }
  }

  private startDrag(bag: ThrownBag, gx: number, gy: number): void {
    this.draggedBag = bag;
    bag.startDrag(gx, gy);
  }

  attachTutorial(tut: TutorialController): void {
    this.tutorial = tut;
    syncTutorialOverlay(tut);
  }

  get tutorialRunning(): boolean {
    return this.tutorial?.running === true;
  }

  replayTutorial(): void {
    resetTutorialDoneFlag();
    this.pendingTutorialReplay = true;
    this.closePanel();
  }

  private tutorialAllows(action: string): boolean {
    return !this.tutorial || !this.tutorial.running ? true : this.tutorial.allows(action);
  }

  tutorialSpawnLeaves(count: number): void {
    const app = this.app;
    if (!app || this.presetTextures.length === 0 || count <= 0) return;
    const { width, height } = app.screen;
    const cx = width / 2;
    const cy = height / 2;
    let spawned = 0;

    for (let i = 0; i < count; i++) {
      const presetIndex = i % this.presetTextures.length;
      const tex = this.presetTextures[presetIndex];
      if (!tex) continue;
      const displaySize = Math.round(tex.width * LEAF_BASE_SCALE);
      const leaf = new LeafSprite({ texture: tex, displaySize, presetIndex }, 'normal');
      const ang = (Math.PI * 2 * i) / Math.max(1, count) + Math.random() * 0.35;
      const dist = i === 0 ? 0 : 78 + Math.random() * 34;
      const tx = cx + Math.cos(ang) * dist;
      const ty = cy + Math.sin(ang) * dist * 0.55;
      const sx = tx + (Math.random() * 2 - 1) * 30;
      const sy = -displaySize - 20 - Math.random() * 80;
      const dur = ((ty - sy) / FALL_SPEED) * 1000;
      leaf.startEnter(sx, sy, tx, ty, dur);
      this.addActiveLeaf(leaf, app);
      this.tutorialSpawned.add(leaf);
      spawned++;
    }
    void spawned;
  }

  tutorialClearLeaves(): void {
    for (const leaf of this.tutorialSpawned) {
      if (!this.leafIndex.has(leaf)) continue;
      this.removeLeaf(leaf);
    }
    this.tutorialSpawned.clear();
  }

  tutorialFillBag(): void {
    const bag = this.leafBag;
    if (!bag) return;
    const before = bag.getCount();
    bag.fillToFull();
    const isReplay = progressState.shiftCount > 0 || (progressState.levels.agility ?? 0) > 0;
    if (isReplay) {
      this.tutorialSyntheticLeaves += Math.max(0, bag.getCount() - before);
    }
  }

  tutorialPickedCount(): number {
    return this.tutorialStats.picks;
  }

  tutorialThrownCount(): number {
    return this.tutorialStats.thrown;
  }

  tutorialSolvedCount(): number {
    return this.tutorialStats.solved;
  }

  tutorialResetStats(): void {
    this.tutorialStats = { picks: 0, thrown: 0, solved: 0 };
  }

  tutorialPanelOpen(): boolean {
    return uiState.panelOpen;
  }

  tutorialAgilityLevel(): number {
    return progressState.levels.agility ?? 0;
  }

  tutorialClosePanel(): void {
    this.closePanel();
  }

  tutorialSpot(key: string): TutorialSpot | null {
    switch (key) {
      case 'leaf': {
        const leaf = this.firstTutorialLeaf();
        if (!leaf) return null;
        const p = leaf.getGlobalPosition();
        return { x: p.x, y: p.y, r: 58 };
      }
      case 'bag': {
        const bag = this.leafBag;
        if (!bag) return null;
        const p = bag.getGlobalPosition();
        return { x: p.x, y: p.y, r: 132 };
      }
      case 'thrown': {
        const bag = this.activeBag ?? this.thrownBags[0];
        if (!bag) return null;
        const p = bag.getGlobalPosition();
        const box = computeSeqBoxGeometry(getSeqLength());
        const hw = Math.max(64, box.halfW);
        const top = box.offsetY - box.halfH;
        return { x: p.x, y: p.y + (top + 64) / 2, r: 0, w: hw * 2 + 72, h: 64 - top + 72 };
      }
      case 'gold': {
        const spot = getGoldSpot();
        if (spot) return spot;
        const w = this.app?.screen.width ?? 1280;
        return { x: w - 120, y: 64, r: 140 };
      }
      case 'panel:agility': {
        return getSkillNodeSpot('agility');
      }
      default:
        return null;
    }
  }

  private firstTutorialLeaf(): LeafSprite | null {
    let fallback: LeafSprite | null = null;
    for (const leaf of this.tutorialSpawned) {
      if (this.leaves.includes(leaf)) {
        if (leaf.isPickable()) return leaf;
        fallback ||= leaf;
      }
    }
    return fallback;
  }

  fillBagForDebug(): void {
    const bag = this.leafBag;
    if (!bag) return;
    while (!bag.isFull()) bag.collect();
  }

  clearAllLeaves(): void {
    this.remoteSyncGen++;
    const app = this.app;
    this.layers?.clearEffects();
    for (const leaf of this.leaves) {
      this.layers?.remove(leaf);
      leaf.destroy({ children: true });
    }
    this.leaves = [];
    this.tutorialSpawned.clear();
    for (const bag of this.thrownBags) {
      if (app) app.stage.removeChild(bag);
      bag.destroy({ children: true });
    }
    this.thrownBags = [];
    this.draggedBag = null;
    this.activeBag = null;
    this.fx?.clearEffects();
    this.goldParticles?.clear();
    this.clearLeafIndexes();
    this.columnTop = [];
    this.openColumnCount = 0;
    this.columnRows.clear();
    this.leafBag?.resetCount();
    this.tutorialSyntheticLeaves = 0;
    this.intakeTracker.reset();
    leafQueue.resetAll();
    syncPaceUiState();
    this.pointerDown = false;
    this.pickupAccum = 0;
    this.spawnAccum = 0;
    this.invalidateBoardSnapshot();
    markSaveDirty();
  }

  captureBoardSnapshot(): SavedBoardState | null {
    const app = this.app;
    if (!app) return null;
    if (!this.boardSnapshotDirty) {
      return this.cachedBoardSnapshot;
    }

    let validCount = 0;
    for (let i = 0; i < this.leaves.length; i++) {
      const leaf = this.leaves[i];
      if (this.tutorialSpawned.has(leaf) || leaf.stateNow === 'collecting') continue;
      validCount++;
    }
    if (validCount === 0) {
      this.cachedBoardSnapshot = null;
      this.boardSnapshotDirty = false;
      return null;
    }

    const dropIds: string[] = [];
    const dropIndexMap = new Map<string, number>();
    const leaves = new Array<number>(validCount * BOARD_LEAF_STRIDE);
    let offset = 0;

    for (let i = 0; i < this.leaves.length; i++) {
      const leaf = this.leaves[i];
      if (this.tutorialSpawned.has(leaf) || leaf.stateNow === 'collecting') continue;

      const cell = this.cellByLeaf.get(leaf);
      const col = cell !== undefined ? unpackGridCol(cell) : -1;
      const row = cell !== undefined ? unpackGridRow(cell) : -1;
      const kindIdx = Math.max(0, BOARD_LEAF_KINDS.indexOf(leaf.kind));

      let texCode = 0;
      if (leaf.dropId !== null) {
        let dropIdx = dropIndexMap.get(leaf.dropId);
        if (dropIdx === undefined) {
          dropIdx = dropIds.length;
          dropIndexMap.set(leaf.dropId, dropIdx);
          dropIds.push(leaf.dropId);
        }
        texCode = -(dropIdx + 1);
      } else {
        texCode = leaf.presetIndex >= 0 ? leaf.presetIndex : 0;
      }

      leaves[offset++] = Math.round(leaf.savedX);
      leaves[offset++] = Math.round(leaf.savedY);
      leaves[offset++] = col;
      leaves[offset++] = row;
      leaves[offset++] = Math.round(leaf.savedRotation * 100);
      leaves[offset++] = kindIdx;
      leaves[offset++] = texCode;
    }

    const snapshot: SavedBoardState = {
      screenW: Math.round(app.screen.width),
      screenH: Math.round(app.screen.height),
      dropIds,
      leaves,
    };
    this.cachedBoardSnapshot = snapshot;
    this.boardSnapshotDirty = false;
    return snapshot;
  }

  private restoreBoard(saved: SavedBoardState): number {
    const app = this.app;
    if (!app || this.presetTextures.length === 0) return 0;

    const screenW = app.screen.width > 0 ? app.screen.width : saved.screenW;
    const screenH = app.screen.height > 0 ? app.screen.height : saved.screenH;
    const cols = Math.max(1, Math.floor((screenW - MARGIN * 2) / CELL_SIZE));
    const rows = Math.max(1, Math.floor((screenH - MARGIN * 2) / CELL_SIZE));
    if (this.columnTop.length !== cols) {
      this.columnTop = Array(cols).fill(0);
      this.recomputeOpenColumnCount();
    }
    const sameSize = Math.abs(screenW - saved.screenW) <= 2 && Math.abs(screenH - saved.screenH) <= 2;

    let restored = 0;
    const data = saved.leaves;
    for (
      let i = 0;
      i + BOARD_LEAF_STRIDE <= data.length && this.leaves.length < MAX_ON_SCREEN;
      i += BOARD_LEAF_STRIDE
    ) {
      const rawX = data[i];
      const rawY = data[i + 1];
      const rawCol = data[i + 2];
      const rawRow = data[i + 3];
      const rot100 = data[i + 4];
      const kindIdx = data[i + 5];
      const texCode = data[i + 6];

      let spec: LeafTextureSpec | null = null;
      if (texCode < 0) {
        const dropId = saved.dropIds[-texCode - 1];
        const dropTex = dropId ? getDropTexture(dropId) : null;
        if (dropTex) {
          spec = { texture: dropTex, displaySize: getDropDisplayWidth(dropTex), dropId };
        }
      }
      if (!spec) {
        const presetCount = this.presetTextures.length;
        const rawIdx = texCode >= 0 ? texCode : 0;
        const pIdx = ((rawIdx % presetCount) + presetCount) % presetCount;
        const pTex = this.presetTextures[pIdx];
        if (!pTex) continue;
        spec = {
          texture: pTex,
          displaySize: Math.round(pTex.width * LEAF_BASE_SCALE),
          presetIndex: pIdx,
        };
      }

      let x = sameSize ? rawX : Math.round((rawX / saved.screenW) * screenW);
      let y = sameSize ? rawY : Math.round(screenH - (saved.screenH - rawY));
      x = Math.max(MARGIN, Math.min(Math.max(MARGIN, screenW - MARGIN), x));
      y = Math.max(MARGIN, Math.min(Math.max(MARGIN, screenH - MARGIN), y));

      let col = rawCol;
      let row = rawRow;
      if (!sameSize || col < 0 || col >= cols || row < 0 || row >= rows) {
        col = Math.max(0, Math.min(cols - 1, Math.floor((x - MARGIN) / CELL_SIZE)));
        row = Math.max(0, Math.min(rows - 1, Math.floor((screenH - MARGIN - y) / CELL_SIZE)));
      }

      let cell = packGridCell(col, row);
      if (this.occupiedCells.has(cell)) {
        let placed = false;
        for (let rCand = Math.max(row + 1, this.columnTop[col]); rCand < rows; rCand++) {
          const candCell = packGridCell(col, rCand);
          if (!this.occupiedCells.has(candCell)) {
            row = rCand;
            cell = candCell;
            placed = true;
            break;
          }
        }
        if (!placed) {
          for (let dc = 1; dc < cols && !placed; dc++) {
            for (const cCand of [col - dc, col + dc]) {
              if (cCand < 0 || cCand >= cols) continue;
              const rCand = this.columnTop[cCand];
              if (rCand < rows) {
                const candCell = packGridCell(cCand, rCand);
                if (!this.occupiedCells.has(candCell)) {
                  col = cCand;
                  row = rCand;
                  cell = candCell;
                  placed = true;
                  break;
                }
              }
            }
          }
        }
        if (placed) {
          x = MARGIN + col * CELL_SIZE + CELL_SIZE / 2;
          y = screenH - MARGIN - row * CELL_SIZE - CELL_SIZE / 2;
        }
      }

      const kind = BOARD_LEAF_KINDS[kindIdx] ?? 'normal';
      const leaf = new LeafSprite(spec, kind);
      leaf.placeLanded(x, y, rot100 / 100);

      if (this.layers) {
        this.layers.add(leaf);
      } else {
        app.stage.addChild(leaf);
      }
      swapPopInsert(this.leaves, this.leafIndex, leaf);
      this.registerLanded(leaf, false);

      if (!this.occupiedCells.has(cell)) {
        this.occupiedCells.add(cell);
        this.rowsFor(col).add(row);
        this.columnTop[col] = Math.max(this.columnTop[col], row + 1);
        this.cellByLeaf.set(leaf, cell);
      }
      restored++;
    }

    if (restored > 0) {
      leafQueue.confirmOnScreen(restored);
      this.recomputeOpenColumnCount();
    }
    this.invalidateBoardSnapshot();
    return restored;
  }

  doEndShift(): void {
    if (this.tutorial?.running) this.tutorial.finish();
    const nextShiftCount = progressState.shiftCount + 1;
    resetProgressState();
    progressState.shiftCount = nextShiftCount;
    this.clearAllLeaves();
    uiState.endShiftModalOpen = false;
    this.closePanel();
    saveToStorage();
    this.syncBagSkills(true);
    this.lastGold = progressState.gold;
    uiState.goldPulseSeq += 1;
  }

  spawnKindForDebug(kind: LeafKind, count = 20, giftName?: string): void {
    if (!this.app || !this.layers || this.presetTextures.length === 0) {
      console.warn('[LeafEngine] spawnKindForDebug 等待挂载完成…');
      return;
    }
    const pool = resolveDropPoolForEvent('gift', giftName) ?? DEFAULT_POOL;
    const specs = this.resolvePoolTextures(pool);
    if (specs.length === 0) return;
    const { width, height } = this.app.screen;
    let spawned = 0;
    for (let i = 0; i < count; i++) {
      const spec = specs[i % specs.length];
      if (!spec) continue;
      const leaf = new LeafSprite(spec, kind);
      const target = this.pickScatterTarget(width, height);
      const sx = target.x + (Math.random() * 2 - 1) * 30;
      const sy = -spec.displaySize - 20 - Math.random() * 80;
      leaf.startEnter(sx, sy, target.x, target.y, 700);
      this.addActiveLeaf(leaf, this.app);
      this.cellByLeaf.set(leaf, target.cell);
      spawned++;
    }
    if (spawned > 0) {
      leafQueue.confirmOnScreen(spawned);
      this.invalidateBoardSnapshot();
      markSaveDirty();
    }
  }
}
