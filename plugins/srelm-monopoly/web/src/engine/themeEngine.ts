import type { CSSProperties } from "react";
import type {
  AppearanceSettings,
  CustomPalette,
  FontPresetId,
  PalettePresetId,
  UIStyleId,
} from "../types/monopoly";

export interface UIStyleOption {
  id: UIStyleId;
  label: string;
  tag: string;
  desc: string;
}

export const UI_STYLE_LIST: UIStyleOption[] = [
  {
    id: "candy-pop",
    label: "糖果波点",
    tag: "Q弹",
    desc: "圆润糖果卡 + 波点派对底盘",
  },
  {
    id: "comic-pop",
    label: "波普漫画",
    tag: "卡通",
    desc: "粗描边 + 立体硬偏移阴影",
  },
  {
    id: "arcade-neon",
    label: "电玩霓虹",
    tag: "炫光",
    desc: "科技网格 + 霓虹微发光边框",
  },
  {
    id: "kawaii-scrapbook",
    label: "手账贴纸",
    tag: "缝线",
    desc: "双虚线缝纫手账纸卡风",
  },
  {
    id: "frosted-sleek",
    label: "柔雾轻享",
    tag: "通透",
    desc: "极简细边框与轻盈磨砂质感",
  },
];

export interface PalettePresetOption {
  id: Exclude<PalettePresetId, "custom">;
  label: string;
  palette: CustomPalette;
}

export const PALETTE_PRESETS: PalettePresetOption[] = [
  {
    id: "strawberry-milk",
    label: "草莓奶昔",
    palette: {
      accent: "#ff4d8d",
      accentSecondary: "#f43f5e",
      cardBg: "#fffaff",
      frameBg: "#ffebf5",
      textMain: "#3b1945",
      arrowColor: "#ff4d8d",
    },
  },
  {
    id: "cyber-violet",
    label: "电玩幻紫",
    palette: {
      accent: "#22d3ee",
      accentSecondary: "#ec4899",
      cardBg: "#1f1844",
      frameBg: "#140e30",
      textMain: "#ffffff",
      arrowColor: "#facc15",
    },
  },
  {
    id: "sea-salt-soda",
    label: "海盐西柚",
    palette: {
      accent: "#0ea5e9",
      accentSecondary: "#f97316",
      cardBg: "#fffdf8",
      frameBg: "#e3f5ff",
      textMain: "#0f304d",
      arrowColor: "#f97316",
    },
  },
  {
    id: "matcha-pudding",
    label: "抹茶布丁",
    palette: {
      accent: "#16a34a",
      accentSecondary: "#eab308",
      cardBg: "#fffdf6",
      frameBg: "#edf7e6",
      textMain: "#24361d",
      arrowColor: "#ea580c",
    },
  },
  {
    id: "midnight-gold",
    label: "黑金殿堂",
    palette: {
      accent: "#f59e0b",
      accentSecondary: "#ef4444",
      cardBg: "#171c2b",
      frameBg: "#0d111c",
      textMain: "#fef3c7",
      arrowColor: "#fbbf24",
    },
  },
  {
    id: "taro-dream",
    label: "香芋梦境",
    palette: {
      accent: "#8b5cf6",
      accentSecondary: "#ec4899",
      cardBg: "#fcfaff",
      frameBg: "#f1e9ff",
      textMain: "#2c1d4c",
      arrowColor: "#a855f7",
    },
  },
];

export interface FontPresetOption {
  id: FontPresetId;
  label: string;
  desc: string;
  family: string;
}

export const FONT_PRESETS: FontPresetOption[] = [
  {
    id: "yahei",
    label: "微软雅黑",
    desc: "清晰现代无衬线",
    family: '"Microsoft YaHei", "PingFang SC", sans-serif',
  },
  {
    id: "simhei",
    label: "粗犷黑体",
    desc: "厚重醒目综艺感",
    family: '"SimHei", "STHeiti", "Heiti SC", sans-serif',
  },
  {
    id: "kaiti",
    label: "手写楷体",
    desc: "手账国风毛笔感",
    family: '"KaiTi", "STKaiti", "Kaiti SC", serif',
  },
  {
    id: "simsun",
    label: "经典宋体",
    desc: "端正典雅报刊风",
    family: '"SimSun", "STSong", "Songti SC", serif',
  },
  {
    id: "fangsong",
    label: "书卷仿宋",
    desc: "清秀细长文艺风",
    family: '"FangSong", "STFangsong", serif',
  },
  {
    id: "custom",
    label: "本机 / 上传",
    desc: "从本机字体或文件选用",
    family: '"Microsoft YaHei", "PingFang SC", sans-serif',
  },
];

export function resolveFontFamilyCss(appearance: AppearanceSettings): string {
  if (appearance.fontPreset === "custom") {
    const families: string[] = [];
    if (appearance.uploadedFontUrl) {
      families.push('"SrelmUploadedFont"');
    }
    const cleanName = appearance.customFontName.trim().replace(/["'<>]/g, "");
    if (cleanName) {
      families.push(`"${cleanName}"`);
    }
    families.push('"Microsoft YaHei"', '"PingFang SC"', "sans-serif");
    return families.join(", ");
  }

  const preset = FONT_PRESETS.find((item) => item.id === appearance.fontPreset);
  return preset?.family ?? FONT_PRESETS[0].family;
}

const UPLOADED_FONT_URL_RE = /^\/api\/font(?:\?v=\d+)?$/;

export function sanitizeUploadedFontUrl(url: string): string {
  const trimmed = typeof url === "string" ? url.trim() : "";
  return UPLOADED_FONT_URL_RE.test(trimmed) ? trimmed : "";
}

export function syncUploadedFontFace(url: string): void {
  if (typeof document === "undefined") return;
  const safeUrl = sanitizeUploadedFontUrl(url);
  const styleId = "srelm-uploaded-font";
  let styleEl = document.getElementById(styleId) as HTMLStyleElement | null;

  if (!safeUrl) {
    if (styleEl) styleEl.remove();
    return;
  }

  if (!styleEl) {
    styleEl = document.createElement("style");
    styleEl.id = styleId;
    document.head.appendChild(styleEl);
  }

  const nextCss = `@font-face { font-family: "SrelmUploadedFont"; src: url("${safeUrl}"); font-display: swap; }`;
  if (styleEl.textContent !== nextCss) {
    styleEl.textContent = nextCss;
    if ("fonts" in document) {
      void document.fonts.load('16px "SrelmUploadedFont"').then(() => {
        window.dispatchEvent(new Event("resize"));
      });
    }
  }
}

export function isValidHex(input: string): boolean {
  return /^#[0-9a-fA-F]{6}$/.test(input.trim());
}

export function normalizeHex(input: string, fallback: string): string {
  const s = input.trim();
  if (/^#[0-9a-fA-F]{6}$/.test(s)) return s.toLowerCase();
  if (/^#[0-9a-fA-F]{3}$/.test(s)) {
    const r = s[1];
    const g = s[2];
    const b = s[3];
    return `#${r}${r}${g}${g}${b}${b}`.toLowerCase();
  }
  return fallback;
}

function parseRgb(hex: string): [number, number, number] {
  const norm = normalizeHex(hex, "#ffffff");
  const r = parseInt(norm.slice(1, 3), 16);
  const g = parseInt(norm.slice(3, 5), 16);
  const b = parseInt(norm.slice(5, 7), 16);
  return [r, g, b];
}

export function hexToRgbString(hex: string): string {
  const [r, g, b] = parseRgb(hex);
  return `${r}, ${g}, ${b}`;
}

export function getLuminance(hex: string): number {
  const [r, g, b] = parseRgb(hex);
  return (0.299 * r + 0.587 * g + 0.114 * b) / 255;
}

function mixHex(hexA: string, hexB: string, ratioA: number): string {
  const [r1, g1, b1] = parseRgb(hexA);
  const [r2, g2, b2] = parseRgb(hexB);
  const r = Math.round(r1 * ratioA + r2 * (1 - ratioA));
  const g = Math.round(g1 * ratioA + g2 * (1 - ratioA));
  const b = Math.round(b1 * ratioA + b2 * (1 - ratioA));
  return `#${r.toString(16).padStart(2, "0")}${g.toString(16).padStart(2, "0")}${b
    .toString(16)
    .padStart(2, "0")}`;
}

/**
 * 将用户的 UI 风格 + 6 通道配色 + 字体设置 + 透明度/模糊度转换为完整的 CSS 变量集合。
 */
export function buildSurfaceCssVars(appearance: AppearanceSettings): CSSProperties {
  const p = appearance.palette;
  const accent = normalizeHex(p.accent, "#ff4d8d");
  const accent2 = normalizeHex(p.accentSecondary, "#f43f5e");
  const cardBg = normalizeHex(p.cardBg, "#fffaff");
  const frameBg = normalizeHex(p.frameBg, "#ffebf5");
  const textMain = normalizeHex(p.textMain, "#3b1945");
  const arrowColor = normalizeHex(p.arrowColor, accent);

  const isDarkCard = getLuminance(cardBg) < 0.45;
  const isLightText = getLuminance(textMain) > 0.55;

  const panelBg = mixHex(cardBg, frameBg, 0.6);
  const subText = mixHex(textMain, cardBg, 0.72);
  const haloColor = isLightText ? "rgba(10, 12, 24, 0.94)" : "rgba(255, 255, 255, 0.96)";

  const [ar, ag, ab] = parseRgb(accent);
  const [cr, cg, cb] = parseRgb(cardBg);

  const alpha = (Math.min(100, Math.max(10, appearance.overlayOpacity)) / 100).toFixed(2);
  const fontScaleRatio = (
    Math.min(150, Math.max(70, appearance.fontScale || 100)) / 100
  ).toFixed(2);

  const diceEndBg = isDarkCard
    ? mixHex(cardBg, "#090b16", 0.55)
    : mixHex(cardBg, frameBg, 0.42);
  const diceStartBg = isDarkCard ? mixHex(cardBg, "#ffffff", 0.82) : "#ffffff";

  return {
    "--st-bg-alpha": alpha,
    "--st-blur": `${appearance.backdropBlur}px`,
    "--st-font-family": resolveFontFamilyCss(appearance),
    "--st-font-scale": fontScaleRatio,
    "--st-frame-rgb": hexToRgbString(frameBg),
    "--st-card-rgb": `${cr}, ${cg}, ${cb}`,
    "--st-panel-rgb": hexToRgbString(panelBg),
    "--st-control-bg": isDarkCard
      ? `rgba(${cr}, ${cg}, ${cb}, 0.95)`
      : "rgba(255, 255, 255, 0.96)",
    "--st-control-border": `rgba(${ar}, ${ag}, ${ab}, ${isDarkCard ? 0.5 : 0.42})`,
    "--st-tile-border": isDarkCard ? "rgba(255, 255, 255, 0.28)" : "#ffffff",
    "--st-tile-outer-border": `rgba(${ar}, ${ag}, ${ab}, ${isDarkCard ? 0.54 : 0.34})`,
    "--st-tile-ledge": isDarkCard
      ? "rgba(6, 8, 18, 0.84)"
      : `rgba(${ar}, ${ag}, ${ab}, 0.28)`,
    "--st-text-main": textMain,
    "--st-text-sub": subText,
    "--st-text-halo": haloColor,
    "--st-accent": accent,
    "--st-accent-strong": accent2,
    "--st-accent-soft": `rgba(${ar}, ${ag}, ${ab}, ${isDarkCard ? 0.22 : 0.14})`,
    "--st-arrow-bg": arrowColor,
    "--st-dice-bg": `linear-gradient(145deg, ${diceStartBg} 0%, ${diceEndBg} 100%)`,
    "--st-dice-border": isDarkCard ? accent : mixHex(accent, "#ffffff", 0.42),
    "--st-dice-pip": isDarkCard ? "#f8fafc" : textMain,
    "--st-dice-pip-red": accent,
  } as CSSProperties;
}

export function findPresetById(id: PalettePresetId): CustomPalette | null {
  const hit = PALETTE_PRESETS.find((item) => item.id === id);
  return hit ? { ...hit.palette } : null;
}
