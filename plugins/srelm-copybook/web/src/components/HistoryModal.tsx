import React, { useEffect, useRef, useState } from "react";
import { Download, X } from "lucide-react";
import { savePNGWithNativeFallback } from "../api";
import { renderInkStrokes } from "../handwriting/brush";
import {
  buildExportFileName,
  exportWorkToPNGDataURL,
} from "../handwriting/exportPng";
import type { CopybookChar, HistoryWork } from "../types";

interface HistoryModalProps {
  history: HistoryWork[];
  fontCSS: string;
  inkColor: string;
  onClose: () => void;
}

const HistoryCharTile: React.FC<{
  item: CopybookChar;
  fontCSS: string;
  inkColor: string;
}> = ({ item, fontCSS, inkColor }) => {
  const canvasRef = useRef<HTMLCanvasElement | null>(null);
  const size = 56;

  useEffect(() => {
    const c = canvasRef.current;
    if (!c || !item.writable) return;
    const dpr = window.devicePixelRatio || 1;
    c.width = size * dpr;
    c.height = size * dpr;
    const ctx = c.getContext("2d");
    if (!ctx) return;
    ctx.setTransform(dpr, 0, 0, dpr, 0, 0);
    ctx.clearRect(0, 0, size, size);
    if (item.inkStrokes && item.inkStrokes.length > 0) {
      renderInkStrokes(ctx, item.inkStrokes, size, inkColor);
    }
  }, [item.inkStrokes, item.writable, inkColor]);

  if (!item.writable) {
    return <span className="hist-punct">{item.char}</span>;
  }
  return (
    <div className={`hist-char-tile status-${item.status}`}>
      <span className="hist-char-tpl" style={{ fontFamily: fontCSS }}>
        {item.char}
      </span>
      <canvas ref={canvasRef} className="hist-char-ink" />
    </div>
  );
};

export const HistoryModal: React.FC<HistoryModalProps> = ({
  history,
  fontCSS,
  inkColor,
  onClose,
}) => {
  const [selectedId, setSelectedId] = useState<string>(history[0]?.id ?? "");
  const [exportNote, setExportNote] = useState("");

  const activeWork = history.find((h) => h.id === selectedId) ?? history[0] ?? null;

  const handleExport = async (work: HistoryWork) => {
    setExportNote("生成高清宣纸作品长图中...");
    try {
      const dataUrl = exportWorkToPNGDataURL(work, fontCSS);
      const saved = await savePNGWithNativeFallback(buildExportFileName(work), dataUrl);
      if (saved) {
        setExportNote(`已保存：${saved}`);
      } else {
        setExportNote("已取消保存");
      }
    } catch (err) {
      setExportNote(err instanceof Error ? err.message : "导出失败");
    }
  };

  return (
    <div className="modal-backdrop" onClick={onClose}>
      <div className="modal-card modal-wide" onClick={(e) => e.stopPropagation()}>
        <div className="modal-head">
          <div>
            <h3>历史墨宝作品（共 {history.length} 份）</h3>
            <p className="modal-sub">写完并采满的字帖会自动保存在这里，支持随时回看与导出高清宣纸长图 PNG</p>
          </div>
          <button type="button" className="icon-btn" onClick={onClose}>
            <X size={18} />
          </button>
        </div>

        <div className="modal-body history-modal-body">
          {history.length === 0 ? (
            <div className="empty-box">暂无已完成字帖作品，写完一张封单字帖后会自动归档于此。</div>
          ) : (
            <div className="history-split">
              <div className="history-list">
                {history.map((h) => (
                  <button
                    key={h.id}
                    type="button"
                    className={`history-item-btn ${activeWork?.id === h.id ? "active" : ""}`}
                    onClick={() => {
                      setSelectedId(h.id);
                      setExportNote("");
                    }}
                  >
                    <div className="hi-title">@{h.uname}</div>
                    <div className="hi-meta">
                      {h.sourceLabel} · 完成 {h.doneCount}/{h.targetCount}字
                    </div>
                    <div className="hi-time">
                      {new Date(h.completedAt).toLocaleString("zh-CN")}
                    </div>
                  </button>
                ))}
              </div>

              {activeWork && (
                <div className="history-detail">
                  <div className="hd-head">
                    <div>
                      <strong>@{activeWork.uname} 的字帖墨宝</strong>
                      <span>
                        {activeWork.sourceLabel} · 完成 {activeWork.doneCount} 字
                        {activeWork.skippedCount > 0 ? ` · 跳过 ${activeWork.skippedCount} 字` : ""}
                      </span>
                    </div>
                    <button
                      type="button"
                      className="btn btn-primary"
                      onClick={() => void handleExport(activeWork)}
                    >
                      <Download size={15} /> 导出高清长图 PNG
                    </button>
                  </div>
                  {exportNote && <div className="export-toast">{exportNote}</div>}

                  <div className="history-chars-grid">
                    {activeWork.chars.map((c) => (
                      <HistoryCharTile
                        key={c.id}
                        item={c}
                        fontCSS={fontCSS}
                        inkColor={inkColor}
                      />
                    ))}
                  </div>
                </div>
              )}
            </div>
          )}
        </div>
      </div>
    </div>
  );
};
