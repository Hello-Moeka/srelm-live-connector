import { useCallback, useEffect, useMemo, useRef, useState } from 'react'
import {
  Bomb,
  Check,
  Copy,
  ExternalLink,
  Globe,
  HelpCircle,
  Layers,
  Link2,
  Monitor,
  Palette,
  Play,
  Plus,
  RefreshCw,
  RotateCcw,
  Settings2,
  Shuffle,
  SkipForward,
  Square,
  Trash2,
  UserPlus,
  Users,
  Volume2,
  VolumeX,
  Wifi,
  WifiOff,
  X,
} from 'lucide-react'
import {
  DEFAULT_CLOUD_WS_URL,
  buildCloudObsUrl,
  buildInviteUrl,
  copyToClipboard,
  dispatchAction,
  extractQueryParam,
  openUrlInNewTab,
  publicWebBaseFromServerUrl,
} from '../api/client'
import { THEME_PRESETS, getThemePreset } from '../themes'
import {
  MODE_META_LIST,
  PHASE_LABELS,
  type CustomColors,
  type DiagonalDirection,
  type GameMode,
  type OverlayLayout,
  type RuntimeInfo,
  type Settings,
  type StateSnapshot,
  type ThemeID,
  type UIStyle,
} from '../types'
import { Avatar } from '../components/Avatar'
import { BombBoard } from '../components/BombBoard'
import {
  OnboardingTour,
  hasCompletedOnboarding,
  markOnboardingCompleted,
} from '../components/OnboardingGuide'
import { Toggle } from '../components/Toggle'

interface ControlViewProps {
  state: StateSnapshot
  info: RuntimeInfo | null
  onState: (snap: StateSnapshot) => void
  onLeaveCloud?: () => void
  onToast: (msg: string, tone?: 'info' | 'error' | 'ok') => void
}

type SideTab = 'players' | 'rules' | 'theme' | 'multi' | 'obs'

const COLOR_SLOTS: Array<{ key: keyof CustomColors; label: string }> = [
  { key: 'accent', label: '主高亮色' },
  { key: 'danger', label: '炸弹警示' },
  { key: 'boardBg', label: '面板底色' },
  { key: 'cellBg', label: '存活键帽' },
  { key: 'cellText', label: '数字文字' },
  { key: 'eliminatedBg', label: '凹陷已消' },
  { key: 'border', label: '边框分隔' },
  { key: 'textPrimary', label: '主标题字' },
  { key: 'textSecondary', label: '辅助说明' },
]

const TAB_ITEMS: Array<{ id: SideTab; label: string; icon: typeof Users }> = [
  { id: 'players', label: '玩家', icon: Users },
  { id: 'rules', label: '玩法', icon: Settings2 },
  { id: 'theme', label: '主题', icon: Palette },
  { id: 'multi', label: '联机', icon: Globe },
  { id: 'obs', label: 'OBS', icon: Monitor },
]

export function ControlView({ state, info, onState, onLeaveCloud, onToast }: ControlViewProps) {
  const [drawerOpen, setDrawerOpen] = useState(false)
  const [tab, setTab] = useState<SideTab>('players')
  const [tourOpen, setTourOpen] = useState(() => {
    const q = extractQueryParam('tour')
    if (q === '1') return true
    if (q === '0') return false
    return !hasCompletedOnboarding()
  })
  const [manualName, setManualName] = useState('')
  const [busy, setBusy] = useState(false)
  const [copiedKey, setCopiedKey] = useState('')

  const [serverUrl, setServerUrl] = useState(state.multiplayer.serverUrl || DEFAULT_CLOUD_WS_URL)
  const [roomSecret, setRoomSecret] = useState('')
  const [joinCode, setJoinCode] = useState('')
  const [streamerName, setStreamerName] = useState(state.settings.hostName || '主播')
  const [allowAudDanmu, setAllowAudDanmu] = useState(true)
  const [sharedControl, setSharedControl] = useState(false)
  const [obsLayoutParam, setObsLayoutParam] = useState<OverlayLayout>(state.settings.overlayLayout)
  const [settingsSync, setSettingsSync] = useState<'idle' | 'saving' | 'saved' | 'error'>('idle')
  const [localSettings, setLocalSettings] = useState<Settings>(state.settings)
  const settingsTimerRef = useRef<number | null>(null)
  const pendingSettingsRef = useRef<Settings | null>(null)
  const settingsDirtyFromServerRef = useRef(false)

  useEffect(() => {
    if (!settingsDirtyFromServerRef.current && !pendingSettingsRef.current) {
      setLocalSettings(state.settings)
    }
  }, [state.settings])

  useEffect(() => {
    if (state.multiplayer.serverUrl) {
      setServerUrl(state.multiplayer.serverUrl)
    }
  }, [state.multiplayer.serverUrl])

  useEffect(() => {
    setObsLayoutParam(state.settings.overlayLayout)
  }, [state.settings.overlayLayout])

  const isCloudMode = info?.mode === 'cloud'
  const currentPlayer = state.players[state.currentTurnIndex] ?? null
  const activeModeMeta = MODE_META_LIST.find((m) => m.id === state.settings.mode) ?? MODE_META_LIST[0]

  const isMultiplayer = state.multiplayer.active
  const canManage = !isMultiplayer || state.multiplayer.isRoomHost || state.multiplayer.sharedControl
  const canPickBoard =
    state.phase === 'playing' &&
    (!isMultiplayer ||
      state.multiplayer.isRoomHost ||
      Boolean(currentPlayer && currentPlayer.id === state.multiplayer.selfId))

  const webBase = useMemo(() => {
    if (isCloudMode && info?.publicWebBase) return info.publicWebBase
    return publicWebBaseFromServerUrl(state.multiplayer.serverUrl || serverUrl || DEFAULT_CLOUD_WS_URL)
  }, [isCloudMode, info?.publicWebBase, state.multiplayer.serverUrl, serverUrl])

  const inviteUrl = useMemo(() => {
    return state.multiplayer.active && state.multiplayer.roomCode
      ? buildInviteUrl(webBase, state.multiplayer.roomCode)
      : ''
  }, [state.multiplayer.active, state.multiplayer.roomCode, webBase])

  const activeUIStyle: UIStyle = state.settings.uiStyle || 'glass'

  const cloudObsUrl = useMemo(() => {
    return state.multiplayer.active && state.multiplayer.roomCode
      ? buildCloudObsUrl(webBase, state.multiplayer.roomCode, obsLayoutParam, activeUIStyle)
      : ''
  }, [state.multiplayer.active, state.multiplayer.roomCode, webBase, obsLayoutParam, activeUIStyle])

  const localObsUrl = useMemo(() => {
    const base = info?.obsUrl || `${window.location.origin}/overlay`
    try {
      const u = new URL(base)
      u.searchParams.set('layout', obsLayoutParam)
      u.searchParams.set('style', activeUIStyle)
      return u.toString()
    } catch {
      return base
    }
  }, [info?.obsUrl, obsLayoutParam, activeUIStyle])

  const activeObsUrl = isCloudMode ? cloudObsUrl : localObsUrl
  const controlUrl = info?.controlUrl || `${window.location.origin}/control`

  const totalCells = Math.max(1, state.cells.length)
  const tensionRatio = Math.max(0.05, Math.min(1, state.remainingCells / totalCells))
  const tensionTone = state.onlyBombsLeft || tensionRatio <= 0.22 ? 'is-critical' : tensionRatio <= 0.5 ? 'is-warm' : 'is-calm'

  const openTab = (next: SideTab) => {
    if (drawerOpen && tab === next) {
      setDrawerOpen(false)
    } else {
      setTab(next)
      setDrawerOpen(true)
    }
  }

  const run = async (actionType: string, payload: unknown = {}, okTip?: string) => {
    setBusy(true)
    try {
      const res = await dispatchAction(actionType, payload)
      if (res.state) onState(res.state)
      if (!res.ok) {
        onToast(res.error || '操作失败', 'error')
      } else if (okTip) {
        onToast(okTip, 'ok')
      }
      if (actionType === 'mp_leave' && isCloudMode && onLeaveCloud) {
        onLeaveCloud()
      }
    } catch (e) {
      onToast(e instanceof Error ? e.message : '请求失败', 'error')
    } finally {
      setBusy(false)
    }
  }

  const commitSettingsNow = useCallback(async (next: Settings, keepalive = false) => {
    if (settingsTimerRef.current !== null) {
      window.clearTimeout(settingsTimerRef.current)
      settingsTimerRef.current = null
    }
    pendingSettingsRef.current = null
    setSettingsSync('saving')
    try {
      const res = await dispatchAction('update_settings', next, { keepalive })
      if (res.state) onState(res.state)
      if (!res.ok) {
        pendingSettingsRef.current = next
        setSettingsSync('error')
        onToast(res.error || '保存设置失败', 'error')
      } else {
        settingsDirtyFromServerRef.current = false
        setSettingsSync('saved')
      }
    } catch (e) {
      pendingSettingsRef.current = next
      setSettingsSync('error')
      onToast(e instanceof Error ? e.message : '保存设置失败', 'error')
    }
  }, [onState, onToast])

  useEffect(() => {
    const flushOnHide = () => {
      if (pendingSettingsRef.current) {
        void commitSettingsNow(pendingSettingsRef.current, true)
      }
    }
    const onVisibility = () => {
      if (document.visibilityState === 'hidden') flushOnHide()
    }
    window.addEventListener('beforeunload', flushOnHide)
    document.addEventListener('visibilitychange', onVisibility)
    return () => {
      window.removeEventListener('beforeunload', flushOnHide)
      document.removeEventListener('visibilitychange', onVisibility)
      if (settingsTimerRef.current !== null) {
        window.clearTimeout(settingsTimerRef.current)
        settingsTimerRef.current = null
      }
      if (pendingSettingsRef.current) {
        void commitSettingsNow(pendingSettingsRef.current, true)
      }
    }
  }, [commitSettingsNow])

  const updateSettings = (patch: Partial<Settings>, debounced = false) => {
    const base = pendingSettingsRef.current ?? localSettings
    const next: Settings = { ...base, ...patch }
    setLocalSettings(next)
    pendingSettingsRef.current = next
    settingsDirtyFromServerRef.current = true
    setSettingsSync('saving')
    if (debounced) {
      if (settingsTimerRef.current !== null) {
        window.clearTimeout(settingsTimerRef.current)
      }
      settingsTimerRef.current = window.setTimeout(() => {
        settingsTimerRef.current = null
        if (pendingSettingsRef.current) {
          void commitSettingsNow(pendingSettingsRef.current)
        }
      }, 300)
    } else {
      void commitSettingsNow(next)
    }
  }

  const updateCustomColor = (key: keyof CustomColors, value: string | number) => {
    const base = pendingSettingsRef.current ?? localSettings
    const baseColors = base.customThemeEnabled
      ? base.customColors
      : getThemePreset(base.themeId).colors
    updateSettings(
      {
        customThemeEnabled: true,
        customColors: { ...baseColors, [key]: value },
      },
      true,
    )
  }

  const handleSelectPresetTheme = (themeId: ThemeID) => {
    const preset = getThemePreset(themeId)
    updateSettings({
      themeId,
      customThemeEnabled: false,
      customColors: { ...preset.colors },
    })
  }

  const handleCopy = async (text: string, key: string, label: string) => {
    if (!text) {
      onToast(`暂无可复制的${label}`, 'error')
      return
    }
    const ok = await copyToClipboard(text)
    if (ok) {
      setCopiedKey(key)
      onToast(`已复制${label}`, 'ok')
      setTimeout(() => setCopiedKey((prev) => (prev === key ? '' : prev)), 1800)
    } else {
      onToast(`复制${label}失败`, 'error')
    }
  }

  const handleAddManual = () => {
    const trimmed = manualName.trim()
    if (!trimmed) return
    void run('add_player', { name: trimmed }, `已添加 ${trimmed}`)
    setManualName('')
  }

  const applySizePreset = (maxCount: number) => {
    updateSettings({ maxNumber: state.settings.minNumber + maxCount - 1 })
  }

  return (
    <div className="console-stage">
      <div className={`console-cluster ${drawerOpen ? 'has-drawer' : ''}`}>
        {/* Centered Compact Vertical Main Console */}
        <section className={`console-card ui-${activeUIStyle}`}>
          <header className="console-header">
            <div className="brand-row">
              <span className="brand-tile">
                <Bomb size={17} strokeWidth={2.3} />
              </span>
              <div className="brand-copy">
                <div className="brand-title-line">
                  <h1>数字炸弹</h1>
                  <span className={`pill phase-${state.phase}`}>{PHASE_LABELS[state.phase]}</span>
                </div>
                <div className="brand-sub-line">
                  <span className="mini-tag">{activeModeMeta.name}</span>
                  {state.settings.shuffleNumbers && <span className="mini-tag">乱序</span>}
                  {state.multiplayer.active && (
                    <span className={`mini-tag ${state.multiplayer.connected ? 'is-online' : 'is-wait'}`}>
                      {state.multiplayer.connected ? <Wifi size={10} /> : <WifiOff size={10} />}
                      {state.multiplayer.connected ? state.multiplayer.roomCode : '重连中'}
                    </span>
                  )}
                  {isCloudMode && <span className="mini-tag">云端</span>}
                </div>
              </div>
            </div>

            <div className="header-tools">
              <button
                type="button"
                className="style-pill-btn"
                data-tour="style-toggle"
                disabled={!canManage}
                title="切换界面风格（桌游毛玻璃 / 悬浮极简）"
                onClick={() =>
                  updateSettings({ uiStyle: activeUIStyle === 'glass' ? 'minimal' : 'glass' })
                }
              >
                <Layers size={12} />
                <span>{activeUIStyle === 'glass' ? '桌游' : '极简'}</span>
              </button>
              <button
                type="button"
                className="round-icon-btn"
                title="新手向导"
                onClick={() => {
                  setDrawerOpen(false)
                  setTourOpen(true)
                }}
              >
                <HelpCircle size={15} />
              </button>
              <button
                type="button"
                className="round-icon-btn"
                title={state.settings.soundEnabled ? '静音' : '开启音效'}
                onClick={() => updateSettings({ soundEnabled: !state.settings.soundEnabled })}
              >
                {state.settings.soundEnabled ? <Volume2 size={15} /> : <VolumeX size={15} />}
              </button>
              {inviteUrl && (
                <button
                  type="button"
                  className="round-icon-btn is-accent"
                  title="复制房间邀请链接"
                  onClick={() => void handleCopy(inviteUrl, 'hdr-invite', '房间邀请链接')}
                >
                  {copiedKey === 'hdr-invite' ? <Check size={15} /> : <Link2 size={15} />}
                </button>
              )}
              {activeObsUrl && (
                <button
                  type="button"
                  className="round-icon-btn"
                  title="复制 OBS 浏览器源地址"
                  onClick={() => void handleCopy(activeObsUrl, 'hdr-obs', 'OBS 浏览器源地址')}
                >
                  {copiedKey === 'hdr-obs' ? <Check size={15} /> : <Copy size={15} />}
                </button>
              )}
            </div>
          </header>

          {/* Spotlight Turn Strip + Tension Bar */}
          <div className="spotlight-box" data-tour="spotlight">
            <div className="spotlight-main">
              {currentPlayer ? (
                <div className="spotlight-player">
                  <Avatar name={currentPlayer.name} face={currentPlayer.face} role={currentPlayer.role} size={34} />
                  <div className="spotlight-meta">
                    <div className="spotlight-name-line">
                      <strong>{currentPlayer.name}</strong>
                      <span className={`role-chip role-${currentPlayer.role}`}>
                        {currentPlayer.role === 'host'
                          ? '主播'
                          : currentPlayer.role === 'streamer'
                            ? '联机主播'
                            : '观众'}
                      </span>
                    </div>
                    <span className="spotlight-hint">
                      {state.phase === 'playing'
                        ? currentPlayer.role === 'viewer'
                          ? '发数字弹幕自动点选（房主可代点）'
                          : '点击下方数字键帽出手'
                        : state.phase === 'signup'
                          ? `发「${state.settings.joinKeywords.slice(0, 3).join('/')}」报名`
                          : state.phase === 'exploded'
                            ? '本轮已结束，可点再来一局'
                            : '点击开局或先开启观众报名'}
                    </span>
                  </div>
                </div>
              ) : (
                <div className="spotlight-empty">暂无玩家，请开启报名或手动添加</div>
              )}

              <div className="spotlight-stats">
                <div className="kpi-pill">
                  <span>范围</span>
                  <strong className="num-font">
                    {state.currentRangeMin}–{state.currentRangeMax}
                  </strong>
                </div>
                <div className="kpi-pill is-danger">
                  <span>炸弹</span>
                  <strong className="num-font">
                    {state.remainingBombs}/{state.bombCount}
                  </strong>
                </div>
              </div>
            </div>

            <div className="tension-wrap">
              <div className={`tension-track ${tensionTone}`}>
                <div className="tension-fill" style={{ width: `${Math.round(tensionRatio * 100)}%` }} />
              </div>
              <span className="tension-label num-font">余 {state.remainingCells} 格</span>
            </div>
          </div>

          {/* Square Tactile 3D Board */}
          <div className="console-board-slot" data-tour="board">
            <BombBoard
              state={state}
              interactive={Boolean(canPickBoard)}
              onPick={(num) => void run('guess', { number: num })}
            />
          </div>

          {/* Live Event Pill + Primary Action Dock */}
          <div className="console-dock" data-tour="dock">
            <div className="feed-chip" title={state.lastEffect?.message || ''}>
              <span className="feed-dot" />
              <span>{state.lastEffect?.message || '等待开局或弹幕互动…'}</span>
            </div>
            <div className="dock-actions">
              {state.phase === 'signup' ? (
                <button
                  type="button"
                  className="btn warning"
                  disabled={!canManage || busy}
                  onClick={() => void run('stop_signup', {}, '已停止报名')}
                >
                  <Square size={14} />
                  停止报名
                </button>
              ) : (
                <button
                  type="button"
                  className="btn secondary"
                  disabled={!canManage || busy || state.phase === 'playing'}
                  onClick={() => void run('start_signup', {}, '已开启报名')}
                >
                  <UserPlus size={14} />
                  报名
                </button>
              )}

              <button
                type="button"
                className="btn primary btn-grow"
                disabled={!canManage || busy || state.players.length === 0}
                onClick={() => void run('start_game', {}, '新一局已开始！')}
              >
                <Play size={14} />
                {state.phase === 'exploded' ? '再来一局' : '开始游戏'}
              </button>

              {state.phase === 'playing' && (
                <button
                  type="button"
                  className="btn secondary btn-icon-pad"
                  title="跳过当前回合"
                  disabled={!canManage || busy}
                  onClick={() => void run('skip_turn')}
                >
                  <SkipForward size={14} />
                </button>
              )}

              <button
                type="button"
                className="btn ghost btn-icon-pad"
                title="重置棋盘"
                disabled={!canManage || busy}
                onClick={() => void run('reset_game', { clearViewers: false }, '棋盘已重置')}
              >
                <RotateCcw size={14} />
              </button>
            </div>
          </div>

          {/* Bottom Compact Tab Dock */}
          <nav className="console-nav" aria-label="功能抽屉" data-tour="nav">
            {TAB_ITEMS.map(({ id, label, icon: Icon }) => {
              const active = drawerOpen && tab === id
              return (
                <button
                  key={id}
                  type="button"
                  className={`nav-pill ${active ? 'active' : ''}`}
                  onClick={() => openTab(id)}
                >
                  <Icon size={14} />
                  <span>{label}</span>
                  {id === 'players' && state.players.length > 0 && (
                    <em className="nav-count num-font">{state.players.length}</em>
                  )}
                </button>
              )
            })}
          </nav>
        </section>

        {/* Collapsible Side Drawer (sits neatly beside the vertical card) */}
        {drawerOpen && (
          <aside className="drawer-card">
            <header className="drawer-header">
              <div className="drawer-title">
                {TAB_ITEMS.find((t) => t.id === tab)?.label}
              </div>
              <div style={{ display: 'flex', alignItems: 'center', gap: 8 }}>
                {(tab === 'rules' || tab === 'theme') && (
                  settingsSync === 'error' ? (
                    <button
                      type="button"
                      className="mini-btn is-danger"
                      onClick={() => {
                        if (pendingSettingsRef.current) void commitSettingsNow(pendingSettingsRef.current)
                      }}
                    >
                      保存失败 · 重试
                    </button>
                  ) : (
                    <span style={{ fontSize: 11, opacity: 0.78 }}>
                      {settingsSync === 'saving' ? '保存中…' : '已自动保存'}
                    </span>
                  )
                )}
                <button
                  type="button"
                  className="round-icon-btn"
                  title="收起面板"
                  onClick={() => setDrawerOpen(false)}
                >
                  <X size={15} />
                </button>
              </div>
            </header>

            <div className="drawer-body">
              {tab === 'players' && (
                <div className="panel-stack">
                  <div className="panel-box">
                    <div className="box-title">
                      <span>参与名单 ({state.players.length}/{state.settings.maxPlayers})</span>
                      <div className="box-actions">
                        <button
                          type="button"
                          className="mini-btn"
                          disabled={!canManage || state.players.length < 2}
                          onClick={() => void run('shuffle_players', {}, '已随机洗牌')}
                        >
                          <Shuffle size={11} />
                          洗牌
                        </button>
                        <button
                          type="button"
                          className="mini-btn is-danger"
                          disabled={!canManage}
                          onClick={() => void run('clear_viewers', {}, '已清空观众')}
                        >
                          清空
                        </button>
                      </div>
                    </div>
                    <div className="player-list">
                      {state.players.map((p, idx) => {
                        const active = state.phase === 'playing' && idx === state.currentTurnIndex
                        return (
                          <div
                            key={p.id}
                            className={`player-row ${active ? 'is-turn' : ''} ${p.eliminated ? 'is-out' : ''}`}
                          >
                            <span className="player-idx num-font">{idx + 1}</span>
                            <Avatar name={p.name} face={p.face} role={p.role} size={26} />
                            <div className="player-meta">
                              <strong>{p.name}</strong>
                              <small>
                                {p.role === 'host' ? '主播' : p.role === 'streamer' ? '联机主播' : '观众'}
                                {p.boomCount > 0 ? ` · 踩雷${p.boomCount}` : ''}
                              </small>
                            </div>
                            {active && <span className="turn-dot">回合</span>}
                            {canManage && p.role === 'viewer' && (
                              <button
                                type="button"
                                className="icon-x"
                                onClick={() => void run('remove_player', { id: p.id })}
                                title="移除"
                              >
                                <Trash2 size={13} />
                              </button>
                            )}
                          </div>
                        )
                      })}
                      {state.players.length === 0 && <div className="empty-hint">暂无玩家，开启报名或手动添加</div>}
                    </div>
                  </div>

                  <div className="panel-box">
                    <div className="box-title">手动添加玩家</div>
                    <div className="inline-input">
                      <input
                        value={manualName}
                        onChange={(e) => setManualName(e.target.value)}
                        onKeyDown={(e) => e.key === 'Enter' && handleAddManual()}
                        placeholder="输入昵称回车添加…"
                        disabled={!canManage}
                      />
                      <button
                        type="button"
                        className="btn secondary compact-btn"
                        disabled={!canManage || !manualName.trim()}
                        onClick={handleAddManual}
                      >
                        <Plus size={14} />
                        添加
                      </button>
                    </div>
                  </div>

                  {state.history && state.history.length > 0 && (
                    <div className="panel-box">
                      <div className="box-title">本局记录</div>
                      <div className="history-list">
                        {[...state.history].reverse().slice(0, 12).map((h) => (
                          <div key={h.seq} className={`history-row kind-${h.kind}`}>
                            <span className="hist-num num-font">{h.number}</span>
                            <span className="hist-text">{h.message}</span>
                          </div>
                        ))}
                      </div>
                    </div>
                  )}
                </div>
              )}

              {tab === 'rules' && (
                <div className="panel-stack">
                  <div className="panel-box">
                    <div className="box-title">消除模式（7 种）</div>
                    <div className="mode-grid">
                      {MODE_META_LIST.map((m) => (
                        <button
                          key={m.id}
                          type="button"
                          disabled={!canManage}
                          className={`mode-card ${state.settings.mode === m.id ? 'active' : ''}`}
                          onClick={() => updateSettings({ mode: m.id as GameMode })}
                        >
                          <strong>{m.name}</strong>
                          <span>{m.desc}</span>
                        </button>
                      ))}
                    </div>
                  </div>

                  {state.settings.mode === 'diagonal' && (
                    <div className="panel-box">
                      <div className="box-title">斜切方向</div>
                      <div className="seg-row">
                        {([
                          ['slash', '正斜 /'],
                          ['backslash', '反斜 \\'],
                          ['alternate', '交替'],
                        ] as Array<[DiagonalDirection, string]>).map(([val, label]) => (
                          <button
                            key={val}
                            type="button"
                            disabled={!canManage}
                            className={`seg-btn ${state.settings.diagonalDirection === val ? 'active' : ''}`}
                            onClick={() => updateSettings({ diagonalDirection: val })}
                          >
                            {label}
                          </button>
                        ))}
                      </div>
                    </div>
                  )}

                  <div className="panel-box">
                    <div className="box-title">棋盘规模与雷数</div>
                    <div className="seg-row">
                      {[25, 36, 64, 100, 144].map((cnt) => {
                        const curCnt = state.settings.maxNumber - state.settings.minNumber + 1
                        return (
                          <button
                            key={cnt}
                            type="button"
                            disabled={!canManage}
                            className={`seg-btn num-font ${curCnt === cnt ? 'active' : ''}`}
                            onClick={() => applySizePreset(cnt)}
                          >
                            {cnt}
                          </button>
                        )
                      })}
                    </div>
                    <div className="field-row">
                      <label>
                        起始数字
                        <input
                          type="number"
                          min={1}
                          max={900}
                          value={localSettings.minNumber}
                          disabled={!canManage}
                          onChange={(e) => updateSettings({ minNumber: Number(e.target.value) || 1 }, true)}
                        />
                      </label>
                      <label>
                        结束数字
                        <input
                          type="number"
                          min={9}
                          max={999}
                          value={localSettings.maxNumber}
                          disabled={!canManage}
                          onChange={(e) => updateSettings({ maxNumber: Number(e.target.value) || 100 }, true)}
                        />
                      </label>
                    </div>
                    <div className="field-row">
                      <label>
                        炸弹数 (1–5)
                        <input
                          type="number"
                          min={1}
                          max={5}
                          value={localSettings.bombCount}
                          disabled={!canManage}
                          onChange={(e) => updateSettings({ bombCount: Number(e.target.value) || 1 }, true)}
                        />
                      </label>
                      <label>
                        人数上限
                        <input
                          type="number"
                          min={2}
                          max={30}
                          value={localSettings.maxPlayers}
                          disabled={!canManage}
                          onChange={(e) => updateSettings({ maxPlayers: Number(e.target.value) || 12 }, true)}
                        />
                      </label>
                    </div>
                  </div>

                  <div className="panel-box">
                    <div className="box-title">玩法开关与音效</div>
                    <div className="toggle-stack">
                      <Toggle
                        label="乱序数字排布"
                        hint="可叠加任意消除模式"
                        checked={state.settings.shuffleNumbers}
                        disabled={!canManage}
                        onChange={(v) => updateSettings({ shuffleNumbers: v })}
                      />
                      <Toggle
                        label="多雷踩中后继续"
                        hint="保留剩余未引爆炸弹"
                        checked={state.settings.continueAfterBoom}
                        disabled={!canManage}
                        onChange={(v) => updateSettings({ continueAfterBoom: v })}
                      />
                      {!isMultiplayer && (
                        <Toggle
                          label="主播亲自参与"
                          hint="加入回合轮流猜数"
                          checked={state.settings.hostParticipates}
                          onChange={(v) => updateSettings({ hostParticipates: v })}
                        />
                      )}
                    </div>
                    <div className="field-row" style={{ marginTop: 10 }}>
                      <label>
                        主播昵称
                        <input
                          type="text"
                          maxLength={24}
                          value={localSettings.hostName}
                          disabled={isMultiplayer}
                          onChange={(e) => updateSettings({ hostName: e.target.value }, true)}
                        />
                      </label>
                      <label>
                        音量 {Math.round(localSettings.soundVolume * 100)}%
                        <input
                          type="range"
                          className="ui-slider"
                          min={0}
                          max={1}
                          step={0.05}
                          value={localSettings.soundVolume}
                          onChange={(e) => updateSettings({ soundVolume: Number(e.target.value) }, true)}
                        />
                      </label>
                    </div>
                  </div>
                </div>
              )}

              {tab === 'theme' && (
                <div className="panel-stack">
                  <div className="panel-box">
                    <div className="box-title">界面风格（控制台与 OBS 同步）</div>
                    <div className="style-switch-row">
                      <button
                        type="button"
                        disabled={!canManage}
                        className={`style-mini-card ${activeUIStyle === 'glass' ? 'active' : ''}`}
                        onClick={() => updateSettings({ uiStyle: 'glass' })}
                      >
                        <div className="style-preview-box is-glass" aria-hidden="true">
                          <span />
                          <span />
                          <span />
                          <span />
                        </div>
                        <strong>精致桌游毛玻璃</strong>
                        <small>C · 3D 键帽瓷感卡片</small>
                      </button>
                      <button
                        type="button"
                        disabled={!canManage}
                        className={`style-mini-card ${activeUIStyle === 'minimal' ? 'active' : ''}`}
                        onClick={() => updateSettings({ uiStyle: 'minimal' })}
                      >
                        <div className="style-preview-box is-minimal" aria-hidden="true">
                          <span />
                          <span className="is-gone" />
                          <span />
                          <span className="is-gone" />
                        </div>
                        <strong>悬浮极简视窗</strong>
                        <small>B · 去底框低遮挡</small>
                      </button>
                    </div>
                  </div>

                  <div className="panel-box">
                    <div className="box-title">预设主题（实时同步 OBS）</div>
                    <div className="theme-grid">
                      {THEME_PRESETS.map((t) => {
                        const active = state.settings.themeId === t.id && !state.settings.customThemeEnabled
                        return (
                          <button
                            key={t.id}
                            type="button"
                            className={`theme-card ${active ? 'active' : ''}`}
                            onClick={() => handleSelectPresetTheme(t.id)}
                          >
                            <div
                              className="theme-mini-board"
                              style={{ background: t.trayBg, borderColor: t.colors.border }}
                            >
                              <span style={{ background: t.colors.cellBg, boxShadow: `0 2px 0 ${t.cellLip}` }} />
                              <span style={{ background: t.colors.eliminatedBg, opacity: 0.6 }} />
                              <span style={{ background: t.colors.accent }} />
                              <span style={{ background: t.colors.danger }} />
                            </div>
                            <strong>{t.name}</strong>
                            <small>{t.desc}</small>
                          </button>
                        )
                      })}
                    </div>
                  </div>

                  <div className="panel-box">
                    <div className="box-title">
                      <span>自定义配色</span>
                      <button
                        type="button"
                        className="mini-btn"
                        onClick={() => handleSelectPresetTheme(state.settings.themeId)}
                      >
                        <RefreshCw size={11} />
                        恢复预设
                      </button>
                    </div>
                    <Toggle
                      label="启用自定义颜色覆盖"
                      checked={state.settings.customThemeEnabled}
                      onChange={(v) => {
                        const preset = getThemePreset(state.settings.themeId)
                        updateSettings({
                          customThemeEnabled: v,
                          customColors: v ? state.settings.customColors : { ...preset.colors },
                        })
                      }}
                    />
                    <div className="color-slot-grid">
                      {COLOR_SLOTS.map(({ key, label }) => {
                        const curVal = String(
                          (state.settings.customThemeEnabled
                            ? state.settings.customColors[key]
                            : getThemePreset(state.settings.themeId).colors[key]) || '#0d9488',
                        )
                        return (
                          <label key={key} className="color-slot">
                            <span>{label}</span>
                            <div className="color-inputs">
                              <input
                                type="color"
                                value={/^#[0-9a-fA-F]{6}$/.test(curVal) ? curVal : '#0d9488'}
                                onChange={(e) => updateCustomColor(key, e.target.value)}
                              />
                              <input
                                type="text"
                                maxLength={7}
                                value={curVal}
                                onChange={(e) => {
                                  const v = e.target.value.trim()
                                  if (/^#[0-9a-fA-F]{6}$/.test(v)) {
                                    updateCustomColor(key, v)
                                  }
                                }}
                              />
                            </div>
                          </label>
                        )
                      })}
                    </div>
                    <label className="slider-row">
                      <span>
                        底板不透明度 <strong className="num-font">{localSettings.customColors.boardBgOpacity}%</strong>
                      </span>
                      <input
                        type="range"
                        className="ui-slider"
                        min={0}
                        max={100}
                        value={localSettings.customColors.boardBgOpacity}
                        onChange={(e) => updateCustomColor('boardBgOpacity', Number(e.target.value))}
                      />
                    </label>
                  </div>
                </div>
              )}

              {tab === 'multi' && (
                <div className="panel-stack">
                  {!state.multiplayer.active ? (
                    <>
                      <div className="panel-box">
                        <div className="box-title">创建多主播联机房间</div>
                        <label className="field-block">
                          联机服务 WebSocket 地址
                          <input
                            type="text"
                            placeholder={DEFAULT_CLOUD_WS_URL}
                            value={serverUrl}
                            onChange={(e) => setServerUrl(e.target.value)}
                          />
                        </label>
                        <div className="field-row">
                          <label>
                            我的主播昵称
                            <input
                              type="text"
                              maxLength={24}
                              value={streamerName}
                              onChange={(e) => setStreamerName(e.target.value)}
                            />
                          </label>
                          <label>
                            房间密钥（可选）
                            <input
                              type="password"
                              placeholder="未设可留空"
                              value={roomSecret}
                              onChange={(e) => setRoomSecret(e.target.value)}
                            />
                          </label>
                        </div>
                        <div className="toggle-stack" style={{ marginTop: 8 }}>
                          <Toggle
                            label="允许其他主播观众弹幕加入"
                            checked={allowAudDanmu}
                            onChange={setAllowAudDanmu}
                          />
                          <Toggle
                            label="共享控场（全员可开局/切玩法）"
                            checked={sharedControl}
                            onChange={setSharedControl}
                          />
                        </div>
                        <button
                          type="button"
                          className="btn primary full-btn"
                          style={{ marginTop: 10 }}
                          disabled={busy || !serverUrl.trim()}
                          onClick={() =>
                            void run(
                              'mp_create',
                              {
                                serverUrl,
                                streamerName,
                                secret: roomSecret,
                                allowAudienceDanmu: allowAudDanmu,
                                sharedControl,
                              },
                              '已创建联机房间，可复制链接分享！',
                            )
                          }
                        >
                          <Globe size={14} />
                          创建联机房间
                        </button>
                      </div>

                      <div className="panel-box">
                        <div className="box-title">输入房间码加入</div>
                        <div className="inline-input">
                          <input
                            type="text"
                            maxLength={8}
                            placeholder="6 位房间码"
                            value={joinCode}
                            onChange={(e) => setJoinCode(e.target.value.toUpperCase())}
                          />
                          <button
                            type="button"
                            className="btn secondary compact-btn"
                            disabled={busy || !serverUrl.trim() || !joinCode.trim()}
                            onClick={() =>
                              void run(
                                'mp_join',
                                {
                                  serverUrl,
                                  roomCode: joinCode,
                                  streamerName,
                                  secret: roomSecret,
                                },
                                '已加入联机房间',
                              )
                            }
                          >
                            加入
                          </button>
                        </div>
                      </div>
                    </>
                  ) : (
                    <div className="panel-box">
                      <div className="box-title">
                        <span>已连接房间</span>
                        <span className="pill is-online-pill">
                          {state.multiplayer.isRoomHost ? '房主' : '成员'}
                        </span>
                      </div>
                      <div className="room-code-card">
                        <div>
                          <span>房间码</span>
                          <strong className="num-font">{state.multiplayer.roomCode}</strong>
                        </div>
                        <button
                          type="button"
                          className="btn secondary compact-btn"
                          onClick={() => void handleCopy(state.multiplayer.roomCode || '', 'room-code', '房间码')}
                        >
                          <Copy size={13} />
                          复制
                        </button>
                      </div>

                      {inviteUrl && (
                        <div className="url-card">
                          <div className="url-label">邀请链接（发给主播浏览器直连）</div>
                          <code title={inviteUrl}>{inviteUrl}</code>
                          <div className="url-actions">
                            <button
                              type="button"
                              className="btn primary compact-btn"
                              onClick={() => void handleCopy(inviteUrl, 'invite-url', '房间邀请链接')}
                            >
                              <Link2 size={13} />
                              复制链接
                            </button>
                            <button
                              type="button"
                              className="btn secondary compact-btn"
                              onClick={() => openUrlInNewTab(inviteUrl)}
                            >
                              <ExternalLink size={13} />
                              打开
                            </button>
                          </div>
                        </div>
                      )}

                      {state.multiplayer.error && <div className="inline-err">{state.multiplayer.error}</div>}

                      <div className="box-title" style={{ marginTop: 12 }}>
                        在线主播 ({state.multiplayer.members?.length ?? 0})
                      </div>
                      <div className="player-list">
                        {(state.multiplayer.members ?? []).map((m) => (
                          <div key={m.id} className="player-row">
                            <Avatar name={m.name} role={m.isHost ? 'host' : 'streamer'} size={24} />
                            <div className="player-meta">
                              <strong>
                                {m.name}
                                {m.id === state.multiplayer.selfId ? '（我）' : ''}
                              </strong>
                              <small>{m.isHost ? '房主' : '联机主播'}</small>
                            </div>
                          </div>
                        ))}
                      </div>

                      {state.multiplayer.isRoomHost && (
                        <div className="toggle-stack" style={{ marginTop: 10 }}>
                          <Toggle
                            label="允许客机观众弹幕"
                            checked={state.multiplayer.allowAudienceDanmu}
                            onChange={(v) => void run('mp_update_options', { allowAudienceDanmu: v })}
                          />
                          <Toggle
                            label="共享控场权限"
                            checked={state.multiplayer.sharedControl}
                            onChange={(v) => void run('mp_update_options', { sharedControl: v })}
                          />
                        </div>
                      )}

                      <button
                        type="button"
                        className="btn danger full-btn"
                        style={{ marginTop: 12 }}
                        onClick={() => void run('mp_leave', {}, isCloudMode ? '已退出房间' : '已回到单机模式')}
                      >
                        {isCloudMode ? '退出房间返回大厅' : '退出联机回到单机'}
                      </button>
                    </div>
                  )}
                </div>
              )}

              {tab === 'obs' && (
                <div className="panel-stack">
                  <div className="panel-box">
                    <div className="box-title">OBS 界面风格</div>
                    <div className="seg-row" style={{ marginBottom: 10 }}>
                      {([
                        ['glass', '桌游毛玻璃 (C)'],
                        ['minimal', '悬浮极简 (B)'],
                      ] as Array<[UIStyle, string]>).map(([val, label]) => (
                        <button
                          key={val}
                          type="button"
                          disabled={!canManage}
                          className={`seg-btn ${activeUIStyle === val ? 'active' : ''}`}
                          onClick={() => updateSettings({ uiStyle: val })}
                        >
                          {label}
                        </button>
                      ))}
                    </div>

                    <div className="box-title">OBS 小卡片布局</div>
                    <div className="seg-row">
                      {([
                        ['portrait', '竖版 3:4'],
                        ['landscape', '小横 4:3'],
                        ['compact', '挂件 16:9'],
                      ] as Array<[OverlayLayout, string]>).map(([val, label]) => (
                        <button
                          key={val}
                          type="button"
                          className={`seg-btn ${obsLayoutParam === val ? 'active' : ''}`}
                          onClick={() => {
                            setObsLayoutParam(val)
                            updateSettings({ overlayLayout: val })
                          }}
                        >
                          {label}
                        </button>
                      ))}
                    </div>

                    <p className="hint-note" style={{ marginBottom: 8 }}>
                      <strong>推荐宽高：</strong>竖版 <strong>380×560</strong> · 小横 <strong>480×360</strong> · 挂件 <strong>540×310</strong>。<br />
                      • <strong>OBS Studio</strong>：来源点 <strong>+</strong> → 选「浏览器」→ 粘贴网址并填好上面宽高。<br />
                      • <strong>哔哩哔哩直播姬</strong>：素材点 <strong>+</strong> → 选「浏览器源」→ 粘贴网址 → <strong>务必点开「高级设置」填写上面宽高</strong>（不要只靠鼠标硬拉边框，否则会模糊或变形）。
                    </p>

                    {!isCloudMode && (
                      <div className="url-card">
                        <div className="url-label">本地 OBS 浏览器源（透明背景）</div>
                        <code title={localObsUrl}>{localObsUrl}</code>
                        <div className="url-actions">
                          <button
                            type="button"
                            className="btn primary compact-btn"
                            onClick={() => void handleCopy(localObsUrl, 'obs-url', 'OBS 浏览器源地址')}
                          >
                            <Copy size={13} />
                            复制地址
                          </button>
                          <button
                            type="button"
                            className="btn secondary compact-btn"
                            onClick={() => openUrlInNewTab(localObsUrl)}
                          >
                            <ExternalLink size={13} />
                            预览
                          </button>
                        </div>
                      </div>
                    )}

                    {cloudObsUrl && (
                      <div className="url-card">
                        <div className="url-label">云端房间 OBS 地址（任意主播可用）</div>
                        <code title={cloudObsUrl}>{cloudObsUrl}</code>
                        <div className="url-actions">
                          <button
                            type="button"
                            className="btn primary compact-btn"
                            onClick={() => void handleCopy(cloudObsUrl, 'cloud-obs', '云端 OBS 地址')}
                          >
                            <Copy size={13} />
                            复制地址
                          </button>
                          <button
                            type="button"
                            className="btn secondary compact-btn"
                            onClick={() => openUrlInNewTab(cloudObsUrl)}
                          >
                            <ExternalLink size={13} />
                            预览
                          </button>
                        </div>
                      </div>
                    )}

                    {!isCloudMode && (
                      <div className="url-card">
                        <div className="url-label">本地网页控制台地址</div>
                        <code title={controlUrl}>{controlUrl}</code>
                        <div className="url-actions">
                          <button
                            type="button"
                            className="btn secondary compact-btn"
                            onClick={() => void handleCopy(controlUrl, 'ctrl-url', '网页控制台地址')}
                          >
                            <Copy size={13} />
                            复制
                          </button>
                          <button
                            type="button"
                            className="btn secondary compact-btn"
                            onClick={() => openUrlInNewTab(controlUrl)}
                          >
                            <ExternalLink size={13} />
                            打开
                          </button>
                        </div>
                      </div>
                    )}
                  </div>
                </div>
              )}
            </div>
          </aside>
        )}
      </div>

      <OnboardingTour
        open={tourOpen}
        onClose={() => {
          setTourOpen(false)
          markOnboardingCompleted()
        }}
      />
    </div>
  )
}
