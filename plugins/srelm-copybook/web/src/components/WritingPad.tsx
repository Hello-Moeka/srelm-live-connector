import React, { useCallback, useEffect, useMemo, useRef, useState } from "react";
import {
  Check,
  Eraser,
  Redo2,
  SkipForward,
  Sparkles,
  Undo2,
} from "lucide-react";
import { fetchCharStrokes } from "../api";
import {
  NORM_SPACE,
  computeSpeedWidth,
  renderInkStrokes,
} from "../handwriting/brush";
import { evaluateCoverage } from "../handwriting/coverageJudge";
import {
  convertMedianToNorm,
  evaluateSingleStroke,
  makeMeAHanziSvgTransform,
} from "../handwriting/strokeOrderJudge";
import type {
  CopybookChar,
  CopybookSettings,
  InkPoint,
  InkStroke,
  LiveStrokePayload,
  StrokeCharData,
} from "../types";

interface WritingPadProps {
  cardId: string;
  charIndex: number;
  charItem: CopybookChar | null;
  settings: CopybookSettings;
  fontCSS: string;
  shortcutsDisabled?: boolean;
  onComplete: (strokes: InkStroke[]) => Promise<void>;
  onSkip: () => Promise<void>;
  onLiveStroke: (payload: LiveStrokePayload) => void;
}

const PAD_DISPLAY_SIZE = 440;

export const WritingPad: React.FC<WritingPadProps> = ({
  cardId,
  charIndex,
  charItem,
  settings,
  fontCSS,
  shortcutsDisabled = false,
  onComplete,
  onSkip,
  onLiveStroke,
}) => {
  const canvasRef = useRef<HTMLCanvasElement | null>(null);
  const [strokes, setStrokes] = useState<InkStroke[]>([]);
  const [strokeData, setStrokeData] = useState<StrokeCharData | null>(null);
  const [loadingStroke, setLoadingStroke] = useState(false);
  const [coveragePct, setCoveragePct] = useState(0);
  const [outRatioPct, setOutRatioPct] = useState(0);
  const [feedback, setFeedback] = useState<string>("");
  const [feedbackKind, setFeedbackKind] = useState<"info" | "warn" | "ok">("info");
  const [busy, setBusy] = useState(false);

  const activeStrokeRef = useRef<InkPoint[] | null>(null);
  const lastTimeRef = useRef<number>(0);
  const lastBroadcastRef = useRef<number>(0);
  const completingRef = useRef<boolean>(false);

  // Reset pad whenever target char changes
  useEffect(() => {
    setStrokes([]);
    activeStrokeRef.current = null;
    completingRef.current = false;
    setCoveragePct(0);
    setOutRatioPct(0);
    setFeedback("");
    setFeedbackKind("info");
    setBusy(false);

    if (!charItem) {
      setStrokeData(null);
      return;
    }

    let cancelled = false;
    if (charItem.kind === "hanzi") {
      setLoadingStroke(true);
      fetchCharStrokes(charItem.char).then((data) => {
        if (!cancelled) {
          setStrokeData(data);
          setLoadingStroke(false);
        }
      });
    } else {
      setStrokeData(null);
      setLoadingStroke(false);
    }

    onLiveStroke({
      cardId,
      charIndex,
      strokeIndex: 0,
      strokes: [],
    });

    return () => {
      cancelled = true;
    };
  }, [cardId, charIndex, charItem?.id]);

  // Locked to stroke-order mode for Hanzi; auto-fallback to coverage for English/digits/missing data
  const effectiveMode = useMemo<"coverage" | "stroke">(() => {
    if (
      charItem?.kind === "hanzi" &&
      strokeData &&
      strokeData.strokes.length > 0 &&
      strokeData.medians.length > 0
    ) {
      return "stroke";
    }
    return "coverage";
  }, [charItem?.kind, strokeData]);

  const isFallbackCoverage =
    charItem !== null &&
    !loadingStroke &&
    effectiveMode === "coverage";

  // Redraw ink canvas
  const redrawCanvas = useCallback(
    (committed: InkStroke[], activePts: InkPoint[] | null) => {
      const canvas = canvasRef.current;
      if (!canvas) return;
      const dpr = window.devicePixelRatio || 1;
      const targetPx = Math.round(PAD_DISPLAY_SIZE * dpr);
      if (canvas.width !== targetPx || canvas.height !== targetPx) {
        canvas.width = targetPx;
        canvas.height = targetPx;
      }
      const ctx = canvas.getContext("2d");
      if (!ctx) return;
      ctx.setTransform(dpr, 0, 0, dpr, 0, 0);
      ctx.clearRect(0, 0, PAD_DISPLAY_SIZE, PAD_DISPLAY_SIZE);

      const all: InkStroke[] = activePts
        ? [...committed, { points: activePts, color: settings.inkColor }]
        : committed;
      renderInkStrokes(ctx, all, PAD_DISPLAY_SIZE, settings.inkColor);
    },
    [settings.inkColor],
  );

  useEffect(() => {
    redrawCanvas(strokes, activeStrokeRef.current);
  }, [strokes, redrawCanvas]);

  const toNormPoint = (
    e: React.PointerEvent<HTMLCanvasElement>,
    width: number,
  ): InkPoint => {
    const rect = e.currentTarget.getBoundingClientRect();
    const x = Math.max(0, Math.min(NORM_SPACE, ((e.clientX - rect.left) / rect.width) * NORM_SPACE));
    const y = Math.max(0, Math.min(NORM_SPACE, ((e.clientY - rect.top) / rect.height) * NORM_SPACE));
    return { x, y, w: width };
  };

  const emitLive = useCallback(
    (nextStrokes: InkStroke[], activePts?: InkPoint[] | null, force = false) => {
      const now = performance.now();
      if (!force && now - lastBroadcastRef.current < 32) return;
      lastBroadcastRef.current = now;
      const all = activePts
        ? [...nextStrokes, { points: activePts, color: settings.inkColor }]
        : nextStrokes;
      onLiveStroke({
        cardId,
        charIndex,
        strokeIndex: nextStrokes.length,
        strokes: all,
        activePoint: activePts && activePts.length > 0 ? activePts[activePts.length - 1] : undefined,
      });
    },
    [cardId, charIndex, onLiveStroke, settings.inkColor],
  );

  const triggerComplete = useCallback(
    async (finalStrokes: InkStroke[], message: string) => {
      if (completingRef.current) return;
      completingRef.current = true;
      setBusy(true);
      setFeedback(message);
      setFeedbackKind("ok");
      await new Promise((r) => setTimeout(r, 180));
      try {
        await onComplete(finalStrokes);
      } finally {
        completingRef.current = false;
        setBusy(false);
      }
    },
    [onComplete],
  );

  const handlePointerDown = (e: React.PointerEvent<HTMLCanvasElement>) => {
    if (!charItem || busy || completingRef.current || loadingStroke) return;
    if (e.button !== 0 && e.pointerType === "mouse") return;
    e.currentTarget.setPointerCapture(e.pointerId);
    const pt = toNormPoint(e, settings.brushWidth);
    activeStrokeRef.current = [pt];
    lastTimeRef.current = performance.now();
    redrawCanvas(strokes, activeStrokeRef.current);
    emitLive(strokes, activeStrokeRef.current, true);
  };

  const handlePointerMove = (e: React.PointerEvent<HTMLCanvasElement>) => {
    const active = activeStrokeRef.current;
    if (!active || !charItem || busy) return;
    const now = performance.now();
    const dt = now - lastTimeRef.current;
    const prev = active[active.length - 1];
    const rawPt = toNormPoint(e, prev.w);
    const dist = Math.hypot(rawPt.x - prev.x, rawPt.y - prev.y);
    if (dist < 4) return;
    const w = computeSpeedWidth(prev, rawPt.x, rawPt.y, dt, settings.brushWidth);
    active.push({ x: rawPt.x, y: rawPt.y, w });
    lastTimeRef.current = now;
    redrawCanvas(strokes, active);
    emitLive(strokes, active, false);
  };

  const finishStroke = async () => {
    const active = activeStrokeRef.current;
    if (!active || !charItem) return;
    activeStrokeRef.current = null;
    if (active.length === 0) return;

    const newStroke: InkStroke = { points: active, color: settings.inkColor };

    if (effectiveMode === "stroke" && strokeData) {
      const expectedIdx = strokes.length;
      if (expectedIdx >= strokeData.medians.length) return;
      const res = evaluateSingleStroke(active, strokeData.medians[expectedIdx]);
      if (!res.matched) {
        setFeedback(res.reason);
        setFeedbackKind("warn");
        redrawCanvas(strokes, null);
        emitLive(strokes, null, true);
        return;
      }

      const nextStrokes = [...strokes, newStroke];
      setStrokes(nextStrokes);
      emitLive(nextStrokes, null, true);

      if (nextStrokes.length >= strokeData.medians.length) {
        await triggerComplete(nextStrokes, "笔顺全对，完成！");
      } else {
        setFeedback(
          `第 ${nextStrokes.length} / ${strokeData.medians.length} 笔正确`,
        );
        setFeedbackKind("ok");
      }
      return;
    }

    // Coverage mode
    const nextStrokes = [...strokes, newStroke];
    setStrokes(nextStrokes);
    emitLive(nextStrokes, null, true);

    const evalRes = evaluateCoverage(
      charItem.char,
      fontCSS,
      nextStrokes,
      settings.coverageThreshold,
      settings.outRatioLimit,
      settings.enableOutPenalty,
    );
    setCoveragePct(Math.round(evalRes.coverage * 100));
    setOutRatioPct(Math.round(evalRes.outRatio * 100));
    setFeedback(evalRes.reason);
    setFeedbackKind(evalRes.passed ? "ok" : evalRes.outRatio > settings.outRatioLimit && settings.enableOutPenalty ? "warn" : "info");

    if (evalRes.passed) {
      await triggerComplete(nextStrokes, evalRes.reason);
    }
  };

  const handleClear = useCallback(() => {
    if (busy) return;
    activeStrokeRef.current = null;
    setStrokes([]);
    setCoveragePct(0);
    setOutRatioPct(0);
    setFeedback("已擦除画布");
    setFeedbackKind("info");
    emitLive([], null, true);
  }, [busy, emitLive]);

  const handleUndo = useCallback(() => {
    if (busy || strokes.length === 0) return;
    const next = strokes.slice(0, -1);
    setStrokes(next);
    if (effectiveMode === "coverage" && charItem) {
      if (next.length === 0) {
        setCoveragePct(0);
        setOutRatioPct(0);
        setFeedback("");
      } else {
        const evalRes = evaluateCoverage(
          charItem.char,
          fontCSS,
          next,
          settings.coverageThreshold,
          settings.outRatioLimit,
          settings.enableOutPenalty,
        );
        setCoveragePct(Math.round(evalRes.coverage * 100));
        setOutRatioPct(Math.round(evalRes.outRatio * 100));
        setFeedback(evalRes.reason);
        setFeedbackKind("info");
      }
    } else {
      setFeedback(`已撤回，请写第 ${next.length + 1} 笔`);
      setFeedbackKind("info");
    }
    emitLive(next, null, true);
  }, [busy, strokes, effectiveMode, charItem, fontCSS, settings, emitLive]);

  const handleManualPass = useCallback(async () => {
    if (!charItem || busy) return;
    await triggerComplete(strokes, "手动确认过字");
  }, [charItem, busy, strokes, triggerComplete]);

  // Keyboard shortcuts: Space=Manual Pass, Z=Undo, C=Clear (disabled while any modal/drawer is open)
  useEffect(() => {
    if (shortcutsDisabled) return;
    const onKeyDown = (e: KeyboardEvent) => {
      const tag = (e.target as HTMLElement | null)?.tagName;
      if (tag === "INPUT" || tag === "TEXTAREA" || tag === "SELECT") return;
      if (e.code === "Space") {
        e.preventDefault();
        void handleManualPass();
      } else if (e.key.toLowerCase() === "z" && (e.ctrlKey || e.metaKey || !e.shiftKey)) {
        if (strokes.length > 0) {
          e.preventDefault();
          handleUndo();
        }
      } else if (e.key.toLowerCase() === "c" && !e.ctrlKey && !e.metaKey) {
        e.preventDefault();
        handleClear();
      }
    };
    window.addEventListener("keydown", onKeyDown);
    return () => window.removeEventListener("keydown", onKeyDown);
  }, [shortcutsDisabled, handleManualPass, handleUndo, handleClear, strokes.length]);

  const expectedStrokeIdx = strokes.length;
  const activeMedianPoints = useMemo(() => {
    if (
      effectiveMode !== "stroke" ||
      !strokeData ||
      expectedStrokeIdx >= strokeData.medians.length
    ) {
      return null;
    }
    return convertMedianToNorm(strokeData.medians[expectedStrokeIdx]);
  }, [effectiveMode, strokeData, expectedStrokeIdx]);

  if (!charItem) {
    return (
      <div className="writing-pad-empty">
        <div className="tianzige-placeholder">
          <Sparkles size={32} />
          <h3>当前暂无待写字帖</h3>
          <ol className="empty-guide-steps">
            <li>点上方「礼物规则」绑定礼物对应采集字数</li>
            <li>点「OBS 链接」按横屏或竖屏推荐分辨率添加到直播间</li>
            <li>粉丝送礼发弹幕后自动上字，也可先点左侧「自建字帖」试写</li>
          </ol>
        </div>
      </div>
    );
  }

  return (
    <div className="writing-pad-wrap">
      {/* Top status bar above pad */}
      <div className="pad-status-strip">
        <div className="pad-char-meta">
          <span className="pad-char-badge">{charItem.char}</span>
          <span className="pad-mode-pill">
            {loadingStroke
              ? "正在加载笔顺..."
              : effectiveMode === "stroke"
                ? `按笔顺描红 · 第 ${Math.min(expectedStrokeIdx + 1, strokeData?.medians.length ?? 1)} / ${strokeData?.medians.length ?? 1} 笔`
                : isFallbackCoverage
                  ? "英文 / 数字：沿底字轮廓描红"
                  : "轮廓描红"}
          </span>
          {charItem.strokes ? (
            <span className="pad-stroke-count">{charItem.strokes} 画</span>
          ) : null}
        </div>

        <div className="pad-progress-inline">
          {effectiveMode === "coverage" ? (
            <>
              <div className="cov-bar">
                <div
                  className="cov-bar-fill"
                  style={{ width: `${Math.min(100, coveragePct)}%` }}
                />
              </div>
              <span className="cov-label">
                {coveragePct}% / {Math.round(settings.coverageThreshold * 100)}%
              </span>
            </>
          ) : (
            <span className="cov-label">
              已完成 {expectedStrokeIdx} / {strokeData?.medians.length ?? 0} 笔
            </span>
          )}
        </div>
      </div>

      {/* Main Tianzige Board */}
      <div className="tianzige-stage" style={{ width: PAD_DISPLAY_SIZE, height: PAD_DISPLAY_SIZE }}>
        <svg
          className="tianzige-grid-svg"
          viewBox="0 0 1000 1000"
          aria-hidden="true"
        >
          {/* Outer frame */}
          <rect
            x="4"
            y="4"
            width="992"
            height="992"
            fill="none"
            stroke="#c77a66"
            strokeWidth="5"
          />
          {/* Crosshair dashed lines */}
          <line x1="500" y1="0" x2="500" y2="1000" stroke="rgba(199,122,102,0.45)" strokeWidth="2.5" strokeDasharray="14 12" />
          <line x1="0" y1="500" x2="1000" y2="500" stroke="rgba(199,122,102,0.45)" strokeWidth="2.5" strokeDasharray="14 12" />
          {/* Diagonals */}
          <line x1="0" y1="0" x2="1000" y2="1000" stroke="rgba(199,122,102,0.22)" strokeWidth="2" strokeDasharray="10 14" />
          <line x1="1000" y1="0" x2="0" y2="1000" stroke="rgba(199,122,102,0.22)" strokeWidth="2" strokeDasharray="10 14" />

          {/* Character template under-layer */}
          {effectiveMode === "stroke" && strokeData ? (
            <g transform={makeMeAHanziSvgTransform()}>
              {strokeData.strokes.map((d, idx) => {
                let fill = "rgba(125, 110, 92, 0.16)";
                if (idx < expectedStrokeIdx) {
                  fill = "rgba(22, 163, 74, 0.28)";
                } else if (idx === expectedStrokeIdx && settings.showStrokeGuide) {
                  fill = "rgba(217, 119, 6, 0.42)";
                }
                return <path key={idx} d={d} fill={fill} />;
              })}
            </g>
          ) : (
            <text
              x="500"
              y="530"
              textAnchor="middle"
              dominantBaseline="central"
              fill="rgba(110, 94, 76, 0.22)"
              fontSize="720"
              fontWeight="600"
              style={{ fontFamily: fontCSS, userSelect: "none" }}
            >
              {charItem.char}
            </text>
          )}

          {/* Active stroke start guide dot + direction line */}
          {effectiveMode === "stroke" &&
            settings.showStrokeGuide &&
            activeMedianPoints &&
            activeMedianPoints.length >= 2 && (
              <g>
                <polyline
                  points={activeMedianPoints.map((p) => `${p.x},${p.y}`).join(" ")}
                  fill="none"
                  stroke="rgba(217, 119, 6, 0.65)"
                  strokeWidth="7"
                  strokeDasharray="14 10"
                  strokeLinecap="round"
                  strokeLinejoin="round"
                />
                <circle
                  cx={activeMedianPoints[0].x}
                  cy={activeMedianPoints[0].y}
                  r="18"
                  fill="#16a34a"
                  stroke="#fff"
                  strokeWidth="5"
                />
              </g>
            )}
        </svg>

        <canvas
          ref={canvasRef}
          className="tianzige-ink-canvas"
          onPointerDown={handlePointerDown}
          onPointerMove={handlePointerMove}
          onPointerUp={() => void finishStroke()}
          onPointerCancel={() => void finishStroke()}
        />
      </div>

      {/* Live Feedback Toast */}
      <div className={`pad-feedback pad-feedback-${feedbackKind}`}>
        {loadingStroke
          ? "正在准备该字笔顺数据..."
          : feedback ||
            (effectiveMode === "stroke"
              ? "按绿色起点和高亮虚影逐笔描红，写完自动切下一字"
              : "沿浅色底字描红，写满即可自动过字")}
        {effectiveMode === "coverage" && settings.enableOutPenalty && outRatioPct > 0
          ? ` · 出界 ${outRatioPct}%`
          : ""}
      </div>

      {/* Action Buttons */}
      <div className="pad-actions-row">
        <button
          type="button"
          className="btn btn-ghost"
          onClick={handleUndo}
          disabled={busy || strokes.length === 0}
          title="快捷键 Z"
        >
          <Undo2 size={16} /> 撤回 (Z)
        </button>
        <button
          type="button"
          className="btn btn-ghost"
          onClick={handleClear}
          disabled={busy || strokes.length === 0}
          title="快捷键 C"
        >
          <Eraser size={16} /> 重写本字 (C)
        </button>
        <button
          type="button"
          className="btn btn-secondary"
          onClick={() => void onSkip()}
          disabled={busy}
        >
          <SkipForward size={16} /> 跳过此字
        </button>
        <button
          type="button"
          className="btn btn-primary"
          onClick={() => void handleManualPass()}
          disabled={busy}
          title="快捷键 Space"
        >
          {strokes.length > 0 ? <Check size={16} /> : <Redo2 size={16} />}
          直接过字 (空格)
        </button>
      </div>
    </div>
  );
};
