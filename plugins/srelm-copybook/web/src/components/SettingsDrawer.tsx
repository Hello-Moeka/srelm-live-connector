import React, { useEffect, useMemo, useState } from "react";
import { Check, Copy, Trash2, Upload, X } from "lucide-react";
import {
  buildObsUrl,
  deleteCustomFont,
  fetchSystemFonts,
  getObsPresetMeta,
  uploadCustomFont,
} from "../api";
import type { CopybookSettings, CustomFontMeta } from "../types";

interface SettingsDrawerProps {
  settings: CopybookSettings;
  customFont?: CustomFontMeta;
  browserSourceUrl: string;
  isDesktop: boolean;
  onClose: () => void;
  onUpdateSettings: (next: CopybookSettings) => Promise<void>;
  onRefreshState: () => Promise<void>;
}

const INK_PRESETS = [
  { label: "松烟墨", color: "#1b1917" },
  { label: "朱砂红", color: "#b83227" },
  { label: "石青蓝", color: "#1d4ed8" },
  { label: "松花绿", color: "#15803d" },
  { label: "紫金墨", color: "#6d28d9" },
];

export const SettingsDrawer: React.FC<SettingsDrawerProps> = ({
  settings,
  customFont,
  browserSourceUrl,
  isDesktop,
  onClose,
  onUpdateSettings,
  onRefreshState,
}) => {
  const [sysFonts, setSysFonts] = useState<string[]>([
    "KaiTi",
    "FangSong",
    "SimSun",
    "SimHei",
    "Microsoft YaHei",
  ]);
  const [copiedKey, setCopiedKey] = useState<string>("");
  const [fontMsg, setFontMsg] = useState("");

  useEffect(() => {
    fetchSystemFonts().then((list) => {
      if (list.length > 0) setSysFonts(list);
    });
  }, []);

  const patch = (p: Partial<CopybookSettings>) => {
    void onUpdateSettings({ ...settings, ...p });
  };

  const presetMeta = useMemo(
    () =>
      getObsPresetMeta(
        settings.obsLayout ?? "full",
        settings.obsOrientation ?? "landscape",
      ),
    [settings.obsLayout, settings.obsOrientation],
  );

  const landscapeUrl = useMemo(
    () =>
      buildObsUrl(browserSourceUrl, {
        layout: "full",
        orientation: "landscape",
        theme: settings.obsTheme,
      }),
    [browserSourceUrl, settings.obsTheme],
  );

  const portraitUrl = useMemo(
    () =>
      buildObsUrl(browserSourceUrl, {
        layout: "full",
        orientation: "portrait",
        theme: settings.obsTheme,
      }),
    [browserSourceUrl, settings.obsTheme],
  );

  const handleUploadFont = async (e: React.ChangeEvent<HTMLInputElement>) => {
    const file = e.target.files?.[0];
    if (!file) return;
    setFontMsg("正在上传字体...");
    try {
      await uploadCustomFont(file);
      await onUpdateSettings({ ...settings, fontFamily: "__custom__" });
      await onRefreshState();
      setFontMsg(`已启用自定义字体：${file.name}`);
    } catch (err) {
      setFontMsg(err instanceof Error ? err.message : "上传失败");
    }
  };

  const handleCopy = async (key: string, text: string) => {
    try {
      await navigator.clipboard.writeText(text);
      setCopiedKey(key);
      setTimeout(() => setCopiedKey(""), 1800);
    } catch {
      // ignore
    }
  };

  return (
    <div className="drawer-backdrop" onClick={onClose}>
      <div className="settings-drawer" onClick={(e) => e.stopPropagation()}>
        <div className="drawer-head">
          <h3>写字帖设置</h3>
          <button type="button" className="icon-btn" onClick={onClose}>
            <X size={18} />
          </button>
        </div>

        <div className="drawer-body">
          <section className="setting-section">
            <h4>笔顺引导与判定</h4>
            <p className="setting-hint">
              当前固定采用「按笔顺描红」：汉字严格按正确笔顺逐笔描红；英文字母和数字会自动切换为描红轮廓。
            </p>
            <label className="switch-row">
              <input
                type="checkbox"
                checked={settings.showStrokeGuide}
                onChange={(e) => patch({ showStrokeGuide: e.target.checked })}
              />
              <span>显示下一笔高亮虚影与绿点起笔引导</span>
            </label>
          </section>

          <section className="setting-section">
            <h4>弹幕字符与生僻字过滤</h4>
            <label className="range-label">
              <span>汉字最大笔画数限制：{settings.maxStrokes} 画（10~30）</span>
              <input
                type="range"
                min={10}
                max={30}
                step={1}
                value={settings.maxStrokes}
                onChange={(e) => patch({ maxStrokes: Number(e.target.value) })}
              />
            </label>
            <p className="setting-hint">
              超过 {settings.maxStrokes} 画的复杂生僻字会被自动过滤（不计入粉丝字数）；标点只用来美化排版，无需手写。
            </p>
          </section>

          <section className="setting-section">
            <h4>画笔笔锋与字帖字体</h4>
            <label className="range-label">
              <span>毛笔基准粗细：{Math.round(settings.brushWidth)}</span>
              <input
                type="range"
                min={16}
                max={54}
                step={1}
                value={settings.brushWidth}
                onChange={(e) => patch({ brushWidth: Number(e.target.value) })}
              />
            </label>

            <div className="ink-presets">
              <span>墨水色彩：</span>
              {INK_PRESETS.map((p) => (
                <button
                  key={p.color}
                  type="button"
                  className={`ink-dot ${settings.inkColor === p.color ? "active" : ""}`}
                  style={{ background: p.color }}
                  title={p.label}
                  onClick={() => patch({ inkColor: p.color })}
                />
              ))}
            </div>

            <label className="select-label">
              <span>英文/数字及预览字体：</span>
              <select
                value={settings.fontFamily}
                onChange={(e) => patch({ fontFamily: e.target.value })}
              >
                {customFont && (
                  <option value="__custom__">
                    ★ 已上传字体 ({customFont.fileName})
                  </option>
                )}
                {sysFonts.map((f) => (
                  <option key={f} value={f}>
                    {f}
                  </option>
                ))}
              </select>
            </label>

            <div className="custom-font-row">
              <label className="btn btn-sm btn-secondary upload-btn">
                <Upload size={14} /> 上传字体 (.ttf/.otf/.woff2)
                <input
                  type="file"
                  accept=".ttf,.otf,.woff,.woff2"
                  hidden
                  onChange={(e) => void handleUploadFont(e)}
                />
              </label>
              {customFont && (
                <button
                  type="button"
                  className="btn btn-sm btn-ghost"
                  onClick={async () => {
                    await deleteCustomFont();
                    await onRefreshState();
                    setFontMsg("已移除自定义字体");
                  }}
                >
                  <Trash2 size={14} /> 清除
                </button>
              )}
            </div>
            {fontMsg && <p className="setting-hint">{fontMsg}</p>}
          </section>

          <section className="setting-section">
            <h4>OBS 浏览器源排版与推荐分辨率</h4>

            <div className="two-col-selects">
              <label>
                <span>展示内容</span>
                <select
                  value={settings.obsLayout}
                  onChange={(e) =>
                    patch({ obsLayout: e.target.value as "full" | "compact" })
                  }
                >
                  <option value="full">完整版（大格 + 全文缩略）</option>
                  <option value="compact">紧凑单格版（仅当前大格）</option>
                </select>
              </label>
              <label>
                <span>视觉风格</span>
                <select
                  value={settings.obsTheme}
                  onChange={(e) =>
                    patch({ obsTheme: e.target.value as "transparent" | "paper" })
                  }
                >
                  <option value="transparent">透明无底（叠加画面）</option>
                  <option value="paper">宣纸练字本（古风纸面）</option>
                </select>
              </label>
            </div>

            {settings.obsLayout === "full" && (
              <div>
                <div className="select-label" style={{ marginBottom: 6 }}>
                  <span>完整版屏幕方向：</span>
                </div>
                <div className="segmented">
                  <button
                    type="button"
                    className={(settings.obsOrientation ?? "landscape") === "landscape" ? "active" : ""}
                    onClick={() => patch({ obsOrientation: "landscape" })}
                  >
                    横屏排版 (840×380)
                  </button>
                  <button
                    type="button"
                    className={settings.obsOrientation === "portrait" ? "active" : ""}
                    onClick={() => patch({ obsOrientation: "portrait" })}
                  >
                    竖屏排版 (400×680)
                  </button>
                </div>
              </div>
            )}

            <div className="obs-res-callout">
              <div>
                <strong>
                  当前推荐 OBS 分辨率：{presetMeta.width} × {presetMeta.height}
                </strong>
                <span>（{presetMeta.label} · {presetMeta.hint}）</span>
              </div>
            </div>

            <div className="obs-url-box">
              <code>{browserSourceUrl}</code>
              <button
                type="button"
                className="btn btn-sm btn-primary"
                onClick={() => void handleCopy("default", browserSourceUrl)}
              >
                {copiedKey === "default" ? <Check size={14} /> : <Copy size={14} />}
                {copiedKey === "default" ? "已复制" : "复制默认"}
              </button>
            </div>

            <div className="obs-quick-copy-row">
              <button
                type="button"
                className="btn btn-sm btn-secondary"
                onClick={() => void handleCopy("land", landscapeUrl)}
              >
                {copiedKey === "land" ? <Check size={13} /> : <Copy size={13} />}
                {copiedKey === "land" ? "已复制横屏" : "横屏链接 (840×380)"}
              </button>
              <button
                type="button"
                className="btn btn-sm btn-secondary"
                onClick={() => void handleCopy("port", portraitUrl)}
              >
                {copiedKey === "port" ? <Check size={13} /> : <Copy size={13} />}
                {copiedKey === "port" ? "已复制竖屏" : "竖屏链接 (400×680)"}
              </button>
            </div>
          </section>

          {isDesktop && (
            <section className="setting-section">
              <h4>桌面窗口行为</h4>
              <label className="switch-row">
                <input
                  type="checkbox"
                  checked={settings.alwaysOnTop}
                  onChange={(e) => patch({ alwaysOnTop: e.target.checked })}
                />
                <span>写字窗口始终置顶</span>
              </label>
            </section>
          )}
        </div>
      </div>
    </div>
  );
};
