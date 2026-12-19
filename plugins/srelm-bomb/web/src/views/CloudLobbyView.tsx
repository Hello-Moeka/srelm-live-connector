import { useState } from 'react'
import { Bomb, Globe, LogIn, PlusCircle } from 'lucide-react'
import { cloudSession, extractQueryParam, getSavedNickname } from '../api/client'
import { THEME_PRESETS } from '../themes'
import { MODE_META_LIST, type GameMode, type StateSnapshot, type ThemeID } from '../types'

interface CloudLobbyViewProps {
  onJoined: (snap: StateSnapshot) => void
  onToast: (msg: string, tone?: 'info' | 'error' | 'ok') => void
}

export function CloudLobbyView({ onJoined, onToast }: CloudLobbyViewProps) {
  const initialRoom = extractQueryParam('room').toUpperCase()
  const [name, setName] = useState(() => getSavedNickname() || '主播')
  const [roomCode, setRoomCode] = useState(initialRoom)
  const [secret, setSecret] = useState('')
  const [mode, setMode] = useState<GameMode>('standard')
  const [themeId, setThemeId] = useState<ThemeID>('neon-cyber')
  const [allowAudienceDanmu, setAllowAudienceDanmu] = useState(true)
  const [sharedControl, setSharedControl] = useState(false)
  const [busy, setBusy] = useState(false)
  const [activeTab, setActiveTab] = useState<'join' | 'create'>(initialRoom ? 'join' : 'create')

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
    <div className="lobby-shell">
      <div className="lobby-card">
        <header className="lobby-header">
          <div className="brand-badge lobby-badge">
            <Bomb size={24} />
          </div>
          <div>
            <h1>数字炸弹 · 在线联机厅</h1>
            <p>无需安装软件，分享链接即可邀请多位主播同局游玩，并同步输出透明 OBS 画面。</p>
          </div>
        </header>

        {initialRoom && (
          <div className="lobby-invite-banner">
            <Globe size={16} />
            <span>收到房间邀请：<strong>{initialRoom}</strong>，填入昵称即可加入！</span>
          </div>
        )}

        <div className="lobby-tabs">
          <button
            type="button"
            className={activeTab === 'join' ? 'active' : ''}
            onClick={() => setActiveTab('join')}
          >
            <LogIn size={15} />
            加入房间
          </button>
          <button
            type="button"
            className={activeTab === 'create' ? 'active' : ''}
            onClick={() => setActiveTab('create')}
          >
            <PlusCircle size={15} />
            创建房间
          </button>
        </div>

        <div className="lobby-form">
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
                placeholder="未设置可留空"
              />
            </label>
          </div>

          {activeTab === 'join' ? (
            <>
              <label className="field-block" style={{ marginTop: 10 }}>
                6 位房间码
                <input
                  type="text"
                  maxLength={8}
                  value={roomCode}
                  onChange={(e) => setRoomCode(e.target.value.toUpperCase())}
                  onKeyDown={(e) => e.key === 'Enter' && void handleJoin()}
                  placeholder="请输入房主分享的 6 位房间码"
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
            </>
          ) : (
            <>
              <div className="lobby-section-label">选择初始消除玩法</div>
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

              <div className="lobby-section-label">选择主题配色</div>
              <div className="lobby-theme-row">
                {THEME_PRESETS.map((t) => (
                  <button
                    key={t.id}
                    type="button"
                    className={`lobby-theme-pill ${themeId === t.id ? 'active' : ''}`}
                    onClick={() => setThemeId(t.id)}
                  >
                    <span className="swatch-dot" style={{ background: t.preview[1] }} />
                    {t.name}
                  </button>
                ))}
              </div>

              <label className="switch-row" style={{ marginTop: 6 }}>
                <span>允许其他主播直播间观众弹幕加入</span>
                <input
                  type="checkbox"
                  checked={allowAudienceDanmu}
                  onChange={(e) => setAllowAudienceDanmu(e.target.checked)}
                />
              </label>
              <label className="switch-row">
                <span>共享控场（全员主播均可开局/切换玩法）</span>
                <input
                  type="checkbox"
                  checked={sharedControl}
                  onChange={(e) => setSharedControl(e.target.checked)}
                />
              </label>
              <button
                type="button"
                className="btn primary full-btn lobby-cta"
                disabled={busy}
                onClick={() => void handleCreate()}
              >
                <PlusCircle size={15} />
                {busy ? '正在创建…' : '创建房间并生成邀请链接'}
              </button>
            </>
          )}
        </div>

        <footer className="lobby-footer">
          提示：需要接入 B 站直播间观众弹幕时，请在「Srelm 直播底座 → 数字炸弹」本地控制台填入同一房间码即可实时桥接弹幕。
        </footer>
      </div>
    </div>
  )
}
