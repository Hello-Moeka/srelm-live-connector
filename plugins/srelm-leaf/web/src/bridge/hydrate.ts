import {
  type BackendStateResponse,
  cancelPendingStateSync,
  fetchBackendState,
  flushStateSync,
  getAppliedResetRevision,
  getClientId,
  getServerSaveRevision,
  isRecentlyInteractive,
  listBackendDrops,
  scheduleStateSync,
  setAppliedResetRevision,
  setBackendPersistenceEnabled,
  setHydrating,
  setServerRevision,
  setServerSaveRevision,
  setWriteToken,
  uploadDropImageToBackend,
} from './persistence';
import {
  applyCustomDropsData,
  CUSTOM_DROPS_STORAGE_KEY,
  getCustomDrops,
  saveCustomDropsToStorage,
} from '../game/customDrops';
import {
  clearAllDropTextures,
  clearLocalDropImages,
  loadLocalDropImages,
  syncDropTextures,
} from '../game/dropDb';
import {
  applySavePayload,
  buildSavePayload,
  cancelScheduledSave,
  consumePendingBagRestore,
  consumePendingBoardRestore,
  hasLocalSave,
  isSaveDirty,
  notifyLiveSaveSync,
  parseSavePayload,
  readLocalSavePayload,
  resetProgressState,
  resetSeenEventIds,
  resetTutorialDoneFlag,
  SAVE_STORAGE_KEY,
  saveToStorage,
  syncSavedFingerprint,
} from '../game/save';
import {
  applySettingsData,
  getSettingsSnapshot,
  hasLocalSettings,
  resetSettingsToDefaults,
  saveSettingsToStorage,
  SETTINGS_STORAGE_KEY,
} from '../game/settings';
import { leafQueue } from '../game/state';
import { notifyCustomDropsSynced, syncPaceUiState, syncUiSettingsFromStorage, uiState } from '../game/uiBridge';

function removeLocalStorageKeys(keys: string[]): void {
  if (typeof localStorage === 'undefined') return;
  for (const key of keys) {
    try {
      localStorage.removeItem(key);
    } catch {
      // ignore
    }
  }
}

export function applyFullLocalReset(resetRev: number): void {
  cancelScheduledSave();
  cancelPendingStateSync();
  resetProgressState();
  leafQueue.resetAll();
  syncPaceUiState();
  resetTutorialDoneFlag();
  consumePendingBoardRestore();
  consumePendingBagRestore();
  resetSeenEventIds();
  resetSettingsToDefaults(false);
  applyCustomDropsData([]);
  removeLocalStorageKeys([
    SAVE_STORAGE_KEY,
    SETTINGS_STORAGE_KEY,
    CUSTOM_DROPS_STORAGE_KEY,
  ]);
  syncSavedFingerprint();
  setAppliedResetRevision(resetRev);
  uiState.panelOpen = false;
  uiState.endShiftModalOpen = false;
  uiState.hudEditMode = false;
  void clearLocalDropImages().then(() => {
    clearAllDropTextures();
  });
}

export function applyRemoteSyncState(remote: BackendStateResponse): void {
  if (!remote || !remote.enabled) return;
  if (typeof remote.writeToken === 'string' && remote.writeToken) {
    setWriteToken(remote.writeToken);
  }
  const prevSaveRev = getServerSaveRevision();
  const remoteSaveRev = typeof remote.saveRevision === 'number' ? remote.saveRevision : null;
  const remoteResetRev = typeof remote.resetRevision === 'number' ? remote.resetRevision : 0;
  const hasNewReset = remoteResetRev > getAppliedResetRevision();
  const localId = getClientId();
  if (typeof remote.revision === 'number') {
    setServerRevision(remote.revision);
  }
  if (!hasNewReset && remote.clientId && remote.clientId === localId) {
    if (remoteSaveRev !== null) {
      setServerSaveRevision(remoteSaveRev);
    }
    return;
  }

  // Protect active interactive local gameplay from passive remote autosave rollback.
  // Explicit clears (remote.save === null) and server resets still propagate.
  const isRemoteActiveLeader =
    Boolean(remote.leaderClientId) &&
    remote.leaderClientId !== localId &&
    (!remote.clientId || remote.clientId === remote.leaderClientId);
  const blockPassiveOverwrite =
    !hasNewReset &&
    remote.save !== null &&
    isRecentlyInteractive() &&
    isSaveDirty() &&
    !isRemoteActiveLeader;

  if (!blockPassiveOverwrite && remoteSaveRev !== null) {
    setServerSaveRevision(remoteSaveRev);
  }

  const remoteExplicitSaveClear =
    remote.save === null ||
    (remote.save === undefined && remoteSaveRev !== null && remoteSaveRev > prevSaveRev);
  const shouldApplySave =
    hasNewReset ||
    (!blockPassiveOverwrite &&
      (remoteSaveRev === null ||
        remoteSaveRev > prevSaveRev ||
        (remote.save === null && remoteSaveRev !== prevSaveRev)));

  setHydrating(true);
  let shouldNotifyEngine = false;
  let saveCleared = false;
  let customDropsChanged = false;
  try {
    if (hasNewReset) {
      applyFullLocalReset(remoteResetRev);
      syncUiSettingsFromStorage();
      notifyCustomDropsSynced();
      shouldNotifyEngine = true;
      saveCleared = true;
      customDropsChanged = true;
    }

    if (shouldApplySave) {
      if (remoteExplicitSaveClear) {
        if (!hasNewReset) {
          resetProgressState();
          leafQueue.resetAll();
          syncPaceUiState();
          removeLocalStorageKeys([SAVE_STORAGE_KEY]);
        }
        shouldNotifyEngine = true;
        saveCleared = true;
      } else if (remote.save && typeof remote.save === 'object') {
        const parsed = parseSavePayload(JSON.stringify(remote.save));
        if (parsed) {
          applySavePayload(parsed);
          shouldNotifyEngine = true;
          saveCleared = false;
          try {
            if (typeof localStorage !== 'undefined') {
              localStorage.setItem(SAVE_STORAGE_KEY, JSON.stringify(parsed));
            }
          } catch {
            // ignore
          }
        }
      }
    }
    if (remote.settings && typeof remote.settings === 'object') {
      applySettingsData(remote.settings);
      saveSettingsToStorage();
      syncUiSettingsFromStorage();
    }
    if (Array.isArray(remote.customDrops)) {
      applyCustomDropsData(remote.customDrops);
      saveCustomDropsToStorage();
      notifyCustomDropsSynced();
      customDropsChanged = true;
    }
    if (shouldNotifyEngine) {
      notifyLiveSaveSync(saveCleared);
      syncSavedFingerprint();
    }
  } finally {
    setHydrating(false);
  }
  if (customDropsChanged) {
    void syncDropTextures();
  }
}

export async function hydrateFromBackend(timeoutMs = 1500): Promise<void> {
  const remote = await fetchBackendState(timeoutMs);
  if (!remote || !remote.enabled) {
    setBackendPersistenceEnabled(false);
    return;
  }

  setBackendPersistenceEnabled(true);
  if (remote.transientError) {
    return;
  }
  if (typeof remote.revision === 'number') {
    setServerRevision(remote.revision);
  }
  if (typeof remote.saveRevision === 'number') {
    setServerSaveRevision(remote.saveRevision);
  }
  const migratePatch: Record<string, unknown> = {};
  const remoteResetRev = typeof remote.resetRevision === 'number' ? remote.resetRevision : 0;
  const didReset = remoteResetRev > getAppliedResetRevision();

  setHydrating(true);
  try {
    if (didReset) {
      applyFullLocalReset(remoteResetRev);
    }

    // 1. Save hydration / legacy localStorage migration
    const localSave = didReset ? null : readLocalSavePayload();
    if (remote.save && typeof remote.save === 'object') {
      const remoteSave = parseSavePayload(JSON.stringify(remote.save));
      if (remoteSave) {
        const localNewer =
          !!localSave &&
          typeof localSave.savedAt === 'number' &&
          typeof remoteSave.savedAt === 'number' &&
          localSave.savedAt > remoteSave.savedAt;
        if (localNewer) {
          applySavePayload(localSave);
          migratePatch.save = localSave;
        } else {
          applySavePayload(remoteSave);
          saveToStorage();
        }
      }
    } else if ((remote.saveRevision ?? 0) > 0) {
      // Server explicitly cleared the save (saveRevision > 0 && save missing); drop stale local and in-memory copy
      resetProgressState();
      leafQueue.resetAll();
      syncPaceUiState();
      resetTutorialDoneFlag();
      consumePendingBoardRestore();
      consumePendingBagRestore();
      syncSavedFingerprint();
      removeLocalStorageKeys([SAVE_STORAGE_KEY]);
    } else if (!didReset && hasLocalSave()) {
      migratePatch.save = buildSavePayload();
    }

    // 2. Settings hydration / legacy localStorage migration
    if (remote.settings && typeof remote.settings === 'object') {
      applySettingsData(remote.settings);
      saveSettingsToStorage();
    } else if (!didReset && hasLocalSettings()) {
      migratePatch.settings = getSettingsSnapshot();
    }

    // 3. Custom drops metadata hydration / legacy migration
    if (Array.isArray(remote.customDrops)) {
      applyCustomDropsData(remote.customDrops);
      saveCustomDropsToStorage();
    } else if (!didReset && getCustomDrops().length > 0) {
      migratePatch.customDrops = getCustomDrops();
    }
  } finally {
    setHydrating(false);
  }

  if (Object.keys(migratePatch).length > 0) {
    scheduleStateSync(migratePatch);
    await flushStateSync(false);
  }

  // 4. Best-effort migration of local IndexedDB drop images missing from backend
  try {
    const remoteDrops = await listBackendDrops(timeoutMs);
    if (remoteDrops && remoteDrops.enabled) {
      const existingIds = new Set(remoteDrops.drops.map((d) => d.id));
      const wantedIds = new Set(getCustomDrops().map((d) => d.id));
      if (wantedIds.size > 0) {
        const localBlobs = await loadLocalDropImages();
        for (const id of wantedIds) {
          if (!existingIds.has(id)) {
            const blob = localBlobs.get(id);
            if (blob) {
              await uploadDropImageToBackend(id, blob);
            }
          }
        }
      }
    }
  } catch {
    // ignore migration error
  }
}
