import React, { useState } from "react";
import { Plus, Save, Sparkles, Trash2, X } from "lucide-react";
import type { Rule } from "../types";

interface RulesModalProps {
  rules: Rule[];
  onClose: () => void;
  onSaveRules: (rules: Rule[]) => Promise<void>;
}

function makeBlankRule(): Rule {
  return {
    id: `rule-${Date.now()}-${Math.floor(Math.random() * 1000)}`,
    title: "新礼物规则",
    enabled: true,
    event: "gift",
    userFilter: { enabled: false },
    match: { giftName: "心动盲盒", minQuantity: 1 },
    action: { type: "add", value: 100, allowNegative: false },
  };
}

export const RulesModal: React.FC<RulesModalProps> = ({
  rules,
  onClose,
  onSaveRules,
}) => {
  const [draft, setDraft] = useState<Rule[]>(() =>
    rules.map((r) => ({
      ...r,
      userFilter: { ...r.userFilter },
      match: { ...r.match },
      action: { ...r.action },
    })),
  );
  const [saving, setSaving] = useState(false);
  const [errMsg, setErrMsg] = useState("");

  const updateRule = (idx: number, patch: Partial<Rule>) => {
    setDraft((prev) => prev.map((r, i) => (i === idx ? { ...r, ...patch } : r)));
  };

  const handleAddSample = () => {
    setDraft((prev) => [
      ...prev,
      {
        id: `sample-blindbox-${Date.now()}`,
        title: "心动盲盒 +100字",
        enabled: true,
        event: "gift",
        userFilter: { enabled: false },
        match: { giftName: "心动盲盒", minQuantity: 1 },
        action: { type: "add", value: 100, allowNegative: false },
      },
    ]);
  };

  const handleSave = async () => {
    setSaving(true);
    setErrMsg("");
    try {
      await onSaveRules(draft);
      onClose();
    } catch (err) {
      setErrMsg(err instanceof Error ? err.message : "保存规则失败");
    } finally {
      setSaving(false);
    }
  };

  return (
    <div className="modal-backdrop" onClick={onClose}>
      <div className="modal-card modal-wide" onClick={(e) => e.stopPropagation()}>
        <div className="modal-head">
          <div>
            <h3>礼物规则配置（与底座「事件规则」页同步互通）</h3>
            <p className="modal-sub">
              设置收到礼物、上舰或 SC 时为该观众采集多少字弹幕（送 N 个自动乘以 N）
            </p>
          </div>
          <button type="button" className="icon-btn" onClick={onClose}>
            <X size={18} />
          </button>
        </div>

        <div className="modal-body rules-modal-body">
          <div className="rules-toolbar">
            <button
              type="button"
              className="btn btn-sm btn-primary"
              onClick={() => setDraft((prev) => [...prev, makeBlankRule()])}
            >
              <Plus size={14} /> 新增规则
            </button>
            <button
              type="button"
              className="btn btn-sm btn-secondary"
              onClick={handleAddSample}
            >
              <Sparkles size={14} /> 添加示例（心动盲盒 +100字）
            </button>
          </div>

          {draft.length === 0 ? (
            <div className="empty-box">
              当前暂无规则。点击上方「添加示例」或前往底座插件详情页「事件规则」标签配置。
            </div>
          ) : (
            <div className="rules-edit-list">
              {draft.map((rule, idx) => (
                <div key={rule.id} className="rule-edit-row">
                  <div className="rule-row-top">
                    <label className="switch-inline">
                      <input
                        type="checkbox"
                        checked={rule.enabled}
                        onChange={(e) => updateRule(idx, { enabled: e.target.checked })}
                      />
                      <span>启用</span>
                    </label>
                    <input
                      type="text"
                      className="rule-title-input"
                      value={rule.title}
                      onChange={(e) => updateRule(idx, { title: e.target.value })}
                      placeholder="规则名称"
                    />
                    <select
                      value={rule.event}
                      onChange={(e) => {
                        const ev = e.target.value as Rule["event"];
                        const match: Rule["match"] =
                          ev === "gift"
                            ? { giftName: "小心心", minQuantity: 1 }
                            : ev === "guard"
                              ? { guardLevel: 3, minQuantity: 1 }
                              : ev === "superchat"
                                ? { minAmount: 30 }
                                : ev === "danmu"
                                  ? { text: "写字", textMode: "contains" }
                                  : { interactType: 2 };
                        updateRule(idx, { event: ev, match });
                      }}
                    >
                      <option value="gift">礼物 / 盲盒</option>
                      <option value="guard">大航海</option>
                      <option value="superchat">醒目留言 (SC)</option>
                      <option value="danmu">弹幕关键词</option>
                      <option value="interact">直播间互动</option>
                    </select>
                    <button
                      type="button"
                      className="icon-btn danger"
                      onClick={() =>
                        setDraft((prev) => prev.filter((_, i) => i !== idx))
                      }
                      title="删除规则"
                    >
                      <Trash2 size={15} />
                    </button>
                  </div>

                  <div className="rule-row-fields">
                    {rule.event === "gift" && (
                      <>
                        <label>
                          <span>礼物/盲盒名</span>
                          <input
                            type="text"
                            value={rule.match.giftName ?? ""}
                            onChange={(e) =>
                              updateRule(idx, {
                                match: { ...rule.match, giftName: e.target.value },
                              })
                            }
                            placeholder="如：心动盲盒"
                          />
                        </label>
                        <label>
                          <span>最低数量</span>
                          <input
                            type="number"
                            min={1}
                            value={rule.match.minQuantity ?? 1}
                            onChange={(e) =>
                              updateRule(idx, {
                                match: {
                                  ...rule.match,
                                  minQuantity: Math.max(1, Number(e.target.value) || 1),
                                },
                              })
                            }
                          />
                        </label>
                      </>
                    )}

                    {rule.event === "guard" && (
                      <>
                        <label>
                          <span>舰长等级</span>
                          <select
                            value={rule.match.guardLevel ?? 3}
                            onChange={(e) =>
                              updateRule(idx, {
                                match: { ...rule.match, guardLevel: Number(e.target.value) },
                              })
                            }
                          >
                            <option value={3}>舰长</option>
                            <option value={2}>提督</option>
                            <option value={1}>总督</option>
                          </select>
                        </label>
                        <label>
                          <span>最低数量</span>
                          <input
                            type="number"
                            min={1}
                            value={rule.match.minQuantity ?? 1}
                            onChange={(e) =>
                              updateRule(idx, {
                                match: {
                                  ...rule.match,
                                  minQuantity: Math.max(1, Number(e.target.value) || 1),
                                },
                              })
                            }
                          />
                        </label>
                      </>
                    )}

                    {rule.event === "superchat" && (
                      <label>
                        <span>最低金额 (元)</span>
                        <input
                          type="number"
                          min={0}
                          value={rule.match.minAmount ?? 30}
                          onChange={(e) =>
                            updateRule(idx, {
                              match: {
                                ...rule.match,
                                minAmount: Math.max(0, Number(e.target.value) || 0),
                              },
                            })
                          }
                        />
                      </label>
                    )}

                    {rule.event === "danmu" && (
                      <>
                        <label>
                          <span>匹配内容</span>
                          <input
                            type="text"
                            value={rule.match.text ?? ""}
                            onChange={(e) =>
                              updateRule(idx, {
                                match: { ...rule.match, text: e.target.value },
                              })
                            }
                          />
                        </label>
                        <label>
                          <span>方式</span>
                          <select
                            value={rule.match.textMode ?? "contains"}
                            onChange={(e) =>
                              updateRule(idx, {
                                match: {
                                  ...rule.match,
                                  textMode: e.target.value as "contains" | "exact",
                                },
                              })
                            }
                          >
                            <option value="contains">包含</option>
                            <option value="exact">完全相等</option>
                          </select>
                        </label>
                      </>
                    )}

                    {rule.event === "interact" && (
                      <label>
                        <span>互动类型</span>
                        <select
                          value={rule.match.interactType ?? 2}
                          onChange={(e) =>
                            updateRule(idx, {
                              match: { ...rule.match, interactType: Number(e.target.value) },
                            })
                          }
                        >
                          <option value={1}>入场</option>
                          <option value={2}>关注</option>
                          <option value={3}>分享</option>
                          <option value={6}>点赞</option>
                        </select>
                      </label>
                    )}

                    <label>
                      <span>规则效果</span>
                      <select
                        value={rule.action.type}
                        onChange={(e) =>
                          updateRule(idx, {
                            action: {
                              ...rule.action,
                              type: e.target.value as Rule["action"]["type"],
                            },
                          })
                        }
                      >
                        <option value="add">增加采集字数 (×数量/金额)</option>
                        <option value="subtract">减少未采字数</option>
                        <option value="set">设为固定采集字数</option>
                        <option value="reset">清零未采额度</option>
                      </select>
                    </label>

                    {rule.action.type !== "reset" && (
                      <label>
                        <span>{rule.action.type === "set" ? "固定字数" : "单份字数"}</span>
                        <input
                          type="number"
                          min={1}
                          value={rule.action.value ?? 1}
                          onChange={(e) =>
                            updateRule(idx, {
                              action: {
                                ...rule.action,
                                value: Math.max(1, Number(e.target.value) || 1),
                              },
                            })
                          }
                        />
                      </label>
                    )}
                  </div>
                </div>
              ))}
            </div>
          )}

          {errMsg && <div className="form-error">{errMsg}</div>}
        </div>

        <div className="modal-foot">
          <button type="button" className="btn btn-ghost" onClick={onClose}>
            取消
          </button>
          <button
            type="button"
            className="btn btn-primary"
            onClick={() => void handleSave()}
            disabled={saving}
          >
            <Save size={15} /> {saving ? "保存中..." : "保存规则"}
          </button>
        </div>
      </div>
    </div>
  );
};
