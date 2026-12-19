import { describe, expect, it } from 'vitest'
import {
  THEME_PRESETS,
  buildThemeCSSVars,
  hexToRgba,
  resolveEffectiveColors,
  sanitizeHex,
} from '../themes'

describe('themes', () => {
  it('exposes 6 distinct theme presets', () => {
    expect(THEME_PRESETS).toHaveLength(6)
    const ids = new Set(THEME_PRESETS.map((t) => t.id))
    expect(ids.size).toBe(6)
  })

  it('sanitizes invalid hex colors back to fallback', () => {
    expect(sanitizeHex('#AABBCC', '#000000')).toBe('#aabbcc')
    expect(sanitizeHex('not-a-color', '#123456')).toBe('#123456')
    expect(sanitizeHex('#fff', '#123456')).toBe('#123456')
  })

  it('merges custom colors and clamps opacity', () => {
    const c = resolveEffectiveColors('neon-cyber', true, {
      accent: '#ff00aa',
      boardBgOpacity: 150,
      danger: 'invalid',
    })
    expect(c.accent).toBe('#ff00aa')
    expect(c.boardBgOpacity).toBe(100)
    expect(c.danger).toBe('#fb7185')
  })

  it('generates rgba css variable respecting opacity', () => {
    expect(hexToRgba('#112233', 50)).toBe('rgba(17, 34, 51, 0.50)')
    const vars = buildThemeCSSVars('minimal-ink', false)
    expect(vars['--bomb-accent']).toBe('#2563eb')
    expect(vars['--bomb-board-bg']).toContain('rgba(248, 250, 252,')
  })
})
