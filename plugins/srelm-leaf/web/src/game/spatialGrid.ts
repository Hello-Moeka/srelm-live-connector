export interface PositionedItem {
  x: number;
  y: number;
}

interface CellEntry<T extends PositionedItem> {
  cellKey: number;
  indexInCell: number;
  x: number;
  y: number;
  item: T;
}

export class SpatialLeafGrid<T extends PositionedItem> {
  private readonly cellSize: number;
  private buckets = new Map<number, T[]>();
  private entries = new Map<T, CellEntry<T>>();

  constructor(cellSize = 64) {
    this.cellSize = Math.max(8, cellSize);
  }

  private packCell(x: number, y: number): number {
    const cx = Math.floor(x / this.cellSize);
    const cy = Math.floor(y / this.cellSize);
    return ((cx & 0xffff) << 16) | (cy & 0xffff);
  }

  private packCoords(cx: number, cy: number): number {
    return ((cx & 0xffff) << 16) | (cy & 0xffff);
  }

  get size(): number {
    return this.entries.size;
  }

  insert(item: T): void {
    if (this.entries.has(item)) {
      this.remove(item);
    }
    const key = this.packCell(item.x, item.y);
    let bucket = this.buckets.get(key);
    if (!bucket) {
      bucket = [];
      this.buckets.set(key, bucket);
    }
    const indexInCell = bucket.length;
    bucket.push(item);
    this.entries.set(item, {
      cellKey: key,
      indexInCell,
      x: item.x,
      y: item.y,
      item,
    });
  }

  remove(item: T): void {
    const entry = this.entries.get(item);
    if (!entry) return;
    this.entries.delete(item);
    const bucket = this.buckets.get(entry.cellKey);
    if (!bucket) return;
    const lastIdx = bucket.length - 1;
    if (entry.indexInCell !== lastIdx) {
      const moved = bucket[lastIdx];
      bucket[entry.indexInCell] = moved;
      const movedEntry = this.entries.get(moved);
      if (movedEntry) {
        movedEntry.indexInCell = entry.indexInCell;
      }
    }
    bucket.pop();
    if (bucket.length === 0) {
      this.buckets.delete(entry.cellKey);
    }
  }

  queryRadius(cx: number, cy: number, radius: number, out: T[] = []): T[] {
    out.length = 0;
    if (radius <= 0 || this.entries.size === 0) return out;
    const r2 = radius * radius;
    const minCellX = Math.floor((cx - radius) / this.cellSize);
    const maxCellX = Math.floor((cx + radius) / this.cellSize);
    const minCellY = Math.floor((cy - radius) / this.cellSize);
    const maxCellY = Math.floor((cy + radius) / this.cellSize);

    for (let x = minCellX; x <= maxCellX; x++) {
      for (let y = minCellY; y <= maxCellY; y++) {
        const bucket = this.buckets.get(this.packCoords(x, y));
        if (!bucket) continue;
        for (let i = 0; i < bucket.length; i++) {
          const item = bucket[i];
          const dx = item.x - cx;
          const dy = item.y - cy;
          if (dx * dx + dy * dy <= r2) {
            out.push(item);
          }
        }
      }
    }
    return out;
  }

  clear(): void {
    this.buckets.clear();
    this.entries.clear();
  }
}
