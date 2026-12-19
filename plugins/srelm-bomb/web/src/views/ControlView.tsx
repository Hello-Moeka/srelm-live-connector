import { useEffect, useMemo, useState } from 'react'
import {
  Bomb,
  Check,
  Copy,
  ExternalLink,
  Globe,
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
} from 'lucide-react'
import {
  DEFAULT_CLOUD_WS_URL,
  buildCloudObsUrl,
  buildInviteUrl,
  copyToClipboard,
  dispatchAction,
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
} from '../types'
import { Avatar } from '../components/Avatar'
import { BombBoard } from '../components/BombBoard'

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
  { key: 'danger', label: '炸弹警示色' },
  { key: 'boardBg', label: '棋盘底板色' },
  { key: 'cellBg', label: '存活格底色' },
  { key: 'cellText', label: '数字文字色' },
  { key: 'eliminatedBg', label: '已消除格色' },
  { key: 'border', label: '边框分隔色' },
  { key: 'textPrimary', label: '主文字色' },
  { key: 'textSecondary', label: '次文字色' },
]

export function ControlView({ state, info, onState, onLeaveCloud, onToast }: ControlViewProps) {
  const [tab, setTab] = useState<SideTab>('players')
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

  const cloudObsUrl = useMemo(() => {
    return state.multiplayer.active && state.multiplayer.roomCode
      ? buildCloudObsUrl(webBase, state.multiplayer.roomCode, obsLayoutParam)
      : ''
  }, [state.multiplayer.active, state.multiplayer.roomCode, webBase, obsLayoutParam])

  const localObsUrl = useMemo(() => {
    const base = info?.obsUrl || `${window.location.origin}/overlay`
    try {
      const u = new URL(base)
      u.searchParams.set('layout', obsLayoutParam)
      return u.toString()
    } catch {
      return base
    }
  }, [info?.obsUrl, obsLayoutParam])

  const activeObsUrl = isCloudMode ? cloudObsUrl : localObsUrl
  const controlUrl = info?.controlUrl || `${window.location.origin}/control`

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

  const updateSettings = (patch: Partial<Settings>) => {
    const next: Settings = { ...state.settings, ...patch }
    void run('update_settings', next)
  }

  const updateCustomColor = (key: keyof CustomColors, value: string | number) => {
    const baseColors = state.settings.customThemeEnabled
      ? state.settings.customColors
      : getThemePreset(state.settings.themeId).colors
    updateSettings({
      customThemeEnabled: true,
      customColors: { ...baseColors, [key]: value },
    })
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
    <div className="control-shell">
      <header className="control-header">
        <div className="brand-group">
          <div className="brand-badge">
            <Bomb size={18} />
          </div>
          <div>
            <h1>数字炸弹</h1>
            <div className="header-badges">
              <span className={`pill phase-${state.phase}`}>{PHASE_LABELS[state.phase]}</span>
              <span className="pill">{activeModeMeta.name}</span>
              {state.settings.shuffleNumbers && <span className="pill">乱序</span>}
              {state.multiplayer.active && (
                <span className={`pill ${state.multiplayer.connected ? 'mp-on' : 'mp-wait'}`}>
                  {state.multiplayer.connected ? <Wifi size={12} /> : <WifiOff size={12} />}
                  {state.multiplayer.connected ? `房间 ${state.multiplayer.roomCode}` : '联机重连中'}
                </span>
              )}
              {isCloudMode && <span className="pill">在线网页版</span>}
            </div>
          </div>
        </div>

        <div className="header-actions">
          <button
            type="button"
            className="icon-btn"
            title={state.settings.soundEnabled ? '静音' : '开启音效'}
            onClick={() => updateSettings({ soundEnabled: !state.settings.soundEnabled })}
          >
            {state.settings.soundEnabled ? <Volume2 size={16} /> : <VolumeX size={16} />}
          </button>
          {inviteUrl && (
            <button
              type="button"
              className="btn primary compact-btn"
              onClick={() => void handleCopy(inviteUrl, 'hdr-invite', '房间邀请链接')}
            >
              {copiedKey === 'hdr-invite' ? <Check size={14} /> : <Link2 size={14} />}
              复制邀请链接
            </button>
          )}
          {activeObsUrl && (
            <button
              type="button"
              className="btn secondary compact-btn"
              onClick={() => void handleCopy(activeObsUrl, 'hdr-obs', 'OBS 浏览器源地址')}
            >
              {copiedKey === 'hdr-obs' ? <Check size={14} /> : <Copy size={14} />}
              复制 OBS 地址
            </button>
          )}
        </div>
      </header>

      <main className="control-body">
        <section className="board-stage">
          <div className="turn-strip">
            <div className="turn-left">
              {currentPlayer ? (
                <>
                  <Avatar name={currentPlayer.name} face={currentPlayer.face} role={currentPlayer.role} size={34} />
                  <div>
                    <div className="turn-title">
                      {state.phase === 'playing' ? '当前回合' : '首位出战'}：
                      <strong>{currentPlayer.name}</strong>
                      <span className={`role-tag role-${currentPlayer.role}`}>
                        {currentPlayer.role === 'host'
                          ? '主播'
                          : currentPlayer.role === 'streamer'
                            ? '联机主播'
                            : '观众'}
                      </span>
                    </div>
                    <div className="turn-sub">
                      {state.phase === 'playing'
                        ? currentPlayer.role === 'viewer'
                          ? '观众发送数字弹幕自动点选（房主也可直接点击代选）'
                          : '请直接在下方棋盘用鼠标点击数字'
                        : state.phase === 'signup'
                          ? `报名进行中：观众发送「${state.settings.joinKeywords.join(' / ')}」即可加入`
                          : state.phase === 'exploded'
                            ? '本局已结束，可点击「再来一局」继续'
                            : '准备就绪，可开启报名或直接开局'}
                    </div>
                  </div>
                </>
              ) : (
                <div className="turn-title">暂无参与者，请开启报名或添加玩家</div>
              )}
            </div>

            <div className="turn-stats">
              <div className="stat-chip">
                <span>范围</span>
                <strong>{state.currentRangeMin}~{state.currentRangeMax}</strong>
              </div>
              <div className="stat-chip">
                <span>剩余</span>
                <strong>{state.remainingCells} 格</strong>
              </div>
              <div className="stat-chip">
                <span>炸弹</span>
                <strong>{state.remainingBombs}/{state.bombCount}</strong>
              </div>
            </div>
          </div>

          <div className="board-frame">
            <BombBoard
              state={state}
              interactive={Boolean(canPickBoard)}
              onPick={(num) => void run('guess', { number: num })}
            />
          </div>

          <div className="stage-footer">
            <div className="feed-line" title={state.lastEffect?.message || ''}>
              {state.lastEffect?.message || '等待操作或观众弹幕…'}
            </div>
            <div className="quick-controls">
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
                  开始报名
                </button>
              )}
              <button
                type="button"
                className="btn primary"
                disabled={!canManage || busy || state.players.length === 0}
                onClick={() => void run('start_game', {}, '新一局已开始！')}
              >
                <Play size={14} />
                {state.phase === 'exploded' ? '再来一局' : '开始游戏'}
              </button>
              {state.phase === 'playing' && (
                <button
                  type="button"
                  className="btn secondary"
                  disabled={!canManage || busy}
                  onClick={() => void run('skip_turn')}
                >
                  <SkipForward size={14} />
                  跳过
                </button>
              )}
              <button
                type="button"
                className="btn ghost"
                disabled={!canManage || busy}
                onClick={() => void run('reset_game', { clearViewers: false }, '棋盘已重置')}
              >
                <RotateCcw size={14} />
                重置
              </button>
            </div>
          </div>
        </section>

        <aside className="side-panel">
          <nav className="side-tabs">
            <button type="button" className={tab === 'players' ? 'active' : ''} onClick={() => setTab('players')}>
              <Users size={15} />
              玩家
            </button>
            <button type="button" className={tab === 'rules' ? 'active' : ''} onClick={() => setTab('rules')}>
              <Settings2 size={15} />
              玩法
            </button>
            <button type="button" className={tab === 'theme' ? 'active' : ''} onClick={() => setTab('theme')}>
              <Palette size={15} />
              主题
            </button>
            <button type="button" className={tab === 'multi' ? 'active' : ''} onClick={() => setTab('multi')}>
              <Globe size={15} />
              联机
            </button>
            <button type="button" className={tab === 'obs' ? 'active' : ''} onClick={() => setTab('obs')}>
              <Monitor size={15} />
              OBS
            </button>
          </nav>

          <div className="side-content">
            {tab === 'players' && (
              <div className="panel-stack">
                <div className="panel-box">
                  <div className="box-title">
                    <span>参与名单（{state.players.length}/{state.settings.maxPlayers}）</span>
                    <div className="box-actions">
                      <button
                        type="button"
                        className="mini-btn"
                        disabled={!canManage || state.players.length < 2}
                        onClick={() => void run('shuffle_players', {}, '已随机打乱顺序')}
                      >
                        <Shuffle size={12} />
                        洗牌
                      </button>
                      <button
                        type="button"
                        className="mini-btn danger"
                        disabled={!canManage}
                        onClick={() => void run('clear_viewers', {}, '已清空观众名单')}
                      >
                        清空观众
                      </button>
                    </div>
                  </div>
                  <div className="player-list">
                    {state.players.map((p, idx) => {
                      const active = state.phase === 'playing' && idx === state.currentTurnIndex
                      return (
                        <div key={p.id} className={`player-row ${active ? 'is-turn' : ''} ${p.eliminated ? 'is-out' : ''}`}>
                          <span className="player-idx">{idx + 1}</span>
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
                    {state.players.length === 0 && <div className="empty-hint">暂无玩家</div>}
                  </div>
                </div>

                <div className="panel-box">
                  <div className="box-title">手动添加玩家</div>
                  <div className="inline-input">
                    <input
                      value={manualName}
                      onChange={(e) => setManualName(e.target.value)}
                      onKeyDown={(e) => e.key === 'Enter' && handleAddManual()}
                      placeholder="输入观众昵称…"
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
                          <span className="hist-num">{h.number}</span>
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
                  <div className="box-title">消除模式（全部 7 种）</div>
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
                    <div className="box-title">斜向消除方向</div>
                    <div className="seg-row">
                      {([
                        ['slash', '正斜线 /'],
                        ['backslash', '反斜线 \\'],
                        ['alternate', '轮流交替'],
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
                  <div className="box-title">数字范围与棋盘大小</div>
                  <div className="seg-row">
                    {[25, 36, 64, 100, 144].map((cnt) => {
                      const curCnt = state.settings.maxNumber - state.settings.minNumber + 1
                      return (
                        <button
                          key={cnt}
                          type="button"
                          disabled={!canManage}
                          className={`seg-btn ${curCnt === cnt ? 'active' : ''}`}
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
                        value={state.settings.minNumber}
                        disabled={!canManage}
                        onChange={(e) => updateSettings({ minNumber: Number(e.target.value) || 1 })}
                      />
                    </label>
                    <label>
                      结束数字
                      <input
                        type="number"
                        min={9}
                        max={999}
                        value={state.settings.maxNumber}
                        disabled={!canManage}
                        onChange={(e) => updateSettings({ maxNumber: Number(e.target.value) || 100 })}
                      />
                    </label>
                  </div>
                  <div className="field-row">
                    <label>
                      炸弹数量（1~5）
                      <input
                        type="number"
                        min={1}
                        max={5}
                        value={state.settings.bombCount}
                        disabled={!canManage}
                        onChange={(e) => updateSettings({ bombCount: Number(e.target.value) || 1 })}
                      />
                    </label>
                    <label>
                      上限人数
                      <input
                        type="number"
                        min={2}
                        max={30}
                        value={state.settings.maxPlayers}
                        disabled={!canManage}
                        onChange={(e) => updateSettings({ maxPlayers: Number(e.target.value) || 12 })}
                      />
                    </label>
                  </div>
                </div>

                <div className="panel-box">
                  <div className="box-title">进阶开关</div>
                  <label className="switch-row">
                    <span>乱序数字排布（可叠加任意模式）</span>
                    <input
                      type="checkbox"
                      checked={state.settings.shuffleNumbers}
                      disabled={!canManage}
                      onChange={(e) => updateSettings({ shuffleNumbers: e.target.checked })}
                    />
                  </label>
                  <label className="switch-row">
                    <span>多雷模式踩中一颗后继续</span>
                    <input
                      type="checkbox"
                      checked={state.settings.continueAfterBoom}
                      disabled={!canManage}
                      onChange={(e) => updateSettings({ continueAfterBoom: e.target.checked })}
                    />
                  </label>
                  {!isMultiplayer && (
                    <label className="switch-row">
                      <span>主播自己参与轮流猜数</span>
                      <input
                        type="checkbox"
                        checked={state.settings.hostParticipates}
                        onChange={(e) => updateSettings({ hostParticipates: e.target.checked })}
                      />
                    </label>
                  )}
                  <div className="field-row">
                    <label>
                      主播昵称
                      <input
                        type="text"
                        maxLength={24}
                        value={state.settings.hostName}
                        disabled={isMultiplayer}
                        onChange={(e) => updateSettings({ hostName: e.target.value })}
                      />
                    </label>
                    <label>
                      声音音量
                      <input
                        type="range"
                        min={0}
                        max={1}
                        step={0.05}
                        value={state.settings.soundVolume}
                        onChange={(e) => updateSettings({ soundVolume: Number(e.target.value) })}
                      />
                    </label>
                  </div>
                </div>
              </div>
            )}

            {tab === 'theme' && (
              <div className="panel-stack">
                <div className="panel-box">
                  <div className="box-title">预设主题（多端与 OBS 实时同步）</div>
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
                          <div className="theme-swatches">
                            {t.preview.map((col, idx) => (
                              <span key={idx} style={{ background: col }} />
                            ))}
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
                    <span>自定义主题颜色</span>
                    <button
                      type="button"
                      className="mini-btn"
                      onClick={() => handleSelectPresetTheme(state.settings.themeId)}
                    >
                      <RefreshCw size={12} />
                      恢复当前预设
                    </button>
                  </div>
                  <label className="switch-row">
                    <span>启用自定义配色覆盖</span>
                    <input
                      type="checkbox"
                      checked={state.settings.customThemeEnabled}
                      onChange={(e) => {
                        const preset = getThemePreset(state.settings.themeId)
                        updateSettings({
                          customThemeEnabled: e.target.checked,
                          customColors: state.settings.customThemeEnabled
                            ? state.settings.customColors
                            : { ...preset.colors },
                        })
                      }}
                    />
                  </label>
                  <div className="color-slot-grid">
                    {COLOR_SLOTS.map(({ key, label }) => {
                      const curVal = String(
                        (state.settings.customThemeEnabled
                          ? state.settings.customColors[key]
                          : getThemePreset(state.settings.themeId).colors[key]) || '#000000',
                      )
                      return (
                        <label key={key} className="color-slot">
                          <span>{label}</span>
                          <div className="color-inputs">
                            <input
                              type="color"
                              value={/^#[0-9a-fA-F]{6}$/.test(curVal) ? curVal : '#38bdf8'}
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
                      棋盘底板不透明度：<strong>{state.settings.customColors.boardBgOpacity}%</strong>
                    </span>
                    <input
                      type="range"
                      min={0}
                      max={100}
                      value={state.settings.customColors.boardBgOpacity}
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
                      <div className="box-title">联机房间服务器设置</div>
                      <label className="field-block">
                        服务器 WebSocket 地址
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
                            placeholder="服务端未设可留空"
                            value={roomSecret}
                            onChange={(e) => setRoomSecret(e.target.value)}
                          />
                        </label>
                      </div>
                      <label className="switch-row">
                        <span>允许其他主播直播间观众弹幕加入</span>
                        <input
                          type="checkbox"
                          checked={allowAudDanmu}
                          onChange={(e) => setAllowAudDanmu(e.target.checked)}
                        />
                      </label>
                      <label className="switch-row">
                        <span>共享控场（全员主播均可开局/切玩法）</span>
                        <input
                          type="checkbox"
                          checked={sharedControl}
                          onChange={(e) => setSharedControl(e.target.checked)}
                        />
                      </label>
                      <button
                        type="button"
                        className="btn primary full-btn"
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
                        创建多主播联机房间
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
                          加入房间
                        </button>
                      </div>
                    </div>
                  </>
                ) : (
                  <div className="panel-box">
                    <div className="box-title">
                      <span>已连接房间</span>
                      <span className="pill mp-on">
                        {state.multiplayer.isRoomHost ? '你是房主' : '成员主播'}
                      </span>
                    </div>
                    <div className="room-code-card">
                      <span>房间码</span>
                      <strong>{state.multiplayer.roomCode}</strong>
                      <button
                        type="button"
                        className="btn secondary compact-btn"
                        onClick={() => void handleCopy(state.multiplayer.roomCode || '', 'room-code', '房间码')}
                      >
                        <Copy size={14} />
                        复制
                      </button>
                    </div>

                    {inviteUrl && (
                      <div className="url-card">
                        <div className="url-label">分享给其他主播的网页邀请链接（免安装直连）</div>
                        <code title={inviteUrl}>{inviteUrl}</code>
                        <div className="url-actions">
                          <button
                            type="button"
                            className="btn primary compact-btn"
                            onClick={() => void handleCopy(inviteUrl, 'invite-url', '房间邀请链接')}
                          >
                            <Link2 size={13} />
                            复制邀请链接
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

                    {state.multiplayer.error && (
                      <div className="inline-err">{state.multiplayer.error}</div>
                    )}
                    <div className="box-title" style={{ marginTop: 10 }}>
                      在线主播（{state.multiplayer.members?.length ?? 0}）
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
                      <div style={{ marginTop: 10 }}>
                        <label className="switch-row">
                          <span>允许客机观众弹幕加入</span>
                          <input
                            type="checkbox"
                            checked={state.multiplayer.allowAudienceDanmu}
                            onChange={(e) =>
                              void run('mp_update_options', { allowAudienceDanmu: e.target.checked })
                            }
                          />
                        </label>
                        <label className="switch-row">
                          <span>共享控场</span>
                          <input
                            type="checkbox"
                            checked={state.multiplayer.sharedControl}
                            onChange={(e) =>
                              void run('mp_update_options', { sharedControl: e.target.checked })
                            }
                          />
                        </label>
                      </div>
                    )}
                    <button
                      type="button"
                      className="btn danger full-btn"
                      style={{ marginTop: 12 }}
                      onClick={() => void run('mp_leave', {}, isCloudMode ? '已退出房间' : '已退出联机房间并回到单机')}
                    >
                      {isCloudMode ? '退出房间返回大厅' : '退出联机房间并回到单机'}
                    </button>
                  </div>
                )}
              </div>
            )}

            {tab === 'obs' && (
              <div className="panel-stack">
                <div className="panel-box">
                  <div className="box-title">OBS 浏览器源布局预设</div>
                  <div className="seg-row">
                    {([
                      ['landscape', '横屏 960×680'],
                      ['portrait', '竖屏 440×760'],
                      ['compact', '紧凑 640×520'],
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

                  {!isCloudMode && (
                    <div className="url-card">
                      <div className="url-label">本地 OBS 浏览器源地址（透明背景）</div>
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
                      <div className="url-label">云端房间 OBS 浏览器源地址（任意主播可用）</div>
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
                          复制地址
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

                  <p className="hint-note">
                    OBS 添加「浏览器」来源后，粘贴上方地址即可透明叠加显示。主题与自定义配色会实时同步到所有 OBS 端。
                  </p>
                </div>
              </div>
            )}
          </div>
        </aside>
      </main>
    </div>
  )
}
