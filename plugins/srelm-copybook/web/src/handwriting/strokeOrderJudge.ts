import type { InkPoint } from "../types";

export interface StrokeMatchResult {
  matched: boolean;
  reason: string;
}

interface Pt2D {
  x: number;
  y: number;
}

/**
 * Converts MakeMeAHanzi median coordinate space (X:0..1024, Y:900..-124 top-to-bottom flipped)
 * into normalized [0..1000] canvas space.
 */
export function convertMedianToNorm(median: number[][]): Pt2D[] {
  return median.map(([mx, my]) => ({
    x: (mx / 1024) * 1000,
    y: ((900 - my) / 1024) * 1000,
  }));
}

/**
 * Returns SVG transform string that maps MakeMeAHanzi [0..1024, 900..-124] path strings
 * into a 1000x1000 viewBox cleanly.
 */
export function makeMeAHanziSvgTransform(): string {
  const s = 1000 / 1024;
  return `scale(${s}, ${-s}) translate(0, -900)`;
}

function pathLength(pts: Pt2D[]): number {
  let len = 0;
  for (let i = 1; i < pts.length; i++) {
    len += Math.hypot(pts[i].x - pts[i - 1].x, pts[i].y - pts[i - 1].y);
  }
  return len;
}

function resamplePoints(pts: Pt2D[], count: number): Pt2D[] {
  if (pts.length === 0) return [];
  if (pts.length === 1) return Array.from({ length: count }, () => ({ ...pts[0] }));

  const total = pathLength(pts);
  if (total < 1e-3) {
    return Array.from({ length: count }, () => ({ ...pts[0] }));
  }

  const step = total / (count - 1);
  const out: Pt2D[] = [{ ...pts[0] }];
  let acc = 0;
  let i = 1;
  let prev = { ...pts[0] };

  while (i < pts.length && out.length < count) {
    const curr = pts[i];
    const seg = Math.hypot(curr.x - prev.x, curr.y - prev.y);
    if (acc + seg >= step) {
      const t = (step - acc) / seg;
      const nx = prev.x + t * (curr.x - prev.x);
      const ny = prev.y + t * (curr.y - prev.y);
      const p = { x: nx, y: ny };
      out.push(p);
      prev = p;
      acc = 0;
    } else {
      acc += seg;
      prev = curr;
      i++;
    }
  }
  while (out.length < count) {
    out.push({ ...pts[pts.length - 1] });
  }
  return out;
}

/**
 * Compares user-drawn InkPoints against a target MakeMeAHanzi median stroke.
 * Tuned for mouse handwriting comfort while strictly enforcing stroke order & direction.
 */
export function evaluateSingleStroke(
  userPoints: InkPoint[],
  targetMedian: number[][],
): StrokeMatchResult {
  if (userPoints.length < 2) {
    return { matched: false, reason: "笔画过短，请完整描出当前高亮笔画" };
  }
  const targetPts = convertMedianToNorm(targetMedian);
  if (targetPts.length < 2) {
    return { matched: true, reason: "ok" };
  }

  const user2D: Pt2D[] = userPoints.map((p) => ({ x: p.x, y: p.y }));
  const uLen = pathLength(user2D);
  const tLen = pathLength(targetPts);

  // Dot strokes (short medians like '点')
  const isDot = tLen < 120;
  if (!isDot && uLen < tLen * 0.35) {
    return { matched: false, reason: "笔画写短了，请拉完整" };
  }
  if (uLen > Math.max(tLen * 2.4, 320)) {
    return { matched: false, reason: "笔画太长或连笔了，请单独写这一笔" };
  }

  const N = 24;
  const uSample = resamplePoints(user2D, N);
  const tSample = resamplePoints(targetPts, N);

  const startDist = Math.hypot(uSample[0].x - tSample[0].x, uSample[0].y - tSample[0].y);
  const endDist = Math.hypot(uSample[N - 1].x - tSample[N - 1].x, uSample[N - 1].y - tSample[N - 1].y);

  let sumForward = 0;
  let sumReverse = 0;
  for (let i = 0; i < N; i++) {
    sumForward += Math.hypot(uSample[i].x - tSample[i].x, uSample[i].y - tSample[i].y);
    sumReverse += Math.hypot(
      uSample[i].x - tSample[N - 1 - i].x,
      uSample[i].y - tSample[N - 1 - i].y,
    );
  }
  const meanDist = sumForward / N;
  const meanReverseDist = sumReverse / N;

  // Detect reverse stroke robustly even on curved or hooked strokes (横折钩 / 竖弯钩)
  if (!isDot && meanReverseDist < meanDist * 0.82) {
    return { matched: false, reason: "运笔方向反了，请从绿色圆点起点开始描" };
  }

  // Straight-line direction check only when target stroke itself is nearly straight
  const ux = uSample[N - 1].x - uSample[0].x;
  const uy = uSample[N - 1].y - uSample[0].y;
  const tx = tSample[N - 1].x - tSample[0].x;
  const ty = tSample[N - 1].y - tSample[0].y;
  const uMag = Math.hypot(ux, uy);
  const tMag = Math.hypot(tx, ty);
  const isNearlyStraight = tLen > 0 && tMag / tLen > 0.72;
  let dirCos = 1;
  if (uMag > 25 && tMag > 25) {
    dirCos = (ux * tx + uy * ty) / (uMag * tMag);
  }
  if (!isDot && isNearlyStraight && tMag > 90 && dirCos < -0.15) {
    return { matched: false, reason: "运笔方向反了，请从绿色圆点起点开始描" };
  }

  const maxEndpointDist = isDot ? 215 : 255;
  const maxMeanDist = isDot ? 185 : 190;

  if (startDist > maxEndpointDist) {
    return { matched: false, reason: "起笔位置偏差较大，请从绿色圆点起笔" };
  }
  if (endDist > maxEndpointDist + 30) {
    return { matched: false, reason: "收笔位置偏差较大，请沿着高亮笔画写完" };
  }
  if (meanDist > maxMeanDist) {
    return { matched: false, reason: "轨迹偏离笔画轮廓，请沿高亮虚影描红" };
  }
  if (!isDot && isNearlyStraight && tMag > 90 && dirCos < 0.25) {
    return { matched: false, reason: "笔画走势偏差，请注意横竖撇捺方向" };
  }

  return { matched: true, reason: "笔画正确" };
}
