export type GamePhase = 'idle' | 'signup' | 'playing' | 'exploded'

export type GameMode =
  | 'standard'
  | 'diagonal'
  | 'cross'
  | 'line'
  | 'spiral'
  | 'snake'
  | 'radar'

export type DiagonalDirection = 'slash' | 'backslash' | 'alternate'

export type OverlayLayout = 'landscape' | 'portrait' | 'compact'

export type UIStyle = 'glass' | 'minimal'

export type ThemeID =
  | 'neon-cyber'
  | 'arcade-gold'
  | 'sakura-pop'
  | 'mint-breeze'
  | 'midnight-ocean'
  | 'minimal-ink'

export interface CustomColors {
  accent: string
  danger: string
  boardBg: string
  boardBgOpacity: number
  cellBg: string
  cellText: string
  eliminatedBg: string
  border: string
  textPrimary: string
  textSecondary: string
}

export interface Settings {
  mode: GameMode
  diagonalDirection: DiagonalDirection
  minNumber: number
  maxNumber: number
  bombCount: number
  shuffleNumbers: boolean
  continueAfterBoom: boolean
  hostParticipates: boolean
  hostName: string
  joinKeywords: string[]
  maxPlayers: number
  turnTimeoutSec: number
  soundEnabled: boolean
  soundVolume: number
  overlayLayout: OverlayLayout
  uiStyle: UIStyle
  themeId: ThemeID
  customThemeEnabled: boolean
  customColors: CustomColors
}

export interface Player {
  id: string
  name: string
  face?: string
  role: 'host' | 'streamer' | 'viewer'
  uid?: number
  streamerId?: string
  eliminated: boolean
  boomCount: number
  guessCount: number
}

export interface Cell {
  number: number
  row: number
  col: number
  orderIndex: number
  eliminated: boolean
  revealedBomb: boolean
  pickedBy?: string
  radarHeat?: '' | 'cold' | 'cool' | 'warm' | 'hot'
  radarDist: number
}

export interface LastEffect {
  seq: number
  kind: 'start' | 'safe' | 'boom' | 'signup' | 'skip' | 'reset'
  mode: GameMode
  pickedNumber?: number
  pickedRow: number
  pickedCol: number
  eliminatedNumbers?: number[]
  cutAxis?: 'linear' | 'slash' | 'backslash' | 'cross' | 'row' | 'col' | 'radar'
  radarDist: number
  radarHeat?: string
  actorName?: string
  actorFace?: string
  actorRole?: string
  message: string
  timestamp: string
}

export interface HistoryEntry {
  seq: number
  actorName: string
  actorRole: string
  number: number
  kind: string
  eliminated: number
  message: string
  timestamp: string
}

export interface RoomMember {
  id: string
  name: string
  isHost: boolean
  connected: boolean
}

export interface MultiplayerState {
  active: boolean
  connected: boolean
  connecting: boolean
  serverUrl?: string
  roomCode?: string
  selfId?: string
  selfName?: string
  isRoomHost: boolean
  allowAudienceDanmu: boolean
  sharedControl: boolean
  members?: RoomMember[]
  error?: string
}

export interface StateSnapshot {
  phase: GamePhase
  round: number
  settings: Settings
  rows: number
  cols: number
  cells: Cell[]
  players: Player[]
  currentTurnIndex: number
  currentPlayerId?: string
  currentRangeMin: number
  currentRangeMax: number
  remainingCells: number
  bombCount: number
  remainingBombs: number
  onlyBombsLeft: boolean
  nextDiagonalAxis?: string
  turnStartedAt?: string
  lastEffect?: LastEffect
  history?: HistoryEntry[]
  lastExplodedPlayer?: string
  explodedNumbers?: number[]
  multiplayer: MultiplayerState
  updatedAt: string
}

export interface RuntimeInfo {
  mode: 'local' | 'cloud'
  port: number
  token: string
  obsUrl: string
  controlUrl: string
  publicWebBase: string
  version: string
}

export interface ModeMeta {
  id: GameMode
  name: string
  short: string
  desc: string
}

export const MODE_META_LIST: ModeMeta[] = [
  { id: 'standard', name: '标准正序', short: '正序', desc: '大家最熟悉的数字炸弹！猜一个数，安全的那一边整片消掉' },
  { id: 'diagonal', name: '斜向消除', short: '斜切', desc: '沿着斜线消掉没有炸弹的角落，一局能玩更久' },
  { id: 'cross', name: '十字象限', short: '十字', desc: '以你点的格子为中心十字切开，随机消掉一块安全区' },
  { id: 'line', name: '整行整列', short: '行列', desc: '如果这一横行或竖列没炸弹，就整条一起消掉' },
  { id: 'spiral', name: '螺旋路径', short: '螺旋', desc: '数字从外圈一圈圈绕进中间，新鲜又烧脑' },
  { id: 'snake', name: '蛇形路径', short: '蛇形', desc: '数字像贪吃蛇一样 S 型弯弯绕绕排布' },
  { id: 'radar', name: '冷热雷达', short: '雷达', desc: '只掀开你点的那一格！用红橙蓝灰提示离炸弹有多近' },
]

export const PHASE_LABELS: Record<GamePhase, string> = {
  idle: '待机中',
  signup: '报名中',
  playing: '对局中',
  exploded: '已引爆',
}
