import type { InkPoint, InkStroke } from "../types";

export const NORM_SPACE = 1000;

/**
 * Maps mouse speed (norm units / ms) to relative brush width (fast = thin, slow = thick).
 */
export function computeSpeedWidth(
  prev: InkPoint,
  nextX: number,
  nextY: number,
  dtMs: number,
  baseWidth: number,
): number {
  const dx = nextX - prev.x;
  const dy = nextY - prev.y;
  const dist = Math.hypot(dx, dy);
  const velocity = dist / Math.max(dtMs, 8); // norm units per ms (typical 0.1 .. 4.0)

  const minW = Math.max(8, baseWidth * 0.45);
  const maxW = Math.min(82, baseWidth * 1.32);
  const t = Math.min(1, velocity / 2.8);
  const targetW = maxW - (maxW - minW) * t;
  // Smooth width transitions to avoid abrupt blobs
  return prev.w * 0.58 + targetW * 0.42;
}

/**
 * Renders normalized [0..1000] InkStrokes onto a target canvas of `size x size`.
 */
export function renderInkStrokes(
  ctx: CanvasRenderingContext2D,
  strokes: InkStroke[],
  size: number,
  defaultColor = "#1b1917",
  scaleFactor = 1,
): void {
  const s = (size / NORM_SPACE) * scaleFactor;
  ctx.save();
  ctx.lineCap = "round";
  ctx.lineJoin = "round";

  for (const stroke of strokes) {
    const pts = stroke.points;
    if (!pts || pts.length === 0) continue;
    const color = stroke.color || defaultColor;
    ctx.fillStyle = color;
    ctx.strokeStyle = color;

    if (pts.length === 1) {
      const p = pts[0];
      const r = Math.max(1.2, (p.w * s) / 2);
      ctx.beginPath();
      ctx.arc(p.x * s, p.y * s, r, 0, Math.PI * 2);
      ctx.fill();
      continue;
    }

    for (let i = 1; i < pts.length; i++) {
      const p0 = pts[i - 1];
      const p1 = pts[i];
      const w = Math.max(1.2, ((p0.w + p1.w) * 0.5) * s);
      ctx.lineWidth = w;
      ctx.beginPath();
      if (i === 1) {
        ctx.moveTo(p0.x * s, p0.y * s);
        ctx.lineTo((p0.x + p1.x) * 0.5 * s, (p0.y + p1.y) * 0.5 * s);
      } else {
        const prev = pts[i - 2];
        const mid0x = ((prev.x + p0.x) * 0.5) * s;
        const mid0y = ((prev.y + p0.y) * 0.5) * s;
        const mid1x = ((p0.x + p1.x) * 0.5) * s;
        const mid1y = ((p0.y + p1.y) * 0.5) * s;
        ctx.moveTo(mid0x, mid0y);
        ctx.quadraticCurveTo(p0.x * s, p0.y * s, mid1x, mid1y);
      }
      ctx.stroke();
    }

    // Final segment tail
    const last = pts[pts.length - 1];
    const prev = pts[pts.length - 2];
    ctx.lineWidth = Math.max(1.2, last.w * s);
    ctx.beginPath();
    ctx.moveTo(((prev.x + last.x) * 0.5) * s, ((prev.y + last.y) * 0.5) * s);
    ctx.lineTo(last.x * s, last.y * s);
    ctx.stroke();
  }
  ctx.restore();
}
