import {
  FormEvent,
  KeyboardEvent as ReactKeyboardEvent,
  useEffect,
  useMemo,
  useRef,
  useState,
} from 'react'
import {
  Activity,
  AlertCircle,
  ArrowLeft,
  ArrowUpCircle,
  Blocks,
  Check,
  ChevronRight,
  CircleDot,
  Clipboard,
  Download,
  Eye,
  EyeOff,
  FileArchive,
  Files,
  FlaskConical,
  FolderInput,
  HelpCircle,
  Keyboard,
  LayoutDashboard,
  Link2,
  LogOut,
  Minimize2,
  Play,
  Power,
  QrCode,
  Radio,
  RefreshCw,
  RotateCw,
  Save,
  ScanLine,
  ScrollText,
  Search,
  Send,
  Settings2,
  ShieldAlert,
  ShieldCheck,
  SlidersHorizontal,
  Square,
  TerminalSquare,
  Trash2,
  UserRound,
  X,
  Zap,
} from 'lucide-react'
import {
  ActivatePluginLicense,
  ApplyBaseUpdateAndRestart,
  CheckUpdates,
  ClearLogs,
  ConnectLive,
  DisconnectLive,
  DownloadBaseUpdate,
  GetPluginDetail,
  GetPluginLicenseStatus,
  GetSnapshot,
  GetUpdateState,
  IgnoreBaseUpdate,
  ImportPluginFolder,
  ImportPluginZip,
  InstallPluginOnline,
  LogoutBilibili,
  PollQrLogin,
  RefreshPlugins,
  ResolveCloseAction,
  RestartAsAdmin,
  RestoreBilibiliSession,
  RunPluginAction,
  RunPluginActionWithValue,
  SaveLiveConnection,
  SavePluginConfig,
  SavePluginFile,
  ScanPluginOptions,
  SendSimulator,
  SetPluginEnabled,
  SetUpdateChannel,
  SetUpdatePrefs,
  StartQrLogin,
  StartEnabledPlugins,
  StartPlugin,
  StopAllPlugins,
  StopPlugin,
  UnbindPluginLicense,
  UninstallPlugin,
  UpdatePluginFolder,
  UpdatePluginOnline,
  UpdatePluginZip,
} from '../wailsjs/go/main/App'
import { live, main, plugin } from '../wailsjs/go/models'
import { ClipboardSetText, EventsOn } from '../wailsjs/runtime/runtime'
import { EventRulesEditor } from './EventRulesEditor'
import type { EventRuleEditorView, EventRulesEditorHandle } from './EventRulesEditor'
import { PluginLicenseCard } from './components/PluginLicenseCard'
import {
  InstallablePluginsSection,
  LicensePurchaseLink,
  LicenseRequiredBadge,
} from './components/OnlinePluginList'
import {
  FEEDBACK_QQ_GROUP,
  SidebarFeedbackCard,
} from './components/SidebarFeedbackCard'
import {
  PluginBatchUpdatePanel,
  collectUpdatablePlugins,
  findHighPrivilegeRunningTargets,
  reconcileBatchUpdateSelection,
  summarizeBatchRun,
  type BatchPluginItemState,
  type BatchUpdateRunState,
  type UpdatablePluginEntry,
} from './components/PluginBatchUpdatePanel'
import {
  BASE_ONBOARDING_STEPS,
  BASE_ONBOARDING_STORAGE_KEY,
  OnboardingTour,
  pluginOnboardingStorageKey,
  type TourBubbleSide,
  type TourStep,
} from './OnboardingTour'
import {
  copyTextToClipboard,
  formatError,
  isElevationCancelledError,
  type LogEntry,
  needsPluginElevationNotice,
  reconcileLogEntries,
  sanitizeBrowserSourceUrl,
  shouldFollowLogs,
  shouldShowElevationAction,
} from './uiUtils'
import './App.css'

type PageKey = 'live' | 'plugins' | 'simulator' | 'logs'
type PluginTab = 'overview' | 'config' | 'rules' | 'files'
type Notice = { tone: 'success' | 'error' | 'info'; text: string }
type ConfirmRequest = {
  title: string
  message: string
  confirmLabel: string
  tone: 'danger' | 'primary'
  input?: {
    label: string
    value: string
    min?: number
    max?: number
    placeholder?: string
  }
  action: (value?: number) => Promise<void>
}
type CloseRequest = {
  trayAvailable: boolean
}
type UnsavedGuardController = {
  isDirty: () => boolean
  getLabels: () => string[]
  hasErrors: () => boolean
  saveAll: () => Promise<boolean>
  discardAll: () => void
}
type UnsavedGuardRequest = {
  labels: string[]
  hasErrors: boolean
  saving?: boolean
  onProceed: () => void
  onCancel?: () => void
  saveFn: () => Promise<boolean>
  discardFn: () => void
}
type UpdateProgress = {
  target: string
  stage: string
  source: string
  message: string
  downloaded: number
  total: number
  percent: number
}
type UpdateResumedNotice = {
  reason?: string
  fromVersion: string
  toVersion: string
  rollback?: boolean
  restoredCount: number
  restoredNames?: string[]
  failedMessages?: string[]
}

const navigation: Array<{
  key: PageKey
  label: string
  caption: string
  icon: typeof Radio
}> = [
  { key: 'live', label: '直播连接', caption: '第 1 步 · 连上直播间', icon: Radio },
  { key: 'plugins', label: '插件管理', caption: '第 2 步 · 启停与设置', icon: Blocks },
  { key: 'simulator', label: '开播前试玩', caption: '假装观众发互动', icon: FlaskConical },
  { key: 'logs', label: '问题排查', caption: '后台记录（平时不用管）', icon: ScrollText },
]

const eventKinds = [
  { id: 'danmu', label: '弹幕', defaultText: '来了' },
  { id: 'gift', label: '礼物', defaultText: '小心心' },
  { id: 'guard', label: '上舰', defaultText: '开舰长了' },
  { id: 'superchat', label: '醒目留言', defaultText: 'SC 留言' },
  { id: 'interact', label: '互动', defaultText: '关注了' },
]

const guardLevels = [
  { value: 3, label: '舰长' },
  { value: 2, label: '提督' },
  { value: 1, label: '总督' },
]

const interactTypes = [
  { value: 1, label: '入场' },
  { value: 2, label: '关注' },
  { value: 3, label: '分享' },
  { value: 4, label: '特别关注' },
  { value: 5, label: '互相关注' },
  { value: 6, label: '点赞' },
]

type SimulatorForm = {
  text: string
  giftName: string
  blindGiftName: string
  giftQuantity: string
  giftUnitPrice: string
  guardLevel: string
  superchatText: string
  superchatAmount: string
  interactType: string
  uid: string
  uname: string
  face: string
}

const initialSimulatorForm: SimulatorForm = {
  text: '来了',
  giftName: '小心心',
  blindGiftName: '',
  giftQuantity: '1',
  giftUnitPrice: '1',
  guardLevel: '3',
  superchatText: 'SC 留言',
  superchatAmount: '30',
  interactType: '2',
  uid: '10001',
  uname: '模拟用户',
  face: '',
}

const subscriptionLabels: Record<string, string> = {
  danmu: '弹幕',
  gift: '礼物',
  guard: '上舰',
  superchat: '醒目留言',
  interact: '互动',
  system: '系统',
}

export default function App() {
  const [snapshot, setSnapshot] = useState<main.Snapshot | null>(null)
  const [activePage, setActivePage] = useState<PageKey>('live')
  const [selectedPlugin, setSelectedPlugin] = useState('')
  const [detail, setDetail] = useState<main.PluginDetail | null>(null)
  const [pluginTab, setPluginTab] = useState<PluginTab>('overview')
  const [configDraft, setConfigDraft] = useState<Record<string, any>>({})
  const [scanOptions, setScanOptions] = useState<Record<string, string[]>>({})
  const [busyCounts, setBusyCounts] = useState<Record<string, number>>({})
  const [logEntries, setLogEntries] = useState<LogEntry[]>([])
  const [notice, setNotice] = useState<Notice | null>(null)
  const [confirmRequest, setConfirmRequest] = useState<ConfirmRequest | null>(null)
  const [closeRequest, setCloseRequest] = useState<CloseRequest | null>(null)
  const [unsavedGuard, setUnsavedGuard] = useState<UnsavedGuardRequest | null>(null)
  const [loadError, setLoadError] = useState('')
  const [baseTourOpen, setBaseTourOpen] = useState(false)
  const [pluginTourOpen, setPluginTourOpen] = useState(false)
  const [updateState, setUpdateState] = useState<main.UpdateStateView | null>(null)
  const [updateProgress, setUpdateProgress] = useState<UpdateProgress | null>(null)
  const [baseChangelogOpen, setBaseChangelogOpen] = useState(false)
  const [updatePrefsOpen, setUpdatePrefsOpen] = useState(false)
  const [startupUpdateOpen, setStartupUpdateOpen] = useState(false)
  const [startupChangelogOpen, setStartupChangelogOpen] = useState(false)
  const [oneClickRunning, setOneClickRunning] = useState(false)
  const [oneClickStatus, setOneClickStatus] = useState('')
  const [oneClickError, setOneClickError] = useState('')
  const [batchSelectedNames, setBatchSelectedNames] = useState<string[]>([])
  const [batchUpdateRun, setBatchUpdateRun] = useState<BatchUpdateRunState | null>(null)
  const [batchPanelOpen, setBatchPanelOpen] = useState(true)
  const [feedbackCopied, setFeedbackCopied] = useState(false)
  const feedbackCopiedTimerRef = useRef<number | null>(null)
  const baseTourCheckedRef = useRef(false)
  const startupPromptShownRef = useRef(false)
  const oneClickRunningRef = useRef(false)
  oneClickRunningRef.current = oneClickRunning
  const batchKnownCompatibleRef = useRef<string[]>([])
  const batchRunningRef = useRef(false)
  const batchCancelRef = useRef(false)
  const updatablePlugins = useMemo(
    () => collectUpdatablePlugins(snapshot?.plugins ?? [], updateState?.plugins ?? {}),
    [snapshot?.plugins, updateState?.plugins],
  )
  const compatibleUpdatableKey = useMemo(
    () =>
      updatablePlugins
        .filter((item) => item.update.compatible)
        .map((item) => item.plugin.name)
        .join('\0'),
    [updatablePlugins],
  )
  useEffect(() => {
    const compatibleNames = compatibleUpdatableKey ? compatibleUpdatableKey.split('\0') : []
    setBatchSelectedNames((prev) => {
      const reconciled = reconcileBatchUpdateSelection(
        prev,
        batchKnownCompatibleRef.current,
        compatibleNames,
      )
      batchKnownCompatibleRef.current = reconciled.known
      if (
        reconciled.selected.length === prev.length &&
        reconciled.selected.every((name, idx) => name === prev[idx])
      ) {
        return prev
      }
      return reconciled.selected
    })
  }, [compatibleUpdatableKey])
  const nextLogIdRef = useRef(1)
  const nextLogId = () => nextLogIdRef.current++
  const detailSessionRef = useRef(0)
  const activePluginNameRef = useRef('')
  const closeDialogRef = useRef<HTMLFormElement>(null)
  const confirmDialogRef = useRef<HTMLFormElement>(null)
  const startupUpdateDialogRef = useRef<HTMLFormElement>(null)
  const detailGuardRef = useRef<UnsavedGuardController | null>(null)
  const unsavedDialogRef = useRef<HTMLFormElement>(null)

  const isBusyKey = (key: string) => (busyCounts[key] ?? 0) > 0
  const anyBusy = Object.keys(busyCounts).length > 0

  useEffect(() => {
    let alive = true
    GetSnapshot()
      .then((next) => {
        if (!alive) return
        applySnapshot(next)
      })
      .catch((error) => {
        if (alive) setLoadError(formatError(error))
      })
    GetUpdateState()
      .then((next) => {
        if (alive) setUpdateState(next)
      })
      .catch(() => {})

    const cancelSnapshot = EventsOn('app:snapshot', (...data: any[]) => {
      const next = eventPayload<main.Snapshot>(data)
      if (next) applySnapshot(next)
    })
    const cancelUpdateState = EventsOn('updater:state', (...data: any[]) => {
      const next = eventPayload<main.UpdateStateView>(data)
      if (next) {
        setUpdateState(next)
        if (next.forceRollbackRequired) {
          setStartupChangelogOpen(false)
          setStartupUpdateOpen(true)
        }
      }
    })
    const cancelStartupPrompt = EventsOn('updater:startup-prompt', (...data: any[]) => {
      const next = eventPayload<main.UpdateStateView>(data)
      if (!next) return
      setUpdateState(next)
      if (next.forceRollbackRequired || !startupPromptShownRef.current) {
        startupPromptShownRef.current = true
        setStartupChangelogOpen(false)
        setOneClickError('')
        setOneClickStatus('')
        setStartupUpdateOpen(true)
      }
    })
    const cancelUpdateProgress = EventsOn('updater:progress', (...data: any[]) => {
      const next = eventPayload<UpdateProgress>(data)
      if (!next) return
      setUpdateProgress(next)
      if (next.stage === 'done' || next.stage === 'ready') {
        window.setTimeout(() => {
          setUpdateProgress((cur) => (cur?.target === next.target && cur?.stage === next.stage ? null : cur))
        }, 2500)
      }
    })
    const cancelUpdateResumed = EventsOn('updater:resumed', (...data: any[]) => {
      const next = eventPayload<UpdateResumedNotice>(data)
      if (!next) return
      const restored = next.restoredCount > 0 ? `，已恢复 ${next.restoredCount} 个插件` : ''
      if (next.reason === 'elevation') {
        const failedHint = next.failedMessages?.length
          ? `（${next.failedMessages.length} 个插件恢复失败，请查看运行日志）`
          : ''
        showNotice(`底座已切换为管理员身份运行${restored}${failedHint}`, next.failedMessages?.length ? 'info' : 'success')
      } else if (next.rollback) {
        showNotice(`底座已从已撤回版本 v${next.fromVersion} 安全回退至稳定版 v${next.toVersion}（配置与插件数据已保留${restored}）`, 'success')
      } else if (next.toVersion) {
        showNotice(`底座已在线更新至 v${next.toVersion}${restored}`)
      }
    })
    const cancelState = EventsOn('plugin:state', (...data: any[]) => {
      const payload = eventPayload<{ name: string; state: Record<string, any> }>(data)
      if (!payload) return
      setSnapshot((current) => {
        if (!current) return current
        return {
          ...current,
          plugins: current.plugins.map((item) =>
            item.name === payload.name
              ? { ...item, state: { ...item.state, ...payload.state } }
              : item,
          ),
        } as main.Snapshot
      })
      setDetail((current) => {
        if (!current || current.plugin.name !== payload.name) return current
        return {
          ...current,
          plugin: {
            ...current.plugin,
            state: { ...current.plugin.state, ...payload.state },
          },
        } as main.PluginDetail
      })
    })
    const cancelLicense = EventsOn('plugin:license', (...data: any[]) => {
      const payload = eventPayload<{ name: string; license: main.PluginLicenseStatus }>(data)
      if (!payload?.name || !payload.license) return
      applyPluginLicense(payload.name, payload.license)
    })
    const cancelLiveState = EventsOn('live:state', (...data: any[]) => {
      const payload = eventPayload<main.LiveConnectionView>(data)
      if (!payload) return
      setSnapshot((current) => {
        if (!current) return current
        const next = main.Snapshot.createFrom(current)
        next.live = mergeLiveConnection(current.live, payload)
        return next
      })
    })
    const cancelLog = EventsOn('app:log', (...data: any[]) => {
      const line = typeof data[0] === 'string' ? data[0] : ''
      if (!line) return
      setLogEntries((current) => [...current, { id: nextLogId(), line }].slice(-500))
    })
    const cancelCloseRequest = EventsOn('app:close-request', (...data: any[]) => {
      const payload = eventPayload<CloseRequest>(data) ?? { trayAvailable: false }
      const guard = detailGuardRef.current
      if (guard && guard.isDirty()) {
        setUnsavedGuard({
          labels: guard.getLabels(),
          hasErrors: guard.hasErrors(),
          saveFn: guard.saveAll,
          discardFn: guard.discardAll,
          onProceed: () => setCloseRequest(payload),
          onCancel: () => {
            void ResolveCloseAction('cancel')
          },
        })
        return
      }
      setCloseRequest(payload)
    })
    return () => {
      alive = false
      cancelSnapshot()
      cancelUpdateState()
      cancelStartupPrompt()
      cancelUpdateProgress()
      cancelUpdateResumed()
      cancelState()
      cancelLicense()
      cancelLiveState()
      cancelLog()
      cancelCloseRequest()
    }
  }, [])

  useEffect(() => {
    if (!notice) return
    const timer = window.setTimeout(() => setNotice(null), 4200)
    return () => window.clearTimeout(timer)
  }, [notice])

  useEffect(() => {
    return () => {
      if (feedbackCopiedTimerRef.current !== null) {
        window.clearTimeout(feedbackCopiedTimerRef.current)
      }
    }
  }, [])

  useEffect(() => {
    if (!snapshot || baseTourCheckedRef.current) return
    baseTourCheckedRef.current = true
    try {
      const seen = window.localStorage.getItem(BASE_ONBOARDING_STORAGE_KEY)
      if (!seen) {
        const id = window.setTimeout(() => setBaseTourOpen(true), 450)
        return () => window.clearTimeout(id)
      }
    } catch {
      // 忽略本地存储不可用情况
    }
  }, [Boolean(snapshot)])

  useEffect(() => {
    const pluginName = detail?.plugin.name
    const stepCount = detail?.onboarding?.steps?.length ?? 0
    if (!pluginName || stepCount === 0) {
      setPluginTourOpen(false)
      return
    }
    if (baseTourOpen || confirmRequest || closeRequest || startupUpdateOpen) return
    try {
      const seen = window.localStorage.getItem(pluginOnboardingStorageKey(pluginName))
      if (!seen) {
        const id = window.setTimeout(() => setPluginTourOpen(true), 450)
        return () => window.clearTimeout(id)
      }
    } catch {
      // 忽略本地存储不可用情况
    }
  }, [
    detail?.plugin.name,
    detail?.onboarding?.steps?.length,
    baseTourOpen,
    Boolean(confirmRequest),
    Boolean(closeRequest),
    startupUpdateOpen,
  ])

  useEffect(() => {
    if (confirmRequest || closeRequest || startupUpdateOpen) {
      setBaseTourOpen(false)
      setPluginTourOpen(false)
    }
  }, [Boolean(confirmRequest), Boolean(closeRequest), startupUpdateOpen])

  useEffect(() => {
    if (!confirmRequest && !closeRequest && !startupUpdateOpen) return
    const activeRef = closeRequest
      ? closeDialogRef
      : confirmRequest
        ? confirmDialogRef
        : startupUpdateDialogRef
    const previous = document.activeElement instanceof HTMLElement ? document.activeElement : null
    const focusableSelector = [
      'button:not([disabled])',
      'input:not([disabled])',
      'select:not([disabled])',
      'textarea:not([disabled])',
      '[href]',
      '[tabindex]:not([tabindex="-1"])',
    ].join(',')
    const frame = window.requestAnimationFrame(() => {
      const surface = activeRef.current
      if (!surface) return
      const first = surface.querySelector<HTMLElement>(focusableSelector)
      first?.focus()
    })
    const onKeyDown = (event: KeyboardEvent) => {
      if (event.key === 'Escape') {
        event.preventDefault()
        if (closeRequest) {
          setCloseRequest(null)
          void ResolveCloseAction('cancel')
        } else if (confirmRequest) {
          setConfirmRequest(null)
        } else if (startupUpdateOpen && !oneClickRunningRef.current) {
          setStartupUpdateOpen(false)
        }
        return
      }
      if (event.key !== 'Tab') return
      const surface = activeRef.current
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
      previous?.focus()
    }
  }, [Boolean(confirmRequest), Boolean(closeRequest), startupUpdateOpen])

  useEffect(() => {
    if (!snapshot?.plugins.length) {
      setSelectedPlugin('')
      return
    }
    if (!snapshot.plugins.some((item) => item.name === selectedPlugin)) {
      setSelectedPlugin(snapshot.plugins[0].name)
    }
  }, [snapshot?.plugins, selectedPlugin])

  const applySnapshot = (next: main.Snapshot) => {
    setSnapshot(next)
    setLogEntries((current) => reconcileLogEntries(current, next.logs ?? [], nextLogId))
    setLoadError('')
    setDetail((current) => {
      if (!current) return null
      const live = next.plugins.find(
        (item) => item.name === current.plugin.name && item.running,
      )
      if (!live) {
        detailSessionRef.current += 1
        activePluginNameRef.current = ''
        return null
      }
      return { ...current, plugin: live } as main.PluginDetail
    })
  }

  const applyAuthView = (next: live.AuthView) => {
    setSnapshot((current) => {
      if (!current) return current
      return {
        ...current,
        auth: next,
        live: {
          ...current.live,
          credentialConfigured: next.phase === 'success',
        },
      } as main.Snapshot
    })
  }

  const applyLiveConnection = (next: main.LiveConnectionView) => {
    setSnapshot((current) => {
      if (!current) return current
      const snapshot = main.Snapshot.createFrom(current)
      snapshot.live = mergeLiveConnection(current.live, next)
      return snapshot
    })
  }

  const applyPluginLicense = (name: string, licenseState: main.PluginLicenseStatus) => {
    setSnapshot((current) => {
      if (!current) return current
      return {
        ...current,
        plugins: current.plugins.map((item) =>
          item.name === name ? { ...item, licenseState } : item,
        ),
      } as main.Snapshot
    })
    setDetail((current) => {
      if (!current || current.plugin.name !== name) return current
      return {
        ...current,
        plugin: {
          ...current.plugin,
          licenseState,
        },
      } as main.PluginDetail
    })
  }

  useEffect(() => {
    const phase = snapshot?.auth?.phase
    if (phase !== 'waiting_scan' && phase !== 'waiting_confirm') return
    let cancelled = false
    let timer = 0
    let attempts = 0
    let failures = 0
    const poll = async () => {
      if (attempts >= 150) {
        showNotice('二维码轮询次数已达上限，请重新生成二维码。', 'error')
        return
      }
      attempts += 1
      try {
        const next = await PollQrLogin()
        if (cancelled) return
        failures = 0
        applyAuthView(next)
        if (next.phase === 'waiting_scan' || next.phase === 'waiting_confirm') {
          timer = window.setTimeout(poll, 2000)
        }
      } catch (error) {
        if (cancelled) return
        failures += 1
        if (failures === 1 || failures % 5 === 0) {
          showNotice(formatError(error), 'error')
        }
        const delay = Math.min(3000 * 2 ** Math.min(failures - 1, 3), 15000)
        timer = window.setTimeout(poll, delay)
      }
    }
    timer = window.setTimeout(poll, 2000)
    return () => {
      cancelled = true
      window.clearTimeout(timer)
    }
  }, [snapshot?.auth?.phase])

  const showNotice = (text: string, tone: Notice['tone'] = 'success') => {
    setNotice({ text, tone })
  }

  const handleCopyFeedbackGroup = () => {
    copyTextToClipboard(FEEDBACK_QQ_GROUP, ClipboardSetText)
      .then((copied) => {
        if (copied) {
          setFeedbackCopied(true)
          if (feedbackCopiedTimerRef.current !== null) {
            window.clearTimeout(feedbackCopiedTimerRef.current)
          }
          feedbackCopiedTimerRef.current = window.setTimeout(() => {
            setFeedbackCopied(false)
            feedbackCopiedTimerRef.current = null
          }, 2000)
          showNotice(`已复制问题反馈QQ群号：${FEEDBACK_QQ_GROUP}`, 'success')
          return
        }
        showNotice('复制问题反馈QQ群号失败', 'error')
      })
      .catch((error) => showNotice(formatError(error), 'error'))
  }

  const pluginLabel = (name: string) =>
    snapshot?.plugins.find((item) => item.name === name)?.displayName || name

  const execute = async (
    key: string,
    operation: () => Promise<unknown>,
    successMessage?: string,
    options: { refreshOnError?: boolean; rethrow?: boolean } = {},
  ) => {
    setBusyCounts((current) => ({ ...current, [key]: (current[key] ?? 0) + 1 }))
    try {
      await operation()
      if (successMessage) showNotice(successMessage)
    } catch (error) {
      showNotice(formatError(error), 'error')
      if (options.refreshOnError) {
        try {
          applySnapshot(await GetSnapshot())
        } catch {
          // 保留原始业务错误，刷新失败不覆盖提示。
        }
      }
      if (options.rethrow) throw error
    } finally {
      setBusyCounts((current) => {
        const nextCount = (current[key] ?? 0) - 1
        if (nextCount > 0) {
          return { ...current, [key]: nextCount }
        }
        const next = { ...current }
        delete next[key]
        return next
      })
    }
  }

  const enterPlugin = async (name: string) => {
    const target = snapshot?.plugins.find((item) => item.name === name)
    if (!target?.running) {
      showNotice('插件启动后才能进入其配置与文件页', 'info')
      return
    }
    const session = ++detailSessionRef.current
    activePluginNameRef.current = name
    await execute('enter-plugin', async () => {
      const next = await GetPluginDetail(name)
      if (session !== detailSessionRef.current || activePluginNameRef.current !== name) return
      setDetail(next)
      setConfigDraft({ ...next.config })
      setScanOptions({})
      setPluginTab('overview')
      setSelectedPlugin(name)
      if (next.plugin.license?.required && !next.plugin.licenseState) {
        void GetPluginLicenseStatus(name)
          .then((status) => {
            if (session !== detailSessionRef.current || activePluginNameRef.current !== name) return
            applyPluginLicense(name, status)
          })
          .catch(() => {})
      }
    })
  }

  const guardUnsaved = (action: () => void, onCancel?: () => void) => {
    const guard = detailGuardRef.current
    if (guard && guard.isDirty()) {
      setUnsavedGuard({
        labels: guard.getLabels(),
        hasErrors: guard.hasErrors(),
        saveFn: guard.saveAll,
        discardFn: guard.discardAll,
        onProceed: action,
        onCancel,
      })
      return
    }
    action()
  }

  const forceLeaveDetail = () => {
    detailSessionRef.current++
    activePluginNameRef.current = ''
    setPluginTourOpen(false)
    setDetail(null)
    setPluginTab('overview')
    setConfigDraft({})
    setScanOptions({})
  }

  const leaveDetail = () => {
    guardUnsaved(forceLeaveDetail)
  }

  const closeBaseTour = () => {
    setBaseTourOpen(false)
    try {
      window.localStorage.setItem(BASE_ONBOARDING_STORAGE_KEY, 'done')
    } catch {
      // 忽略本地存储不可用情况
    }
  }

  const closePluginTour = () => {
    setPluginTourOpen(false)
    const name = detail?.plugin.name
    if (!name) return
    try {
      window.localStorage.setItem(pluginOnboardingStorageKey(name), 'done')
    } catch {
      // 忽略本地存储不可用情况
    }
  }

  const requestRestartAsAdmin = () => {
    setConfirmRequest({
      title: '开启游戏兼容模式（管理员重启）',
      message:
        '如果你在玩《原神》等全屏游戏时，发现按键或锁链没反应，点下面按钮让软件以管理员身份重新打开就行。\n重启时系统会弹出确认框，点「是」即可；你的登录状态、规则和正在运行的玩法都会自动恢复。',
      confirmLabel: '立即以管理员重启',
      tone: 'primary',
      action: async () => {
        setBusyCounts((current) => ({
          ...current,
          'restart-admin': (current['restart-admin'] ?? 0) + 1,
        }))
        try {
          await RestartAsAdmin()
        } catch (error) {
          if (isElevationCancelledError(error)) {
            showNotice(formatError(error), 'info')
          } else {
            showNotice(formatError(error), 'error')
          }
        } finally {
          setBusyCounts((current) => {
            const nextCount = (current['restart-admin'] ?? 0) - 1
            if (nextCount > 0) {
              return { ...current, 'restart-admin': nextCount }
            }
            const next = { ...current }
            delete next['restart-admin']
            return next
          })
        }
      },
    })
  }

  const openBaseTour = () => {
    setPluginTourOpen(false)
    if (detail) {
      leaveDetail()
    }
    setActivePage('live')
    setBaseTourOpen(true)
  }

  const pluginTourSteps = useMemo(
    () => toPluginTourSteps(detail?.onboarding),
    [detail?.onboarding],
  )

  const confirmInputText = confirmRequest?.input?.value.trim() ?? ''
  const confirmInputNumber = Number(confirmInputText)
  const confirmInputValid =
    !confirmRequest?.input ||
    (confirmInputText !== '' &&
      Number.isInteger(confirmInputNumber) &&
      (confirmRequest.input.min === undefined || confirmInputNumber >= confirmRequest.input.min) &&
      (confirmRequest.input.max === undefined || confirmInputNumber <= confirmRequest.input.max))

  const selectPage = (page: PageKey) => {
    if (page === activePage && !(page === 'plugins' && detail)) {
      return
    }
    const doSelect = () => {
      setActivePage(page)
      if (detail) {
        forceLeaveDetail()
      }
    }
    if (detail) {
      guardUnsaved(doSelect)
    } else {
      doSelect()
    }
  }

  const refreshPluginDetail = async (name: string) => {
    const session = detailSessionRef.current
    try {
      const next = await GetPluginDetail(name)
      if (session !== detailSessionRef.current || activePluginNameRef.current !== name) return
      setDetail(next)
    } catch {
      // 刷新失败时保留现有详情视图，避免打断编辑
    }
  }

  const unsavedGuardDialog = unsavedGuard && (
    <div className="modal-backdrop" role="presentation">
      <form
        className="confirm-dialog close-dialog"
        ref={unsavedDialogRef}
        role="dialog"
        aria-labelledby="unsaved-dialog-title"
        aria-modal="true"
        onSubmit={(event) => {
          event.preventDefault()
          const cancel = unsavedGuard.onCancel
          setUnsavedGuard(null)
          cancel?.()
        }}
      >
        <div className="confirm-icon">
          <AlertCircle size={22} />
        </div>
        <div>
          <h2 id="unsaved-dialog-title">有未保存的更改</h2>
          <p>
            当前在「{unsavedGuard.labels.join('、') || '当前页面'}」中存在未保存的修改。
            {unsavedGuard.hasErrors ? ' 其中存在校验错误，请先修正后再保存。' : ' 请选择如何处理这些改动。'}
          </p>
        </div>
        <div className="confirm-actions close-actions">
          <button
            className="button secondary"
            disabled={Boolean(unsavedGuard.saving)}
            type="button"
            onClick={() => {
              const cancel = unsavedGuard.onCancel
              setUnsavedGuard(null)
              cancel?.()
            }}
          >
            继续编辑
          </button>
          <button
            className="button danger"
            disabled={Boolean(unsavedGuard.saving)}
            type="button"
            onClick={() => {
              const { discardFn, onProceed } = unsavedGuard
              discardFn()
              setUnsavedGuard(null)
              onProceed()
            }}
          >
            放弃修改并离开
          </button>
          <button
            className="button primary"
            disabled={Boolean(unsavedGuard.saving) || unsavedGuard.hasErrors}
            type="button"
            onClick={() => {
              const req = unsavedGuard
              setUnsavedGuard({ ...req, saving: true })
              void req.saveFn().then((ok) => {
                if (ok) {
                  setUnsavedGuard(null)
                  req.onProceed()
                } else {
                  setUnsavedGuard((cur) => (cur ? { ...cur, saving: false } : null))
                }
              })
            }}
          >
            {unsavedGuard.saving ? <RefreshCw className="spin" size={16} /> : <Save size={16} />}
            保存并离开
          </button>
        </div>
      </form>
    </div>
  )

  const closeRequestDialog = closeRequest && (
    <div className="modal-backdrop" role="presentation">
      <form
        className="confirm-dialog close-dialog"
        ref={closeDialogRef}
        role="dialog"
        aria-labelledby="close-dialog-title"
        aria-modal="true"
        onSubmit={(event) => {
          event.preventDefault()
          setCloseRequest(null)
          void ResolveCloseAction('cancel')
        }}
      >
        <div className="confirm-icon">
          <Power size={22} />
        </div>
        <div>
          <h2 id="close-dialog-title">关闭 {snapshot?.app.name || '应用'}</h2>
          <p>
            {closeRequest.trayAvailable
              ? '选择最小化到托盘，或直接退出应用。'
              : '系统托盘当前不可用。'}
          </p>
        </div>
        <div className="confirm-actions close-actions">
          <button
            className="button secondary"
            type="button"
            onClick={() => {
              setCloseRequest(null)
              void ResolveCloseAction('cancel')
            }}
          >
            取消
          </button>
          {closeRequest.trayAvailable && (
            <button
              className="button secondary"
              type="button"
              onClick={() => {
                setCloseRequest(null)
                void ResolveCloseAction('minimize').catch((error) =>
                  setNotice({ tone: 'error', text: formatError(error) }),
                )
              }}
            >
              <Minimize2 size={16} />
              最小化到托盘
            </button>
          )}
          <button
            className="button danger"
            type="button"
            onClick={() => {
              setCloseRequest(null)
              void ResolveCloseAction('exit')
            }}
          >
            <Power size={16} />
            直接退出
          </button>
        </div>
      </form>
    </div>
  )

  if (!snapshot) {
    return (
      <>
        <div className="startup-screen">
          <div className="brand-mark large">
            <Link2 size={24} />
          </div>
          <strong>SrelmB站玩法连接器</strong>
          <span>{loadError ? `启动失败：${loadError}` : '正在载入应用状态…'}</span>
        </div>
      {closeRequestDialog}
      </>
    )
  }

  const enabledCount = snapshot.plugins.filter((item) => item.enabled).length
  const runningCount = snapshot.plugins.filter((item) => item.running).length
  const activeNavigation = navigation.find((item) => item.key === activePage)!
  const pluginUpdates = updateState?.plugins ?? {}
  const pluginUpdateCount = Object.values(pluginUpdates).filter((item) => item.updateAvailable).length
  const baseUpdatePending = Boolean(updateState?.base?.updateAvailable && !updateState.base.ignored)
  const baseProgress = updateProgress?.target === 'base' ? updateProgress : null
  const showBaseUpdateBanner = Boolean(
    updateState?.base?.staged || baseUpdatePending || baseProgress,
  )
  const availableUpdateCount = (baseUpdatePending ? 1 : 0) + pluginUpdateCount

  const handleCheckUpdates = () =>
    execute('check-updates', async () => {
      const next = await CheckUpdates(true)
      setUpdateState(next)
      if (!batchRunningRef.current) {
        setBatchUpdateRun(null)
      }
      if (next.forceRollbackRequired) {
        setStartupChangelogOpen(false)
        setOneClickError('')
        setOneClickStatus('')
        setStartupUpdateOpen(true)
        showNotice('检测到已撤回版本，必须回退至上一稳定版', 'error')
        return
      }
      const count =
        (next.base?.updateAvailable ? 1 : 0) +
        Object.values(next.plugins ?? {}).filter((item) => item.updateAvailable).length
      showNotice(count > 0 ? `发现 ${count} 项可用更新` : '当前底座和已安装插件均已是最新版本', 'info')
    })

  const handleSetUpdateChannel = (nextChannel: 'stable' | 'beta') => {
    if (!updateState || updateState.channel === nextChannel) return
    void execute('update-channel', async () => {
      const next = await SetUpdateChannel(nextChannel)
      setUpdateState(next)
      if (!batchRunningRef.current) {
        setBatchUpdateRun(null)
      }
      if (next.forceRollbackRequired) {
        setStartupChangelogOpen(false)
        setOneClickError('')
        setOneClickStatus('')
        setStartupUpdateOpen(true)
      }
      showNotice(
        nextChannel === 'beta'
          ? '已切换至测试通道（Beta），将保持静默不弹自动更新提示'
          : '已切换回稳定通道（Stable）',
        'info',
      )
    })
  }

  const handleDownloadBaseUpdate = () =>
    execute(
      'download-base-update',
      async () => {
        const next = await DownloadBaseUpdate()
        setUpdateState(next)
      },
      '底座更新包已下载就绪，可随时重启生效',
    )

  const handleApplyBaseRestart = () => {
    const targetVer = updateState?.base?.stagedVersion || updateState?.base?.latestVersion || ''
    confirmAndRun(
      '立即重启并更新底座',
      `即将把底座升级到 v${targetVer}。过程会短暂断开直播连接，重启完成后会自动恢复当前运行中的插件，B站登录态与插件数据不会丢失。`,
      '立即重启更新',
      'primary',
      async () => {
        await ApplyBaseUpdateAndRestart()
      },
    )
  }

  const handleUpdatePluginOnline = (name: string) => {
    const item = snapshot.plugins.find((p) => p.name === name)
    const remote = pluginUpdates[name]
    const run = async () => {
      await execute(
        `online-update:${name}`,
        async () => {
          const next = await UpdatePluginOnline(name)
          applySnapshot(next)
          setDetail(null)
          setUpdateState(await GetUpdateState())
          setBatchUpdateRun((current) => {
            if (!current || current.running || !current.items[name]) return current
            const nextRun: BatchUpdateRunState = {
              ...current,
              items: {
                ...current.items,
                [name]: { ...current.items[name], status: 'done', error: undefined },
              },
            }
            const summary = summarizeBatchRun(nextRun)
            if (
              summary.error === 0 &&
              summary.cancelled === 0 &&
              summary.pending === 0 &&
              summary.updating === 0
            ) {
              return null
            }
            return { ...nextRun, completedCount: summary.done }
          })
        },
        `插件 ${pluginLabel(name)} 已热更新至 v${remote?.latestVersion || ''}`,
        { refreshOnError: true, rethrow: true },
      ).catch(() => {
        setUpdateProgress((cur) => (cur?.target === name ? null : cur))
      })
    }
    if (item?.running && Boolean(item?.permissions?.keyboardMouse || item?.permissions?.overlay)) {
      confirmAndRun(
        `确认热更新 ${pluginLabel(name)}`,
        `检测到「${pluginLabel(name)}」正在运行且声明了键鼠接管或覆盖层权限，立即热更新会短暂停止插件并自动重启恢复。是否现在热更新？`,
        '立即热更新',
        'primary',
        run,
      )
      return
    }
    void run()
  }

  const runBatchUpdateTargets = (rawNames: string[]) => {
    if (batchRunningRef.current || anyBusy) return
    const wanted = new Set(rawNames)
    const targetEntries: UpdatablePluginEntry[] = updatablePlugins.filter(
      (entry) => wanted.has(entry.plugin.name) && entry.update.compatible,
    )
    if (targetEntries.length === 0) return

    const executeBatch = async () => {
      if (batchRunningRef.current) return
      batchRunningRef.current = true
      batchCancelRef.current = false
      setBatchPanelOpen(true)

      const order = targetEntries.map((entry) => entry.plugin.name)
      const currentItems: Record<string, BatchPluginItemState> = {}
      for (const entry of targetEntries) {
        currentItems[entry.plugin.name] = {
          name: entry.plugin.name,
          displayName: entry.update.displayName || entry.plugin.displayName || entry.plugin.name,
          fromVersion: entry.plugin.version,
          toVersion: entry.update.latestVersion,
          status: 'pending',
        }
      }

      let completedCount = 0
      setBatchUpdateRun({
        running: true,
        cancelRequested: false,
        total: targetEntries.length,
        completedCount: 0,
        currentName: order[0],
        currentIndex: 1,
        items: { ...currentItems },
        order,
      })

      try {
        await execute('batch-online-update', async () => {
          for (let index = 0; index < targetEntries.length; index += 1) {
            const entry = targetEntries[index]
            const name = entry.plugin.name

            if (batchCancelRef.current) {
              for (let rem = index; rem < targetEntries.length; rem += 1) {
                const remName = targetEntries[rem].plugin.name
                currentItems[remName] = { ...currentItems[remName], status: 'cancelled' }
              }
              break
            }

            currentItems[name] = {
              ...currentItems[name],
              status: 'updating',
              error: undefined,
            }
            setBatchUpdateRun({
              running: true,
              cancelRequested: batchCancelRef.current,
              total: targetEntries.length,
              completedCount,
              currentName: name,
              currentIndex: index + 1,
              items: { ...currentItems },
              order,
            })

            try {
              const next = await UpdatePluginOnline(name)
              applySnapshot(next)
              setDetail(null)
              currentItems[name] = {
                ...currentItems[name],
                status: 'done',
                error: undefined,
              }
              completedCount += 1
            } catch (error) {
              const errMsg = formatError(error)
              currentItems[name] = {
                ...currentItems[name],
                status: 'error',
                error: errMsg,
              }
              setUpdateProgress((cur) => (cur?.target === name ? null : cur))
              try {
                applySnapshot(await GetSnapshot())
              } catch {
                // 忽略刷新快照异常，保留单插件失败原因
              }
              if (errMsg.includes('应用正在关闭')) {
                for (let rem = index + 1; rem < targetEntries.length; rem += 1) {
                  const remName = targetEntries[rem].plugin.name
                  currentItems[remName] = { ...currentItems[remName], status: 'cancelled' }
                }
                break
              }
            }

            setBatchUpdateRun({
              running: true,
              cancelRequested: batchCancelRef.current,
              total: targetEntries.length,
              completedCount,
              currentName: name,
              currentIndex: index + 1,
              items: { ...currentItems },
              order,
            })
          }

          try {
            setUpdateState(await GetUpdateState())
          } catch {
            // 保留批量结果视图，不掩盖各插件更新状态
          }

          const finalState: BatchUpdateRunState = {
            running: false,
            cancelRequested: batchCancelRef.current,
            total: targetEntries.length,
            completedCount,
            currentName: '',
            currentIndex: targetEntries.length,
            items: { ...currentItems },
            order,
          }
          const summary = summarizeBatchRun(finalState)
          if (summary.error === 0 && summary.cancelled === 0) {
            setBatchUpdateRun(null)
            showNotice(`已完成 ${summary.done} 个插件批量热更新`, 'success')
          } else if (summary.error > 0) {
            setBatchUpdateRun(finalState)
            const cancelPart = summary.cancelled > 0 ? `，取消 ${summary.cancelled} 个` : ''
            showNotice(
              `批量热更新完成：成功 ${summary.done} 个，失败 ${summary.error} 个${cancelPart}`,
              'error',
            )
          } else {
            setBatchUpdateRun(finalState)
            showNotice(
              `已停止剩余批量更新：已完成 ${summary.done} 个，已取消 ${summary.cancelled} 个`,
              'info',
            )
          }
        })
      } finally {
        batchRunningRef.current = false
        batchCancelRef.current = false
      }
    }

    const highPrivilegeTargets = findHighPrivilegeRunningTargets(
      snapshot.plugins,
      targetEntries.map((entry) => entry.plugin.name),
    )
    if (highPrivilegeTargets.length > 0) {
      const namesText = highPrivilegeTargets
        .map((item) => item.displayName || item.name)
        .join('、')
      confirmAndRun(
        '确认批量热更新插件',
        `检测到「${namesText}」正在运行且声明了键鼠接管或覆盖层权限。本次共将热更新 ${targetEntries.length} 个插件，运行中的插件会短暂停止并自动重启恢复。是否继续？`,
        '立即批量热更新',
        'primary',
        executeBatch,
      )
      return
    }
    void executeBatch()
  }

  const handleBatchUpdateSelected = () => {
    runBatchUpdateTargets(batchSelectedNames)
  }

  const handleRetryFailedBatchUpdates = () => {
    if (!batchUpdateRun || batchUpdateRun.running) return
    const failedNames = batchUpdateRun.order.filter(
      (name) => batchUpdateRun.items[name]?.status === 'error',
    )
    runBatchUpdateTargets(failedNames)
  }

  const handleCancelRemainingBatchUpdates = () => {
    if (!batchRunningRef.current) return
    batchCancelRef.current = true
    setBatchUpdateRun((current) =>
      current && current.running ? { ...current, cancelRequested: true } : current,
    )
  }

  const handleToggleSelectUpdate = (name: string, checked: boolean) => {
    setBatchSelectedNames((current) => {
      if (checked) {
        return current.includes(name) ? current : [...current, name]
      }
      return current.filter((item) => item !== name)
    })
  }

  const handleToggleSelectAllUpdates = (checked: boolean) => {
    if (!checked) {
      setBatchSelectedNames([])
      return
    }
    setBatchSelectedNames(
      updatablePlugins
        .filter((entry) => entry.update.compatible)
        .map((entry) => entry.plugin.name),
    )
  }

  const handleUpgradeBaseFromPluginPrompt = () => {
    if (updateState?.base?.staged) {
      handleApplyBaseRestart()
      return
    }
    if (updateState?.base?.updateAvailable) {
      void handleDownloadBaseUpdate()
      return
    }
    void handleCheckUpdates()
  }

  const handleInstallPluginOnline = (name: string, displayName: string) =>
    execute(
      `online-install:${name}`,
      async () => {
        const next = await InstallPluginOnline(name)
        applySnapshot(next)
        setUpdateState(await GetUpdateState())
      },
      `已在线安装插件 ${displayName || name}`,
    )

  const isForceRollback = Boolean(updateState?.forceRollbackRequired)
  const startupBasePending = Boolean(updateState?.base?.updateAvailable && !updateState.base.ignored)
  const startupPluginList = Object.values(pluginUpdates).filter((item) =>
    isForceRollback ? item.rollbackRequired : item.updateAvailable,
  )
  const startupShowBase = isForceRollback ? Boolean(updateState?.base?.rollbackRequired) : startupBasePending
  const startupCompatiblePlugins = startupPluginList.filter((item) => item.compatible)
  const canOneClickBase = Boolean(startupShowBase && updateState?.base?.writable)
  const canOneClickUpdate = startupCompatiblePlugins.length > 0 || canOneClickBase

  const handleOneClickUpdate = async () => {
    if (oneClickRunningRef.current || !updateState) return
    oneClickRunningRef.current = true
    setOneClickRunning(true)
    setOneClickError('')
    setOneClickStatus('正在准备一键更新…')
    const succeeded: string[] = []
    const failed: string[] = []
    try {
      await execute('one-click-update', async () => {
        for (let index = 0; index < startupCompatiblePlugins.length; index += 1) {
          const item = startupCompatiblePlugins[index]
          setOneClickStatus(
            `正在更新插件 ${item.displayName || item.name} (${index + 1}/${startupCompatiblePlugins.length})…`,
          )
          try {
            const next = await UpdatePluginOnline(item.name)
            applySnapshot(next)
            setDetail(null)
            succeeded.push(item.displayName || item.name)
          } catch (error) {
            failed.push(`${item.displayName || item.name}：${formatError(error)}`)
          }
        }
        let latestState: main.UpdateStateView
        try {
          latestState = await GetUpdateState()
          setUpdateState(latestState)
        } catch (error) {
          setOneClickError(`读取更新状态失败：${formatError(error)}`)
          throw error
        }

        if (failed.length > 0) {
          setOneClickError(`部分插件更新失败：${failed.join('；')}。请先处理后再继续。`)
          throw new Error(failed.join('；'))
        }

        const shouldUpgradeBase = Boolean(
          (isForceRollback ? latestState.base?.rollbackRequired : latestState.base?.updateAvailable && !latestState.base.ignored) &&
            latestState.base?.writable,
        )
        if (shouldUpgradeBase) {
          try {
            if (!latestState.base.staged) {
              setOneClickStatus(`正在下载底座 v${latestState.base.latestVersion}…`)
              const afterDownload = await DownloadBaseUpdate()
              setUpdateState(afterDownload)
            }
            setOneClickStatus('正在重启应用底座并恢复运行中插件…')
            await ApplyBaseUpdateAndRestart()
          } catch (error) {
            setOneClickError(`底座更新失败：${formatError(error)}`)
            throw error
          }
          return
        }

        const hasRemaining =
          (latestState.base?.updateAvailable && !latestState.base.ignored) ||
          Object.values(latestState.plugins ?? {}).some((pl) => pl.updateAvailable)
        if (!hasRemaining) {
          setStartupUpdateOpen(false)
        }
        if (succeeded.length > 0) {
          showNotice(`已完成 ${succeeded.length} 个插件一键更新`, 'success')
        }
      })
    } finally {
      oneClickRunningRef.current = false
      setOneClickRunning(false)
      setOneClickStatus('')
    }
  }

  return (
    <div className="app-shell">
      <aside className="sidebar">
        <div className="brand">
          <div className="brand-mark">
            <Link2 size={20} />
          </div>
          <div className="brand-copy">
            <strong>Srelm</strong>
            <span>B站玩法连接器</span>
          </div>
        </div>

        <nav className="primary-nav" aria-label="主导航" data-tour-id="sidebar-nav">
          {navigation.map((item) => {
            const Icon = item.icon
            const active = activePage === item.key
            return (
              <button
                className={`nav-item ${active ? 'active' : ''}`}
                key={item.key}
                onClick={() => selectPage(item.key)}
                title={item.label}
                type="button"
              >
                <Icon size={18} />
                <span className="nav-copy">
                  <strong>{item.label}</strong>
                  <small>{item.caption}</small>
                </span>
                {active && <ChevronRight className="nav-arrow" size={15} />}
              </button>
            )
          })}
        </nav>

        <SidebarFeedbackCard copied={feedbackCopied} onCopy={handleCopyFeedbackGroup} />

        <div className="sidebar-foot">
          <div className="runtime-line">
            <span className={`status-dot ${runningCount > 0 ? 'online' : ''}`} />
            <span>
              {runningCount} 运行中 / {enabledCount} 已启用
            </span>
          </div>
          <div className="version-line">
            <span className="version-number">v{snapshot.app.version}</span>
            <div className="sidebar-update-actions">
              <button
                className="sidebar-update-btn"
                disabled={anyBusy || Boolean(updateState?.checking)}
                onClick={() => void handleCheckUpdates()}
                title="检查底座与插件在线更新"
                type="button"
              >
                <RotateCw className={updateState?.checking || isBusyKey('check-updates') ? 'spin' : ''} size={12} />
                <span>{updateState?.checking ? '检查中' : '检查更新'}</span>
                {availableUpdateCount > 0 && <span className="sidebar-update-dot" />}
              </button>
              <button
                aria-label="更新设置"
                className="sidebar-update-gear"
                onClick={() => setUpdatePrefsOpen((prev) => !prev)}
                title="在线更新偏好设置"
                type="button"
              >
                <Settings2 size={13} />
              </button>
            </div>
          </div>
          {(updateState?.base?.currentYanked || updateState?.base?.currentIsBeta || updateState?.channel === 'beta') && (
            <div className="sidebar-version-badges">
              {updateState?.base?.currentYanked && (
                <span className="yanked-badge" title="当前底座版本已被撤回，必须回退至稳定版">
                  已撤回
                </span>
              )}
              {!updateState?.base?.currentYanked && updateState?.base?.currentIsBeta && (
                <span className="beta-badge" title="当前运行的是测试版底座">
                  测试版
                </span>
              )}
              {updateState?.channel === 'beta' && (
                <button
                  className="channel-beta-pill"
                  onClick={() => setUpdatePrefsOpen(true)}
                  title="当前处于测试通道（静默不弹窗），点击打开更新设置切回稳定通道"
                  type="button"
                >
                  测试通道
                </button>
              )}
            </div>
          )}
        </div>
      </aside>

      <main className="workspace">
        <header className="workspace-header">
          <div>
            <p className="eyebrow">{activeNavigation.caption}</p>
            <h1>{activeNavigation.label}</h1>
          </div>
          <div className="header-status">
            <button
              className="button secondary header-guide-btn"
              onClick={openBaseTour}
              title="随时重看零基础新手教学"
              type="button"
            >
              <HelpCircle size={15} />
              <span>新手教学</span>
            </button>
            {snapshot.app.isElevated ? (
              <div
                className="elevation-state ok"
                title="已开启游戏兼容（管理员模式），玩全屏游戏时按键和锁链也能正常响应"
              >
                <ShieldCheck size={15} />
                <span>游戏兼容已开启</span>
              </div>
            ) : (
              shouldShowElevationAction(snapshot.app.isElevated, snapshot.plugins) && (
                <button
                  className="elevation-state warn"
                  disabled={anyBusy}
                  onClick={requestRestartAsAdmin}
                  title="玩全屏游戏时如果发现按键或锁链没反应，点这里以管理员身份重启就能解决"
                  type="button"
                >
                  <ShieldAlert size={15} />
                  <span>开启游戏兼容（管理员重启）</span>
                </button>
              )
            )}
            <div className={`credential-state ${snapshot.live.credentialConfigured ? 'ok' : 'warn'}`}>
              {snapshot.live.credentialConfigured ? (
                <ShieldCheck size={16} />
              ) : (
                <ShieldAlert size={16} />
              )}
              <span>
                {snapshot.live.credentialConfigured
                  ? `${snapshot.auth.uname || 'B站账号'}已登录`
                  : 'B站账号未登录'}
              </span>
            </div>
            <div className="plugin-summary">
              <CircleDot size={16} />
              <span>{runningCount} 个插件运行中</span>
            </div>
          </div>
        </header>

        <section className="workspace-body">
          {updatePrefsOpen && updateState && (
            <div className="update-prefs-bar">
              <div className="update-prefs-title">
                <strong>在线更新设置</strong>
                <span>
                  {updateState.checkedAt
                    ? `上次检查：${formatUpdateTime(updateState.checkedAt)}`
                    : '尚未检查过在线更新'}
                  {updateState.channel === 'beta'
                    ? ' · 测试通道保持静默，不弹自动更新提示，可手动更新测试版或稳定版'
                    : ''}
                  {updateState.lastError ? ` · 异常：${updateState.lastError}` : ''}
                </span>
              </div>
              <div className="update-prefs-controls">
                <div className="channel-segmented" role="group" aria-label="更新通道">
                  <button
                    className={`channel-seg-btn ${updateState.channel !== 'beta' ? 'active' : ''}`}
                    disabled={anyBusy}
                    onClick={() => handleSetUpdateChannel('stable')}
                    type="button"
                  >
                    稳定版
                  </button>
                  <button
                    className={`channel-seg-btn ${updateState.channel === 'beta' ? 'active beta' : ''}`}
                    disabled={anyBusy}
                    onClick={() => handleSetUpdateChannel('beta')}
                    title="测试通道不弹自动更新提示，仅手动更新；仍可正常更新稳定版"
                    type="button"
                  >
                    测试版 (Beta)
                  </button>
                </div>
                <label className="update-pref-check">
                  <input
                    checked={updateState.autoCheckOnStartup}
                    disabled={anyBusy}
                    onChange={(event) =>
                      void execute('update-prefs', async () => {
                        setUpdateState(
                          await SetUpdatePrefs(event.target.checked, updateState.allowFallbackMirror),
                        )
                      })
                    }
                    type="checkbox"
                  />
                  <span>启动时自动检查更新</span>
                </label>
                <label className="update-pref-check">
                  <input
                    checked={updateState.allowFallbackMirror}
                    disabled={anyBusy}
                    onChange={(event) =>
                      void execute('update-prefs', async () => {
                        setUpdateState(
                          await SetUpdatePrefs(updateState.autoCheckOnStartup, event.target.checked),
                        )
                      })
                    }
                    type="checkbox"
                  />
                  <span>主源繁忙时回退 GitHub 备用源</span>
                </label>
                <button
                  className="button subtle small-btn"
                  onClick={() => setUpdatePrefsOpen(false)}
                  type="button"
                >
                  收起
                </button>
              </div>
            </div>
          )}

          {showBaseUpdateBanner && updateState && (
            <div
              className={`base-update-banner ${updateState.base.rollbackRequired ? 'rollback' : updateState.base.staged ? 'ready' : ''}`}
            >
              <div className="base-update-main">
                <div className="base-update-copy">
                  <div className="base-update-heading">
                    {updateState.base.rollbackRequired ? <AlertCircle size={17} /> : <ArrowUpCircle size={17} />}
                    <strong>
                      {updateState.base.rollbackRequired
                        ? updateState.base.staged
                          ? `稳定回退版 v${updateState.base.stagedVersion} 已就绪，请立即重启回退`
                          : `当前底座 v${updateState.base.currentVersion} 已被撤回，需回退至稳定版 v${updateState.base.latestVersion}`
                        : updateState.base.staged
                          ? `底座 v${updateState.base.stagedVersion} 已下载就绪，可重启生效`
                          : `发现底座新版本 v${updateState.base.latestVersion}`}
                    </strong>
                    {updateState.base.rollbackRequired && (
                      <span className="yanked-badge">已撤回</span>
                    )}
                    {!updateState.base.rollbackRequired && updateState.base.latestStability === 'beta' && (
                      <span className="beta-badge">测试版</span>
                    )}
                    {updateState.base.size > 0 && (
                      <span className="update-size-pill">{formatBytes(updateState.base.size)}</span>
                    )}
                  </div>
                  {updateState.base.rollbackRequired && (
                    <p className="base-update-warn">
                      回退仅替换主程序文件，您的 B 站登录态、配置文件与插件数据将完整保留。
                    </p>
                  )}
                  {!updateState.base.writable && updateState.base.readOnlyReason && (
                    <p className="base-update-warn">{updateState.base.readOnlyReason}</p>
                  )}
                  {baseProgress && (
                    <div className="update-progress-wrap">
                      <div className="update-progress-bar">
                        <div
                          className="update-progress-fill"
                          style={{ width: `${Math.min(100, Math.max(4, baseProgress.percent))}%` }}
                        />
                      </div>
                      <span className="update-progress-text">
                        {formatProgressText(baseProgress)}
                      </span>
                    </div>
                  )}
                  {baseChangelogOpen && updateState.base.changelog && (
                    <pre className="update-changelog">{updateState.base.changelog}</pre>
                  )}
                </div>
                <div className="base-update-actions">
                  {updateState.base.changelog && (
                    <button
                      className="button subtle small-btn"
                      onClick={() => setBaseChangelogOpen((prev) => !prev)}
                      type="button"
                    >
                      {baseChangelogOpen ? '收起说明' : '更新说明'}
                    </button>
                  )}
                  {!updateState.base.rollbackRequired && !updateState.base.staged && updateState.base.latestVersion && (
                    <button
                      className="button subtle small-btn"
                      disabled={anyBusy}
                      onClick={() =>
                        void execute('ignore-base-update', async () => {
                          setUpdateState(await IgnoreBaseUpdate(updateState.base.latestVersion))
                        })
                      }
                      type="button"
                    >
                      忽略此版本
                    </button>
                  )}
                  {updateState.base.staged ? (
                    <button
                      className="button primary small-btn"
                      disabled={anyBusy}
                      onClick={handleApplyBaseRestart}
                      type="button"
                    >
                      <RotateCw size={14} />
                      {updateState.base.rollbackRequired ? '立即重启回退' : '立即重启更新'}
                    </button>
                  ) : (
                    <button
                      className="button primary small-btn"
                      disabled={anyBusy || !updateState.base.writable}
                      onClick={() => void handleDownloadBaseUpdate()}
                      type="button"
                    >
                      <Download size={14} />
                      {isBusyKey('download-base-update')
                        ? '正在下载…'
                        : updateState.base.rollbackRequired
                          ? '下载稳定版回退'
                          : '下载更新'}
                    </button>
                  )}
                </div>
              </div>
            </div>
          )}

          {activePage === 'live' && (
            <LivePage
              auth={snapshot.auth}
              live={snapshot.live}
              busy={isBusyKey('save-live')}
              connectionBusy={isBusyKey('connect-live') || isBusyKey('disconnect-live')}
              authBusy={
                isBusyKey('start-qr') ||
                isBusyKey('restore-auth') ||
                isBusyKey('logout-bili')
              }
              onStartLogin={() =>
                execute(
                  'start-qr',
                  async () => {
                    const next = await StartQrLogin()
                    applyAuthView(next)
                  },
                  '二维码已生成',
                )
              }
              onRefreshLogin={() =>
                execute(
                  'start-qr',
                  async () => {
                    const next = await StartQrLogin()
                    applyAuthView(next)
                  },
                  '二维码已刷新',
                )
              }
              onRestoreSession={() =>
                execute(
                  'restore-auth',
                  async () => {
                    const next = await RestoreBilibiliSession()
                    applyAuthView(next)
                    showNotice(
                      next.phase === 'success' ? '账号会话已恢复' : next.message,
                      next.phase === 'success' ? 'success' : 'error',
                    )
                  },
                )
              }
              onLogout={() =>
                confirmAndRun(
                  '退出 B站登录',
                  '退出后会停止后续直播连接，并删除本机加密会话。',
                  '退出登录',
                  'danger',
                  async () => {
                    const next = await LogoutBilibili()
                    applyAuthView(next)
                  },
                )
              }
              onSave={(room, autoConnect) =>
                execute(
                  'save-live',
                  async () => {
                    const next = await SaveLiveConnection(room, autoConnect)
                    applySnapshot(next)
                  },
                  '默认直播间已保存',
                )
              }
              onConnect={(room) =>
                execute('connect-live', async () => {
                  const next = await ConnectLive(room)
                  applyLiveConnection(next)
                })
              }
              onDisconnect={() =>
                execute(
                  'disconnect-live',
                  async () => {
                    const next = await DisconnectLive()
                    applyLiveConnection(next)
                  },
                  '直播连接已断开',
                )
              }
            />
          )}

          {activePage === 'plugins' && !detail && (
            <PluginsPage
              plugins={snapshot.plugins}
              selected={selectedPlugin}
              anyBusy={anyBusy}
              isBusyKey={isBusyKey}
              onSelect={setSelectedPlugin}
              onEnter={enterPlugin}
              onToggle={(name, enabled) =>
                execute(
                  `toggle:${name}`,
                  async () => {
                    const next = await SetPluginEnabled(name, enabled)
                    applySnapshot(next)
                  },
                  enabled
                    ? `已启用插件 ${pluginLabel(name)}`
                    : `已停用插件 ${pluginLabel(name)}`,
                )
              }
              onStart={(name) =>
                execute(
                  `start:${name}`,
                  async () => {
                    const next = await StartPlugin(name)
                    applySnapshot(next)
                  },
                  `插件 ${pluginLabel(name)} 已启动`,
                )
              }
              onStop={(name) =>
                confirmAndRun(
                  '停止插件',
                  `停止 ${pluginLabel(name)} 后，其详情页会关闭。`,
                  '停止插件',
                  'danger',
                  async () => {
                    const next = await StopPlugin(name)
                    applySnapshot(next)
                  },
                )
              }
              onRefresh={() =>
                execute(
                  'refresh-plugins',
                  async () => {
                    const next = await RefreshPlugins()
                    applySnapshot(next)
                  },
                  '插件列表已刷新',
                )
              }
              onImportZip={() =>
                execute(
                  'import-zip',
                  async () => {
                    const next = await ImportPluginZip()
                    applySnapshot(next)
                  },
                  '插件导入完成',
                )
              }
              onImportFolder={() =>
                execute(
                  'import-folder',
                  async () => {
                    const next = await ImportPluginFolder()
                    applySnapshot(next)
                  },
                  '插件导入完成',
                )
              }
              onUpdateZip={(name) =>
                name
                  ? execute(
                      'update-zip',
                      async () => {
                        const next = await UpdatePluginZip(name)
                        applySnapshot(next)
                        setDetail(null)
                      },
                      `插件 ${pluginLabel(name)} 已更新，请重新启动`,
                      { refreshOnError: true },
                    )
                  : Promise.resolve()
              }
              onUpdateFolder={(name) =>
                name
                  ? execute(
                      'update-folder',
                      async () => {
                        const next = await UpdatePluginFolder(name)
                        applySnapshot(next)
                        setDetail(null)
                      },
                      `插件 ${pluginLabel(name)} 已更新，请重新启动`,
                      { refreshOnError: true },
                    )
                  : Promise.resolve()
              }
              onUninstall={(name) =>
                name &&
                confirmAndRun(
                  '卸载插件',
                  `这会停止并删除 ${pluginLabel(name)} 及其用户数据，无法撤销。`,
                  '卸载插件',
                  'danger',
                  async () => {
                    const next = await UninstallPlugin(name)
                    applySnapshot(next)
                    setDetail(null)
                  },
                )
              }
              onStartAll={() =>
                execute(
                  'start-all',
                  async () => {
                    const next = await StartEnabledPlugins()
                    applySnapshot(next)
                  },
                  '已启动全部可启动插件',
                )
              }
              onStopAll={() =>
                confirmAndRun(
                  '停止全部插件',
                  '这会停止所有运行中的插件，并关闭当前插件详情页。',
                  '停止全部',
                  'danger',
                  async () => {
                    const next = await StopAllPlugins()
                    applySnapshot(next)
                  },
                )
              }
              updateState={updateState}
              updateProgress={updateProgress}
              updatablePlugins={updatablePlugins}
              batchSelectedNames={batchSelectedNames}
              batchUpdateRun={batchUpdateRun}
              batchPanelOpen={batchPanelOpen}
              onToggleBatchPanel={() => setBatchPanelOpen((prev) => !prev)}
              onToggleBatchSelect={handleToggleSelectUpdate}
              onToggleBatchSelectAll={handleToggleSelectAllUpdates}
              onBatchUpdateSelected={handleBatchUpdateSelected}
              onRetryFailedBatchUpdates={handleRetryFailedBatchUpdates}
              onCancelRemainingBatchUpdates={handleCancelRemainingBatchUpdates}
              onDismissBatchRun={() => setBatchUpdateRun(null)}
              onCheckUpdates={() => void handleCheckUpdates()}
              onUpdateOnline={(name) => handleUpdatePluginOnline(name)}
              onInstallOnline={(name, displayName) => void handleInstallPluginOnline(name, displayName)}
              onUpgradeBase={handleUpgradeBaseFromPluginPrompt}
            />
          )}

          {activePage === 'plugins' && detail && (
            <PluginDetailPage
              detail={detail}
              tab={pluginTab}
              isElevated={Boolean(snapshot.app.isElevated)}
              anyBusy={anyBusy}
              isBusyKey={isBusyKey}
              configDraft={configDraft}
              scanOptions={scanOptions}
              onBack={leaveDetail}
              onTab={setPluginTab}
              onRegisterGuard={(controller) => {
                detailGuardRef.current = controller
              }}
              onRequestUnsavedGuard={(req) => setUnsavedGuard(req)}
              onResetConfigDraft={() => {
                setConfigDraft({ ...detail.config })
              }}
              onRefreshDetail={() => void refreshPluginDetail(detail.plugin.name)}
              onOpenGuide={() => setPluginTourOpen(true)}
              onRestartAsAdmin={requestRestartAsAdmin}
              onNotice={showNotice}
              onRefreshLicense={async () => {
                let next!: main.PluginLicenseStatus
                await execute(
                  `license-refresh:${detail.plugin.name}`,
                  async () => {
                    next = await GetPluginLicenseStatus(detail.plugin.name)
                    applyPluginLicense(detail.plugin.name, next)
                  },
                  '授权状态已刷新',
                  { rethrow: true },
                )
                return next
              }}
              onActivateLicense={async (key) => {
                let next!: main.PluginLicenseStatus
                await execute(
                  `license-activate:${detail.plugin.name}`,
                  async () => {
                    next = await ActivatePluginLicense(detail.plugin.name, key)
                    applyPluginLicense(detail.plugin.name, next)
                  },
                  '插件授权已激活',
                  { rethrow: true },
                )
                return next
              }}
              onUnbindLicense={async () => {
                let next!: main.PluginLicenseStatus
                await execute(
                  `license-unbind:${detail.plugin.name}`,
                  async () => {
                    next = await UnbindPluginLicense(detail.plugin.name)
                    applyPluginLicense(detail.plugin.name, next)
                  },
                  '已完成解绑换机',
                  { rethrow: true },
                )
                return next
              }}
              onLicenseEvent={(status) => applyPluginLicense(detail.plugin.name, status)}
              onConfigChange={(key, value) =>
                setConfigDraft((current) => ({ ...current, [key]: value }))
              }
              onScan={(key) => {
                const targetName = detail.plugin.name
                const session = detailSessionRef.current
                return execute(`scan:${key}`, async () => {
                  const values = await ScanPluginOptions(targetName, key)
                  if (session !== detailSessionRef.current || activePluginNameRef.current !== targetName) return
                  setScanOptions((current) => ({ ...current, [key]: values }))
                  if (values.length > 0) {
                    setConfigDraft((current) => ({ ...current, [key]: values[0] }))
                  }
                  showNotice(`已扫描到 ${values.length} 个可选项`, 'info')
                })
              }}
              onSaveConfig={async () => {
                const targetName = detail.plugin.name
                const session = detailSessionRef.current
                const payload = { ...configDraft }
                let saved = false
                await execute(
                  'save-config',
                  async () => {
                    const next = await SavePluginConfig(targetName, payload)
                    saved = true
                    if (session !== detailSessionRef.current || activePluginNameRef.current !== targetName) return
                    setDetail(next)
                    setConfigDraft({ ...next.config })
                  },
                  '插件配置已保存',
                )
                return saved
              }}
              onSaveFile={async (path, content) => {
                const targetName = detail.plugin.name
                const session = detailSessionRef.current
                let saved = false
                await execute(
                  `save-file:${path}`,
                  async () => {
                    const next = await SavePluginFile(targetName, path, content)
                    saved = true
                    if (session !== detailSessionRef.current || activePluginNameRef.current !== targetName) return
                    setDetail(next)
                  },
                  '插件文件已保存',
                )
                return saved
              }}
              onAction={(action) => {
                const run = async (value?: number) => {
                  const next =
                    value === undefined
                      ? await RunPluginAction(detail.plugin.name, action.id)
                      : await RunPluginActionWithValue(detail.plugin.name, action.id, value)
                  applySnapshot(next)
                  showNotice(`已执行：${action.label}`)
                }
                if (action.input) {
                  setConfirmRequest({
                    title: action.label,
                    message: action.description || '请输入操作参数。',
                    confirmLabel: '确认设置',
                    tone: 'primary',
                    input: {
                      label: action.input.label,
                      value: '',
                      min: action.input.min,
                      max: action.input.max,
                      placeholder: action.input.placeholder,
                    },
                    action: run,
                  })
                  return
                }
                if (action.confirm) {
                  setConfirmRequest({
                    title: action.label,
                    message: action.description || '该操作会立即改变插件状态。',
                    confirmLabel: action.label,
                    tone: 'primary',
                    action: run,
                  })
                  return
                }
                execute(`action:${action.id}`, () => run())
              }}
            />
          )}

          {activePage === 'simulator' && (
            <SimulatorPage
              plugins={snapshot.plugins}
              busy={isBusyKey('simulate')}
              onSend={(request) =>
                execute('simulate', async () => {
                  const result = await SendSimulator(request)
                  applySnapshot(result.snapshot)
                  showNotice(result.message, result.targets.length ? 'success' : 'info')
                })
              }
            />
          )}

          {activePage === 'logs' && (
            <LogsPage
              logs={logEntries}
              busy={isBusyKey('clear-logs')}
              onClear={() =>
                execute(
                  'clear-logs',
                  async () => {
                    const next = await ClearLogs()
                    applySnapshot(next)
                  },
                  '日志已清空',
                )
              }
              onCopy={() => {
                const latest = logEntries
                  .slice(-20)
                  .map((entry) => entry.line)
                  .join('\n')
                ClipboardSetText(latest)
                  .then((copied) =>
                    showNotice(
                      copied ? '已复制最新 20 条日志' : '复制日志失败',
                      copied ? 'success' : 'error',
                    ),
                  )
                  .catch((error) => showNotice(formatError(error), 'error'))
              }}
            />
          )}
        </section>
      </main>

      {notice && (
        <div className={`toast ${notice.tone}`} role="status">
          {notice.tone === 'error' ? (
            <AlertCircle size={17} />
          ) : notice.tone === 'success' ? (
            <Check size={17} />
          ) : (
            <CircleDot size={17} />
          )}
          <span>{notice.text}</span>
          <button type="button" onClick={() => setNotice(null)} title="关闭提示">
            <X size={15} />
          </button>
        </div>
      )}

      {startupUpdateOpen && updateState && (
        <div className="modal-backdrop" role="presentation">
          <form
            className="confirm-dialog startup-update-dialog"
            ref={startupUpdateDialogRef}
            role="dialog"
            aria-labelledby="startup-update-title"
            aria-modal="true"
            onSubmit={(event) => {
              event.preventDefault()
              void handleOneClickUpdate()
            }}
          >
            <div className="confirm-icon">
              {isForceRollback ? <AlertCircle size={22} /> : <ArrowUpCircle size={22} />}
            </div>
            <div className="startup-update-body">
              <h2 id="startup-update-title">
                {isForceRollback ? '检测到已撤回版本，必须回退至稳定版' : '发现新版本更新'}
              </h2>
              <p>
                {isForceRollback
                  ? '当前运行的版本已被撤回，为保障稳定性必须回退至上一可用稳定版。回退仅替换程序文件，您的 B 站登录态、配置文件与插件数据将完整保留。'
                  : '检测到可用的在线更新。点击“一键更新”将自动升级兼容插件与底座，并在重启后恢复运行中插件。'}
              </p>

              <div className="startup-update-list">
                {startupShowBase && (
                  <div className={`startup-update-item ${updateState.base.rollbackRequired ? 'rollback' : ''}`}>
                    <div className="startup-update-item-head">
                      <strong>Srelm 直播底座</strong>
                      <div className="startup-update-meta">
                        <span className="startup-update-ver">
                          v{updateState.base.currentVersion} → v{updateState.base.latestVersion}
                        </span>
                        {updateState.base.rollbackRequired && (
                          <span className="yanked-badge">回退至稳定版</span>
                        )}
                        {updateState.base.size > 0 && (
                          <span className="update-size-pill">{formatBytes(updateState.base.size)}</span>
                        )}
                        {updateState.base.staged && (
                          <span className="plugin-update-pill">已就绪</span>
                        )}
                      </div>
                    </div>
                    {!updateState.base.writable && updateState.base.readOnlyReason && (
                      <p className="startup-update-note warn">{updateState.base.readOnlyReason}</p>
                    )}
                    {updateState.base.changelog && (
                      <div>
                        <button
                          className="button subtle small-btn"
                          onClick={() => setStartupChangelogOpen((prev) => !prev)}
                          type="button"
                        >
                          {startupChangelogOpen ? '收起底座更新说明' : '查看底座更新说明'}
                        </button>
                        {startupChangelogOpen && (
                          <pre className="update-changelog">{updateState.base.changelog}</pre>
                        )}
                      </div>
                    )}
                  </div>
                )}

                {startupPluginList.map((pl) => (
                  <div className={`startup-update-item ${pl.rollbackRequired ? 'rollback' : ''}`} key={pl.name}>
                    <div className="startup-update-item-head">
                      <strong>{pl.displayName || pl.name}</strong>
                      <div className="startup-update-meta">
                        <span className="startup-update-ver">
                          v{pl.currentVersion} → v{pl.latestVersion}
                        </span>
                        {pl.rollbackRequired && <span className="yanked-badge">回退至稳定版</span>}
                        {!pl.rollbackRequired && pl.latestStability === 'beta' && (
                          <span className="beta-badge">测试版</span>
                        )}
                        {pl.size > 0 && (
                          <span className="update-size-pill">{formatBytes(pl.size)}</span>
                        )}
                        <span className={`plugin-update-pill ${pl.rollbackRequired ? 'rollback' : pl.compatible ? '' : 'blocked'}`}>
                          {pl.rollbackRequired ? '强制回退' : pl.compatible ? '可热更新' : '需升级底座'}
                        </span>
                        {pl.licenseRequired && <LicenseRequiredBadge />}
                        {pl.licenseRequired && <LicensePurchaseLink purchaseUrl={pl.purchaseUrl} />}
                      </div>
                    </div>
                    {!pl.compatible && pl.incompatReason && (
                      <p className="startup-update-note warn">{pl.incompatReason}</p>
                    )}
                  </div>
                ))}
              </div>

              {(oneClickRunning || updateProgress) && (
                <div className="startup-update-progress">
                  <div className="update-progress-bar">
                    <div
                      className="update-progress-fill"
                      style={{
                        width: `${Math.min(100, Math.max(8, updateProgress?.percent ?? 15))}%`,
                      }}
                    />
                  </div>
                  <span className="update-progress-text">
                    {updateProgress ? formatProgressText(updateProgress) : oneClickStatus}
                  </span>
                </div>
              )}

              {oneClickError && <p className="startup-update-note warn">{oneClickError}</p>}
            </div>

            <div className="confirm-actions close-actions">
              {!isForceRollback &&
                startupBasePending &&
                startupPluginList.length === 0 &&
                !updateState.base.staged &&
                updateState.base.latestVersion && (
                  <button
                    className="button subtle"
                    disabled={oneClickRunning}
                    onClick={() => {
                      const ver = updateState.base.latestVersion
                      void execute('ignore-base-update', async () => {
                        setUpdateState(await IgnoreBaseUpdate(ver))
                        setStartupUpdateOpen(false)
                      })
                    }}
                    type="button"
                  >
                    忽略此版本
                  </button>
                )}
              {!isForceRollback && startupPluginList.length > 0 && (
                <button
                  className="button secondary"
                  disabled={oneClickRunning}
                  onClick={() => {
                    setStartupUpdateOpen(false)
                    selectPage('plugins')
                  }}
                  type="button"
                >
                  前往插件页
                </button>
              )}
              {!isForceRollback && (
                <button
                  className="button secondary"
                  disabled={oneClickRunning}
                  onClick={() => setStartupUpdateOpen(false)}
                  type="button"
                >
                  稍后提醒
                </button>
              )}
              {canOneClickUpdate && (
                <button
                  className="button primary"
                  disabled={oneClickRunning || anyBusy}
                  type="submit"
                >
                  <Download size={15} />
                  {oneClickRunning
                    ? isForceRollback
                      ? '正在回退…'
                      : '正在更新…'
                    : isForceRollback
                      ? '立即回退至稳定版'
                      : '一键更新'}
                </button>
              )}
            </div>
          </form>
        </div>
      )}

      {confirmRequest && (
        <div className="modal-backdrop" role="presentation">
          <form
            className="confirm-dialog"
            ref={confirmDialogRef}
            role="dialog"
            aria-labelledby="confirm-dialog-title"
            aria-modal="true"
            onSubmit={(event) => {
              event.preventDefault()
              if (!confirmInputValid) return
              const action = confirmRequest.action
              const value = confirmRequest.input ? confirmInputNumber : undefined
              setConfirmRequest(null)
              execute('confirm-action', () => action(value))
            }}
          >
            <div className="confirm-icon">
              <AlertCircle size={22} />
            </div>
            <div>
              <h2 id="confirm-dialog-title">{confirmRequest.title}</h2>
              <p>{confirmRequest.message}</p>
            </div>
            {confirmRequest.input && (
              <label className="field action-input-field">
                <span>{confirmRequest.input.label}</span>
                <input
                  autoFocus
                  inputMode="numeric"
                  max={confirmRequest.input.max}
                  min={confirmRequest.input.min}
                  placeholder={confirmRequest.input.placeholder}
                  step={1}
                  type="number"
                  value={confirmRequest.input.value}
                  onChange={(event) =>
                    setConfirmRequest((current) =>
                      current?.input
                        ? { ...current, input: { ...current.input, value: event.target.value } }
                        : current,
                    )
                  }
                />
                <small>
                  请输入
                  {confirmRequest.input.min !== undefined
                    ? ` ${confirmRequest.input.min}`
                    : '整数'}
                  {confirmRequest.input.max !== undefined
                    ? ` 到 ${confirmRequest.input.max}`
                    : ''}
                  之间的整数。
                </small>
              </label>
            )}
            <div className="confirm-actions">
              <button
                className="button secondary"
                type="button"
                onClick={() => setConfirmRequest(null)}
              >
                取消
              </button>
              <button
                className={`button ${confirmRequest.tone === 'danger' ? 'danger' : 'primary'}`}
                disabled={!confirmInputValid}
                type="submit"
              >
                {confirmRequest.confirmLabel}
              </button>
            </div>
          </form>
        </div>
      )}

      {unsavedGuardDialog}
      {closeRequestDialog}

      <OnboardingTour
        open={baseTourOpen}
        tourKey="base"
        steps={BASE_ONBOARDING_STEPS}
        badgeLabel="底座新手引导"
        ariaLabel="Srelm 直播底座使用引导"
        onClose={closeBaseTour}
        onActivateStep={(step) => {
          if (detail) {
            leaveDetail()
          }
          if (step.page) {
            setActivePage(step.page)
          }
        }}
      />

      <OnboardingTour
        open={pluginTourOpen && Boolean(detail) && pluginTourSteps.length > 0}
        tourKey={detail?.plugin.name || 'plugin'}
        steps={pluginTourSteps}
        badgeLabel={detail?.onboarding?.badge || `${detail?.plugin.displayName || '插件'}引导`}
        ariaLabel={detail?.onboarding?.title || '插件新手引导'}
        onClose={closePluginTour}
        onActivateStep={(step) => {
          if (step.tab) {
            setPluginTab(step.tab)
          }
        }}
      />
    </div>
  )

  function confirmAndRun(
    title: string,
    message: string,
    confirmLabel: string,
    tone: 'danger' | 'primary',
    action: () => Promise<void>,
  ) {
    setConfirmRequest({ title, message, confirmLabel, tone, action })
  }
}

function LivePage({
  auth,
  live,
  busy,
  connectionBusy,
  authBusy,
  onStartLogin,
  onRefreshLogin,
  onRestoreSession,
  onLogout,
  onSave,
  onConnect,
  onDisconnect,
}: {
  auth: live.AuthView
  live: main.LiveView
  busy: boolean
  connectionBusy: boolean
  authBusy: boolean
  onStartLogin: () => Promise<void>
  onRefreshLogin: () => Promise<void>
  onRestoreSession: () => Promise<void>
  onLogout: () => void
  onSave: (room: string, autoConnect: boolean) => Promise<void>
  onConnect: (room: string) => Promise<void>
  onDisconnect: () => Promise<void>
}) {
  const [room, setRoom] = useState(live.room)
  const [autoConnect, setAutoConnect] = useState(live.enabled)
  const liveEvents = live.events ?? []
  const activeConnection = ['connecting', 'authenticated', 'reconnecting'].includes(
    live.connectionState,
  )

  useEffect(() => {
    setRoom(live.room)
  }, [live.room])

  useEffect(() => {
    setAutoConnect(live.enabled)
  }, [live.enabled])

  const submit = (event: FormEvent) => {
    event.preventDefault()
    void onSave(room, autoConnect)
  }

  return (
    <div className="page-stack">
      <section className="page-intro">
        <div>
          <p className="section-kicker">接入边界</p>
          <h2>直播连接</h2>
          <p>账号会话由本应用安全持有，插件只接收直播事件。</p>
        </div>
        <div className={`feature-status ${auth.phase === 'success' ? 'ok' : 'warn'}`}>
          {auth.phase === 'success' ? <ShieldCheck size={18} /> : <ShieldAlert size={18} />}
          <div>
            <strong>{auth.phase === 'success' ? 'B站账号已连接' : '等待 B站账号登录'}</strong>
            <span>登录信息会安全保存在你自己的电脑里，下次打开不用重复扫码</span>
          </div>
        </div>
      </section>

      <section className="auth-panel" data-tour-id="live-auth-panel">
        <div className="auth-copy">
          <div className="auth-heading">
            <div className="auth-icon">
              {auth.phase === 'success' ? <UserRound size={20} /> : <QrCode size={20} />}
            </div>
            <div>
              <span className="section-kicker">账号会话</span>
              <h3>{auth.phase === 'success' ? auth.uname || 'B站账号' : '扫码登录 B站'}</h3>
            </div>
          </div>
          <p>{auth.message}</p>
          {auth.phase === 'success' ? (
            <div className="account-facts">
              <div>
                <span>昵称</span>
                <strong>{auth.uname || '未知用户'}</strong>
              </div>
              <div>
                <span>UID</span>
                <strong>{auth.uid || '—'}</strong>
              </div>
            </div>
          ) : (
            <div className="login-guide">
              <span><strong>1</strong> 用手机 B站客户端扫码</span>
              <span><strong>2</strong> 在手机上确认登录</span>
              <span><strong>3</strong> 登录成功后可配置并自动连接直播间</span>
            </div>
          )}
          <div className="auth-actions">
            {auth.phase === 'success' ? (
              <button
                className="button secondary"
                disabled={authBusy}
                onClick={() => void onLogout()}
                type="button"
              >
                <LogOut size={16} />
                退出登录
              </button>
            ) : auth.phase === 'error' && !auth.qrImage ? (
              <>
                <button
                  className="button primary"
                  disabled={authBusy}
                  onClick={() => void onRestoreSession()}
                  type="button"
                >
                  <RefreshCw size={16} />
                  重试会话校验
                </button>
                <button
                  className="button secondary"
                  disabled={authBusy}
                  onClick={() => void onLogout()}
                  type="button"
                >
                  <LogOut size={16} />
                  清除本地登录
                </button>
              </>
            ) : (
              <button
                className="button primary"
                disabled={authBusy}
                onClick={() => void (auth.qrImage ? onRefreshLogin() : onStartLogin())}
                type="button"
              >
                {authBusy ? <RefreshCw className="spin" size={16} /> : <QrCode size={16} />}
                {authBusy ? '请稍候' : auth.qrImage ? '刷新二维码' : '生成二维码'}
              </button>
            )}
            <span className="privacy-note">
              <ShieldCheck size={14} />
              账号信息全程加密，不会发给任何插件
            </span>
          </div>
        </div>
        <div className={`qr-stage ${auth.phase}`}>
          {auth.qrImage ? (
            <>
              <img alt="B站登录二维码" src={auth.qrImage} />
              {auth.phase !== 'waiting_scan' && auth.phase !== 'waiting_confirm' && (
                <div className="qr-mask">
                  <RefreshCw size={20} />
                  <span>{auth.phase === 'expired' ? '二维码已过期' : '请重新生成'}</span>
                </div>
              )}
            </>
          ) : auth.phase === 'success' ? (
            <div className="qr-success">
              <ShieldCheck size={42} />
              <strong>已成功登录</strong>
              <span>下次打开软件不用重复扫码</span>
            </div>
          ) : (
            <div className="qr-placeholder">
              <QrCode size={54} />
              <strong>二维码将在此显示</strong>
              <span>生成后使用 B站客户端扫码</span>
            </div>
          )}
        </div>
      </section>

      <form className="work-panel live-form" data-tour-id="live-room-form" onSubmit={submit}>
        <div className="panel-heading">
          <div>
            <h3>填写直播间号</h3>
            <p>怎么找房间号？用浏览器打开你的 B站直播间，网址 live.bilibili.com/ 后面那串数字就是（短号或长号都可以）。</p>
          </div>
          <span className="panel-tag">B站</span>
        </div>
        <div className="form-grid">
          <label className="field">
            <span>直播间号</span>
            <input
              inputMode="numeric"
              maxLength={20}
              pattern="[0-9]*"
              placeholder="例如 123456"
              disabled={auth.phase !== 'success'}
              value={room}
              onChange={(event) => setRoom(event.target.value)}
            />
            <small>
              {auth.phase === 'success'
                ? '填好点右下角「保存连接」，以后打开软件会自动记住这个房间号。'
                : '请先在上面扫码登录 B站，再填写直播间号。'}
            </small>
          </label>
          <label className="switch-row">
            <span>
              <strong>下次启动自动连接</strong>
              <small>关闭时仍保留直播间号，但下次启动不会自动连接。</small>
            </span>
            <input
              checked={autoConnect}
              disabled={auth.phase !== 'success'}
              onChange={(event) => setAutoConnect(event.target.checked)}
              type="checkbox"
            />
            <span className="switch-track" />
          </label>
        </div>
        <div className="panel-footer">
          <div className="inline-status">
            <CircleDot size={15} />
            <span>{live.status}</span>
          </div>
          <button
            className="button primary"
            disabled={busy || auth.phase !== 'success'}
            type="submit"
          >
            {busy ? <RefreshCw className="spin" size={16} /> : <Save size={16} />}
            {busy ? '保存中' : '保存连接'}
          </button>
        </div>
      </form>

      <section className="work-panel connection-panel" data-tour-id="live-connection-panel">
        <div className="panel-heading">
          <div>
            <h3>直播间连接状态</h3>
            <p>看到绿色「已连上直播间」后，观众发弹幕和送礼物就会实时传给已经启动的玩法。</p>
          </div>
          <span className={`connection-badge ${live.connectionState || 'idle'}`}>
            <span className="status-dot" />
            {connectionStateLabel(live.connectionState)}
          </span>
        </div>
        <div className="connection-facts">
          <div>
            <span>连接状态</span>
            <strong>{connectionStateLabel(live.connectionState)}</strong>
            <small>{live.statusDetail || live.status}</small>
          </div>
          <div>
            <span>真实直播间</span>
            <strong>{live.realRoom > 0 ? live.realRoom : room || '—'}</strong>
            <small>{live.realRoom > 0 ? '已获取真实房号' : '连接后显示真实房号'}</small>
          </div>
          <div>
            <span>主播 UID</span>
            <strong>{live.anchorUid > 0 ? live.anchorUid : '—'}</strong>
            <small>{live.lastConnectedAt ? '连接已建立' : '等待认证'}</small>
          </div>
          <div>
            <span>直播间人气</span>
            <strong>{live.popularity > 0 ? live.popularity.toLocaleString() : '—'}</strong>
            <small>
              {live.lastEventAt
                ? `最近事件：${subscriptionLabels[live.lastEventKind] || live.lastEventKind} · ${formatEventTime(live.lastEventAt)}`
                : live.reconnectCount > 0
                  ? `已重连 ${live.reconnectCount} 次`
                  : '实时协议数据'}
            </small>
          </div>
        </div>
        <div className="panel-footer connection-footer">
          <div
            className={`connection-note ${live.connectionState === 'error' ? 'error' : ''} ${
              live.connectionState === 'reconnecting' ? 'reconnecting' : ''
            }`}
          >
            {live.connectionState === 'reconnecting' ? (
              <RefreshCw className="spin" size={15} />
            ) : live.connectionState === 'error' ? (
              <ShieldAlert size={15} />
            ) : (
              <ShieldCheck size={15} />
            )}
            <div>
              <span>
                {live.connectionState === 'error'
                  ? `${live.lastErrorCode || '连接失败'} · ${live.statusDetail || '请检查直播间和网络'}`
                  : live.connectionState === 'reconnecting'
                    ? live.statusDetail || '直播连接中断，正在重连'
                    : '登录信息、连接密钥和弹幕凭证不会暴露给插件。'}
              </span>
              {live.terminal && (
                <small className="recovery-hints">
                  检查直播间号、重新登录账号，或手动重新连接。
                </small>
              )}
            </div>
          </div>
          <div className="action-row">
            {activeConnection ? (
              <button
                className="button secondary danger-action"
                disabled={connectionBusy}
                onClick={() => void onDisconnect()}
                type="button"
              >
                {connectionBusy ? (
                  <RefreshCw className="spin" size={16} />
                ) : (
                  <Square size={15} />
                )}
                {live.connectionState === 'connecting' ? '取消连接' : '断开连接'}
              </button>
            ) : (
              <button
                className="button primary"
                disabled={
                  connectionBusy ||
                  auth.phase !== 'success' ||
                  room.trim() === ''
                }
                onClick={() => void onConnect(room.trim())}
                type="button"
              >
                {connectionBusy ? (
                  <RefreshCw className="spin" size={16} />
                ) : live.connectionState === 'error' ||
                  live.connectionState === 'disconnected' ? (
                  <RefreshCw size={16} />
                ) : (
                  <Play size={16} />
                )}
                {connectionBusy
                  ? '连接中'
                  : live.connectionState === 'error' ||
                      live.connectionState === 'disconnected'
                    ? '重新连接'
                    : '连接直播间'}
              </button>
            )}
          </div>
        </div>
      </section>

      <section className="work-panel live-event-panel">
        <div className="panel-heading">
          <div>
            <h3>真实事件</h3>
            <p>仅展示直播事件类型、发送者和必要业务字段。</p>
          </div>
          <span className="panel-tag event-count">
            <Activity size={14} />
            {liveEvents.length} 条
          </span>
        </div>
        {liveEvents.length > 0 ? (
          <ol className="live-event-list">
            {liveEvents.map((event) => (
              <li className={`live-event-row event-${event.kind}`} key={event.id}>
                <span className="live-event-kind">
                  {subscriptionLabels[event.kind] || event.kind}
                </span>
                <div className="live-event-copy">
                  <div className="live-event-meta">
                    <strong>{event.kind === 'system' ? '直播系统' : event.uname || '未知用户'}</strong>
                    {event.uid > 0 && <span>UID {event.uid}</span>}
                    <time dateTime={event.ts}>{formatEventTime(event.ts)}</time>
                  </div>
                  <p title={liveEventDetail(event)}>{liveEventDetail(event)}</p>
                </div>
              </li>
            ))}
          </ol>
        ) : (
          <div className="live-event-empty">
            <Activity size={24} />
            <strong>等待真实事件</strong>
            <span>连接直播间后，收到的弹幕、礼物、舰长、SC 和互动会显示在这里。</span>
          </div>
        )}
      </section>

      <section className="boundary-strip">
        <div>
          <Radio size={18} />
          <strong>真实接入</strong>
          <span>{auth.phase === 'success' ? '账号已登录' : '账号未登录'}</span>
        </div>
        <div>
          <Blocks size={18} />
          <strong>插件通道</strong>
          <span>可用</span>
        </div>
        <div>
          <FlaskConical size={18} />
          <strong>模拟触发</strong>
          <span>可用</span>
        </div>
      </section>
    </div>
  )
}

function PluginsPage({
  plugins,
  selected,
  anyBusy,
  isBusyKey,
  onSelect,
  onEnter,
  onToggle,
  onStart,
  onStop,
  onRefresh,
  onImportZip,
  onImportFolder,
  onUpdateZip,
  onUpdateFolder,
  onUninstall,
  onStartAll,
  onStopAll,
  updateState,
  updateProgress,
  updatablePlugins,
  batchSelectedNames,
  batchUpdateRun,
  batchPanelOpen,
  onToggleBatchPanel,
  onToggleBatchSelect,
  onToggleBatchSelectAll,
  onBatchUpdateSelected,
  onRetryFailedBatchUpdates,
  onCancelRemainingBatchUpdates,
  onDismissBatchRun,
  onCheckUpdates,
  onUpdateOnline,
  onInstallOnline,
  onUpgradeBase,
}: {
  plugins: main.PluginView[]
  selected: string
  anyBusy: boolean
  isBusyKey: (key: string) => boolean
  onSelect: (name: string) => void
  onEnter: (name: string) => void
  onToggle: (name: string, enabled: boolean) => void
  onStart: (name: string) => void
  onStop: (name: string) => void
  onRefresh: () => void
  onImportZip: () => void
  onImportFolder: () => void
  onUpdateZip: (name: string) => void
  onUpdateFolder: (name: string) => void
  onUninstall: (name: string) => void
  onStartAll: () => void
  onStopAll: () => void
  updateState: main.UpdateStateView | null
  updateProgress: UpdateProgress | null
  updatablePlugins: UpdatablePluginEntry[]
  batchSelectedNames: string[]
  batchUpdateRun: BatchUpdateRunState | null
  batchPanelOpen: boolean
  onToggleBatchPanel: () => void
  onToggleBatchSelect: (name: string, checked: boolean) => void
  onToggleBatchSelectAll: (checked: boolean) => void
  onBatchUpdateSelected: () => void
  onRetryFailedBatchUpdates: () => void
  onCancelRemainingBatchUpdates: () => void
  onDismissBatchRun: () => void
  onCheckUpdates: () => void
  onUpdateOnline: (name: string) => void
  onInstallOnline: (name: string, displayName: string) => void
  onUpgradeBase: () => void
}) {
  const [installableOpen, setInstallableOpen] = useState(true)
  const current = plugins.find((item) => item.name === selected) ?? null
  const runningCount = plugins.filter((item) => item.running).length
  const enabledCount = plugins.filter((item) => item.enabled).length
  const pluginUpdates = updateState?.plugins ?? {}
  const currentUpdate = current ? pluginUpdates[current.name] : undefined
  const installable = updateState?.installablePlugins ?? []
  const activePluginProgress =
    updateProgress && updateProgress.target !== 'base' ? updateProgress : null

  return (
    <div className="page-stack">
      <section className="page-intro compact">
        <div>
          <p className="section-kicker">生命周期</p>
          <h2>插件管理</h2>
          <p>连接器只负责发现、启停和事件互联。插件启动后才能进入其状态、配置和文件页。</p>
        </div>
        <div className="metric-group">
          <div>
            <strong>{plugins.length}</strong>
            <span>已安装</span>
          </div>
          <div>
            <strong>{enabledCount}</strong>
            <span>已启用</span>
          </div>
          <div>
            <strong>{runningCount}</strong>
            <span>运行中</span>
          </div>
        </div>
      </section>

      <PluginBatchUpdatePanel
        updatable={updatablePlugins}
        selectedNames={batchSelectedNames}
        batchRun={batchUpdateRun}
        updateProgress={updateProgress}
        open={batchPanelOpen}
        anyBusy={anyBusy}
        baseStaged={Boolean(updateState?.base?.staged)}
        formatBytes={formatBytes}
        formatProgressText={formatProgressText}
        onToggleOpen={onToggleBatchPanel}
        onToggleSelect={onToggleBatchSelect}
        onToggleSelectAll={onToggleBatchSelectAll}
        onUpdateSelected={onBatchUpdateSelected}
        onRetryFailed={onRetryFailedBatchUpdates}
        onCancelRemaining={onCancelRemainingBatchUpdates}
        onDismissBatchRun={onDismissBatchRun}
        onUpgradeBase={onUpgradeBase}
      />

      <section className="work-panel plugins-panel">
        <div className="table-toolbar" data-tour-id="plugins-toolbar">
          <div className="toolbar-title">
            <h3>我的玩法插件</h3>
            <span>新手三步开玩：① 勾选左边「启用」 → ② 点「启动」 → ③ 点「打开玩法设置」（复制画面链接到 OBS / 哔哩哔哩直播姬）</span>
          </div>
          <div className="toolbar-actions">
            <button
              className="icon-text-button"
              disabled={anyBusy || Boolean(updateState?.checking)}
              onClick={onCheckUpdates}
              type="button"
            >
              <RotateCw className={isBusyKey('check-updates') || updateState?.checking ? 'spin' : ''} size={16} />
              检查更新
            </button>
            <button
              className="icon-text-button"
              disabled={anyBusy}
              onClick={onRefresh}
              type="button"
            >
              <RefreshCw className={isBusyKey('refresh-plugins') ? 'spin' : ''} size={16} />
              刷新
            </button>
            <button
              className="icon-text-button"
              disabled={anyBusy}
              onClick={onImportZip}
              type="button"
            >
              <FileArchive size={16} />
              导入 ZIP
            </button>
            <button
              className="icon-text-button"
              disabled={anyBusy}
              onClick={onImportFolder}
              type="button"
            >
              <FolderInput size={16} />
              导入文件夹
            </button>
            <button
              className="icon-text-button"
              disabled={!current || anyBusy}
              onClick={() => current && onUpdateZip(current.name)}
              type="button"
            >
              <RefreshCw size={16} />
              更新 ZIP
            </button>
            <button
              className="icon-text-button"
              disabled={!current || anyBusy}
              onClick={() => current && onUpdateFolder(current.name)}
              type="button"
            >
              <FolderInput size={16} />
              更新文件夹
            </button>
          </div>
        </div>

        <div className="plugin-table-wrap">
          <table className="plugin-table">
            <thead>
              <tr>
                <th className="check-cell" aria-label="启用状态" />
                <th>插件</th>
                <th>版本</th>
                <th>状态</th>
                <th>订阅事件</th>
                <th className="detail-column">说明</th>
              </tr>
            </thead>
            <tbody>
              {plugins.map((item) => (
                <tr
                  className={selected === item.name ? 'selected' : ''}
                  key={item.name}
                  onClick={() => onSelect(item.name)}
                  onDoubleClick={() => item.running && onEnter(item.name)}
                  tabIndex={0}
                  onKeyDown={(event) => {
                    if (event.key === 'Enter') onEnter(item.name)
                  }}
                >
                  <td className="check-cell">
                    <input
                      aria-label={`启用 ${item.displayName || item.name}`}
                      checked={item.enabled}
                      onChange={(event) => onToggle(item.name, event.target.checked)}
                      onClick={(event) => event.stopPropagation()}
                      type="checkbox"
                    />
                  </td>
                  <td>
                    <div className="plugin-name-cell">
                      <div className="plugin-glyph">
                        <Blocks size={17} />
                      </div>
                      <div>
                        <div className="plugin-name-row">
                          <strong title={item.displayName || item.name}>{item.displayName || item.name}</strong>
                          {(item.license?.required || pluginUpdates[item.name]?.licenseRequired) && (
                            <LicenseRequiredBadge />
                          )}
                        </div>
                        <span>{item.running ? '正在运行' : '等待启动'}</span>
                      </div>
                    </div>
                  </td>
                  <td className="mono-cell">
                    <div className="plugin-version-cell">
                      <span className="plugin-version-current">{item.version}</span>
                      {pluginUpdates[item.name]?.currentYanked && (
                        <span className="yanked-badge" title="当前插件版本已被撤回">
                          已撤回
                        </span>
                      )}
                      {!pluginUpdates[item.name]?.currentYanked && pluginUpdates[item.name]?.currentIsBeta && (
                        <span className="beta-badge" title="当前运行的是测试版">
                          测试版
                        </span>
                      )}
                      {pluginUpdates[item.name]?.updateAvailable && (
                        <span
                          className={`plugin-update-pill ${pluginUpdates[item.name].rollbackRequired ? 'rollback' : pluginUpdates[item.name].compatible ? '' : 'blocked'}`}
                          title={
                            pluginUpdates[item.name].rollbackRequired
                              ? `需回退至稳定版 v${pluginUpdates[item.name].latestVersion}`
                              : pluginUpdates[item.name].compatible
                                ? `可热更新到 v${pluginUpdates[item.name].latestVersion}`
                                : pluginUpdates[item.name].incompatReason
                          }
                        >
                          {pluginUpdates[item.name].rollbackRequired
                            ? `回退 v${pluginUpdates[item.name].latestVersion}`
                            : pluginUpdates[item.name].latestStability === 'beta'
                              ? `→ v${pluginUpdates[item.name].latestVersion} 测试`
                              : `→ v${pluginUpdates[item.name].latestVersion}`}
                        </span>
                      )}
                    </div>
                  </td>
                  <td>
                    <StatusBadge plugin={item} />
                  </td>
                  <td>
                    <div className="tag-list">
                      {item.subscribe.map((kind) => (
                        <span className="mini-tag" key={kind}>
                          {subscriptionLabels[kind] || kind}
                        </span>
                      ))}
                    </div>
                  </td>
                  <td className="detail-column">
                    {item.lastError ? (
                      <span className="error-text" title={item.lastError}>
                        {item.lastError}
                      </span>
                    ) : item.running ? (
                      <span className="muted-text">运行中 · 点右下角「打开玩法设置」</span>
                    ) : item.enabled ? (
                      <span className="muted-text">已启用 · 点下面「启动」开始玩</span>
                    ) : (
                      <span className="muted-text">第 1 步：先勾选左边「启用」</span>
                    )}
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
          {plugins.length === 0 && (
            <div className="empty-state">
              <Blocks size={24} />
              <strong>没有发现插件</strong>
              <span>点击“刷新”重新扫描，或导入一个插件包。</span>
            </div>
          )}
        </div>

        {activePluginProgress && !batchUpdateRun?.running && (
          <div className="plugin-progress-strip">
            <div className="update-progress-bar">
              <div
                className="update-progress-fill"
                style={{ width: `${Math.min(100, Math.max(5, activePluginProgress.percent))}%` }}
              />
            </div>
            <span className="update-progress-text">
              [{pluginLabelForList(plugins, activePluginProgress.target)}] {formatProgressText(activePluginProgress)}
            </span>
          </div>
        )}

        <div className="plugin-actions" data-tour-id="plugins-actions-bar">
          <div className="selection-note">
            {current ? (
              <>
                <strong>{current.displayName || current.name}</strong>
                <span>
                  {currentUpdate?.updateAvailable
                    ? currentUpdate.compatible
                      ? `可热更新至 v${currentUpdate.latestVersion}（${formatBytes(currentUpdate.size)}）`
                      : currentUpdate.incompatReason
                    : current.running
                      ? '已启动，可进入详情'
                      : current.enabled
                        ? '已启用，等待启动'
                        : '当前已停用'}
                </span>
              </>
            ) : (
              <span>选择一个插件查看可用操作</span>
            )}
          </div>
          <div className="action-row">
            {current && currentUpdate?.updateAvailable && currentUpdate.licenseRequired && (
              <LicensePurchaseLink compact={false} purchaseUrl={currentUpdate.purchaseUrl} />
            )}
            {current && currentUpdate?.updateAvailable && (
              currentUpdate.compatible ? (
                <button
                  className="button primary"
                  disabled={anyBusy}
                  onClick={() => onUpdateOnline(current.name)}
                  title={
                    currentUpdate.rollbackRequired
                      ? '回退至上一稳定版（保留本地配置与数据）'
                      : '不断播在线热更新'
                  }
                  type="button"
                >
                  <Download size={15} />
                  {isBusyKey(`online-update:${current.name}`)
                    ? currentUpdate.rollbackRequired
                      ? '回退中…'
                      : '热更新中…'
                    : currentUpdate.rollbackRequired
                      ? `回退至稳定版 v${currentUpdate.latestVersion}`
                      : `热更新 v${currentUpdate.latestVersion}`}
                </button>
              ) : currentUpdate.requiresBaseUpdate ? (
                <button
                  className="button primary"
                  disabled={anyBusy}
                  onClick={onUpgradeBase}
                  title={currentUpdate.incompatReason}
                  type="button"
                >
                  <Download size={15} />
                  {updateState?.base?.staged ? '重启升级底座' : '先升级底座'}
                </button>
              ) : (
                <button
                  className="button primary"
                  disabled
                  title={currentUpdate.incompatReason}
                  type="button"
                >
                  <Download size={15} />
                  {`热更新 v${currentUpdate.latestVersion}`}
                </button>
              )
            )}
            <button
              className="button secondary"
              disabled={!current?.enabled || current.running || anyBusy}
              onClick={() => current && onStart(current.name)}
              type="button"
            >
              <Play size={16} />
              启动
            </button>
            <button
              className="button secondary"
              disabled={!current?.running || anyBusy}
              onClick={() => current && onStop(current.name)}
              type="button"
            >
              <Square size={15} />
              停止
            </button>
            <button
              className="button secondary danger-action"
              disabled={!current || anyBusy}
              onClick={() => current && onUninstall(current.name)}
              type="button"
            >
              <Trash2 size={15} />
              卸载
            </button>
            <span className="action-divider" />
            <button
              className="button subtle"
              disabled={anyBusy}
              onClick={onStartAll}
              type="button"
            >
              启动全部
            </button>
            <button
              className="button subtle"
              disabled={runningCount === 0 || anyBusy}
              onClick={onStopAll}
              type="button"
            >
              停止全部
            </button>
            <button
              className="button primary"
              disabled={!current?.running || anyBusy}
              onClick={() => current && onEnter(current.name)}
              title={
                !current
                  ? '先在列表中点选一个玩法插件'
                  : !current.enabled
                    ? '请先勾选左边的【启用】开关，再点【启动】'
                    : !current.running
                      ? '请先点击【启动】运行该玩法，再打开设置'
                      : '打开玩法设置、修改规则或复制直播画面链接'
              }
              type="button"
            >
              <ChevronRight size={16} />
              打开玩法设置
            </button>
          </div>
        </div>
      </section>

      <InstallablePluginsSection
        installable={installable}
        open={installableOpen}
        onToggleOpen={() => setInstallableOpen((prev) => !prev)}
        anyBusy={anyBusy}
        isBusyKey={isBusyKey}
        baseStaged={Boolean(updateState?.base?.staged)}
        formatBytes={formatBytes}
        onInstallOnline={onInstallOnline}
        onUpgradeBase={onUpgradeBase}
      />
    </div>
  )
}

function PluginDetailPage({
  detail,
  tab,
  isElevated,
  anyBusy,
  isBusyKey,
  configDraft,
  scanOptions,
  onBack,
  onTab,
  onRegisterGuard,
  onRequestUnsavedGuard,
  onResetConfigDraft,
  onRefreshDetail,
  onOpenGuide,
  onRestartAsAdmin,
  onNotice,
  onRefreshLicense,
  onActivateLicense,
  onUnbindLicense,
  onLicenseEvent,
  onConfigChange,
  onScan,
  onSaveConfig,
  onSaveFile,
  onAction,
}: {
  detail: main.PluginDetail
  tab: PluginTab
  isElevated: boolean
  anyBusy: boolean
  isBusyKey: (key: string) => boolean
  configDraft: Record<string, any>
  scanOptions: Record<string, string[]>
  onBack: () => void
  onTab: (tab: PluginTab) => void
  onRegisterGuard: (controller: UnsavedGuardController | null) => void
  onRequestUnsavedGuard: (req: UnsavedGuardRequest) => void
  onResetConfigDraft: () => void
  onRefreshDetail: () => void
  onOpenGuide: () => void
  onRestartAsAdmin: () => void
  onNotice: (text: string, tone?: 'success' | 'error' | 'info') => void
  onRefreshLicense: () => Promise<main.PluginLicenseStatus | void>
  onActivateLicense: (key: string) => Promise<main.PluginLicenseStatus | void>
  onUnbindLicense: () => Promise<main.PluginLicenseStatus | void>
  onLicenseEvent: (status: main.PluginLicenseStatus) => void
  onConfigChange: (key: string, value: any) => void
  onScan: (key: string) => void
  onSaveConfig: () => Promise<boolean>
  onSaveFile: (path: string, content: string) => Promise<boolean>
  onAction: (action: plugin.Action) => void
}) {
  const [activeFile, setActiveFile] = useState(detail.files[0]?.path ?? '')
  const [fileDrafts, setFileDrafts] = useState<Record<string, string>>(() =>
    Object.fromEntries(detail.files.map((file) => [file.path, file.content])),
  )
  const lastServerFilesRef = useRef<Record<string, string>>(
    Object.fromEntries(detail.files.map((file) => [file.path, file.content])),
  )
  const [rulesKeyRevision, setRulesKeyRevision] = useState(0)
  const [configValidation, setConfigValidation] = useState<Record<string, string>>({})
  const fields = configFields(detail.plugin.configSchema)
  const visibleFields = fields.filter(({ property }) =>
    configFieldVisible(property, configDraft),
  )
  const configDirty = !configValuesEqual(configDraft, detail.config)
  const stats = ((detail.plugin as any).stats || {}) as Record<string, any>
  const selectedFile = detail.files.find((file) => file.path === activeFile) ?? detail.files[0]
  const rulesView = (detail as unknown as { eventRules?: EventRuleEditorView }).eventRules ?? null
  const [rulesDirty, setRulesDirty] = useState(Boolean(rulesView?.dirty))
  const [rulesHasErrors, setRulesHasErrors] = useState(false)
  const rulesEditorRef = useRef<EventRulesEditorHandle | null>(null)
  const configInvalid = visibleFields.some(({ key }) => Boolean(configValidation[key]))
  const dirtyFiles = detail.files.filter(
    (file) => !file.error && (fileDrafts[file.path] ?? file.content) !== file.content,
  )
  const anyFileDirty = dirtyFiles.length > 0
  const selectedFileDirty = selectedFile
    ? !selectedFile.error && (fileDrafts[selectedFile.path] ?? selectedFile.content) !== selectedFile.content
    : false

  const guardStateRef = useRef({
    configDirty,
    configInvalid,
    rulesDirty,
    rulesHasErrors,
    dirtyFiles,
    fileDrafts,
    onSaveConfig,
    onSaveFile,
    onResetConfigDraft,
    detailFiles: detail.files,
  })
  guardStateRef.current = {
    configDirty,
    configInvalid,
    rulesDirty,
    rulesHasErrors,
    dirtyFiles,
    fileDrafts,
    onSaveConfig,
    onSaveFile,
    onResetConfigDraft,
    detailFiles: detail.files,
  }

  useEffect(() => {
    onRegisterGuard({
      isDirty: () => {
        const s = guardStateRef.current
        return s.configDirty || s.rulesDirty || s.dirtyFiles.length > 0
      },
      getLabels: () => {
        const s = guardStateRef.current
        const labels: string[] = []
        if (s.configDirty) labels.push('配置')
        if (s.rulesDirty) labels.push('事件规则')
        if (s.dirtyFiles.length > 0) labels.push(`文件（${s.dirtyFiles.map((f) => f.label).join('、')}）`)
        return labels
      },
      hasErrors: () => {
        const s = guardStateRef.current
        return (
          (s.configDirty && s.configInvalid) ||
          (s.rulesDirty && (s.rulesHasErrors || Boolean(rulesEditorRef.current?.hasErrors())))
        )
      },
      saveAll: async () => {
        const s = guardStateRef.current
        if (s.configDirty) {
          const ok = await s.onSaveConfig()
          if (!ok) return false
        }
        if (s.rulesDirty && rulesEditorRef.current) {
          const ok = await rulesEditorRef.current.saveAndApply()
          if (!ok) return false
        }
        for (const file of s.dirtyFiles) {
          const content = s.fileDrafts[file.path] ?? file.content
          const ok = await s.onSaveFile(file.path, content)
          if (!ok) return false
          if (file.path.endsWith('.json')) {
            setRulesKeyRevision((n) => n + 1)
          }
        }
        return true
      },
      discardAll: () => {
        const s = guardStateRef.current
        if (s.configDirty) {
          s.onResetConfigDraft()
        }
        if (s.rulesDirty) {
          rulesEditorRef.current?.discardChanges()
        }
        if (s.dirtyFiles.length > 0) {
          setFileDrafts(Object.fromEntries(s.detailFiles.map((file) => [file.path, file.content])))
        }
      },
    })
    return () => onRegisterGuard(null)
  }, [onRegisterGuard])

  const requestSwitchFile = (nextPath: string) => {
    if (!selectedFile || nextPath === selectedFile.path) {
      setActiveFile(nextPath)
      return
    }
    if (!selectedFileDirty) {
      setActiveFile(nextPath)
      return
    }
    const curFile = selectedFile
    const curContent = fileDrafts[curFile.path] ?? curFile.content
    onRequestUnsavedGuard({
      labels: [`文件：${curFile.label}`],
      hasErrors: false,
      saveFn: async () => {
        const ok = await onSaveFile(curFile.path, curContent)
        if (ok && curFile.path.endsWith('.json')) {
          setRulesKeyRevision((n) => n + 1)
        }
        return ok
      },
      discardFn: () => {
        setFileDrafts((current) => ({ ...current, [curFile.path]: curFile.content }))
      },
      onProceed: () => setActiveFile(nextPath),
    })
  }

  useEffect(() => {
    setRulesDirty(Boolean(rulesView?.dirty))
  }, [detail.plugin.name, rulesView?.dirty])

  useEffect(() => {
    setConfigValidation({})
    const fresh = Object.fromEntries(detail.files.map((file) => [file.path, file.content]))
    lastServerFilesRef.current = fresh
    setFileDrafts(fresh)
    setActiveFile(detail.files[0]?.path ?? '')
    setRulesKeyRevision(0)
  }, [detail.plugin.name])

  useEffect(() => {
    const prevServer = lastServerFilesRef.current
    const nextServer = Object.fromEntries(detail.files.map((file) => [file.path, file.content]))
    setFileDrafts((current) => {
      const updated: Record<string, string> = { ...current }
      for (const file of detail.files) {
        const wasClean = !(file.path in current) || current[file.path] === prevServer[file.path]
        if (wasClean) {
          updated[file.path] = file.content
        }
      }
      return updated
    })
    lastServerFilesRef.current = nextServer
  }, [detail.files])

  const switchDetailTab = (nextTab: PluginTab) => {
    onTab(nextTab)
    if (nextTab === 'files' || nextTab === 'rules') {
      onRefreshDetail()
    }
  }

  return (
    <div className="page-stack detail-stack">
      <section className="detail-header">
        <button className="back-button" onClick={onBack} title="返回插件列表" type="button">
          <ArrowLeft size={18} />
        </button>
        <div className="detail-identity">
          <div className="plugin-glyph large">
            <Blocks size={20} />
          </div>
          <div>
            <div className="detail-title-row">
              <h2>{detail.plugin.displayName || detail.plugin.name}</h2>
              <span className="version-badge">v{detail.plugin.version}</span>
              <StatusBadge plugin={detail.plugin} />
            </div>
            <p>修改参数、设置礼物规则、复制 OBS / 哔哩哔哩直播姬画面链接都在这里操作。</p>
          </div>
        </div>
        {detail.onboarding && detail.onboarding.steps.length > 0 && (
          <button
            className="button secondary detail-guide-btn"
            onClick={onOpenGuide}
            title={detail.onboarding.title || '查看这个玩法的新手教学'}
            type="button"
          >
            <HelpCircle size={15} />
            <span>玩法教学</span>
          </button>
        )}
      </section>

      <PluginLicenseCard
        key={detail.plugin.name}
        pluginName={detail.plugin.name}
        license={detail.plugin.license}
        licenseState={detail.plugin.licenseState}
        busy={anyBusy}
        onRefresh={onRefreshLicense}
        onActivate={onActivateLicense}
        onUnbind={onUnbindLicense}
        onLicenseEvent={onLicenseEvent}
      />

      {needsPluginElevationNotice(isElevated, detail.plugin) && (
        <div className="elevation-banner" role="status">
          <div className="elevation-banner-copy">
            <div className="elevation-banner-title">
              <ShieldAlert size={16} />
              <strong>玩全屏游戏时建议开启「游戏兼容模式」</strong>
            </div>
            <p>
              如果你打开《原神》等全屏游戏后，发现锁链挡住了画面但按键没反应，点右边按钮让软件以管理员身份重启就行（登录状态和规则不会丢）。
            </p>
          </div>
          <button
            className="button secondary elevation-banner-btn"
            disabled={anyBusy}
            onClick={onRestartAsAdmin}
            type="button"
          >
            <ShieldAlert size={14} />
            <span>开启游戏兼容（管理员重启）</span>
          </button>
        </div>
      )}

      <div className="detail-tabs" role="tablist" data-tour-id="plugin-detail-tabs">
        <button
          aria-controls="plugin-panel-overview"
          aria-selected={tab === 'overview'}
          className={tab === 'overview' ? 'active' : ''}
          data-tab="overview"
          id="plugin-tab-overview"
          onClick={() => switchDetailTab('overview')}
          onKeyDown={(event) => moveRovingTab(event, switchDetailTab)}
          role="tab"
          tabIndex={tab === 'overview' ? 0 : -1}
          type="button"
        >
          <LayoutDashboard size={16} />
          运行概览
        </button>
        <button
          aria-controls="plugin-panel-config"
          aria-selected={tab === 'config'}
          className={tab === 'config' ? 'active' : ''}
          data-tab="config"
          id="plugin-tab-config"
          onClick={() => switchDetailTab('config')}
          onKeyDown={(event) => moveRovingTab(event, switchDetailTab)}
          role="tab"
          tabIndex={tab === 'config' ? 0 : -1}
          type="button"
        >
          <SlidersHorizontal size={16} />
          参数设置
          {configDirty && <span className="tab-dirty-dot" title="有未保存的更改" />}
        </button>
        {rulesView && (
          <button
            aria-controls="plugin-panel-rules"
            aria-selected={tab === 'rules'}
            className={tab === 'rules' ? 'active' : ''}
            data-tab="rules"
            id="plugin-tab-rules"
            onClick={() => switchDetailTab('rules')}
            onKeyDown={(event) => moveRovingTab(event, switchDetailTab)}
            role="tab"
            tabIndex={tab === 'rules' ? 0 : -1}
            type="button"
          >
            <Zap size={16} />
            礼物与弹幕规则
            {rulesDirty && <span className="tab-dirty-dot" title="有未保存的改动" />}
          </button>
        )}
        {detail.files.length > 0 && (
          <button
            aria-controls="plugin-panel-files"
            aria-selected={tab === 'files'}
            className={tab === 'files' ? 'active' : ''}
            data-tab="files"
            id="plugin-tab-files"
            onClick={() => switchDetailTab('files')}
            onKeyDown={(event) => moveRovingTab(event, switchDetailTab)}
            role="tab"
            tabIndex={tab === 'files' ? 0 : -1}
            type="button"
          >
            <Files size={16} />
            文件
            {anyFileDirty && <span className="tab-dirty-dot" title="有未保存的文件改动" />}
          </button>
        )}
      </div>

      {tab === 'overview' && (
        <div
          aria-labelledby="plugin-tab-overview"
          className="detail-view"
          id="plugin-panel-overview"
          role="tabpanel"
        >
          <section className="work-panel" data-tour-id="plugin-status-panel">
            <div className="panel-heading">
              <div>
                <h3>运行状态</h3>
                <p>状态和可用操作由插件提供。</p>
              </div>
              <span className="live-indicator">
                <span className="status-dot online" />
                实时更新
              </span>
            </div>
            <div className="status-grid">
              {detail.plugin.statusFields.map((field) => {
                const formatted = formatStatus(detail.plugin.state[field.key], field)
                const urlValue = sanitizeBrowserSourceUrl(formatted)
                if (urlValue) {
                  return (
                    <div className="status-item status-item-url" key={field.key}>
                      <span>{field.label}</span>
                      <div className="status-url-row">
                        <code title={urlValue}>{urlValue}</code>
                        <button
                          className="button secondary status-url-copy"
                          onClick={() => {
                            ClipboardSetText(urlValue)
                              .then((copied) =>
                                onNotice(
                                  copied ? `${field.label}已复制` : `复制${field.label}失败`,
                                  copied ? 'success' : 'error',
                                ),
                              )
                              .catch((error) => onNotice(formatError(error), 'error'))
                          }}
                          type="button"
                        >
                          <Clipboard size={14} />
                          复制链接
                        </button>
                      </div>
                    </div>
                  )
                }
                return (
                  <div className="status-item" key={field.key}>
                    <span>{field.label}</span>
                    <strong>{formatted}</strong>
                  </div>
                )
              })}
              {detail.plugin.statusFields.length === 0 && (
                <div className="empty-inline">插件未提供状态信息</div>
              )}
            </div>
          </section>

          <section className="work-panel" data-tour-id="plugin-stats-panel">
            <div className="panel-heading">
              <div>
                <h3>运行健康度（正常不用管）</h3>
                <p>如果玩的时候没反应，可以来看看这里有没有收到观众互动。</p>
              </div>
            </div>
            <div className="status-grid runtime-stats-grid">
              <div className="status-item">
                <span>已收到互动条数</span>
                <strong>{formatStat(stats.eventsSent)}</strong>
              </div>
              <div className="status-item">
                <span>未处理条数</span>
                <strong>{formatStat(stats.eventsDropped)}</strong>
              </div>
              <div className="status-item">
                <span>排队等待处理</span>
                <strong>{formatStat(stats.queueDepth)}</strong>
              </div>
              <div className="status-item">
                <span>平均响应速度</span>
                <strong>{formatLatency(stats.avgWriteLatencyMs)}</strong>
              </div>
              <div className="status-item">
                <span>最近一次正常响应</span>
                <strong>{formatHeartbeat(stats.lastHeartbeatAt)}</strong>
              </div>
              <div className="status-item">
                <span>异常提醒次数</span>
                <strong>{formatStat(stats.heartbeatFailures)}</strong>
              </div>
            </div>
          </section>

          <section className="work-panel" data-tour-id="plugin-actions-panel">
            <div className="panel-heading">
              <div>
                <h3>插件操作</h3>
                <p>危险操作会在执行前再次确认。</p>
              </div>
            </div>
            <div className="operation-grid">
              {detail.plugin.actions.map((action) => (
                <button
                  className="operation-button"
                  disabled={anyBusy}
                  key={action.id}
                  onClick={() => onAction(action)}
                  type="button"
                >
                  <Settings2 size={18} />
                  <span>
                    <strong>{action.label}</strong>
                    <small>{action.description || '执行插件声明的操作'}</small>
                  </span>
                  <ChevronRight size={16} />
                </button>
              ))}
              {detail.plugin.actions.length === 0 && (
                <div className="empty-inline">插件未提供可执行操作</div>
              )}
            </div>
          </section>
        </div>
      )}

      {tab === 'config' && (
        <section
          aria-labelledby="plugin-tab-config"
          className="work-panel config-panel"
          id="plugin-panel-config"
          role="tabpanel"
        >
          <div className="panel-heading">
            <div>
              <h3>插件配置</h3>
              <p>修改后保存，插件会立即应用当前配置。</p>
            </div>
            <span
              aria-live="polite"
              className={`panel-tag ${configDirty ? 'dirty' : 'synced'}`}
            >
              {configDirty ? <CircleDot size={12} /> : <Check size={12} />}
              {configDirty ? '有未保存的更改' : '配置已同步'}
            </span>
          </div>
          {detail.configError && (
            <div className="inline-alert">
              <AlertCircle size={16} />
              <span>{detail.configError}</span>
            </div>
          )}
          <div className="config-form">
            {visibleFields.map(({ key, property }) => (
              <ConfigField
                key={key}
                fieldKey={key}
                options={scanOptions[key] || []}
                persistedValues={detail.config}
                property={property}
                runtimeUrl={String(detail.plugin.state.browserSourceUrl || '')}
                value={configDraft[key]}
                disabled={isBusyKey('save-config')}
                onChange={(value) => onConfigChange(key, value)}
                onScan={() => onScan(key)}
                onNotice={onNotice}
                onValidityChange={(message) =>
                  setConfigValidation((current) => ({ ...current, [key]: message }))
                }
                scanning={isBusyKey(`scan:${key}`)}
              />
            ))}
            {visibleFields.length === 0 && (
              <div className="empty-state compact">
                <SlidersHorizontal size={22} />
                <strong>没有可配置项</strong>
                <span>插件未提供配置项。</span>
              </div>
            )}
          </div>
          <div className="panel-footer" data-tour-id="config-save-footer">
            <div className={`inline-status ${configDirty ? 'dirty' : ''}`}>
              {configInvalid || configDirty ? (
                <CircleDot size={15} />
              ) : (
                <Check size={15} />
              )}
              <span>
                {configInvalid
                  ? '存在无效输入，修正后才能保存'
                  : configDirty
                    ? '保存后将立即应用'
                    : '配置已同步'}
              </span>
            </div>
            <button
              className="button primary"
              disabled={
                isBusyKey('save-config') ||
                visibleFields.length === 0 ||
                !configDirty ||
                configInvalid
              }
              onClick={onSaveConfig}
              type="button"
            >
              {isBusyKey('save-config') ? (
                <RefreshCw className="spin" size={16} />
              ) : (
                <Save size={16} />
              )}
              保存配置
            </button>
          </div>
        </section>
      )}

      {rulesView && (
        <div
          aria-labelledby="plugin-tab-rules"
          hidden={tab !== 'rules'}
          id="plugin-panel-rules"
          role="tabpanel"
        >
          <EventRulesEditor
            ref={rulesEditorRef}
            key={`${detail.plugin.name}:${rulesKeyRevision}`}
            pluginName={detail.plugin.name}
            initial={rulesView}
            onDirtyChange={setRulesDirty}
            onErrorsChange={setRulesHasErrors}
            onNotice={onNotice}
            onViewSync={() => {
              onRefreshDetail()
            }}
          />
        </div>
      )}
      {tab === 'rules' && !rulesView && (
        <div className="empty-inline">该插件未声明事件规则编辑器</div>
      )}

      {tab === 'files' && (
        <section
          aria-labelledby="plugin-tab-files"
          className="file-layout"
          id="plugin-panel-files"
          role="tabpanel"
        >
          <aside className="file-list">
            <div className="file-list-title">
              <Files size={16} />
              <span>可编辑文件</span>
            </div>
            {detail.files.map((file) => {
              const isFileDirty = !file.error && (fileDrafts[file.path] ?? file.content) !== file.content
              return (
                <button
                  className={file.path === selectedFile?.path ? 'active' : ''}
                  key={file.path}
                  onClick={() => requestSwitchFile(file.path)}
                  type="button"
                >
                  <span>
                    {file.label}
                    {isFileDirty && <span className="tab-dirty-dot" style={{ marginLeft: 6 }} title="有未保存更改" />}
                  </span>
                  <small>{file.path}</small>
                </button>
              )
            })}
          </aside>
          {selectedFile && (
            <section className="work-panel file-editor-panel">
              <div className="panel-heading">
                <div>
                  <h3>{selectedFile.label}</h3>
                  <p>{selectedFile.description || '仅可编辑插件允许调整的文件。'}</p>
                </div>
                <span className={`panel-tag ${selectedFileDirty ? 'dirty' : 'synced'}`}>
                  {selectedFileDirty ? <CircleDot size={12} /> : <Check size={12} />}
                  {selectedFileDirty ? '有未保存的更改' : selectedFile.path}
                </span>
              </div>
              {selectedFile.error ? (
                <div className="inline-alert">
                  <AlertCircle size={16} />
                  <span>{selectedFile.error}</span>
                </div>
              ) : (
                <textarea
                  className="file-editor"
                  spellCheck={false}
                  value={fileDrafts[selectedFile.path] ?? ''}
                  onChange={(event) =>
                    setFileDrafts((current) => ({
                      ...current,
                      [selectedFile.path]: event.target.value,
                    }))
                  }
                />
              )}
              <div className="panel-footer">
                <div className={`inline-status ${selectedFileDirty ? 'dirty' : ''}`}>
                  {selectedFileDirty ? <CircleDot size={15} /> : <TerminalSquare size={15} />}
                  <span>{selectedFileDirty ? '有未保存改动，保存后由插件应用更改' : '已与磁盘文件同步'}</span>
                </div>
                <button
                  className="button primary"
                  disabled={Boolean(selectedFile.error) || !selectedFileDirty || isBusyKey(`save-file:${selectedFile.path}`)}
                  onClick={() => {
                    void (async () => {
                      const ok = await onSaveFile(
                        selectedFile.path,
                        fileDrafts[selectedFile.path] ?? selectedFile.content,
                      )
                      if (ok && selectedFile.path.endsWith('.json')) {
                        setRulesKeyRevision((n) => n + 1)
                      }
                    })()
                  }}
                  type="button"
                >
                  {isBusyKey(`save-file:${selectedFile.path}`) ? (
                    <RefreshCw className="spin" size={16} />
                  ) : (
                    <Save size={16} />
                  )}
                  保存文件
                </button>
              </div>
            </section>
          )}
        </section>
      )}
    </div>
  )
}

function ConfigField({
  fieldKey,
  property,
  value,
  options,
  persistedValues,
  runtimeUrl,
  scanning,
  disabled,
  onChange,
  onScan,
  onNotice,
  onValidityChange,
}: {
  fieldKey: string
  property: Record<string, any>
  value: any
  options: string[]
  persistedValues: Record<string, any>
  runtimeUrl: string
  scanning: boolean
  disabled: boolean
  onChange: (value: any) => void
  onScan: () => void
  onNotice: (text: string, tone?: 'success' | 'error' | 'info') => void
  onValidityChange: (message: string) => void
}) {
  const title = property.title || humanize(fieldKey)
  const type = String(property.type || 'string').toLowerCase()
  const enumValues = Array.isArray(property.enum) ? property.enum.map(String) : []
  const enumLabels =
    property['x-enumLabels'] &&
    typeof property['x-enumLabels'] === 'object' &&
    !Array.isArray(property['x-enumLabels'])
      ? (property['x-enumLabels'] as Record<string, unknown>)
      : {}
  const scanCommand = property['x-optionsCommand']
  const copyTemplate = typeof property['x-copyUrlTemplate'] === 'string'
    ? property['x-copyUrlTemplate']
    : ''
  const rawCopyUrl = runtimeUrl || (copyTemplate ? expandUrlTemplate(copyTemplate, persistedValues) : '')
  const copyUrl = sanitizeBrowserSourceUrl(rawCopyUrl)
  const secret = property['x-secret'] === true
  const keyCapture = property['x-keyCapture'] === true
  const [showSecret, setShowSecret] = useState(false)
  const [capturingKey, setCapturingKey] = useState(false)
  const [jsonDraft, setJsonDraft] = useState(() => formatJSONDraft(value))
  const [jsonError, setJsonError] = useState('')
  const [numberDraft, setNumberDraft] = useState<string | null>(null)
  const [numberError, setNumberError] = useState('')
  const lastJSONValue = useRef('')
  const validityChangeRef = useRef(onValidityChange)
  validityChangeRef.current = onValidityChange

  useEffect(() => {
    const normalized = JSON.stringify(value ?? null)
    if (normalized === lastJSONValue.current) return
    lastJSONValue.current = normalized
    setJsonDraft(formatJSONDraft(value))
    setJsonError('')
  }, [value])

  useEffect(() => {
    setNumberDraft(null)
    setNumberError('')
  }, [value])

  useEffect(() => {
    if (type === 'array' || type === 'object') {
      validityChangeRef.current(jsonError)
    } else if (type === 'integer' || type === 'number') {
      validityChangeRef.current(numberError)
    } else {
      validityChangeRef.current('')
    }
  }, [jsonError, numberError, type])

  useEffect(() => {
    if (!capturingKey) return
    const capture = (event: KeyboardEvent) => {
      if (event.repeat) return
      event.preventDefault()
      event.stopPropagation()
      const next = keyboardKeyBinding(event)
      if (!next) {
        onNotice('该按键暂不支持，请使用字母、数字、空格、回车、F1-F12 或方向键。', 'info')
        return
      }
      onChange(next)
      setCapturingKey(false)
    }
    window.addEventListener('keydown', capture, true)
    return () => window.removeEventListener('keydown', capture, true)
  }, [capturingKey, onChange, onNotice])

  return (
    <div className="config-field" data-tour-id={`config-field-${fieldKey}`}>
      <div className="config-label">
        <label htmlFor={`config-${fieldKey}`}>{title}</label>
      </div>
      {type === 'boolean' ? (
        <label className="switch-row compact">
          <span>{value ? '已启用' : '已关闭'}</span>
          <input
            checked={Boolean(value)}
            disabled={disabled}
            id={`config-${fieldKey}`}
            onChange={(event) => onChange(event.target.checked)}
            type="checkbox"
          />
          <span className="switch-track" />
        </label>
      ) : enumValues.length > 0 ? (
        <select
          disabled={disabled}
          id={`config-${fieldKey}`}
          value={String(value ?? '')}
          onChange={(event) => onChange(event.target.value)}
        >
          {enumValues.map((item) => (
            <option key={item} value={item}>
              {String(enumLabels[item] ?? item)}
            </option>
          ))}
        </select>
      ) : keyCapture ? (
        <div className="key-capture-control">
          <button
            aria-label={`${title}，当前为${keyBindingLabel(value)}`}
            aria-pressed={capturingKey}
            className={`key-capture-button ${capturingKey ? 'capturing' : ''}`}
            disabled={disabled}
            id={`config-${fieldKey}`}
            onClick={() => setCapturingKey(true)}
            type="button"
          >
            <Keyboard size={17} />
            <span>
              <strong>{capturingKey ? '请按下键盘按键' : keyBindingLabel(value)}</strong>
              <small>{capturingKey ? '正在捕获，按 Esc 可绑定 Esc' : '点击后捕获按键'}</small>
            </span>
          </button>
          {capturingKey && (
            <button
              className="button secondary key-capture-cancel"
              disabled={disabled}
              onClick={() => setCapturingKey(false)}
              type="button"
            >
              <X size={15} />
              取消
            </button>
          )}
        </div>
      ) : type === 'integer' || type === 'number' ? (
        <div className="json-config-field">
          <input
            disabled={disabled}
            id={`config-${fieldKey}`}
            max={property.maximum}
            min={property.minimum}
            step={type === 'integer' ? 1 : 'any'}
            type="number"
            value={
              numberDraft !== null
                ? numberDraft
                : value === undefined || value === null || Number.isNaN(Number(value))
                  ? ''
                  : String(value)
            }
            onChange={(event) => {
              const raw = event.target.value
              setNumberDraft(raw)
              if (raw.trim() === '') {
                setNumberError('请输入有效数字')
                return
              }
              const parsed = Number(raw)
              if (!Number.isFinite(parsed) || (type === 'integer' && !Number.isInteger(parsed))) {
                setNumberError(type === 'integer' ? '请输入有效整数' : '请输入有效数字')
                return
              }
              setNumberError('')
              onChange(parsed)
            }}
            onBlur={() => {
              if (!numberError) {
                setNumberDraft(null)
              }
            }}
          />
          {numberError && <small className="field-error">{numberError}</small>}
        </div>
      ) : type === 'array' || type === 'object' ? (
        <div className="json-config-field">
          <textarea
            className={`file-editor json-config-editor ${jsonError ? 'invalid' : ''}`}
            disabled={disabled}
            id={`config-${fieldKey}`}
            spellCheck={false}
            value={jsonDraft}
            onChange={(event) => {
              const raw = event.target.value
              setJsonDraft(raw)
              try {
                const parsed = raw.trim() === '' ? (type === 'array' ? [] : {}) : JSON.parse(raw)
                setJsonError('')
                lastJSONValue.current = JSON.stringify(parsed)
                onChange(parsed)
              } catch (error) {
                setJsonError(formatError(error))
              }
            }}
          />
          {jsonError && <small className="field-error">{jsonError}</small>}
        </div>
      ) : scanCommand ? (
        <div className="scan-control">
          <input
            disabled={disabled}
            id={`config-${fieldKey}`}
            value={String(value ?? '')}
            onChange={(event) => onChange(event.target.value)}
          />
          <button
            className="button secondary"
            disabled={disabled || scanning}
            onClick={onScan}
            type="button"
          >
            {scanning ? <RefreshCw className="spin" size={15} /> : <ScanLine size={15} />}
            扫描
          </button>
        </div>
      ) : (
        <div className={secret ? 'secret-control' : ''}>
          <input
            disabled={disabled}
            id={`config-${fieldKey}`}
            maxLength={property.maxLength}
            minLength={property.minLength}
            type={secret && !showSecret ? 'password' : 'text'}
            value={String(value ?? '')}
            onChange={(event) => onChange(event.target.value)}
          />
          {secret && (
            <button
              aria-label={showSecret ? '隐藏密钥' : '显示密钥'}
              className="icon-button"
              disabled={disabled}
              onClick={() => setShowSecret((current) => !current)}
              title={showSecret ? '隐藏密钥' : '显示密钥'}
              type="button"
            >
              {showSecret ? <EyeOff size={16} /> : <Eye size={16} />}
            </button>
          )}
        </div>
      )}
      {options.length > 0 && (
        <select
          aria-label={`${title}扫描结果`}
          className="scan-result"
          disabled={disabled}
          value={String(value ?? '')}
          onChange={(event) => onChange(event.target.value)}
        >
          {options.map((item) => (
            <option key={item} value={item}>
              {item}
            </option>
          ))}
        </select>
      )}
      {property.description && <small>{property.description}</small>}
      {copyTemplate && (
        <div className="browser-source-card">
          <div className="browser-source-heading">
            <Link2 size={16} />
            <div>
              <strong>{property['x-copyTitle'] || '直播画面链接（OBS / 哔哩哔哩直播姬）'}</strong>
              <span>玩法运行期间有效 · 复制后放到直播软件里即可</span>
            </div>
          </div>
          <div className="browser-source-row">
            <code>{copyUrl || '—'}</code>
            <button
              className="button secondary"
              disabled={!copyUrl}
              onClick={() => {
                ClipboardSetText(copyUrl)
                  .then((copied) =>
                    onNotice(
                      copied ? '直播画面链接已复制，请粘贴到 OBS 或哔哩哔哩直播姬' : '复制链接失败，请手动选中复制',
                      copied ? 'success' : 'error',
                    ),
                  )
                  .catch((error) => onNotice(formatError(error), 'error'))
              }}
              type="button"
            >
              <Clipboard size={15} />
              复制链接
            </button>
          </div>
          <small className="browser-source-guide">
            • <strong>OBS Studio</strong>：在「来源」点 <strong>+</strong> → 选「浏览器」→ 把链接粘贴到「URL」→ 填好上方说明里的推荐宽度和高度。<br />
            • <strong>哔哩哔哩直播姬</strong>：在左侧「素材」点 <strong>+</strong> → 选「浏览器源」→ 粘贴网址 → <strong>务必点开下方的「高级设置」，在里面填写推荐的宽度和高度</strong>（不要只靠鼠标硬拉边框，否则画面会模糊或比例变形）。
          </small>
        </div>
      )}
    </div>
  )
}

function SimulatorPage({
  plugins,
  busy,
  onSend,
}: {
  plugins: main.PluginView[]
  busy: boolean
  onSend: (request: main.SimulatorRequest) => Promise<void>
}) {
  const [kind, setKind] = useState('gift')
  const [form, setForm] = useState<SimulatorForm>({ ...initialSimulatorForm })
  const candidates = plugins.filter((item) => item.running && item.subscribe.includes(kind))

  const chooseKind = (next: (typeof eventKinds)[number]) => {
    setKind(next.id)
    if (next.id === 'danmu') {
      setForm((current) => ({ ...current, text: next.defaultText }))
    }
    if (next.id === 'superchat') {
      setForm((current) => ({ ...current, superchatText: next.defaultText }))
    }
  }

  const update = (key: keyof SimulatorForm, value: string) => {
    setForm((current) => ({ ...current, [key]: value }))
  }

  const integerInRange = (value: string, min: number, max: number) => {
    if (value.trim() === '') return false
    const parsed = Number(value)
    return Number.isInteger(parsed) && parsed >= min && parsed <= max
  }
  const numberAtLeast = (value: string, min: number) => {
    if (value.trim() === '') return false
    const parsed = Number(value)
    return Number.isFinite(parsed) && parsed >= min
  }

  const identityValid =
    integerInRange(form.uid, 1, Number.MAX_SAFE_INTEGER) && form.uname.trim() !== ''
  const formValid =
    identityValid &&
    (kind === 'danmu'
      ? form.text.trim() !== ''
      : kind === 'gift'
        ? form.giftName.trim() !== '' &&
          integerInRange(form.giftQuantity, 1, 2147483647) &&
          numberAtLeast(form.giftUnitPrice, 0)
        : kind === 'guard'
          ? ['1', '2', '3'].includes(form.guardLevel)
          : kind === 'superchat'
            ? form.superchatText.trim() !== '' && numberAtLeast(form.superchatAmount, 0)
            : ['1', '2', '3', '4', '5', '6'].includes(form.interactType))

  const buildRequest = (): main.SimulatorRequest => {
    const quantity = Math.max(1, Number(form.giftQuantity) || 1)
    return {
      kind,
      text: kind === 'danmu' ? form.text : kind === 'superchat' ? form.superchatText : '',
      uid: Number(form.uid),
      uname: form.uname.trim(),
      face: form.face.trim() || undefined,
      giftName: kind === 'gift' ? form.giftName : '',
      blindGiftName: kind === 'gift' && form.blindGiftName.trim() ? form.blindGiftName.trim() : undefined,
      quantity,
      unitPrice: kind === 'gift' ? Number(form.giftUnitPrice) : 0,
      guardLevel: kind === 'guard' ? Number(form.guardLevel) : 0,
      amount: kind === 'superchat' ? Number(form.superchatAmount) : 0,
      interactType: kind === 'interact' ? Number(form.interactType) : 0,
    } as main.SimulatorRequest
  }

  return (
    <div className="page-stack">
      <section className="page-intro compact">
        <div>
          <p className="section-kicker">开播前测试</p>
          <h2>开播前试玩</h2>
          <p>不用真开播也不用花钱刷礼物！假装观众发一条弹幕或送礼物，马上看看画面有没有反应。</p>
        </div>
        <div className="sim-target-summary">
          <strong>{candidates.length}</strong>
          <span>个正在运行的玩法能收到</span>
        </div>
      </section>

      <section className="work-panel simulator-panel" data-tour-id="simulator-panel">
        <div className="event-kind-grid">
          {eventKinds.map((item) => (
            <button
              className={kind === item.id ? 'active' : ''}
              key={item.id}
              onClick={() => chooseKind(item)}
              type="button"
            >
              <FlaskConical size={17} />
              {item.label}
            </button>
          ))}
        </div>
        <div className="simulator-fields">
          {kind === 'danmu' && (
            <label className="field simulator-event-field">
              <span>弹幕内容</span>
              <textarea
                rows={4}
                value={form.text}
                onChange={(event) => update('text', event.target.value)}
              />
              <small>模拟一条观众发送的弹幕。</small>
            </label>
          )}
          {kind === 'gift' && (
            <div className="simulator-field-grid">
              <label className="field">
                <span>礼物名称</span>
                <input
                  value={form.giftName}
                  onChange={(event) => update('giftName', event.target.value)}
                  placeholder="例如 小心心"
                />
              </label>
              <label className="field">
                <span>礼物数量</span>
                <input
                  inputMode="numeric"
                  min={1}
                  step={1}
                  type="number"
                  value={form.giftQuantity}
                  onChange={(event) => update('giftQuantity', event.target.value)}
                />
              </label>
              <label className="field">
                <span>礼物单价（元，免费礼物填 0）</span>
                <input
                  inputMode="decimal"
                  min={0}
                  step="0.01"
                  type="number"
                  value={form.giftUnitPrice}
                  onChange={(event) => update('giftUnitPrice', event.target.value)}
                />
                <small>用来测试只收付费礼物的玩法（比如我爱捡叶子，填 0 不会掉叶）。</small>
              </label>
              <label className="field">
                <span>盲盒名字（普通礼物不用填）</span>
                <input
                  value={form.blindGiftName}
                  onChange={(event) => update('blindGiftName', event.target.value)}
                  placeholder="例如 心动盲盒"
                />
                <small>如果想测试盲盒爆出的礼物，再在这里填盲盒名。</small>
              </label>
            </div>
          )}
          {kind === 'guard' && (
            <div className="simulator-field-grid single-row">
              <label className="field">
                <span>上舰等级</span>
                <select
                  value={form.guardLevel}
                  onChange={(event) => update('guardLevel', event.target.value)}
                >
                  {guardLevels.map((item) => (
                    <option key={item.value} value={item.value}>
                      {item.label}
                    </option>
                  ))}
                </select>
              </label>
            </div>
          )}
          {kind === 'superchat' && (
            <div className="simulator-field-grid">
              <label className="field simulator-event-field">
                <span>醒目留言内容</span>
                <textarea
                  rows={3}
                  value={form.superchatText}
                  onChange={(event) => update('superchatText', event.target.value)}
                />
              </label>
              <label className="field">
                <span>醒目留言金额（元）</span>
                <input
                  inputMode="decimal"
                  min={0}
                  step="0.01"
                  type="number"
                  value={form.superchatAmount}
                  onChange={(event) => update('superchatAmount', event.target.value)}
                />
              </label>
            </div>
          )}
          {kind === 'interact' && (
            <div className="simulator-field-grid single-row">
              <label className="field">
                <span>互动类型</span>
                <select
                  value={form.interactType}
                  onChange={(event) => update('interactType', event.target.value)}
                >
                  {interactTypes.map((item) => (
                    <option key={item.value} value={item.value}>
                      {item.label}
                    </option>
                  ))}
                </select>
              </label>
            </div>
          )}
          <div className="simulator-identity">
            <span className="target-list-label">模拟用户</span>
            <label className="field">
              <span>UID</span>
              <input
                inputMode="numeric"
                min={1}
                step={1}
                type="number"
                value={form.uid}
                onChange={(event) => update('uid', event.target.value)}
              />
            </label>
            <label className="field">
              <span>昵称</span>
              <input
                value={form.uname}
                onChange={(event) => update('uname', event.target.value)}
              />
            </label>
            <label className="field">
              <span>头像 URL（可选）</span>
              <input
                value={form.face}
                onChange={(event) => update('face', event.target.value)}
                placeholder="https://i0.hdslb.com/..."
              />
            </label>
          </div>
        </div>
        <div className="target-list">
          <span className="target-list-label">接收插件</span>
          {candidates.length > 0 ? (
            candidates.map((item) => (
              <span className="target-chip" key={item.name}>
                <CircleDot size={13} />
                {item.displayName || item.name}
              </span>
            ))
          ) : (
            <span className="muted-text">还没有正在运行的玩法哦！先去左边「插件管理」点【启动】，再回来试玩。</span>
          )}
        </div>
        <div className="panel-footer">
          <div className="inline-status">
            <ScanLine size={15} />
            <span>这条测试互动只发给你自己电脑上的玩法，不会发到真直播间里。</span>
          </div>
          <button
            className="button primary"
            disabled={busy || candidates.length === 0 || !formValid}
            onClick={() => void onSend(buildRequest())}
            type="button"
          >
            {busy ? <RefreshCw className="spin" size={16} /> : <Send size={16} />}
            发送试玩互动
          </button>
        </div>
      </section>
    </div>
  )
}

function LogsPage({
  logs,
  busy,
  onClear,
  onCopy,
}: {
  logs: LogEntry[]
  busy: boolean
  onClear: () => void
  onCopy: () => void
}) {
  const [query, setQuery] = useState('')
  const logRef = useRef<HTMLDivElement>(null)
  const followLatestRef = useRef(true)
  const filtered = query
    ? logs.filter((entry) => entry.line.toLowerCase().includes(query.toLowerCase()))
    : logs

  useEffect(() => {
    if (logRef.current && !query && followLatestRef.current) {
      logRef.current.scrollTop = logRef.current.scrollHeight
    }
  }, [logs, query])

  return (
    <div className="page-stack logs-stack">
      <section className="page-intro compact">
        <div>
          <p className="section-kicker">平时不用管</p>
          <h2>问题排查日志</h2>
          <p>软件正常运行期间不用看这里。只有遇到报错或断线找客服帮忙时，点「复制最新 20 条」发给对方即可。</p>
        </div>
        <div className="metric-single">
          <strong>{logs.length}</strong>
          <span>当前行数</span>
        </div>
      </section>

      <section className="work-panel logs-panel" data-tour-id="logs-panel">
        <div className="log-toolbar">
          <label className="search-box">
            <Search size={16} />
            <input
              placeholder="筛选日志"
              value={query}
              onChange={(event) => setQuery(event.target.value)}
            />
          </label>
          <div className="action-row">
            <button
              className="icon-text-button"
              disabled={logs.length === 0}
              onClick={onCopy}
              type="button"
            >
              <Clipboard size={16} />
              复制最新 20 条
            </button>
            <button
              className="icon-text-button danger-text"
              disabled={busy || logs.length === 0}
              onClick={onClear}
              type="button"
            >
              <Trash2 size={16} />
              清空
            </button>
          </div>
        </div>
        <div
          className="log-console"
          onScroll={(event) => {
            followLatestRef.current = shouldFollowLogs(event.currentTarget)
          }}
          ref={logRef}
        >
          {filtered.length > 0 ? (
            filtered.map((entry, index) => (
              <div className="log-line" key={entry.id}>
                <span className="log-index">{String(index + 1).padStart(3, '0')}</span>
                <span>{entry.line}</span>
              </div>
            ))
          ) : (
            <div className="empty-state compact">
              <ScrollText size={22} />
              <strong>{query ? '没有匹配的日志' : '暂无日志'}</strong>
              <span>{query ? '尝试缩短筛选词。' : '应用运行后日志会出现在这里。'}</span>
            </div>
          )}
        </div>
      </section>
    </div>
  )
}

function moveRovingTab<T extends string>(
  event: ReactKeyboardEvent<HTMLButtonElement>,
  onChange: (tab: T) => void,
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
  const value = target.dataset.tab as T | undefined
  if (!value) return
  event.preventDefault()
  target.focus()
  onChange(value)
}

function StatusBadge({ plugin: item }: { plugin: main.PluginView }) {
  const tone = item.running
    ? 'running'
    : item.lastError
      ? 'error'
      : item.enabled
        ? 'ready'
        : 'disabled'
  return (
    <span className={`status-badge ${tone}`}>
      <span className="status-dot" />
      {item.status}
    </span>
  )
}

function eventPayload<T>(data: any[]): T | null {
  const value = data[0]
  if (!value) return null
  if (typeof value === 'string') {
    try {
      return JSON.parse(value) as T
    } catch {
      return null
    }
  }
  return value as T
}

function connectionStateLabel(state: string): string {
  switch (state) {
    case 'connecting':
      return '正在连入直播间…'
    case 'authenticated':
      return '已连上直播间'
    case 'reconnecting':
      return '断线自动重连中…'
    case 'disconnected':
      return '已断开'
    case 'error':
      return '连接失败'
    default:
      return '未连接'
  }
}

function mergeLiveConnection(
  current: main.LiveView,
  connection: main.LiveConnectionView,
): main.LiveView {
  const next = main.LiveView.createFrom(current)
  next.connectionState = connection.state
  next.realRoom = connection.realRoom
  next.anchorUid = connection.anchorUid
  next.lastConnectedAt = connection.lastConnectedAt
  next.lastErrorCode = connection.lastErrorCode
  next.statusDetail = connection.statusDetail
  next.popularity = connection.popularity
  next.reconnectCount = connection.reconnectCount
  next.terminal = connection.terminal
  next.lastEventKind = connection.lastEventKind
  next.lastEventAt = connection.lastEventAt
  if (Array.isArray(connection.events)) {
    next.events = connection.events.map((event) => main.LiveEventView.createFrom(event))
  }
  if (connection.room) next.room = connection.room
  next.status = connectionStatusText(next)
  return next
}

function connectionStatusText(
  connection: Pick<
    main.LiveView,
    'connectionState' | 'statusDetail' | 'lastErrorCode' | 'realRoom'
  >,
): string {
  switch (connection.connectionState) {
    case 'connecting':
      return '正在连入直播间…'
    case 'authenticated':
      return connection.realRoom > 0
        ? `已连上直播间 · 房号 ${connection.realRoom}`
        : '已连上直播间'
    case 'reconnecting':
      return '网络闪断，正在自动重连…'
    case 'error':
      return connection.lastErrorCode
        ? `${connection.statusDetail || '连不上直播间'}（${connection.lastErrorCode}）`
        : connection.statusDetail || '连不上直播间，请检查房间号或网络'
    case 'disconnected':
      return '直播间已断开（开播后点「连接直播间」重连）'
    default:
      return '还没连接（填好房间号点「连接直播间」即可）'
  }
}

function formatEventTime(value: string): string {
  if (!value) return ''
  const date = new Date(value)
  if (Number.isNaN(date.getTime())) return ''
  return date.toLocaleTimeString('zh-CN', {
    hour: '2-digit',
    minute: '2-digit',
    second: '2-digit',
    hour12: false,
  })
}

const interactTypeLabels: Record<number, string> = {
  1: '入场',
  2: '关注',
  3: '分享',
  4: '特别关注',
  5: '互相关注',
  6: '点赞',
}

function liveEventDetail(event: main.LiveEventView): string {
  const data = event.data || {}
  switch (event.kind) {
    case 'danmu':
      return String(data.text || '（空弹幕）')
    case 'gift': {
      const name = String(data.giftName || '礼物')
      const blindName = String(data.blindGiftName || '')
      const quantity = Number(data.quantity || 1)
      const price = Number(data.unitPrice || 0)
      const giftLabel = blindName && blindName !== name ? `${blindName} → ${name}` : name
      return `${giftLabel} × ${quantity}${price > 0 ? ` · 单价 ${price} 元` : ''}`
    }
    case 'guard': {
      const level = Number(data.guardLevel || 0)
      const quantity = Number(data.quantity || 1)
      return `${level > 0 ? `${level} 级舰长` : '舰长'} × ${quantity}`
    }
    case 'superchat': {
      const amount = Number(data.amount || 0)
      const text = String(data.text || '')
      return `${amount > 0 ? `¥${amount}` : '醒目留言'}${text ? ` · ${text}` : ''}`
    }
    case 'interact': {
      const type = Number(data.msgType || 0)
      return interactTypeLabels[type] || `互动类型 ${type || '未知'}`
    }
    case 'system':
      return String(data.command || '直播系统事件')
    default:
      return '直播事件'
  }
}

function formatStatus(value: unknown, field: plugin.StatusField): string {
  if (value === undefined || value === null || value === '') return '—'
  const text = String(value)
  return field.values?.[text] || text
}

function configFieldVisible(property: Record<string, any>, values: Record<string, any>) {
  const conditions = property['x-showWhen']
  if (!conditions || typeof conditions !== 'object' || Array.isArray(conditions)) return true
  return Object.entries(conditions).every(([key, expected]) => {
    const current = values[key]
    if (Array.isArray(expected)) return expected.some((item) => String(item) === String(current))
    return String(current) === String(expected)
  })
}

function expandUrlTemplate(template: string, values: Record<string, any>): string {
  return template.replace(/\{([a-zA-Z0-9_-]+)\}/g, (_match, key: string) =>
    encodeURIComponent(String(values[key] ?? '')),
  )
}

function formatJSONDraft(value: any): string {
  if (value === undefined || value === null || value === '') return ''
  try {
    return JSON.stringify(value, null, 2)
  } catch {
    return ''
  }
}

function formatStat(value: unknown): string {
  if (value === undefined || value === null || value === '') return '0'
  const number = Number(value)
  return Number.isFinite(number) ? number.toLocaleString('zh-CN') : String(value)
}

function formatLatency(value: unknown): string {
  const number = Number(value)
  if (!Number.isFinite(number) || number < 0) return '—'
  return `${number.toFixed(number < 10 ? 1 : 0)} ms`
}

function formatHeartbeat(value: unknown): string {
  const text = String(value || '')
  return text ? formatEventTime(text) || '—' : '—'
}

function configValuesEqual(
  left: Record<string, any> | undefined,
  right: Record<string, any> | undefined,
): boolean {
  return JSON.stringify(left ?? {}) === JSON.stringify(right ?? {})
}

function keyboardKeyBinding(event: KeyboardEvent): string {
  const byCode: Record<string, string> = {
    Space: 'Space',
    Enter: 'Enter',
    NumpadEnter: 'Enter',
    Escape: 'Escape',
    Tab: 'Tab',
    Backspace: 'Backspace',
    ShiftLeft: 'Shift',
    ShiftRight: 'Shift',
    ControlLeft: 'Ctrl',
    ControlRight: 'Ctrl',
    AltLeft: 'Alt',
    AltRight: 'Alt',
    ArrowLeft: 'Left',
    ArrowUp: 'Up',
    ArrowRight: 'Right',
    ArrowDown: 'Down',
  }
  if (byCode[event.code]) return byCode[event.code]
  if (/^Key[A-Z]$/.test(event.code)) return event.code.slice(3)
  if (/^Digit[0-9]$/.test(event.code)) return event.code.slice(5)
  if (/^Numpad[0-9]$/.test(event.code)) return event.code.slice(6)
  if (/^F(?:[1-9]|1[0-2])$/.test(event.code)) return event.code

  const byKey: Record<string, string> = {
    ' ': 'Space',
    Enter: 'Enter',
    Escape: 'Escape',
    Tab: 'Tab',
    Backspace: 'Backspace',
    Shift: 'Shift',
    Control: 'Ctrl',
    Alt: 'Alt',
    ArrowLeft: 'Left',
    ArrowUp: 'Up',
    ArrowRight: 'Right',
    ArrowDown: 'Down',
  }
  if (byKey[event.key]) return byKey[event.key]
  if (/^[a-zA-Z0-9]$/.test(event.key)) return event.key.toUpperCase()
  return ''
}

function keyBindingLabel(value: unknown): string {
  const raw = String(value ?? '').trim()
  if (!raw) return '未设置'
  const labels: Record<string, string> = {
    SPACE: '空格',
    ENTER: '回车',
    ESCAPE: 'Esc',
    ESC: 'Esc',
    TAB: 'Tab',
    BACKSPACE: '退格',
    SHIFT: 'Shift',
    CTRL: 'Ctrl',
    ALT: 'Alt',
    LEFT: '左方向键',
    UP: '上方向键',
    RIGHT: '右方向键',
    DOWN: '下方向键',
  }
  return labels[raw.toUpperCase()] || raw
}

function humanize(value: string): string {
  return value
    .replace(/[_-]+/g, ' ')
    .replace(/([a-z])([A-Z])/g, '$1 $2')
    .replace(/\b\w/g, (character) => character.toUpperCase())
}

function toPluginTourSteps(guide?: plugin.OnboardingGuide): TourStep[] {
  if (!guide || !Array.isArray(guide.steps)) return []
  return guide.steps.map((step) => {
    const tab =
      step.tab === 'overview' ||
      step.tab === 'config' ||
      step.tab === 'rules' ||
      step.tab === 'files'
        ? step.tab
        : undefined
    const preferredSide: TourBubbleSide =
      step.preferredSide === 'top' ||
      step.preferredSide === 'bottom' ||
      step.preferredSide === 'left' ||
      step.preferredSide === 'right'
        ? step.preferredSide
        : 'bottom'
    return {
      id: step.id,
      targetId: step.targetId,
      tab,
      title: step.title,
      content: step.content,
      tip: step.tip || undefined,
      preferredSide,
    }
  })
}

function configFields(schema: Record<string, any>) {
  const properties = (schema?.properties || {}) as Record<string, Record<string, any>>
  return Object.entries(properties)
    .map(([key, property]) => ({ key, property }))
    .sort((left, right) => {
      const leftOrder = Number(left.property['x-order'] ?? 1_000_000)
      const rightOrder = Number(right.property['x-order'] ?? 1_000_000)
      return leftOrder === rightOrder
        ? left.key.localeCompare(right.key)
        : leftOrder - rightOrder
    })
}

function formatBytes(bytes: number): string {
  if (!Number.isFinite(bytes) || bytes <= 0) return ''
  if (bytes < 1024) return `${bytes} B`
  const kb = bytes / 1024
  if (kb < 1024) return `${kb.toFixed(1)} KB`
  return `${(kb / 1024).toFixed(2)} MB`
}

function formatUpdateTime(iso: string): string {
  const d = new Date(iso)
  if (Number.isNaN(d.getTime())) return iso
  return d.toLocaleString('zh-CN', {
    hour12: false,
    month: '2-digit',
    day: '2-digit',
    hour: '2-digit',
    minute: '2-digit',
  })
}

function formatProgressText(progress: UpdateProgress): string {
  const sourceLabel =
    progress.source === 'fallback'
      ? 'GitHub 备用源'
      : progress.source === 'cache'
        ? '本地缓存'
        : '国内高速源'
  if (progress.total > 0 && progress.stage === 'downloading') {
    const pct = Math.min(100, Math.max(0, Math.round(progress.percent)))
    return `${progress.message}（${sourceLabel} · ${pct}% · ${formatBytes(progress.downloaded)} / ${formatBytes(progress.total)}）`
  }
  return progress.source ? `${progress.message}（${sourceLabel}）` : progress.message
}

function pluginLabelForList(plugins: main.PluginView[], name: string): string {
  const found = plugins.find((item) => item.name === name)
  return found?.displayName || name
}
