import type { BoardTile } from "../types/monopoly";

export interface PositionedTile {
  index: number;
  x: number;
  y: number;
  width: number;
  height: number;
  edge: "top" | "right" | "bottom" | "left";
  ring: "outer" | "inner";
  weight: number;
  visualChars: number;
  titleFontSize: number;
  maxTitleFontSize: number;
  subtitleFontSize: number;
  targetLines: 1 | 2 | 3;
  isShortText: boolean;
  isLongText: boolean;
}

export interface DirectionArrow {
  fromIndex: number;
  toIndex: number;
  x: number;
  y: number;
  angleDeg: number;
  isRingBridge: boolean;
  isLoopClose: boolean;
}

export interface AdaptiveRingLayoutResult {
  items: PositionedTile[];
  arrows: DirectionArrow[];
  centerRect: {
    x: number;
    y: number;
    width: number;
    height: number;
  };
  uiScale: number;
  centerCubeSize: number;
  isDualRing: boolean;
  centerCompact: boolean;
  outerCount: number;
  innerCount: number;
  compact: boolean;
  ultraCompact: boolean;
}

export interface RingRect {
  x: number;
  y: number;
  width: number;
  height: number;
}

export function measureVisualChars(text: string): number {
  let units = 0;
  for (const ch of text.trim()) {
    const code = ch.codePointAt(0) ?? 0;
    units += code > 0xff ? 1.0 : 0.6;
  }
  return Math.max(1, units);
}

function computeTileWeight(tile: BoardTile): {
  weight: number;
  visualChars: number;
} {
  const titleChars = measureVisualChars(tile.title);
  let weight = 1.0;
  if (titleChars <= 3.5) {
    weight = 0.86;
  } else if (titleChars <= 6.2) {
    weight = 1.0;
  } else if (titleChars <= 10) {
    weight = 1.0 + (titleChars - 6.2) * 0.1;
  } else {
    weight = Math.min(1.68, 1.38 + (titleChars - 10) * 0.075);
  }
  return { weight, visualChars: titleChars };
}

function distributeWeightedSizes(
  weights: number[],
  totalLength: number,
  gap: number,
  minItemSize: number,
): number[] {
  const count = weights.length;
  if (count === 0) return [];
  const available = Math.max(count * 24, totalLength - gap * (count - 1));
  const safeMin = Math.min(minItemSize, available / count);

  const sumW = weights.reduce((acc, w) => acc + w, 0) || count;
  const raw = weights.map((w) => (available * w) / sumW);

  const locked = new Array<boolean>(count).fill(false);
  let lockedSum = 0;
  let unlockedWeightSum = 0;

  for (let i = 0; i < count; i++) {
    if (raw[i] < safeMin) {
      raw[i] = safeMin;
      locked[i] = true;
      lockedSum += safeMin;
    } else {
      unlockedWeightSum += weights[i];
    }
  }

  const remaining = Math.max(0, available - lockedSum);
  return raw.map((val, i) => {
    if (locked[i]) return val;
    if (unlockedWeightSum <= 0) return available / count;
    return (remaining * weights[i]) / unlockedWeightSum;
  });
}

/**
 * 动态分辨率字号求解器：
 * 不再写死 19.5/26 上限，而是随格子真实宽高与 uiScale 动态抬升上限，
 * 同时输出 maxTitleFontSize 供 FittedTileText 做双向 DOM 精确撑满拟合。
 */
function solveFittedFontSize(
  title: string,
  width: number,
  height: number,
  hasBadge: boolean,
  showSubtitle: boolean,
  isDualRing: boolean,
  uiScale: number,
): {
  titleFontSize: number;
  maxTitleFontSize: number;
  subtitleFontSize: number;
  targetLines: 1 | 2 | 3;
  isShortText: boolean;
  isLongText: boolean;
} {
  const visualChars = measureVisualChars(title);
  const padX = Math.round((width < 84 ? 10 : 14) * Math.min(1.35, Math.max(0.85, uiScale)));
  const subSpace = showSubtitle
    ? Math.round((isDualRing ? 14 : 16) * Math.min(1.4, Math.max(0.9, uiScale)))
    : 6;

  const availW = Math.max(28, width - padX);
  const topSpaceAdjusted = Math.round(
    (hasBadge ? (isDualRing ? 27 : 30) : isDualRing ? 23 : 26) *
      Math.min(1.45, Math.max(0.92, uiScale)),
  );
  const availH = Math.max(18, height - topSpaceAdjusted - subSpace);

  const isShortText = visualChars <= 3.6;
  const isLongText = visualChars >= 7.0;

  const maxCap = Math.min(
    48,
    Math.max(16, availH * (isShortText ? 0.82 : 0.64)),
  );

  const fits = (fs: number, maxLinesAllowed: number): boolean => {
    const charsPerLine = Math.max(1, Math.floor(availW / (fs * 1.05)));
    const neededLines = Math.ceil(visualChars / charsPerLine);
    if (neededLines > maxLinesAllowed) return false;
    const totalTextH = neededLines * fs * 1.22;
    return totalTextH <= availH;
  };

  let allowedLines: 1 | 2 | 3 = isShortText ? 1 : visualChars <= 13 ? 2 : 3;
  if (allowedLines === 2 && !fits(11, 2)) {
    allowedLines = 3;
  }

  let lo = 9;
  let hi = Math.max(lo, maxCap);

  for (let iter = 0; iter < 14; iter++) {
    const mid = (lo + hi) / 2;
    if (fits(mid, allowedLines)) {
      lo = mid;
    } else {
      hi = mid;
    }
  }

  const fitted = Math.max(9, Math.round(lo * 0.92 * 10) / 10);
  const subtitleFontSize = Math.max(
    9.5,
    Math.min(18, Math.round(fitted * 0.6 * 10) / 10),
  );

  return {
    titleFontSize: fitted,
    maxTitleFontSize: Math.round(maxCap * 10) / 10,
    subtitleFontSize,
    targetLines: allowedLines,
    isShortText,
    isLongText,
  };
}

function layoutOneRing(
  ringTiles: BoardTile[],
  startIndexOffset: number,
  ring: "outer" | "inner",
  rect: RingRect,
  gap: number,
  bandThicknessRatio: { tb: number; side: number },
  showSubtitle: boolean,
  isDualRing: boolean,
  uiScale: number,
): { items: PositionedTile[]; innerSafeRect: RingRect } {
  const count = ringTiles.length;
  const meta = ringTiles.map((t) => computeTileWeight(t));
  const aspect = rect.width / Math.max(1, rect.height);

  let bestSplit = { top: 3, right: 1, bottom: 3, left: 1 };
  let bestScore = Number.POSITIVE_INFINITY;

  const minTB = Math.max(2, Math.floor(count * 0.24));
  const maxTB = Math.min(count - 2, Math.ceil(count * 0.42));

  for (let top = minTB; top <= maxTB; top++) {
    for (
      let bottom = Math.max(2, top - 1);
      bottom <= Math.min(maxTB, top + 1);
      bottom++
    ) {
      const sidePool = count - top - bottom;
      if (sidePool < 2) continue;
      const right = Math.ceil(sidePool / 2);
      const left = sidePool - right;
      if (Math.abs(right - left) > 1) continue;

      const topW = meta.slice(0, top).reduce((s, m) => s + m.weight, 0);
      const rightW = meta.slice(top, top + right).reduce((s, m) => s + m.weight, 0);
      const bottomW = meta
        .slice(top + right, top + right + bottom)
        .reduce((s, m) => s + m.weight, 0);
      const leftW = meta.slice(top + right + bottom).reduce((s, m) => s + m.weight, 0);

      const tbDiff = Math.abs(topW - bottomW) / Math.max(1, topW + bottomW);
      const lrDiff = Math.abs(rightW - leftW) / Math.max(1, rightW + leftW);

      const colsApprox = (top + bottom) / 2;
      const rowsApprox = (right + left) / 2 + 2;
      const estTileW = rect.width / Math.max(2, colsApprox);
      const estTileH = rect.height / Math.max(3, rowsApprox);
      const tileAspectPenalty = Math.abs(
        Math.log(estTileW / Math.max(1, estTileH) / 1.3),
      );
      const frameRatioPenalty = Math.abs(colsApprox / Math.max(1, rowsApprox) - aspect);

      const score =
        tbDiff * 2.0 + lrDiff * 1.8 + tileAspectPenalty * 1.8 + frameRatioPenalty * 0.7;
      if (score < bestScore) {
        bestScore = score;
        bestSplit = { top, right, bottom, left };
      }
    }
  }

  const { top, right, bottom, left } = bestSplit;
  const topMeta = meta.slice(0, top);
  const rightMeta = meta.slice(top, top + right);
  const bottomMeta = meta.slice(top + right, top + right + bottom);
  const leftMeta = meta.slice(top + right + bottom);

  const maxSideRows = Math.max(1, right, left);
  const avgCols = Math.max(top, bottom);

  const idealTBHeight = (rect.height - gap * (maxSideRows + 1)) / (maxSideRows + 2);
  const tbHeight = Math.round(
    Math.max(48, Math.min(rect.height * bandThicknessRatio.tb, idealTBHeight * 1.04)),
  );

  const idealSideWidth = (rect.width - gap * (avgCols - 1)) / avgCols;
  const sideWidth = Math.round(
    Math.max(76, Math.min(rect.width * bandThicknessRatio.side, idealSideWidth * 1.12)),
  );

  const topWidths = distributeWeightedSizes(
    topMeta.map((m) => m.weight),
    rect.width,
    gap,
    Math.min(62 * uiScale, (rect.width / top) * 0.74),
  );
  const bottomWidths = distributeWeightedSizes(
    bottomMeta.map((m) => m.weight),
    rect.width,
    gap,
    Math.min(62 * uiScale, (rect.width / bottom) * 0.74),
  );

  const middleTopY = rect.y + tbHeight + gap;
  const middleTotalH = Math.max(60, rect.height - tbHeight * 2 - gap * 2);

  const rightHeights = distributeWeightedSizes(
    rightMeta.map((m) => m.weight),
    middleTotalH,
    gap,
    Math.min(44 * uiScale, (middleTotalH / Math.max(1, right)) * 0.74),
  );
  const leftHeights = distributeWeightedSizes(
    leftMeta.map((m) => m.weight),
    middleTotalH,
    gap,
    Math.min(44 * uiScale, (middleTotalH / Math.max(1, left)) * 0.74),
  );

  const items: PositionedTile[] = [];

  const pushTile = (
    localIdx: number,
    x: number,
    y: number,
    w: number,
    h: number,
    edge: PositionedTile["edge"],
  ) => {
    const tile = ringTiles[localIdx];
    const m = meta[localIdx];
    const hasBadge = Boolean(tile.badge || tile.actionType !== "none");
    const typo = solveFittedFontSize(
      tile.title,
      w,
      h,
      hasBadge,
      Boolean(showSubtitle && tile.subtitle),
      isDualRing,
      uiScale,
    );
    items.push({
      index: startIndexOffset + localIdx,
      x,
      y,
      width: w,
      height: h,
      edge,
      ring,
      weight: m.weight,
      visualChars: m.visualChars,
      ...typo,
    });
  };

  let curX = rect.x;
  for (let i = 0; i < top; i++) {
    const w = topWidths[i];
    pushTile(i, curX, rect.y, w, tbHeight, "top");
    curX += w + gap;
  }

  let curY = middleTopY;
  for (let i = 0; i < right; i++) {
    const localIdx = top + i;
    const h = rightHeights[i];
    pushTile(localIdx, rect.x + rect.width - sideWidth, curY, sideWidth, h, "right");
    curY += h + gap;
  }

  let curRightEdge = rect.x + rect.width;
  for (let i = 0; i < bottom; i++) {
    const localIdx = top + right + i;
    const w = bottomWidths[i];
    pushTile(
      localIdx,
      curRightEdge - w,
      rect.y + rect.height - tbHeight,
      w,
      tbHeight,
      "bottom",
    );
    curRightEdge -= w + gap;
  }

  let curBottomEdge = middleTopY + middleTotalH;
  for (let i = 0; i < left; i++) {
    const localIdx = top + right + bottom + i;
    const h = leftHeights[i];
    pushTile(localIdx, rect.x, curBottomEdge - h, sideWidth, h, "left");
    curBottomEdge -= h + gap;
  }

  return {
    items,
    innerSafeRect: {
      x: rect.x + sideWidth + gap,
      y: middleTopY,
      width: Math.max(120, rect.width - sideWidth * 2 - gap * 2),
      height: Math.max(100, middleTotalH),
    },
  };
}

function buildDirectionArrows(
  items: PositionedTile[],
  outerCount: number,
  isDualRing: boolean,
): DirectionArrow[] {
  if (items.length < 2) return [];
  const arrows: DirectionArrow[] = [];

  for (let i = 0; i < items.length; i++) {
    const nextIdx = (i + 1) % items.length;
    const a = items[i];
    const b = items[nextIdx];

    const isRingBridge = isDualRing && i === outerCount - 1;
    const isLoopClose = i === items.length - 1;

    // 双圈模式下不绘制内圈终点回到外圈起点的跨圈箭头，避免与外圈拐入内圈桥接箭头重叠
    if (isDualRing && isLoopClose) {
      continue;
    }

    const ax = a.x + a.width / 2;
    const ay = a.y + a.height / 2;
    const bx = b.x + b.width / 2;
    const by = b.y + b.height / 2;

    let angleDeg = (Math.atan2(by - ay, bx - ax) * 180) / Math.PI;
    let x = (ax + bx) / 2;
    let y = (ay + by) / 2;

    if (isRingBridge) {
      x = (a.x + a.width + b.x) / 2;
      const overlapTop = Math.max(a.y, b.y);
      const overlapBot = Math.min(a.y + a.height, b.y + b.height);
      y = overlapBot > overlapTop ? (overlapTop + overlapBot) / 2 : b.y + b.height / 2;
      angleDeg = 0;
    } else if (isLoopClose) {
      x = a.x + a.width / 2;
      y = (b.y + b.height + a.y) / 2;
      angleDeg = -90;
    } else if (a.edge === "top" && b.edge === "top") {
      x = (a.x + a.width + b.x) / 2;
      y = a.y + a.height / 2;
      angleDeg = 0;
    } else if (a.edge === "top" && b.edge === "right") {
      x = b.x + b.width / 2;
      y = (a.y + a.height + b.y) / 2;
      angleDeg = 90;
    } else if (a.edge === "right" && b.edge === "right") {
      x = a.x + a.width / 2;
      y = (a.y + a.height + b.y) / 2;
      angleDeg = 90;
    } else if (a.edge === "right" && b.edge === "bottom") {
      x = a.x + a.width / 2;
      y = (a.y + a.height + b.y) / 2;
      angleDeg = 90;
    } else if (a.edge === "bottom" && b.edge === "bottom") {
      x = (b.x + b.width + a.x) / 2;
      y = a.y + a.height / 2;
      angleDeg = 180;
    } else if (a.edge === "bottom" && b.edge === "left") {
      x = b.x + b.width / 2;
      y = (b.y + b.height + a.y) / 2;
      angleDeg = -90;
    } else if (a.edge === "left" && b.edge === "left") {
      x = a.x + a.width / 2;
      y = (b.y + b.height + a.y) / 2;
      angleDeg = -90;
    } else if (a.edge === "left" && b.edge === "top") {
      x = a.x + a.width / 2;
      y = (b.y + b.height + a.y) / 2;
      angleDeg = -90;
    }

    arrows.push({
      fromIndex: i,
      toIndex: nextIdx,
      x,
      y,
      angleDeg,
      isRingBridge,
      isLoopClose,
    });
  }

  return arrows;
}

export function computeAdaptiveRingLayout(
  tiles: BoardTile[],
  containerWidth: number,
  containerHeight: number,
  options?: { showSubtitle?: boolean },
): AdaptiveRingLayoutResult {
  const showSubtitle = options?.showSubtitle ?? false;
  const width = Math.max(440, containerWidth);
  const height = Math.max(360, containerHeight);

  // 全局等比缩放基准（面积均衡：720p/1080p 与偏方屏均能自然放大）
  const uiScale = Math.max(
    0.88,
    Math.min(2.0, Math.sqrt((width * height) / (920 * 560))),
  );
  const padding = Math.round((width < 640 ? 10 : 14) * Math.min(1.4, uiScale));

  const outerRect: RingRect = {
    x: padding,
    y: padding,
    width: width - padding * 2,
    height: height - padding * 2,
  };

  if (tiles.length === 0) {
    return {
      items: [],
      arrows: [],
      centerRect: outerRect,
      uiScale,
      centerCubeSize: 96,
      isDualRing: false,
      centerCompact: false,
      outerCount: 0,
      innerCount: 0,
      compact: false,
      ultraCompact: false,
    };
  }

  if (tiles.length < 4) {
    const count = tiles.length;
    const gap = Math.round(14 * Math.min(1.4, uiScale));
    const itemH = Math.round(Math.min(130, outerRect.height * 0.34));
    const maxRowW = Math.min(outerRect.width, count * 220 + gap * (count - 1));
    const itemW = Math.max(96, (maxRowW - gap * (count - 1)) / count);
    const startX = outerRect.x + (outerRect.width - maxRowW) / 2;

    const smallItems: PositionedTile[] = tiles.map((tile, idx) => {
      const x = startX + idx * (itemW + gap);
      const y = outerRect.y;
      const hasBadge = Boolean(tile.badge || tile.actionType !== "none");
      const typo = solveFittedFontSize(
        tile.title,
        itemW,
        itemH,
        hasBadge,
        Boolean(showSubtitle && tile.subtitle),
        false,
        uiScale,
      );
      return {
        index: idx,
        x,
        y,
        width: itemW,
        height: itemH,
        edge: "top",
        ring: "outer",
        weight: 1,
        visualChars: measureVisualChars(tile.title),
        ...typo,
      };
    });

    const smallArrows: DirectionArrow[] = [];
    for (let i = 0; i < smallItems.length - 1; i++) {
      const a = smallItems[i];
      const b = smallItems[i + 1];
      smallArrows.push({
        fromIndex: i,
        toIndex: i + 1,
        x: (a.x + a.width + b.x) / 2,
        y: a.y + a.height / 2,
        angleDeg: 0,
        isRingBridge: false,
        isLoopClose: false,
      });
    }

    const cr: RingRect = {
      x: outerRect.x,
      y: outerRect.y + itemH + gap,
      width: outerRect.width,
      height: Math.max(140, outerRect.height - itemH - gap),
    };
    const centerCubeSize = Math.round(
      Math.max(64, Math.min(156, Math.min(cr.width * 0.32, cr.height * 0.36))),
    );

    return {
      items: smallItems,
      arrows: smallArrows,
      centerRect: cr,
      uiScale,
      centerCubeSize,
      isDualRing: false,
      centerCompact: false,
      outerCount: count,
      innerCount: 0,
      compact: false,
      ultraCompact: false,
    };
  }

  const safeCount = Math.max(4, Math.min(60, tiles.length));
  const safeTiles = tiles.slice(0, safeCount);

  const isDualRing = safeCount > 24;

  if (!isDualRing) {
    const gap = Math.round((safeCount > 18 ? 10 : 12) * Math.min(1.45, uiScale));
    const single = layoutOneRing(
      safeTiles,
      0,
      "outer",
      outerRect,
      gap,
      { tb: 0.24, side: 0.22 },
      showSubtitle,
      false,
      uiScale,
    );
    const cr = single.innerSafeRect;
    const centerCubeSize = Math.round(
      Math.max(64, Math.min(176, Math.min(cr.width * 0.34, cr.height * 0.36))),
    );
    return {
      items: single.items,
      arrows: buildDirectionArrows(single.items, safeCount, false),
      centerRect: cr,
      uiScale,
      centerCubeSize,
      isDualRing: false,
      centerCompact: false,
      outerCount: safeCount,
      innerCount: 0,
      compact: safeCount >= 20,
      ultraCompact: false,
    };
  }

  const outerCount = Math.max(16, Math.min(safeCount - 8, Math.round(safeCount * 0.6)));
  const innerCount = safeCount - outerCount;
  const outerGap = Math.round((safeCount > 44 ? 7 : 8) * Math.min(1.45, uiScale));
  const ringGap = Math.round((safeCount > 44 ? 9 : 11) * Math.min(1.45, uiScale));

  const outerRes = layoutOneRing(
    safeTiles.slice(0, outerCount),
    0,
    "outer",
    outerRect,
    outerGap,
    { tb: 0.165, side: 0.145 },
    showSubtitle,
    true,
    uiScale,
  );

  const innerBox: RingRect = {
    x: outerRes.innerSafeRect.x + ringGap,
    y: outerRes.innerSafeRect.y + ringGap,
    width: Math.max(220, outerRes.innerSafeRect.width - ringGap * 2),
    height: Math.max(160, outerRes.innerSafeRect.height - ringGap * 2),
  };

  const innerRes = layoutOneRing(
    safeTiles.slice(outerCount),
    outerCount,
    "inner",
    innerBox,
    outerGap,
    { tb: 0.22, side: 0.2 },
    showSubtitle,
    true,
    uiScale,
  );

  const items = [...outerRes.items, ...innerRes.items];
  const cr = innerRes.innerSafeRect;
  const heightBudgetRatio = cr.height < 260 ? 0.24 : cr.height < 340 ? 0.3 : 0.36;
  const centerCubeSize = Math.round(
    Math.max(40, Math.min(144, Math.min(cr.width * 0.3, cr.height * heightBudgetRatio))),
  );

  return {
    items,
    arrows: buildDirectionArrows(items, outerCount, true),
    centerRect: cr,
    uiScale,
    centerCubeSize,
    isDualRing: true,
    centerCompact: true,
    outerCount,
    innerCount,
    compact: true,
    ultraCompact: safeCount >= 46,
  };
}
