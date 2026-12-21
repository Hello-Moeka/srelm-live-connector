import { resolveDropPoolForEvent } from '../game/customDrops';
import { cancelScheduledSave, scheduleSaveToStorage, setSeenEventIdsHooks } from '../game/save';
import { leafQueue } from '../game/state';
import { uiState } from '../game/uiBridge';
import { applyRemoteSyncState } from './hydrate';
import {
  cancelPendingStateSync,
  fetchBackendState,
  getAppliedResetRevision,
  getClientId,
  getServerRevision,
  getWriteToken,
} from './persistence';

export interface SrelmLeafEvent {
  id: string;
  kind: 'gift' | 'superchat' | 'guard';
  price: number;
  giftName?: string;
  blindGiftName?: string;
  guardLevel?: number;
  userName?: string;
  uid?: string | number;
}

const MAX_SEEN_IDS = 1024;
const PERSISTED_SEEN_IDS = 256;
const seenIds: string[] = [];
const seenSet = new Set<string>();

export function getRecentSeenEventIds(): string[] {
  if (seenIds.length <= PERSISTED_SEEN_IDS) {
    return seenIds.slice();
  }
  return seenIds.slice(seenIds.length - PERSISTED_SEEN_IDS);
}

export function hydrateSeenEventIds(ids?: unknown): void {
  if (!Array.isArray(ids)) return;
  for (const raw of ids) {
    if (typeof raw !== 'string' || !raw) continue;
    rememberEventId(raw);
  }
}

export function resetSeenEventIds(): void {
  seenIds.length = 0;
  seenSet.clear();
}

export function resetSeenEventIdsForTest(): void {
  resetSeenEventIds();
}

function rememberEventId(id: string): boolean {
  if (!id) return true;
  if (seenSet.has(id)) return false;
  seenSet.add(id);
  seenIds.push(id);
  if (seenIds.length > MAX_SEEN_IDS) {
    const oldest = seenIds.shift();
    if (oldest) seenSet.delete(oldest);
  }
  return true;
}

export function processIncomingLeafEvent(ev: SrelmLeafEvent): boolean {
  if (!rememberEventId(ev.id)) return false;
  if (ev.kind !== 'gift' && ev.kind !== 'superchat' && ev.kind !== 'guard') return false;
  if (typeof ev.price !== 'number' || !Number.isFinite(ev.price) || ev.price <= 0) return false;

  const giftName = typeof ev.giftName === 'string' && ev.giftName.length > 0 ? ev.giftName : undefined;
  const blindGiftName =
    typeof ev.blindGiftName === 'string' && ev.blindGiftName.length > 0
      ? ev.blindGiftName
      : undefined;
  const guardLevel = typeof ev.guardLevel === 'number' ? ev.guardLevel : undefined;

  const pool = resolveDropPoolForEvent(ev.kind, giftName, guardLevel, blindGiftName);
  if (!pool) return false;

  const userName = typeof ev.userName === 'string' ? ev.userName : undefined;
  leafQueue.addGift(ev.price, pool, userName, ev.uid);
  // Short debounce persist so paid gifts survive abrupt plugin shutdown.
  scheduleSaveToStorage(500);
  return true;
}

function buildAuthenticatedEventsEndpoint(endpoint: string): string {
  let tok = getWriteToken();
  if (!tok && typeof window !== 'undefined' && window.location) {
    try {
      tok = new URLSearchParams(window.location.search).get('token')?.trim() || '';
    } catch {
      tok = '';
    }
  }
  if (!tok) return endpoint;
  const sep = endpoint.includes('?') ? '&' : '?';
  return `${endpoint}${sep}token=${encodeURIComponent(tok)}`;
}

export function connectSrelmEvents(endpoint = '/api/events'): () => void {
  if (typeof EventSource === 'undefined') {
    uiState.srelmStatus = 'reconnecting';
    return () => {};
  }
  uiState.srelmStatus = 'connecting';
  const source = new EventSource(buildAuthenticatedEventsEndpoint(endpoint));
  source.addEventListener('open', () => {
    uiState.srelmStatus = 'connected';
  });
  source.addEventListener('connected', () => {
    uiState.srelmStatus = 'connected';
  });
  source.addEventListener('error', () => {
    uiState.srelmStatus = 'reconnecting';
  });
  source.addEventListener('leaf_event', (evt: MessageEvent<string>) => {
    uiState.srelmStatus = 'connected';
    try {
      const payload = JSON.parse(evt.data) as SrelmLeafEvent;
      processIncomingLeafEvent(payload);
    } catch {
      // ignore malformed SSE event payload
    }
  });
  source.addEventListener('state_sync', (evt: MessageEvent<string>) => {
    try {
      const info = JSON.parse(evt.data) as {
        clientId?: string;
        revision?: number;
        reset?: boolean;
        resetRevision?: number;
      };
      const isReset =
        info.reset === true ||
        (typeof info.resetRevision === 'number' && info.resetRevision > getAppliedResetRevision());
      if (isReset) {
        cancelScheduledSave();
        cancelPendingStateSync();
        void fetchBackendState(1500).then((remote) => {
          if (remote && !remote.transientError) {
            applyRemoteSyncState(remote);
          }
        });
        return;
      }
      if (
        info.clientId !== getClientId() &&
        typeof info.revision === 'number' &&
        info.revision > getServerRevision()
      ) {
        void fetchBackendState(1500).then((remote) => {
          if (
            remote &&
            !remote.transientError &&
            remote.clientId !== getClientId() &&
            (typeof remote.revision !== 'number' || remote.revision > getServerRevision())
          ) {
            applyRemoteSyncState(remote);
          }
        });
      }
    } catch {
      // ignore malformed state_sync frame
    }
  });
  return () => {
    source.close();
  };
}

setSeenEventIdsHooks(getRecentSeenEventIds, hydrateSeenEventIds, resetSeenEventIds);
