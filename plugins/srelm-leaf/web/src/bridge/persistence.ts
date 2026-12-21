export interface BackendStateResponse {
  enabled?: boolean;
  hasState?: boolean;
  corrupt?: boolean;
  conflict?: boolean;
  transientError?: boolean;
  revision?: number;
  saveRevision?: number;
  resetRevision?: number;
  clientId?: string;
  leaderClientId?: string;
  writeToken?: string;
  save?: unknown;
  settings?: unknown;
  customDrops?: unknown;
  updatedAt?: string;
}

export interface BackendDropMeta {
  id: string;
  contentType: string;
  size: number;
  updatedAt: string;
}

const WRITE_TOKEN_STORAGE_KEY = 'srelm-leaf2-write-token';
const RESET_REV_STORAGE_KEY = 'srelm-leaf2-reset-rev-v1';

function readStoredResetRevision(): number {
  if (typeof localStorage === 'undefined') return 0;
  try {
    const raw = localStorage.getItem(RESET_REV_STORAGE_KEY);
    if (!raw) return 0;
    const parsed = Number(raw);
    return Number.isFinite(parsed) && parsed > 0 ? Math.floor(parsed) : 0;
  } catch {
    return 0;
  }
}

function persistResetRevision(rev: number): void {
  if (typeof localStorage === 'undefined') return;
  try {
    if (rev > 0) {
      localStorage.setItem(RESET_REV_STORAGE_KEY, String(rev));
    } else {
      localStorage.removeItem(RESET_REV_STORAGE_KEY);
    }
  } catch {
    // ignore storage quota errors
  }
}

function readStoredWriteToken(): string {
  if (typeof localStorage === 'undefined') return '';
  try {
    return localStorage.getItem(WRITE_TOKEN_STORAGE_KEY)?.trim() || '';
  } catch {
    return '';
  }
}

function persistWriteToken(token: string): void {
  if (!token || typeof localStorage === 'undefined') return;
  try {
    localStorage.setItem(WRITE_TOKEN_STORAGE_KEY, token);
  } catch {
    // ignore storage quota errors
  }
}

function readInitialUrlToken(): string {
  if (typeof window === 'undefined' || !window.location) return '';
  if (isReadonlyMode()) {
    try {
      return new URLSearchParams(window.location.search).get('token')?.trim() || '';
    } catch {
      return '';
    }
  }
  try {
    const fromUrl = new URLSearchParams(window.location.search).get('token')?.trim() || '';
    if (fromUrl) {
      persistWriteToken(fromUrl);
      return fromUrl;
    }
  } catch {
    // ignore
  }
  return readStoredWriteToken();
}

const localClientId =
  'leaf-' + Math.random().toString(36).slice(2, 10) + '-' + Date.now().toString(36);
let backendEnabled = false;
let hydrating = false;
let serverRevision = 0;
let serverSaveRevision = 0;
let appliedResetRevision = readStoredResetRevision();
let lastInteractionAt = 0;
let writeToken = readInitialUrlToken();
let pendingPatch: Record<string, unknown> = {};
let syncTimer: ReturnType<typeof setTimeout> | null = null;
let inflightSync: Promise<void> | null = null;
let stateSyncConflictListener: ((remote: BackendStateResponse) => void) | null = null;

export type StateSyncPhase = 'idle' | 'saving' | 'saved' | 'error';
let syncPhase: StateSyncPhase = 'idle';
const syncPhaseListeners = new Set<(phase: StateSyncPhase) => void>();

function setSyncPhase(next: StateSyncPhase): void {
  if (syncPhase === next) return;
  syncPhase = next;
  for (const listener of syncPhaseListeners) {
    try {
      listener(next);
    } catch {
      // ignore listener errors
    }
  }
}

export function getSyncPhase(): StateSyncPhase {
  return syncPhase;
}

export function onSyncPhaseChange(listener: (phase: StateSyncPhase) => void): () => void {
  syncPhaseListeners.add(listener);
  listener(syncPhase);
  return () => {
    syncPhaseListeners.delete(listener);
  };
}

export function retryStateSync(): void {
  if (hasPendingStateSync()) {
    void flushStateSync(false);
  }
}

export function getClientId(): string {
  return localClientId;
}

export function getServerRevision(): number {
  return serverRevision;
}

export function setServerRevision(rev: number): void {
  if (typeof rev === 'number' && Number.isFinite(rev) && rev >= 0) {
    serverRevision = rev;
  }
}

export function getServerSaveRevision(): number {
  return serverSaveRevision;
}

export function setServerSaveRevision(rev: number): void {
  if (typeof rev === 'number' && Number.isFinite(rev) && rev >= 0) {
    serverSaveRevision = rev;
  }
}

export function getAppliedResetRevision(): number {
  const stored = readStoredResetRevision();
  if (stored > appliedResetRevision) {
    appliedResetRevision = stored;
  }
  return appliedResetRevision;
}

export function setAppliedResetRevision(rev: number): void {
  if (typeof rev === 'number' && Number.isFinite(rev) && rev >= 0) {
    const next = Math.floor(rev);
    if (next > appliedResetRevision) {
      appliedResetRevision = next;
    }
    persistResetRevision(appliedResetRevision);
  }
}

export function resetAppliedResetRevisionForTest(): void {
  appliedResetRevision = 0;
  persistResetRevision(0);
}

export function recordUserInteraction(at = Date.now()): void {
  if (typeof at === 'number' && Number.isFinite(at) && at > 0) {
    lastInteractionAt = at;
  }
}

export function isRecentlyInteractive(windowMs = 25000): boolean {
  return lastInteractionAt > 0 && Date.now() - lastInteractionAt <= windowMs;
}

export function setWriteToken(token: string): void {
  if (isReadonlyMode()) return;
  if (typeof token === 'string' && token.length > 0) {
    writeToken = token;
    persistWriteToken(token);
  }
}

export function getWriteToken(): string {
  return isReadonlyMode() ? '' : writeToken;
}

function buildWriteHeaders(base?: Record<string, string>): Record<string, string> {
  const headers: Record<string, string> = base ? { ...base } : {};
  if (!isReadonlyMode() && writeToken) {
    headers['X-Srelm-Token'] = writeToken;
  }
  return headers;
}

function buildAuthHeaders(base?: Record<string, string>): Record<string, string> {
  return buildWriteHeaders(base);
}

export function setStateSyncListener(
  listener: ((remote: BackendStateResponse) => void) | null
): void {
  stateSyncConflictListener = listener;
}

export function isControlMode(): boolean {
  if (typeof window === 'undefined' || !window.location) return false;
  try {
    const params = new URLSearchParams(window.location.search);
    const mode = (params.get('mode') ?? '').toLowerCase();
    const control = (params.get('control') ?? '').toLowerCase();
    return mode === 'control' || control === '1' || control === 'true';
  } catch {
    return false;
  }
}

export function isReadonlyMode(): boolean {
  if (typeof window === 'undefined' || !window.location) return false;
  try {
    const params = new URLSearchParams(window.location.search);
    const readonly = (params.get('readonly') ?? '').toLowerCase();
    const mode = (params.get('mode') ?? '').toLowerCase();
    const obs = (params.get('obs') ?? '').toLowerCase();
    return readonly === '1' || readonly === 'true' || mode === 'overlay' || obs === '1' || obs === 'true';
  } catch {
    return false;
  }
}

export function isHttpRuntime(): boolean {
  if (typeof window === 'undefined' || typeof fetch === 'undefined') return false;
  const proto = window.location?.protocol;
  return proto === 'http:' || proto === 'https:';
}

export function isBackendPersistenceEnabled(): boolean {
  return backendEnabled;
}

export function setBackendPersistenceEnabled(enabled: boolean): void {
  backendEnabled = enabled;
}

export function setHydrating(value: boolean): void {
  hydrating = value;
}

export function isHydrating(): boolean {
  return hydrating;
}

export function hasPendingStateSync(): boolean {
  return Object.keys(pendingPatch).length > 0 || syncTimer !== null;
}

export function cancelPendingStateSync(): void {
  if (syncTimer !== null) {
    clearTimeout(syncTimer);
    syncTimer = null;
  }
  pendingPatch = {};
  setSyncPhase('idle');
}

export function scheduleStateSync(patch: Record<string, unknown>): void {
  if (!backendEnabled || hydrating || !isHttpRuntime() || isReadonlyMode()) return;
  Object.assign(pendingPatch, patch);
  if (syncTimer !== null) {
    clearTimeout(syncTimer);
  }
  setSyncPhase('saving');
  syncTimer = setTimeout(() => {
    syncTimer = null;
    void flushStateSync(false);
  }, 150);
}

const KEEPALIVE_MAX_BYTES = 60 * 1024;
const textEncoder = typeof TextEncoder !== 'undefined' ? new TextEncoder() : null;

function utf8ByteLength(text: string): number {
  if (textEncoder) {
    return textEncoder.encode(text).length;
  }
  return text.length * 3;
}

function trimSaveBoardForKeepalive(patch: Record<string, unknown>): Record<string, unknown> {
  const saveObj = patch.save;
  if (!saveObj || typeof saveObj !== 'object' || Array.isArray(saveObj)) {
    return patch;
  }
  const clonedSave = { ...(saveObj as Record<string, unknown>) };
  delete clonedSave.board;
  return { ...patch, save: clonedSave };
}

async function performSingleFlush(keepalive: boolean): Promise<void> {
  let selfConflictRetries = 0;
  while (Object.keys(pendingPatch).length > 0) {
    if (!backendEnabled || !isHttpRuntime()) {
      pendingPatch = {};
      return;
    }
    const payload = pendingPatch;
    pendingPatch = {};
    let bodyObj: Record<string, unknown> = {
      ...payload,
      baseRevision: serverRevision,
      clientId: localClientId,
      interactive: isRecentlyInteractive(),
    };
    let body = JSON.stringify(bodyObj);
    let useKeepalive = keepalive && utf8ByteLength(body) <= KEEPALIVE_MAX_BYTES;
    if (keepalive && !useKeepalive && bodyObj.save) {
      bodyObj = {
        ...trimSaveBoardForKeepalive(payload),
        baseRevision: serverRevision,
        clientId: localClientId,
        interactive: isRecentlyInteractive(),
      };
      body = JSON.stringify(bodyObj);
      useKeepalive = utf8ByteLength(body) <= KEEPALIVE_MAX_BYTES;
    }

    try {
      setSyncPhase('saving');
      const res = await fetch('/api/state', {
        method: 'PUT',
        headers: buildWriteHeaders({ 'Content-Type': 'application/json' }),
        body,
        keepalive: useKeepalive,
      });
      if (res.status === 409) {
        const conflictData = (await res.json().catch(() => null)) as BackendStateResponse | null;
        if (conflictData && conflictData.clientId === localClientId && selfConflictRetries < 2) {
          if (typeof conflictData.revision === 'number') {
            setServerRevision(conflictData.revision);
          }
          if (typeof conflictData.saveRevision === 'number') {
            setServerSaveRevision(conflictData.saveRevision);
          }
          pendingPatch = { ...payload, ...pendingPatch };
          selfConflictRetries++;
          continue;
        }
        if (conflictData && typeof conflictData.revision === 'number') {
          setServerRevision(conflictData.revision);
        }
        if (conflictData) {
          stateSyncConflictListener?.(conflictData);
        }
        // Only retry non-save settings/customDrops patches if any; older save should not overwrite newer remote save
        const retryPatch: Record<string, unknown> = {};
        if ('settings' in payload) retryPatch.settings = payload.settings;
        if ('customDrops' in payload) retryPatch.customDrops = payload.customDrops;
        if (Object.keys(retryPatch).length > 0) {
          pendingPatch = { ...retryPatch, ...pendingPatch };
          continue;
        }
        return;
      }
      if (!res.ok) {
        pendingPatch = { ...payload, ...pendingPatch };
        setSyncPhase('error');
        return;
      }
      const data = (await res.json().catch(() => null)) as {
        revision?: number;
        saveRevision?: number;
      } | null;
      if (data && typeof data.revision === 'number') {
        setServerRevision(data.revision);
      }
      if (data && typeof data.saveRevision === 'number') {
        setServerSaveRevision(data.saveRevision);
      }
      if (Object.keys(pendingPatch).length === 0) {
        setSyncPhase('saved');
      }
    } catch {
      pendingPatch = { ...payload, ...pendingPatch };
      setSyncPhase('error');
      return;
    }
  }
}

export async function flushStateSync(keepalive = false): Promise<void> {
  if (syncTimer !== null) {
    clearTimeout(syncTimer);
    syncTimer = null;
  }
  if (!backendEnabled || !isHttpRuntime() || isReadonlyMode()) {
    pendingPatch = {};
    return;
  }
  if (keepalive) {
    await performSingleFlush(true);
    return;
  }
  if (!inflightSync) {
    inflightSync = performSingleFlush(false).finally(() => {
      inflightSync = null;
    });
  }
  await inflightSync;
}

export async function clearSaveOnBackend(): Promise<void> {
  delete pendingPatch.save;
  if (!backendEnabled || !isHttpRuntime() || isReadonlyMode()) return;
  for (let attempt = 0; attempt < 2; attempt++) {
    try {
      setSyncPhase('saving');
      const res = await fetch('/api/state', {
        method: 'PUT',
        headers: buildWriteHeaders({ 'Content-Type': 'application/json' }),
        body: JSON.stringify({
          baseRevision: serverRevision,
          clientId: localClientId,
          interactive: true,
          save: null,
        }),
        keepalive: true,
      });
      if (res.status === 409) {
        const conflictData = (await res.json().catch(() => null)) as BackendStateResponse | null;
        if (conflictData && typeof conflictData.revision === 'number') {
          serverRevision = conflictData.revision;
          continue;
        }
        return;
      }
      if (res.ok) {
        const data = (await res.json().catch(() => null)) as {
          revision?: number;
          saveRevision?: number;
        } | null;
        if (data && typeof data.revision === 'number') {
          setServerRevision(data.revision);
        }
        if (data && typeof data.saveRevision === 'number') {
          setServerSaveRevision(data.saveRevision);
        }
      }
      return;
    } catch {
      return;
    }
  }
}

export async function fetchBackendState(timeoutMs = 1500): Promise<BackendStateResponse | null> {
  if (!isHttpRuntime()) return null;
  const controller = typeof AbortController !== 'undefined' ? new AbortController() : null;
  const timer = controller ? setTimeout(() => controller.abort(), timeoutMs) : null;
  try {
    const res = await fetch('/api/state', {
      headers: buildAuthHeaders(),
      credentials: 'same-origin',
      cache: 'no-store',
      signal: controller?.signal,
    });
    if (res.status >= 500) {
      return { enabled: true, transientError: true };
    }
    if (!res.ok) return null;
    const body = (await res.json()) as BackendStateResponse;
    const headerTok = res.headers?.get('X-Srelm-Write-Token');
    if (headerTok) {
      setWriteToken(headerTok);
    } else if (typeof body.writeToken === 'string' && body.writeToken) {
      setWriteToken(body.writeToken);
    }
    return body;
  } catch {
    return null;
  } finally {
    if (timer !== null) clearTimeout(timer);
  }
}

export async function listBackendDrops(
  timeoutMs = 1500
): Promise<{ enabled: boolean; drops: BackendDropMeta[] } | null> {
  if (!isHttpRuntime()) return null;
  const controller = typeof AbortController !== 'undefined' ? new AbortController() : null;
  const timer = controller ? setTimeout(() => controller.abort(), timeoutMs) : null;
  try {
    const res = await fetch('/api/drops', {
      headers: buildAuthHeaders(),
      credentials: 'same-origin',
      cache: 'no-store',
      signal: controller?.signal,
    });
    if (!res.ok) return null;
    const data = (await res.json()) as { enabled?: boolean; drops?: BackendDropMeta[] };
    return {
      enabled: Boolean(data.enabled),
      drops: Array.isArray(data.drops) ? data.drops : [],
    };
  } catch {
    return null;
  } finally {
    if (timer !== null) clearTimeout(timer);
  }
}

export async function fetchBackendDropBlob(id: string): Promise<Blob | null> {
  if (!isHttpRuntime()) return null;
  try {
    const res = await fetch(`/api/drops/${encodeURIComponent(id)}`, {
      headers: buildAuthHeaders(),
      credentials: 'same-origin',
    });
    if (!res.ok) return null;
    return await res.blob();
  } catch {
    return null;
  }
}

export async function uploadDropImageToBackend(id: string, blob: Blob): Promise<void> {
  if (!backendEnabled || !isHttpRuntime()) return;
  const res = await fetch(`/api/drops/${encodeURIComponent(id)}`, {
    method: 'PUT',
    headers: buildWriteHeaders(blob.type ? { 'Content-Type': blob.type } : undefined),
    body: blob,
  });
  if (!res.ok) {
    const detail = (await res.text().catch(() => '')).trim();
    throw new Error(detail || `上传掉落图标失败（HTTP ${res.status}）`);
  }
}

export async function deleteDropImageFromBackend(id: string): Promise<void> {
  if (!backendEnabled || !isHttpRuntime()) return;
  const res = await fetch(`/api/drops/${encodeURIComponent(id)}`, {
    method: 'DELETE',
    headers: buildWriteHeaders(),
  });
  if (!res.ok && res.status !== 404) {
    throw new Error(`删除后端掉落图标失败（HTTP ${res.status}）`);
  }
}
