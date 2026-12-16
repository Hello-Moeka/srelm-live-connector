import React, { useEffect, useRef } from "react";
import { CheckCircle2, Radio, SkipForward } from "lucide-react";
import { renderInkStrokes } from "../handwriting/brush";
import type { CopybookCard, CopybookChar } from "../types";

interface MiniInkCellProps {
  item: CopybookChar;
  index: number;
  isActive: boolean;
  fontCSS: string;
  inkColor: string;
  onSelect: (idx: number) => void;
}

const MiniInkCell: React.FC<MiniInkCellProps> = ({
  item,
  index,
  isActive,
  fontCSS,
  inkColor,
  onSelect,
}) => {
  const canvasRef = useRef<HTMLCanvasElement | null>(null);
  const size = 44;

  useEffect(() => {
    const canvas = canvasRef.current;
    if (!canvas || !item.writable) return;
    const dpr = window.devicePixelRatio || 1;
    canvas.width = size * dpr;
    canvas.height = size * dpr;
    const ctx = canvas.getContext("2d");
    if (!ctx) return;
    ctx.setTransform(dpr, 0, 0, dpr, 0, 0);
    ctx.clearRect(0, 0, size, size);
    if (item.inkStrokes && item.inkStrokes.length > 0) {
      renderInkStrokes(ctx, item.inkStrokes, size, inkColor);
    }
  }, [item.inkStrokes, item.writable, inkColor]);

  if (!item.writable) {
    return (
      <span className="preview-punct-cell" title="标点（展示用，不计字数）">
        {item.char}
      </span>
    );
  }

  const clickable = item.status === "pending";
  return (
    <button
      type="button"
      className={`preview-char-cell status-${item.status} ${isActive ? "is-active" : ""}`}
      disabled={!clickable}
      onClick={() => clickable && onSelect(index)}
      title={
        item.status === "done"
          ? `已完成：${item.char}`
          : item.status === "skipped"
            ? `已跳过：${item.char}`
            : `点击跳写：${item.char}`
      }
    >
      <span className="preview-char-tpl" style={{ fontFamily: fontCSS }}>
        {item.char}
      </span>
      <canvas ref={canvasRef} className="preview-char-ink" />
      {item.status === "skipped" && <span className="preview-skip-tag">略</span>}
    </button>
  );
};

interface CopybookPreviewProps {
  card: CopybookCard | null;
  activeCharIndex: number;
  fontCSS: string;
  inkColor: string;
  onSelectChar: (charIndex: number) => void;
}

export const CopybookPreview: React.FC<CopybookPreviewProps> = ({
  card,
  activeCharIndex,
  fontCSS,
  inkColor,
  onSelectChar,
}) => {
  if (!card) {
    return (
      <div className="copybook-preview-bar empty">
        <span>字帖全文预览区：等待粉丝送礼并发送弹幕后在此展开</span>
      </div>
    );
  }

  const writableTotal = card.chars.filter((c) => c.writable).length;
  const doneCount = card.chars.filter((c) => c.status === "done").length;
  const skippedCount = card.chars.filter((c) => c.status === "skipped").length;

  return (
    <div className="copybook-preview-bar">
      <div className="preview-header">
        <div className="preview-owner">
          {card.proxyFace ? (
            <img className="owner-avatar" src={card.proxyFace} alt={card.uname} />
          ) : (
            <div className="owner-avatar-fallback">{card.uname.slice(0, 1)}</div>
          )}
          <div>
            <div className="owner-name-row">
              <strong>@{card.uname}</strong>
              <span className="source-pill">{card.sourceLabel}</span>
              {card.collecting ? (
                <span className="collecting-badge">
                  <Radio size={12} /> 收集弹幕中 ({card.collectedCount}/{card.targetCount} 字)
                </span>
              ) : (
                <span className="sealed-badge">
                  <CheckCircle2 size={12} /> 已采满 ({card.collectedCount}/{card.targetCount} 字)
                </span>
              )}
            </div>
            <div className="owner-sub-stats">
              书写进度：已写 {doneCount} 字
              {skippedCount > 0 ? ` · 已跳过 ${skippedCount} 字` : ""} · 共 {writableTotal} 个待写格
            </div>
          </div>
        </div>
        <div className="preview-tip">
          <SkipForward size={13} /> 点任意未写格可跳到该字
        </div>
      </div>

      <div className="preview-cells-flow">
        {card.chars.map((item, idx) => (
          <MiniInkCell
            key={item.id}
            item={item}
            index={idx}
            isActive={idx === activeCharIndex}
            fontCSS={fontCSS}
            inkColor={inkColor}
            onSelect={onSelectChar}
          />
        ))}
      </div>
    </div>
  );
};
