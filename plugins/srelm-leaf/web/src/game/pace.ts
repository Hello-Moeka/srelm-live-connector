import { formatDecimal } from './decimal';

export const PACE_WINDOW_SEC = 600;
export const PACE_MIN_ELAPSED_SEC = 1;

export interface SavedPaceWindow {
  activeSinceMs: number;
  lastSec: number;
  entries?: Array<[number, number]>;
}

export interface PaceSnapshot {
  avgPerSec: number;
  avgPerMin: number;
  etaSeconds: number | null;
  windowCount: number;
}

export class RollingPaceTracker {
  private buckets = new Float64Array(PACE_WINDOW_SEC);
  private windowSum = 0;
  private lastSec = 0;
  private activeSinceMs = 0;
  private initialized = false;

  reset(): void {
    this.buckets.fill(0);
    this.windowSum = 0;
    this.lastSec = 0;
    this.activeSinceMs = 0;
    this.initialized = false;
  }

  private advanceTo(nowMs: number): { sec: number; advanced: boolean } {
    const sec = Math.floor(nowMs / 1000);
    if (!this.initialized) {
      this.lastSec = sec;
      this.initialized = true;
      return { sec, advanced: true };
    }
    if (sec < this.lastSec) {
      // Tolerate backward clock jumps without wiping accumulated history.
      return { sec: this.lastSec, advanced: false };
    }
    const delta = sec - this.lastSec;
    if (delta === 0) {
      return { sec, advanced: true };
    }
    if (delta >= PACE_WINDOW_SEC) {
      this.buckets.fill(0);
      this.windowSum = 0;
      this.activeSinceMs = 0;
    } else {
      for (let step = 1; step <= delta; step++) {
        const slot = (((this.lastSec + step) % PACE_WINDOW_SEC) + PACE_WINDOW_SEC) % PACE_WINDOW_SEC;
        this.windowSum -= this.buckets[slot];
        this.buckets[slot] = 0;
      }
      if (this.windowSum <= 0) {
        this.windowSum = 0;
        this.activeSinceMs = 0;
      }
    }
    this.lastSec = sec;
    return { sec, advanced: true };
  }

  record(count = 1, nowMs = Date.now()): void {
    if (!Number.isFinite(count) || count <= 0) return;
    const { sec, advanced } = this.advanceTo(nowMs);
    if (this.windowSum === 0 || this.activeSinceMs <= 0) {
      this.activeSinceMs = nowMs;
    } else if (advanced && nowMs < this.activeSinceMs) {
      this.activeSinceMs = nowMs;
    }
    const slot = ((sec % PACE_WINDOW_SEC) + PACE_WINDOW_SEC) % PACE_WINDOW_SEC;
    this.buckets[slot] += count;
    this.windowSum += count;
  }

  snapshot(remaining: number, nowMs = Date.now()): PaceSnapshot {
    this.advanceTo(nowMs);
    if (this.windowSum <= 0) {
      this.windowSum = 0;
      this.activeSinceMs = 0;
      return {
        avgPerSec: 0,
        avgPerMin: 0,
        etaSeconds: null,
        windowCount: 0,
      };
    }

    if (this.activeSinceMs <= 0) {
      this.activeSinceMs = nowMs;
    }
    const rawElapsed = (nowMs - this.activeSinceMs) / 1000;
    const elapsedSec = Math.min(PACE_WINDOW_SEC, Math.max(PACE_MIN_ELAPSED_SEC, rawElapsed));
    const avgPerSec = this.windowSum / elapsedSec;
    const avgPerMin = avgPerSec * 60;

    let etaSeconds: number | null = null;
    if (remaining <= 0) {
      etaSeconds = 0;
    } else if (avgPerSec > 0) {
      etaSeconds = Math.max(1, Math.ceil(remaining / avgPerSec));
    }

    return {
      avgPerSec,
      avgPerMin,
      etaSeconds,
      windowCount: this.windowSum,
    };
  }

  exportSnapshot(nowMs = Date.now()): SavedPaceWindow | undefined {
    this.advanceTo(nowMs);
    if (this.windowSum <= 0) {
      return undefined;
    }
    const entries: Array<[number, number]> = [];
    for (let offset = 0; offset < PACE_WINDOW_SEC; offset++) {
      const sec = this.lastSec - offset;
      const slot = ((sec % PACE_WINDOW_SEC) + PACE_WINDOW_SEC) % PACE_WINDOW_SEC;
      const count = this.buckets[slot];
      if (count > 0) {
        entries.push([offset, Math.round(count)]);
      }
    }
    if (entries.length === 0) {
      return undefined;
    }
    return {
      activeSinceMs: Math.round(this.activeSinceMs),
      lastSec: this.lastSec,
      entries,
    };
  }

  importSnapshot(raw: unknown, nowMs = Date.now()): void {
    this.reset();
    if (!raw || typeof raw !== 'object') return;
    const candidate = raw as {
      activeSinceMs?: unknown;
      lastSec?: unknown;
      entries?: unknown;
    };
    if (
      typeof candidate.lastSec !== 'number' ||
      !Number.isFinite(candidate.lastSec) ||
      candidate.lastSec <= 0 ||
      !Array.isArray(candidate.entries)
    ) {
      return;
    }
    const nowSec = Math.floor(nowMs / 1000);
    let ageSec = nowSec - Math.floor(candidate.lastSec);
    if (ageSec >= PACE_WINDOW_SEC) {
      return;
    }
    if (ageSec < 0) {
      ageSec = 0;
    }

    this.initialized = true;
    this.lastSec = nowSec;
    let sum = 0;
    let oldestSec = nowSec;

    for (const item of candidate.entries) {
      if (!Array.isArray(item) || item.length < 2) continue;
      const offset = typeof item[0] === 'number' && Number.isFinite(item[0]) ? Math.floor(item[0]) : -1;
      const count = typeof item[1] === 'number' && Number.isFinite(item[1]) ? Math.floor(item[1]) : 0;
      if (offset < 0 || offset >= PACE_WINDOW_SEC || count <= 0) continue;
      const targetAge = offset + ageSec;
      if (targetAge < 0 || targetAge >= PACE_WINDOW_SEC) continue;
      const targetSec = nowSec - targetAge;
      const slot = ((targetSec % PACE_WINDOW_SEC) + PACE_WINDOW_SEC) % PACE_WINDOW_SEC;
      this.buckets[slot] += count;
      sum += count;
      if (targetSec < oldestSec) {
        oldestSec = targetSec;
      }
    }

    if (sum <= 0) {
      this.reset();
      return;
    }

    this.windowSum = sum;
    const minValidMs = nowMs - PACE_WINDOW_SEC * 1000;
    let activeSince =
      typeof candidate.activeSinceMs === 'number' && Number.isFinite(candidate.activeSinceMs)
        ? candidate.activeSinceMs
        : oldestSec * 1000;
    if (activeSince <= 0 || activeSince > nowMs) {
      activeSince = oldestSec * 1000;
    }
    if (activeSince < minValidMs) {
      activeSince = minValidMs;
    }
    this.activeSinceMs = activeSince;
  }
}

export const leafPaceTracker = new RollingPaceTracker();

export function formatLeafAvgSpeed(avgPerMin: number): string {
  if (!Number.isFinite(avgPerMin) || avgPerMin <= 0) {
    return '--';
  }
  if (avgPerMin < 0.1) {
    return '<0.1叶/分';
  }
  if (avgPerMin < 100) {
    return `${avgPerMin.toFixed(1)}叶/分`;
  }
  if (avgPerMin < 1000) {
    return `${Math.round(avgPerMin)}叶/分`;
  }
  return `${formatDecimal(avgPerMin)}叶/分`;
}

export function formatEtaDuration(
  remaining: number,
  etaSeconds: number | null,
  hasCollected: boolean
): string {
  if (remaining <= 0) {
    return hasCollected ? '已完成' : '--';
  }
  if (etaSeconds === null || !Number.isFinite(etaSeconds) || etaSeconds < 0) {
    return '--';
  }
  const sec = Math.max(1, Math.round(etaSeconds));
  if (sec < 60) {
    return `${sec}秒`;
  }
  if (sec < 3600) {
    const m = Math.floor(sec / 60);
    const s = sec % 60;
    return s === 0 ? `${m}分` : `${m}分${s}秒`;
  }
  if (sec < 86400) {
    const h = Math.floor(sec / 3600);
    const m = Math.floor((sec % 3600) / 60);
    return m === 0 ? `${h}小时` : `${h}小时${m}分`;
  }
  if (sec < 86400 * 100) {
    const d = Math.floor(sec / 86400);
    const h = Math.floor((sec % 86400) / 3600);
    return h === 0 ? `${d}天` : `${d}天${h}小时`;
  }
  return '>99天';
}
