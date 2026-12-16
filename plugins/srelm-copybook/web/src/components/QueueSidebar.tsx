import React, { useState } from "react";
import {
  Check,
  Clock,
  Lock,
  Plus,
  Trash2,
  X,
} from "lucide-react";
import type { CopybookCard } from "../types";

interface QueueSidebarProps {
  queue: CopybookCard[];
  activeCardId: string;
  onSelectCard: (cardId: string) => Promise<void>;
  onSealCard: (cardId: string) => Promise<void>;
  onDeleteCard: (cardId: string) => Promise<void>;
  onAddManual: (uname: string, text: string) => Promise<void>;
}

export const QueueSidebar: React.FC<QueueSidebarProps> = ({
  queue,
  activeCardId,
  onSelectCard,
  onSealCard,
  onDeleteCard,
  onAddManual,
}) => {
  const [showManual, setShowManual] = useState(false);
  const [manualName, setManualName] = useState("主播练习");
  const [manualText, setManualText] = useState("");
  const [manualErr, setManualErr] = useState("");
  const [submitting, setSubmitting] = useState(false);
  const [confirmDeleteId, setConfirmDeleteId] = useState<string>("");

  const handleManualSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!manualText.trim()) {
      setManualErr("请输入需要写字的文本");
      return;
    }
    setSubmitting(true);
    setManualErr("");
    try {
      await onAddManual(manualName.trim() || "主播练习", manualText.trim());
      setManualText("");
      setShowManual(false);
    } catch (err) {
      setManualErr(err instanceof Error ? err.message : "添加失败");
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <aside className="queue-sidebar">
      <div className="sidebar-header">
        <div>
          <h3>排队字帖</h3>
          <span className="sidebar-count">{queue.length} 位观众等待中</span>
        </div>
        <button
          type="button"
          className="btn btn-sm btn-primary"
          onClick={() => setShowManual((v) => !v)}
        >
          {showManual ? <X size={14} /> : <Plus size={14} />}
          {showManual ? "收起" : "自建字帖"}
        </button>
      </div>

      {showManual && (
        <form className="manual-card-form" onSubmit={handleManualSubmit}>
          <label>
            <span>写给谁（落款名）</span>
            <input
              type="text"
              value={manualName}
              onChange={(e) => setManualName(e.target.value)}
              placeholder="主播练习"
              maxLength={32}
            />
          </label>
          <label>
            <span>字帖内容（自动过滤表情与生僻字）</span>
            <textarea
              rows={3}
              value={manualText}
              onChange={(e) => setManualText(e.target.value)}
              placeholder="输入想写的文字，如：心想事成，万事胜意！"
            />
          </label>
          {manualErr && <div className="form-error">{manualErr}</div>}
          <button type="submit" className="btn btn-sm btn-primary" disabled={submitting}>
            <Check size={14} /> {submitting ? "加入中..." : "立即加入书写"}
          </button>
        </form>
      )}

      <div className="queue-list">
        {queue.length === 0 ? (
          <div className="queue-empty">
            <p>暂无排队字帖</p>
            <small>观众送出规则匹配的礼物后，会自动建卡并采集其后续弹幕</small>
          </div>
        ) : (
          queue.map((card) => {
            const isActive = card.id === activeCardId;
            const pendingCount = card.chars.filter(
              (c) => c.writable && c.status === "pending",
            ).length;
            const doneCount = card.chars.filter((c) => c.status === "done").length;
            const waitingForFirstDanmu = card.collecting && card.collectedCount === 0;

            return (
              <div
                key={card.id}
                className={`queue-card ${isActive ? "is-active" : ""} ${waitingForFirstDanmu ? "is-waiting" : ""}`}
                onClick={() => {
                  if (pendingCount > 0 && !isActive) {
                    void onSelectCard(card.id);
                  }
                }}
              >
                <div className="qc-top">
                  <div className="qc-user">
                    {card.proxyFace ? (
                      <img className="qc-avatar" src={card.proxyFace} alt={card.uname} />
                    ) : (
                      <div className="qc-avatar-fallback">{card.uname.slice(0, 1)}</div>
                    )}
                    <div className="qc-user-info">
                      <div className="qc-uname" title={card.uname}>
                        {card.uname}
                      </div>
                      <div className="qc-source" title={card.sourceLabel}>
                        {card.sourceLabel}
                      </div>
                    </div>
                  </div>
                  <div className="qc-ops" onClick={(e) => e.stopPropagation()}>
                    {card.collecting && (
                      <button
                        type="button"
                        className="icon-btn"
                        title="停止继续采集弹幕（只写当前已采到的字）"
                        onClick={() => void onSealCard(card.id)}
                      >
                        <Lock size={13} />
                      </button>
                    )}
                    {confirmDeleteId === card.id ? (
                      <button
                        type="button"
                        className="btn-confirm-del"
                        onClick={() => {
                          setConfirmDeleteId("");
                          void onDeleteCard(card.id);
                        }}
                      >
                        确认删
                      </button>
                    ) : (
                      <button
                        type="button"
                        className="icon-btn danger"
                        title="移出排队队列"
                        onClick={() => {
                          setConfirmDeleteId(card.id);
                          setTimeout(() => {
                            setConfirmDeleteId((cur) => (cur === card.id ? "" : cur));
                          }, 3000);
                        }}
                      >
                        <Trash2 size={13} />
                      </button>
                    )}
                  </div>
                </div>

                <div className="qc-progress-row">
                  <span>
                    已采 {card.collectedCount}/{card.targetCount} 字
                  </span>
                  <span>
                    已写 {doneCount}/{card.chars.filter((c) => c.writable).length} 字
                  </span>
                </div>

                {waitingForFirstDanmu ? (
                  <div className="qc-wait-pill">
                    <Clock size={12} /> 等待发送弹幕（不阻塞后面观众）
                  </div>
                ) : card.collecting ? (
                  <div className="qc-collecting-pill">正在收集弹幕 · 边收边写</div>
                ) : null}
              </div>
            );
          })
        )}
      </div>
    </aside>
  );
};
