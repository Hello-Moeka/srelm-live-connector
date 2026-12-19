import { Bomb, Wifi } from 'lucide-react'
import { Avatar } from '../components/Avatar'
import { BombBoard } from '../components/BombBoard'
import { MODE_META_LIST, PHASE_LABELS, type OverlayLayout, type StateSnapshot } from '../types'

interface OverlayViewProps {
  state: StateSnapshot
  layoutOverride?: OverlayLayout | null
}

export function OverlayView({ state, layoutOverride }: OverlayViewProps) {
  const layout: OverlayLayout = layoutOverride || state.settings.overlayLayout || 'landscape'
  const currentPlayer = state.players[state.currentTurnIndex] ?? null
  const modeMeta = MODE_META_LIST.find((m) => m.id === state.settings.mode) ?? MODE_META_LIST[0]
  const isCompact = layout === 'compact'

  return (
    <div className={`overlay-shell layout-${layout}`}>
      <header className="overlay-header">
        <div className="overlay-brand">
          <Bomb size={isCompact ? 16 : 19} />
          <strong>数字炸弹</strong>
          <span className="pill">{modeMeta.name}</span>
          {state.settings.shuffleNumbers && <span className="pill">乱序</span>}
          {state.multiplayer.active && state.multiplayer.connected && (
            <span className="pill mp-on">
              <Wifi size={11} />
              {state.multiplayer.roomCode}
            </span>
          )}
        </div>
        <div className="overlay-metrics">
          <span className={`pill phase-${state.phase}`}>{PHASE_LABELS[state.phase]}</span>
          <span className="overlay-range">
            {state.currentRangeMin}~{state.currentRangeMax}
          </span>
          <span className="overlay-bombs">
            雷 {state.remainingBombs}/{state.bombCount}
          </span>
        </div>
      </header>

      {currentPlayer && (
        <div className="overlay-turn-bar">
          <Avatar
            name={currentPlayer.name}
            face={currentPlayer.face}
            role={currentPlayer.role}
            size={isCompact ? 26 : 30}
          />
          <div className="overlay-turn-text">
            <strong>{currentPlayer.name}</strong>
            <span>
              {state.phase === 'playing'
                ? currentPlayer.role === 'viewer'
                  ? '请发数字弹幕！'
                  : '思考中…'
                : state.phase === 'signup'
                  ? `发送「${state.settings.joinKeywords.slice(0, 3).join('/')}」报名`
                  : state.phase === 'exploded'
                    ? `踩雷引爆！`
                    : '等待开局'}
            </span>
          </div>
          {state.lastEffect?.message && (
            <div className="overlay-feed">{state.lastEffect.message}</div>
          )}
        </div>
      )}

      <div className="overlay-board-wrap">
        <BombBoard state={state} compact={isCompact} />
      </div>

      <footer className="overlay-players">
        {state.players.slice(0, layout === 'portrait' ? 6 : 10).map((p, idx) => {
          const isTurn = state.phase === 'playing' && idx === state.currentTurnIndex
          return (
            <div key={p.id} className={`overlay-player-chip ${isTurn ? 'is-turn' : ''} ${p.eliminated ? 'is-out' : ''}`}>
              <Avatar name={p.name} face={p.face} role={p.role} size={20} />
              <span>{p.name}</span>
            </div>
          )
        })}
        {state.players.length > (layout === 'portrait' ? 6 : 10) && (
          <div className="overlay-player-chip">+{state.players.length - (layout === 'portrait' ? 6 : 10)}</div>
        )}
      </footer>
    </div>
  )
}
