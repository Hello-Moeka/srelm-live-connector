import { useState } from 'react'
import { Bomb, Globe, HelpCircle, LogIn, PlusCircle, Sparkles } from 'lucide-react'
import { cloudSession, extractQueryParam, getSavedNickname } from '../api/client'
import { DEFAULT_THEME_ID, THEME_PRESETS } from '../themes'
import { MODE_META_LIST, type GameMode, type StateSnapshot, type ThemeID, type UIStyle } from '../types'
import { LobbyGuideModal } from '../components/OnboardingGuide'
import { Toggle } from '../components/Toggle'

interface CloudLobbyViewProps {
  previewThemeId?: ThemeID
  onPreviewThemeChange?: (themeId: ThemeID) => void
  previewUIStyle?: UIStyle
  onPreviewUIStyleChange?: (style: UIStyle) => void
  onJoined: (snap: StateSnapshot) => void
  onToast: (msg: string, tone?: 'info' | 'error' | 'ok') => void
}

const DEMO_CELLS: Array<{ n: number; kind: 'alive' | 'elim' | 'bomb' | 'accent' }> = [
  { n: 1, kind: 'elim' },
  { n: 2, kind: 'elim' },
  { n: 3, kind: 'elim' },
  { n: 4, kind: 'alive' },
  { n: 5, kind: 'elim' },
  { n: 6, kind: 'alive' },
  { n: 7, kind: 'accent' },
  { n: 8, kind: 'alive' },
  { n: 9, kind: 'alive' },
  { n: 10, kind: 'bomb' },
  { n: 11, kind: 'alive' },
  { n: 12, kind: 'alive' },
  { n: 13, kind: 'alive' },
  { n: 14, kind: 'alive' },
  { n: 15, kind: 'elim' },
  { n: 16, kind: 'elim' },
]

export function CloudLobbyView({
  previewThemeId = DEFAULT_THEME_ID,
  onPreviewThemeChange,
  previewUIStyle = 'glass',
  onPreviewUIStyleChange,
  onJoined,
  onToast,
}: CloudLobbyViewProps) {
  const initialRoom = extractQueryParam('room').toUpperCase()
  const [name, setName] = useState(() => getSavedNickname() || '主播')
  const [roomCode, setRoomCode] = useState(initialRoom)
  const [secret, setSecret] = useState('')
  const [mode, setMode] = useState<GameMode>('standard')
  const [themeId, setThemeId] = useState<ThemeID>(previewThemeId)
  const [uiStyle, setUIStyle] = useState<UIStyle>(previewUIStyle)
  const [allowAudienceDanmu, setAllowAudienceDanmu] = useState(true)
  const [sharedControl, setSharedControl] = useState(false)
  const [busy, setBusy] = useState(false)
  const [guideOpen, setGuideOpen] = useState(false)
  const [activeTab, setActiveTab] = useState<'join' | 'create'>(initialRoom ? 'join' : 'create')

  const selectTheme = (next: ThemeID) => {
    setThemeId(next)
    onPreviewThemeChange?.(next)
  }

  const selectUIStyle = (next: UIStyle) => {
    setUIStyle(next)
    onPreviewUIStyleChange?.(next)
  }

  const handleJoin = async () => {
    const code = roomCode.trim().toUpperCase()
    if (!code) {
      onToast('请输入 6 位房间码', 'error')
      return
    }
    setBusy(true)
    try {
      const snap = await cloudSession.joinRoom(code, name, secret)
      onJoined(snap)
      onToast(`已加入房间 ${code}`, 'ok')
    } catch (e) {
      onToast(e instanceof Error ? e.message : '加入房间失败', 'error')
    } finally {
      setBusy(false)
    }
  }

  const handleCreate = async () => {
    setBusy(true)
    try {
      const snap = await cloudSession.createRoom({
        streamerName: name,
        secret,
        mode,
        themeId,
        uiStyle,
        allowAudienceDanmu,
        sharedControl,
      })
      onJoined(snap)
      onToast(`已创建房间 ${snap.multiplayer.roomCode}`, 'ok')
    } catch (e) {
      onToast(e instanceof Error ? e.message : '创建房间失败', 'error')
    } finally {
      setBusy(false)
    }
  }

  return (
    <div className="lobby-stage">
      <div className="lobby-shell">
        {/* Left Tactile Showcase */}
        <section className="lobby-showcase">
          <div className="lobby-showcase-top">
            <span className="brand-tile is-lg">
              <Bomb size={22} strokeWidth={2.3} />
            </span>
            <div>
              <div className="lobby-kicker">
                <Sparkles size={11} />
                <span>SRELM · 直播互动桌游</span>
              </div>
              <h1>数字炸弹</h1>
            </div>
          </div>

          <p className="lobby-lead">
            免安装分享链接即开玩，支持多主播同房竞技、观众弹幕自动入局与透明小卡片挂件（支持 OBS 与哔哩哔哩直播姬高级设置填宽高）。
          </p>

          <div className={`lobby-demo-board ui-${uiStyle}`} aria-hidden="true">
            {DEMO_CELLS.map((cell) => (
              <div key={cell.n} className={`demo-tile is-${cell.kind}`}>
                {cell.kind === 'bomb' ? <Bomb size={16} strokeWidth={2.4} /> : <span className="num-font">{cell.n}</span>}
              </div>
            ))}
          </div>

          <div className="lobby-perks">
            <span>双套 UI 切换</span>
            <span>7 种消除玩法</span>
            <span>竖版/4:3/16:9</span>
            <button
              type="button"
              className="lobby-guide-btn"
              onClick={() => setGuideOpen(true)}
            >
              <HelpCircle size={12} />
              新手向导
            </button>
          </div>
        </section>

        {/* Right Room Form */}
        <section className="lobby-form-pane">
          {initialRoom && (
            <div className="lobby-invite-banner">
              <Globe size={15} />
              <span>
                收到房间邀请：<strong className="num-font">{initialRoom}</strong>，填入昵称即可加入
              </span>
            </div>
          )}

          <div className="lobby-seg-tabs" role="tablist">
            <button
              type="button"
              role="tab"
              aria-selected={activeTab === 'create'}
              className={activeTab === 'create' ? 'active' : ''}
              onClick={() => setActiveTab('create')}
            >
              <PlusCircle size={14} />
              创建房间
            </button>
            <button
              type="button"
              role="tab"
              aria-selected={activeTab === 'join'}
              className={activeTab === 'join' ? 'active' : ''}
              onClick={() => setActiveTab('join')}
            >
              <LogIn size={14} />
              加入房间
            </button>
          </div>

          <div className="field-row">
            <label>
              我的主播昵称
              <input
                type="text"
                maxLength={24}
                value={name}
                onChange={(e) => setName(e.target.value)}
                placeholder="例如：桃桃"
              />
            </label>
            <label>
              房间密钥（可选）
              <input
                type="password"
                value={secret}
                onChange={(e) => setSecret(e.target.value)}
                placeholder="留空免密"
              />
            </label>
          </div>

          {activeTab === 'join' ? (
            <div className="lobby-subform">
              <label className="field-block">
                6 位房间码
                <input
                  type="text"
                  maxLength={8}
                  className="room-code-input num-font"
                  value={roomCode}
                  onChange={(e) => setRoomCode(e.target.value.toUpperCase())}
                  onKeyDown={(e) => e.key === 'Enter' && void handleJoin()}
                  placeholder="A B C 1 2 3"
                />
              </label>
              <button
                type="button"
                className="btn primary full-btn lobby-cta"
                disabled={busy || !roomCode.trim()}
                onClick={() => void handleJoin()}
              >
                <LogIn size={15} />
                {busy ? '正在加入…' : `加入房间${roomCode.trim() ? ` ${roomCode.trim().toUpperCase()}` : ''}`}
              </button>
            </div>
          ) : (
            <div className="lobby-subform">
              <div className="lobby-sec-title">初始消除玩法</div>
              <div className="lobby-mode-grid">
                {MODE_META_LIST.map((m) => (
                  <button
                    key={m.id}
                    type="button"
                    className={`lobby-chip ${mode === m.id ? 'active' : ''}`}
                    onClick={() => setMode(m.id)}
                  >
                    {m.name}
                  </button>
                ))}
              </div>

              <div className="lobby-sec-title">界面风格（实时预览）</div>
              <div className="style-switch-row">
                <button
                  type="button"
                  className={`style-mini-card ${uiStyle === 'glass' ? 'active' : ''}`}
                  onClick={() => selectUIStyle('glass')}
                >
                  <strong>桌游毛玻璃</strong>
                  <small>3D 键帽 · 瓷感卡片</small>
                </button>
                <button
                  type="button"
                  className={`style-mini-card ${uiStyle === 'minimal' ? 'active' : ''}`}
                  onClick={() => selectUIStyle('minimal')}
                >
                  <strong>悬浮极简</strong>
                  <small>去框通透 · 低遮挡</small>
                </button>
              </div>

              <div className="lobby-sec-title">主题配色（点击实时预览）</div>
              <div className="lobby-theme-row">
                {THEME_PRESETS.map((t) => (
                  <button
                    key={t.id}
                    type="button"
                    className={`lobby-theme-pill ${themeId === t.id ? 'active' : ''}`}
                    onClick={() => selectTheme(t.id)}
                  >
                    <span className="swatch-dot" style={{ background: t.colors.accent }} />
                    {t.name}
                  </button>
                ))}
              </div>

              <div className="toggle-stack">
                <Toggle
                  label="允许其他主播直播间观众弹幕加入"
                  checked={allowAudienceDanmu}
                  onChange={setAllowAudienceDanmu}
                />
                <Toggle
                  label="共享控场（全员可开局/切玩法）"
                  checked={sharedControl}
                  onChange={setSharedControl}
                />
              </div>

              <button
                type="button"
                className="btn primary full-btn lobby-cta"
                disabled={busy}
                onClick={() => void handleCreate()}
              >
                <PlusCircle size={15} />
                {busy ? '正在创建…' : '创建房间并生成链接'}
              </button>
            </div>
          )}

          <p className="lobby-tip">
            接入 B 站观众弹幕：在「Srelm 直播底座 → 数字炸弹」中填入同一房间码即可实时桥接。
          </p>
        </section>
      </div>

      <LobbyGuideModal open={guideOpen} onClose={() => setGuideOpen(false)} />
    </div>
  )
}
