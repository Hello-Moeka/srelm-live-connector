import type { CustomColors, ThemeID } from './types'

export type ThemeStylePreset = 'tactile' | 'neo' | 'arcade' | 'sleek'

export interface ThemePreset {
  id: ThemeID
  name: string
  desc: string
  isLight: boolean
  stylePreset: ThemeStylePreset
  canvasBg: string
  canvasGlowA: string
  canvasGlowB: string
  panelBg: string
  trayBg: string
  cellLip: string
  eliminatedText: string
  colors: CustomColors
  preview: [string, string, string]
}

export const DEFAULT_THEME_ID: ThemeID = 'mint-breeze'

export const THEME_PRESETS: ThemePreset[] = [
  {
    id: 'mint-breeze',
    name: '薄荷海盐',
    desc: '雾白瓷感 · 温润翡翠键帽',
    isLight: true,
    stylePreset: 'tactile',
    canvasBg: '#ecf3f1',
    canvasGlowA: 'rgba(13, 148, 136, 0.14)',
    canvasGlowB: 'rgba(225, 29, 72, 0.08)',
    panelBg: '#ffffff',
    trayBg: '#e4efec',
    cellLip: '#c1d6d0',
    eliminatedText: '#9bb3ac',
    colors: {
      accent: '#0d9488',
      danger: '#e11d48',
      boardBg: '#ffffff',
      boardBgOpacity: 96,
      cellBg: '#ffffff',
      cellText: '#134e4a',
      eliminatedBg: '#dce9e5',
      border: '#cde0da',
      textPrimary: '#102a27',
      textSecondary: '#58736e',
    },
    preview: ['#ecf3f1', '#0d9488', '#e11d48'],
  },
  {
    id: 'sakura-pop',
    name: '樱桃糖霜',
    desc: '奶桃暖粉 · 甜美莓果波普',
    isLight: true,
    stylePreset: 'tactile',
    canvasBg: '#fdf2f5',
    canvasGlowA: 'rgba(236, 72, 153, 0.15)',
    canvasGlowB: 'rgba(251, 146, 60, 0.12)',
    panelBg: '#ffffff',
    trayBg: '#f9e3ea',
    cellLip: '#ebb8ca',
    eliminatedText: '#cca3b2',
    colors: {
      accent: '#ec4899',
      danger: '#be123c',
      boardBg: '#fffcfd',
      boardBgOpacity: 96,
      cellBg: '#ffffff',
      cellText: '#581c36',
      eliminatedBg: '#f5dbe4',
      border: '#f3cad8',
      textPrimary: '#4a172e',
      textSecondary: '#905970',
    },
    preview: ['#fdf2f5', '#ec4899', '#be123c'],
  },
  {
    id: 'minimal-ink',
    name: '瑞士墨白',
    desc: '米纸黑框 · 硬阴影海报风',
    isLight: true,
    stylePreset: 'neo',
    canvasBg: '#f3f1ea',
    canvasGlowA: 'rgba(37, 99, 235, 0.08)',
    canvasGlowB: 'rgba(220, 38, 38, 0.06)',
    panelBg: '#fffef9',
    trayBg: '#e7e3d8',
    cellLip: '#18181b',
    eliminatedText: '#a19d92',
    colors: {
      accent: '#2563eb',
      danger: '#dc2626',
      boardBg: '#fffef9',
      boardBgOpacity: 98,
      cellBg: '#ffffff',
      cellText: '#18181b',
      eliminatedBg: '#e4e0d5',
      border: '#18181b',
      textPrimary: '#18181b',
      textSecondary: '#52525b',
    },
    preview: ['#f3f1ea', '#2563eb', '#dc2626'],
  },
  {
    id: 'arcade-gold',
    name: '复古街机',
    desc: '暖炭黑金 · 琥珀金属按键',
    isLight: false,
    stylePreset: 'arcade',
    canvasBg: '#171310',
    canvasGlowA: 'rgba(245, 158, 11, 0.16)',
    canvasGlowB: 'rgba(239, 68, 68, 0.12)',
    panelBg: '#221c17',
    trayBg: '#14100d',
    cellLip: '#0b0806',
    eliminatedText: '#5e5044',
    colors: {
      accent: '#f59e0b',
      danger: '#ef4444',
      boardBg: '#221c17',
      boardBgOpacity: 95,
      cellBg: '#31271f',
      cellText: '#fef3c7',
      eliminatedBg: '#181310',
      border: '#4d3b2b',
      textPrimary: '#fffbeb',
      textSecondary: '#bfa88f',
    },
    preview: ['#171310', '#f59e0b', '#ef4444'],
  },
  {
    id: 'midnight-ocean',
    name: '深海星夜',
    desc: '石板冷蓝 · 极光冰川质感',
    isLight: false,
    stylePreset: 'sleek',
    canvasBg: '#0f1623',
    canvasGlowA: 'rgba(56, 189, 248, 0.14)',
    canvasGlowB: 'rgba(251, 113, 133, 0.1)',
    panelBg: '#172133',
    trayBg: '#0e1522',
    cellLip: '#070b13',
    eliminatedText: '#475569',
    colors: {
      accent: '#38bdf8',
      danger: '#fb7185',
      boardBg: '#172133',
      boardBgOpacity: 94,
      cellBg: '#22304a',
      cellText: '#e0f2fe',
      eliminatedBg: '#111927',
      border: '#314466',
      textPrimary: '#f1f5f9',
      textSecondary: '#94a8c4',
    },
    preview: ['#0f1623', '#38bdf8', '#fb7185'],
  },
  {
    id: 'neon-cyber',
    name: '赛博葡萄',
    desc: '深邃紫夜 · 荧光薄荷撞色',
    isLight: false,
    stylePreset: 'sleek',
    canvasBg: '#140f23',
    canvasGlowA: 'rgba(45, 212, 191, 0.14)',
    canvasGlowB: 'rgba(244, 63, 94, 0.14)',
    panelBg: '#1f1735',
    trayBg: '#130e22',
    cellLip: '#090612',
    eliminatedText: '#5e4f82',
    colors: {
      accent: '#2dd4bf',
      danger: '#f43f5e',
      boardBg: '#1f1735',
      boardBgOpacity: 94,
      cellBg: '#2d224c',
      cellText: '#f3e8ff',
      eliminatedBg: '#171129',
      border: '#44356e',
      textPrimary: '#f5f3ff',
      textSecondary: '#b2a4d6',
    },
    preview: ['#140f23', '#2dd4bf', '#f43f5e'],
  },
]

const HEX_RE = /^#[0-9a-fA-F]{6}$/

export function sanitizeHex(raw: string | undefined, fallback: string): string {
  if (!raw) return fallback
  const trimmed = raw.trim()
  return HEX_RE.test(trimmed) ? trimmed.toLowerCase() : fallback
}

function parseHexRgb(hex: string): [number, number, number] {
  const safe = sanitizeHex(hex, '#0f172a')
  return [
    parseInt(safe.slice(1, 3), 16),
    parseInt(safe.slice(3, 5), 16),
    parseInt(safe.slice(5, 7), 16),
  ]
}

function relativeLuminance(hex: string): number {
  const [r, g, b] = parseHexRgb(hex).map((v) => {
    const s = v / 255
    return s <= 0.03928 ? s / 12.92 : Math.pow((s + 0.055) / 1.055, 2.4)
  })
  return 0.2126 * r + 0.7152 * g + 0.0722 * b
}

export function contrastTextFor(hex: string): string {
  return relativeLuminance(hex) > 0.44 ? '#0f172a' : '#ffffff'
}

export function adjustHex(hex: string, delta: number): string {
  const [r, g, b] = parseHexRgb(hex)
  const clamp = (v: number) => Math.max(0, Math.min(255, Math.round(v + delta)))
  const toHex = (v: number) => clamp(v).toString(16).padStart(2, '0')
  return `#${toHex(r)}${toHex(g)}${toHex(b)}`
}

export function hexToRgba(hex: string, opacityPercent: number): string {
  const [r, g, b] = parseHexRgb(hex)
  const a = Math.max(0, Math.min(100, Number.isFinite(opacityPercent) ? opacityPercent : 94)) / 100
  return `rgba(${r}, ${g}, ${b}, ${a.toFixed(2)})`
}

export function getThemePreset(id: ThemeID | string): ThemePreset {
  return THEME_PRESETS.find((t) => t.id === id) ?? THEME_PRESETS[0]
}

export function isEffectiveLightTheme(
  themeId: ThemeID,
  customEnabled: boolean,
  customColors?: Partial<CustomColors>,
): boolean {
  if (!customEnabled || !customColors?.boardBg) {
    return getThemePreset(themeId).isLight
  }
  return relativeLuminance(sanitizeHex(customColors.boardBg, '#ffffff')) > 0.48
}

export function resolveEffectiveColors(
  themeId: ThemeID,
  customEnabled: boolean,
  customColors?: Partial<CustomColors>,
): CustomColors {
  const base = getThemePreset(themeId).colors
  if (!customEnabled || !customColors) {
    return { ...base }
  }
  const opacity =
    typeof customColors.boardBgOpacity === 'number' && Number.isFinite(customColors.boardBgOpacity)
      ? Math.max(0, Math.min(100, Math.round(customColors.boardBgOpacity)))
      : base.boardBgOpacity

  return {
    accent: sanitizeHex(customColors.accent, base.accent),
    danger: sanitizeHex(customColors.danger, base.danger),
    boardBg: sanitizeHex(customColors.boardBg, base.boardBg),
    boardBgOpacity: opacity,
    cellBg: sanitizeHex(customColors.cellBg, base.cellBg),
    cellText: sanitizeHex(customColors.cellText, base.cellText),
    eliminatedBg: sanitizeHex(customColors.eliminatedBg, base.eliminatedBg),
    border: sanitizeHex(customColors.border, base.border),
    textPrimary: sanitizeHex(customColors.textPrimary, base.textPrimary),
    textSecondary: sanitizeHex(customColors.textSecondary, base.textSecondary),
  }
}

export function buildThemeCSSVars(
  themeId: ThemeID,
  customEnabled: boolean,
  customColors?: Partial<CustomColors>,
): Record<string, string> {
  const preset = getThemePreset(themeId)
  const c = resolveEffectiveColors(themeId, customEnabled, customColors)
  const light = isEffectiveLightTheme(themeId, customEnabled, customColors)

  const cellLip = customEnabled
    ? adjustHex(c.cellBg, light ? -42 : -28)
    : preset.cellLip
  const trayBg = customEnabled
    ? adjustHex(c.eliminatedBg, light ? 6 : -6)
    : preset.trayBg
  const panelBg = customEnabled ? c.boardBg : preset.panelBg
  const canvasBg = customEnabled
    ? adjustHex(c.boardBg, light ? -16 : -10)
    : preset.canvasBg
  const eliminatedText = customEnabled
    ? hexToRgba(c.textSecondary, 48)
    : preset.eliminatedText

  return {
    '--bomb-canvas-bg': canvasBg,
    '--bomb-canvas-glow-a': customEnabled ? hexToRgba(c.accent, 14) : preset.canvasGlowA,
    '--bomb-canvas-glow-b': customEnabled ? hexToRgba(c.danger, 10) : preset.canvasGlowB,
    '--bomb-panel-bg': panelBg,
    '--bomb-tray-bg': hexToRgba(trayBg, Math.max(40, c.boardBgOpacity - 2)),
    '--bomb-accent': c.accent,
    '--bomb-accent-lip': adjustHex(c.accent, light ? -30 : -40),
    '--bomb-accent-contrast': contrastTextFor(c.accent),
    '--bomb-accent-soft': hexToRgba(c.accent, light ? 12 : 20),
    '--bomb-accent-glow': hexToRgba(c.accent, light ? 28 : 42),
    '--bomb-danger': c.danger,
    '--bomb-danger-lip': adjustHex(c.danger, -36),
    '--bomb-danger-contrast': contrastTextFor(c.danger),
    '--bomb-danger-soft': hexToRgba(c.danger, light ? 11 : 20),
    '--bomb-board-bg': hexToRgba(c.boardBg, c.boardBgOpacity),
    '--bomb-board-solid': c.boardBg,
    '--bomb-cell-bg': c.cellBg,
    '--bomb-cell-lip': cellLip,
    '--bomb-cell-text': c.cellText,
    '--bomb-eliminated-bg': hexToRgba(c.eliminatedBg, Math.max(42, c.boardBgOpacity - 12)),
    '--bomb-eliminated-text': eliminatedText,
    '--bomb-border': c.border,
    '--bomb-text-primary': c.textPrimary,
    '--bomb-text-secondary': c.textSecondary,
    '--bomb-chip-bg': light ? 'rgba(15, 23, 42, 0.055)' : 'rgba(255, 255, 255, 0.075)',
    '--bomb-shadow-card':
      preset.stylePreset === 'neo' && !customEnabled
        ? '6px 6px 0px #18181b'
        : light
          ? '0 24px 60px -16px rgba(15, 23, 42, 0.14), 0 4px 16px -4px rgba(15, 23, 42, 0.06)'
          : '0 28px 68px -18px rgba(0, 0, 0, 0.62), 0 0 0 1px rgba(255, 255, 255, 0.05)',
  }
}
