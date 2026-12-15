import type {
  ActivityLogItem,
  BoardTile,
  EffectTraceItem,
  GameState,
  OverflowRule,
  Player,
  RollAnimationEvent,
  SrelmGiftEventInput,
  TileActionType,
} from "../types/monopoly";

const MAX_CHAIN_DEPTH = 3;

const ACCENT_PALETTE = [
  "#ff4d8d",
  "#7c5cff",
  "#0ea5e9",
  "#14b8a6",
  "#f59e0b",
  "#ec4899",
  "#6366f1",
  "#10b981",
];

export function pickAccentByUid(uid: number): string {
  const idx = Math.abs(uid) % ACCENT_PALETTE.length;
  return ACCENT_PALETTE[idx];
}

export function getActionLabel(actionType: TileActionType, steps = 1): string {
  switch (actionType) {
    case "random_teleport":
      return "随机传送";
    case "forward":
      return `前进 ${steps} 步`;
    case "backward":
      return `后退 ${steps} 步`;
    case "back_to_start":
      return "回到原点";
    case "goto_finish":
      return "直达终点";
    default:
      return "常规互动";
  }
}

function advanceIndex(
  from: number,
  steps: number,
  tileCount: number,
  overflowRule: OverflowRule,
): { path: number[]; finalIndex: number; lapsDelta: number } {
  const path: number[] = [];
  if (tileCount <= 1 || steps === 0) {
    return { path, finalIndex: from, lapsDelta: 0 };
  }

  let cur = from;
  let lapsDelta = 0;

  if (steps > 0) {
    let direction = 1;
    for (let s = 0; s < steps; s++) {
      if (overflowRule === "wrap_to_start") {
        const next = (cur + 1) % tileCount;
        if (next === 0) {
          lapsDelta += 1;
        }
        cur = next;
        path.push(cur);
      } else if (overflowRule === "stop_at_end") {
        if (cur < tileCount - 1) {
          cur += 1;
          path.push(cur);
        }
      } else {
        // bounce 反弹
        if (cur === tileCount - 1 && direction === 1) {
          direction = -1;
        } else if (cur === 0 && direction === -1) {
          direction = 1;
        }
        cur += direction;
        path.push(cur);
      }
    }
  } else {
    const backSteps = Math.abs(steps);
    for (let s = 0; s < backSteps; s++) {
      if (cur > 0) {
        cur -= 1;
        path.push(cur);
      }
    }
  }

  return { path, finalIndex: cur, lapsDelta };
}

function pickRandomOtherIndex(current: number, tileCount: number): number {
  if (tileCount <= 1) return 0;
  const candidates: number[] = [];
  for (let i = 0; i < tileCount; i++) {
    if (i !== current) candidates.push(i);
  }
  return candidates[Math.floor(Math.random() * candidates.length)];
}

export interface RollResolution {
  nextState: GameState;
  rollEvent: RollAnimationEvent;
}

export function resolveRollSequence(
  state: GameState,
  playerId: string,
  options?: {
    forcedDiceValue?: number;
    commandSource?: string;
    ignoreRemainingCheck?: boolean;
  },
): { error?: string; result?: RollResolution } {
  const tileCount = state.tiles.length;
  if (tileCount < 2) {
    return { error: "棋盘至少需要 2 个格子" };
  }

  const playerIdx = state.players.findIndex((p) => p.id === playerId);
  if (playerIdx === -1) {
    return { error: "未找到指定的参与玩家" };
  }

  const player = state.players[playerIdx];
  if (!options?.ignoreRemainingCheck && player.rollsLeft <= 0) {
    return { error: `${player.name} 当前剩余次数为 0，可通过送礼或 +1 按钮补充次数` };
  }

  const sides = state.appearance.diceSides;
  const diceValue =
    options?.forcedDiceValue && options.forcedDiceValue >= 1 && options.forcedDiceValue <= sides
      ? Math.floor(options.forcedDiceValue)
      : Math.floor(Math.random() * sides) + 1;

  const startPosition = Math.min(Math.max(0, player.position), tileCount - 1);
  const mainMove = advanceIndex(
    startPosition,
    diceValue,
    tileCount,
    state.appearance.overflowRule,
  );

  let currentPos = mainMove.finalIndex;
  let totalLapsDelta = mainMove.lapsDelta;
  const effectTrace: EffectTraceItem[] = [];

  // 结算格子额外操作（随机传送 / 前进 / 后退 / 回原点 / 直达终点）
  const maxDepth = state.appearance.allowChainEffects ? MAX_CHAIN_DEPTH : 1;
  for (let depth = 0; depth < maxDepth; depth++) {
    const landedTile: BoardTile = state.tiles[currentPos];
    if (!landedTile || landedTile.actionType === "none") {
      break;
    }

    let nextPos = currentPos;
    let desc = "";
    const steps = Math.max(1, landedTile.actionSteps ?? 1);

    switch (landedTile.actionType) {
      case "random_teleport": {
        nextPos = pickRandomOtherIndex(currentPos, tileCount);
        const targetTile = state.tiles[nextPos];
        desc = `随机传送至 #${nextPos + 1}「${targetTile?.title ?? ""}」`;
        break;
      }
      case "forward": {
        const res = advanceIndex(currentPos, steps, tileCount, state.appearance.overflowRule);
        nextPos = res.finalIndex;
        totalLapsDelta += res.lapsDelta;
        desc = `触发前进 ${steps} 步 → 到达 #${nextPos + 1}「${state.tiles[nextPos]?.title ?? ""}」`;
        break;
      }
      case "backward": {
        const res = advanceIndex(currentPos, -steps, tileCount, state.appearance.overflowRule);
        nextPos = res.finalIndex;
        desc = `触发后退 ${steps} 步 → 退至 #${nextPos + 1}「${state.tiles[nextPos]?.title ?? ""}」`;
        break;
      }
      case "back_to_start": {
        nextPos = 0;
        desc = `触发回到原点 → 返回 #1「${state.tiles[0]?.title ?? "起点"}」`;
        break;
      }
      case "goto_finish": {
        nextPos = tileCount - 1;
        desc = `触发直达终点 → 抵达 #${tileCount}「${state.tiles[tileCount - 1]?.title ?? "终点"}」`;
        break;
      }
    }

    effectTrace.push({
      tileIndex: currentPos,
      tileTitle: landedTile.title,
      actionType: landedTile.actionType,
      description: desc,
      targetIndex: nextPos,
    });

    if (nextPos === currentPos) {
      break;
    }
    currentPos = nextPos;
  }

  const finalTile = state.tiles[currentPos];
  const now = Date.now();
  const rollEvent: RollAnimationEvent = {
    rollId: `roll-${now}-${Math.random().toString(36).slice(2, 7)}`,
    playerId: player.id,
    playerName: player.name,
    diceValue,
    diceSides: sides,
    startPosition,
    stepsPath: mainMove.path,
    effectTrace,
    finalPosition: currentPos,
    lapsDelta: totalLapsDelta,
    triggeredTileTitle: finalTile.title,
    triggeredTileSubtitle: finalTile.subtitle,
    timestamp: now,
    commandSource: options?.commandSource ?? "主播手动触发",
  };

  const updatedPlayer: Player = {
    ...player,
    position: currentPos,
    laps: player.laps + totalLapsDelta,
    rollsLeft: options?.ignoreRemainingCheck ? player.rollsLeft : Math.max(0, player.rollsLeft - 1),
    totalRolls: player.totalRolls + 1,
  };

  const nextPlayers = state.players.map((p, i) => (i === playerIdx ? updatedPlayer : p));
  const effectSummary =
    effectTrace.length > 0
      ? `（${effectTrace.map((e) => e.description).join("；")}）`
      : "";

  const rollLogItem: ActivityLogItem = {
    id: `log-${now}`,
    type: effectTrace.length > 0 ? "effect" : "roll",
    message: `${player.name} 掷出 ${diceValue} 点，落在 #${currentPos + 1}「${finalTile.title}」`,
    detail: `${rollEvent.commandSource}${effectSummary}${totalLapsDelta > 0 ? ` · 圈数 +${totalLapsDelta}` : ""}`,
    ts: now,
  };
  const newLogs: ActivityLogItem[] = [rollLogItem, ...state.logs].slice(0, 60);

  return {
    result: {
      nextState: {
        ...state,
        players: nextPlayers,
        selectedPlayerId: player.id,
        logs: newLogs,
        lastRoll: rollEvent,
        updatedAt: now,
      },
      rollEvent,
    },
  };
}

export function applySrelmGiftEvent(
  state: GameState,
  ev: SrelmGiftEventInput,
): { nextState: GameState; matched: boolean; addedRolls: number; player: Player } {
  const quantity = Math.max(1, Math.floor(ev.quantity || 1));
  const matchedRule = state.giftRules.find((rule) => {
    if (!rule.enabled) return false;
    const needle = rule.giftName.trim();
    if (!needle) return false;
    if (rule.matchType === "blindGiftName") {
      return ev.blindGiftName === needle;
    }
    if (rule.matchType === "giftName") {
      return ev.giftName === needle;
    }
    return ev.giftName === needle || ev.blindGiftName === needle;
  });

  const addedRolls = matchedRule ? matchedRule.rollsPerUnit * quantity : 0;
  const now = Date.now();
  const giftLabel = ev.blindGiftName
    ? `${ev.blindGiftName}(${ev.giftName}) ×${quantity}`
    : `${ev.giftName} ×${quantity}`;

  const existingIdx = state.players.findIndex(
    (p) => p.uid === ev.uid || p.name === ev.uname,
  );

  let targetPlayer: Player;
  let nextPlayers: Player[];

  if (existingIdx >= 0) {
    const existing = state.players[existingIdx];
    targetPlayer = {
      ...existing,
      name: ev.uname || existing.name,
      avatarUrl: ev.avatarUrl || existing.avatarUrl,
      rollsLeft: existing.rollsLeft + addedRolls,
      lastGiftText: giftLabel,
    };
    nextPlayers = state.players.map((p, i) => (i === existingIdx ? targetPlayer : p));
  } else {
    targetPlayer = {
      id: `p-${ev.uid}`,
      uid: ev.uid,
      name: ev.uname,
      avatarUrl: ev.avatarUrl,
      accentColor: pickAccentByUid(ev.uid),
      position: 0,
      laps: 0,
      rollsLeft: addedRolls,
      totalRolls: 0,
      lastGiftText: giftLabel,
      joinedAt: now,
    };
    nextPlayers = [...state.players, targetPlayer];
  }

  const newLog: ActivityLogItem = {
    id: `log-gift-${now}-${Math.random().toString(36).slice(2, 6)}`,
    type: "gift",
    message: matchedRule
      ? `${targetPlayer.name} 赠送 ${giftLabel} → 摇骰次数 +${addedRolls}`
      : `${targetPlayer.name} 赠送 ${giftLabel}（未命中加次规则，已入场存档）`,
    detail: `UID: ${targetPlayer.uid} · 当前剩余 ${targetPlayer.rollsLeft} 次`,
    ts: now,
  };

  return {
    matched: Boolean(matchedRule),
    addedRolls,
    player: targetPlayer,
    nextState: {
      ...state,
      players: nextPlayers,
      selectedPlayerId: state.selectedPlayerId ?? targetPlayer.id,
      logs: [newLog, ...state.logs].slice(0, 60),
      updatedAt: now,
    },
  };
}

export interface ParsedCommand {
  ok: boolean;
  playerId?: string;
  forcedDice?: number;
  error?: string;
}

/**
 * 解析指令输入，例如：
 * - !roll
 * - !摇骰子 桃桃摩卡
 * - !roll 星野布丁 4
 */
export function parseRollCommand(
  raw: string,
  players: Player[],
  selectedPlayerId: string | null,
  diceSides: number,
): ParsedCommand {
  const trimmed = raw.trim();
  if (!trimmed) {
    return { ok: false, error: "请输入指令，例如 !roll 或 !摇骰子 桃桃摩卡 4" };
  }

  const parts = trimmed.split(/\s+/);
  const head = parts[0].toLowerCase();
  if (head !== "!roll" && head !== "/roll" && head !== "!摇骰子" && head !== "/摇骰子") {
    return { ok: false, error: "未知指令前缀，支持 !roll / !摇骰子" };
  }

  if (parts.length === 1) {
    if (!selectedPlayerId) {
      return { ok: false, error: "请先在列表选择一名玩家，或在指令后附带玩家名" };
    }
    return { ok: true, playerId: selectedPlayerId };
  }

  // 检查最后一个参数是否为指定点数
  let forcedDice: number | undefined;
  let nameTokens = parts.slice(1);
  const lastToken = nameTokens[nameTokens.length - 1];
  if (/^\d+$/.test(lastToken)) {
    const parsedNum = Number(lastToken);
    if (parsedNum >= 1 && parsedNum <= diceSides) {
      forcedDice = parsedNum;
      nameTokens = nameTokens.slice(0, -1);
    } else if (nameTokens.length > 1) {
      return { ok: false, error: `指定点数需在 1 ~ ${diceSides} 之间` };
    }
  }

  if (nameTokens.length === 0) {
    if (!selectedPlayerId) {
      return { ok: false, error: "未指定玩家且当前无选中玩家" };
    }
    return { ok: true, playerId: selectedPlayerId, forcedDice };
  }

  const query = nameTokens.join(" ").toLowerCase();
  const matched =
    players.find((p) => p.name.toLowerCase() === query) ||
    players.find((p) => p.name.toLowerCase().includes(query)) ||
    players.find((p) => String(p.uid) === query);

  if (!matched) {
    return { ok: false, error: `未找到名称或 UID 匹配「${nameTokens.join(" ")}」的玩家` };
  }

  return { ok: true, playerId: matched.id, forcedDice };
}
