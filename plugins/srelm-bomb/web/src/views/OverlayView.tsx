import { Bomb, Wifi } from 'lucide-react'
import { Avatar } from '../components/Avatar'
import { BombBoard } from '../components/BombBoard'
import { MODE_META_LIST, PHASE_LABELS, type OverlayLayout, type StateSnapshot, type UIStyle } from '../types'

interface OverlayViewProps {
  state: StateSnapshot
  layoutOverride?: OverlayLayout | null
  styleOverride?: UIStyle | null
}

function tensionRatio(state: StateSnapshot): number {
  const total = Math.max(1, state.cells.length)
  const alive = Math.max(0, state.remainingCells)
  return Math.max(0.06, Math.min(1, alive / total))
}

function tensionTone(ratio: number, onlyBombs: boolean): string {
  if (onlyBombs || ratio <= 0.22) return 'is-critical'
  if (ratio <= 0.5) return 'is-warm'
  return 'is-calm'
}

export function OverlayView({ state, layoutOverride, styleOverride }: OverlayViewProps) {
  const layout: OverlayLayout = layoutOverride || state.settings.overlayLayout || 'portrait'
  const uiStyle: UIStyle = styleOverride || state.settings.uiStyle || 'glass'
  const currentPlayer = state.players[state.currentTurnIndex] ?? null
  const modeMeta = MODE_META_LIST.find((m) => m.id === state.settings.mode) ?? MODE_META_LIST[0]
  const isSideHud = layout === 'landscape' || layout === 'compact'
  const ratio = tensionRatio(state)
  const tone = tensionTone(ratio, state.onlyBombsLeft)
  const turnHint =
    state.phase === 'playing'
      ? currentPlayer?.role === 'viewer'
        ? '发数字弹幕'
        : '思考中…'
      : state.phase === 'signup'
        ? `发「${state.settings.joinKeywords[0] || '加入'}」`
        : state.phase === 'exploded'
          ? '踩雷引爆'
          : '待开局'

  // Style B: Minimal Floating Overlay (no heavy frame, ultra-clean stream transparency)
  if (uiStyle === 'minimal') {
    if (isSideHud) {
      const maxChips = layout === 'compact' ? 4 : 5
      return (
        <div className="overlay-stage">
          <div className={`overlay-card ui-minimal layout-${layout}`}>
            <div className="overlay-side-board">
              <BombBoard state={state} compact />
            </div>

            <aside className="min-side-hud">
              <div className="min-kicker">
                <span>数字炸弹 · {modeMeta.short}</span>
                {state.settings.shuffleNumbers && <span>乱序</span>}
                {state.multiplayer.active && state.multiplayer.connected && (
                  <span className="min-mp">
                    <Wifi size={10} />
                    {state.multiplayer.roomCode}
                  </span>
                )}
              </div>

              <div className="min-range-hero num-font">
                {state.currentRangeMin}–{state.currentRangeMax}
              </div>

              <div className={`tension-track is-slim ${tone}`}>
                <div className="tension-fill" style={{ width: `${Math.round(ratio * 100)}%` }} />
              </div>

              {currentPlayer && (
                <div className="min-turn-line">
                  <span className="min-turn-pill">{currentPlayer.name}</span>
                  <span className="min-turn-hint">{turnHint}</span>
                </div>
              )}

              <div className="min-meta-line num-font">
                <span>余 {state.remainingCells} 格</span>
                <span className="is-danger">
                  <Bomb size={11} />
                  {state.remainingBombs}/{state.bombCount}
                </span>
              </div>

              <div className="min-chip-row">
                {state.players.slice(0, maxChips).map((p, idx) => {
                  const isTurn = state.phase === 'playing' && idx === state.currentTurnIndex
                  return (
                    <span
                      key={p.id}
                      className={`min-p-pill ${isTurn ? 'is-turn' : ''} ${p.eliminated ? 'is-out' : ''}`}
                    >
                      {p.name}
                    </span>
                  )
                })}
                {state.players.length > maxChips && (
                  <span className="min-p-pill">+{state.players.length - maxChips}</span>
                )}
              </div>
            </aside>
          </div>
        </div>
      )
    }

    // Minimal Portrait (3:4)
    return (
      <div className="overlay-stage">
        <div className="overlay-card ui-minimal layout-portrait">
          <header className="min-port-top">
            <div>
              <div className="min-kicker">
                <span>数字炸弹 · {modeMeta.short}</span>
                {state.settings.shuffleNumbers && <span>乱序</span>}
                {state.multiplayer.active && state.multiplayer.connected && (
                  <span className="min-mp">
                    <Wifi size={10} />
                    {state.multiplayer.roomCode}
                  </span>
                )}
              </div>
              <div className="min-range-hero num-font">
                {state.currentRangeMin}–{state.currentRangeMax}
              </div>
            </div>
            <div className="min-port-right">
              {currentPlayer ? (
                <>
                  <span className="min-turn-pill">{currentPlayer.name}</span>
                  <span className="min-turn-hint">{turnHint}</span>
                </>
              ) : (
                <span className="min-turn-hint">等待报名</span>
              )}
            </div>
          </header>

          <div className={`tension-track is-slim ${tone}`}>
            <div className="tension-fill" style={{ width: `${Math.round(ratio * 100)}%` }} />
          </div>

          <div className="ov-port-board">
            <BombBoard state={state} compact />
          </div>

          <footer className="min-chip-row is-centered">
            {state.players.slice(0, 5).map((p, idx) => {
              const isTurn = state.phase === 'playing' && idx === state.currentTurnIndex
              return (
                <span
                  key={p.id}
                  className={`min-p-pill ${isTurn ? 'is-turn' : ''} ${p.eliminated ? 'is-out' : ''}`}
                >
                  {p.name}
                </span>
              )
            })}
            {state.players.length > 5 && <span className="min-p-pill">+{state.players.length - 5}</span>}
          </footer>
        </div>
      </div>
    )
  }

  // Style C: Tactile Glass Board-Game Card (default)
  if (isSideHud) {
    const maxChips = layout === 'compact' ? 4 : 6
    return (
      <div className="overlay-stage">
        <div className={`overlay-card ui-glass layout-${layout}`}>
          <div className="overlay-side-board">
            <BombBoard state={state} compact />
          </div>

          <aside className="overlay-side-hud">
            <div className="ov-hud-top">
              <div className="ov-brand">
                <span className="ov-brand-icon">
                  <Bomb size={13} strokeWidth={2.4} />
                </span>
                <strong>数字炸弹</strong>
              </div>
              <span className={`pill phase-${state.phase}`}>{PHASE_LABELS[state.phase]}</span>
            </div>

            <div className="ov-tag-row">
              <span className="ov-chip">{modeMeta.short}</span>
              {state.settings.shuffleNumbers && <span className="ov-chip">乱序</span>}
              {state.multiplayer.active && state.multiplayer.connected && (
                <span className="ov-chip is-mp">
                  <Wifi size={10} />
                  {state.multiplayer.roomCode}
                </span>
              )}
            </div>

            <div className="ov-stat-box">
              <div className="ov-stat-pair">
                <span>范围</span>
                <strong className="num-font">
                  {state.currentRangeMin}–{state.currentRangeMax}
                </strong>
              </div>
              <div className="ov-stat-pair">
                <span>炸弹</span>
                <strong className="num-font is-danger">
                  {state.remainingBombs}/{state.bombCount}
                </strong>
              </div>
              <div className={`tension-track is-slim ${tone}`}>
                <div className="tension-fill" style={{ width: `${Math.round(ratio * 100)}%` }} />
              </div>
            </div>

            {currentPlayer && (
              <div className="ov-turn-card">
                <Avatar
                  name={currentPlayer.name}
                  face={currentPlayer.face}
                  role={currentPlayer.role}
                  size={28}
                />
                <div className="ov-turn-meta">
                  <strong>{currentPlayer.name}</strong>
                  <span>{turnHint}</span>
                </div>
              </div>
            )}

            <div className="ov-player-col">
              {state.players.slice(0, maxChips).map((p, idx) => {
                const isTurn = state.phase === 'playing' && idx === state.currentTurnIndex
                return (
                  <div
                    key={p.id}
                    className={`ov-p-chip ${isTurn ? 'is-turn' : ''} ${p.eliminated ? 'is-out' : ''}`}
                  >
                    <Avatar name={p.name} face={p.face} role={p.role} size={18} />
                    <span>{p.name}</span>
                  </div>
                )
              })}
              {state.players.length > maxChips && (
                <div className="ov-p-more">+{state.players.length - maxChips} 位玩家</div>
              )}
            </div>
          </aside>
        </div>
      </div>
    )
  }

  return (
    <div className="overlay-stage">
      <div className="overlay-card ui-glass layout-portrait">
        <header className="ov-port-header">
          <div className="ov-brand">
            <span className="ov-brand-icon">
              <Bomb size={14} strokeWidth={2.4} />
            </span>
            <strong>数字炸弹</strong>
            <span className="ov-chip">{modeMeta.short}</span>
            {state.settings.shuffleNumbers && <span className="ov-chip">乱序</span>}
          </div>
          <div className="ov-port-badges">
            {state.multiplayer.active && state.multiplayer.connected && (
              <span className="ov-chip is-mp">
                <Wifi size={10} />
                {state.multiplayer.roomCode}
              </span>
            )}
            <span className={`pill phase-${state.phase}`}>{PHASE_LABELS[state.phase]}</span>
          </div>
        </header>

        <div className="ov-port-status">
          <div className="ov-turn-inline">
            {currentPlayer ? (
              <>
                <Avatar
                  name={currentPlayer.name}
                  face={currentPlayer.face}
                  role={currentPlayer.role}
                  size={28}
                />
                <div className="ov-turn-meta">
                  <strong>{currentPlayer.name}</strong>
                  <span>
                    {state.phase === 'playing'
                      ? currentPlayer.role === 'viewer'
                        ? '请发数字弹幕'
                        : '回合思考中…'
                      : state.phase === 'signup'
                        ? `发「${state.settings.joinKeywords.slice(0, 2).join('/')}」加入`
                        : state.phase === 'exploded'
                          ? '本轮已引爆'
                          : '等待主播开局'}
                  </span>
                </div>
              </>
            ) : (
              <div className="ov-turn-meta">
                <strong>等待玩家加入</strong>
                <span>开启报名即可上桌</span>
              </div>
            )}
          </div>
          <div className="ov-port-metrics">
            <span className="ov-metric-num num-font">
              {state.currentRangeMin}–{state.currentRangeMax}
            </span>
            <span className="ov-metric-bomb num-font">
              <Bomb size={11} />
              {state.remainingBombs}/{state.bombCount}
            </span>
          </div>
        </div>

        <div className={`tension-track is-slim ${tone}`}>
          <div className="tension-fill" style={{ width: `${Math.round(ratio * 100)}%` }} />
        </div>

        <div className="ov-port-board">
          <BombBoard state={state} compact />
        </div>

        <footer className="ov-port-players">
          {state.players.slice(0, 5).map((p, idx) => {
            const isTurn = state.phase === 'playing' && idx === state.currentTurnIndex
            return (
              <div
                key={p.id}
                className={`ov-p-chip ${isTurn ? 'is-turn' : ''} ${p.eliminated ? 'is-out' : ''}`}
              >
                <Avatar name={p.name} face={p.face} role={p.role} size={18} />
                <span>{p.name}</span>
              </div>
            )
          })}
          {state.players.length > 5 && (
            <div className="ov-p-chip is-count">+{state.players.length - 5}</div>
          )}
        </footer>
      </div>
    </div>
  )
}
