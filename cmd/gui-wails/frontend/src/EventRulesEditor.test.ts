import { describe, expect, it } from 'vitest'
import {
  buildAutoRuleTitle,
  filterRulesByEvents,
  mergeImportedRules,
  parseImportRulesText,
  parseUIDText,
  serializeEventRulesDocument,
  summarizeRulesByEvent,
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

  it('requires multiply factor to be an integer >= 2', () => {
    expect(
      validateEditorRule(
        rule({ action: { type: 'multiply', value: 2, allowNegative: false } }),
        0,
      ),
    ).toEqual([])
    const tooSmall = validateEditorRule(
      rule({ action: { type: 'multiply', value: 1, allowNegative: false } }),
      0,
    )
    expect(tooSmall.some((message) => message.includes('大于等于 2'))).toBe(true)
    const zeroVal = validateEditorRule(
      rule({ action: { type: 'multiply', value: 0, allowNegative: false } }),
      0,
    )
    expect(zeroVal.some((message) => message.includes('大于等于 2'))).toBe(true)
  })
})

describe('event rules import/export helpers', () => {
  it('filters by selected events and serializes clean rules.json format', () => {
    const giftRule = rule({
      id: 'g1',
      event: 'gift',
      match: { giftName: '摩天轮', minQuantity: 1, text: 'ignored-noise' },
      action: { type: 'multiply', value: 2, allowNegative: false },
    })
    const danmuRule = rule({
      id: 'd1',
      event: 'danmu',
      match: { text: '加锁', textMode: 'contains' },
      action: { type: 'add', value: 5, allowNegative: false },
    })
    const filtered = filterRulesByEvents(
      { schemaVersion: 1, rules: [giftRule, danmuRule] },
      ['gift'],
    )
    expect(filtered.rules).toHaveLength(1)
    expect(filtered.rules[0].id).toBe('g1')
    expect(filtered.rules[0].match).toEqual({ giftName: '摩天轮', minQuantity: 1 })
    const jsonText = serializeEventRulesDocument(filtered)
    expect(jsonText).toContain('"multiply"')
    expect(jsonText).not.toContain('ignored-noise')
    expect(summarizeRulesByEvent([giftRule, danmuRule])).toEqual([
      { event: 'gift', label: '礼物', count: 1 },
      { event: 'danmu', label: '弹幕', count: 1 },
    ])
  })

  it('parses valid JSON with BOM and rejects malformed or empty imports', () => {
    const validText =
      '\uFEFF' +
      JSON.stringify({
        schemaVersion: 1,
        rules: [
          {
            id: 'imp-1',
            title: '摩天轮翻倍',
            enabled: true,
            event: 'gift',
            extraUnknownKey: 'stripped',
            userFilter: { enabled: false },
            match: { giftName: '摩天轮', minQuantity: 1 },
            action: { type: 'multiply', value: 2, allowNegative: false },
          },
        ],
      })
    const ok = parseImportRulesText(validText)
    expect(ok.errors).toEqual([])
    expect(ok.doc?.rules).toHaveLength(1)
    expect(ok.doc?.rules[0].action).toEqual({
      type: 'multiply',
      value: 2,
      allowNegative: false,
    })

    expect(parseImportRulesText('   ').doc).toBeNull()
    expect(parseImportRulesText('{bad json').errors[0]).toContain('JSON 格式无效')
    expect(
      parseImportRulesText(JSON.stringify({ schemaVersion: 2, rules: [] })).errors[0],
    ).toContain('schemaVersion')
    expect(
      parseImportRulesText(JSON.stringify({ schemaVersion: 1, rules: [] })).errors[0],
    ).toContain('不包含任何规则')
    expect(
      parseImportRulesText(
        JSON.stringify({
          schemaVersion: 1,
          rules: [
            {
              id: 'bad-mul',
              title: '坏倍率',
              enabled: true,
              event: 'gift',
              userFilter: { enabled: false },
              match: { giftName: '小心心', minQuantity: 'not-int' },
              action: { type: 'multiply', value: 1, allowNegative: false },
            },
          ],
        }),
      ).doc,
    ).toBeNull()
  })

  it('merges imported rules across merge, replace-events and replace-all modes', () => {
    const current = {
      schemaVersion: 1,
      rules: [
        rule({ id: 'g1', title: '现有礼物', event: 'gift' }),
        rule({
          id: 'd1',
          title: '现有弹幕',
          event: 'danmu',
          match: { text: '锁', textMode: 'contains' },
        }),
      ],
    }
    const imported = {
      schemaVersion: 1,
      rules: [
        rule({
          id: 'g1',
          title: '导入礼物',
          event: 'gift',
          action: { type: 'multiply', value: 2, allowNegative: false },
        }),
      ],
    }

    let seq = 0
    const alloc = () => `gen_${++seq}`

    const merged = mergeImportedRules(current, imported, 'merge', alloc)
    expect(merged.rules.map((r) => r.id)).toEqual(['g1', 'd1', 'gen_1'])

    const replacedEvents = mergeImportedRules(current, imported, 'replace-events', alloc)
    expect(replacedEvents.rules).toHaveLength(2)
    expect(replacedEvents.rules.map((r) => r.id)).toEqual(['d1', 'g1'])
    expect(replacedEvents.rules[1].title).toBe('导入礼物')

    const replacedAll = mergeImportedRules(current, imported, 'replace-all', alloc)
    expect(replacedAll.rules).toHaveLength(1)
    expect(replacedAll.rules[0].title).toBe('导入礼物')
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

describe('buildAutoRuleTitle', () => {
  it('formats all 5 event kinds, user filter and 5 actions automatically', () => {
    expect(
      buildAutoRuleTitle(
        rule({ event: 'gift', match: { giftName: '人气票', minQuantity: 1 }, action: { type: 'add', value: 2, allowNegative: false } }),
        '次',
      ),
    ).toBe('送「人气票」 → 增加 2 次')

    expect(
      buildAutoRuleTitle(
        rule({ event: 'gift', match: { giftName: '小心心', minQuantity: 5 }, userFilter: { enabled: true, uids: [101, 202] }, action: { type: 'multiply', value: 2, allowNegative: false } }),
        '次',
      ),
    ).toBe('送「小心心」（≥5个） [指定2人] → 翻倍 ×2')

    expect(
      buildAutoRuleTitle(
        rule({ event: 'guard', match: { guardLevel: 3, minQuantity: 2 }, action: { type: 'subtract', value: 10, allowNegative: false } }),
        '次',
      ),
    ).toBe('开通舰长（≥2个） → 减少 10 次')

    expect(
      buildAutoRuleTitle(
        rule({ event: 'superchat', match: { minAmount: 30 }, action: { type: 'set', value: 50, allowNegative: false } }),
        '次',
      ),
    ).toBe('醒目留言 ≥30元 → 设为 50 次')

    expect(
      buildAutoRuleTitle(
        rule({ event: 'superchat', match: { minAmount: 0 }, action: { type: 'reset', allowNegative: false } }),
        '次',
      ),
    ).toBe('任意醒目留言 → 清零重置')

    expect(
      buildAutoRuleTitle(
        rule({ event: 'interact', match: { interactType: 2 }, action: { type: 'add', value: 1, allowNegative: false } }),
        '次',
      ),
    ).toBe('观众关注 → 增加 1 次')

    expect(
      buildAutoRuleTitle(
        rule({ event: 'danmu', match: { text: '加锁', textMode: 'exact' }, action: { type: 'add', value: 3, allowNegative: false } }),
        '次',
      ),
    ).toBe('弹幕等于「加锁」 → 增加 3 次')
  })
})
