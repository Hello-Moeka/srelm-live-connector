import { ImageSource, Texture } from 'pixi.js';
import {
  deleteDropImageFromBackend,
  fetchBackendDropBlob,
  isBackendPersistenceEnabled,
  listBackendDrops,
  uploadDropImageToBackend,
} from '../bridge/persistence';

const DB_NAME = 'srelm-leaf2-drops';
const DB_VERSION = 1;
const STORE_NAME = 'images';

let dbPromise: Promise<IDBDatabase> | null = null;

function openDropDb(): Promise<IDBDatabase> {
  if (!dbPromise) {
    dbPromise = new Promise((resolve, reject) => {
      if (typeof indexedDB === 'undefined') {
        reject(new Error('IndexedDB 不可用'));
        return;
      }
      const req = indexedDB.open(DB_NAME, DB_VERSION);
      req.onupgradeneeded = () => {
        const db = req.result;
        if (!db.objectStoreNames.contains(STORE_NAME)) {
          db.createObjectStore(STORE_NAME);
        }
      };
      req.onsuccess = () => resolve(req.result);
      req.onerror = () => reject(req.error ?? new Error('打开 IndexedDB 失败'));
    });
  }
  return dbPromise;
}

function runTx<T>(mode: IDBTransactionMode, op: (store: IDBObjectStore) => IDBRequest<T>): Promise<T> {
  return openDropDb().then(
    (db) =>
      new Promise<T>((resolve, reject) => {
        const req = op(db.transaction(STORE_NAME, mode).objectStore(STORE_NAME));
        req.onsuccess = () => resolve(req.result);
        req.onerror = () => reject(req.error ?? new Error('IndexedDB 操作失败'));
      })
  );
}

export async function putDropImage(id: string, blob: Blob): Promise<void> {
  await runTx('readwrite', (store) => store.put(blob, id));
  try {
    await uploadDropImageToBackend(id, blob);
  } catch (err) {
    await runTx('readwrite', (store) => store.delete(id)).catch(() => {});
    throw err;
  }
}

export async function deleteDropImage(id: string): Promise<void> {
  try {
    await runTx('readwrite', (store) => store.delete(id));
  } catch {
    // ignore
  }
  await deleteDropImageFromBackend(id);
}

export async function clearLocalDropImages(): Promise<void> {
  try {
    await runTx('readwrite', (store) => store.clear());
  } catch {
    // ignore
  }
}

export async function loadLocalDropImages(): Promise<Map<string, Blob>> {
  const out = new Map<string, Blob>();
  try {
    const db = await openDropDb();
    await new Promise<void>((resolve, reject) => {
      const tx = db.transaction(STORE_NAME, 'readonly');
      const store = tx.objectStore(STORE_NAME);
      const keysReq = store.getAllKeys();
      const valsReq = store.getAll();
      tx.oncomplete = () => {
        const keys = keysReq.result ?? [];
        const vals = valsReq.result ?? [];
        for (let i = 0; i < keys.length; i++) {
          const val = vals[i];
          if (val) out.set(String(keys[i]), val);
        }
        resolve();
      };
      tx.onerror = () => reject(tx.error ?? new Error('读取 IndexedDB 失败'));
    });
  } catch {
    // ignore
  }
  return out;
}

export async function loadAllDropImages(): Promise<Map<string, Blob>> {
  const out = await loadLocalDropImages();
  if (isBackendPersistenceEnabled()) {
    const remote = await listBackendDrops();
    if (remote && remote.enabled) {
      const remoteIds = new Set(remote.drops.map((meta) => meta.id));
      for (const localId of [...out.keys()]) {
        if (!remoteIds.has(localId)) {
          out.delete(localId);
          await runTx('readwrite', (store) => store.delete(localId)).catch(() => {});
        }
      }
      for (const meta of remote.drops) {
        if (!out.has(meta.id)) {
          const blob = await fetchBackendDropBlob(meta.id);
          if (blob) {
            out.set(meta.id, blob);
            try {
              await runTx('readwrite', (store) => store.put(blob, meta.id));
            } catch {
              // ignore local cache write failure
            }
          }
        }
      }
    }
  }
  return out;
}

const textureCache = new Map<string, Texture>();
const refCounts = new Map<Texture, number>();
const pendingDestroy = new Set<Texture>();

export function getDropTexture(id: string): Texture | null {
  const tex = textureCache.get(id);
  return tex && !tex.destroyed ? tex : null;
}

export function retainDropTexture(id: string): Texture | null {
  const tex = getDropTexture(id);
  if (!tex) return null;
  refCounts.set(tex, (refCounts.get(tex) ?? 0) + 1);
  return tex;
}

export function releaseDropTexture(tex: Texture): void {
  const count = refCounts.get(tex);
  if (count === undefined) return;
  if (count > 1) {
    refCounts.set(tex, count - 1);
    return;
  }
  refCounts.delete(tex);
  if (pendingDestroy.has(tex)) {
    pendingDestroy.delete(tex);
    if (!tex.destroyed) tex.destroy(true);
  }
}

export function getDropDisplayWidth(tex: Texture): number {
  const maxDim = Math.max(tex.width, tex.height);
  if (maxDim <= 0) return 64;
  return Math.max(1, Math.round(64 * (tex.width / maxDim)));
}

async function decodeDropTexture(blob: Blob): Promise<Texture | null> {
  try {
    let bmp = await createImageBitmap(blob);
    const maxDim = Math.max(bmp.width, bmp.height);
    if (maxDim > 64) {
      const ratio = 64 / maxDim;
      const rw = Math.max(1, Math.round(bmp.width * ratio));
      const rh = Math.max(1, Math.round(bmp.height * ratio));
      bmp.close();
      bmp = await createImageBitmap(blob, {
        resizeWidth: rw,
        resizeHeight: rh,
        resizeQuality: 'high',
      });
    }
    return new Texture({
      source: new ImageSource({ resource: bmp }),
    });
  } catch {
    return null;
  }
}

let syncQueue: Promise<void> = Promise.resolve();

export function syncDropTextures(): Promise<void> {
  syncQueue = syncQueue.catch(() => {}).then(() => performSync());
  return syncQueue;
}

async function performSync(): Promise<void> {
  const stored = await loadAllDropImages();
  for (const [id, tex] of [...textureCache]) {
    if (!stored.has(id)) {
      textureCache.delete(id);
      if ((refCounts.get(tex) ?? 0) > 0) {
        pendingDestroy.add(tex);
      } else if (!tex.destroyed) {
        tex.destroy(true);
      }
    }
  }
  for (const [id, blob] of stored) {
    if (textureCache.has(id)) continue;
    const tex = await decodeDropTexture(blob);
    if (tex) textureCache.set(id, tex);
  }
}

export function clearAllDropTextures(): void {
  for (const tex of textureCache.values()) {
    if (!tex.destroyed) tex.destroy(true);
  }
  for (const tex of pendingDestroy) {
    if (!tex.destroyed) tex.destroy(true);
  }
  textureCache.clear();
  refCounts.clear();
  pendingDestroy.clear();
}
