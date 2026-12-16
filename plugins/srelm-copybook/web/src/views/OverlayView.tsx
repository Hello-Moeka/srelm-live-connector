import React, { useEffect, useMemo, useRef, useState } from "react";
import { fetchCharStrokes, resolveFontFamilyCSS } from "../api";
import { renderInkStrokes } from "../handwriting/brush";
import { makeMeAHanziSvgTransform } from "../handwriting/strokeOrderJudge";
import type {
  CopybookChar,
  LiveStrokePayload,
  RuntimeSnapshot,
  StrokeCharData,
} from "../types";

interface OverlayViewProps {
  snapshot: RuntimeSnapshot;
  liveStroke: LiveStrokePayload | null;
  layoutOverride?: "full" | "compact" | null;
  orientationOverride?: "landscape" | "portrait" | null;
  themeOverride?: "transparent" | "paper" | null;
}

const OverlayMiniCell: React.FC<{
  item: CopybookChar;
  isActive: boolean;
  fontCSS: string;
  inkColor: string;
}> = ({ item, isActive, fontCSS, inkColor }) => {
  const ref = useRef<HTMLCanvasElement | null>(null);
  const sz = 36;

  useEffect(() => {
    const c = ref.current;
    if (!c || !item.writable) return;
    const dpr = window.devicePixelRatio || 1;
    c.width = sz * dpr;
    c.height = sz * dpr;
    const ctx = c.getContext("2d");
    if (!ctx) return;
    ctx.setTransform(dpr, 0, 0, dpr, 0, 0);
    ctx.clearRect(0, 0, sz, sz);
    if (item.inkStrokes && item.inkStrokes.length > 0) {
      renderInkStrokes(ctx, item.inkStrokes, sz, inkColor);
    }
  }, [item.inkStrokes, item.writable, inkColor]);

  if (!item.writable) {
    return <span className="obs-mini-punct">{item.char}</span>;
  }
  return (
    <div className={`obs-mini-cell status-${item.status} ${isActive ? "active" : ""}`}>
      <span className="obs-mini-tpl" style={{ fontFamily: fontCSS }}>
        {item.char}
      </span>
      <canvas ref={ref} className="obs-mini-ink" />
    </div>
  );
};

export const OverlayView: React.FC<OverlayViewProps> = ({
  snapshot,
  liveStroke,
  layoutOverride,
  orientationOverride,
  themeOverride,
}) => {
  const layout = layoutOverride ?? snapshot.settings.obsLayout ?? "full";
  const orientation = orientationOverride ?? snapshot.settings.obsOrientation ?? "landscape";
  const theme = themeOverride ?? snapshot.settings.obsTheme ?? "transparent";

  // Fixed dimensions calibrated for recommended OBS source resolutions
  const padSize = layout === "compact" ? 248 : orientation === "portrait" ? 260 : 244;

  const fontCSS = useMemo(
    () =>
      resolveFontFamilyCSS(
        snapshot.settings.fontFamily,
        Boolean(snapshot.customFont),
      ),
    [snapshot.settings.fontFamily, snapshot.customFont],
  );

  useEffect(() => {
    const isTrans = theme === "transparent";
    document.documentElement.classList.toggle("obs-transparent-mode", isTrans);
    document.body.classList.toggle("obs-transparent-mode", isTrans);
    return () => {
      document.documentElement.classList.remove("obs-transparent-mode");
      document.body.classList.remove("obs-transparent-mode");
    };
  }, [theme]);

  const activeCard = useMemo(
    () => snapshot.queue.find((c) => c.id === snapshot.activeCardId) ?? null,
    [snapshot.queue, snapshot.activeCardId],
  );

  const activeChar = useMemo(() => {
    if (!activeCard) return null;
    const idx = snapshot.activeCharIndex;
    if (idx < 0 || idx >= activeCard.chars.length) return null;
    return activeCard.chars[idx];
  }, [activeCard, snapshot.activeCharIndex]);

  const [strokeData, setStrokeData] = useState<StrokeCharData | null>(null);
  useEffect(() => {
    let cancelled = false;
    if (activeChar?.kind === "hanzi") {
      fetchCharStrokes(activeChar.char).then((data) => {
        if (!cancelled) setStrokeData(data);
      });
    } else {
      setStrokeData(null);
    }
    return () => {
      cancelled = true;
    };
  }, [activeChar?.id, activeChar?.char, activeChar?.kind]);

  const canvasRef = useRef<HTMLCanvasElement | null>(null);

  const liveStrokeCount = useMemo(() => {
    if (
      liveStroke &&
      activeCard &&
      liveStroke.cardId === activeCard.id &&
      liveStroke.charIndex === snapshot.activeCharIndex
    ) {
      return liveStroke.strokeIndex;
    }
    return activeChar?.inkStrokes?.length ?? 0;
  }, [liveStroke, activeCard, activeChar, snapshot.activeCharIndex]);

  useEffect(() => {
    const c = canvasRef.current;
    if (!c) return;
    const dpr = window.devicePixelRatio || 1;
    c.width = padSize * dpr;
    c.height = padSize * dpr;
    const ctx = c.getContext("2d");
    if (!ctx) return;
    ctx.setTransform(dpr, 0, 0, dpr, 0, 0);
    ctx.clearRect(0, 0, padSize, padSize);

    if (
      liveStroke &&
      activeCard &&
      liveStroke.cardId === activeCard.id &&
      liveStroke.charIndex === snapshot.activeCharIndex
    ) {
      renderInkStrokes(
        ctx,
        liveStroke.strokes,
        padSize,
        snapshot.settings.inkColor,
      );
    } else if (activeChar?.inkStrokes && activeChar.inkStrokes.length > 0) {
      renderInkStrokes(
        ctx,
        activeChar.inkStrokes,
        padSize,
        snapshot.settings.inkColor,
      );
    }
  }, [
    liveStroke,
    activeCard,
    activeChar,
    padSize,
    snapshot.activeCharIndex,
    snapshot.settings.inkColor,
  ]);

  const waitingCard = useMemo(() => {
    if (activeCard) return null;
    return snapshot.queue.find((c) => c.collecting) ?? null;
  }, [activeCard, snapshot.queue]);

  // Visible window slice of chars around activeCharIndex
  const visibleSlice = useMemo(() => {
    if (!activeCard) return { items: [] as { item: CopybookChar; idx: number }[] };
    const windowLen = orientation === "portrait" ? 32 : 44;
    const lead = orientation === "portrait" ? 10 : 12;
    const start = Math.max(0, snapshot.activeCharIndex - lead);
    const end = Math.min(activeCard.chars.length, start + windowLen);
    const items: { item: CopybookChar; idx: number }[] = [];
    for (let i = start; i < end; i++) {
      items.push({ item: activeCard.chars[i], idx: i });
    }
    return { items };
  }, [activeCard, snapshot.activeCharIndex, orientation]);

  if (!activeCard && !waitingCard) {
    return (
      <div className={`obs-root obs-theme-${theme} obs-idle`}>
        <div className="obs-idle-pill">鼠标写字帖 · 等待观众送礼</div>
      </div>
    );
  }

  if (!activeCard && waitingCard) {
    return (
      <div className={`obs-root obs-theme-${theme}`}>
        <div className="obs-card obs-waiting-card">
          <div className="obs-header">
            {waitingCard.proxyFace ? (
              <img className="obs-avatar" src={waitingCard.proxyFace} alt={waitingCard.uname} />
            ) : (
              <div className="obs-avatar-fallback">{waitingCard.uname.slice(0, 1)}</div>
            )}
            <div className="obs-meta">
              <div className="obs-uname">@{waitingCard.uname}</div>
              <div className="obs-sub">
                {waitingCard.sourceLabel} · 正在采集 TA 的弹幕（已收 {waitingCard.collectedCount}/{waitingCard.targetCount} 字）
              </div>
            </div>
          </div>
        </div>
      </div>
    );
  }

  const card = activeCard!;
  const doneCount = card.chars.filter((c) => c.status === "done").length;
  const writableTotal = card.chars.filter((c) => c.writable).length;

  return (
    <div
      className={`obs-root obs-theme-${theme} obs-layout-${layout} obs-orient-${orientation}`}
    >
      <div className="obs-card">
        <div className="obs-header">
          {card.proxyFace ? (
            <img className="obs-avatar" src={card.proxyFace} alt={card.uname} />
          ) : (
            <div className="obs-avatar-fallback">{card.uname.slice(0, 1)}</div>
          )}
          <div className="obs-meta">
            <div className="obs-uname">
              <span className="obs-uname-text">@{card.uname}</span>
              <span className="obs-source">{card.sourceLabel}</span>
            </div>
            <div className="obs-sub">
              已写 {doneCount}/{writableTotal} 字 · 采集 {card.collectedCount}/{card.targetCount} 字
              {card.collecting ? "（收集中）" : ""}
            </div>
          </div>
        </div>

        <div className="obs-body">
          <div className="obs-pad-box" style={{ width: padSize, height: padSize }}>
            <svg className="obs-grid-svg" viewBox="0 0 1000 1000">
              <rect
                x="6"
                y="6"
                width="988"
                height="988"
                fill="none"
                stroke="#c77a66"
                strokeWidth="7"
              />
              <line x1="500" y1="0" x2="500" y2="1000" stroke="rgba(199,122,102,0.48)" strokeWidth="4" strokeDasharray="16 14" />
              <line x1="0" y1="500" x2="1000" y2="500" stroke="rgba(199,122,102,0.48)" strokeWidth="4" strokeDasharray="16 14" />
              {activeChar && activeChar.kind === "hanzi" && strokeData ? (
                <g transform={makeMeAHanziSvgTransform()}>
                  {strokeData.strokes.map((d, idx) => (
                    <path
                      key={idx}
                      d={d}
                      fill={
                        idx < liveStrokeCount
                          ? "rgba(22, 163, 74, 0.24)"
                          : "rgba(110, 94, 76, 0.20)"
                      }
                    />
                  ))}
                </g>
              ) : activeChar ? (
                <text
                  x="500"
                  y="530"
                  textAnchor="middle"
                  dominantBaseline="central"
                  fill="rgba(110, 94, 76, 0.24)"
                  fontSize="720"
                  fontWeight="600"
                  style={{ fontFamily: fontCSS }}
                >
                  {activeChar.char}
                </text>
              ) : null}
            </svg>
            <canvas ref={canvasRef} className="obs-ink-canvas" />
          </div>

          {layout === "full" && (
            <div className="obs-side-panel">
              <div className="obs-mini-flow">
                {visibleSlice.items.map(({ item, idx }) => (
                  <OverlayMiniCell
                    key={item.id}
                    item={item}
                    isActive={idx === snapshot.activeCharIndex}
                    fontCSS={fontCSS}
                    inkColor={snapshot.settings.inkColor}
                  />
                ))}
              </div>
              {snapshot.queue.length > 1 && (
                <div className="obs-queue-strip">
                  前方还有 {snapshot.queue.length - 1} 位观众排队
                </div>
              )}
            </div>
          )}
        </div>
      </div>
    </div>
  );
};
