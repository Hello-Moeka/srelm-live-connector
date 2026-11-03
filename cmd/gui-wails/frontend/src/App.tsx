import { FormEvent, useEffect, useRef, useState } from 'react'
import {
  Activity,
  AlertCircle,
  ArrowLeft,
  Blocks,
  Check,
  ChevronRight,
  CircleDot,
  Clipboard,
  FileArchive,
  Files,
  FlaskConical,
  FolderInput,
  LayoutDashboard,
  Link2,
  LogOut,
  Play,
  QrCode,
  Radio,
  RefreshCw,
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
} from 'lucide-react'
import {
  ClearLogs,
  ConnectLive,
  DisconnectLive,
  GetPluginDetail,
  GetSnapshot,
  ImportPluginFolder,
  ImportPluginZip,
  LogoutBilibili,
  PollQrLogin,
  RefreshPlugins,
  RunPluginAction,
  SaveLiveConnection,
  SavePluginConfig,
  SavePluginFile,
  ScanPluginOptions,
  SendSimulator,
  SetPluginEnabled,
  StartQrLogin,
  StartEnabledPlugins,
  StartPlugin,
  StopAllPlugins,
  StopPlugin,
} from '../wailsjs/go/main/App'
import { live, main, plugin } from '../wailsjs/go/models'
import { EventsOn } from '../wailsjs/runtime/runtime'
import './App.css'

type PageKey = 'live' | 'plugins' | 'simulator' | 'logs'
type PluginTab = 'overview' | 'config' | 'files'
type Notice = { tone: 'success' | 'error' | 'info'; text: string }
type ConfirmRequest = {
  title: string
  message: string
  confirmLabel: string
  tone: 'danger' | 'primary'
  action: () => Promise<void>
}

const navigation: Array<{
  key: PageKey
  label: string
  caption: string
  icon: typeof Radio
}> = [
  { key: 'live', label: '直播连接', caption: 'B站接入', icon: Radio },
  { key: 'plugins', label: '插件', caption: '启动与管理', icon: Blocks },
  { key: 'simulator', label: '模拟器', caption: '开发事件', icon: FlaskConical },
  { key: 'logs', label: '日志', caption: '运行记录', icon: ScrollText },
]

const eventKinds = [
  { id: 'danmu', label: '弹幕', defaultText: '来了' },
  { id: 'gift', label: '礼物', defaultText: '小心心' },
  { id: 'guard', label: '上舰', defaultText: '开舰长了' },
  { id: 'superchat', label: '醒目留言', defaultText: 'SC 留言' },
  { id: 'interact', label: '互动', defaultText: '关注了' },
]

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
  const [busy, setBusy] = useState('')
  const [notice, setNotice] = useState<Notice | null>(null)
  const [confirmRequest, setConfirmRequest] = useState<ConfirmRequest | null>(null)
  const [loadError, setLoadError] = useState('')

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

    const cancelSnapshot = EventsOn('app:snapshot', (...data: any[]) => {
      const next = eventPayload<main.Snapshot>(data)
      if (next) applySnapshot(next)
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
      setSnapshot((current) => {
        if (!current) return current
        if (current.logs[current.logs.length - 1] === line) return current
        return { ...current, logs: [...current.logs, line].slice(-500) } as main.Snapshot
      })
    })
    return () => {
      alive = false
      cancelSnapshot()
      cancelState()
      cancelLiveState()
      cancelLog()
    }
  }, [])

  useEffect(() => {
    if (!notice) return
    const timer = window.setTimeout(() => setNotice(null), 4200)
    return () => window.clearTimeout(timer)
  }, [notice])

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
    setLoadError('')
    setDetail((current) => {
      if (!current) return null
      const live = next.plugins.find(
        (item) => item.name === current.plugin.name && item.running,
      )
      if (!live) return null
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

  useEffect(() => {
    const phase = snapshot?.auth?.phase
    if (phase !== 'waiting_scan' && phase !== 'waiting_confirm') return
    let cancelled = false
    let timer = 0
    const poll = async () => {
      try {
        const next = await PollQrLogin()
        if (cancelled) return
        applyAuthView(next)
        if (next.phase === 'waiting_scan' || next.phase === 'waiting_confirm') {
          timer = window.setTimeout(poll, 2000)
        }
      } catch (error) {
        if (cancelled) return
        showNotice(formatError(error), 'error')
        timer = window.setTimeout(poll, 3000)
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

  const execute = async (
    key: string,
    operation: () => Promise<unknown>,
    successMessage?: string,
  ) => {
    setBusy(key)
    try {
      await operation()
      if (successMessage) showNotice(successMessage)
    } catch (error) {
      showNotice(formatError(error), 'error')
    } finally {
      setBusy('')
    }
  }

  const enterPlugin = async (name: string) => {
    const target = snapshot?.plugins.find((item) => item.name === name)
    if (!target?.running) {
      showNotice('插件启动后才能进入其配置与文件页', 'info')
      return
    }
    await execute('enter-plugin', async () => {
      const next = await GetPluginDetail(name)
      setDetail(next)
      setConfigDraft({ ...next.config })
      setScanOptions({})
      setPluginTab('overview')
      setSelectedPlugin(name)
    })
  }

  const leaveDetail = () => {
    setDetail(null)
    setPluginTab('overview')
    setConfigDraft({})
    setScanOptions({})
  }

  const selectPage = (page: PageKey) => {
    setActivePage(page)
    if (page === 'plugins' && detail) setDetail(null)
  }

  if (!snapshot) {
    return (
      <div className="startup-screen">
        <div className="brand-mark large">
          <Link2 size={24} />
        </div>
        <strong>SrelmB站玩法连接器</strong>
        <span>{loadError ? `启动失败：${loadError}` : '正在载入底座状态…'}</span>
      </div>
    )
  }

  const enabledCount = snapshot.plugins.filter((item) => item.enabled).length
  const runningCount = snapshot.plugins.filter((item) => item.running).length
  const activeNavigation = navigation.find((item) => item.key === activePage)!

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

        <nav className="primary-nav" aria-label="主导航">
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

        <div className="sidebar-foot">
          <div className="runtime-line">
            <span className={`status-dot ${runningCount > 0 ? 'online' : ''}`} />
            <span>
              {runningCount} 运行中 / {enabledCount} 已启用
            </span>
          </div>
          <div className="version-line">
            <span>v{snapshot.app.version}</span>
            <span>Wails · WebView2</span>
          </div>
        </div>
      </aside>

      <main className="workspace">
        <header className="workspace-header">
          <div>
            <p className="eyebrow">{activeNavigation.caption}</p>
            <h1>{activeNavigation.label}</h1>
          </div>
          <div className="header-status">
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
          {activePage === 'live' && (
            <LivePage
              auth={snapshot.auth}
              live={snapshot.live}
              busy={busy === 'save-live'}
              connectionBusy={busy === 'connect-live' || busy === 'disconnect-live'}
              authBusy={busy === 'start-qr' || busy === 'logout-bili'}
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
              onSave={(room, enabled) =>
                execute(
                  'save-live',
                  async () => {
                    const next = await SaveLiveConnection(room, enabled)
                    applySnapshot(next)
                  },
                  '直播连接参数已保存',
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
              pluginsDir={snapshot.pluginsDir}
              selected={selectedPlugin}
              busy={busy}
              onSelect={setSelectedPlugin}
              onEnter={enterPlugin}
              onToggle={(name, enabled) =>
                execute(
                  `toggle:${name}`,
                  async () => {
                    const next = await SetPluginEnabled(name, enabled)
                    applySnapshot(next)
                  },
                  enabled ? `已启用插件 ${name}` : `已停用插件 ${name}`,
                )
              }
              onStart={(name) =>
                execute(
                  `start:${name}`,
                  async () => {
                    const next = await StartPlugin(name)
                    applySnapshot(next)
                  },
                  `插件 ${name} 已启动`,
                )
              }
              onStop={(name) =>
                confirmAndRun(
                  '停止插件',
                  `停止 ${name} 后，其详情页会关闭。`,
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
            />
          )}

          {activePage === 'plugins' && detail && (
            <PluginDetailPage
              detail={detail}
              tab={pluginTab}
              busy={busy}
              configDraft={configDraft}
              scanOptions={scanOptions}
              onBack={leaveDetail}
              onTab={setPluginTab}
              onConfigChange={(key, value) =>
                setConfigDraft((current) => ({ ...current, [key]: value }))
              }
              onScan={(key) =>
                execute(`scan:${key}`, async () => {
                  const values = await ScanPluginOptions(detail.plugin.name, key)
                  setScanOptions((current) => ({ ...current, [key]: values }))
                  if (values.length > 0) {
                    setConfigDraft((current) => ({ ...current, [key]: values[0] }))
                  }
                  showNotice(`已扫描到 ${values.length} 个可选项`, 'info')
                })
              }
              onSaveConfig={() =>
                execute(
                  'save-config',
                  async () => {
                    const next = await SavePluginConfig(detail.plugin.name, configDraft)
                    setDetail(next)
                    setConfigDraft({ ...next.config })
                  },
                  '插件配置已保存',
                )
              }
              onSaveFile={(path, content) =>
                execute(
                  `save-file:${path}`,
                  async () => {
                    const next = await SavePluginFile(detail.plugin.name, path, content)
                    setDetail(next)
                  },
                  '插件文件已保存',
                )
              }
              onAction={(action) => {
                const run = async () => {
                  const next = await RunPluginAction(detail.plugin.name, action.id)
                  applySnapshot(next)
                  showNotice(`已执行：${action.label}`)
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
                execute(`action:${action.id}`, run)
              }}
            />
          )}

          {activePage === 'simulator' && (
            <SimulatorPage
              plugins={snapshot.plugins}
              busy={busy === 'simulate'}
              onSend={(kind, text) =>
                execute('simulate', async () => {
                  const result = await SendSimulator(kind, text)
                  applySnapshot(result.snapshot)
                  showNotice(result.message, result.targets.length ? 'success' : 'info')
                })
              }
            />
          )}

          {activePage === 'logs' && (
            <LogsPage
              logs={snapshot.logs}
              busy={busy === 'clear-logs'}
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
                navigator.clipboard
                  .writeText(snapshot.logs.join('\n'))
                  .then(() => showNotice('日志已复制'))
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

      {confirmRequest && (
        <div className="modal-backdrop" role="presentation">
          <div className="confirm-dialog" role="dialog" aria-modal="true">
            <div className="confirm-icon">
              <AlertCircle size={22} />
            </div>
            <div>
              <h2>{confirmRequest.title}</h2>
              <p>{confirmRequest.message}</p>
            </div>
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
                type="button"
                onClick={() => {
                  const action = confirmRequest.action
                  setConfirmRequest(null)
                  execute('confirm-action', action)
                }}
              >
                {confirmRequest.confirmLabel}
              </button>
            </div>
          </div>
        </div>
      )}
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
  onLogout: () => void
  onSave: (room: string, enabled: boolean) => Promise<void>
  onConnect: (room: string) => Promise<void>
  onDisconnect: () => Promise<void>
}) {
  const [room, setRoom] = useState(live.room)
  const [enabled, setEnabled] = useState(live.enabled)
  const liveEvents = live.events ?? []
  const activeConnection = ['connecting', 'authenticated', 'reconnecting'].includes(
    live.connectionState,
  )

  const submit = (event: FormEvent) => {
    event.preventDefault()
    void onSave(room, enabled)
  }

  return (
    <div className="page-stack">
      <section className="page-intro">
        <div>
          <p className="section-kicker">接入边界</p>
          <h2>直播连接</h2>
          <p>账号会话由底座安全持有，插件只接收归一化后的直播事件。</p>
        </div>
        <div className={`feature-status ${auth.phase === 'success' ? 'ok' : 'warn'}`}>
          {auth.phase === 'success' ? <ShieldCheck size={18} /> : <ShieldAlert size={18} />}
          <div>
            <strong>{auth.phase === 'success' ? 'B站账号已连接' : '等待 B站账号登录'}</strong>
            <span>Cookie 仅保存在底座，并通过 Windows DPAPI 加密</span>
          </div>
        </div>
      </section>

      <section className="auth-panel">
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
              <span><strong>3</strong> 登录成功后可保存直播间</span>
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
              二维码凭证不进入前端状态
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
              <strong>登录已验证</strong>
              <span>会话已由底座接管</span>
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

      <form className="work-panel live-form" onSubmit={submit}>
        <div className="panel-heading">
          <div>
            <h3>连接参数</h3>
            <p>保存后重启应用仍会保留，不会触发真实连接。</p>
          </div>
          <span className="panel-tag">B站</span>
        </div>
        <div className="form-grid">
          <label className="field">
            <span>直播间号</span>
            <input
              inputMode="numeric"
              placeholder="例如 123456"
              disabled={auth.phase !== 'success'}
              value={room}
              onChange={(event) => setRoom(event.target.value)}
            />
            <small>
              {auth.phase === 'success'
                ? '保存后用于后续真实直播连接。'
                : '扫码登录后才能配置直播间。'}
            </small>
          </label>
          <label className="switch-row">
            <span>
              <strong>设为默认直播间</strong>
              <small>保存后保留；真实连接仍需单独点击。</small>
            </span>
            <input
              checked={enabled}
              disabled={auth.phase !== 'success'}
              onChange={(event) => setEnabled(event.target.checked)}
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

      <section className="work-panel connection-panel">
        <div className="panel-heading">
          <div>
            <h3>真实直播连接</h3>
            <p>连接成功后只向已启动且订阅对应事件的插件分发归一化事件。</p>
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
            <small>{live.realRoom > 0 ? '短号已解析' : '连接后显示真实房号'}</small>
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
                    : 'Cookie、认证 key 与弹幕服务 token 不进入前端或插件。'}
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
            <p>仅展示归一化后的类型、发送者和业务字段。</p>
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
          <strong>开发模拟</strong>
          <span>可用</span>
        </div>
      </section>
    </div>
  )
}

function PluginsPage({
  plugins,
  pluginsDir,
  selected,
  busy,
  onSelect,
  onEnter,
  onToggle,
  onStart,
  onStop,
  onRefresh,
  onImportZip,
  onImportFolder,
  onStartAll,
  onStopAll,
}: {
  plugins: main.PluginView[]
  pluginsDir: string
  selected: string
  busy: string
  onSelect: (name: string) => void
  onEnter: (name: string) => void
  onToggle: (name: string, enabled: boolean) => void
  onStart: (name: string) => void
  onStop: (name: string) => void
  onRefresh: () => void
  onImportZip: () => void
  onImportFolder: () => void
  onStartAll: () => void
  onStopAll: () => void
}) {
  const current = plugins.find((item) => item.name === selected) ?? null
  const runningCount = plugins.filter((item) => item.running).length
  const enabledCount = plugins.filter((item) => item.enabled).length

  return (
    <div className="page-stack">
      <section className="page-intro compact">
        <div>
          <p className="section-kicker">生命周期</p>
          <h2>插件管理</h2>
          <p>底座只负责发现、启停和事件互联。插件启动后才能进入其状态、配置和文件页。</p>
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

      <section className="work-panel plugins-panel">
        <div className="table-toolbar">
          <div className="toolbar-title">
            <h3>插件列表</h3>
            <span>{pluginsDir}</span>
          </div>
          <div className="toolbar-actions">
            <button
              className="icon-text-button"
              disabled={Boolean(busy)}
              onClick={onRefresh}
              type="button"
            >
              <RefreshCw className={busy === 'refresh-plugins' ? 'spin' : ''} size={16} />
              刷新
            </button>
            <button
              className="icon-text-button"
              disabled={Boolean(busy)}
              onClick={onImportZip}
              type="button"
            >
              <FileArchive size={16} />
              导入 ZIP
            </button>
            <button
              className="icon-text-button"
              disabled={Boolean(busy)}
              onClick={onImportFolder}
              type="button"
            >
              <FolderInput size={16} />
              导入文件夹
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
                      aria-label={`启用 ${item.name}`}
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
                        <strong>{item.name}</strong>
                        <span>{item.running ? '进程已连接' : '独立运行进程'}</span>
                      </div>
                    </div>
                  </td>
                  <td className="mono-cell">{item.version}</td>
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
                      <span className="muted-text">可进入插件详情页</span>
                    ) : item.enabled ? (
                      <span className="muted-text">等待启动</span>
                    ) : (
                      <span className="muted-text">勾选后启用</span>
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

        <div className="plugin-actions">
          <div className="selection-note">
            {current ? (
              <>
                <strong>{current.name}</strong>
                <span>
                  {current.running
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
            <button
              className="button secondary"
              disabled={!current?.enabled || current.running || Boolean(busy)}
              onClick={() => current && onStart(current.name)}
              type="button"
            >
              <Play size={16} />
              启动
            </button>
            <button
              className="button secondary"
              disabled={!current?.running || Boolean(busy)}
              onClick={() => current && onStop(current.name)}
              type="button"
            >
              <Square size={15} />
              停止
            </button>
            <span className="action-divider" />
            <button
              className="button subtle"
              disabled={Boolean(busy)}
              onClick={onStartAll}
              type="button"
            >
              启动全部
            </button>
            <button
              className="button subtle"
              disabled={runningCount === 0 || Boolean(busy)}
              onClick={onStopAll}
              type="button"
            >
              停止全部
            </button>
            <button
              className="button primary"
              disabled={!current?.running || Boolean(busy)}
              onClick={() => current && onEnter(current.name)}
              type="button"
            >
              <ChevronRight size={16} />
              进入插件
            </button>
          </div>
        </div>
      </section>
    </div>
  )
}

function PluginDetailPage({
  detail,
  tab,
  busy,
  configDraft,
  scanOptions,
  onBack,
  onTab,
  onConfigChange,
  onScan,
  onSaveConfig,
  onSaveFile,
  onAction,
}: {
  detail: main.PluginDetail
  tab: PluginTab
  busy: string
  configDraft: Record<string, any>
  scanOptions: Record<string, string[]>
  onBack: () => void
  onTab: (tab: PluginTab) => void
  onConfigChange: (key: string, value: any) => void
  onScan: (key: string) => void
  onSaveConfig: () => void
  onSaveFile: (path: string, content: string) => void
  onAction: (action: plugin.Action) => void
}) {
  const [activeFile, setActiveFile] = useState(detail.files[0]?.path ?? '')
  const [fileDrafts, setFileDrafts] = useState<Record<string, string>>(() =>
    Object.fromEntries(detail.files.map((file) => [file.path, file.content])),
  )
  const fields = configFields(detail.plugin.configSchema)
  const selectedFile = detail.files.find((file) => file.path === activeFile) ?? detail.files[0]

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
              <h2>{detail.plugin.name}</h2>
              <span className="version-badge">v{detail.plugin.version}</span>
              <StatusBadge plugin={detail.plugin} />
            </div>
            <p>插件运行中。业务配置与声明文件只在此详情页内操作。</p>
          </div>
        </div>
      </section>

      <div className="detail-tabs" role="tablist">
        <button
          className={tab === 'overview' ? 'active' : ''}
          onClick={() => onTab('overview')}
          role="tab"
          type="button"
        >
          <LayoutDashboard size={16} />
          概览
        </button>
        <button
          className={tab === 'config' ? 'active' : ''}
          onClick={() => onTab('config')}
          role="tab"
          type="button"
        >
          <SlidersHorizontal size={16} />
          配置
        </button>
        {detail.files.length > 0 && (
          <button
            className={tab === 'files' ? 'active' : ''}
            onClick={() => onTab('files')}
            role="tab"
            type="button"
          >
            <Files size={16} />
            文件
          </button>
        )}
      </div>

      {tab === 'overview' && (
        <div className="detail-view">
          <section className="work-panel">
            <div className="panel-heading">
              <div>
                <h3>运行状态</h3>
                <p>状态字段和操作按钮由插件清单声明。</p>
              </div>
              <span className="live-indicator">
                <span className="status-dot online" />
                实时更新
              </span>
            </div>
            <div className="status-grid">
              {detail.plugin.statusFields.map((field) => (
                <div className="status-item" key={field.key}>
                  <span>{field.label}</span>
                  <strong>{formatStatus(detail.plugin.state[field.key], field)}</strong>
                </div>
              ))}
              {detail.plugin.statusFields.length === 0 && (
                <div className="empty-inline">插件清单未声明状态字段</div>
              )}
            </div>
          </section>

          <section className="work-panel">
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
                  disabled={Boolean(busy)}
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
                <div className="empty-inline">插件清单未声明可执行操作</div>
              )}
            </div>
          </section>
        </div>
      )}

      {tab === 'config' && (
        <section className="work-panel config-panel">
          <div className="panel-heading">
            <div>
              <h3>插件配置</h3>
              <p>表单按插件清单的 configSchema 动态生成。</p>
            </div>
            <span className="panel-tag">运行时保存</span>
          </div>
          {detail.configError && (
            <div className="inline-alert">
              <AlertCircle size={16} />
              <span>{detail.configError}</span>
            </div>
          )}
          <div className="config-form">
            {fields.map(({ key, property }) => (
              <ConfigField
                key={key}
                fieldKey={key}
                options={scanOptions[key] || []}
                property={property}
                value={configDraft[key]}
                onChange={(value) => onConfigChange(key, value)}
                onScan={() => onScan(key)}
                scanning={busy === `scan:${key}`}
              />
            ))}
            {fields.length === 0 && (
              <div className="empty-state compact">
                <SlidersHorizontal size={22} />
                <strong>没有可配置项</strong>
                <span>插件清单未声明 configSchema。</span>
              </div>
            )}
          </div>
          <div className="panel-footer">
            <div className="inline-status">
              <Settings2 size={15} />
              <span>保存后自动调用插件声明的热重载命令</span>
            </div>
            <button
              className="button primary"
              disabled={busy === 'save-config' || fields.length === 0}
              onClick={onSaveConfig}
              type="button"
            >
              {busy === 'save-config' ? (
                <RefreshCw className="spin" size={16} />
              ) : (
                <Save size={16} />
              )}
              保存配置
            </button>
          </div>
        </section>
      )}

      {tab === 'files' && (
        <section className="file-layout">
          <aside className="file-list">
            <div className="file-list-title">
              <Files size={16} />
              <span>声明文件</span>
            </div>
            {detail.files.map((file) => (
              <button
                className={file.path === selectedFile?.path ? 'active' : ''}
                key={file.path}
                onClick={() => setActiveFile(file.path)}
                type="button"
              >
                <span>{file.label}</span>
                <small>{file.path}</small>
              </button>
            ))}
          </aside>
          {selectedFile && (
            <section className="work-panel file-editor-panel">
              <div className="panel-heading">
                <div>
                  <h3>{selectedFile.label}</h3>
                  <p>{selectedFile.description || '只允许编辑插件清单声明的文件。'}</p>
                </div>
                <span className="mono-badge">{selectedFile.path}</span>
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
                <div className="inline-status">
                  <TerminalSquare size={15} />
                  <span>{selectedFile.reloadCommand || '保存后可能需要重启插件'}</span>
                </div>
                <button
                  className="button primary"
                  disabled={Boolean(selectedFile.error) || busy === `save-file:${selectedFile.path}`}
                  onClick={() =>
                    onSaveFile(
                      selectedFile.path,
                      fileDrafts[selectedFile.path] ?? selectedFile.content,
                    )
                  }
                  type="button"
                >
                  {busy === `save-file:${selectedFile.path}` ? (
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
  scanning,
  onChange,
  onScan,
}: {
  fieldKey: string
  property: Record<string, any>
  value: any
  options: string[]
  scanning: boolean
  onChange: (value: any) => void
  onScan: () => void
}) {
  const title = property.title || humanize(fieldKey)
  const type = String(property.type || 'string').toLowerCase()
  const enumValues = Array.isArray(property.enum) ? property.enum.map(String) : []
  const scanCommand = property['x-optionsCommand']

  return (
    <div className="config-field">
      <div className="config-label">
        <label htmlFor={`config-${fieldKey}`}>{title}</label>
        <span className="field-key">{fieldKey}</span>
      </div>
      {type === 'boolean' ? (
        <label className="switch-row compact">
          <span>{value ? '已启用' : '已关闭'}</span>
          <input
            checked={Boolean(value)}
            id={`config-${fieldKey}`}
            onChange={(event) => onChange(event.target.checked)}
            type="checkbox"
          />
          <span className="switch-track" />
        </label>
      ) : enumValues.length > 0 ? (
        <select
          id={`config-${fieldKey}`}
          value={String(value ?? '')}
          onChange={(event) => onChange(event.target.value)}
        >
          {enumValues.map((item) => (
            <option key={item} value={item}>
              {item}
            </option>
          ))}
        </select>
      ) : type === 'integer' || type === 'number' ? (
        <input
          id={`config-${fieldKey}`}
          max={property.maximum}
          min={property.minimum}
          step={type === 'integer' ? 1 : 0.1}
          type="number"
          value={Number(value ?? 0)}
          onChange={(event) =>
            onChange(
              type === 'integer'
                ? Number.parseInt(event.target.value, 10)
                : Number(event.target.value),
            )
          }
        />
      ) : scanCommand ? (
        <div className="scan-control">
          <input
            id={`config-${fieldKey}`}
            value={String(value ?? '')}
            onChange={(event) => onChange(event.target.value)}
          />
          <button
            className="button secondary"
            disabled={scanning}
            onClick={onScan}
            type="button"
          >
            {scanning ? <RefreshCw className="spin" size={15} /> : <ScanLine size={15} />}
            扫描
          </button>
        </div>
      ) : (
        <input
          id={`config-${fieldKey}`}
          maxLength={property.maxLength}
          minLength={property.minLength}
          type="text"
          value={String(value ?? '')}
          onChange={(event) => onChange(event.target.value)}
        />
      )}
      {options.length > 0 && (
        <select
          aria-label={`${title}扫描结果`}
          className="scan-result"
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
  onSend: (kind: string, text: string) => Promise<void>
}) {
  const [kind, setKind] = useState('gift')
  const [text, setText] = useState('送了小花')
  const candidates = plugins.filter((item) => item.running && item.subscribe.includes(kind))

  const chooseKind = (next: (typeof eventKinds)[number]) => {
    setKind(next.id)
    setText(next.defaultText)
  }

  return (
    <div className="page-stack">
      <section className="page-intro compact">
        <div>
          <p className="section-kicker">开发模式</p>
          <h2>事件模拟器</h2>
          <p>向已启动且订阅对应事件的插件发送测试事件，不连接真实直播间。</p>
        </div>
        <div className="sim-target-summary">
          <strong>{candidates.length}</strong>
          <span>个插件可接收当前事件</span>
        </div>
      </section>

      <section className="work-panel simulator-panel">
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
        <label className="field event-text-field">
          <span>事件内容</span>
          <textarea
            rows={4}
            value={text}
            onChange={(event) => setText(event.target.value)}
          />
          <small>礼物事件默认单价 1 元；上舰和醒目留言使用开发用示例数据。</small>
        </label>
        <div className="target-list">
          <span className="target-list-label">接收插件</span>
          {candidates.length > 0 ? (
            candidates.map((item) => (
              <span className="target-chip" key={item.name}>
                <CircleDot size={13} />
                {item.name}
              </span>
            ))
          ) : (
            <span className="muted-text">没有运行中的插件订阅该事件</span>
          )}
        </div>
        <div className="panel-footer">
          <div className="inline-status">
            <ScanLine size={15} />
            <span>事件会以 JSON Lines 发送到插件标准输入。</span>
          </div>
          <button
            className="button primary"
            disabled={busy}
            onClick={() => void onSend(kind, text)}
            type="button"
          >
            {busy ? <RefreshCw className="spin" size={16} /> : <Send size={16} />}
            发送模拟事件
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
  logs: string[]
  busy: boolean
  onClear: () => void
  onCopy: () => void
}) {
  const [query, setQuery] = useState('')
  const logRef = useRef<HTMLDivElement>(null)
  const filtered = query
    ? logs.filter((line) => line.toLowerCase().includes(query.toLowerCase()))
    : logs

  useEffect(() => {
    if (logRef.current && !query) {
      logRef.current.scrollTop = logRef.current.scrollHeight
    }
  }, [logs.length, query])

  return (
    <div className="page-stack logs-stack">
      <section className="page-intro compact">
        <div>
          <p className="section-kicker">诊断</p>
          <h2>运行日志</h2>
          <p>保留底座生命周期、插件输出和配置保存记录，最多 500 行。</p>
        </div>
        <div className="metric-single">
          <strong>{logs.length}</strong>
          <span>当前行数</span>
        </div>
      </section>

      <section className="work-panel logs-panel">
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
            <button className="icon-text-button" onClick={onCopy} type="button">
              <Clipboard size={16} />
              复制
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
        <div className="log-console" ref={logRef}>
          {filtered.length > 0 ? (
            filtered.map((line, index) => (
              <div className="log-line" key={`${index}-${line}`}>
                <span className="log-index">{String(index + 1).padStart(3, '0')}</span>
                <span>{line}</span>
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
      return '连接中'
    case 'authenticated':
      return '已认证'
    case 'reconnecting':
      return '重连中'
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
      return '正在连接直播间'
    case 'authenticated':
      return connection.realRoom > 0
        ? `直播连接已认证 · 房间 ${connection.realRoom}`
        : '直播连接已认证'
    case 'reconnecting':
      return '直播连接中断，正在重连'
    case 'error':
      return connection.lastErrorCode
        ? `${connection.statusDetail || '直播连接失败'}（${connection.lastErrorCode}）`
        : connection.statusDetail || '直播连接失败'
    case 'disconnected':
      return '直播连接已断开'
    default:
      return '直播连接尚未开始'
  }
}

function formatError(error: unknown): string {
  if (error instanceof Error) return error.message
  if (typeof error === 'string') return error
  if (error && typeof error === 'object' && 'message' in error) {
    return String((error as { message: unknown }).message)
  }
  return String(error)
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
      return '归一化事件'
  }
}

function formatStatus(value: unknown, field: plugin.StatusField): string {
  if (value === undefined || value === null || value === '') return '—'
  const text = String(value)
  return field.values?.[text] || text
}

function humanize(value: string): string {
  return value
    .replace(/[_-]+/g, ' ')
    .replace(/([a-z])([A-Z])/g, '$1 $2')
    .replace(/\b\w/g, (character) => character.toUpperCase())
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
