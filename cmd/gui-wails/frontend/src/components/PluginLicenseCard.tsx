import { FormEvent, useEffect, useRef, useState } from 'react'
import {
  AlertCircle,
  Clock,
  ExternalLink,
  KeyRound,
  RefreshCw,
  ShieldAlert,
  ShieldCheck,
  Unlink,
} from 'lucide-react'
import {
  ActivatePluginLicense,
  GetPluginLicenseStatus,
  UnbindPluginLicense,
} from '../../wailsjs/go/main/App'
import { main, plugin } from '../../wailsjs/go/models'
import { EventsOn } from '../../wailsjs/runtime/runtime'
import { formatError, openExternalUrl, sanitizeBrowserSourceUrl } from '../uiUtils'
import './PluginLicenseCard.css'

export type LicenseBadgeTone = 'ok' | 'warn' | 'error' | 'muted'

export interface LicenseStateMeta {
  label: string
  tone: LicenseBadgeTone
  description: string
}

export function getLicenseStateMeta(state?: string): LicenseStateMeta {
  switch (state) {
    case 'active':
      return {
        label: '已激活',
        tone: 'ok',
        description: '这个电脑已经激活成功啦，可以直接打开玩法使用！以后换新电脑记得先点右下角「解绑换机」。',
      }
    case 'unlicensed':
      return {
        label: '未激活',
        tone: 'warn',
        description: '这是付费玩法，购买拿到激活码后，把它粘贴到下面框里点「激活」就能解锁画面。',
      }
    case 'offline_locked':
      return {
        label: '离线锁定',
        tone: 'warn',
        description: '太久没连上网络了，请确认电脑已上网，然后点右上角「刷新状态」自动恢复。',
      }
    case 'revoked':
      return {
        label: '已吊销',
        tone: 'error',
        description: '当前授权已失效（或刚在别的电脑上启用了）。如果有新激活码，在下面重新输入点「激活」就行。',
      }
    case '':
    case undefined:
      return {
        label: '待同步',
        tone: 'muted',
        description: '正在查询激活状态，稍等一下或点右上角「刷新状态」看看。',
      }
    default:
      return {
        label: `未知状态 (${state})`,
        tone: 'muted',
        description: '暂时没认出当前授权状态，请点右上角「刷新状态」重试，不行的话联系客服。',
      }
  }
}

export function formatLicenseTimestamp(value?: string): string {
  const trimmed = String(value || '').trim()
  if (!trimmed) return ''
  const date = new Date(trimmed)
  if (Number.isNaN(date.getTime())) return trimmed
  return date.toLocaleString('zh-CN', {
    hour12: false,
    year: 'numeric',
    month: '2-digit',
    day: '2-digit',
    hour: '2-digit',
    minute: '2-digit',
  })
}

export function getCooldownHint(
  unbindAvailableAt?: string,
  nowMs = Date.now(),
): { text: string; inCooldown: boolean } | null {
  const trimmed = String(unbindAvailableAt || '').trim()
  if (!trimmed) return null
  const ts = Date.parse(trimmed)
  const formatted = formatLicenseTimestamp(trimmed)
  if (Number.isNaN(ts)) {
    return {
      inCooldown: false,
      text: `解绑换机可用时间：${formatted}`,
    }
  }
  if (ts > nowMs) {
    return {
      inCooldown: true,
      text: `解绑冷却中，最早可于 ${formatted} 解绑换机`,
    }
  }
  return {
    inCooldown: false,
    text: `当前可解绑换机（冷却已于 ${formatted} 结束）`,
  }
}

export function shouldShowActivationForm(state?: string): boolean {
  return state !== 'active' && state !== 'offline_locked'
}

export function canUnbindLicense(state?: string): boolean {
  return state === 'active' || state === 'offline_locked'
}

function parseLicenseEventPayload(
  data: any[],
): { name: string; license: main.PluginLicenseStatus } | null {
  const raw = data[0]
  if (!raw) return null
  if (typeof raw === 'string') {
    try {
      return JSON.parse(raw) as { name: string; license: main.PluginLicenseStatus }
    } catch {
      return null
    }
  }
  return raw as { name: string; license: main.PluginLicenseStatus }
}

export interface PluginLicenseCardProps {
  pluginName: string
  license?: plugin.LicenseConfig | null
  licenseState?: main.PluginLicenseStatus | null
  busy?: boolean
  onRefresh?: () => Promise<main.PluginLicenseStatus | void>
  onActivate?: (key: string) => Promise<main.PluginLicenseStatus | void>
  onUnbind?: () => Promise<main.PluginLicenseStatus | void>
  onLicenseEvent?: (status: main.PluginLicenseStatus) => void
  defaultConfirmUnbind?: boolean
}

export function PluginLicenseCard({
  pluginName,
  license,
  licenseState,
  busy = false,
  onRefresh,
  onActivate,
  onUnbind,
  onLicenseEvent,
  defaultConfirmUnbind = false,
}: PluginLicenseCardProps) {
  const [keyInput, setKeyInput] = useState('')
  const [confirmUnbind, setConfirmUnbind] = useState(defaultConfirmUnbind)
  const [pendingAction, setPendingAction] = useState<'refresh' | 'activate' | 'unbind' | null>(null)
  const [actionError, setActionError] = useState('')
  const [pushedState, setPushedState] = useState<main.PluginLicenseStatus | null>(null)
  const mountedRef = useRef(true)
  const reqSeqRef = useRef(0)

  useEffect(() => {
    mountedRef.current = true
    return () => {
      mountedRef.current = false
      reqSeqRef.current++
    }
  }, [pluginName])

  useEffect(() => {
    setPushedState(null)
    setConfirmUnbind(defaultConfirmUnbind)
    setActionError('')
  }, [pluginName, licenseState, defaultConfirmUnbind])

  useEffect(() => {
    if (!license?.required) return
    const runtimeObj =
      typeof window !== 'undefined'
        ? (window as unknown as { runtime?: { EventsOnMultiple?: unknown } }).runtime
        : undefined
    if (!runtimeObj?.EventsOnMultiple) return

    const cancel = EventsOn('plugin:license', (...data: any[]) => {
      const payload = parseLicenseEventPayload(data)
      if (!payload || payload.name !== pluginName || !payload.license) return
      setPushedState(payload.license)
      setActionError('')
      onLicenseEvent?.(payload.license)
    })
    return () => {
      cancel?.()
    }
  }, [license?.required, pluginName, onLicenseEvent])

  if (!license?.required) {
    return null
  }

  const effectiveState = pushedState ?? licenseState ?? null
  const stateCode = effectiveState?.state
  const meta = getLicenseStateMeta(stateCode)
  const maskedKey = String(effectiveState?.maskedKey || '').trim()
  const activatedAt = formatLicenseTimestamp(effectiveState?.activatedAt)
  const cooldownHint = getCooldownHint(effectiveState?.unbindAvailableAt)
  const statusMessage = String(effectiveState?.message || '').trim()
  const safePurchaseUrl = sanitizeBrowserSourceUrl(license.purchaseUrl || '')
  const safeConsoleUrl = sanitizeBrowserSourceUrl(license.consoleUrl || '')
  const showForm = shouldShowActivationForm(stateCode)
  const showUnbind = canUnbindLicense(stateCode)
  const isWorking = busy || pendingAction !== null

  const handleRefresh = async () => {
    const seq = ++reqSeqRef.current
    setActionError('')
    setPendingAction('refresh')
    try {
      const next = onRefresh ? await onRefresh() : await GetPluginLicenseStatus(pluginName)
      if (!mountedRef.current || seq !== reqSeqRef.current) return
      if (next) {
        setPushedState(next)
        onLicenseEvent?.(next)
      }
    } catch (error) {
      if (!mountedRef.current || seq !== reqSeqRef.current) return
      setActionError(formatError(error))
    } finally {
      if (mountedRef.current && seq === reqSeqRef.current) {
        setPendingAction(null)
      }
    }
  }

  const handleActivateSubmit = async (event: FormEvent) => {
    event.preventDefault()
    const trimmed = keyInput.trim()
    if (!trimmed) return
    const seq = ++reqSeqRef.current
    setActionError('')
    setPendingAction('activate')
    try {
      const next = onActivate
        ? await onActivate(trimmed)
        : await ActivatePluginLicense(pluginName, trimmed)
      if (!mountedRef.current || seq !== reqSeqRef.current) return
      if (next) {
        setPushedState(next)
        onLicenseEvent?.(next)
      }
      setKeyInput('')
    } catch (error) {
      if (!mountedRef.current || seq !== reqSeqRef.current) return
      setActionError(formatError(error))
    } finally {
      if (mountedRef.current && seq === reqSeqRef.current) {
        setPendingAction(null)
      }
    }
  }

  const handleConfirmUnbind = async () => {
    const seq = ++reqSeqRef.current
    setActionError('')
    setPendingAction('unbind')
    try {
      const next = onUnbind ? await onUnbind() : await UnbindPluginLicense(pluginName)
      if (!mountedRef.current || seq !== reqSeqRef.current) return
      if (next) {
        setPushedState(next)
        onLicenseEvent?.(next)
      }
      setConfirmUnbind(false)
    } catch (error) {
      if (!mountedRef.current || seq !== reqSeqRef.current) return
      setActionError(formatError(error))
    } finally {
      if (mountedRef.current && seq === reqSeqRef.current) {
        setPendingAction(null)
      }
    }
  }

  const hasFacts = Boolean(maskedKey || activatedAt || cooldownHint)

  return (
    <section
      aria-label="插件授权状态"
      className={`work-panel license-card tone-${meta.tone}`}
      data-testid="plugin-license-card"
    >
      <div className="panel-heading license-card-head">
        <div className="license-card-title-group">
          <div className={`license-card-icon tone-${meta.tone}`}>
            {meta.tone === 'ok' ? (
              <ShieldCheck size={18} />
            ) : meta.tone === 'error' ? (
              <ShieldAlert size={18} />
            ) : (
              <KeyRound size={18} />
            )}
          </div>
          <div>
            <div className="license-card-title-row">
              <h3>插件授权</h3>
              <span className={`license-state-badge tone-${meta.tone}`}>
                <span className="status-dot" />
                {meta.label}
              </span>
            </div>
            <p>{meta.description}</p>
          </div>
        </div>

        <div className="license-card-links">
          {safePurchaseUrl && (
            <a
              className="button secondary small-btn"
              href={safePurchaseUrl}
              rel="noopener noreferrer"
              target="_blank"
              onClick={(event) => {
                event.preventDefault()
                openExternalUrl(safePurchaseUrl)
              }}
            >
              <ExternalLink size={14} />
              获取激活码
            </a>
          )}
          {safeConsoleUrl && (
            <a
              className="button secondary small-btn"
              href={safeConsoleUrl}
              rel="noopener noreferrer"
              target="_blank"
              onClick={(event) => {
                event.preventDefault()
                openExternalUrl(safeConsoleUrl)
              }}
            >
              <ExternalLink size={14} />
              用户控制台
            </a>
          )}
          <button
            className="button secondary small-btn"
            disabled={isWorking}
            onClick={() => void handleRefresh()}
            type="button"
          >
            <RefreshCw className={pendingAction === 'refresh' ? 'spin' : ''} size={14} />
            {pendingAction === 'refresh' ? '刷新中…' : '刷新状态'}
          </button>
        </div>
      </div>

      <div className="license-card-body">
        {hasFacts && (
          <div className="license-facts-grid">
            <div className="license-fact-item">
              <span>当前激活码</span>
              <code>{maskedKey || '—'}</code>
            </div>
            <div className="license-fact-item">
              <span>激活时间</span>
              <strong>{activatedAt || '—'}</strong>
            </div>
            <div className="license-fact-item wide">
              <span>换机冷却提示</span>
              <strong className={cooldownHint?.inCooldown ? 'cooldown-active' : ''}>
                <Clock size={13} />
                {cooldownHint ? cooldownHint.text : '暂无冷却限制信息'}
              </strong>
            </div>
          </div>
        )}

        {(actionError || statusMessage) && (
          <div
            className={`license-status-note ${
              actionError || meta.tone === 'error'
                ? 'error'
                : meta.tone === 'warn'
                  ? 'warn'
                  : 'info'
            }`}
            role="status"
          >
            <AlertCircle size={15} />
            <span>{actionError || statusMessage}</span>
          </div>
        )}

        {showForm && (
          <form className="license-activate-form" onSubmit={(event) => void handleActivateSubmit(event)}>
            <label className="license-input-wrap">
              <span className="sr-only">激活码</span>
              <input
                aria-label="激活码"
                disabled={isWorking}
                placeholder="请输入激活码"
                type="text"
                value={keyInput}
                onChange={(event) => {
                  setKeyInput(event.target.value)
                  if (actionError) setActionError('')
                }}
              />
            </label>
            <button
              className="button primary"
              disabled={isWorking || keyInput.trim() === ''}
              type="submit"
            >
              <KeyRound size={15} />
              {pendingAction === 'activate' ? '激活中…' : '激活'}
            </button>
          </form>
        )}

        {showUnbind && (
          <div className="license-unbind-bar">
            {confirmUnbind ? (
              <div className="license-unbind-confirm">
                <span>确认解绑当前设备？解绑后将进入换机冷却期。</span>
                <div className="action-row">
                  <button
                    className="button secondary small-btn"
                    disabled={isWorking}
                    onClick={() => setConfirmUnbind(false)}
                    type="button"
                  >
                    取消
                  </button>
                  <button
                    className="button danger small-btn"
                    disabled={isWorking}
                    onClick={() => void handleConfirmUnbind()}
                    type="button"
                  >
                    <Unlink size={14} />
                    {pendingAction === 'unbind' ? '解绑中…' : '确认解绑'}
                  </button>
                </div>
              </div>
            ) : (
              <div className="license-unbind-idle">
                <span>{cooldownHint ? cooldownHint.text : '以后换新电脑时，先在这里点一下「解绑换机」，就能把激活码带到新电脑继续用。'}</span>
                <button
                  className="button secondary danger-action small-btn"
                  disabled={isWorking}
                  onClick={() => setConfirmUnbind(true)}
                  type="button"
                >
                  <Unlink size={14} />
                  解绑换机
                </button>
              </div>
            )}
          </div>
        )}
      </div>
    </section>
  )
}
