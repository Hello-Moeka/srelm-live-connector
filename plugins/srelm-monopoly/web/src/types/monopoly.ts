export type TileActionType =
  | "none"
  | "random_teleport"
  | "forward"
  | "backward"
  | "back_to_start"
  | "goto_finish";

export interface BoardTile {
  id: string;
  title: string;
  subtitle?: string;
  badge?: string;
  /** 格子柔和主题色标 */
  tint?: string;
  actionType: TileActionType;
  /** 当 actionType 为 forward / backward 时的步数 */
  actionSteps?: number;
  isStart?: boolean;
  isFinish?: boolean;
}

export interface Player {
  id: string;
  uid: number;
  name: string;
  /** 代理头像地址或远端头像 */
  avatarUrl?: string;
  /** 主播手动绑定的自定义头像 */
  customAvatarUrl?: string;
  accentColor: string;
  /** 当前所在格子索引 [0, tiles.length - 1] */
  position: number;
  /** 已完成圈数 */
  laps: number;
  /** 剩余摇骰子次数 */
  rollsLeft: number;
  /** 累计已摇次数 */
  totalRolls: number;
  lastGiftText?: string;
  joinedAt: number;
}

export type GiftMatchType = "blindGiftName" | "giftName" | "anyName";

export interface GiftRule {
  id: string;
  matchType: GiftMatchType;
  giftName: string;
  rollsPerUnit: number;
  enabled: boolean;
}

export type OverflowRule = "wrap_to_start" | "stop_at_end" | "bounce";

export type BackdropPreset = "vtuber" | "game" | "dark" | "checker";

export type UIStyleId =
  | "candy-pop"
  | "comic-pop"
  | "arcade-neon"
  | "kawaii-scrapbook"
  | "frosted-sleek";

export type PalettePresetId =
  | "strawberry-milk"
  | "cyber-violet"
  | "sea-salt-soda"
  | "matcha-pudding"
  | "midnight-gold"
  | "taro-dream"
  | "custom";

export type FontPresetId =
  | "yahei"
  | "simhei"
  | "kaiti"
  | "simsun"
  | "fangsong"
  | "custom";

export interface CustomPalette {
  /** 主强调色（按钮 / 高亮 / 选中框） */
  accent: string;
  /** 副强调色（渐变尾色 / 徽章） */
  accentSecondary: string;
  /** 格子卡面底色 */
  cardBg: string;
  /** 棋盘底盘背景色 */
  frameBg: string;
  /** 主文字颜色 */
  textMain: string;
  /** 正序走向箭头颜色 */
  arrowColor: string;
}

export interface AppearanceSettings {
  /** 卡片底色不透明度 0-100（文字始终 100% 不透明） */
  overlayOpacity: number;
  /** 柔和背景模糊 px (0-24) */
  backdropBlur: number;
  /** UI 造型风格（5 种） */
  uiStyle: UIStyleId;
  /** 配色预设 ID（含 custom） */
  palettePreset: PalettePresetId;
  /** 实际生效的 6 通道配色（同步至 OBS 源） */
  palette: CustomPalette;
  /** 全局文字比例微调 70 - 150 (%) */
  fontScale: number;
  /** 字体预设 */
  fontPreset: FontPresetId;
  /** 本机自定义字体名（如 得意黑、站酷快乐体） */
  customFontName: string;
  /** 上传到本机服务端的字体 URL (/api/font?v=...) */
  uploadedFontUrl: string;
  /** 已上传字体文件名 */
  uploadedFontFileName: string;
  /** 是否开启多巴胺多彩格（关闭时纯净跟随自定义卡片底色） */
  colorfulTiles: boolean;
  /** 半透明下的文字抗干扰强描边开关 */
  strongTextOutline: boolean;
  /** 是否在棋盘顶部显示礼物规则横幅 */
  showGiftRuleBar: boolean;
  /** 卡片内是否展示副标题（关闭时主标题撑满最大化） */
  showTileSubtitle: boolean;
  /** 是否显示正序走向箭头标识 */
  showDirectionArrows: boolean;
  /** 预览背景 */
  previewBackdrop: BackdropPreset;
  /** OBS 源是否显示玩家剩余次数榜 */
  showOverlayPlayerList: boolean;
  diceSides: 6 | 8 | 12;
  overflowRule: OverflowRule;
  allowChainEffects: boolean;
}

export interface EffectTraceItem {
  tileIndex: number;
  tileTitle: string;
  actionType: TileActionType;
  description: string;
  targetIndex: number;
}

export interface RollAnimationEvent {
  rollId: string;
  playerId: string;
  playerName: string;
  diceValue: number;
  diceSides: number;
  startPosition: number;
  /** 主移动逐格路径（不含起始点，包含主移动每一步的格子索引） */
  stepsPath: number[];
  /** 落点后触发的额外操作链轨迹 */
  effectTrace: EffectTraceItem[];
  finalPosition: number;
  lapsDelta: number;
  triggeredTileTitle: string;
  triggeredTileSubtitle?: string;
  timestamp: number;
  commandSource: string;
}

export interface ActivityLogItem {
  id: string;
  type: "roll" | "gift" | "system" | "effect";
  message: string;
  detail?: string;
  ts: number;
}

export interface GameState {
  tiles: BoardTile[];
  players: Player[];
  selectedPlayerId: string | null;
  giftRules: GiftRule[];
  appearance: AppearanceSettings;
  logs: ActivityLogItem[];
  lastRoll: RollAnimationEvent | null;
  updatedAt: number;
  configRevision?: number;
  sessionRevision?: number;
}

/** 模拟 Srelm v1 礼物事件载荷 */
export interface SrelmGiftEventInput {
  uid: number;
  uname: string;
  giftName: string;
  blindGiftName?: string;
  quantity: number;
  unitPrice?: number;
  avatarUrl?: string;
}
