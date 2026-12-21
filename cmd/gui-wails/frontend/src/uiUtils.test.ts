import { afterEach, describe, expect, it, vi } from 'vitest'
import {
  copyTextToClipboard,
  isElevationCancelledError,
  needsPluginElevationNotice,
  shouldShowElevationAction,
} from './uiUtils'

describe('shouldShowElevationAction', () => {
  it('hides action when already elevated', () => {
    expect(
      shouldShowElevationAction(true, [{ enabled: true, permissions: { keyboardMouse: true } }]),
    ).toBe(false)
  })

  it('hides action when no keyboardMouse plugin is enabled', () => {
    expect(shouldShowElevationAction(false, undefined)).toBe(false)
    expect(
      shouldShowElevationAction(false, [{ enabled: true, permissions: { overlay: true } }]),
    ).toBe(false)
    expect(
      shouldShowElevationAction(false, [{ enabled: false, permissions: { keyboardMouse: true } }]),
    ).toBe(false)
  })

  it('shows action when un-elevated and any keyboardMouse plugin is enabled', () => {
    expect(
      shouldShowElevationAction(false, [
        { enabled: true, permissions: { overlay: true } },
        { enabled: true, permissions: { keyboardMouse: true } },
      ]),
    ).toBe(true)
    expect(
      shouldShowElevationAction(undefined, [{ enabled: true, permissions: { keyboardMouse: true } }]),
    ).toBe(true)
  })
})

describe('needsPluginElevationNotice', () => {
  it('returns false when elevated or plugin lacks keyboardMouse permission', () => {
    expect(needsPluginElevationNotice(true, { permissions: { keyboardMouse: true } })).toBe(false)
    expect(needsPluginElevationNotice(false, null)).toBe(false)
    expect(needsPluginElevationNotice(false, { permissions: { overlay: true } })).toBe(false)
  })

  it('returns true when un-elevated and plugin declares keyboardMouse permission', () => {
    expect(needsPluginElevationNotice(false, { permissions: { keyboardMouse: true } })).toBe(true)
    expect(needsPluginElevationNotice(undefined, { permissions: { keyboardMouse: true } })).toBe(
      true,
    )
  })
})

describe('isElevationCancelledError', () => {
  it('recognizes Chinese and English cancellation messages', () => {
    expect(isElevationCancelledError('elevation cancelled：已取消管理员权限授权')).toBe(true)
    expect(isElevationCancelledError(new Error('已取消管理员权限授权'))).toBe(true)
    expect(isElevationCancelledError('elevation cancelled')).toBe(true)
    expect(isElevationCancelledError('access denied')).toBe(false)
  })
})

describe('copyTextToClipboard', () => {
  afterEach(() => {
    vi.unstubAllGlobals()
  })

  it('prefers Wails runtime ClipboardSetText when available', async () => {
    vi.stubGlobal('window', { runtime: { ClipboardSetText: vi.fn() } })
    const wailsCopy = vi.fn().mockResolvedValueOnce(true).mockResolvedValueOnce(false)

    await expect(copyTextToClipboard('1138772780', wailsCopy)).resolves.toBe(true)
    await expect(copyTextToClipboard('1138772780', wailsCopy)).resolves.toBe(false)
    expect(wailsCopy).toHaveBeenCalledTimes(2)
    expect(wailsCopy).toHaveBeenCalledWith('1138772780')
  })

  it('falls back to navigator.clipboard.writeText when Wails runtime is absent', async () => {
    vi.stubGlobal('window', {})
    const writeText = vi.fn().mockResolvedValue(undefined)
    vi.stubGlobal('navigator', { clipboard: { writeText } })

    await expect(copyTextToClipboard('1138772780')).resolves.toBe(true)
    expect(writeText).toHaveBeenCalledWith('1138772780')
  })

  it('returns false when neither clipboard channel is available', async () => {
    vi.stubGlobal('window', {})
    vi.stubGlobal('navigator', {})

    await expect(copyTextToClipboard('1138772780')).resolves.toBe(false)
  })
})
