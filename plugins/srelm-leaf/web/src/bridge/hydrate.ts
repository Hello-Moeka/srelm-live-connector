import {
  type BackendStateResponse,
  fetchBackendState,
  flushStateSync,
  getClientId,
  getServerSaveRevision,
  isRecentlyInteractive,
  listBackendDrops,
  scheduleStateSync,
  setBackendPersistenceEnabled,
  setHydrating,
  setServerRevision,
  setServerSaveRevision,
  setWriteToken,
  uploadDropImageToBackend,
} from './persistence';
import {
  applyCustomDropsData,
  getCustomDrops,
  saveCustomDropsToStorage,
} from '../game/customDrops';
import { loadLocalDropImages, syncDropTextures } from '../game/dropDb';
import {
  applySavePayload,
  buildSavePayload,
  consumePendingBagRestore,
  consumePendingBoardRestore,
  hasLocalSave,
  isSaveDirty,
  notifyLiveSaveSync,
  parseSavePayload,
  readLocalSavePayload,
  resetProgressState,
  resetTutorialDoneFlag,
  SAVE_STORAGE_KEY,
  saveToStorage,
  syncSavedFingerprint,
} from '../game/save';
import {
  applySettingsData,
  getSettingsSnapshot,
  hasLocalSettings,
  saveSettingsToStorage,
} from '../game/settings';
import { leafQueue } from '../game/state';
import { notifyCustomDropsSynced, syncUiSettingsFromStorage } from '../game/uiBridge';

export function applyRemoteSyncState(remote: BackendStateResponse): void {
  if (!remote || !remote.enabled) return;
  if (typeof remote.writeToken === 'string' && remote.writeToken) {
    setWriteToken(remote.writeToken);
  }
  const prevSaveRev = getServerSaveRevision();
  const remoteSaveRev = typeof remote.saveRevision === 'number' ? remote.saveRevision : null;
  const localId = getClientId();
  if (typeof remote.revision === 'number') {
    setServerRevision(remote.revision);
  }
  if (remote.clientId && remote.clientId === localId) {
    if (remoteSaveRev !== null) {
      setServerSaveRevision(remoteSaveRev);
    }
    return;
  }

  // Protect active interactive local gameplay from passive remote autosave rollback.
  // Explicit clears (remote.save === null) still propagate.
  const isRemoteActiveLeader =
    Boolean(remote.leaderClientId) &&
    remote.leaderClientId !== localId &&
    (!remote.clientId || remote.clientId === remote.leaderClientId);
  const blockPassiveOverwrite =
    remote.save !== null &&
    isRecentlyInteractive() &&
    isSaveDirty() &&
    !isRemoteActiveLeader;

  if (!blockPassiveOverwrite && remoteSaveRev !== null) {
    setServerSaveRevision(remoteSaveRev);
  }

  const shouldApplySave =
    !blockPassiveOverwrite &&
    (remoteSaveRev === null ||
      remoteSaveRev > prevSaveRev ||
      (remote.save === null && remoteSaveRev !== prevSaveRev));

  setHydrating(true);
  let shouldNotifyEngine = false;
  let saveCleared = false;
  let customDropsChanged = false;
  try {
    if (shouldApplySave) {
      if (remote.save === null) {
        resetProgressState();
        leafQueue.resetAll();
        try {
          if (typeof localStorage !== 'undefined') {
            localStorage.removeItem(SAVE_STORAGE_KEY);
          }
        } catch {
          // ignore
        }
        shouldNotifyEngine = true;
        saveCleared = true;
      } else if (remote.save && typeof remote.save === 'object') {
        const parsed = parseSavePayload(JSON.stringify(remote.save));
        if (parsed) {
          applySavePayload(parsed);
          shouldNotifyEngine = true;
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

  setHydrating(true);
  try {
    // 1. Save hydration / legacy localStorage migration
    const localSave = readLocalSavePayload();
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
      resetTutorialDoneFlag();
      consumePendingBoardRestore();
      consumePendingBagRestore();
      syncSavedFingerprint();
      try {
        window.localStorage.removeItem(SAVE_STORAGE_KEY);
      } catch {
        // ignore storage error
      }
    } else if (hasLocalSave()) {
      migratePatch.save = buildSavePayload();
    }

    // 2. Settings hydration / legacy localStorage migration
    if (remote.settings && typeof remote.settings === 'object') {
      applySettingsData(remote.settings);
      saveSettingsToStorage();
    } else if (hasLocalSettings()) {
      migratePatch.settings = getSettingsSnapshot();
    }

    // 3. Custom drops metadata hydration / legacy migration
    if (Array.isArray(remote.customDrops)) {
      applyCustomDropsData(remote.customDrops);
      saveCustomDropsToStorage();
    } else if (getCustomDrops().length > 0) {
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
