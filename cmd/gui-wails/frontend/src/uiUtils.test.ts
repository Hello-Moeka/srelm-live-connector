import { describe, expect, it } from 'vitest'
import {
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
