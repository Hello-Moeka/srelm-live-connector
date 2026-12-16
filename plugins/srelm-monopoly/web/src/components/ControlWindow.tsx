import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import {
  Copy,
  Dices,
  ExternalLink,
  FileText,
  HelpCircle,
  ListPlus,
  Palette,
  Plus,
  RefreshCw,
  RotateCcw,
  Send,
  Trash2,
  Type,
  Upload,
  UserPlus,
} from "lucide-react";
import {
  getActionLabel,
  parseRollCommand,
  pickAccentByUid,
  resolveRollSequence,
} from "../engine/gameLogic";
import { BOARD_PRESETS, createInitialGameState, TOUR_PREVIEW_DATA } from "../engine/presets";
import { CrossWindowSync, loadPersistedState } from "../engine/syncChannel";
import {
  buildSurfaceCssVars,
  FONT_PRESETS,
  isValidHex,
  PALETTE_PRESETS,
  syncUploadedFontFace,
  UI_STYLE_LIST,
} from "../engine/themeEngine";
import type {
  BackdropPreset,
  BoardTile,
  CustomPalette,
  FontPresetId,
  GameState,
  GiftMatchType,
  GiftRule,
  OverflowRule,
  Player,
  RollAnimationEvent,
  TileActionType,
  UIStyleId,
} from "../types/monopoly";
import { BackdropCanvas } from "./BackdropCanvas";
import { MonopolyBoard } from "./MonopolyBoard";
import { OnboardingTour } from "./OnboardingTour";
import { PlayerAvatarToken } from "./PlayerAvatarToken";
import { PlayerQueuePanel } from "./PlayerQueuePanel";
import { TileEditorModal } from "./TileEditorModal";
import { BoltEffectIcon, PartyCircusIcon, TargetHintIcon } from "./ui/PartyIcons";
import {
  StudioButton,
  StudioDialog,
  StudioInput,
  StudioModal,
  StudioSegmented,
  StudioSelect,
  StudioSlider,
  StudioStepper,
  StudioSwitch,
} from "./ui/StudioControls";

type ControlTab = "play" | "board" | "gifts" | "appearance";

const ONBOARDING_STORAGE_KEY = "srelm-monopoly-onboarding-v2";

const BULK_TILE_TINTS = [
  "#38bdf8",
  "#f472b6",
  "#fb7185",
  "#22c55e",
  "#a855f7",
  "#f59e0b",
  "#06b6d4",
  "#ec4899",
  "#8b5cf6",
  "#14b8a6",
  "#f97316",
  "#6366f1",
];

function parseBulkLinesToTiles(
  rawText: string,
  options: { markStartFinish: boolean; startIndexOffset?: number },
): BoardTile[] {
  const lines = rawText
    .split(/\r?\n/)
    .map((line) => line.trim())
    .filter(Boolean);

  const offset = options.startIndexOffset ?? 0;
  const now = Date.now();

  const tiles: BoardTile[] = lines.map((line, idx) => {
    const sepMatch = line.match(/[|｜]/);
    let title = line;
    let extra = "";
    if (sepMatch && sepMatch.index !== undefined) {
      title = line.slice(0, sepMatch.index).trim();
      extra = line.slice(sepMatch.index + 1).trim();
    }
    if (!title) title = `格子 #${offset + idx + 1}`;

    let actionType: TileActionType = "none";
    let actionSteps: number | undefined;
    let subtitle: string | undefined;

    if (extra) {
      const fwdMatch = extra.match(/^(?:前进|\+)\s*(\d+)\s*步?$/);
      const bwdMatch = extra.match(/^(?:后退|-)\s*(\d+)\s*步?$/);
      if (fwdMatch) {
        actionType = "forward";
        actionSteps = Math.max(1, Math.min(12, Number(fwdMatch[1]) || 1));
      } else if (bwdMatch) {
        actionType = "backward";
        actionSteps = Math.max(1, Math.min(12, Number(bwdMatch[1]) || 1));
      } else if (/^(?:随机传送|传送)$/.test(extra)) {
        actionType = "random_teleport";
      } else if (/^(?:回原点|回起点)$/.test(extra)) {
        actionType = "back_to_start";
      } else if (/^(?:直达终点|终点直达)$/.test(extra)) {
        actionType = "goto_finish";
      } else {
        subtitle = extra;
      }
    }

    const tint = BULK_TILE_TINTS[(idx + offset) % BULK_TILE_TINTS.length];
    return {
      id: `t-bulk-${now}-${offset + idx}`,
      title,
      subtitle,
      tint,
      actionType,
      actionSteps,
    };
  });

  if (options.markStartFinish && tiles.length > 0) {
    if (tiles[0].actionType === "none") {
      tiles[0].isStart = true;
      tiles[0].badge = "START";
    }
    if (tiles.length >= 2) {
      const last = tiles[tiles.length - 1];
      if (last.actionType === "none") {
        last.isFinish = true;
        last.badge = "FINISH";
      }
    }
  }

  return tiles;
}

function exportTilesToBulkText(tiles: BoardTile[]): string {
  return tiles
    .map((t) => {
      if (t.actionType === "forward") {
        return `${t.title} | 前进${t.actionSteps ?? 2}`;
      }
      if (t.actionType === "backward") {
        return `${t.title} | 后退${t.actionSteps ?? 2}`;
      }
      if (t.actionType === "random_teleport") {
        return `${t.title} | 随机传送`;
      }
      if (t.actionType === "back_to_start") {
        return `${t.title} | 回原点`;
      }
      if (t.actionType === "goto_finish") {
        return `${t.title} | 直达终点`;
      }
      return t.title;
    })
    .join("\n");
}

function mergeIncomingState(
  prev: GameState,
  incoming: GameState,
  keepLocalConfig: boolean,
  keepLocalSession = false,
): GameState {
  if (!keepLocalConfig && !keepLocalSession) {
    return incoming;
  }
  return {
    ...incoming,
    ...(keepLocalConfig
      ? {
          tiles: prev.tiles,
          giftRules: prev.giftRules,
          appearance: prev.appearance,
          configRevision: Math.max(incoming.configRevision ?? 0, prev.configRevision ?? 0),
        }
      : {}),
    ...(keepLocalSession
      ? {
          players: prev.players,
          selectedPlayerId: prev.selectedPlayerId,
          logs: prev.logs,
          lastRoll: prev.lastRoll,
          sessionRevision: Math.max(incoming.sessionRevision ?? 0, prev.sessionRevision ?? 0),
        }
      : {}),
  };
}

export function ControlWindow() {
  const [state, setState] = useState<GameState>(() => loadPersistedState());
  const [activeTab, setActiveTab] = useState<ControlTab>("play");
  const [activeRoll, setActiveRoll] = useState<RollAnimationEvent | null>(null);

  const [commandInput, setCommandInput] = useState("");
  const [statusBanner, setStatusBanner] = useState<string | null>(null);

  const [editingTileIdx, setEditingTileIdx] = useState<number | null>(null);
  const [tileModalOpen, setTileModalOpen] = useState(false);

  const [resetDialogOpen, setResetDialogOpen] = useState(false);
  const [addPlayerOpen, setAddPlayerOpen] = useState(false);
  const [newPlayerName, setNewPlayerName] = useState("");
  const [newPlayerAvatar, setNewPlayerAvatar] = useState("");
  const [newPlayerRolls, setNewPlayerRolls] = useState(2);

  const [newRuleGiftName, setNewRuleGiftName] = useState("");
  const [newRuleMatchType, setNewRuleMatchType] = useState<GiftMatchType>("anyName");
  const [newRuleRolls, setNewRuleRolls] = useState(1);

  const [hexDrafts, setHexDrafts] = useState<CustomPalette>(() => state.appearance.palette);
  const [connectedClients, setConnectedClients] = useState(1);
  const [uploadingFont, setUploadingFont] = useState(false);
  const [systemFonts, setSystemFonts] = useState<string[]>([]);
  const [loadingFonts, setLoadingFonts] = useState(false);
  const [fontSearch, setFontSearch] = useState("");
  const [bulkTilesText, setBulkTilesText] = useState("");
  const [tourOpen, setTourOpen] = useState(false);

  const fontFileInputRef = useRef<HTMLInputElement | null>(null);
  const syncRef = useRef<CrossWindowSync | null>(null);
  const rollSubmittingRef = useRef(false);
  const seenRollIdsRef = useRef<Set<string>>(new Set());
  const stateRef = useRef(state);
  stateRef.current = state;

  useEffect(() => {
    setHexDrafts(state.appearance.palette);
  }, [state.appearance.palette]);

  useEffect(() => {
    const sync = new CrossWindowSync(
      "control",
      (msg) => {
        if (msg.type === "REQUEST_SYNC") {
          sync.replyLocalSync(stateRef.current);
        } else if (msg.type === "STATE_SYNC") {
          const keepLocalConfig =
            Boolean(sync.hasPendingConfigSync()) && !msg.conflict;
          const keepLocalSession =
            Boolean(sync.hasPendingSessionSync()) && !msg.conflict;
          setState((prev) =>
            mergeIncomingState(prev, msg.state, keepLocalConfig, keepLocalSession),
          );
          if (msg.conflict) {
            setStatusBanner("检测到新的直播间状态，已同步最新数据");
          }
          if (typeof msg.clients === "number") {
            setConnectedClients(msg.clients);
          }
        } else if (msg.type === "ROLL_TRIGGER") {
          const keepLocalConfig = Boolean(sync.hasPendingConfigSync());
          const keepLocalSession = Boolean(sync.hasPendingSessionSync());
          setState((prev) =>
            mergeIncomingState(prev, msg.state, keepLocalConfig, keepLocalSession),
          );
          const rollId = msg.rollEvent?.rollId;
          if (rollId && seenRollIdsRef.current.has(rollId)) {
            return;
          }
          if (rollId) {
            seenRollIdsRef.current.add(rollId);
            if (seenRollIdsRef.current.size > 128) {
              const first = seenRollIdsRef.current.values().next().value;
              if (first) seenRollIdsRef.current.delete(first);
            }
          }
          setActiveRoll(msg.rollEvent);
          if (typeof msg.clients === "number") {
            setConnectedClients(msg.clients);
          }
        } else if (msg.type === "CLIENTS_COUNT") {
          setConnectedClients(msg.clients);
        }
      },
      stateRef.current,
    );
    syncRef.current = sync;
    return () => sync.close();
  }, []);

  useEffect(() => {
    document.documentElement.setAttribute("data-ui-style", state.appearance.uiStyle);
  }, [state.appearance.uiStyle]);

  useEffect(() => {
    syncUploadedFontFace(state.appearance.uploadedFontUrl);
  }, [state.appearance.uploadedFontUrl]);

  const fetchSystemFonts = useCallback(async (refresh = false) => {
    setLoadingFonts(true);
    try {
      const res = await fetch(
        `/api/system-fonts${refresh ? "?refresh=1" : ""}`,
        { cache: "no-store" },
      );
      if (!res.ok) return;
      const data = (await res.json()) as {
        ok?: boolean;
        fonts?: string[];
      };
      if (data.ok && Array.isArray(data.fonts)) {
        setSystemFonts(data.fonts);
      }
    } catch {
      // ignore offline or unsupported environment
    } finally {
      setLoadingFonts(false);
    }
  }, []);

  useEffect(() => {
    void fetchSystemFonts(false);
  }, [fetchSystemFonts]);

  useEffect(() => {
    try {
      const seen = window.localStorage.getItem(ONBOARDING_STORAGE_KEY);
      if (!seen) {
        const id = window.setTimeout(() => setTourOpen(true), 450);
        return () => window.clearTimeout(id);
      }
    } catch {
      // ignore storage failure
    }
  }, []);

  const handleCloseTour = useCallback(() => {
    setTourOpen(false);
    try {
      window.localStorage.setItem(ONBOARDING_STORAGE_KEY, "done");
    } catch {
      // ignore storage failure
    }
  }, []);

  const filteredSystemFonts = useMemo(() => {
    const q = fontSearch.trim().toLowerCase();
    if (!q) return systemFonts;
    return systemFonts.filter((name) => name.toLowerCase().includes(q));
  }, [systemFonts, fontSearch]);

  const bulkLineCount = useMemo(
    () =>
      bulkTilesText
        .split(/\r?\n/)
        .map((line) => line.trim())
        .filter(Boolean).length,
    [bulkTilesText],
  );

  const updateAndSync = useCallback(
    (
      updater: (prev: GameState) => GameState,
      scope: "auto" | "config" | "session" | "all" = "auto",
    ) => {
      setState((prev) => {
        const next = updater(prev);
        const configChanged =
          next.tiles !== prev.tiles ||
          next.giftRules !== prev.giftRules ||
          next.appearance !== prev.appearance;
        const sessionChanged =
          next.players !== prev.players ||
          next.selectedPlayerId !== prev.selectedPlayerId ||
          next.logs !== prev.logs ||
          next.lastRoll !== prev.lastRoll;

        const targetScope =
          scope !== "auto"
            ? scope
            : configChanged && sessionChanged
              ? "all"
              : configChanged
                ? "config"
                : sessionChanged
                  ? "session"
                  : "all";

        if (targetScope === "config") {
          syncRef.current?.broadcastConfig(next);
        } else if (targetScope === "session") {
          syncRef.current?.broadcastSession(next);
        } else {
          syncRef.current?.broadcastFullState(next, false);
        }
        return next;
      });
    },
    [],
  );

  const flashBanner = useCallback((msg: string) => {
    setStatusBanner(msg);
  }, []);

  const handleBulkReplace = () => {
    const parsedAll = parseBulkLinesToTiles(bulkTilesText, { markStartFinish: false });
    if (parsedAll.length < 4) {
      flashBanner("快速替换至少需要输入 4 行（最少 4 格）");
      return;
    }
    const truncated = parsedAll.length > 60;
    const trimmedRaw = bulkTilesText
      .split(/\r?\n/)
      .map((l) => l.trim())
      .filter(Boolean)
      .slice(0, 60)
      .join("\n");
    const nextTiles = parseBulkLinesToTiles(trimmedRaw, { markStartFinish: true });

    updateAndSync(
      (prev) => ({
        ...prev,
        tiles: nextTiles,
        players: prev.players.map((p) => ({
          ...p,
          position: Math.min(p.position, nextTiles.length - 1),
        })),
      }),
      "config",
    );
    flashBanner(
      `已快速生成 ${nextTiles.length} 个格子并同步 OBS${
        truncated ? "（已自动截取前 60 格）" : ""
      }`,
    );
  };

  const handleBulkAppend = () => {
    const remain = Math.max(0, 60 - state.tiles.length);
    if (remain === 0) {
      flashBanner("已达到 60 格上限，无法继续追加");
      return;
    }
    const rawLines = bulkTilesText
      .split(/\r?\n/)
      .map((l) => l.trim())
      .filter(Boolean);
    if (rawLines.length === 0) {
      flashBanner("请先在文本框内输入需要追加的格子行");
      return;
    }
    const truncated = rawLines.length > remain;
    const added = parseBulkLinesToTiles(rawLines.slice(0, remain).join("\n"), {
      markStartFinish: false,
      startIndexOffset: state.tiles.length,
    });

    let totalCount = state.tiles.length;
    updateAndSync((prev) => {
      const cleanedPrev = prev.tiles.map((t) =>
        t.isFinish
          ? {
              ...t,
              isFinish: false,
              badge: t.badge === "FINISH" ? undefined : t.badge,
            }
          : t,
      );
      const merged = [...cleanedPrev, ...added];
      if (merged.length >= 2) {
        const last = merged[merged.length - 1];
        if (last.actionType === "none") {
          merged[merged.length - 1] = {
            ...last,
            isFinish: true,
            badge: last.badge || "FINISH",
          };
        }
      }
      totalCount = merged.length;
      return {
        ...prev,
        tiles: merged,
      };
    });
    flashBanner(
      `已追加 ${added.length} 个格子（当前共 ${totalCount} 格）并同步 OBS${
        truncated ? "（超出 60 格部分已略去）" : ""
      }`,
    );
  };

  const handleLoadCurrentToBulk = () => {
    setBulkTilesText(exportTilesToBulkText(state.tiles));
    flashBanner(`已导入当前 ${state.tiles.length} 个格子，可直接批量修改或调序`);
  };

  const triggerRollForPlayer = useCallback(
    async (
      playerId: string,
      opts?: { forcedDice?: number; commandSource?: string; ignoreRemaining?: boolean },
    ) => {
      if (activeRoll || rollSubmittingRef.current) {
        flashBanner("骰子正在旋转动画中，请稍候…");
        return;
      }
      const res = resolveRollSequence(stateRef.current, playerId, {
        forcedDiceValue: opts?.forcedDice,
        commandSource: opts?.commandSource,
        ignoreRemainingCheck: opts?.ignoreRemaining,
      });
      if (res.error || !res.result) {
        flashBanner(res.error ?? "摇骰失败");
        return;
      }
      const { nextState, rollEvent } = res.result;
      rollSubmittingRef.current = true;
      try {
        const syncRes = syncRef.current
          ? await syncRef.current.broadcastRoll(nextState, rollEvent)
          : { ok: true, state: nextState };
        if (syncRes.conflict && syncRes.state) {
          const latest = syncRes.state;
          setState((prev) =>
            mergeIncomingState(
              prev,
              latest,
              Boolean(syncRef.current?.hasPendingConfigSync()),
            ),
          );
          flashBanner("检测到新的直播间礼物状态，已自动同步最新次数，请重试摇骰");
          return;
        }
        if (!syncRes.ok) {
          flashBanner("摇骰同步失败，请稍后重试");
          return;
        }
        const committed = syncRes.state ?? nextState;
        seenRollIdsRef.current.add(rollEvent.rollId);
        setState((prev) =>
          mergeIncomingState(
            prev,
            committed,
            Boolean(syncRef.current?.hasPendingConfigSync()),
            Boolean(syncRef.current?.hasPendingSessionSync()),
          ),
        );
        setActiveRoll(rollEvent);
        flashBanner(
          `已触发 ${rollEvent.playerName} 摇骰子 → ${rollEvent.diceValue} 点`,
        );
      } finally {
        rollSubmittingRef.current = false;
      }
    },
    [activeRoll, flashBanner],
  );

  const handleRunCommand = () => {
    const parsed = parseRollCommand(
      commandInput,
      state.players,
      state.selectedPlayerId,
      state.appearance.diceSides,
    );
    if (!parsed.ok || !parsed.playerId) {
      flashBanner(parsed.error ?? "指令解析失败");
      return;
    }
    triggerRollForPlayer(parsed.playerId, {
      forcedDice: parsed.forcedDice,
      commandSource: `指令触发 (${commandInput.trim()})`,
    });
  };

  const isPreviewTiles = tourOpen && state.tiles.length === 0;
  const isPreviewPlayers = tourOpen && state.players.length === 0;
  const isPreviewGifts = tourOpen && state.giftRules.length === 0;
  const isTourPreviewing = isPreviewTiles || isPreviewPlayers || isPreviewGifts;

  const displayTiles = isPreviewTiles ? TOUR_PREVIEW_DATA.tiles : state.tiles;
  const displayPlayers = isPreviewPlayers ? TOUR_PREVIEW_DATA.players : state.players;
  const displaySelectedPlayerId = isPreviewPlayers
    ? TOUR_PREVIEW_DATA.selectedPlayerId
    : state.selectedPlayerId;
  const displayGiftRules = isPreviewGifts ? TOUR_PREVIEW_DATA.giftRules : state.giftRules;

  const selectedPlayer = useMemo(
    () =>
      displayPlayers.find((p) => p.id === displaySelectedPlayerId) ??
      displayPlayers[0] ??
      null,
    [displayPlayers, displaySelectedPlayerId],
  );

  const obsOverlayUrl = useMemo(() => {
    if (typeof window === "undefined") return "http://localhost:5173/?mode=overlay";
    return `${window.location.origin}/?mode=overlay`;
  }, []);

  const copyObsUrl = async () => {
    try {
      await navigator.clipboard.writeText(obsOverlayUrl);
      flashBanner(`已复制 OBS 透明源地址：${obsOverlayUrl}`);
    } catch {
      flashBanner(`请手动复制地址：${obsOverlayUrl}`);
    }
  };

  const openObsWindow = () => {
    window.open(
      obsOverlayUrl,
      "srelm-monopoly-overlay",
      "width=1280,height=720,menubar=no,toolbar=no",
    );
  };

  const surfaceStyle = buildSurfaceCssVars(state.appearance);
  const fontScaleRatio = Math.min(1.5, Math.max(0.7, state.appearance.fontScale / 100));
  const fontSignature = `${state.appearance.fontPreset}:${state.appearance.customFontName}:${state.appearance.uploadedFontUrl}`;

  const handleUploadFontFile = async (file: File) => {
    if (file.size > 20 * 1024 * 1024) {
      flashBanner("字体文件不能超过 20 MB");
      return;
    }
    setUploadingFont(true);
    try {
      const buf = await file.arrayBuffer();
      const res = await fetch(`/api/font?name=${encodeURIComponent(file.name)}`, {
        method: "POST",
        headers: { "Content-Type": "application/octet-stream" },
        body: buf,
      });
      const data = (await res.json()) as {
        ok?: boolean;
        url?: string;
        fileName?: string;
        error?: string;
      };
      if (!res.ok || !data.ok || !data.url) {
        flashBanner(data.error ?? "字体上传失败");
        return;
      }
      updateAndSync((prev) => ({
        ...prev,
        appearance: {
          ...prev.appearance,
          fontPreset: "custom",
          uploadedFontUrl: data.url!,
          uploadedFontFileName: data.fileName ?? file.name,
        },
      }));
      flashBanner(`已上传字体「${file.name}」并同步至 OBS 源`);
    } catch {
      flashBanner("字体上传发生网络错误");
    } finally {
      setUploadingFont(false);
    }
  };

  const updateCustomPaletteField = (key: keyof CustomPalette, nextHex: string) => {
    setHexDrafts((prev) => ({ ...prev, [key]: nextHex }));
    if (isValidHex(nextHex)) {
      const normalized = nextHex.trim().toLowerCase();
      updateAndSync((prev) => ({
        ...prev,
        appearance: {
          ...prev.appearance,
          palettePreset: "custom",
          palette: {
            ...prev.appearance.palette,
            [key]: normalized,
          },
        },
      }));
    }
  };

  return (
    <div
      className="control-shell"
      data-ui-style={state.appearance.uiStyle}
      style={surfaceStyle}
    >
      <BackdropCanvas preset={state.appearance.previewBackdrop} />

      <header className="control-header">
        <div className="studio-topbar">
          <div>
            <div className="studio-topbar-title">
              <span style={{ display: "inline-flex", alignItems: "center", gap: 6 }}>
                <PartyCircusIcon size={19} />
                <span>派对直播大富翁</span>
              </span>
              <span className="party-pill-badge">主播控制台</span>
              <span
                style={{
                  fontSize: 11,
                  fontWeight: 800,
                  padding: "2px 9px",
                  borderRadius: 999,
                  background:
                    connectedClients >= 2
                      ? "rgba(22, 163, 74, 0.16)"
                      : "rgba(148, 163, 184, 0.2)",
                  color: connectedClients >= 2 ? "#15803d" : "var(--st-text-sub)",
                  border:
                    connectedClients >= 2
                      ? "1px solid rgba(22, 163, 74, 0.42)"
                      : "1px solid var(--st-control-border)",
                }}
                title="包含当前控制台和已添加的 OBS 直播画面"
              >
                {connectedClients >= 2
                  ? "● 直播画面已同步"
                  : "○ 等待添加直播画面"}
              </span>
            </div>
            <div className="studio-topbar-sub">
              最高 60 格（超过 24 格自动双圈）· 当前 {displayTiles.length} 格 ·{" "}
              {displayPlayers.length} 位玩家
            </div>
          </div>

          <div
            data-tour-id="obs-actions"
            style={{ display: "flex", alignItems: "center", gap: 8 }}
          >
            <StudioButton icon={<HelpCircle size={14} />} onClick={() => setTourOpen(true)}>
              使用引导
            </StudioButton>
            <StudioButton icon={<Copy size={14} />} onClick={copyObsUrl}>
              复制画面地址
            </StudioButton>
            <StudioButton
              variant="filled"
              icon={<ExternalLink size={14} />}
              onClick={openObsWindow}
            >
              预览直播画面
            </StudioButton>
            <StudioButton
              destructive
              icon={<RotateCcw size={14} />}
              onClick={() => setResetDialogOpen(true)}
            >
              重置
            </StudioButton>
          </div>
        </div>
      </header>

      <main className="control-workspace">
        <section className="stage-pane" data-tour-id="board-stage">
          <div className="stage-toolbar-strip">
            <div
              className="stage-status-pill"
              style={{ display: "inline-flex", alignItems: "center", gap: 6 }}
            >
              <TargetHintIcon size={14} />
              <span>
                {isTourPreviewing
                  ? "新手引导示例预览中（关闭引导后恢复空白配置）"
                  : statusBanner ?? "点击棋盘任意格子就能修改惩罚内容与步数机制"}
              </span>
            </div>

            <StudioSegmented
              aria-label="预览底图"
              size="sm"
              value={state.appearance.previewBackdrop}
              items={[
                { value: "vtuber", label: "甜酷直播" },
                { value: "game", label: "高彩游戏" },
                { value: "dark", label: "夜空底" },
                { value: "checker", label: "透明格" },
              ]}
              onValueChange={(val) =>
                updateAndSync((prev) => ({
                  ...prev,
                  appearance: {
                    ...prev.appearance,
                    previewBackdrop: val as BackdropPreset,
                  },
                }))
              }
            />
          </div>

          <MonopolyBoard
            tiles={displayTiles}
            players={displayPlayers}
            giftRules={displayGiftRules}
            showGiftRuleBar={state.appearance.showGiftRuleBar}
            showTileSubtitle={state.appearance.showTileSubtitle}
            showDirectionArrows={state.appearance.showDirectionArrows}
            colorfulTiles={state.appearance.colorfulTiles}
            strongTextOutline={state.appearance.strongTextOutline}
            fontScaleRatio={fontScaleRatio}
            fontSignature={fontSignature}
            selectedPlayerId={displaySelectedPlayerId}
            diceSides={state.appearance.diceSides}
            activeRoll={activeRoll}
            lastRoll={state.lastRoll}
            interactive
            onEmptySetupClick={() => setActiveTab("board")}
            onTileClick={(idx) => {
              if (isPreviewTiles) {
                flashBanner("当前为引导示例预览，关闭引导后即可自由编辑格子");
                return;
              }
              setEditingTileIdx(idx);
              setTileModalOpen(true);
            }}
            onTriggerRoll={() => {
              if (isPreviewPlayers || !selectedPlayer || state.players.length === 0) {
                flashBanner("当前为引导示例预览，关闭引导后即可开始互动摇骰");
                return;
              }
              triggerRollForPlayer(selectedPlayer.id, {
                commandSource: "主播点击中心骰子",
              });
            }}
            onAnimationComplete={() => setActiveRoll(null)}
          />
        </section>

        <aside className="sidebar-pane">
          <StudioSegmented
            aria-label="控制台模块"
            value={activeTab}
            items={[
              { value: "play", label: "摇骰操控" },
              { value: "board", label: "棋盘定制" },
              { value: "gifts", label: "礼物规则" },
              { value: "appearance", label: "界面外观" },
            ]}
            onValueChange={(v) => setActiveTab(v as ControlTab)}
          />

          <div className="sidebar-card">
            <div className="sidebar-scroll">
              {activeTab === "play" ? (
                <>
                  <div
                    data-tour-id="play-roll-card"
                    style={{
                      padding: 12,
                      borderRadius: 16,
                      background: "var(--st-accent-soft)",
                      border: "1.5px solid var(--st-accent)",
                      display: "flex",
                      flexDirection: "column",
                      gap: 10,
                    }}
                  >
                    <div className="row-between">
                      <div style={{ display: "flex", alignItems: "center", gap: 8 }}>
                        {selectedPlayer ? (
                          <PlayerAvatarToken player={selectedPlayer} size={34} />
                        ) : null}
                        <div>
                          <div style={{ fontSize: 14, fontWeight: 900 }}>
                            {selectedPlayer ? selectedPlayer.name : "暂无选中玩家"}
                          </div>
                          <div className="muted-note">
                            {selectedPlayer
                              ? `${
                                  displayTiles.length <= 0
                                    ? "待配置棋盘"
                                    : `当前第 #${Math.min(selectedPlayer.position + 1, displayTiles.length)} 格`
                                } · 剩余 ${selectedPlayer.rollsLeft} 次`
                              : "请在下方选择或添加玩家"}
                          </div>
                        </div>
                      </div>

                      <StudioButton
                        variant="filled"
                        icon={<Dices size={15} />}
                        loading={Boolean(activeRoll)}
                        disabled={
                          isPreviewPlayers || !selectedPlayer || selectedPlayer.rollsLeft <= 0
                        }
                        onClick={() => {
                          if (isPreviewPlayers || !selectedPlayer) return;
                          triggerRollForPlayer(selectedPlayer.id, {
                            commandSource: "主播面板摇骰",
                          });
                        }}
                      >
                        摇骰子
                      </StudioButton>
                    </div>
                  </div>

                  <div className="field-block">
                    <div className="field-label">
                      <span>快捷指令摇骰</span>
                      <span style={{ opacity: 0.7 }}>!摇骰子 昵称</span>
                    </div>
                    <div style={{ display: "flex", gap: 6 }}>
                      <div style={{ flex: 1 }}>
                        <StudioInput
                          aria-label="摇骰指令输入"
                          value={commandInput}
                          onValueChange={setCommandInput}
                          placeholder="!摇骰子 观众昵称"
                          onKeyDown={(e) => {
                            if (e.key === "Enter") handleRunCommand();
                          }}
                        />
                      </div>
                      <StudioButton
                        variant="filled"
                        icon={<Send size={13} />}
                        onClick={handleRunCommand}
                      >
                        执行
                      </StudioButton>
                    </div>
                  </div>

                  <div className="row-between">
                    <span style={{ fontSize: 13, fontWeight: 800 }}>
                      参与玩家与剩余次数（{displayPlayers.length}）
                    </span>
                    <StudioButton
                      size="sm"
                      icon={<UserPlus size={13} />}
                      onClick={() => setAddPlayerOpen(true)}
                    >
                      新增玩家
                    </StudioButton>
                  </div>

                  <PlayerQueuePanel
                    players={displayPlayers}
                    selectedPlayerId={displaySelectedPlayerId}
                    tileCount={displayTiles.length}
                    mode="control"
                    isRolling={Boolean(activeRoll)}
                    onSelectPlayer={(pid) => {
                      if (isPreviewPlayers) return;
                      updateAndSync((prev) => ({ ...prev, selectedPlayerId: pid }));
                    }}
                    onAdjustRolls={(pid, delta) => {
                      if (isPreviewPlayers) return;
                      updateAndSync((prev) => ({
                        ...prev,
                        players: prev.players.map((p) =>
                          p.id === pid
                            ? { ...p, rollsLeft: Math.max(0, p.rollsLeft + delta) }
                            : p,
                        ),
                      }));
                    }}
                    onRollPlayer={(pid) => {
                      if (isPreviewPlayers) return;
                      triggerRollForPlayer(pid, {
                        commandSource: "列表快捷摇骰",
                      });
                    }}
                  />

                  <div className="field-block">
                    <span className="field-label">实时播报记录</span>
                    {state.logs.length === 0 ? (
                      <div className="empty-list-hint">
                        暂无记录，开始摇骰后将在此实时显示
                      </div>
                    ) : (
                      <div style={{ display: "flex", flexDirection: "column", gap: 6 }}>
                        {state.logs.slice(0, 6).map((item) => (
                          <div
                            key={item.id}
                            style={{
                              padding: "7px 10px",
                              borderRadius: 12,
                              fontSize: 11,
                              background: "rgba(var(--st-card-rgb), 0.78)",
                              border: "1px solid var(--st-control-border)",
                            }}
                          >
                            <div style={{ fontWeight: 800 }}>{item.message}</div>
                            {item.detail ? (
                              <div className="muted-note" style={{ marginTop: 2 }}>
                                {item.detail}
                              </div>
                            ) : null}
                          </div>
                        ))}
                      </div>
                    )}
                  </div>
                </>
              ) : null}

              {activeTab === "board" ? (
                <>
                  <div className="field-block">
                    <span className="field-label">
                      常用格子数量（最多 60 格，超过 24 格自动排双圈）
                    </span>
                    <div className="row-wrap">
                      {(Object.keys(BOARD_PRESETS) as Array<keyof typeof BOARD_PRESETS>).map(
                        (key) => (
                          <StudioButton
                            key={key}
                            size="sm"
                            variant={
                              state.tiles.length === BOARD_PRESETS[key].tiles.length
                                ? "filled"
                                : "default"
                            }
                            onClick={() => {
                              const preset = BOARD_PRESETS[key];
                              updateAndSync(
                                (prev) => ({
                                  ...prev,
                                  tiles: preset.tiles.map((t) => ({ ...t })),
                                  players: prev.players.map((p) => ({
                                    ...p,
                                    position: Math.min(p.position, preset.tiles.length - 1),
                                  })),
                                }),
                                "config",
                              );
                              flashBanner(`已切换至「${preset.label}」`);
                            }}
                          >
                            {BOARD_PRESETS[key].label}
                          </StudioButton>
                        ),
                      )}
                    </div>
                  </div>

                  <div
                    data-tour-id="board-bulk-box"
                    className="field-block"
                    style={{
                      padding: 10,
                      borderRadius: 14,
                      background: "var(--st-accent-soft)",
                      border: "1px solid var(--st-control-border)",
                      gap: 7,
                    }}
                  >
                    <div className="field-label">
                      <span style={{ display: "inline-flex", alignItems: "center", gap: 4 }}>
                        <ListPlus size={13} />
                        快速录入格子（每行一格）
                      </span>
                      <span>
                        已输入 {bulkLineCount} 行
                        {bulkLineCount > 60 ? "（最多取前 60 格）" : ""}
                      </span>
                    </div>

                    <textarea
                      className="st-textarea"
                      aria-label="快速批量录入格子"
                      value={bulkTilesText}
                      onChange={(e) => setBulkTilesText(e.target.value)}
                      placeholder={
                        "每行输入一个格子选项，例如：\n起点\n撒娇八连\n含水读弹幕\n加速气流 | 前进2\n踩到香蕉皮 | 后退3\n虫洞瞬移 | 随机传送\n终点大奖"
                      }
                    />

                    <div className="muted-note">
                      直接每行写名称即可；可选在末尾加「| 前进2 / 后退3 / 随机传送 / 回原点 / 直达终点」快捷配置机制
                    </div>

                    <div className="row-wrap">
                      <StudioButton
                        size="sm"
                        variant="filled"
                        disabled={bulkLineCount === 0}
                        onClick={handleBulkReplace}
                      >
                        一键替换全部
                      </StudioButton>
                      <StudioButton
                        size="sm"
                        disabled={bulkLineCount === 0 || state.tiles.length >= 60}
                        onClick={handleBulkAppend}
                      >
                        追加到末尾
                      </StudioButton>
                      <StudioButton
                        size="sm"
                        icon={<FileText size={12} />}
                        onClick={handleLoadCurrentToBulk}
                      >
                        导入当前格子
                      </StudioButton>
                      <StudioButton
                        size="sm"
                        variant="ghost"
                        disabled={!bulkTilesText}
                        onClick={() => setBulkTilesText("")}
                      >
                        清空
                      </StudioButton>
                    </div>
                  </div>

                  <div className="row-between">
                    <span style={{ fontSize: 12, fontWeight: 700 }}>骰子面数</span>
                    <StudioSegmented
                      aria-label="骰子面数"
                      size="sm"
                      value={String(state.appearance.diceSides)}
                      items={[
                        { value: "6", label: "6 面" },
                        { value: "8", label: "8 面" },
                        { value: "12", label: "12 面" },
                      ]}
                      onValueChange={(v) =>
                        updateAndSync((prev) => ({
                          ...prev,
                          appearance: {
                            ...prev.appearance,
                            diceSides: Number(v) as 6 | 8 | 12,
                          },
                        }))
                      }
                    />
                  </div>

                  <div className="field-block">
                    <span className="field-label">超出终点步数规则</span>
                    <StudioSelect
                      aria-label="超出终点步数规则"
                      value={state.appearance.overflowRule}
                      items={[
                        { value: "wrap_to_start", label: "超出终点回起点走下一轮（推荐）" },
                        { value: "stop_at_end", label: "抵达终点即停步" },
                        { value: "bounce", label: "抵达终点后多余步数反弹折返" },
                      ]}
                      onValueChange={(v) =>
                        updateAndSync((prev) => ({
                          ...prev,
                          appearance: {
                            ...prev.appearance,
                            overflowRule: v as OverflowRule,
                          },
                        }))
                      }
                    />
                  </div>

                  <div className="row-between">
                    <span style={{ fontSize: 12, fontWeight: 700 }}>
                      允许特殊格子连续触发（最多连跳 3 次）
                    </span>
                    <StudioSwitch
                      aria-label="允许额外机制连锁触发"
                      checked={state.appearance.allowChainEffects}
                      onCheckedChange={(checked) =>
                        updateAndSync((prev) => ({
                          ...prev,
                          appearance: { ...prev.appearance, allowChainEffects: checked },
                        }))
                      }
                    />
                  </div>

                  <div className="row-between">
                    <span style={{ fontSize: 13, fontWeight: 800 }}>
                      格子列表（{displayTiles.length} / 60 格）
                    </span>
                    <StudioButton
                      size="sm"
                      variant="filled"
                      icon={<Plus size={13} />}
                      disabled={state.tiles.length >= 60}
                      onClick={() => {
                        const newTile: BoardTile = {
                          id: `t-${Date.now()}`,
                          title: `新互动 #${state.tiles.length + 1}`,
                          subtitle: "点击可编辑内容与机制",
                          tint: "#a78bfa",
                          actionType: "none",
                        };
                        updateAndSync((prev) => ({
                          ...prev,
                          tiles: [...prev.tiles, newTile],
                        }));
                      }}
                    >
                      加一格
                    </StudioButton>
                  </div>

                  {displayTiles.length === 0 ? (
                    <div className="empty-list-hint">
                      还没有格子，可在上方快速录入或点「加一格」
                    </div>
                  ) : (
                    <div style={{ display: "flex", flexDirection: "column", gap: 6 }}>
                      {displayTiles.map((t, idx) => (
                        <div
                          key={t.id}
                          className="player-row-card"
                          onClick={() => {
                            if (isPreviewTiles) {
                              flashBanner("当前为引导示例预览，关闭引导后即可自由编辑格子");
                              return;
                            }
                            setEditingTileIdx(idx);
                            setTileModalOpen(true);
                          }}
                        >
                          <div style={{ minWidth: 0 }}>
                            <div style={{ fontSize: 12.5, fontWeight: 800 }}>
                              #{idx + 1} {t.title}
                            </div>
                            <div className="muted-note">
                              {t.actionType === "none" ? (
                                t.subtitle || "普通格子"
                              ) : (
                                <span
                                  style={{
                                    display: "inline-flex",
                                    alignItems: "center",
                                    gap: 3,
                                  }}
                                >
                                  <BoltEffectIcon size={12} />
                                  <span>{getActionLabel(t.actionType, t.actionSteps)}</span>
                                </span>
                              )}
                            </div>
                          </div>
                          <span style={{ fontSize: 11, fontWeight: 700, color: "var(--st-accent)" }}>
                            {isPreviewTiles ? "示例" : "编辑"}
                          </span>
                        </div>
                      ))}
                    </div>
                  )}
                </>
              ) : null}

              {activeTab === "gifts" ? (
                <>
                  <div
                    style={{
                      padding: "10px 12px",
                      borderRadius: 14,
                      background: "var(--st-accent-soft)",
                      border: "1px solid var(--st-control-border)",
                      fontSize: 12,
                      fontWeight: 700,
                      lineHeight: 1.5,
                    }}
                  >
                    观众在直播间赠送下方已启用的礼物时，会自动加入棋盘并增加摇骰次数。
                  </div>

                  <div
                    data-tour-id="gift-rules-list"
                    style={{ display: "flex", flexDirection: "column", gap: 8 }}
                  >
                    <div className="field-label">
                      <span>送礼加次规则（{displayGiftRules.length} 条）</span>
                    </div>

                    {displayGiftRules.length === 0 ? (
                      <div className="empty-list-hint">
                        还没有礼物规则，请在下方添加直播间礼物与对应次数
                      </div>
                    ) : (
                      <div style={{ display: "flex", flexDirection: "column", gap: 8 }}>
                        {displayGiftRules.map((rule) => (
                          <div key={rule.id} className="player-row-card" style={{ cursor: "default" }}>
                            <div style={{ minWidth: 0, flex: 1 }}>
                              <div style={{ fontSize: 12.5, fontWeight: 800 }}>
                                {rule.giftName}（+{rule.rollsPerUnit} 次/个）
                              </div>
                              <div className="muted-note">
                                识别方式：
                                {rule.matchType === "blindGiftName"
                                  ? "盲盒名称"
                                  : rule.matchType === "giftName"
                                    ? "礼物名称"
                                    : "盲盒或礼物名称"}
                              </div>
                            </div>
                            <div style={{ display: "flex", alignItems: "center", gap: 6 }}>
                              <StudioSwitch
                                aria-label={`启用 ${rule.giftName}`}
                                checked={rule.enabled}
                                onCheckedChange={(checked) => {
                                  if (isPreviewGifts) return;
                                  updateAndSync((prev) => ({
                                    ...prev,
                                    giftRules: prev.giftRules.map((r) =>
                                      r.id === rule.id ? { ...r, enabled: checked } : r,
                                    ),
                                  }));
                                }}
                              />
                              <StudioButton
                                size="sm"
                                destructive
                                disabled={isPreviewGifts}
                                icon={<Trash2 size={13} />}
                                aria-label={`删除 ${rule.giftName}`}
                                onClick={() => {
                                  if (isPreviewGifts) return;
                                  updateAndSync((prev) => ({
                                    ...prev,
                                    giftRules: prev.giftRules.filter((r) => r.id !== rule.id),
                                  }));
                                }}
                              />
                            </div>
                          </div>
                        ))}
                      </div>
                    )}
                  </div>

                  <div
                    style={{
                      padding: 10,
                      borderRadius: 16,
                      background: "rgba(var(--st-card-rgb), 0.78)",
                      border: "1px solid var(--st-control-border)",
                      display: "flex",
                      flexDirection: "column",
                      gap: 8,
                    }}
                  >
                    <span className="field-label">新增送礼加次规则</span>
                    <StudioInput
                      aria-label="新礼物名称"
                      value={newRuleGiftName}
                      onValueChange={setNewRuleGiftName}
                      placeholder="例如：摩天轮 / 粉丝团灯牌"
                    />
                    <div className="row-between">
                      <div style={{ flex: 1 }}>
                        <StudioSelect
                          aria-label="匹配类型"
                          value={newRuleMatchType}
                          items={[
                            { value: "anyName", label: "盲盒或礼物名" },
                            { value: "blindGiftName", label: "仅盲盒名" },
                            { value: "giftName", label: "仅礼物名" },
                          ]}
                          onValueChange={(v) => setNewRuleMatchType(v as GiftMatchType)}
                        />
                      </div>
                      <StudioStepper
                        aria-label="每次增加次数"
                        size="sm"
                        min={1}
                        max={50}
                        value={newRuleRolls}
                        onValueChange={setNewRuleRolls}
                      />
                    </div>
                    <StudioButton
                      variant="filled"
                      size="sm"
                      disabled={!newRuleGiftName.trim()}
                      onClick={() => {
                        const created: GiftRule = {
                          id: `rule-${Date.now()}`,
                          giftName: newRuleGiftName.trim(),
                          matchType: newRuleMatchType,
                          rollsPerUnit: newRuleRolls,
                          enabled: true,
                        };
                        updateAndSync((prev) => ({
                          ...prev,
                          giftRules: [...prev.giftRules, created],
                        }));
                        setNewRuleGiftName("");
                      }}
                    >
                      新增规则
                    </StudioButton>
                  </div>
                </>
              ) : null}

              {activeTab === "appearance" ? (
                <>
                  <div className="field-block">
                    <span className="field-label">卡片风格（5 种）</span>
                    <div className="style-picker-grid">
                      {UI_STYLE_LIST.map((st) => {
                        const active = state.appearance.uiStyle === st.id;
                        return (
                          <button
                            key={st.id}
                            type="button"
                            className={`style-option-btn ${active ? "is-active" : ""}`}
                            onClick={() => {
                              updateAndSync((prev) => ({
                                ...prev,
                                appearance: {
                                  ...prev.appearance,
                                  uiStyle: st.id as UIStyleId,
                                },
                              }));
                              flashBanner(`已切换风格「${st.label}」并同步至 OBS 源`);
                            }}
                          >
                            <div className="style-option-head">
                              <span>{st.label}</span>
                              <span className="style-option-tag">{st.tag}</span>
                            </div>
                            <span className="style-option-desc">{st.desc}</span>
                          </button>
                        );
                      })}
                    </div>
                  </div>

                  <div className="field-block">
                    <div className="field-label">
                      <span>主题配色（6 套）</span>
                      {state.appearance.palettePreset === "custom" ? (
                        <span style={{ color: "var(--st-accent)" }}>当前：自定义配色</span>
                      ) : null}
                    </div>
                    <div className="palette-preset-grid">
                      {PALETTE_PRESETS.map((preset) => {
                        const active = state.appearance.palettePreset === preset.id;
                        return (
                          <button
                            key={preset.id}
                            type="button"
                            className={`palette-preset-btn ${active ? "is-active" : ""}`}
                            onClick={() => {
                              updateAndSync((prev) => ({
                                ...prev,
                                appearance: {
                                  ...prev.appearance,
                                  palettePreset: preset.id,
                                  palette: { ...preset.palette },
                                },
                              }));
                              flashBanner(`已应用「${preset.label}」配色并同步至 OBS`);
                            }}
                          >
                            <div className="palette-dots">
                              <span
                                className="palette-dot"
                                style={{ background: preset.palette.frameBg }}
                              />
                              <span
                                className="palette-dot"
                                style={{ background: preset.palette.accent }}
                              />
                              <span
                                className="palette-dot"
                                style={{ background: preset.palette.accentSecondary }}
                              />
                            </div>
                            <span>{preset.label}</span>
                          </button>
                        );
                      })}
                    </div>
                  </div>

                  <div className="field-block">
                    <div className="field-label">
                      <span style={{ display: "inline-flex", alignItems: "center", gap: 4 }}>
                        <Palette size={13} />
                        自定义颜色
                      </span>
                      <button
                        type="button"
                        className="st-btn st-btn-sm"
                        onClick={() => {
                          const base = PALETTE_PRESETS[0];
                          updateAndSync((prev) => ({
                            ...prev,
                            appearance: {
                              ...prev.appearance,
                              palettePreset: base.id,
                              palette: { ...base.palette },
                            },
                          }));
                        }}
                      >
                        重置色盘
                      </button>
                    </div>
                    <div className="custom-color-grid">
                      {(
                        [
                          { key: "accent", label: "主强调色" },
                          { key: "accentSecondary", label: "渐变尾色" },
                          { key: "cardBg", label: "卡片底色" },
                          { key: "frameBg", label: "棋盘底盘" },
                          { key: "textMain", label: "文字颜色" },
                          { key: "arrowColor", label: "箭头颜色" },
                        ] as Array<{ key: keyof CustomPalette; label: string }>
                      ).map((slot) => (
                        <div key={slot.key} className="color-swatch-row">
                          <input
                            type="color"
                            aria-label={`${slot.label}取色器`}
                            className="color-picker-native"
                            value={state.appearance.palette[slot.key]}
                            onChange={(e) =>
                              updateCustomPaletteField(slot.key, e.target.value)
                            }
                          />
                          <div style={{ minWidth: 0, flex: 1 }}>
                            <div style={{ fontSize: 10.5, fontWeight: 800, opacity: 0.78 }}>
                              {slot.label}
                            </div>
                            <input
                              type="text"
                              aria-label={`${slot.label}颜色代码`}
                              className="color-hex-input"
                              value={hexDrafts[slot.key]}
                              maxLength={7}
                              onChange={(e) =>
                                updateCustomPaletteField(slot.key, e.target.value)
                              }
                            />
                          </div>
                        </div>
                      ))}
                    </div>
                  </div>

                  <div className="row-between">
                    <span style={{ fontSize: 12, fontWeight: 700 }}>
                      格子彩色渐变（关闭则统一使用纯色卡片）
                    </span>
                    <StudioSwitch
                      aria-label="多彩格混色"
                      checked={state.appearance.colorfulTiles}
                      onCheckedChange={(checked) =>
                        updateAndSync((prev) => ({
                          ...prev,
                          appearance: { ...prev.appearance, colorfulTiles: checked },
                        }))
                      }
                    />
                  </div>

                  {/* 字体更换与全局比例微调 */}
                  <div
                    className="field-block"
                    style={{
                      padding: 10,
                      borderRadius: 14,
                      background: "var(--st-accent-soft)",
                      border: "1px solid var(--st-control-border)",
                      gap: 9,
                    }}
                  >
                    <div className="field-label">
                      <span style={{ display: "inline-flex", alignItems: "center", gap: 4 }}>
                        <Type size={13} />
                        字体与字号
                      </span>
                      <button
                        type="button"
                        className="st-btn st-btn-sm"
                        onClick={() =>
                          updateAndSync((prev) => ({
                            ...prev,
                            appearance: { ...prev.appearance, fontScale: 100 },
                          }))
                        }
                      >
                        重置 100%
                      </button>
                    </div>

                    <div className="field-block">
                      <div className="field-label">
                        <span>全局文字大小微调</span>
                        <span>{state.appearance.fontScale}%</span>
                      </div>
                      <StudioSlider
                        aria-label="全局文字大小微调"
                        min={70}
                        max={150}
                        step={2}
                        value={state.appearance.fontScale}
                        onValueChange={(val) =>
                          updateAndSync((prev) => ({
                            ...prev,
                            appearance: { ...prev.appearance, fontScale: val },
                          }))
                        }
                      />
                    </div>

                    <div className="style-picker-grid">
                      {FONT_PRESETS.map((fp) => {
                        const active = state.appearance.fontPreset === fp.id;
                        return (
                          <button
                            key={fp.id}
                            type="button"
                            className={`style-option-btn ${active ? "is-active" : ""}`}
                            onClick={() => {
                              updateAndSync((prev) => ({
                                ...prev,
                                appearance: {
                                  ...prev.appearance,
                                  fontPreset: fp.id as FontPresetId,
                                  ...(fp.id !== "custom"
                                    ? {}
                                    : { customFontName: prev.appearance.customFontName }),
                                },
                              }));
                              flashBanner(`已切换字体「${fp.label}」并同步 OBS`);
                            }}
                          >
                            <div className="style-option-head">
                              <span style={{ fontFamily: fp.family }}>{fp.label}</span>
                            </div>
                            <span className="style-option-desc">{fp.desc}</span>
                          </button>
                        );
                      })}
                    </div>

                    {/* 本机已安装字体可搜索下拉选择框（常驻直达，选中立即同步 OBS） */}
                    <div
                      style={{
                        display: "flex",
                        flexDirection: "column",
                        gap: 7,
                        paddingTop: 4,
                        borderTop: "1px dashed var(--st-control-border)",
                      }}
                    >
                      <div className="field-label">
                        <span>
                          本机已安装字体（已读取 {systemFonts.length} 款）
                        </span>
                        <StudioButton
                          size="sm"
                          icon={<RefreshCw size={12} />}
                          loading={loadingFonts}
                          onClick={() => void fetchSystemFonts(true)}
                        >
                          刷新列表
                        </StudioButton>
                      </div>

                      <StudioInput
                        aria-label="搜索本机字体"
                        value={fontSearch}
                        onValueChange={setFontSearch}
                        placeholder="搜索本机字体，如 鸿蒙 / 阿里 / 幼圆 / KaiTi"
                        clearable
                      />

                      <select
                        aria-label="选择本机已安装字体"
                        className="st-select"
                        value={
                          state.appearance.fontPreset === "custom" &&
                          !state.appearance.uploadedFontUrl
                            ? state.appearance.customFontName
                            : ""
                        }
                        onChange={(e) => {
                          const chosen = e.target.value;
                          if (!chosen) return;
                          updateAndSync((prev) => ({
                            ...prev,
                            appearance: {
                              ...prev.appearance,
                              fontPreset: "custom",
                              customFontName: chosen,
                              uploadedFontUrl: "",
                              uploadedFontFileName: "",
                            },
                          }));
                          flashBanner(`已切换本机字体「${chosen}」并同步 OBS`);
                        }}
                      >
                        <option value="">
                          -- 请选择本机字体（共 {filteredSystemFonts.length} 项）--
                        </option>
                        {state.appearance.fontPreset === "custom" &&
                        !state.appearance.uploadedFontUrl &&
                        state.appearance.customFontName &&
                        !filteredSystemFonts.includes(state.appearance.customFontName) ? (
                          <option value={state.appearance.customFontName}>
                            {state.appearance.customFontName}（当前）
                          </option>
                        ) : null}
                        {filteredSystemFonts.map((name) => (
                          <option
                            key={name}
                            value={name}
                            style={{
                              fontFamily: `"${name}", "Microsoft YaHei", sans-serif`,
                            }}
                          >
                            {name}
                          </option>
                        ))}
                      </select>

                      <div className="field-block">
                        <span className="field-label">或手动输入本机字体名</span>
                        <StudioInput
                          aria-label="本机自定义字体名称"
                          value={state.appearance.customFontName}
                          onValueChange={(val) =>
                            updateAndSync((prev) => ({
                              ...prev,
                              appearance: {
                                ...prev.appearance,
                                fontPreset: "custom",
                                customFontName: val,
                                uploadedFontUrl: "",
                                uploadedFontFileName: "",
                              },
                            }))
                          }
                          placeholder="如：HarmonyOS Sans SC / 得意黑 / YouYuan"
                          clearable
                        />
                      </div>

                      <input
                        ref={fontFileInputRef}
                        type="file"
                        accept=".ttf,.otf,.woff2,.woff"
                        style={{ display: "none" }}
                        onChange={(e) => {
                          const f = e.target.files?.[0];
                          if (f) void handleUploadFontFile(f);
                          e.target.value = "";
                        }}
                      />

                      <div className="row-wrap">
                        <StudioButton
                          size="sm"
                          variant="filled"
                          icon={<Upload size={13} />}
                          loading={uploadingFont}
                          onClick={() => fontFileInputRef.current?.click()}
                        >
                          导入本地字体文件
                        </StudioButton>
                        {state.appearance.uploadedFontUrl ? (
                          <StudioButton
                            size="sm"
                            destructive
                            onClick={() =>
                              updateAndSync((prev) => ({
                                ...prev,
                                appearance: {
                                  ...prev.appearance,
                                  uploadedFontUrl: "",
                                  uploadedFontFileName: "",
                                },
                              }))
                            }
                          >
                            清除：{state.appearance.uploadedFontFileName || "已上传字体"}
                          </StudioButton>
                        ) : null}
                      </div>
                    </div>
                  </div>

                  <div className="field-block">
                    <div className="field-label">
                      <span>卡片不透明度（仅淡化背景，文字始终清晰）</span>
                      <span>{state.appearance.overlayOpacity}%</span>
                    </div>
                    <StudioSlider
                      aria-label="卡片不透明度"
                      min={12}
                      max={100}
                      step={1}
                      value={state.appearance.overlayOpacity}
                      onValueChange={(val) =>
                        updateAndSync((prev) => ({
                          ...prev,
                          appearance: { ...prev.appearance, overlayOpacity: val },
                        }))
                      }
                    />
                  </div>

                  <div className="field-block">
                    <div className="field-label">
                      <span>背景毛玻璃模糊度</span>
                      <span>{state.appearance.backdropBlur} 级</span>
                    </div>
                    <StudioSlider
                      aria-label="背景毛玻璃模糊度"
                      min={0}
                      max={24}
                      step={1}
                      value={state.appearance.backdropBlur}
                      onValueChange={(val) =>
                        updateAndSync((prev) => ({
                          ...prev,
                          appearance: { ...prev.appearance, backdropBlur: val },
                        }))
                      }
                    />
                  </div>

                  <div className="row-between">
                    <span style={{ fontSize: 12, fontWeight: 700 }}>
                      显示走向指引小箭头（标明每步方向与进内圈入口）
                    </span>
                    <StudioSwitch
                      aria-label="显示走向指引小箭头"
                      checked={state.appearance.showDirectionArrows}
                      onCheckedChange={(checked) =>
                        updateAndSync((prev) => ({
                          ...prev,
                          appearance: { ...prev.appearance, showDirectionArrows: checked },
                        }))
                      }
                    />
                  </div>

                  <div className="row-between">
                    <span style={{ fontSize: 12, fontWeight: 700 }}>
                      文字描边增强（半透明背景下更清晰）
                    </span>
                    <StudioSwitch
                      aria-label="文字描边增强"
                      checked={state.appearance.strongTextOutline}
                      onCheckedChange={(checked) =>
                        updateAndSync((prev) => ({
                          ...prev,
                          appearance: { ...prev.appearance, strongTextOutline: checked },
                        }))
                      }
                    />
                  </div>

                  <div className="row-between">
                    <span style={{ fontSize: 12, fontWeight: 700 }}>
                      卡片内显示副标题（关闭可让主标题两行更大）
                    </span>
                    <StudioSwitch
                      aria-label="卡片内显示副标题"
                      checked={state.appearance.showTileSubtitle}
                      onCheckedChange={(checked) =>
                        updateAndSync((prev) => ({
                          ...prev,
                          appearance: { ...prev.appearance, showTileSubtitle: checked },
                        }))
                      }
                    />
                  </div>

                  <div className="row-between">
                    <span style={{ fontSize: 12, fontWeight: 700 }}>
                      棋盘顶部显示「礼物加次横幅」
                    </span>
                    <StudioSwitch
                      aria-label="显示礼物加次横幅"
                      checked={state.appearance.showGiftRuleBar}
                      onCheckedChange={(checked) =>
                        updateAndSync((prev) => ({
                          ...prev,
                          appearance: { ...prev.appearance, showGiftRuleBar: checked },
                        }))
                      }
                    />
                  </div>

                  <div className="row-between">
                    <span style={{ fontSize: 12, fontWeight: 700 }}>
                      在直播画面右侧显示「玩家次数榜」
                    </span>
                    <StudioSwitch
                      aria-label="在直播画面右侧显示玩家次数榜"
                      checked={state.appearance.showOverlayPlayerList}
                      onCheckedChange={(checked) =>
                        updateAndSync((prev) => ({
                          ...prev,
                          appearance: {
                            ...prev.appearance,
                            showOverlayPlayerList: checked,
                          },
                        }))
                      }
                    />
                  </div>

                  <div
                    style={{
                      padding: 12,
                      borderRadius: 16,
                      background: "rgba(var(--st-card-rgb), 0.78)",
                      border: "1px solid var(--st-control-border)",
                      display: "flex",
                      flexDirection: "column",
                      gap: 8,
                    }}
                  >
                    <div style={{ fontSize: 12.5, fontWeight: 800 }}>添加到直播软件（OBS）</div>
                    <div className="muted-note">
                      在 OBS 中新建「浏览器」来源，粘贴下方地址，建议尺寸设为 1280 × 720 或 1600 × 900，即可叠加透明大富翁画面。
                      <br />
                      画面地址：<code>{obsOverlayUrl}</code>
                    </div>
                    <div className="row-wrap">
                      <StudioButton size="sm" icon={<Copy size={13} />} onClick={copyObsUrl}>
                        复制画面地址
                      </StudioButton>
                      <StudioButton
                        size="sm"
                        variant="filled"
                        icon={<ExternalLink size={13} />}
                        onClick={openObsWindow}
                      >
                        预览直播画面
                      </StudioButton>
                    </div>
                  </div>
                </>
              ) : null}
            </div>
          </div>
        </aside>
      </main>

      <TileEditorModal
        open={tileModalOpen}
        tileIndex={editingTileIdx}
        tile={editingTileIdx !== null ? state.tiles[editingTileIdx] ?? null : null}
        canDelete={state.tiles.length > 0}
        onOpenChange={setTileModalOpen}
        onSave={(idx, updated) => {
          updateAndSync((prev) => ({
            ...prev,
            tiles: prev.tiles.map((t, i) => (i === idx ? updated : t)),
          }));
          flashBanner(`已保存第 #${idx + 1} 格「${updated.title}」`);
        }}
        onDelete={(idx) => {
          updateAndSync((prev) => {
            const nextTiles = prev.tiles.filter((_, i) => i !== idx);
            return {
              ...prev,
              tiles: nextTiles,
              players:
                nextTiles.length > 0
                  ? prev.players.map((p) => ({
                      ...p,
                      position: Math.min(p.position, nextTiles.length - 1),
                    }))
                  : prev.players,
            };
          }, "config");
          flashBanner(`已删除第 #${idx + 1} 格`);
        }}
      />

      <StudioModal
        open={addPlayerOpen}
        onOpenChange={setAddPlayerOpen}
        title="添加参与观众 / 绑定头像"
        footer={
          <div style={{ display: "flex", justifyContent: "flex-end", gap: 8 }}>
            <StudioButton onClick={() => setAddPlayerOpen(false)}>取消</StudioButton>
            <StudioButton
              variant="filled"
              disabled={!newPlayerName.trim()}
              onClick={() => {
                const name = newPlayerName.trim();
                const uid = Math.floor(10000000 + Math.random() * 89999999);
                const created: Player = {
                  id: `p-${uid}`,
                  uid,
                  name,
                  customAvatarUrl: newPlayerAvatar.trim() || undefined,
                  accentColor: pickAccentByUid(uid),
                  position: 0,
                  laps: 0,
                  rollsLeft: newPlayerRolls,
                  totalRolls: 0,
                  lastGiftText: "手动加入",
                  joinedAt: Date.now(),
                };
                updateAndSync((prev) => ({
                  ...prev,
                  players: [...prev.players, created],
                  selectedPlayerId: created.id,
                }));
                setNewPlayerName("");
                setNewPlayerAvatar("");
                setAddPlayerOpen(false);
                flashBanner(`已添加玩家 ${created.name}`);
              }}
            >
              添加入场
            </StudioButton>
          </div>
        }
      >
        <div style={{ display: "flex", flexDirection: "column", gap: 12 }}>
          <div className="field-block">
            <label className="field-label">观众昵称</label>
            <StudioInput
              aria-label="观众昵称"
              value={newPlayerName}
              onValueChange={setNewPlayerName}
              placeholder="输入观众昵称"
            />
          </div>
          <div className="field-block">
            <label className="field-label">头像图片链接（可不填，默认显示昵称首字）</label>
            <StudioInput
              aria-label="头像图片链接"
              value={newPlayerAvatar}
              onValueChange={setNewPlayerAvatar}
              placeholder="粘贴图片链接，或留空自动生成"
            />
          </div>
          <div className="row-between">
            <span style={{ fontSize: 13, fontWeight: 700 }}>初始摇骰次数</span>
            <StudioStepper
              aria-label="初始摇骰次数"
              min={0}
              max={99}
              value={newPlayerRolls}
              onValueChange={setNewPlayerRolls}
            />
          </div>
        </div>
      </StudioModal>

      <StudioDialog
        open={resetDialogOpen}
        onOpenChange={setResetDialogOpen}
        title="确认清空棋盘、玩家与礼物规则？"
        description="将清空当前棋盘格子、玩家列表与礼物规则，恢复空白初始状态，操作不可撤销。"
        actions={
          <>
            <StudioButton onClick={() => setResetDialogOpen(false)}>取消</StudioButton>
            <StudioButton
              destructive
              onClick={() => {
                const fresh = createInitialGameState();
                setState(fresh);
                syncRef.current?.broadcastFullState(fresh, true);
                setResetDialogOpen(false);
                flashBanner("已重置全部棋盘与玩家状态");
              }}
            >
              确认重置
            </StudioButton>
          </>
        }
      />
      <OnboardingTour
        open={tourOpen}
        onClose={handleCloseTour}
        onSelectTab={(tab) => setActiveTab(tab)}
      />
    </div>
  );
}
