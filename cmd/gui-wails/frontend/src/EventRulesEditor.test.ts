import { describe, expect, it } from 'vitest'
import {
  parseUIDText,
  validateEditorDocument,
  validateEditorRule,
  type ErRule,
} from './EventRulesEditor'
import {
  formatError,
  reconcileLogEntries,
  sanitizeBrowserSourceUrl,
  shouldFollowLogs,
} from './uiUtils'

function rule(overrides: Partial<ErRule> = {}): ErRule {
  return {
    id: 'rule-1',
    title: '测试规则',
    enabled: true,
    event: 'gift',
    userFilter: { enabled: false },
    match: { giftName: '小心心', minQuantity: 0 },
    action: { type: 'add', value: 1, allowNegative: false },
    ...overrides,
  }
}

describe('event rules editor validation', () => {
  it('preserves zero as an unrestricted minimum quantity', () => {
    expect(validateEditorRule(rule(), 0)).toEqual([])
  })

  it('rejects set to zero and requires reset instead', () => {
    const errors = validateEditorRule(
      rule({ action: { type: 'set', value: 0, allowNegative: false } }),
      0,
    )
    expect(errors.some((message) => message.includes('非零整数'))).toBe(true)
  })

  it('allows reset without a numeric value', () => {
    expect(
      validateEditorRule(
        rule({ action: { type: 'reset', value: 0, allowNegative: false } }),
        0,
      ),
    ).toEqual([])
  })

  it('reports duplicate ids and invalid quantities', () => {
    const errors = validateEditorDocument({
      schemaVersion: 1,
      rules: [
        rule({ match: { giftName: '小心心', minQuantity: -1 } }),
        rule({ id: 'rule-1' }),
      ],
    })
    expect(errors.some((message) => message.includes('重复'))).toBe(true)
    expect(errors.some((message) => message.includes('非负整数'))).toBe(true)
  })
})

describe('frontend utilities', () => {
  it('keeps log following only near the bottom', () => {
    expect(shouldFollowLogs({ scrollHeight: 1000, scrollTop: 520, clientHeight: 450 })).toBe(true)
    expect(shouldFollowLogs({ scrollHeight: 1000, scrollTop: 200, clientHeight: 450 })).toBe(false)
  })

  it('parses, deduplicates and counts invalid UIDs', () => {
    expect(parseUIDText('1, 2\n2 invalid -3')).toEqual({
      uids: [1, 2],
      invalid: 2,
    })
  })

  it('formats common error shapes', () => {
    expect(formatError(new Error('boom'))).toBe('boom')
    expect(formatError({ message: 'wails' })).toBe('wails')
  })

  it('allows only http and https browser source URLs', () => {
    expect(sanitizeBrowserSourceUrl('http://127.0.0.1:17880/overlay')).toBe(
      'http://127.0.0.1:17880/overlay',
    )
    expect(sanitizeBrowserSourceUrl('https://localhost:8443/view')).toBe(
      'https://localhost:8443/view',
    )
    expect(sanitizeBrowserSourceUrl('javascript:alert(1)')).toBe('')
    expect(sanitizeBrowserSourceUrl('file:///C:/Windows/win.ini')).toBe('')
  })

  it('reconciles log entries preserving monotonic IDs across ring shifts', () => {
    let nextId = 1
    const alloc = () => nextId++
    const first = reconcileLogEntries([], ['a', 'b', 'c'], alloc)
    expect(first).toEqual([
      { id: 1, line: 'a' },
      { id: 2, line: 'b' },
      { id: 3, line: 'c' },
    ])
    const second = reconcileLogEntries(first, ['b', 'c', 'd'], alloc)
    expect(second).toEqual([
      { id: 2, line: 'b' },
      { id: 3, line: 'c' },
      { id: 4, line: 'd' },
    ])
    expect(reconcileLogEntries(second, [], alloc)).toEqual([])
  })
})
