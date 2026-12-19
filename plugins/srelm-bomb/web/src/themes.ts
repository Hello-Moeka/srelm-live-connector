import type { CustomColors, ThemeID } from './types'

export interface ThemePreset {
  id: ThemeID
  name: string
  desc: string
  isLight?: boolean
  colors: CustomColors
  preview: [string, string, string]
}

export const THEME_PRESETS: ThemePreset[] = [
  {
    id: 'neon-cyber',
    name: '赛博霓虹',
    desc: '暗夜青蓝与桃红脉冲',
    colors: {
      accent: '#22d3ee',
      danger: '#fb7185',
      boardBg: '#0c1324',
      boardBgOpacity: 92,
      cellBg: '#16233d',
      cellText: '#e2f1ff',
      eliminatedBg: '#09101d',
      border: '#25395e',
      textPrimary: '#f1f5f9',
      textSecondary: '#94a3b8',
    },
    preview: ['#0c1324', '#22d3ee', '#fb7185'],
  },
  {
    id: 'arcade-gold',
    name: '电玩金焰',
    desc: '街机黑金与琥珀焰光',
    colors: {
      accent: '#f59e0b',
      danger: '#ef4444',
      boardBg: '#17120e',
      boardBgOpacity: 94,
      cellBg: '#271e16',
      cellText: '#fef3c7',
      eliminatedBg: '#110d0a',
      border: '#4b3826',
      textPrimary: '#fffbeb',
      textSecondary: '#c8b094',
    },
    preview: ['#17120e', '#f59e0b', '#ef4444'],
  },
  {
    id: 'sakura-pop',
    name: '樱桃汽水',
    desc: '柔雾梅紫与樱粉高亮',
    colors: {
      accent: '#f472b6',
      danger: '#f43f5e',
      boardBg: '#221329',
      boardBgOpacity: 92,
      cellBg: '#361d40',
      cellText: '#fdf2f8',
      eliminatedBg: '#180d1d',
      border: '#5a3269',
      textPrimary: '#fdf2f8',
      textSecondary: '#d8b4fe',
    },
    preview: ['#221329', '#f472b6', '#f43f5e'],
  },
  {
    id: 'mint-breeze',
    name: '薄荷清风',
    desc: '清爽深森与翡翠微光',
    colors: {
      accent: '#34d399',
      danger: '#fb923c',
      boardBg: '#0b1c1a',
      boardBgOpacity: 92,
      cellBg: '#13302c',
      cellText: '#ecfdf5',
      eliminatedBg: '#081412',
      border: '#23524b',
      textPrimary: '#ecfdf5',
      textSecondary: '#8fbcb5',
    },
    preview: ['#0b1c1a', '#34d399', '#fb923c'],
  },
  {
    id: 'midnight-ocean',
    name: '深海星蓝',
    desc: '静谧群青与极光靛蓝',
    colors: {
      accent: '#60a5fa',
      danger: '#f87171',
      boardBg: '#0b1628',
      boardBgOpacity: 93,
      cellBg: '#142848',
      cellText: '#e0f2fe',
      eliminatedBg: '#07101e',
      border: '#284573',
      textPrimary: '#f0f9ff',
      textSecondary: '#93b4dc',
    },
    preview: ['#0b1628', '#60a5fa', '#f87171'],
  },
  {
    id: 'minimal-ink',
    name: '极简墨白',
    desc: '干净明亮、直播高可读',
    isLight: true,
    colors: {
      accent: '#2563eb',
      danger: '#dc2626',
      boardBg: '#f8fafc',
      boardBgOpacity: 96,
      cellBg: '#ffffff',
      cellText: '#0f172a',
      eliminatedBg: '#e2e8f0',
      border: '#cbd5e1',
      textPrimary: '#0f172a',
      textSecondary: '#475569',
    },
    preview: ['#f8fafc', '#2563eb', '#dc2626'],
  },
]

const HEX_RE = /^#[0-9a-fA-F]{6}$/

export function sanitizeHex(raw: string | undefined, fallback: string): string {
  if (!raw) return fallback
  const trimmed = raw.trim()
  return HEX_RE.test(trimmed) ? trimmed.toLowerCase() : fallback
}

export function hexToRgba(hex: string, opacityPercent: number): string {
  const safe = sanitizeHex(hex, '#0f172a')
  const r = parseInt(safe.slice(1, 3), 16)
  const g = parseInt(safe.slice(3, 5), 16)
  const b = parseInt(safe.slice(5, 7), 16)
  const a = Math.max(0, Math.min(100, Number.isFinite(opacityPercent) ? opacityPercent : 92)) / 100
  return `rgba(${r}, ${g}, ${b}, ${a.toFixed(2)})`
}

export function getThemePreset(id: ThemeID | string): ThemePreset {
  return THEME_PRESETS.find((t) => t.id === id) ?? THEME_PRESETS[0]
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
  const c = resolveEffectiveColors(themeId, customEnabled, customColors)
  return {
    '--bomb-accent': c.accent,
    '--bomb-accent-soft': hexToRgba(c.accent, 22),
    '--bomb-accent-glow': hexToRgba(c.accent, 45),
    '--bomb-danger': c.danger,
    '--bomb-danger-soft': hexToRgba(c.danger, 22),
    '--bomb-board-bg': hexToRgba(c.boardBg, c.boardBgOpacity),
    '--bomb-board-solid': c.boardBg,
    '--bomb-cell-bg': c.cellBg,
    '--bomb-cell-text': c.cellText,
    '--bomb-eliminated-bg': hexToRgba(c.eliminatedBg, Math.max(35, c.boardBgOpacity - 12)),
    '--bomb-border': c.border,
    '--bomb-text-primary': c.textPrimary,
    '--bomb-text-secondary': c.textSecondary,
  }
}
