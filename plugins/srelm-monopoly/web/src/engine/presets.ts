import type {
  AppearanceSettings,
  BoardTile,
  GameState,
  GiftRule,
  Player,
} from "../types/monopoly";
import { PALETTE_PRESETS } from "./themeEngine";

/** 创建纯矢量 SVG 头像数据 URI（零 Emoji，离线可用） */
function makeIllustratedAvatar(
  bg1: string,
  bg2: string,
  motif: "peach" | "pudding" | "soda",
): string {
  const inner =
    motif === "peach"
      ? `<circle cx="48" cy="54" r="21" fill="#ff7aa2"/><path d="M48 33c-8-10-20-6-18 6 6 2 13-1 18-6z" fill="#4ade80"/><path d="M48 33c8-10 20-6 18 6-6 2-13-1-18-6z" fill="#22c55e"/><circle cx="41" cy="49" r="4" fill="rgba(255,255,255,0.45)"/>`
      : motif === "pudding"
        ? `<path d="M27 64h42l-5-26c-2-7-7-10-16-10s-14 3-16 10l-5 26z" fill="#fde68a"/><path d="M32 38c2-7 7-10 16-10s14 3 16 10c-4 3-9 2-16 2s-12 1-16-2z" fill="#92400e"/><ellipse cx="48" cy="65" rx="24" ry="4" fill="rgba(255,255,255,0.55)"/>`
        : `<circle cx="38" cy="54" r="14" fill="rgba(255,255,255,0.5)" stroke="#ffffff" stroke-width="3"/><circle cx="58" cy="40" r="10" fill="rgba(255,255,255,0.55)" stroke="#ffffff" stroke-width="2.5"/><circle cx="56" cy="62" r="7" fill="rgba(255,255,255,0.6)"/>`;
  const svg = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 96 96"><defs><linearGradient id="g" x1="0" y1="0" x2="1" y2="1"><stop offset="0%" stop-color="${bg1}"/><stop offset="100%" stop-color="${bg2}"/></linearGradient></defs><rect width="96" height="96" rx="48" fill="url(#g)"/><circle cx="48" cy="48" r="44" fill="none" stroke="rgba(255,255,255,0.65)" stroke-width="4"/>${inner}</svg>`;
  return `data:image/svg+xml;utf8,${encodeURIComponent(svg)}`;
}

const FUN_TILE_POOL = [
  "撒娇八连",
  "对送礼观众深情即兴表白",
  "真心话",
  "含水读弹幕",
  "小狗叫*3",
  "唱征服",
  "深情朗读弹幕指定小作文",
  "哄睡服务*1",
  "深蹲*20",
  "指定更换直播间头像一天",
  "小猫叫",
  "认错八连",
  "闭麦纯享表情三分钟",
  "比心十连拍",
  "帮我赢一把PK",
  "陪看一场电影",
  "签绘壁纸一张",
  "专属文案语音包*1",
  "下次一定勒",
  "小丢脸一分钟",
  "呱呱呱*10",
  "对着镜头大喊我是猪",
  "清唱副歌一分钟",
  "谢谢投喂",
  "夸夸老板三十秒",
  "背诵九九乘法表",
  "喝一口柠檬水",
  "随机点歌一首",
  "双倍甜美微笑",
  "摇晃镜头三秒",
  "方言念弹幕五条",
  "戴猫耳一小时",
];

const PASTEL_COLORS = [
  "#f472b6",
  "#38bdf8",
  "#a78bfa",
  "#34d399",
  "#fbbf24",
  "#fb7185",
  "#60a5fa",
  "#818cf8",
];

function buildMultiRingPreset(count: number, prefix: string): BoardTile[] {
  return Array.from({ length: count }, (_, idx): BoardTile => {
    if (idx === 0) {
      return {
        id: `${prefix}-1`,
        title: "起点",
        subtitle: "过圈自动 +1 轮",
        badge: "START",
        tint: "#38bdf8",
        actionType: "none",
        isStart: true,
      };
    }
    if (idx === count - 1) {
      return {
        id: `${prefix}-${count}`,
        title: "终点大奖",
        subtitle: "超出终点回起点走下一轮",
        badge: "FINISH",
        tint: "#a855f7",
        actionType: "none",
        isFinish: true,
      };
    }

    // 规律分布 5 种额外操作机制
    const mod = idx % 11;
    if (mod === 3) {
      return {
        id: `${prefix}-${idx + 1}`,
        title: "加速气流",
        subtitle: "顺风前进 2 步",
        badge: "+2 步",
        tint: "#22c55e",
        actionType: "forward",
        actionSteps: 2,
      };
    }
    if (mod === 6) {
      return {
        id: `${prefix}-${idx + 1}`,
        title: "虫洞随机传送",
        subtitle: "随机传送到棋盘任意一格",
        badge: "传送",
        tint: "#a855f7",
        actionType: "random_teleport",
      };
    }
    if (mod === 8) {
      return {
        id: `${prefix}-${idx + 1}`,
        title: "香蕉皮后退",
        subtitle: "滑坡后退 3 步",
        badge: "-3 步",
        tint: "#ef4444",
        actionType: "backward",
        actionSteps: 3,
      };
    }
    if (idx === Math.floor(count * 0.45)) {
      return {
        id: `${prefix}-${idx + 1}`,
        title: "时空回溯",
        subtitle: "回到起点重新出发",
        badge: "回原点",
        tint: "#f43f5e",
        actionType: "back_to_start",
      };
    }
    if (idx === Math.floor(count * 0.78)) {
      return {
        id: `${prefix}-${idx + 1}`,
        title: "火箭直达",
        subtitle: "欧皇快车直接冲线",
        badge: "直达终点",
        tint: "#eab308",
        actionType: "goto_finish",
      };
    }

    const title = FUN_TILE_POOL[(idx * 3) % FUN_TILE_POOL.length];
    return {
      id: `${prefix}-${idx + 1}`,
      title,
      subtitle: "直播间趣味互动挑战",
      tint: PASTEL_COLORS[idx % PASTEL_COLORS.length],
      actionType: "none",
    };
  });
}

export const BOARD_PRESETS: Record<
  "compact12" | "standard20" | "dual36" | "max60",
  { label: string; description: string; tiles: BoardTile[] }
> = {
  compact12: {
    label: "12 格单圈",
    description: "超大字号高能精简布局",
    tiles: [
      { id: "c1", title: "起点", subtitle: "过圈 +1 轮", badge: "START", tint: "#38bdf8", actionType: "none", isStart: true },
      { id: "c2", title: "撒娇八连", subtitle: "软萌麦上互动", tint: "#f472b6", actionType: "none" },
      { id: "c3", title: "顺风冲刺", subtitle: "顺时针前进 2 步", badge: "+2 步", tint: "#22c55e", actionType: "forward", actionSteps: 2 },
      { id: "c4", title: "含水读三条弹幕", subtitle: "坚持 15 秒不喷水", tint: "#0ea5e9", actionType: "none" },
      { id: "c5", title: "任意门随机传送", subtitle: "随机传送到棋盘任意一格", badge: "传送", tint: "#a855f7", actionType: "random_teleport" },
      { id: "c6", title: "深蹲*20", tint: "#f59e0b", actionType: "none" },
      { id: "c7", title: "小狗叫", tint: "#eab308", actionType: "none" },
      { id: "c8", title: "香蕉皮倒退", subtitle: "后退 2 步", badge: "-2 步", tint: "#ef4444", actionType: "backward", actionSteps: 2 },
      { id: "c9", title: "清唱副歌一分钟", subtitle: "直播间观众现场点歌", tint: "#6366f1", actionType: "none" },
      { id: "c10", title: "火箭直达终点", subtitle: "欧皇快车直接冲线", badge: "直达", tint: "#f59e0b", actionType: "goto_finish" },
      { id: "c11", title: "时空回溯回原点", badge: "回原点", tint: "#f43f5e", actionType: "back_to_start" },
      { id: "c12", title: "终点", subtitle: "指定头像 / 全套福利", badge: "FINISH", tint: "#a855f7", actionType: "none", isFinish: true },
    ],
  },
  standard20: {
    label: "20 格单圈",
    description: "均衡单圈，含全部 5 类额外机制",
    tiles: [
      { id: "s1", title: "起点", subtitle: "快乐启程", badge: "START", tint: "#38bdf8", actionType: "none", isStart: true },
      { id: "s2", title: "撒娇八连", tint: "#f472b6", actionType: "none" },
      { id: "s3", title: "对送礼观众深情即兴表白", subtitle: "真诚营业 20 秒", tint: "#ec4899", actionType: "none" },
      { id: "s4", title: "加速气流", subtitle: "前进 2 步", badge: "前进 2", tint: "#22c55e", actionType: "forward", actionSteps: 2 },
      { id: "s5", title: "真心话", tint: "#0ea5e9", actionType: "none" },
      { id: "s6", title: "含水读弹幕", subtitle: "含水坚持 15 秒", tint: "#0284c7", actionType: "none" },
      { id: "s7", title: "小狗叫*3", tint: "#eab308", actionType: "none" },
      { id: "s8", title: "虫洞随机传送到任意格子", subtitle: "触发瞬移", badge: "随机传送", tint: "#a855f7", actionType: "random_teleport" },
      { id: "s9", title: "唱征服", tint: "#8b5cf6", actionType: "none" },
      { id: "s10", title: "踩空滑坡后退", subtitle: "后退 3 步", badge: "后退 3", tint: "#ef4444", actionType: "backward", actionSteps: 3 },
      { id: "s11", title: "哄睡服务*1", tint: "#6366f1", actionType: "none" },
      { id: "s12", title: "深情朗读弹幕指定小作文", subtitle: "带入感情一字不漏", tint: "#06b6d4", actionType: "none" },
      { id: "s13", title: "深蹲*20", tint: "#f59e0b", actionType: "none" },
      { id: "s14", title: "时空回溯", subtitle: "直接回到起点", badge: "回原点", tint: "#f43f5e", actionType: "back_to_start" },
      { id: "s15", title: "指定更换直播间头像一天", subtitle: "由投喂老板拍板", tint: "#f97316", actionType: "none" },
      { id: "s16", title: "小猫叫", tint: "#f472b6", actionType: "none" },
      { id: "s17", title: "火箭直达", subtitle: "直接飞向终点", badge: "直达终点", tint: "#eab308", actionType: "goto_finish" },
      { id: "s18", title: "认错八连", tint: "#fb7185", actionType: "none" },
      { id: "s19", title: "闭麦纯享表情三分钟", tint: "#64748b", actionType: "none" },
      { id: "s20", title: "终点", subtitle: "超出终点自动回起点继续", badge: "FINISH", tint: "#a855f7", actionType: "none", isFinish: true },
    ],
  },
  dual36: {
    label: "36 格双圈",
    description: "外圈顺时针拐入内圈，层次分明",
    tiles: buildMultiRingPreset(36, "dual36"),
  },
  max60: {
    label: "60 格满配双圈",
    description: "60 格上限满血双圈回字布局",
    tiles: buildMultiRingPreset(60, "max60"),
  },
};

export const DEFAULT_PLAYERS: Player[] = [
  {
    id: "p-10450385",
    uid: 10450385,
    name: "桃桃摩卡",
    avatarUrl: makeIllustratedAvatar("#ff9a9e", "#fecfef", "peach"),
    accentColor: "#f43f5e",
    position: 2,
    laps: 0,
    rollsLeft: 3,
    totalRolls: 2,
    lastGiftText: "心动盲盒 ×3",
    joinedAt: 1700000001000,
  },
  {
    id: "p-20881234",
    uid: 20881234,
    name: "星野布丁",
    avatarUrl: makeIllustratedAvatar("#a18cd1", "#fbc2eb", "pudding"),
    accentColor: "#8b5cf6",
    position: 2,
    laps: 1,
    rollsLeft: 2,
    totalRolls: 5,
    lastGiftText: "幸运盲盒 ×1",
    joinedAt: 1700000002000,
  },
  {
    id: "p-30991002",
    uid: 30991002,
    name: "云朵奶盖",
    accentColor: "#0ea5e9",
    position: 10,
    laps: 0,
    rollsLeft: 1,
    totalRolls: 1,
    lastGiftText: "小花花 ×1",
    joinedAt: 1700000003000,
  },
  {
    id: "p-40118899",
    uid: 40118899,
    name: "薄荷汽水",
    avatarUrl: makeIllustratedAvatar("#84fab0", "#8fd3f4", "soda"),
    accentColor: "#14b8a6",
    position: 15,
    laps: 0,
    rollsLeft: 0,
    totalRolls: 4,
    lastGiftText: "小花花 ×2",
    joinedAt: 1700000004000,
  },
];

export const DEFAULT_GIFT_RULES: GiftRule[] = [
  { id: "r1", matchType: "blindGiftName", giftName: "心动盲盒", rollsPerUnit: 1, enabled: true },
  { id: "r2", matchType: "blindGiftName", giftName: "幸运盲盒", rollsPerUnit: 2, enabled: true },
  { id: "r3", matchType: "giftName", giftName: "小花花", rollsPerUnit: 1, enabled: true },
  { id: "r4", matchType: "anyName", giftName: "比心", rollsPerUnit: 3, enabled: true },
];

export const DEFAULT_APPEARANCE: AppearanceSettings = {
  overlayOpacity: 86,
  backdropBlur: 8,
  uiStyle: "candy-pop",
  palettePreset: "strawberry-milk",
  palette: { ...PALETTE_PRESETS[0].palette },
  fontScale: 100,
  fontPreset: "yahei",
  customFontName: "",
  uploadedFontUrl: "",
  uploadedFontFileName: "",
  colorfulTiles: true,
  strongTextOutline: true,
  showGiftRuleBar: true,
  showTileSubtitle: false,
  showDirectionArrows: true,
  previewBackdrop: "vtuber",
  showOverlayPlayerList: true,
  diceSides: 6,
  overflowRule: "wrap_to_start",
  allowChainEffects: true,
};

export const TOUR_PREVIEW_DATA = {
  tiles: BOARD_PRESETS.standard20.tiles,
  players: DEFAULT_PLAYERS,
  giftRules: DEFAULT_GIFT_RULES,
  selectedPlayerId: DEFAULT_PLAYERS[0]?.id ?? null,
};

export function createInitialGameState(): GameState {
  return {
    tiles: [],
    players: [],
    selectedPlayerId: null,
    giftRules: [],
    appearance: { ...DEFAULT_APPEARANCE },
    logs: [],
    lastRoll: null,
    updatedAt: Date.now(),
  };
}
