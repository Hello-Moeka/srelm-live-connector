import { useEffect, useMemo, useState } from 'react'
import { Bomb, Flame, Sparkles } from 'lucide-react'
import type { Cell, StateSnapshot } from '../types'
import { Avatar } from './Avatar'

interface BombBoardProps {
  state: StateSnapshot
  interactive?: boolean
  compact?: boolean
  onPick?: (number: number) => void
}

export function computeCutLines(state: StateSnapshot): Array<{ x1: number; y1: number; x2: number; y2: number }> {
  const eff = state.lastEffect
  if (!eff || eff.kind !== 'safe' || state.rows <= 0 || state.cols <= 0) return []
  const cx = ((eff.pickedCol + 0.5) / state.cols) * 100
  const cy = ((eff.pickedRow + 0.5) / state.rows) * 100

  if (eff.cutAxis === 'cross') {
    return [
      { x1: 0, y1: cy, x2: 100, y2: cy },
      { x1: cx, y1: 0, x2: cx, y2: 100 },
    ]
  }
  if (eff.cutAxis === 'row') {
    return [{ x1: 0, y1: cy, x2: 100, y2: cy }]
  }
  if (eff.cutAxis === 'col') {
    return [{ x1: cx, y1: 0, x2: cx, y2: 100 }]
  }
  if (eff.cutAxis === 'slash') {
    const k = eff.pickedRow + eff.pickedCol
    return [
      {
        x1: ((k + 1) / state.cols) * 100,
        y1: -10,
        x2: ((k - state.rows + 0.5) / state.cols) * 100,
        y2: 110,
      },
    ]
  }
  if (eff.cutAxis === 'backslash') {
    const k = eff.pickedCol - eff.pickedRow
    return [
      {
        x1: ((k - 0.5) / state.cols) * 100,
        y1: -10,
        x2: ((k + state.rows + 1) / state.cols) * 100,
        y2: 110,
      },
    ]
  }
  return []
}

export function BombBoard({ state, interactive = false, compact = false, onPick }: BombBoardProps) {
  const [pulseSeq, setPulseSeq] = useState(0)

  const effSeq = state.lastEffect?.seq ?? 0
  useEffect(() => {
    if (effSeq > 0) {
      setPulseSeq(effSeq)
    }
  }, [effSeq])

  const justElimSet = useMemo(() => {
    const s = new Set<number>()
    if (state.lastEffect?.kind === 'safe' && state.lastEffect.eliminatedNumbers) {
      for (const n of state.lastEffect.eliminatedNumbers) s.add(n)
    }
    return s
  }, [state.lastEffect?.seq, state.lastEffect?.kind, state.lastEffect?.eliminatedNumbers])

  const cellMap = useMemo(() => {
    const m = new Map<string, Cell>()
    for (const c of state.cells) {
      m.set(`${c.row}:${c.col}`, c)
    }
    return m
  }, [state.cells])

  const slots = useMemo(() => {
    const arr: Array<Cell | null> = []
    for (let r = 0; r < state.rows; r++) {
      for (let c = 0; c < state.cols; c++) {
        arr.push(cellMap.get(`${r}:${c}`) ?? null)
      }
    }
    return arr
  }, [state.rows, state.cols, cellMap])

  const cutLines = useMemo(() => computeCutLines(state), [state])
  const showPathHint =
    (state.settings.mode === 'spiral' || state.settings.mode === 'snake') && !compact && state.cols <= 10
  const isPlaying = state.phase === 'playing'
  const isBoom = state.phase === 'exploded' || state.lastEffect?.kind === 'boom'

  const fontScale =
    state.cols >= 12 ? 0.68 : state.cols >= 10 ? 0.8 : state.cols >= 8 ? 0.94 : state.cols >= 6 ? 1.12 : 1.28

  const boomPlayer = useMemo(() => {
    if (!state.lastExplodedPlayer) return null
    return state.players.find((p) => p.name === state.lastExplodedPlayer) ?? null
  }, [state.lastExplodedPlayer, state.players])

  return (
    <div
      className={`bomb-tray ${compact ? 'is-compact' : ''} ${isBoom ? 'is-boom' : ''}`}
      data-mode={state.settings.mode}
    >
      <div
        className="bomb-grid"
        style={{
          gridTemplateColumns: `repeat(${Math.max(1, state.cols)}, minmax(0, 1fr))`,
          gridTemplateRows: `repeat(${Math.max(1, state.rows)}, minmax(0, 1fr))`,
          ['--cell-font-scale' as string]: String(fontScale),
        }}
      >
        {slots.map((cell, idx) => {
          if (!cell) {
            return <div key={`empty-${idx}`} className="bomb-tile is-empty" />
          }
          const isLastPicked =
            state.lastEffect?.pickedNumber === cell.number &&
            (state.lastEffect.kind === 'safe' || state.lastEffect.kind === 'boom')
          const isFreshElim = justElimSet.has(cell.number)
          const heatClass = cell.radarHeat ? `heat-${cell.radarHeat}` : ''
          const canClick = interactive && isPlaying && !cell.eliminated

          return (
            <button
              key={cell.number}
              type="button"
              disabled={!canClick}
              onClick={() => canClick && onPick?.(cell.number)}
              className={[
                'bomb-tile',
                cell.eliminated ? 'is-eliminated' : 'is-alive',
                cell.revealedBomb ? 'is-bomb' : '',
                isLastPicked ? 'is-last-picked' : '',
                isFreshElim && cell.eliminated ? 'is-fresh-elim' : '',
                state.onlyBombsLeft && !cell.eliminated ? 'is-final-danger' : '',
                canClick ? 'is-clickable' : '',
                heatClass,
              ]
                .filter(Boolean)
                .join(' ')}
              title={
                cell.revealedBomb
                  ? `炸弹 ${cell.number}`
                  : cell.eliminated
                    ? state.settings.mode === 'radar' && cell.radarHeat
                      ? `${cell.number} · ${
                          { hot: '极烫', warm: '烫手', cool: '温热', cold: '冰冷' }[cell.radarHeat] ?? ''
                        }`
                      : cell.pickedBy
                        ? `已由 ${cell.pickedBy} 点选消除`
                        : '已消除'
                    : canClick
                      ? `点击选择 ${cell.number}`
                      : String(cell.number)
              }
            >
              {showPathHint && !cell.eliminated && (
                <span className="tile-order">{cell.orderIndex + 1}</span>
              )}
              {cell.revealedBomb ? (
                <span className="tile-bomb-icon">
                  <Bomb size={compact ? 11 : 14} strokeWidth={2.5} />
                </span>
              ) : (
                <span className="tile-num">{cell.number}</span>
              )}
              {Boolean(cell.radarHeat) && state.settings.mode === 'radar' && (
                <span className={`tile-radar-dot ${heatClass}`} aria-label={cell.radarHeat}>
                  {cell.radarHeat === 'hot' && <Flame size={8} />}
                </span>
              )}
            </button>
          )
        })}
      </div>

      {cutLines.length > 0 && state.lastEffect?.kind === 'safe' && (
        <svg
          key={`cut-${pulseSeq}`}
          className="bomb-cut-svg"
          viewBox="0 0 100 100"
          preserveAspectRatio="none"
          aria-hidden="true"
        >
          {cutLines.map((ln, i) => (
            <line key={i} x1={ln.x1} y1={ln.y1} x2={ln.x2} y2={ln.y2} className="bomb-cut-line" />
          ))}
        </svg>
      )}

      {state.lastEffect?.cutAxis === 'radar' && state.lastEffect.kind === 'safe' ? (
        <div
          key={`radar-${pulseSeq}`}
          className={`bomb-radar-wave heat-${state.lastEffect.radarHeat || 'cool'}`}
          style={{
            left: `${((state.lastEffect.pickedCol + 0.5) / Math.max(1, state.cols)) * 100}%`,
            top: `${((state.lastEffect.pickedRow + 0.5) / Math.max(1, state.rows)) * 100}%`,
          }}
        />
      ) : null}

      {state.phase === 'exploded' && (
        <div className="boom-overlay">
          <div className="boom-ring" aria-hidden="true" />
          <div className="boom-card">
            <div className="boom-eyebrow">
              <Sparkles size={13} />
              <span>BOOM · 引爆</span>
            </div>
            <div className="boom-hero">
              <Avatar
                name={state.lastExplodedPlayer || '?'}
                face={boomPlayer?.face}
                role={boomPlayer?.role || 'viewer'}
                size={compact ? 38 : 48}
              />
              <div className="boom-hero-copy">
                <div className="boom-name">{state.lastExplodedPlayer || '未知玩家'}</div>
                <div className="boom-sub">本轮踩中了数字炸弹</div>
              </div>
            </div>
            {state.explodedNumbers && state.explodedNumbers.length > 0 && (
              <div className="boom-pills">
                {state.explodedNumbers.map((num) => (
                  <span key={num} className="boom-num-pill">
                    <Bomb size={12} />
                    {num}
                  </span>
                ))}
              </div>
            )}
          </div>
        </div>
      )}
    </div>
  )
}
