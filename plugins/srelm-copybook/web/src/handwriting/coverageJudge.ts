import type { InkStroke } from "../types";
import { renderInkStrokes } from "./brush";

export interface CoverageEvalResult {
  coverage: number; // 0..1
  outRatio: number; // 0..1
  passed: boolean;
  reason: string;
}

const EVAL_SIZE = 128;

function dilateMask(src: Uint8Array, size: number, radius: number): Uint8Array {
  const dst = new Uint8Array(size * size);
  const r2 = radius * radius;
  for (let y = 0; y < size; y++) {
    for (let x = 0; x < size; x++) {
      if (!src[y * size + x]) continue;
      const minY = Math.max(0, y - radius);
      const maxY = Math.min(size - 1, y + radius);
      const minX = Math.max(0, x - radius);
      const maxX = Math.min(size - 1, x + radius);
      for (let ny = minY; ny <= maxY; ny++) {
        const dy = ny - y;
        for (let nx = minX; nx <= maxX; nx++) {
          const dx = nx - x;
          if (dx * dx + dy * dy <= r2) {
            dst[ny * size + nx] = 1;
          }
        }
      }
    }
  }
  return dst;
}

export function evaluateCoverage(
  char: string,
  fontCSS: string,
  inkStrokes: InkStroke[],
  threshold: number,
  outRatioLimit: number,
  enableOutPenalty: boolean,
): CoverageEvalResult {
  if (!char || inkStrokes.length === 0) {
    return { coverage: 0, outRatio: 0, passed: false, reason: "请先描红书写" };
  }

  // 1. Render template character mask
  const tplCanvas = document.createElement("canvas");
  tplCanvas.width = EVAL_SIZE;
  tplCanvas.height = EVAL_SIZE;
  const tplCtx = tplCanvas.getContext("2d");
  if (!tplCtx) {
    return { coverage: 0, outRatio: 0, passed: false, reason: "画布不可用" };
  }
  tplCtx.clearRect(0, 0, EVAL_SIZE, EVAL_SIZE);
  tplCtx.fillStyle = "#000";
  tplCtx.textAlign = "center";
  tplCtx.textBaseline = "middle";
  tplCtx.font = `600 ${Math.round(EVAL_SIZE * 0.72)}px ${fontCSS}`;
  tplCtx.fillText(char, EVAL_SIZE / 2, EVAL_SIZE / 2 + EVAL_SIZE * 0.03);

  const tplData = tplCtx.getImageData(0, 0, EVAL_SIZE, EVAL_SIZE).data;
  const coreMask = new Uint8Array(EVAL_SIZE * EVAL_SIZE);
  let coreCount = 0;
  for (let i = 0; i < coreMask.length; i++) {
    if (tplData[i * 4 + 3] > 32) {
      coreMask[i] = 1;
      coreCount++;
    }
  }
  if (coreCount === 0) {
    return { coverage: 1, outRatio: 0, passed: true, reason: "完成" };
  }

  // Dilate core template for forgiving hit zone + wider tolerance zone for out-of-bounds
  const hitZone = dilateMask(coreMask, EVAL_SIZE, 5);
  const toleranceZone = dilateMask(coreMask, EVAL_SIZE, 10);

  // 2. Render user ink strokes (normalize with a reasonable minimum stroke width)
  const inkCanvas = document.createElement("canvas");
  inkCanvas.width = EVAL_SIZE;
  inkCanvas.height = EVAL_SIZE;
  const inkCtx = inkCanvas.getContext("2d");
  if (!inkCtx) {
    return { coverage: 0, outRatio: 0, passed: false, reason: "画布不可用" };
  }
  inkCtx.clearRect(0, 0, EVAL_SIZE, EVAL_SIZE);
  const boostedStrokes: InkStroke[] = inkStrokes.map((st) => ({
    color: "#000",
    points: st.points.map((p) => ({ x: p.x, y: p.y, w: Math.max(p.w, 46) })),
  }));
  renderInkStrokes(inkCtx, boostedStrokes, EVAL_SIZE, "#000");

  const inkData = inkCtx.getImageData(0, 0, EVAL_SIZE, EVAL_SIZE).data;
  let coveredCore = 0;
  let inkPixels = 0;
  let outPixels = 0;

  for (let i = 0; i < coreMask.length; i++) {
    const hasInk = inkData[i * 4 + 3] > 32;
    if (coreMask[i] && hasInk) {
      coveredCore++;
    } else if (coreMask[i] && !hasInk) {
      // Check if ink fell inside small neighborhood (hitZone check handles thin brush offsets)
    }
    if (hasInk) {
      inkPixels++;
      if (!toleranceZone[i]) {
        outPixels++;
      }
    }
  }

  // Check core pixels hit by dilated user ink or ink in hitZone
  // To be fair to thinner brushes, dilate ink slightly (r=3) for core coverage
  const inkMask = new Uint8Array(EVAL_SIZE * EVAL_SIZE);
  for (let i = 0; i < inkMask.length; i++) {
    if (inkData[i * 4 + 3] > 32) inkMask[i] = 1;
  }
  const dilatedInk = dilateMask(inkMask, EVAL_SIZE, 3);
  coveredCore = 0;
  for (let i = 0; i < coreMask.length; i++) {
    if (coreMask[i] && (dilatedInk[i] || (hitZone[i] && inkMask[i]))) {
      coveredCore++;
    }
  }

  const coverage = Math.min(1, coveredCore / coreCount);
  const outRatio = inkPixels > 0 ? outPixels / inkPixels : 0;

  if (coverage < threshold) {
    return {
      coverage,
      outRatio,
      passed: false,
      reason: `覆盖率 ${Math.round(coverage * 100)}%（需 ${Math.round(threshold * 100)}%）`,
    };
  }
  if (enableOutPenalty && outRatio > outRatioLimit) {
    return {
      coverage,
      outRatio,
      passed: false,
      reason: `笔迹出界 ${Math.round(outRatio * 100)}%（上限 ${Math.round(outRatioLimit * 100)}%），请重擦后再描`,
    };
  }
  return {
    coverage,
    outRatio,
    passed: true,
    reason: `描红完成（${Math.round(coverage * 100)}%）`,
  };
}
