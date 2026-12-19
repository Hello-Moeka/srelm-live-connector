import { describe, expect, it } from 'vitest'
import { computeCutLines } from '../components/BombBoard'
import type { StateSnapshot } from '../types'

function baseState(cutAxis: 'linear' | 'slash' | 'backslash' | 'cross' | 'row' | 'col' | 'radar'): StateSnapshot {
  return {
    phase: 'playing',
    round: 1,
    settings: {
      mode: 'standard',
      diagonalDirection: 'slash',
      minNumber: 1,
      maxNumber: 100,
      bombCount: 1,
      shuffleNumbers: false,
      continueAfterBoom: false,
      hostParticipates: true,
      hostName: '主播',
      joinKeywords: ['加入'],
      maxPlayers: 12,
      turnTimeoutSec: 0,
      soundEnabled: true,
      soundVolume: 0.7,
      overlayLayout: 'portrait',
      uiStyle: 'glass',
      themeId: 'mint-breeze',
      customThemeEnabled: false,
      customColors: {
        accent: '#22d3ee',
        danger: '#fb7185',
        boardBg: '#0c1324',
        boardBgOpacity: 92,
        cellBg: '#16233d',
        cellText: '#e2f1ff',
        eliminatedBg: '#09101d',
        border: '#25395e',
        textPrimary: '#f1f5f9',
        textSecondary: '#94a3b8',
      },
    },
    rows: 10,
    cols: 10,
    cells: [],
    players: [],
    currentTurnIndex: 0,
    currentRangeMin: 1,
    currentRangeMax: 100,
    remainingCells: 99,
    bombCount: 1,
    remainingBombs: 1,
    onlyBombsLeft: false,
    lastEffect: {
      seq: 1,
      kind: 'safe',
      mode: 'diagonal',
      pickedNumber: 45,
      pickedRow: 4,
      pickedCol: 4,
      cutAxis,
      radarDist: -1,
      message: 'ok',
      timestamp: '',
    },
    multiplayer: {
      active: false,
      connected: false,
      connecting: false,
      isRoomHost: false,
      allowAudienceDanmu: true,
      sharedControl: false,
    },
    updatedAt: '',
  }
}

describe('computeCutLines', () => {
  it('returns 2 orthogonal lines for cross mode', () => {
    expect(computeCutLines(baseState('cross'))).toHaveLength(2)
  })

  it('returns 1 line for slash, backslash, row, and col', () => {
    expect(computeCutLines(baseState('slash'))).toHaveLength(1)
    expect(computeCutLines(baseState('backslash'))).toHaveLength(1)
    expect(computeCutLines(baseState('row'))).toHaveLength(1)
    expect(computeCutLines(baseState('col'))).toHaveLength(1)
  })

  it('returns no lines for linear or radar', () => {
    expect(computeCutLines(baseState('linear'))).toHaveLength(0)
    expect(computeCutLines(baseState('radar'))).toHaveLength(0)
  })
})
