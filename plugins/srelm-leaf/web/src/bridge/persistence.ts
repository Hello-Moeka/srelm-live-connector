export interface BackendStateResponse {
  enabled?: boolean;
  hasState?: boolean;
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

let backendEnabled = false;
let hydrating = false;
let pendingPatch: Record<string, unknown> = {};
let syncTimer: ReturnType<typeof setTimeout> | null = null;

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

export function scheduleStateSync(patch: Record<string, unknown>): void {
  if (!backendEnabled || hydrating || !isHttpRuntime()) return;
  Object.assign(pendingPatch, patch);
  if (syncTimer !== null) {
    clearTimeout(syncTimer);
  }
  syncTimer = setTimeout(() => {
    syncTimer = null;
    void flushStateSync(false);
  }, 300);
}

export async function flushStateSync(keepalive = false): Promise<void> {
  if (syncTimer !== null) {
    clearTimeout(syncTimer);
    syncTimer = null;
  }
  if (!backendEnabled || !isHttpRuntime()) {
    pendingPatch = {};
    return;
  }
  const keys = Object.keys(pendingPatch);
  if (keys.length === 0) return;
  const payload = pendingPatch;
  pendingPatch = {};
  try {
    await fetch('/api/state', {
      method: 'PUT',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(payload),
      keepalive,
    });
  } catch {
    // localStorage remains intact as local fallback
  }
}

export async function clearSaveOnBackend(): Promise<void> {
  delete pendingPatch.save;
  if (!backendEnabled || !isHttpRuntime()) return;
  try {
    await fetch('/api/state', {
      method: 'PUT',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ save: null }),
      keepalive: true,
    });
  } catch {
    // ignore
  }
}

export async function fetchBackendState(timeoutMs = 1500): Promise<BackendStateResponse | null> {
  if (!isHttpRuntime()) return null;
  const controller = typeof AbortController !== 'undefined' ? new AbortController() : null;
  const timer = controller ? setTimeout(() => controller.abort(), timeoutMs) : null;
  try {
    const res = await fetch('/api/state', {
      cache: 'no-store',
      signal: controller?.signal,
    });
    if (!res.ok) return null;
    return (await res.json()) as BackendStateResponse;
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
    const res = await fetch(`/api/drops/${encodeURIComponent(id)}`);
    if (!res.ok) return null;
    return await res.blob();
  } catch {
    return null;
  }
}

export async function uploadDropImageToBackend(id: string, blob: Blob): Promise<void> {
  if (!backendEnabled || !isHttpRuntime()) return;
  try {
    await fetch(`/api/drops/${encodeURIComponent(id)}`, {
      method: 'PUT',
      headers: blob.type ? { 'Content-Type': blob.type } : undefined,
      body: blob,
    });
  } catch {
    // ignore
  }
}

export async function deleteDropImageFromBackend(id: string): Promise<void> {
  if (!backendEnabled || !isHttpRuntime()) return;
  try {
    await fetch(`/api/drops/${encodeURIComponent(id)}`, {
      method: 'DELETE',
    });
  } catch {
    // ignore
  }
}
