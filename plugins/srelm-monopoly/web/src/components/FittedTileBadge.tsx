import { useLayoutEffect, useRef, useState } from "react";
import type { TileActionType } from "../types/monopoly";
import { TileBadgeIcon } from "./ui/PartyIcons";

interface FittedTileBadgeProps {
  text: string;
  isStart?: boolean;
  isFinish?: boolean;
  actionType: TileActionType;
  uiScale: number;
  fontScaleRatio: number;
  fontSignature: string;
  boxWidth: number;
}

/**
 * 右上角角标自动缩放组件：
 * 绝不使用省略号截断，当空间较窄时自动等比缩小字号、内边距与图标尺寸以完整显示文字。
 */
export function FittedTileBadge({
  text,
  isStart,
  isFinish,
  actionType,
  uiScale,
  fontScaleRatio,
  fontSignature,
  boxWidth,
}: FittedTileBadgeProps) {
  const badgeRef = useRef<HTMLSpanElement | null>(null);
  const scaleBase = Math.min(1.5, Math.max(0.9, uiScale));
  const fsRatio = Math.min(1.3, Math.max(0.75, fontScaleRatio));
  const maxFs = Math.min(19, Math.max(9.5, 11.5 * scaleBase * fsRatio));

  const [fittedFs, setFittedFs] = useState<number>(() => Math.round(maxFs * 10) / 10);

  useLayoutEffect(() => {
    const el = badgeRef.current;
    if (!el) return;
    const row = el.parentElement;
    if (!row) return;

    const applySizing = (fs: number) => {
      const ratio = fs / 11.5;
      el.style.fontSize = `${fs}px`;
      el.style.padding = `${Math.max(1, Math.round(1.5 * ratio * 10) / 10)}px ${Math.max(
        3.5,
        Math.round(6 * ratio * 10) / 10,
      )}px`;
      el.style.gap = `${Math.max(2, Math.round(3 * ratio * 10) / 10)}px`;
      const svg = el.querySelector("svg");
      if (svg) {
        const iconPx = Math.max(7, Math.round(fs * 0.92));
        svg.setAttribute("width", String(iconPx));
        svg.setAttribute("height", String(iconPx));
      }
    };

    const fit = () => {
      const parentW = row.clientWidth;
      if (parentW <= 12) return;
      const indexEl = row.querySelector(".tile-index") as HTMLElement | null;
      const indexW = indexEl ? indexEl.getBoundingClientRect().width : 0;
      const availW = Math.max(22, parentW - indexW - 5);

      const minFs = 6.8;
      applySizing(maxFs);
      if (el.scrollWidth <= availW + 0.3) {
        const next = Math.round(maxFs * 10) / 10;
        setFittedFs((prev) => (Math.abs(prev - next) > 0.1 ? next : prev));
        return;
      }

      let lo = minFs;
      let hi = maxFs;
      for (let i = 0; i < 9; i++) {
        const mid = (lo + hi) / 2;
        applySizing(mid);
        if (el.scrollWidth <= availW + 0.2) {
          lo = mid;
        } else {
          hi = mid;
        }
      }

      let safe = Math.max(minFs, Math.round(lo * 10) / 10);
      applySizing(safe);
      while (safe > 6.5 && el.scrollWidth > availW + 0.2) {
        safe = Math.round((safe - 0.4) * 10) / 10;
        applySizing(safe);
      }

      setFittedFs((prev) => (Math.abs(prev - safe) > 0.1 ? safe : prev));
    };

    fit();

    let rafId = 0;
    const ro = new ResizeObserver(() => {
      cancelAnimationFrame(rafId);
      rafId = requestAnimationFrame(fit);
    });
    ro.observe(row);

    return () => {
      cancelAnimationFrame(rafId);
      ro.disconnect();
    };
  }, [text, maxFs, fontSignature, boxWidth]);

  const ratio = fittedFs / 11.5;
  const padV = Math.max(1, Math.round(1.5 * ratio * 10) / 10);
  const padH = Math.max(3.5, Math.round(6 * ratio * 10) / 10);
  const fittedGap = Math.max(2, Math.round(3 * ratio * 10) / 10);
  const fittedIconSize = Math.max(7, Math.round(fittedFs * 0.92));

  return (
    <span
      ref={badgeRef}
      className="tile-badge"
      style={{
        fontSize: fittedFs,
        padding: `${padV}px ${padH}px`,
        gap: fittedGap,
      }}
    >
      <TileBadgeIcon
        isStart={isStart}
        isFinish={isFinish}
        actionType={actionType}
        size={fittedIconSize}
      />
      <span className="tile-badge-text">{text}</span>
    </span>
  );
}
