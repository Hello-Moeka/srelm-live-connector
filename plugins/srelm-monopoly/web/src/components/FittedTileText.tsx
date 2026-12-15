import { useLayoutEffect, useRef, useState } from "react";

interface FittedTileTextProps {
  text: string;
  preferredFontSize: number;
  maxFontSize: number;
  minFontSize?: number;
  fontScaleRatio?: number;
  fontSignature?: string;
  boxWidth: number;
  boxHeight: number;
  className?: string;
}

/**
 * 双向 DOM 二分拟合组件：
 * 响应画布尺寸、字体更换与全局字体比例微调（70%~150%），
 * 在真实容器宽高内找到最饱满可读字号且严格保证 0 溢出。
 */
export function FittedTileText({
  text,
  preferredFontSize,
  maxFontSize,
  minFontSize = 9.5,
  fontScaleRatio = 1,
  fontSignature = "",
  boxWidth,
  boxHeight,
  className = "",
}: FittedTileTextProps) {
  const outerRef = useRef<HTMLDivElement | null>(null);
  const innerRef = useRef<HTMLDivElement | null>(null);
  const [fontSize, setFontSize] = useState(preferredFontSize);

  useLayoutEffect(() => {
    const outer = outerRef.current;
    const inner = innerRef.current;
    if (!outer || !inner) return;

    const fit = () => {
      const maxH = outer.clientHeight;
      const maxW = outer.clientWidth;
      if (maxH <= 4 || maxW <= 4) return;

      const scale = Math.min(1.5, Math.max(0.7, fontScaleRatio));
      let lo = minFontSize;
      let hi = Math.max(minFontSize, maxFontSize * (scale >= 1 ? scale : 1));

      // 10 轮真实 DOM 二分测量，求取严格不溢出的物理最大字号
      for (let i = 0; i < 10; i++) {
        const mid = (lo + hi) / 2;
        inner.style.fontSize = `${mid}px`;
        const fits = inner.scrollHeight <= maxH && inner.scrollWidth <= maxW;
        if (fits) {
          lo = mid;
        } else {
          hi = mid;
        }
      }

      const fittedMax = lo * 0.92;
      const scaled = scale < 1 ? fittedMax * scale : fittedMax;
      let safe = Math.max(minFontSize, Math.round(scaled * 10) / 10);
      inner.style.fontSize = `${safe}px`;

      // 兜底收缩：若宽体/书法字或字体微调后仍超出物理边界，逐步下探直至 0 溢出
      while (safe > 8 && (inner.scrollHeight > maxH || inner.scrollWidth > maxW)) {
        safe = Math.round((safe - 0.5) * 10) / 10;
        inner.style.fontSize = `${safe}px`;
      }

      setFontSize(safe);
    };

    fit();

    let rafId = 0;
    const ro = new ResizeObserver(() => {
      cancelAnimationFrame(rafId);
      rafId = requestAnimationFrame(fit);
    });
    ro.observe(outer);

    return () => {
      cancelAnimationFrame(rafId);
      ro.disconnect();
    };
  }, [
    text,
    preferredFontSize,
    maxFontSize,
    minFontSize,
    fontScaleRatio,
    fontSignature,
    boxWidth,
    boxHeight,
  ]);

  return (
    <div
      ref={outerRef}
      style={{
        width: "100%",
        height: "100%",
        display: "flex",
        alignItems: "center",
        justifyContent: "center",
        overflow: "hidden",
      }}
    >
      <div
        ref={innerRef}
        className={className}
        style={{
          fontSize,
          width: "100%",
        }}
      >
        {text}
      </div>
    </div>
  );
}
