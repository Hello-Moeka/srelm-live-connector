import { reactive } from 'vue';
import { leafPaceTracker } from './pace';
import { getLushMultiplier, progressState } from './skills';

export interface DropPoolSpec {
  usePresets: boolean;
  customIds: string[];
}

export const DEFAULT_POOL: DropPoolSpec = {
  usePresets: true,
  customIds: [],
};

export interface PendingSegment {
  count: number;
  pool: DropPoolSpec;
}

export interface AudienceEntry {
  name: string;
  leaves: number;
}

export const MAX_ON_SCREEN = 10000;
export const MAX_PENDING = 1000000;

export function poolEquals(a: DropPoolSpec, b: DropPoolSpec): boolean {
  if (a.usePresets !== b.usePresets || a.customIds.length !== b.customIds.length) return false;
  for (let i = 0; i < a.customIds.length; i++) {
    if (a.customIds[i] !== b.customIds[i]) return false;
  }
  return true;
}

class LeafQueueManager {
  state = reactive({
    collected: 0,
    onScreen: 0,
    pending: 0,
    shiftLeaves: 0,
    shiftCollected: 0,
  });

  audience = reactive<Record<string, AudienceEntry>>({});
  pendingSegs: PendingSegment[] = [];

  get pendingSegmentCount(): number {
    return this.pendingSegs.length;
  }

  getPendingSegmentsSnapshot(): PendingSegment[] {
    const merged: PendingSegment[] = [];
    let remaining = MAX_PENDING;
    for (const seg of this.pendingSegs) {
      if (remaining <= 0) break;
      const count = Math.min(remaining, Math.floor(seg.count));
      if (!Number.isFinite(count) || count <= 0) continue;
      const pool: DropPoolSpec = {
        usePresets: Boolean(seg.pool.usePresets),
        customIds: [...seg.pool.customIds],
      };
      const last = merged[merged.length - 1];
      if (last && poolEquals(last.pool, pool)) {
        last.count += count;
      } else {
        merged.push({ count, pool });
      }
      remaining -= count;
    }
    return merged;
  }

  restorePendingSegments(raw: unknown): void {
    this.pendingSegs = [];
    if (!Array.isArray(raw)) {
      this.syncPending();
      return;
    }
    let remaining = MAX_PENDING;
    for (const item of raw) {
      if (remaining <= 0) break;
      if (!item || typeof item !== 'object') continue;
      const candidate = item as { count?: unknown; pool?: unknown };
      if (typeof candidate.count !== 'number' || !Number.isFinite(candidate.count)) continue;
      const count = Math.min(remaining, Math.floor(candidate.count));
      if (count <= 0) continue;
      const rawPool = candidate.pool as { usePresets?: unknown; customIds?: unknown } | undefined;
      if (!rawPool || typeof rawPool !== 'object') continue;
      const customIds = Array.isArray(rawPool.customIds)
        ? rawPool.customIds.filter((id): id is string => typeof id === 'string' && id.length > 0)
        : [];
      const pool: DropPoolSpec = {
        usePresets: rawPool.usePresets !== false,
        customIds,
      };
      if (!pool.usePresets && pool.customIds.length === 0) continue;
      const last = this.pendingSegs[this.pendingSegs.length - 1];
      if (last && poolEquals(last.pool, pool)) {
        last.count += count;
      } else {
        this.pendingSegs.push({ count, pool });
      }
      remaining -= count;
    }
    this.syncPending();
  }

  addGift(
    price: number,
    pool: DropPoolSpec = DEFAULT_POOL,
    userName?: string,
    uid?: string | number
  ): void {
    const leaves = this.priceToLeaves(price);
    if (leaves <= 0) return;

    this.state.shiftLeaves += leaves;
    const room = Math.max(0, MAX_PENDING - this.state.pending);
    const toQueue = Math.min(leaves, room);
    if (toQueue > 0) {
      const last = this.pendingSegs[this.pendingSegs.length - 1];
      if (last && poolEquals(last.pool, pool)) {
        last.count += toQueue;
      } else {
        this.pendingSegs.push({ count: toQueue, pool });
      }
      this.syncPending();
    }

    const key =
      uid !== undefined && uid !== ''
        ? String(uid)
        : userName
          ? `name:${userName}`
          : null;
    if (key === null) return;

    const existing = this.audience[key];
    if (existing) {
      existing.leaves += leaves;
      if (userName) existing.name = userName;
    } else {
      this.audience[key] = {
        name: userName ?? '匿名观众',
        leaves,
      };
    }
  }

  computeRanking(limit = 10): AudienceEntry[] {
    return Object.values(this.audience)
      .map((entry) => ({ name: entry.name, leaves: entry.leaves }))
      .sort((a, b) => b.leaves - a.leaves)
      .slice(0, limit);
  }

  resetShift(): void {
    this.state.shiftLeaves = 0;
    this.state.shiftCollected = 0;
    for (const key of Object.keys(this.audience)) {
      delete this.audience[key];
    }
  }

  resetAll(): void {
    this.pendingSegs = [];
    this.state.pending = 0;
    this.state.onScreen = 0;
    this.state.collected = 0;
    leafPaceTracker.reset();
    this.resetShift();
  }

  reserveBatch(maxBatch: number): PendingSegment[] {
    const capacity = MAX_ON_SCREEN - this.state.onScreen;
    let remaining = Math.min(maxBatch, this.state.pending, capacity);
    const out: PendingSegment[] = [];

    while (remaining > 0 && this.pendingSegs.length > 0) {
      const head = this.pendingSegs[0];
      const take = Math.min(remaining, head.count);
      if (take > 0) {
        out.push({ count: take, pool: head.pool });
        head.count -= take;
        remaining -= take;
      }
      if (head.count <= 0) {
        this.pendingSegs.shift();
      } else {
        break;
      }
    }

    this.syncPending();
    return out;
  }

  confirmOnScreen(count: number): void {
    if (count > 0) {
      this.state.onScreen += count;
    }
  }

  refundBatch(segs: PendingSegment[]): void {
    const valid = segs.filter((s) => s.count > 0);
    if (valid.length === 0) return;
    const merged: PendingSegment[] = [];
    for (const seg of [...valid, ...this.pendingSegs]) {
      const last = merged[merged.length - 1];
      if (last && poolEquals(last.pool, seg.pool)) {
        last.count += seg.count;
      } else {
        merged.push({ count: seg.count, pool: seg.pool });
      }
    }
    this.pendingSegs = merged;
    this.syncPending();
  }

  collectOne(): void {
    this.collectMany(1);
  }

  collectMany(count: number): number {
    if (count <= 0 || this.state.onScreen <= 0) return 0;
    const taken = Math.min(count, this.state.onScreen);
    this.state.onScreen -= taken;
    this.state.collected += taken;
    this.state.shiftCollected += taken;
    progressState.stats.lifetimeLeaves += taken;
    leafPaceTracker.record(taken);
    return taken;
  }

  releaseOnScreen(count: number): void {
    if (count > 0) {
      this.state.onScreen = Math.max(0, this.state.onScreen - count);
    }
  }

  syncPending(): void {
    let total = 0;
    for (const seg of this.pendingSegs) {
      total += seg.count;
    }
    this.state.pending = total;
  }

  priceToLeaves(price: number): number {
    return Math.max(0, Math.ceil(price * getLushMultiplier()));
  }
}

export const leafQueue = new LeafQueueManager();
