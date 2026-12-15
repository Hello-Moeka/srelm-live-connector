import {
  fetchBackendState,
  flushStateSync,
  listBackendDrops,
  scheduleStateSync,
  setBackendPersistenceEnabled,
  setHydrating,
  uploadDropImageToBackend,
} from './persistence';
import {
  applyCustomDropsData,
  getCustomDrops,
  saveCustomDropsToStorage,
} from '../game/customDrops';
import { loadLocalDropImages } from '../game/dropDb';
import {
  applySavePayload,
  buildSavePayload,
  hasLocalSave,
  parseSavePayload,
  saveToStorage,
} from '../game/save';
import {
  applySettingsData,
  getSettingsSnapshot,
  hasLocalSettings,
  saveSettingsToStorage,
} from '../game/settings';

export async function hydrateFromBackend(timeoutMs = 1500): Promise<void> {
  const remote = await fetchBackendState(timeoutMs);
  if (!remote || !remote.enabled) {
    setBackendPersistenceEnabled(false);
    return;
  }

  setBackendPersistenceEnabled(true);
  const migratePatch: Record<string, unknown> = {};

  setHydrating(true);
  try {
    // 1. Save hydration / legacy localStorage migration
    if (remote.save && typeof remote.save === 'object') {
      const parsed = parseSavePayload(JSON.stringify(remote.save));
      if (parsed) {
        applySavePayload(parsed);
        saveToStorage();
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
