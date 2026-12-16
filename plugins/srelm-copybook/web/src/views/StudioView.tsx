import React, { useMemo, useState } from "react";
import {
  Check,
  Copy,
  History,
  Monitor,
  Pin,
  PinOff,
  ScrollText,
  Settings,
  Smartphone,
  Square,
  X,
} from "lucide-react";
import {
  addManualCardAPI,
  buildObsUrl,
  completeCharAPI,
  deleteCardAPI,
  getDesktopBridge,
  getObsPresetMeta,
  resolveFontFamilyCSS,
  saveRulesAPI,
  sealCardAPI,
  selectCardAPI,
  skipCharAPI,
  updateSettingsAPI,
} from "../api";
import { CopybookPreview } from "../components/CopybookPreview";
import { HistoryModal } from "../components/HistoryModal";
import { QueueSidebar } from "../components/QueueSidebar";
import { RulesModal } from "../components/RulesModal";
import { SettingsDrawer } from "../components/SettingsDrawer";
import { WritingPad } from "../components/WritingPad";
import type {
  InkStroke,
  LiveStrokePayload,
  RuntimeSnapshot,
} from "../types";

interface StudioViewProps {
  snapshot: RuntimeSnapshot;
  wsConnected: boolean;
  onSnapshotUpdate: (snap: RuntimeSnapshot) => void;
  onRefreshState: () => Promise<void>;
  onSendLiveStroke: (payload: LiveStrokePayload) => void;
}

export const StudioView: React.FC<StudioViewProps> = ({
  snapshot,
  wsConnected,
  onSnapshotUpdate,
  onRefreshState,
  onSendLiveStroke,
}) => {
  const [showRules, setShowRules] = useState(false);
  const [showHistory, setShowHistory] = useState(false);
  const [showSettings, setShowSettings] = useState(false);
  const [showObsModal, setShowObsModal] = useState(false);
  const [copiedKey, setCopiedKey] = useState<string>("");

  const fontCSS = useMemo(
    () =>
      resolveFontFamilyCSS(
        snapshot.settings.fontFamily,
        Boolean(snapshot.customFont),
      ),
    [snapshot.settings.fontFamily, snapshot.customFont],
  );

  const activeCard = useMemo(
    () => snapshot.queue.find((c) => c.id === snapshot.activeCardId) ?? null,
    [snapshot.queue, snapshot.activeCardId],
  );

  const activeChar = useMemo(() => {
    if (!activeCard) return null;
    const idx = snapshot.activeCharIndex;
    if (idx < 0 || idx >= activeCard.chars.length) return null;
    const ch = activeCard.chars[idx];
    return ch.writable && ch.status === "pending" ? ch : null;
  }, [activeCard, snapshot.activeCharIndex]);

  const obsPreset = useMemo(
    () =>
      getObsPresetMeta(
        snapshot.settings.obsLayout ?? "full",
        snapshot.settings.obsOrientation ?? "landscape",
      ),
    [snapshot.settings.obsLayout, snapshot.settings.obsOrientation],
  );

  const handleToggleTopmost = async () => {
    const next = !snapshot.settings.alwaysOnTop;
    const bridge = getDesktopBridge();
    if (bridge?.SetAlwaysOnTop) {
      await bridge.SetAlwaysOnTop(next);
    }
    const snap = await updateSettingsAPI({
      ...snapshot.settings,
      alwaysOnTop: next,
    });
    onSnapshotUpdate(snap);
  };

  const copyText = async (key: string, text: string) => {
    try {
      await navigator.clipboard.writeText(text);
      setCopiedKey(key);
      setTimeout(() => setCopiedKey(""), 1800);
    } catch {
      // ignore
    }
  };

  const obsPresets = useMemo(
    () => [
      {
        key: "landscape",
        icon: <Monitor size={16} />,
        layout: "full" as const,
        orientation: "landscape" as const,
        title: "横屏完整版",
        size: "840 × 380",
        desc: "左侧写大字、右侧展示整段已写墨迹，适合 16:9 横屏直播间",
        url: buildObsUrl(snapshot.browserSourceUrl, {
          layout: "full",
          orientation: "landscape",
          theme: snapshot.settings.obsTheme,
        }),
      },
      {
        key: "portrait",
        icon: <Smartphone size={16} />,
        layout: "full" as const,
        orientation: "portrait" as const,
        title: "竖屏完整版",
        size: "400 × 680",
        desc: "上方写大字、下方展示整段字帖，适合手机竖屏开播或侧边挂件",
        url: buildObsUrl(snapshot.browserSourceUrl, {
          layout: "full",
          orientation: "portrait",
          theme: snapshot.settings.obsTheme,
        }),
      },
      {
        key: "compact",
        icon: <Square size={16} />,
        layout: "compact" as const,
        orientation: snapshot.settings.obsOrientation ?? "landscape",
        title: "紧凑单格版",
        size: "340 × 380",
        desc: "仅显示当前正在写的田字格和老板名称，最省直播画面空间",
        url: buildObsUrl(snapshot.browserSourceUrl, {
          layout: "compact",
          theme: snapshot.settings.obsTheme,
        }),
      },
    ],
    [snapshot.browserSourceUrl, snapshot.settings.obsTheme, snapshot.settings.obsOrientation],
  );

  return (
    <div className="studio-shell">
      <header className="studio-topbar">
        <div className="topbar-left">
          <div className="brand-mark">帖</div>
          <div>
            <div className="brand-title-row">
              <h1>鼠标写字帖</h1>
              <span
                className={`ws-pill ${wsConnected ? "online" : "offline"}`}
                title={wsConnected ? "与 OBS 实时同步中" : "正在重连实时通道"}
              >
                {wsConnected ? "实时同步" : "重连中"}
              </span>
              <span className="mode-lock-badge">按笔顺描红</span>
            </div>
            <div className="brand-sub">
              累计已写 {snapshot.totalCompletedChars} 字 · OBS 已连 {snapshot.clients} 路 · 推荐 {obsPreset.label} ({obsPreset.width}×{obsPreset.height})
            </div>
          </div>
        </div>

        <div className="topbar-actions">
          <button
            type="button"
            className="btn btn-sm btn-ghost"
            onClick={() => setShowRules(true)}
          >
            <ScrollText size={15} /> 礼物规则 ({snapshot.rules.length})
          </button>
          <button
            type="button"
            className="btn btn-sm btn-ghost"
            onClick={() => setShowHistory(true)}
          >
            <History size={15} /> 历史墨宝 ({snapshot.history.length})
          </button>
          <button
            type="button"
            className="btn btn-sm btn-secondary"
            onClick={() => setShowObsModal(true)}
          >
            <Copy size={15} /> OBS 链接
          </button>
          {snapshot.isDesktop && (
            <button
              type="button"
              className={`btn btn-sm ${snapshot.settings.alwaysOnTop ? "btn-primary" : "btn-ghost"}`}
              onClick={() => void handleToggleTopmost()}
              title="切换窗口是否保持在最前方"
            >
              {snapshot.settings.alwaysOnTop ? <Pin size={15} /> : <PinOff size={15} />}
              {snapshot.settings.alwaysOnTop ? "已置顶" : "置顶"}
            </button>
          )}
          <button
            type="button"
            className="btn btn-sm btn-ghost"
            onClick={() => setShowSettings(true)}
          >
            <Settings size={15} /> 设置
          </button>
        </div>
      </header>

      <div className="studio-main">
        <QueueSidebar
          queue={snapshot.queue}
          activeCardId={snapshot.activeCardId}
          onSelectCard={async (cardId) => {
            onSnapshotUpdate(await selectCardAPI(cardId, -1));
          }}
          onSealCard={async (cardId) => {
            onSnapshotUpdate(await sealCardAPI(cardId));
          }}
          onDeleteCard={async (cardId) => {
            onSnapshotUpdate(await deleteCardAPI(cardId));
          }}
          onAddManual={async (uname, text) => {
            onSnapshotUpdate(await addManualCardAPI(uname, text));
          }}
        />

        <main className="studio-workspace">
          <CopybookPreview
            card={activeCard}
            activeCharIndex={snapshot.activeCharIndex}
            fontCSS={fontCSS}
            inkColor={snapshot.settings.inkColor}
            onSelectChar={async (charIdx) => {
              if (!activeCard) return;
              onSnapshotUpdate(await selectCardAPI(activeCard.id, charIdx));
            }}
          />

          <div className="pad-stage-container">
            <WritingPad
              cardId={activeCard?.id ?? ""}
              charIndex={snapshot.activeCharIndex}
              charItem={activeChar}
              settings={snapshot.settings}
              fontCSS={fontCSS}
              shortcutsDisabled={showRules || showHistory || showSettings || showObsModal}
              onComplete={async (strokes: InkStroke[]) => {
                if (!activeCard) return;
                const snap = await completeCharAPI(
                  activeCard.id,
                  snapshot.activeCharIndex,
                  strokes,
                );
                onSnapshotUpdate(snap);
              }}
              onSkip={async () => {
                if (!activeCard) return;
                const snap = await skipCharAPI(
                  activeCard.id,
                  snapshot.activeCharIndex,
                );
                onSnapshotUpdate(snap);
              }}
              onLiveStroke={onSendLiveStroke}
            />
          </div>
        </main>
      </div>

      {showObsModal && (
        <div className="modal-backdrop" onClick={() => setShowObsModal(false)}>
          <div className="modal-card obs-modal-card" onClick={(e) => e.stopPropagation()}>
            <div className="modal-head">
              <div>
                <h3>OBS 浏览器源链接与推荐分辨率</h3>
                <p className="modal-sub">
                  在 OBS 中添加「浏览器」来源，粘贴下方任一链接，并按推荐宽高填写分辨率即可获得最佳清晰度
                </p>
              </div>
              <button
                type="button"
                className="icon-btn"
                onClick={() => setShowObsModal(false)}
              >
                <X size={18} />
              </button>
            </div>

            <div className="modal-body obs-presets-body">
              <div className="obs-default-note">
                <span>默认地址（跟随「设置」中的横/竖屏与风格）：</span>
                <div className="obs-url-box">
                  <code>{snapshot.browserSourceUrl}</code>
                  <button
                    type="button"
                    className="btn btn-sm btn-primary"
                    onClick={() => void copyText("default", snapshot.browserSourceUrl)}
                  >
                    {copiedKey === "default" ? <Check size={14} /> : <Copy size={14} />}
                    {copiedKey === "default" ? "已复制" : "复制默认链接"}
                  </button>
                </div>
              </div>

              <div className="obs-presets-grid">
                {obsPresets.map((p) => (
                  <div key={p.key} className="obs-preset-card">
                    <div className="obs-preset-head">
                      <span className="obs-preset-title">
                        {p.icon} {p.title}
                      </span>
                      <span className="obs-res-badge">推荐 {p.size}</span>
                    </div>
                    <p className="obs-preset-desc">{p.desc}</p>
                    <div className="obs-url-box">
                      <code>{p.url}</code>
                      <button
                        type="button"
                        className="btn btn-sm btn-secondary"
                        onClick={() => void copyText(p.key, p.url)}
                      >
                        {copiedKey === p.key ? <Check size={14} /> : <Copy size={14} />}
                        {copiedKey === p.key ? "已复制" : "复制"}
                      </button>
                    </div>
                  </div>
                ))}
              </div>
            </div>
          </div>
        </div>
      )}

      {showRules && (
        <RulesModal
          rules={snapshot.rules}
          onClose={() => setShowRules(false)}
          onSaveRules={async (rules) => {
            const snap = await saveRulesAPI(rules);
            onSnapshotUpdate(snap);
          }}
        />
      )}

      {showHistory && (
        <HistoryModal
          history={snapshot.history}
          fontCSS={fontCSS}
          inkColor={snapshot.settings.inkColor}
          onClose={() => setShowHistory(false)}
        />
      )}

      {showSettings && (
        <SettingsDrawer
          settings={snapshot.settings}
          customFont={snapshot.customFont}
          browserSourceUrl={snapshot.browserSourceUrl}
          isDesktop={snapshot.isDesktop}
          onClose={() => setShowSettings(false)}
          onUpdateSettings={async (next) => {
            onSnapshotUpdate(await updateSettingsAPI(next));
          }}
          onRefreshState={onRefreshState}
        />
      )}
    </div>
  );
};
