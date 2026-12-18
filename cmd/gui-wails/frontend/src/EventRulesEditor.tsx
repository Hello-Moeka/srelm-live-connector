import {
  KeyboardEvent as ReactKeyboardEvent,
  RefObject,
  useEffect,
  useRef,
  useState,
} from 'react'
import {
  AlertCircle,
  AlertTriangle,
  Check,
  ChevronDown,
  ChevronRight,
  ChevronUp,
  Clipboard,
  Copy,
  Download,
  FlaskConical,
  FolderOpen,
  GripVertical,
  Plus,
  RefreshCw,
  Save,
  Send,
  Trash2,
  Upload,
  X,
} from 'lucide-react'
import {
  ApplyEventRules,
  ExportEventRulesFile,
  GetEventRuleEditor,
  PickEventRulesImportFile,
  SaveEventRuleDraft,
  TestEventRule,
} from '../wailsjs/go/main/App'
import { eventrules } from '../wailsjs/go/models'
import { ClipboardGetText, ClipboardSetText } from '../wailsjs/runtime/runtime'
import './EventRulesEditor.css'

export interface ErUserFilter {
  enabled: boolean
  uids?: number[]
}

export interface ErMatch {
  text?: string
  textMode?: string
  giftName?: string
  minQuantity?: number
  guardLevel?: number
  minAmount?: number
  interactType?: number
}

export interface ErAction {
  type: string
  value?: number
  allowNegative: boolean
}

export interface ErRule {
  id: string
  title: string
  enabled: boolean
  event: string
  userFilter: ErUserFilter
  match: ErMatch
  action: ErAction
}

export interface ErDocument {
  schemaVersion: number
  rules: ErRule[]
}

// 与 Go 端 EventRuleEditorView JSON 对齐：
// available/path/resultTitle/resultUnit/defaultValue/applied/draft/dirty/errors/warnings/draftSavedAt
export interface EventRuleEditorView {
  available: boolean
  path: string
  resultTitle: string
  resultUnit: string
  defaultValue: number
  applied: ErDocument
  draft: ErDocument
  dirty: boolean
  errors: string[]
  warnings: string[]
  draftSavedAt: string
}

export interface ErConditionResult {
  label: string
  passed: boolean
  detail?: string
}

export interface ErTestResult {
  matched: boolean
  conditions: ErConditionResult[]
  valueBefore: number
  valueAfter: number
  delta: number
  multiplier: number
}

export interface ErTestInput {
  uid: number
  uname?: string
  text?: string
  giftName?: string
  blindGiftName?: string
  quantity?: number
  guardLevel?: number
  amount?: number
  interactType?: number
  current?: number
}

interface EditorProps {
  pluginName: string
  initial: EventRuleEditorView
  onNotice: (text: string, tone?: 'success' | 'error' | 'info') => void
  onDirtyChange?: (dirty: boolean) => void
  onViewSync?: (view: EventRuleEditorView) => void
}

const EVENT_TABS: Array<{ id: string; label: string }> = [
  { id: 'gift', label: '礼物' },
  { id: 'superchat', label: '醒目留言' },
  { id: 'guard', label: '上舰' },
  { id: 'interact', label: '互动' },
  { id: 'danmu', label: '弹幕' },
]

const EVENT_LABELS: Record<string, string> = {
  gift: '礼物',
  superchat: '醒目留言',
  guard: '上舰',
  interact: '互动',
  danmu: '弹幕',
}

const GUARD_LABELS: Record<number, string> = {
  1: '总督',
  2: '提督',
  3: '舰长',
}

const INTERACT_LABELS: Record<number, string> = {
  1: '入场',
  2: '关注',
  3: '分享',
  4: '特别关注',
  5: '互相关注',
  6: '点赞',
}

const ACTION_LABELS: Record<string, string> = {
  add: '累加',
  subtract: '扣减',
  multiply: '翻倍 / 乘倍',
  set: '设为固定值',
  reset: '清零',
}

export type ImportRuleMode = 'merge' | 'replace-events' | 'replace-all'

function toWailsDocument(doc: ErDocument): eventrules.Document {
  return eventrules.Document.createFrom(doc)
}

function formatApiError(error: unknown): string {
  if (error instanceof Error) return error.message
  if (typeof error === 'string') return error
  if (error && typeof error === 'object' && 'message' in error) {
    return String((error as { message: unknown }).message)
  }
  return String(error)
}

function newRuleId(): string {
  return 'r_' + Date.now().toString(36) + '_' + Math.floor(Math.random() * 16777215).toString(36)
}

function normalizeDoc(doc: ErDocument): ErDocument {
  return {
    schemaVersion: doc.schemaVersion || 1,
    rules: Array.isArray(doc.rules) ? doc.rules.slice() : [],
  }
}

type RuleNumberField = 'minQuantity' | 'minAmount' | 'actionValue'

function numberDraftKey(ruleID: string, field: RuleNumberField): string {
  return ruleID + ':' + field
}

function hasNumberDraft(drafts: Record<string, string>, key: string): boolean {
  return Object.prototype.hasOwnProperty.call(drafts, key)
}

function integerText(value: number | undefined, blankWhenZero: boolean = false): string {
  if (value === undefined || !Number.isFinite(value) || (blankWhenZero && value === 0)) {
    return ''
  }
  return String(value)
}

function parseIntegerDraft(value: string, fallback: number = 0): number {
  const text = value.trim()
  if (!text || !/^-?\d+$/.test(text)) {
    return fallback
  }
  const parsed = Number(text)
  return Number.isSafeInteger(parsed) ? parsed : fallback
}

function materializeNumberDrafts(
  doc: ErDocument,
  drafts: Record<string, string>,
): ErDocument {
  let documentChanged = false
  const rules = doc.rules.map((rule) => {
    let next = rule
    const minQuantityKey = numberDraftKey(rule.id, 'minQuantity')
    if ((rule.event === 'gift' || rule.event === 'guard') && hasNumberDraft(drafts, minQuantityKey)) {
      const minQuantity = parseIntegerDraft(drafts[minQuantityKey])
      if (next.match.minQuantity !== minQuantity) {
        next = { ...next, match: { ...next.match, minQuantity: minQuantity } }
        documentChanged = true
      }
    }

    const minAmountKey = numberDraftKey(rule.id, 'minAmount')
    if (rule.event === 'superchat' && hasNumberDraft(drafts, minAmountKey)) {
      const minAmount = parseIntegerDraft(drafts[minAmountKey])
      if (next.match.minAmount !== minAmount) {
        next = { ...next, match: { ...next.match, minAmount: minAmount } }
        documentChanged = true
      }
    }

    const actionValueKey = numberDraftKey(rule.id, 'actionValue')
    if (rule.action.type !== 'reset' && hasNumberDraft(drafts, actionValueKey)) {
      const actionValue = parseIntegerDraft(drafts[actionValueKey])
      if (next.action.value !== actionValue) {
        next = { ...next, action: { ...next.action, value: actionValue } }
        documentChanged = true
      }
    }

    return next
  })
  return documentChanged ? { ...doc, rules: rules } : doc
}

function actionValueError(action: ErAction, label: string): string | null {
  const value = action.value ?? 0
  if (action.type === 'add' || action.type === 'subtract') {
    if (!Number.isInteger(value) || value <= 0) {
      return label + '：增加或减少的数值必须是大于 0 的整数'
    }
  } else if (action.type === 'multiply') {
    if (!Number.isInteger(value) || value < 2) {
      return label + '：翻倍/乘倍的倍率必须是大于等于 2 的整数'
    }
  } else if (action.type === 'set') {
    if (!Number.isInteger(value) || value === 0) {
      return label + '：设置固定值必须填写非零整数；如需归零请选择“清零”动作'
    }
  } else if (action.type !== 'reset') {
    return label + '：不支持的结果动作 ' + action.type
  }
  return null
}

// 与 internal/eventrules/validate.go 对齐的前端校验，用于禁用保存按钮与即时提示。
export function validateEditorRule(rule: ErRule, index: number): string[] {
  const errs: string[] = []
  const label = rule.title.trim() || '第 ' + (index + 1) + ' 条规则'
  if (EVENT_TABS.every((tab) => tab.id !== rule.event)) {
    errs.push(label + '：不支持的事件类型 ' + rule.event)
  }
  const uids = rule.userFilter.uids || []
  if (rule.userFilter.enabled) {
    if (uids.length === 0) {
      errs.push(label + '：开启用户匹配后至少填写一个 UID')
    }
    const seen: Record<number, boolean> = {}
    for (const uid of uids) {
      if (!Number.isInteger(uid) || uid <= 0) {
        errs.push(label + '：UID 必须是正整数')
        continue
      }
      if (seen[uid]) {
        errs.push(label + '：UID ' + uid + ' 重复')
      }
      seen[uid] = true
    }
  }
  const match = rule.match || ({} as ErMatch)
  const text = (match.text || '').trim()
  const giftName = (match.giftName || '').trim()
  if (rule.event === 'danmu') {
    if (!text) {
      errs.push(label + '：弹幕内容不能为空')
    }
    const mode = match.textMode || 'contains'
    if (mode !== 'contains' && mode !== 'exact') {
      errs.push(label + '：弹幕匹配方式无效')
    }
  } else if (rule.event === 'gift') {
    if (!giftName) {
      errs.push(label + '：礼物名称不能为空')
    }
    const minQuantity = match.minQuantity ?? 0
    if (!Number.isInteger(minQuantity) || minQuantity < 0) {
      errs.push(label + '：最低数量必须是非负整数')
    }
  } else if (rule.event === 'guard') {
    const level = match.guardLevel || 0
    if (level < 1 || level > 3) {
      errs.push(label + '：必须选择舰长、提督或总督')
    }
    const minQuantity = match.minQuantity ?? 0
    if (!Number.isInteger(minQuantity) || minQuantity < 0) {
      errs.push(label + '：最低数量必须是非负整数')
    }
  } else if (rule.event === 'superchat') {
    const minAmount = match.minAmount ?? 0
    if (!Number.isInteger(minAmount) || minAmount < 0) {
      errs.push(label + '：最低金额必须是非负整数')
    }
  } else if (rule.event === 'interact') {
    const kind = match.interactType || 0
    if (kind < 1 || kind > 6) {
      errs.push(label + '：必须选择互动类型')
    }
  }
  const action = rule.action || ({} as ErAction)
  const resultActionError = actionValueError(action, label)
  if (resultActionError) {
    errs.push(resultActionError)
  }
  return errs
}

export function validateEditorDocument(doc: ErDocument): string[] {
  const errs: string[] = []
  if (doc.schemaVersion !== 1) {
    errs.push('规则 schemaVersion 必须为 1')
  }
  const seen: Record<string, boolean> = {}
  doc.rules.forEach((rule, index) => {
    if (!rule.id) {
      errs.push('第 ' + (index + 1) + ' 条规则缺少 id')
    } else if (seen[rule.id]) {
      errs.push('规则 id ' + rule.id + ' 重复')
    } else {
      seen[rule.id] = true
    }
    const items = validateEditorRule(rule, index)
    for (const item of items) {
      errs.push(item)
    }
  })
  return errs
}

// UID 支持多行与逗号分隔输入，只保留正整数并去重。
export function parseUIDText(text: string): { uids: number[]; invalid: number } {
  const parts = text.split(/[\s,，、；;|]+/)
  const seen: Record<number, boolean> = {}
  const uids: number[] = []
  let invalid = 0
  for (const part of parts) {
    const item = part.trim()
    if (!item) {
      continue
    }
    if (!/^[0-9]+$/.test(item)) {
      invalid += 1
      continue
    }
    const value = Number(item)
    if (!Number.isSafeInteger(value) || value <= 0) {
      invalid += 1
      continue
    }
    if (!seen[value]) {
      seen[value] = true
      uids.push(value)
    }
  }
  return { uids: uids, invalid: invalid }
}

export function formatUIDs(uids?: number[]): string {
  return (uids || []).join('\n')
}

function isPlainRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === 'object' && value !== null && !Array.isArray(value)
}

function cleanMatchForEvent(event: string, match: ErMatch): ErMatch {
  const src = match || ({} as ErMatch)
  if (event === 'gift') {
    return { giftName: src.giftName || '', minQuantity: src.minQuantity ?? 0 }
  }
  if (event === 'guard') {
    return { guardLevel: src.guardLevel ?? 0, minQuantity: src.minQuantity ?? 0 }
  }
  if (event === 'superchat') {
    return { minAmount: src.minAmount ?? 0 }
  }
  if (event === 'interact') {
    return { interactType: src.interactType ?? 0 }
  }
  if (event === 'danmu') {
    return { text: src.text || '', textMode: src.textMode || 'contains' }
  }
  return { ...src }
}

function cleanRuleForSerialization(rule: ErRule): ErRule {
  const uids = Array.isArray(rule.userFilter?.uids)
    ? rule.userFilter.uids.filter((uid) => Number.isInteger(uid) && uid > 0)
    : []
  const userFilter: ErUserFilter = { enabled: Boolean(rule.userFilter?.enabled) }
  if (uids.length > 0) {
    userFilter.uids = uids
  }
  const actionType = rule.action?.type || 'add'
  const action: ErAction = {
    type: actionType,
    allowNegative: Boolean(rule.action?.allowNegative),
  }
  if (actionType !== 'reset') {
    action.value = rule.action?.value ?? 0
  }
  return {
    id: rule.id,
    title: rule.title || '',
    enabled: Boolean(rule.enabled),
    event: rule.event,
    userFilter: userFilter,
    match: cleanMatchForEvent(rule.event, rule.match),
    action: action,
  }
}

export function filterRulesByEvents(doc: ErDocument, events: string[]): ErDocument {
  const selected: Record<string, boolean> = {}
  events.forEach((event) => {
    selected[event] = true
  })
  return {
    schemaVersion: 1,
    rules: (doc.rules || [])
      .filter((rule) => selected[rule.event])
      .map(cleanRuleForSerialization),
  }
}

export function serializeEventRulesDocument(doc: ErDocument): string {
  const clean: ErDocument = {
    schemaVersion: 1,
    rules: (doc.rules || []).map(cleanRuleForSerialization),
  }
  return JSON.stringify(clean, null, 2) + '\n'
}

export function summarizeRulesByEvent(
  rules: ErRule[],
): Array<{ event: string; label: string; count: number }> {
  const counts: Record<string, number> = {}
  for (const rule of rules) {
    counts[rule.event] = (counts[rule.event] || 0) + 1
  }
  return EVENT_TABS.filter((tab) => (counts[tab.id] || 0) > 0).map((tab) => ({
    event: tab.id,
    label: tab.label,
    count: counts[tab.id] || 0,
  }))
}

function readOptionalIntField(
  obj: Record<string, unknown>,
  key: string,
  label: string,
  errs: string[],
): number | undefined {
  if (obj[key] === undefined) {
    return undefined
  }
  if (typeof obj[key] !== 'number' || !Number.isInteger(obj[key])) {
    errs.push(`${label}：${key} 必须是整数`)
    return undefined
  }
  return obj[key] as number
}

function readOptionalStringField(
  obj: Record<string, unknown>,
  key: string,
  label: string,
  errs: string[],
): string | undefined {
  if (obj[key] === undefined) {
    return undefined
  }
  if (typeof obj[key] !== 'string') {
    errs.push(`${label}：${key} 必须是字符串`)
    return undefined
  }
  return obj[key] as string
}

export function parseImportRulesText(text: string): { doc: ErDocument | null; errors: string[] } {
  const trimmed = text.replace(/^\uFEFF/, '').trim()
  if (!trimmed) {
    return { doc: null, errors: ['请输入或选择要导入的 JSON 规则内容'] }
  }
  let parsed: unknown
  try {
    parsed = JSON.parse(trimmed)
  } catch (error) {
    return { doc: null, errors: ['JSON 格式无效：' + formatApiError(error)] }
  }
  if (!isPlainRecord(parsed)) {
    return { doc: null, errors: ['导入 JSON 顶层必须是对象（与 rules.json 一致）'] }
  }
  if (parsed.schemaVersion !== 1) {
    return { doc: null, errors: ['规则 schemaVersion 必须为 1'] }
  }
  if (!Array.isArray(parsed.rules)) {
    return { doc: null, errors: ['导入 JSON 缺少 rules 数组'] }
  }
  if (parsed.rules.length === 0) {
    return { doc: null, errors: ['导入内容不包含任何规则'] }
  }

  const shapeErrors: string[] = []
  const normalizedRules: ErRule[] = []
  parsed.rules.forEach((rawItem, index) => {
    const label = `第 ${index + 1} 条规则`
    if (!isPlainRecord(rawItem)) {
      shapeErrors.push(`${label}必须是 JSON 对象`)
      return
    }
    const id = typeof rawItem.id === 'string' ? rawItem.id.trim() : ''
    if (rawItem.id !== undefined && typeof rawItem.id !== 'string') {
      shapeErrors.push(`${label}：id 必须是字符串`)
    }
    const title = typeof rawItem.title === 'string' ? rawItem.title : ''
    if (rawItem.title !== undefined && typeof rawItem.title !== 'string') {
      shapeErrors.push(`${label}：title 必须是字符串`)
    }
    if (typeof rawItem.enabled !== 'boolean') {
      shapeErrors.push(`${label}：enabled 必须是布尔值`)
    }
    const event = typeof rawItem.event === 'string' ? rawItem.event : ''
    if (typeof rawItem.event !== 'string') {
      shapeErrors.push(`${label}：event 必须是字符串`)
    }

    let userFilter: ErUserFilter = { enabled: false, uids: [] }
    if (!isPlainRecord(rawItem.userFilter)) {
      shapeErrors.push(`${label}：缺少 userFilter 对象`)
    } else {
      if (typeof rawItem.userFilter.enabled !== 'boolean') {
        shapeErrors.push(`${label}：userFilter.enabled 必须是布尔值`)
      }
      const uids: number[] = []
      if (rawItem.userFilter.uids !== undefined) {
        if (!Array.isArray(rawItem.userFilter.uids)) {
          shapeErrors.push(`${label}：userFilter.uids 必须是整数数组`)
        } else {
          for (const uid of rawItem.userFilter.uids) {
            if (typeof uid !== 'number' || !Number.isInteger(uid)) {
              shapeErrors.push(`${label}：userFilter.uids 中存在非整数项`)
            } else {
              uids.push(uid)
            }
          }
        }
      }
      userFilter = { enabled: Boolean(rawItem.userFilter.enabled), uids: uids }
    }

    let match: ErMatch = {}
    if (!isPlainRecord(rawItem.match)) {
      shapeErrors.push(`${label}：缺少 match 对象`)
    } else {
      const m = rawItem.match
      match = {
        text: readOptionalStringField(m, 'text', label, shapeErrors),
        textMode: readOptionalStringField(m, 'textMode', label, shapeErrors),
        giftName: readOptionalStringField(m, 'giftName', label, shapeErrors),
        minQuantity: readOptionalIntField(m, 'minQuantity', label, shapeErrors),
        guardLevel: readOptionalIntField(m, 'guardLevel', label, shapeErrors),
        minAmount: readOptionalIntField(m, 'minAmount', label, shapeErrors),
        interactType: readOptionalIntField(m, 'interactType', label, shapeErrors),
      }
    }

    let action: ErAction = { type: 'add', allowNegative: false }
    if (!isPlainRecord(rawItem.action)) {
      shapeErrors.push(`${label}：缺少 action 对象`)
    } else {
      const a = rawItem.action
      if (typeof a.type !== 'string') {
        shapeErrors.push(`${label}：action.type 必须是字符串`)
      }
      if (a.allowNegative !== undefined && typeof a.allowNegative !== 'boolean') {
        shapeErrors.push(`${label}：action.allowNegative 必须是布尔值`)
      }
      const value = readOptionalIntField(a, 'value', label, shapeErrors)
      action = {
        type: typeof a.type === 'string' ? a.type : '',
        value: value,
        allowNegative: Boolean(a.allowNegative),
      }
    }

    normalizedRules.push(
      cleanRuleForSerialization({
        id: id,
        title: title,
        enabled: Boolean(rawItem.enabled),
        event: event,
        userFilter: userFilter,
        match: match,
        action: action,
      }),
    )
  })

  if (shapeErrors.length > 0) {
    return { doc: null, errors: shapeErrors }
  }

  const doc: ErDocument = { schemaVersion: 1, rules: normalizedRules }
  const validationErrors = validateEditorDocument(doc)
  if (validationErrors.length > 0) {
    return { doc: null, errors: validationErrors }
  }
  return { doc: doc, errors: [] }
}

export function mergeImportedRules(
  current: ErDocument,
  imported: ErDocument,
  mode: ImportRuleMode,
  allocId: () => string = newRuleId,
): ErDocument {
  const importedClean = (imported.rules || []).map(cleanRuleForSerialization)
  if (mode === 'replace-all') {
    return {
      schemaVersion: 1,
      rules: importedClean,
    }
  }

  const importedEvents: Record<string, boolean> = {}
  importedClean.forEach((rule) => {
    importedEvents[rule.event] = true
  })

  const baseRules =
    mode === 'replace-events'
      ? (current.rules || [])
          .filter((rule) => !importedEvents[rule.event])
          .map(cleanRuleForSerialization)
      : (current.rules || []).map(cleanRuleForSerialization)

  const usedIds: Record<string, boolean> = {}
  baseRules.forEach((rule) => {
    if (rule.id) {
      usedIds[rule.id] = true
    }
  })

  const appended = importedClean.map((rule) => {
    let nextId = rule.id || allocId()
    while (usedIds[nextId]) {
      nextId = allocId()
    }
    usedIds[nextId] = true
    return { ...rule, id: nextId }
  })

  return {
    schemaVersion: 1,
    rules: baseRules.concat(appended),
  }
}

function moveRuleTab(
  event: ReactKeyboardEvent<HTMLButtonElement>,
  onChange: (tab: string) => void,
) {
  if (!['ArrowLeft', 'ArrowRight', 'Home', 'End'].includes(event.key)) return
  const tabs = Array.from(
    event.currentTarget.parentElement?.querySelectorAll<HTMLButtonElement>('[role="tab"]') || [],
  )
  const current = tabs.indexOf(event.currentTarget)
  if (current < 0 || tabs.length === 0) return
  const next =
    event.key === 'Home'
      ? 0
      : event.key === 'End'
        ? tabs.length - 1
        : event.key === 'ArrowLeft'
          ? (current - 1 + tabs.length) % tabs.length
          : (current + 1) % tabs.length
  const target = tabs[next]
  const value = target.dataset.tab
  if (!value) return
  event.preventDefault()
  target.focus()
  onChange(value)
}

function ruleAutoName(rule: ErRule, index: number): string {
  if (rule.title.trim()) {
    return rule.title.trim()
  }
  return (EVENT_LABELS[rule.event] || '事件') + '规则 ' + (index + 1)
}

function matchSummary(rule: ErRule): string {
  const match = rule.match || ({} as ErMatch)
  if (rule.event === 'gift') {
    return '精确匹配「' + ((match.giftName || '').trim() || '未命名礼物') + '」·数量≥' + (match.minQuantity || 0)
  }
  if (rule.event === 'guard') {
    return (GUARD_LABELS[match.guardLevel || 0] || '未选择等级') + '·数量≥' + (match.minQuantity || 0)
  }
  if (rule.event === 'superchat') {
    return '金额≥' + (match.minAmount || 0)
  }
  if (rule.event === 'interact') {
    return INTERACT_LABELS[match.interactType || 0] || '未选择互动类型'
  }
  if (rule.event === 'danmu') {
    const mode = (match.textMode || 'contains') === 'exact' ? '完全一致' : '包含'
    return '弹幕' + mode + '「' + ((match.text || '').trim() || '空') + '」'
  }
  return ''
}

function actionSummary(rule: ErRule, unit: string): string {
  const action = rule.action || ({} as ErAction)
  const value = action.value
  const suffix = unit ? ' ' + unit : ''
  if (action.type === 'add') {
    if (value === undefined || value <= 0) {
      return '未填写'
    }
    return '+' + value + suffix
  }
  if (action.type === 'subtract') {
    if (value === undefined || value <= 0) {
      return '未填写'
    }
    return '-' + value + suffix
  }
  if (action.type === 'multiply') {
    if (value === undefined || value < 2) {
      return '未填写'
    }
    return '×' + value
  }
  if (action.type === 'set') {
    if (value === undefined || value === 0) {
      return '未填写'
    }
    return '=' + value + suffix
  }
  if (action.type === 'reset') {
    return '清零'
  }
  return action.type
}

interface TestFormState {
  uid: string
  uname: string
  text: string
  quantity: string
  amount: string
  current: string
}

function defaultTestForm(rule: ErRule, defaultValue: number): TestFormState {
  const match = rule.match || ({} as ErMatch)
  return {
    uid: '123456',
    uname: '',
    text: rule.event === 'danmu' ? match.text || '' : '',
    quantity: String(Math.max(match.minQuantity || 0, 1)),
    amount: String(Math.max(match.minAmount || 0, 1)),
    current: String(defaultValue || 0),
  }
}

function useModalDialogA11y(
  open: boolean,
  busy: boolean,
  onClose: () => void,
  dialogRef: RefObject<HTMLElement>,
) {
  const returnFocusRef = useRef<HTMLElement | null>(null)
  const busyRef = useRef(busy)
  busyRef.current = busy
  const onCloseRef = useRef(onClose)
  onCloseRef.current = onClose

  useEffect(() => {
    if (!open) return
    returnFocusRef.current =
      document.activeElement instanceof HTMLElement ? document.activeElement : null
    const focusableSelector = [
      'button:not([disabled])',
      'input:not([disabled])',
      'select:not([disabled])',
      'textarea:not([disabled])',
      '[href]',
      '[tabindex]:not([tabindex="-1"])',
    ].join(',')
    const frame = window.requestAnimationFrame(() => {
      dialogRef.current?.querySelector<HTMLElement>(focusableSelector)?.focus()
    })
    const onKeyDown = (event: KeyboardEvent) => {
      if (event.key === 'Escape' && !busyRef.current) {
        event.preventDefault()
        onCloseRef.current()
        return
      }
      if (event.key !== 'Tab') return
      const surface = dialogRef.current
      if (!surface) return
      const items = Array.from(surface.querySelectorAll<HTMLElement>(focusableSelector))
      if (items.length === 0) {
        event.preventDefault()
        return
      }
      const first = items[0]
      const last = items[items.length - 1]
      if (event.shiftKey && document.activeElement === first) {
        event.preventDefault()
        last.focus()
      } else if (!event.shiftKey && document.activeElement === last) {
        event.preventDefault()
        first.focus()
      }
    }
    document.addEventListener('keydown', onKeyDown)
    return () => {
      window.cancelAnimationFrame(frame)
      document.removeEventListener('keydown', onKeyDown)
      returnFocusRef.current?.focus()
    }
  }, [open, dialogRef])
}

async function writeClipboardText(text: string): Promise<void> {
  try {
    const ok = await ClipboardSetText(text)
    if (ok) {
      return
    }
  } catch {
    // 尝试浏览器 Clipboard API 回退
  }
  if (navigator.clipboard && typeof navigator.clipboard.writeText === 'function') {
    await navigator.clipboard.writeText(text)
    return
  }
  throw new Error('写入剪贴板失败')
}

async function readClipboardText(): Promise<string> {
  try {
    return await ClipboardGetText()
  } catch {
    if (navigator.clipboard && typeof navigator.clipboard.readText === 'function') {
      return await navigator.clipboard.readText()
    }
    throw new Error('读取剪贴板失败')
  }
}

export function EventRulesEditor(props: EditorProps) {
  const pluginName = props.pluginName
  const initial = props.initial
  const onNotice = props.onNotice
  const onDirtyChange = props.onDirtyChange
  const onViewSync = props.onViewSync
  const onViewSyncRef = useRef(onViewSync)
  onViewSyncRef.current = onViewSync
  const [meta, setMeta] = useState({
    available: initial.available,
    path: initial.path,
    resultTitle: initial.resultTitle,
    resultUnit: initial.resultUnit,
    defaultValue: initial.defaultValue,
  })
  const [draft, setDraft] = useState<ErDocument>(() => normalizeDoc(initial.draft))
  const [serverErrors, setServerErrors] = useState<string[]>(initial.errors || [])
  const [serverWarnings, setServerWarnings] = useState<string[]>(initial.warnings || [])
  const [dirty, setDirty] = useState(Boolean(initial.dirty))
  const [draftSavedAt, setDraftSavedAt] = useState(initial.draftSavedAt || '')
  const [activeEvent, setActiveEvent] = useState('gift')
  const [expanded, setExpanded] = useState<Record<string, boolean>>({})
  const [uidTexts, setUidTexts] = useState<Record<string, string>>({})
  // 输入期间保留原始字符串，失焦、保存或应用时再写回整数值。
  const [numberDrafts, setNumberDrafts] = useState<Record<string, string>>({})
  const [dragId, setDragId] = useState<string | null>(null)
  const [armedDelete, setArmedDelete] = useState<string | null>(null)
  const [autoState, setAutoState] = useState<'idle' | 'saving' | 'saved' | 'error'>('idle')
  const [applyBusy, setApplyBusy] = useState(false)
  const [reloadBusy, setReloadBusy] = useState(false)
  const [saveBusy, setSaveBusy] = useState(false)
  const [testRuleId, setTestRuleId] = useState<string | null>(null)
  const [testForm, setTestForm] = useState<TestFormState>({
    uid: '',
    uname: '',
    text: '',
    quantity: '1',
    amount: '1',
    current: '0',
  })
  const [testBusy, setTestBusy] = useState(false)
  const [testResult, setTestResult] = useState<ErTestResult | null>(null)
  const [testError, setTestError] = useState('')
  const [exportOpen, setExportOpen] = useState(false)
  const [exportEvents, setExportEvents] = useState<Record<string, boolean>>({})
  const [exportBusy, setExportBusy] = useState(false)
  const [importOpen, setImportOpen] = useState(false)
  const [importText, setImportText] = useState('')
  const [importMode, setImportMode] = useState<ImportRuleMode>('merge')
  const [importBusy, setImportBusy] = useState(false)
  const [importSourceName, setImportSourceName] = useState('')
  const seqRef = useRef(0)
  const lastSavedRef = useRef(JSON.stringify(normalizeDoc(initial.draft)))
  const mountedRef = useRef(false)
  const draftRef = useRef(draft)
  draftRef.current = draft
  const numberDraftsRef = useRef(numberDrafts)
  numberDraftsRef.current = numberDrafts
  const armedTimer = useRef(0)
  const testDialogRef = useRef<HTMLFormElement>(null)
  const exportDialogRef = useRef<HTMLDivElement>(null)
  const importDialogRef = useRef<HTMLDivElement>(null)

  useEffect(() => {
    onDirtyChange?.(dirty)
  }, [dirty, onDirtyChange])

  useModalDialogA11y(Boolean(testRuleId), testBusy, () => setTestRuleId(null), testDialogRef)
  useModalDialogA11y(exportOpen, exportBusy, () => setExportOpen(false), exportDialogRef)
  useModalDialogA11y(importOpen, importBusy, () => setImportOpen(false), importDialogRef)

  const applyServerView = (view: EventRuleEditorView, adoptDraft: boolean) => {
    setMeta({
      available: view.available,
      path: view.path,
      resultTitle: view.resultTitle,
      resultUnit: view.resultUnit,
      defaultValue: view.defaultValue,
    })
    setServerErrors(view.errors || [])
    setServerWarnings(view.warnings || [])
    setDirty(Boolean(view.dirty))
    setDraftSavedAt(view.draftSavedAt || '')
    if (view.draft) {
      const next = normalizeDoc(view.draft as ErDocument)
      lastSavedRef.current = JSON.stringify(next)
      if (adoptDraft) {
        setDraft(next)
      }
    }
    onViewSyncRef.current?.(view)
  }

  const flushDraft = async (doc: ErDocument, seq: number): Promise<boolean> => {
    setAutoState('saving')
    try {
      const view = (await SaveEventRuleDraft(pluginName, toWailsDocument(doc))) as unknown as EventRuleEditorView
      if (seqRef.current !== seq) {
        return false
      }
      applyServerView(view, true)
      setUidTexts({})
      setAutoState('saved')
      return true
    } catch (error) {
      if (seqRef.current !== seq) {
        return false
      }
      setAutoState('error')
      onNotice(formatApiError(error), 'error')
      return false
    }
  }

  // 草稿改动 debounce 自动保存，跨重启由后端落盘负责。
  useEffect(() => {
    if (!mountedRef.current) {
      mountedRef.current = true
      return
    }
    if (!meta.available) {
      return
    }
    const snapshot = JSON.stringify(draft)
    if (snapshot === lastSavedRef.current) {
      return
    }
    const seq = seqRef.current + 1
    seqRef.current = seq
    const timer = window.setTimeout(() => {
      void flushDraft(draftRef.current, seq)
    }, 800)
    return () => window.clearTimeout(timer)
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [draft])

  // 切走时把未落盘的改动补存一次，不阻塞卸载。
  useEffect(() => {
    return () => {
      window.clearTimeout(armedTimer.current)
      const current = materializeNumberDrafts(draftRef.current, numberDraftsRef.current)
      const snapshot = JSON.stringify(current)
      if (snapshot !== lastSavedRef.current) {
        void SaveEventRuleDraft(pluginName, toWailsDocument(current)).catch((error) => {
          onNotice(`离开页面前补存规则失败：${formatApiError(error)}`, 'error')
        })
      }
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [pluginName])

  const visibleRules = draft.rules
    .map((rule, index) => ({ rule: rule, index: index }))
    .filter((item) => item.rule.event === activeEvent)
  const localErrors = validateEditorDocument(draft)

  const updateRule = (id: string, mutate: (rule: ErRule) => ErRule) => {
    setDraft((prev) => ({
      schemaVersion: prev.schemaVersion || 1,
      rules: prev.rules.map((item) => (item.id === id ? mutate(item) : item)),
    }))
  }

  const setMatch = (id: string, patch: Partial<ErMatch>) => {
    updateRule(id, (rule) => ({ ...rule, match: { ...rule.match, ...patch } }))
  }

  const setAction = (id: string, patch: Partial<ErAction>) => {
    updateRule(id, (rule) => ({ ...rule, action: { ...rule.action, ...patch } }))
  }

  const numberFieldValue = (
    ruleID: string,
    field: RuleNumberField,
    value: number | undefined,
    blankWhenZero: boolean = false,
  ): string => {
    const key = numberDraftKey(ruleID, field)
    return hasNumberDraft(numberDrafts, key)
      ? numberDrafts[key]
      : integerText(value, blankWhenZero)
  }

  const changeNumberDraft = (ruleID: string, field: RuleNumberField, value: string) => {
    const key = numberDraftKey(ruleID, field)
    setNumberDrafts((prev) => ({ ...prev, [key]: value }))
  }

  const commitNumberDraft = (
    ruleID: string,
    field: RuleNumberField,
    commit: (value: number) => void,
  ) => {
    const key = numberDraftKey(ruleID, field)
    if (!hasNumberDraft(numberDraftsRef.current, key)) {
      return
    }
    commit(parseIntegerDraft(numberDraftsRef.current[key]))
    setNumberDrafts((prev) => {
      const next = { ...prev }
      delete next[key]
      return next
    })
  }

  const clearRuleNumberDrafts = (ruleID: string) => {
    const prefix = ruleID + ':'
    setNumberDrafts((prev) => {
      const next: Record<string, string> = {}
      Object.keys(prev).forEach((key) => {
        if (!key.startsWith(prefix)) {
          next[key] = prev[key]
        }
      })
      return next
    })
  }

  const groupIndices = (event: string): number[] => {
    const out: number[] = []
    draft.rules.forEach((rule, index) => {
      if (rule.event === event) {
        out.push(index)
      }
    })
    return out
  }

  const reorderGroup = (event: string, order: number[]) => {
    setDraft((prev) => {
      const group = order.map((i) => prev.rules[i])
      let cursor = 0
      const next = prev.rules.map((rule) => {
        if (rule.event !== event) {
          return rule
        }
        const item = group[cursor]
        cursor += 1
        return item
      })
      return { schemaVersion: prev.schemaVersion || 1, rules: next }
    })
  }

  const moveRule = (id: string, direction: -1 | 1) => {
    const target = draft.rules.find((item) => item.id === id)
    if (!target) {
      return
    }
    const order = groupIndices(target.event)
    const pos = order.findIndex((i) => draft.rules[i].id === id)
    const swap = pos + direction
    if (pos < 0 || swap < 0 || swap >= order.length) {
      return
    }
    const next = order.slice()
    next[pos] = order[swap]
    next[swap] = order[pos]
    reorderGroup(target.event, next)
  }

  const dropOn = (targetId: string) => {
    const source = dragId ? draft.rules.find((item) => item.id === dragId) : undefined
    const target = draft.rules.find((item) => item.id === targetId)
    setDragId(null)
    if (!source || !target || source.id === target.id || source.event !== target.event) {
      return
    }
    const sourceIndex = draft.rules.findIndex((item) => item.id === source.id)
    const order = groupIndices(source.event).filter((i) => i !== sourceIndex)
    const targetPos = order.findIndex((i) => draft.rules[i].id === target.id)
    order.splice(targetPos < 0 ? order.length : targetPos, 0, sourceIndex)
    reorderGroup(source.event, order)
  }

  const toggleExpand = (id: string) => {
    setExpanded((prev) => {
      const next = { ...prev }
      if (next[id]) {
        delete next[id]
      } else {
        next[id] = true
      }
      return next
    })
  }

  const addRule = () => {
    const rule: ErRule = {
      id: newRuleId(),
      title: '',
      enabled: false,
      event: activeEvent,
      userFilter: { enabled: false, uids: [] },
      match:
        activeEvent === 'gift'
          ? { giftName: '', minQuantity: 1 }
          : activeEvent === 'guard'
            ? { guardLevel: 1, minQuantity: 1 }
            : activeEvent === 'superchat'
              ? { minAmount: 0 }
              : activeEvent === 'interact'
                ? { interactType: 2 }
                : { text: '', textMode: 'contains' },
      action: { type: 'add', allowNegative: false },
    }
    setDraft((prev) => ({
      schemaVersion: prev.schemaVersion || 1,
      rules: prev.rules.concat([rule]),
    }))
    setExpanded((prev) => ({ ...prev, [rule.id]: true }))
  }

  const copyRule = (id: string) => {
    const source = draft.rules.find((item) => item.id === id)
    if (!source) {
      return
    }
    const clone: ErRule = {
      ...source,
      id: newRuleId(),
      title: (source.title.trim() || '规则') + ' 副本',
      userFilter: { enabled: source.userFilter.enabled, uids: (source.userFilter.uids || []).slice() },
      match: { ...source.match },
      action: { ...source.action },
    }
    setDraft((prev) => {
      const at = prev.rules.findIndex((item) => item.id === id)
      const rules = prev.rules.slice()
      rules.splice(at + 1, 0, clone)
      return { schemaVersion: prev.schemaVersion || 1, rules: rules }
    })
    onNotice('已复制规则，可在同分页内拖拽调整顺序', 'info')
  }

  // 两步删除：首次点击进入待确认态，2.6 秒内再次点击才真正删除。
  const deleteRule = (id: string) => {
    if (armedDelete !== id) {
      setArmedDelete(id)
      window.clearTimeout(armedTimer.current)
      armedTimer.current = window.setTimeout(() => setArmedDelete(null), 2600)
      return
    }
    window.clearTimeout(armedTimer.current)
    setArmedDelete(null)
    setDraft((prev) => ({
      schemaVersion: prev.schemaVersion || 1,
      rules: prev.rules.filter((item) => item.id !== id),
    }))
    clearRuleNumberDrafts(id)
    setExpanded((prev) => {
      const next = { ...prev }
      delete next[id]
      return next
    })
  }

  // 单卡保存：校验通过才允许点击，成功后折叠并立即同步一次草稿。
  const saveRuleCard = (id: string) => {
    const prepared = materializeNumberDrafts(draftRef.current, numberDraftsRef.current)
    const at = prepared.rules.findIndex((item) => item.id === id)
    if (at < 0) {
      return
    }
    const errs = validateEditorRule(prepared.rules[at], at)
    if (errs.length > 0) {
      setDraft(prepared)
      setNumberDrafts({})
      onNotice(errs[0], 'error')
      return
    }
    const next: ErDocument = {
      schemaVersion: prepared.schemaVersion || 1,
      rules: prepared.rules,
    }
    setDraft(next)
    setNumberDrafts({})
    setExpanded((prev) => {
      const next = { ...prev }
      delete next[id]
      return next
    })
    setSaveBusy(true)
    const seq = seqRef.current + 1
    seqRef.current = seq
    void flushDraft(next, seq).then((saved) => {
      setSaveBusy(false)
      if (saved) {
        onNotice('规则已保存为草稿', 'success')
      }
    })
  }

  const reloadEditor = async () => {
    setReloadBusy(true)
    try {
      const view = (await GetEventRuleEditor(pluginName)) as unknown as EventRuleEditorView
      applyServerView(view, true)
      setExpanded({})
      setUidTexts({})
      setNumberDrafts({})
      onNotice('事件规则已重新载入', 'success')
    } catch (error) {
      onNotice(formatApiError(error), 'error')
    } finally {
      setReloadBusy(false)
    }
  }

  const locateRuleFromError = (message: string): string | null => {
    const indexed = message.match(/第\s*(\d+)\s*条规则/)
    if (indexed) {
      const at = Number(indexed[1]) - 1
      const hit = draft.rules[at]
      if (hit) {
        return hit.id
      }
    }
    const titled = draft.rules
      .map((rule, index) => ({ rule: rule, index: index }))
      .filter((item) => item.rule.title.trim() && message.indexOf(item.rule.title.trim()) >= 0)
    if (titled.length > 0) {
      return titled[0].rule.id
    }
    return null
  }

  // 应用规则：一次提交全部 draft，失败时定位到相关规则并提示。
  const applyAll = async () => {
    const prepared = materializeNumberDrafts(draftRef.current, numberDraftsRef.current)
    const invalidIndex = prepared.rules.findIndex(
      (rule, index) => validateEditorRule(rule, index).length > 0,
    )
    if (invalidIndex >= 0) {
      const invalid = prepared.rules[invalidIndex]
      setDraft(prepared)
      setNumberDrafts({})
      setActiveEvent(invalid.event)
      setExpanded((prev) => ({ ...prev, [invalid.id]: true }))
      onNotice(validateEditorRule(invalid, invalidIndex)[0], 'error')
      return
    }
    setDraft(prepared)
    setNumberDrafts({})
    setApplyBusy(true)
    try {
      const view = (await ApplyEventRules(pluginName, toWailsDocument(prepared))) as unknown as EventRuleEditorView
      applyServerView(view, true)
      setExpanded({})
      setUidTexts({})
      onNotice('事件规则已应用', 'success')
    } catch (error) {
      const message = formatApiError(error)
      const hit = locateRuleFromError(message)
      if (hit) {
        const target = draft.rules.find((item) => item.id === hit)
        if (target) {
          setActiveEvent(target.event)
          setExpanded((prev) => ({ ...prev, [hit]: true }))
        }
      }
      try {
        const view = (await GetEventRuleEditor(pluginName)) as unknown as EventRuleEditorView
        applyServerView(view, false)
      } catch (refreshError) {
        onNotice(formatApiError(refreshError), 'error')
      }
      onNotice(message, 'error')
    } finally {
      setApplyBusy(false)
    }
  }

  const openTest = (id: string) => {
    const prepared = materializeNumberDrafts(draftRef.current, numberDraftsRef.current)
    const rule = prepared.rules.find((item) => item.id === id)
    if (!rule) {
      return
    }
    setDraft(prepared)
    setNumberDrafts({})
    setTestRuleId(id)
    setTestForm(defaultTestForm(rule, meta.defaultValue))
    setTestResult(null)
    setTestError('')
  }

  const normalizeTestNumber = (
    field: 'quantity' | 'amount' | 'current',
    minimum: number = Number.NEGATIVE_INFINITY,
  ) => {
    setTestForm((prev) => {
      const value = Math.max(minimum, parseIntegerDraft(prev[field]))
      return { ...prev, [field]: String(value) }
    })
  }

  const normalizeTestUID = () => {
    setTestForm((prev) => {
      const text = prev.uid.trim()
      if (!/^\d+$/.test(text)) {
        return prev
      }
      const uid = Number(text)
      return Number.isSafeInteger(uid) && uid > 0 ? { ...prev, uid: String(uid) } : prev
    })
  }

  const runTest = async () => {
    const rule = draft.rules.find((item) => item.id === testRuleId)
    if (!rule) {
      return
    }
    const uid = Number(testForm.uid)
    const quantity = parseIntegerDraft(testForm.quantity)
    const amount = parseIntegerDraft(testForm.amount)
    const current = parseIntegerDraft(testForm.current)
    if (!Number.isInteger(uid) || uid <= 0) {
      setTestError('UID 必须是正整数')
      return
    }
    setTestForm((prev) => ({
      ...prev,
      uid: String(uid),
      quantity: String(Math.max(0, quantity)),
      amount: String(Math.max(0, amount)),
      current: String(current),
    }))
    const input: ErTestInput = {
      uid: uid,
      uname: testForm.uname.trim() || undefined,
      text: testForm.text,
      giftName: rule.match.giftName || undefined,
      blindGiftName: rule.match.giftName || undefined,
      quantity: Math.max(0, quantity),
      guardLevel: rule.match.guardLevel || undefined,
      amount: Math.max(0, amount),
      interactType: rule.match.interactType || undefined,
      current: current,
    }
    setTestBusy(true)
    setTestError('')
    try {
      const result = (await TestEventRule(
        pluginName,
        eventrules.Rule.createFrom(rule),
        eventrules.TestInput.createFrom(input),
      )) as unknown as ErTestResult
      setTestResult(result)
    } catch (error) {
      setTestError(formatApiError(error))
    } finally {
      setTestBusy(false)
    }
  }

  const changeRuleActionType = (ruleID: string, nextType: string) => {
    const key = numberDraftKey(ruleID, 'actionValue')
    const hasDraft = hasNumberDraft(numberDraftsRef.current, key)
    const draftVal = hasDraft ? parseIntegerDraft(numberDraftsRef.current[key]) : undefined
    if (hasDraft) {
      setNumberDrafts((prev) => {
        const next = { ...prev }
        delete next[key]
        return next
      })
    }
    updateRule(ruleID, (current) => {
      const baseValue = draftVal !== undefined ? draftVal : current.action.value
      const nextAction: ErAction = { ...current.action, type: nextType }
      if (nextType === 'multiply') {
        nextAction.value = baseValue !== undefined && baseValue >= 2 ? baseValue : 2
      } else if (baseValue !== undefined) {
        nextAction.value = baseValue
      }
      return { ...current, action: nextAction }
    })
  }

  const openExportModal = () => {
    const prepared = materializeNumberDrafts(draftRef.current, numberDraftsRef.current)
    setDraft(prepared)
    setNumberDrafts({})
    const nonEmpty: Record<string, boolean> = {}
    let hasAny = false
    EVENT_TABS.forEach((tab) => {
      const has = prepared.rules.some((rule) => rule.event === tab.id)
      nonEmpty[tab.id] = has
      if (has) {
        hasAny = true
      }
    })
    if (!hasAny) {
      EVENT_TABS.forEach((tab) => {
        nonEmpty[tab.id] = true
      })
    }
    setExportEvents(nonEmpty)
    setExportOpen(true)
  }

  const selectExportPreset = (preset: 'all' | 'current' | 'nonempty') => {
    const next: Record<string, boolean> = {}
    EVENT_TABS.forEach((tab) => {
      if (preset === 'all') {
        next[tab.id] = true
      } else if (preset === 'current') {
        next[tab.id] = tab.id === activeEvent
      } else {
        next[tab.id] = draft.rules.some((rule) => rule.event === tab.id)
      }
    })
    setExportEvents(next)
  }

  const copyExportedRules = async () => {
    const selected = EVENT_TABS.filter((tab) => exportEvents[tab.id]).map((tab) => tab.id)
    const filtered = filterRulesByEvents(draftRef.current, selected)
    if (filtered.rules.length === 0) {
      onNotice('请至少选择 1 个包含规则的事件分类', 'error')
      return
    }
    const errs = validateEditorDocument(filtered)
    if (errs.length > 0) {
      onNotice(errs[0], 'error')
      return
    }
    setExportBusy(true)
    try {
      await writeClipboardText(serializeEventRulesDocument(filtered))
      onNotice(`已复制 ${filtered.rules.length} 条规则 JSON 到剪贴板`, 'success')
      setExportOpen(false)
    } catch (error) {
      onNotice(formatApiError(error), 'error')
    } finally {
      setExportBusy(false)
    }
  }

  const saveExportedRulesFile = async () => {
    const selected = EVENT_TABS.filter((tab) => exportEvents[tab.id]).map((tab) => tab.id)
    const filtered = filterRulesByEvents(draftRef.current, selected)
    if (filtered.rules.length === 0) {
      onNotice('请至少选择 1 个包含规则的事件分类', 'error')
      return
    }
    const errs = validateEditorDocument(filtered)
    if (errs.length > 0) {
      onNotice(errs[0], 'error')
      return
    }
    setExportBusy(true)
    try {
      const savedPath = await ExportEventRulesFile(pluginName, toWailsDocument(filtered))
      if (!savedPath) {
        return
      }
      onNotice(`已导出 ${filtered.rules.length} 条规则到文件：${savedPath}`, 'success')
      setExportOpen(false)
    } catch (error) {
      onNotice(formatApiError(error), 'error')
    } finally {
      setExportBusy(false)
    }
  }

  const openImportModal = () => {
    setImportText('')
    setImportMode('merge')
    setImportSourceName('')
    setImportOpen(true)
  }

  const pickImportFile = async () => {
    setImportBusy(true)
    try {
      const picked = await PickEventRulesImportFile(pluginName)
      if (picked.cancelled) {
        return
      }
      setImportText(picked.content)
      setImportSourceName(picked.path)
      onNotice('已载入规则文件，请确认导入方式后导入草稿', 'info')
    } catch (error) {
      onNotice(formatApiError(error), 'error')
    } finally {
      setImportBusy(false)
    }
  }

  const pasteImportFromClipboard = async () => {
    setImportBusy(true)
    try {
      const text = await readClipboardText()
      if (!text.trim()) {
        onNotice('剪贴板中没有文本内容', 'info')
        return
      }
      setImportText(text)
      setImportSourceName('剪贴板文本')
    } catch (error) {
      onNotice(formatApiError(error), 'error')
    } finally {
      setImportBusy(false)
    }
  }

  const confirmImportToDraft = async () => {
    const parsed = parseImportRulesText(importText)
    if (!parsed.doc) {
      onNotice(parsed.errors[0] || '导入内容校验失败', 'error')
      return
    }
    const prepared = materializeNumberDrafts(draftRef.current, numberDraftsRef.current)
    const merged = mergeImportedRules(prepared, parsed.doc, importMode)
    const seq = seqRef.current + 1
    seqRef.current = seq
    setImportBusy(true)
    try {
      const view = (await SaveEventRuleDraft(pluginName, toWailsDocument(merged))) as unknown as EventRuleEditorView
      applyServerView(view, true)
      setExpanded({})
      setUidTexts({})
      setNumberDrafts({})
      setAutoState('saved')
      setImportOpen(false)
      if (!parsed.doc.rules.some((rule) => rule.event === activeEvent) && parsed.doc.rules.length > 0) {
        setActiveEvent(parsed.doc.rules[0].event)
      }
      onNotice(
        `已将 ${parsed.doc.rules.length} 条规则导入草稿，确认无误后请点击「应用规则」生效`,
        'success',
      )
    } catch (error) {
      onNotice(`导入草稿失败：${formatApiError(error)}`, 'error')
    } finally {
      setImportBusy(false)
    }
  }

  if (!meta.available) {
    return <div className="empty-inline">该插件未声明事件规则编辑器</div>
  }
  const testRule = draft.rules.find((item) => item.id === testRuleId) || null
  const testRuleIndex = testRule ? draft.rules.indexOf(testRule) : -1
  const selectedExportEvents = EVENT_TABS.filter((tab) => exportEvents[tab.id]).map((tab) => tab.id)
  const exportPreviewDoc = filterRulesByEvents(draft, selectedExportEvents)
  const exportValidationErrors =
    exportPreviewDoc.rules.length > 0 ? validateEditorDocument(exportPreviewDoc) : []
  const importParsed = importOpen ? parseImportRulesText(importText) : { doc: null, errors: [] }
  const importSummary = importParsed.doc ? summarizeRulesByEvent(importParsed.doc.rules) : []
  const importEventLabels = importSummary.map((item) => item.label).join('、')
  const autoText =
    autoState === 'saving' ? '草稿同步中…' : autoState === 'error' ? '草稿同步失败，稍后会重试' : '草稿改动会自动保存'

  return (
    <div className="er-wrap">
      <section className="work-panel" data-tour-id="er-header-panel">
        <div className="panel-heading">
          <div>
            <h3>事件规则{meta.resultTitle ? ' · ' + meta.resultTitle : ''}</h3>
            <p>
              规则按顺序逐条判定，命中即按动作计分
              {meta.path ? ' · 文件 ' + meta.path : ''}
            </p>
          </div>
          {dirty ? (
            <span className="er-dirty">有未应用改动</span>
          ) : (
            <span className="er-clean">已与生效规则一致</span>
          )}
        </div>
        <div className="er-meta">
          <div className="er-meta-item">
            <span>结果字段</span>
            <strong>{meta.resultTitle || '—'}</strong>
          </div>
          <div className="er-meta-item">
            <span>单位</span>
            <strong>{meta.resultUnit || '—'}</strong>
          </div>
          <div className="er-meta-item">
            <span>初始值</span>
            <strong>{meta.defaultValue}</strong>
          </div>
          <div className="er-meta-item">
            <span>草稿保存</span>
            <strong>{draftSavedAt || '尚未保存'}</strong>
          </div>
        </div>
        {serverErrors.length > 0 && (
          <div className="inline-alert">
            <AlertCircle size={16} />
            <span>{serverErrors.join('；')}</span>
          </div>
        )}
        {serverWarnings.length > 0 && (
          <div className="er-warn">
            <AlertTriangle size={16} />
            <span>{serverWarnings.join('；')}</span>
          </div>
        )}
        {localErrors.length > 0 && (
          <div className="er-local-errors">
            <AlertCircle size={14} />
            <span>
              本地校验 {localErrors.length} 项未通过：{localErrors.slice(0, 3).join('；')}
              {localErrors.length > 3 ? '…' : ''}
            </span>
          </div>
        )}
        <div className="panel-footer">
          <div className="inline-status">
            <RefreshCw size={15} className={autoState === 'saving' ? 'spin' : ''} />
            <span>{autoText}</span>
          </div>
          <div className="er-foot-btns">
            <button
              className="button secondary"
              disabled={reloadBusy || applyBusy}
              onClick={openImportModal}
              type="button"
            >
              <Upload size={16} />
              导入规则
            </button>
            <button
              className="button secondary"
              disabled={reloadBusy || applyBusy}
              onClick={openExportModal}
              type="button"
            >
              <Download size={16} />
              导出规则
            </button>
            <button
              className="button secondary"
              disabled={reloadBusy}
              onClick={() => {
                void reloadEditor()
              }}
              type="button"
            >
              {reloadBusy ? <RefreshCw size={16} className="spin" /> : <RefreshCw size={16} />}
              重新载入
            </button>
            <button
              className="button primary"
              disabled={applyBusy}
              onClick={() => {
                void applyAll()
              }}
              type="button"
            >
              {applyBusy ? <RefreshCw size={16} className="spin" /> : <Send size={16} />}
              应用规则
            </button>
          </div>
        </div>
      </section>

      <section className="work-panel er-list-panel">
        <div className="er-tabs" role="tablist" data-tour-id="er-tabs-bar">
          {EVENT_TABS.map((tab) => {
            const count = draft.rules.filter((item) => item.event === tab.id).length
            return (
              <button
                aria-controls={'er-panel-' + tab.id}
                aria-selected={tab.id === activeEvent}
                key={tab.id}
                className={tab.id === activeEvent ? 'active' : ''}
                data-tab={tab.id}
                id={'er-tab-' + tab.id}
                onClick={() => setActiveEvent(tab.id)}
                onKeyDown={(event) => moveRuleTab(event, setActiveEvent)}
                role="tab"
                tabIndex={tab.id === activeEvent ? 0 : -1}
                type="button"
              >
                <span>{tab.label}</span>
                <span className="er-count">{count}</span>
              </button>
            )
          })}
          <span className="er-tabs-spacer" />
          <button className="button secondary er-add" onClick={addRule} type="button">
            <Plus size={15} />
            添加规则
          </button>
        </div>
        <div
          aria-labelledby={'er-tab-' + activeEvent}
          className="er-list"
          data-tour-id="er-rules-list"
          id={'er-panel-' + activeEvent}
          role="tabpanel"
        >
          {visibleRules.length === 0 && (
            <div className="empty-inline">该事件暂无规则，点击右上「添加规则」新建，新规则会立即展开编辑。</div>
          )}
          {visibleRules.map((item) => {
            const rule = item.rule
            const previewRule = materializeNumberDrafts(
              { schemaVersion: draft.schemaVersion, rules: [rule] },
              numberDrafts,
            ).rules[0]
            const errs = validateEditorRule(previewRule, item.index)
            const actionError =
              previewRule.action.type === 'reset'
                ? null
                : actionValueError(previewRule.action, ruleAutoName(previewRule, item.index))
            const otherErrs = actionError ? errs.filter((message) => message !== actionError) : errs
            const isOpen = Boolean(expanded[rule.id])
            const order = groupIndices(rule.event)
            const pos = order.findIndex((i) => draft.rules[i].id === rule.id)
            const isFirst = pos <= 0
            const isLast = pos < 0 || pos >= order.length - 1
            return (
              <div
                key={rule.id}
                className={'er-card' + (isOpen ? ' open' : '') + (rule.enabled ? '' : ' off')}
                draggable={!isOpen}
                onDragStart={(event) => {
                  setDragId(rule.id)
                  event.dataTransfer.effectAllowed = 'move'
                }}
                onDragEnd={() => setDragId(null)}
                onDragOver={(event) => {
                  if (dragId && dragId !== rule.id) {
                    event.preventDefault()
                  }
                }}
                onDrop={(event) => {
                  event.preventDefault()
                  dropOn(rule.id)
                }}
              >
                <div className="er-card-head" onClick={() => toggleExpand(rule.id)}>
                  <span
                    className="er-drag"
                    onClick={(event) => event.stopPropagation()}
                    title="拖拽排序"
                  >
                    <GripVertical size={15} />
                  </span>
                  <label
                    className="er-mini-switch"
                    onClick={(event) => event.stopPropagation()}
                    title={rule.enabled ? '已启用' : '已停用'}
                  >
                    <input
                      checked={rule.enabled}
                      onChange={(event) =>
                        updateRule(rule.id, (current) => ({ ...current, enabled: event.target.checked }))
                      }
                      type="checkbox"
                    />
                    <span />
                  </label>
                  <span className="er-title" title={ruleAutoName(rule, item.index)}>
                    {ruleAutoName(rule, item.index)}
                  </span>
                  {!isOpen && (
                    <span className="er-summary">
                      {matchSummary(previewRule)} ·{' '}
                      {ACTION_LABELS[previewRule.action.type] || previewRule.action.type}{' '}
                      {actionSummary(previewRule, meta.resultUnit)}
                    </span>
                  )}
                  {errs.length > 0 && (
                    <span className="er-err-badge" title={errs.join('；')}>
                      <AlertCircle size={13} />
                      {errs.length}
                    </span>
                  )}
                  <span className="er-head-btns" onClick={(event) => event.stopPropagation()}>
                    <button title="测试此规则" onClick={() => openTest(rule.id)} type="button">
                      <FlaskConical size={15} />
                    </button>
                    <button title="复制" onClick={() => copyRule(rule.id)} type="button">
                      <Copy size={15} />
                    </button>
                    <button
                      disabled={isFirst}
                      onClick={() => moveRule(rule.id, -1)}
                      title="上移"
                      type="button"
                    >
                      <ChevronUp size={15} />
                    </button>
                    <button
                      disabled={isLast}
                      onClick={() => moveRule(rule.id, 1)}
                      title="下移"
                      type="button"
                    >
                      <ChevronDown size={15} />
                    </button>
                    <button
                      className={armedDelete === rule.id ? 'armed' : ''}
                      onClick={() => deleteRule(rule.id)}
                      title={armedDelete === rule.id ? '再次点击确认删除' : '删除'}
                      type="button"
                    >
                      <Trash2 size={15} />
                    </button>
                    {isOpen ? <ChevronDown size={16} /> : <ChevronRight size={16} />}
                  </span>
                </div>                {isOpen && (
                  <div className="er-body">
                    <div className="er-field">
                      <div className="er-label">
                        <label htmlFor={'er-title-' + rule.id}>规则标题</label>
                        <span className="er-hint">可编辑，留空则自动编号</span>
                      </div>
                      <input
                        className="er-input"
                        id={'er-title-' + rule.id}
                        maxLength={60}
                        onChange={(event) =>
                          updateRule(rule.id, (current) => ({ ...current, title: event.target.value }))
                        }
                        placeholder={(EVENT_LABELS[rule.event] || '事件') + '规则 ' + (item.index + 1)}
                        value={rule.title}
                      />
                    </div>

                    {rule.event === 'gift' && (
                      <div className="er-row2">
                        <div className="er-field">
                          <div className="er-label">
                            <label>礼物名称（精确匹配）</label>
                          </div>
                          <input
                            className="er-input"
                            maxLength={60}
                            onChange={(event) => setMatch(rule.id, { giftName: event.target.value })}
                            placeholder="例如：小心心"
                            value={rule.match.giftName || ''}
                          />
                        </div>
                        <div className="er-field">
                          <div className="er-label">
                            <label htmlFor={'er-gift-min-quantity-' + rule.id}>最低数量</label>
                          </div>
                          <input
                            aria-describedby={'er-gift-min-quantity-hint-' + rule.id}
                            className="er-input"
                            id={'er-gift-min-quantity-' + rule.id}
                            inputMode="numeric"
                            min={0}
                            onChange={(event) =>
                              changeNumberDraft(rule.id, 'minQuantity', event.target.value)
                            }
                            onBlur={() =>
                              commitNumberDraft(rule.id, 'minQuantity', (value) =>
                                setMatch(rule.id, { minQuantity: value }),
                              )
                            }
                            step={1}
                            type="number"
                            value={numberFieldValue(rule.id, 'minQuantity', rule.match.minQuantity)}
                          />
                          <div className="er-hint" id={'er-gift-min-quantity-hint-' + rule.id}>
                            0 表示不限制数量
                          </div>
                        </div>
                      </div>
                    )}

                    {rule.event === 'guard' && (
                      <div className="er-row2">
                        <div className="er-field">
                          <div className="er-label">
                            <label>舰队等级</label>
                          </div>
                          <select
                            className="er-select"
                            onChange={(event) =>
                              setMatch(rule.id, { guardLevel: Number(event.target.value) || 0 })
                            }
                            value={rule.match.guardLevel || 0}
                          >
                            <option value={0}>请选择</option>
                            <option value={1}>总督</option>
                            <option value={2}>提督</option>
                            <option value={3}>舰长</option>
                          </select>
                        </div>
                        <div className="er-field">
                          <div className="er-label">
                            <label htmlFor={'er-guard-min-quantity-' + rule.id}>最低数量</label>
                          </div>
                          <input
                            aria-describedby={'er-guard-min-quantity-hint-' + rule.id}
                            className="er-input"
                            id={'er-guard-min-quantity-' + rule.id}
                            inputMode="numeric"
                            min={0}
                            onChange={(event) =>
                              changeNumberDraft(rule.id, 'minQuantity', event.target.value)
                            }
                            onBlur={() =>
                              commitNumberDraft(rule.id, 'minQuantity', (value) =>
                                setMatch(rule.id, { minQuantity: value }),
                              )
                            }
                            step={1}
                            type="number"
                            value={numberFieldValue(rule.id, 'minQuantity', rule.match.minQuantity)}
                          />
                          <div className="er-hint" id={'er-guard-min-quantity-hint-' + rule.id}>
                            0 表示不限制数量
                          </div>
                        </div>
                      </div>
                    )}

                    {rule.event === 'superchat' && (
                      <div className="er-field">
                        <div className="er-label">
                          <label htmlFor={'er-superchat-min-amount-' + rule.id}>最低金额（元）</label>
                          <span className="er-hint" id={'er-superchat-min-amount-hint-' + rule.id}>
                            0 表示任意金额
                          </span>
                        </div>
                        <input
                          aria-describedby={'er-superchat-min-amount-hint-' + rule.id}
                          className="er-input"
                          id={'er-superchat-min-amount-' + rule.id}
                          inputMode="numeric"
                          min={0}
                          onChange={(event) =>
                            changeNumberDraft(rule.id, 'minAmount', event.target.value)
                          }
                          onBlur={() =>
                            commitNumberDraft(rule.id, 'minAmount', (value) =>
                              setMatch(rule.id, { minAmount: value }),
                            )
                          }
                          step={1}
                          type="number"
                          value={numberFieldValue(rule.id, 'minAmount', rule.match.minAmount)}
                        />
                      </div>
                    )}

                    {rule.event === 'interact' && (
                      <div className="er-field">
                        <div className="er-label">
                          <label>互动类型</label>
                        </div>
                        <select
                          className="er-select"
                          onChange={(event) =>
                            setMatch(rule.id, { interactType: Number(event.target.value) || 0 })
                          }
                          value={rule.match.interactType || 0}
                        >
                          <option value={0}>请选择</option>
                          <option value={1}>入场</option>
                          <option value={2}>关注</option>
                          <option value={3}>分享</option>
                          <option value={4}>特别关注</option>
                          <option value={5}>互相关注</option>
                          <option value={6}>点赞</option>
                        </select>
                      </div>
                    )}

                    {rule.event === 'danmu' && (
                      <div className="er-field">
                        <div className="er-label">
                          <label>弹幕文本</label>
                        </div>
                        <div className="er-danmu-row">
                          <input
                            className="er-input"
                            maxLength={120}
                            onChange={(event) => setMatch(rule.id, { text: event.target.value })}
                            placeholder="例如：加油"
                            value={rule.match.text || ''}
                          />
                          <select
                            className="er-select er-mode"
                            onChange={(event) => setMatch(rule.id, { textMode: event.target.value })}
                            value={rule.match.textMode || 'contains'}
                          >
                            <option value="contains">包含</option>
                            <option value="exact">完全一致</option>
                          </select>
                        </div>
                      </div>
                    )}

                    <div className="er-field">
                      <label className="er-check">
                        <input
                          checked={rule.userFilter.enabled}
                          onChange={(event) =>
                            updateRule(rule.id, (current) => ({
                              ...current,
                              userFilter: { ...current.userFilter, enabled: event.target.checked },
                            }))
                          }
                          type="checkbox"
                        />
                        仅指定用户生效
                      </label>
                      {rule.userFilter.enabled && (
                        <div>
                          <textarea
                            className="er-textarea"
                            onChange={(event) => {
                              const text = event.target.value
                              setUidTexts((prev) => ({ ...prev, [rule.id]: text }))
                              const parsed = parseUIDText(text)
                              updateRule(rule.id, (current) => ({
                                ...current,
                                userFilter: { ...current.userFilter, uids: parsed.uids },
                              }))
                            }}
                            placeholder="每行一个 UID，也可用逗号分隔，只保留正整数并去重"
                            rows={3}
                            spellCheck={false}
                            value={
                              uidTexts[rule.id] !== undefined
                                ? uidTexts[rule.id]
                                : formatUIDs(rule.userFilter.uids)
                            }
                          />
                          <div className="er-hint">
                            已识别 {(rule.userFilter.uids || []).length} 个
                            {(() => {
                              const parsed = parseUIDText(
                                uidTexts[rule.id] !== undefined
                                  ? uidTexts[rule.id]
                                  : formatUIDs(rule.userFilter.uids),
                              )
                              return parsed.invalid > 0 ? ' · ' + parsed.invalid + ' 项无效已忽略' : ''
                            })()}
                          </div>
                        </div>
                      )}
                    </div>

                    <div className="er-row2">
                      <div className="er-field">
                        <div className="er-label">
                          <label>结果动作</label>
                        </div>
                        <select
                          className="er-select"
                          onChange={(event) => changeRuleActionType(rule.id, event.target.value)}
                          value={rule.action.type}
                        >
                          <option value="add">累加</option>
                          <option value="subtract">扣减</option>
                          <option value="multiply">翻倍 / 乘倍</option>
                          <option value="set">设为固定值</option>
                          <option value="reset">清零</option>
                        </select>
                      </div>
                      {rule.action.type !== 'reset' && (
                        <div className="er-field">
                          <div className="er-label">
                            <label htmlFor={'er-action-value-' + rule.id}>
                              {rule.action.type === 'multiply'
                                ? '倍率'
                                : '数值' + (meta.resultUnit ? '（' + meta.resultUnit + '）' : '')}
                            </label>
                          </div>
                          <input
                            aria-describedby={
                              actionError
                                ? 'er-action-value-hint-' + rule.id + ' er-action-value-error-' + rule.id
                                : 'er-action-value-hint-' + rule.id
                            }
                            aria-invalid={Boolean(actionError)}
                            className="er-input"
                            id={'er-action-value-' + rule.id}
                            inputMode="numeric"
                            min={rule.action.type === 'multiply' ? 2 : undefined}
                            onChange={(event) =>
                              changeNumberDraft(rule.id, 'actionValue', event.target.value)
                            }
                            onBlur={() =>
                              commitNumberDraft(rule.id, 'actionValue', (value) =>
                                setAction(rule.id, { value: value }),
                              )
                            }
                            step={1}
                            type="number"
                            value={numberFieldValue(rule.id, 'actionValue', rule.action.value, true)}
                          />
                          <div className="er-hint" id={'er-action-value-hint-' + rule.id}>
                            {rule.action.type === 'multiply'
                              ? rule.event === 'gift' || rule.event === 'guard'
                                ? '填写大于等于 2 的整数（如 2 表示翻倍）；一次连送多个时按数量连乘（如送 2 个即 ×2×2）。'
                                : '填写大于等于 2 的整数（如 2 表示翻倍）；命中后当前数值乘以该倍率。'
                              : rule.action.type === 'set'
                                ? '填写非零整数；需要归零请选择“清零”。'
                                : '填写大于 0 的整数。'}
                          </div>
                          {actionError && (
                            <div
                              className="er-rule-errors"
                              id={'er-action-value-error-' + rule.id}
                              role="alert"
                            >
                              <AlertCircle size={14} />
                              <span>{actionError}</span>
                            </div>
                          )}
                        </div>
                      )}
                    </div>

                    <label className="er-check">
                      <input
                        checked={rule.action.allowNegative}
                        onChange={(event) => setAction(rule.id, { allowNegative: event.target.checked })}
                        type="checkbox"
                      />
                      允许扣成负数
                    </label>

                    {otherErrs.length > 0 && (
                      <div className="er-rule-errors">
                        <AlertCircle size={14} />
                        <span>{otherErrs.join('；')}</span>
                      </div>
                    )}

                    <div className="er-body-foot">
                      <button
                        className="button secondary"
                        onClick={() => openTest(rule.id)}
                        type="button"
                      >
                        <FlaskConical size={15} />
                        测试此规则
                      </button>
                      <button
                        className="button primary"
                        disabled={errs.length > 0 || saveBusy}
                        onClick={() => saveRuleCard(rule.id)}
                        title={errs.length > 0 ? '规则未通过校验，无法保存' : '保存为正式草稿'}
                        type="button"
                      >
                        <Save size={15} />
                        保存规则
                      </button>
                    </div>
                  </div>
                )}
              </div>
            )
          })}
        </div>
      </section>

      {testRule && (
        <div className="modal-backdrop" onClick={() => !testBusy && setTestRuleId(null)}>
          <form
            aria-labelledby="er-test-dialog-title"
            aria-modal="true"
            className="er-modal"
            onClick={(event) => event.stopPropagation()}
            onSubmit={(event) => {
              event.preventDefault()
              if (!testBusy) {
                void runTest()
              }
            }}
            ref={testDialogRef}
            role="dialog"
          >
            <div className="er-modal-head">
              <div>
                <strong id="er-test-dialog-title">测试此规则</strong>
                <span>{ruleAutoName(testRule, testRuleIndex)}</span>
              </div>
              <button onClick={() => setTestRuleId(null)} title="关闭" type="button">
                <X size={16} />
              </button>
            </div>
            <p className="er-modal-note">仅模拟一次计分过程，逐步展示条件结果，不改变真实状态。</p>
            <div className="er-derived">
              {testRule.event === 'gift' && <span>礼物精确匹配「{(testRule.match.giftName || '').trim() || '未命名'}」</span>}
              {testRule.event === 'guard' && (
                <span>舰队等级 {GUARD_LABELS[testRule.match.guardLevel || 0] || '未选择'}</span>
              )}
              {testRule.event === 'interact' && (
                <span>互动类型 {INTERACT_LABELS[testRule.match.interactType || 0] || '未选择'}</span>
              )}
              {testRule.event === 'danmu' && (
                <span>
                  弹幕{(testRule.match.textMode || 'contains') === 'exact' ? '完全一致' : '包含'}「
                  {(testRule.match.text || '').trim() || '空'}」
                </span>
              )}
              {testRule.event === 'superchat' && <span>最低金额 {testRule.match.minAmount || 0} 元</span>}
            </div>
            <div className="er-test-grid">
              <div className="er-field">
                <div className="er-label">
                  <label htmlFor={'er-test-uid-' + testRule.id}>UID</label>
                </div>
                <input
                  className="er-input"
                  id={'er-test-uid-' + testRule.id}
                  onChange={(event) => setTestForm((prev) => ({ ...prev, uid: event.target.value }))}
                  onBlur={normalizeTestUID}
                  placeholder="正整数"
                  value={testForm.uid}
                />
              </div>
              <div className="er-field">
                <div className="er-label">
                  <label>昵称</label>
                </div>
                <input
                  className="er-input"
                  maxLength={40}
                  onChange={(event) => setTestForm((prev) => ({ ...prev, uname: event.target.value }))}
                  placeholder="可选"
                  value={testForm.uname}
                />
              </div>
              <div className="er-field">
                <div className="er-label">
                  <label htmlFor={'er-test-quantity-' + testRule.id}>数量</label>
                </div>
                <input
                  className="er-input"
                  id={'er-test-quantity-' + testRule.id}
                  inputMode="numeric"
                  min={0}
                  onChange={(event) => setTestForm((prev) => ({ ...prev, quantity: event.target.value }))}
                  onBlur={() => normalizeTestNumber('quantity', 0)}
                  step={1}
                  type="number"
                  value={testForm.quantity}
                />
              </div>
              <div className="er-field">
                <div className="er-label">
                  <label htmlFor={'er-test-amount-' + testRule.id}>金额（元）</label>
                </div>
                <input
                  className="er-input"
                  id={'er-test-amount-' + testRule.id}
                  inputMode="numeric"
                  min={0}
                  onChange={(event) => setTestForm((prev) => ({ ...prev, amount: event.target.value }))}
                  onBlur={() => normalizeTestNumber('amount', 0)}
                  step={1}
                  type="number"
                  value={testForm.amount}
                />
              </div>
              <div className="er-field">
                <div className="er-label">
                  <label>文本</label>
                </div>
                <input
                  className="er-input"
                  maxLength={120}
                  onChange={(event) => setTestForm((prev) => ({ ...prev, text: event.target.value }))}
                  placeholder="弹幕 / 醒目留言文本"
                  value={testForm.text}
                />
              </div>
              <div className="er-field">
                <div className="er-label">
                  <label htmlFor={'er-test-current-' + testRule.id}>
                    当前次数{meta.resultUnit ? '（' + meta.resultUnit + '）' : ''}
                  </label>
                </div>
                <input
                  className="er-input"
                  id={'er-test-current-' + testRule.id}
                  inputMode="numeric"
                  onChange={(event) => setTestForm((prev) => ({ ...prev, current: event.target.value }))}
                  onBlur={() => normalizeTestNumber('current')}
                  step={1}
                  type="number"
                  value={testForm.current}
                />
              </div>
            </div>
            <div className="er-modal-actions">
              <button className="button secondary" onClick={() => setTestRuleId(null)} type="button">
                关闭
              </button>
              <button
                className="button primary"
                disabled={testBusy}
                onClick={() => {
                  void runTest()
                }}
                type="button"
              >
                {testBusy ? <RefreshCw size={15} className="spin" /> : <FlaskConical size={15} />}
                开始测试
              </button>
            </div>
            {testError && (
              <div className="inline-alert">
                <AlertCircle size={16} />
                <span>{testError}</span>
              </div>
            )}
            {testResult && (
              <div className="er-result">
                <div className={'er-matched ' + (testResult.matched ? 'yes' : 'no')}>
                  {testResult.matched ? <Check size={15} /> : <X size={15} />}
                  <span>{testResult.matched ? '命中，会按动作计分' : '未命中，不计分'}</span>
                </div>
                <ol>
                  {(testResult.conditions || []).map((condition, index) => (
                    <li key={index} className={condition.passed ? 'pass' : 'fail'}>
                      {condition.passed ? <Check size={14} /> : <X size={14} />}
                      <span>{condition.label}</span>
                      {condition.detail && <small>{condition.detail}</small>}
                    </li>
                  ))}
                  {(testResult.conditions || []).length === 0 && <li className="pass">无可用条件</li>}
                </ol>
                <div className="er-nums">
                  <span>
                    触发前 <strong>{testResult.valueBefore}</strong>
                  </span>
                  <span>
                    触发后 <strong>{testResult.valueAfter}</strong>
                  </span>
                  <span>
                    变化 <strong>{testResult.delta >= 0 ? '+' + testResult.delta : testResult.delta}</strong>
                  </span>
                  <span>
                    倍率 <strong>×{testResult.multiplier}</strong>
                  </span>
                </div>
              </div>
            )}
          </form>
        </div>
      )}

      {exportOpen && (
        <div className="modal-backdrop" onClick={() => !exportBusy && setExportOpen(false)}>
          <div
            aria-labelledby="er-export-dialog-title"
            aria-modal="true"
            className="er-modal"
            onClick={(event) => event.stopPropagation()}
            ref={exportDialogRef}
            role="dialog"
          >
            <div className="er-modal-head">
              <div>
                <strong id="er-export-dialog-title">导出事件规则</strong>
                <span>选择要导出的事件分类，支持保存为 JSON 文件或复制到剪贴板分享</span>
              </div>
              <button
                disabled={exportBusy}
                onClick={() => setExportOpen(false)}
                title="关闭"
                type="button"
              >
                <X size={16} />
              </button>
            </div>
            <div className="er-io-body">
              <div className="er-io-presets">
                <button
                  className="button secondary"
                  onClick={() => selectExportPreset('all')}
                  type="button"
                >
                  全选
                </button>
                <button
                  className="button secondary"
                  onClick={() => selectExportPreset('current')}
                  type="button"
                >
                  仅当前分页（{EVENT_LABELS[activeEvent] || activeEvent}）
                </button>
                <button
                  className="button secondary"
                  onClick={() => selectExportPreset('nonempty')}
                  type="button"
                >
                  仅选有规则分类
                </button>
              </div>
              <div className="er-export-grid">
                {EVENT_TABS.map((tab) => {
                  const count = draft.rules.filter((item) => item.event === tab.id).length
                  return (
                    <label
                      className={'er-export-chip' + (exportEvents[tab.id] ? ' active' : '')}
                      key={tab.id}
                    >
                      <input
                        checked={Boolean(exportEvents[tab.id])}
                        onChange={(event) =>
                          setExportEvents((prev) => ({
                            ...prev,
                            [tab.id]: event.target.checked,
                          }))
                        }
                        type="checkbox"
                      />
                      <span>{tab.label}</span>
                      <span className="er-count">{count}</span>
                    </label>
                  )
                })}
              </div>
              <div className="er-io-summary">
                已选择 <strong>{selectedExportEvents.length}</strong> 个分类，共{' '}
                <strong>{exportPreviewDoc.rules.length}</strong> 条规则（基于当前草稿）
              </div>
              {exportPreviewDoc.rules.length === 0 && (
                <div className="er-rule-errors">
                  <AlertCircle size={14} />
                  <span>当前所选分类下没有可导出的规则，请调整勾选范围。</span>
                </div>
              )}
              {exportValidationErrors.length > 0 && (
                <div className="er-rule-errors">
                  <AlertCircle size={14} />
                  <span>
                    所选规则存在未修复校验错误（{exportValidationErrors[0]}），请先修正后再导出。
                  </span>
                </div>
              )}
            </div>
            <div className="er-modal-actions er-io-actions">
              <button
                className="button secondary"
                disabled={exportBusy}
                onClick={() => setExportOpen(false)}
                type="button"
              >
                取消
              </button>
              <button
                className="button secondary"
                disabled={
                  exportBusy ||
                  exportPreviewDoc.rules.length === 0 ||
                  exportValidationErrors.length > 0
                }
                onClick={() => {
                  void copyExportedRules()
                }}
                type="button"
              >
                <Clipboard size={15} />
                复制到剪贴板
              </button>
              <button
                className="button primary"
                disabled={
                  exportBusy ||
                  exportPreviewDoc.rules.length === 0 ||
                  exportValidationErrors.length > 0
                }
                onClick={() => {
                  void saveExportedRulesFile()
                }}
                type="button"
              >
                {exportBusy ? <RefreshCw size={15} className="spin" /> : <Download size={15} />}
                导出为 JSON 文件
              </button>
            </div>
          </div>
        </div>
      )}

      {importOpen && (
        <div className="modal-backdrop" onClick={() => !importBusy && setImportOpen(false)}>
          <div
            aria-labelledby="er-import-dialog-title"
            aria-modal="true"
            className="er-modal er-modal-wide"
            onClick={(event) => event.stopPropagation()}
            ref={importDialogRef}
            role="dialog"
          >
            <div className="er-modal-head">
              <div>
                <strong id="er-import-dialog-title">导入事件规则</strong>
                <span>支持导入导出的 JSON 文件或直接粘贴好友分享的规则文本</span>
              </div>
              <button
                disabled={importBusy}
                onClick={() => setImportOpen(false)}
                title="关闭"
                type="button"
              >
                <X size={16} />
              </button>
            </div>
            <div className="er-io-body">
              <div className="er-io-presets">
                <button
                  className="button secondary"
                  disabled={importBusy}
                  onClick={() => {
                    void pickImportFile()
                  }}
                  type="button"
                >
                  <FolderOpen size={15} />
                  选择 JSON 文件
                </button>
                <button
                  className="button secondary"
                  disabled={importBusy}
                  onClick={() => {
                    void pasteImportFromClipboard()
                  }}
                  type="button"
                >
                  <Clipboard size={15} />
                  读取剪贴板
                </button>
                <button
                  className="button secondary"
                  disabled={importBusy || !importText}
                  onClick={() => {
                    setImportText('')
                    setImportSourceName('')
                  }}
                  type="button"
                >
                  清空
                </button>
                {importSourceName && (
                  <span className="er-io-source" title={importSourceName}>
                    来源：{importSourceName}
                  </span>
                )}
              </div>

              <div className="er-field">
                <div className="er-label">
                  <label htmlFor="er-import-json">规则 JSON 内容</label>
                  <span className="er-hint">可直接在下方粘贴或微调 JSON</span>
                </div>
                <textarea
                  className="er-textarea er-import-textarea"
                  id="er-import-json"
                  onChange={(event) => setImportText(event.target.value)}
                  placeholder={'粘贴完整规则 JSON（包含 "schemaVersion": 1 与 "rules": [...]）'}
                  rows={8}
                  spellCheck={false}
                  value={importText}
                />
              </div>

              {importText.trim() !== '' && importParsed.doc && (
                <div className="er-io-preview ok">
                  <Check size={15} />
                  <span>
                    解析通过，共 <strong>{importParsed.doc.rules.length}</strong> 条规则（
                    {importSummary.map((item) => `${item.label} ${item.count} 条`).join('，')}）
                  </span>
                </div>
              )}

              {importText.trim() !== '' && !importParsed.doc && importParsed.errors.length > 0 && (
                <div className="er-rule-errors">
                  <AlertCircle size={14} />
                  <span>
                    {importParsed.errors.slice(0, 3).join('；')}
                    {importParsed.errors.length > 3 ? `（等共 ${importParsed.errors.length} 项错误）` : ''}
                  </span>
                </div>
              )}

              <div className="er-field">
                <div className="er-label">
                  <label>导入合并方式</label>
                </div>
                <div className="er-import-modes">
                  <label className={'er-mode-card' + (importMode === 'merge' ? ' active' : '')}>
                    <input
                      checked={importMode === 'merge'}
                      name="er-import-mode"
                      onChange={() => setImportMode('merge')}
                      type="radio"
                    />
                    <div>
                      <strong>追加合并</strong>
                      <span>保留现有全部规则，将导入规则追加到对应分类末尾（ID 冲突自动重命名）</span>
                    </div>
                  </label>
                  <label
                    className={'er-mode-card' + (importMode === 'replace-events' ? ' active' : '')}
                  >
                    <input
                      checked={importMode === 'replace-events'}
                      name="er-import-mode"
                      onChange={() => setImportMode('replace-events')}
                      type="radio"
                    />
                    <div>
                      <strong>仅覆盖涉及分类</strong>
                      <span>
                        {importEventLabels
                          ? `仅替换「${importEventLabels}」分类的现有规则，其余分类保持不变`
                          : '仅替换导入内容中涉及的事件分类，其余分类保持不变'}
                      </span>
                    </div>
                  </label>
                  <label
                    className={'er-mode-card' + (importMode === 'replace-all' ? ' active' : '')}
                  >
                    <input
                      checked={importMode === 'replace-all'}
                      name="er-import-mode"
                      onChange={() => setImportMode('replace-all')}
                      type="radio"
                    />
                    <div>
                      <strong>覆盖全部规则</strong>
                      <span>清空现有全部 5 类规则，完全替换为导入内容</span>
                    </div>
                  </label>
                </div>
              </div>

              <p className="er-io-tip">
                导入后将先写入草稿供你检查，确认无误后再点击「应用规则」正式生效。
              </p>
            </div>
            <div className="er-modal-actions er-io-actions">
              <button
                className="button secondary"
                disabled={importBusy}
                onClick={() => setImportOpen(false)}
                type="button"
              >
                取消
              </button>
              <button
                className="button primary"
                disabled={importBusy || !importParsed.doc}
                onClick={() => {
                  void confirmImportToDraft()
                }}
                type="button"
              >
                {importBusy ? <RefreshCw size={15} className="spin" /> : <Upload size={15} />}
                导入到草稿
              </button>
            </div>
          </div>
        </div>
      )}
    </div>
  )
}
