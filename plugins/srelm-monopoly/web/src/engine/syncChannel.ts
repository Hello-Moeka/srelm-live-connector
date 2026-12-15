import type {
  AppearanceSettings,
  BackdropPreset,
  CustomPalette,
  FontPresetId,
  GameState,
  PalettePresetId,
  RollAnimationEvent,
  UIStyleId,
} from "../types/monopoly";
import { createInitialGameState } from "./presets";
import { normalizeHex } from "./themeEngine";

const STORAGE_KEY = "srelm-monopoly-state-v6";
const CHANNEL_NAME = "srelm-monopoly-sync-v6";

export type SyncRole = "control" | "overlay";

export type SyncMessage =
  | { type: "STATE_SYNC"; senderId: string; state: GameState; clients?: number }
  | {
      type: "ROLL_TRIGGER";
      senderId: string;
      state: GameState;
      rollEvent: RollAnimationEvent;
      clients?: number;
    }
  | { type: "CLIENTS_COUNT"; clients: number }
  | { type: "REQUEST_SYNC"; senderId: string };

const VALID_STYLES: UIStyleId[] = [
  "candy-pop",
  "comic-pop",
  "arcade-neon",
  "kawaii-scrapbook",
  "frosted-sleek",
];

const VALID_PRESETS: PalettePresetId[] = [
  "strawberry-milk",
  "cyber-violet",
  "sea-salt-soda",
  "matcha-pudding",
  "midnight-gold",
  "taro-dream",
  "custom",
];

const VALID_FONTS: FontPresetId[] = [
  "yahei",
  "simhei",
  "kaiti",
  "simsun",
  "fangsong",
  "custom",
];

function sanitizePalette(
  raw: Partial<CustomPalette> | undefined,
  fallback: CustomPalette,
): CustomPalette {
  return {
    accent: normalizeHex(raw?.accent ?? "", fallback.accent),
    accentSecondary: normalizeHex(raw?.accentSecondary ?? "", fallback.accentSecondary),
    cardBg: normalizeHex(raw?.cardBg ?? "", fallback.cardBg),
    frameBg: normalizeHex(raw?.frameBg ?? "", fallback.frameBg),
    textMain: normalizeHex(raw?.textMain ?? "", fallback.textMain),
    arrowColor: normalizeHex(raw?.arrowColor ?? "", fallback.arrowColor),
  };
}

function sanitizeAppearance(
  raw: Partial<AppearanceSettings> | undefined,
  fallback: AppearanceSettings,
): AppearanceSettings {
  const validBackdrops: BackdropPreset[] = ["vtuber", "game", "dark", "checker"];
  const uiStyle = VALID_STYLES.includes(raw?.uiStyle as UIStyleId)
    ? (raw?.uiStyle as UIStyleId)
    : fallback.uiStyle;
  const palettePreset = VALID_PRESETS.includes(raw?.palettePreset as PalettePresetId)
    ? (raw?.palettePreset as PalettePresetId)
    : fallback.palettePreset;
  const previewBackdrop = validBackdrops.includes(raw?.previewBackdrop as BackdropPreset)
    ? (raw?.previewBackdrop as BackdropPreset)
    : fallback.previewBackdrop;
  const rawFont = raw?.fontPreset as string | undefined;
  const migratedFont =
    rawFont === "rounded"
      ? "simhei"
      : rawFont === "heavy"
        ? "simsun"
        : rawFont;
  const fontPreset = VALID_FONTS.includes(migratedFont as FontPresetId)
    ? (migratedFont as FontPresetId)
    : fallback.fontPreset;
  const rawScale = typeof raw?.fontScale === "number" ? raw.fontScale : fallback.fontScale;
  const fontScale = Math.min(150, Math.max(70, Math.round(rawScale)));

  return {
    ...fallback,
    ...(raw ?? {}),
    uiStyle,
    palettePreset,
    palette: sanitizePalette(raw?.palette, fallback.palette),
    fontPreset,
    fontScale,
    customFontName:
      typeof raw?.customFontName === "string"
        ? raw.customFontName
        : fallback.customFontName,
    uploadedFontUrl:
      typeof raw?.uploadedFontUrl === "string"
        ? raw.uploadedFontUrl
        : fallback.uploadedFontUrl,
    uploadedFontFileName:
      typeof raw?.uploadedFontFileName === "string"
        ? raw.uploadedFontFileName
        : fallback.uploadedFontFileName,
    previewBackdrop,
  };
}

export function sanitizeState(raw: Partial<GameState> | null | undefined): GameState {
  const fallback = createInitialGameState();
  if (!raw || typeof raw !== "object") return fallback;
  return {
    tiles: Array.isArray(raw.tiles) ? raw.tiles.slice(0, 60) : fallback.tiles,
    players: Array.isArray(raw.players) ? raw.players : fallback.players,
    selectedPlayerId:
      typeof raw.selectedPlayerId === "string" ? raw.selectedPlayerId : null,
    giftRules: Array.isArray(raw.giftRules) ? raw.giftRules : fallback.giftRules,
    appearance: sanitizeAppearance(raw.appearance, fallback.appearance),
    logs: Array.isArray(raw.logs) ? raw.logs : fallback.logs,
    lastRoll: raw.lastRoll ?? null,
    updatedAt: raw.updatedAt ?? Date.now(),
  };
}

export function loadPersistedState(): GameState {
  try {
    const raw = window.localStorage.getItem(STORAGE_KEY);
    if (!raw) return createInitialGameState();
    return sanitizeState(JSON.parse(raw) as Partial<GameState>);
  } catch {
    return createInitialGameState();
  }
}

export function persistState(state: GameState): void {
  try {
    window.localStorage.setItem(STORAGE_KEY, JSON.stringify(state));
  } catch {
    // ignore
  }
}

export class CrossWindowSync {
  private channel: BroadcastChannel | null = null;
  private eventSource: EventSource | null = null;
  private reconnectTimer: number | null = null;
  private postThrottleTimer: number | null = null;
  private pendingPostState: GameState | null = null;
  private closed = false;
  private readonly role: SyncRole;
  private readonly onMessage: (msg: SyncMessage) => void;
  readonly clientId: string;

  constructor(
    role: SyncRole,
    onMessage: (msg: SyncMessage) => void,
    initialLocalState?: GameState,
  ) {
    this.role = role;
    this.onMessage = onMessage;
    this.clientId = `${role}-${Math.random().toString(36).slice(2, 9)}`;

    if (typeof window !== "undefined" && "BroadcastChannel" in window) {
      this.channel = new BroadcastChannel(CHANNEL_NAME);
      this.channel.onmessage = (event: MessageEvent<SyncMessage>) => {
        const msg = event.data;
        if (!msg || ("senderId" in msg && msg.senderId === this.clientId)) return;
        this.deliverMessage(msg);
      };
    }

    this.connectSse();
    void this.bootstrapFromServer(initialLocalState);
  }

  private deliverMessage(msg: SyncMessage) {
    if (msg.type === "STATE_SYNC") {
      const clean = sanitizeState(msg.state);
      persistState(clean);
      this.onMessage({ ...msg, state: clean });
      return;
    }
    if (msg.type === "ROLL_TRIGGER") {
      const clean = sanitizeState(msg.state);
      persistState(clean);
      this.onMessage({ ...msg, state: clean });
      return;
    }
    this.onMessage(msg);
  }

  private connectSse() {
    if (this.closed || typeof EventSource === "undefined") return;
    try {
      const es = new EventSource(`/api/events?role=${this.role}&t=${Date.now()}`);
      this.eventSource = es;

      const handlePayload = (rawData: string) => {
        try {
          const msg = JSON.parse(rawData) as SyncMessage;
          if (!msg) return;
          if ("senderId" in msg && msg.senderId === this.clientId) {
            if ("clients" in msg && typeof msg.clients === "number") {
              this.onMessage({ type: "CLIENTS_COUNT", clients: msg.clients });
            }
            return;
          }
          this.deliverMessage(msg);
        } catch {
          // ignore malformed SSE event
        }
      };

      es.addEventListener("sync", (ev) => {
        handlePayload((ev as MessageEvent<string>).data);
      });

      es.onerror = () => {
        es.close();
        this.eventSource = null;
        if (!this.closed && this.reconnectTimer === null) {
          this.reconnectTimer = window.setTimeout(() => {
            this.reconnectTimer = null;
            this.connectSse();
          }, 1500);
        }
      };
    } catch {
      // ignore if EventSource fails in non-server context
    }
  }

  private async bootstrapFromServer(initialLocalState?: GameState) {
    try {
      const res = await fetch(`/api/state?t=${Date.now()}`, {
        cache: "no-store",
      });
      if (!res.ok) return;
      const data = (await res.json()) as {
        initialized?: boolean;
        state?: Partial<GameState> | null;
        clients?: number;
      };
      if (this.closed) return;

      if (typeof data.clients === "number") {
        this.onMessage({ type: "CLIENTS_COUNT", clients: data.clients });
      }

      if (data.initialized && data.state) {
        const clean = sanitizeState(data.state);
        persistState(clean);
        this.onMessage({
          type: "STATE_SYNC",
          senderId: "server-bootstrap",
          state: clean,
          clients: data.clients,
        });
      } else if (this.role === "control" && initialLocalState) {
        // 仅当服务端尚未初始化时，由控制台写入初始状态
        await this.postStateNow(initialLocalState);
      }
    } catch {
      // ignore offline
    }
  }

  private async postStateNow(state: GameState) {
    try {
      const res = await fetch(`/api/state`, {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        cache: "no-store",
        body: JSON.stringify({ senderId: this.clientId, state }),
      });
      if (res.ok) {
        const data = (await res.json()) as { clients?: number };
        if (typeof data.clients === "number") {
          this.onMessage({ type: "CLIENTS_COUNT", clients: data.clients });
        }
      }
    } catch {
      // ignore
    }
  }

  broadcastState(state: GameState): void {
    persistState(state);
    this.channel?.postMessage({
      type: "STATE_SYNC",
      senderId: this.clientId,
      state,
    } satisfies SyncMessage);

    // 50ms 尾包节流，避免高频滑块/取色拖动淹没本地接口
    this.pendingPostState = state;
    if (this.postThrottleTimer === null) {
      this.postThrottleTimer = window.setTimeout(() => {
        this.postThrottleTimer = null;
        const latest = this.pendingPostState;
        this.pendingPostState = null;
        if (latest && !this.closed) {
          void this.postStateNow(latest);
        }
      }, 50);
    }
  }

  broadcastRoll(state: GameState, rollEvent: RollAnimationEvent): void {
    persistState(state);
    if (this.postThrottleTimer !== null) {
      window.clearTimeout(this.postThrottleTimer);
      this.postThrottleTimer = null;
      this.pendingPostState = null;
    }
    this.channel?.postMessage({
      type: "ROLL_TRIGGER",
      senderId: this.clientId,
      state,
      rollEvent,
    } satisfies SyncMessage);

    void fetch(`/api/roll`, {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      cache: "no-store",
      body: JSON.stringify({ senderId: this.clientId, state, rollEvent }),
    }).catch(() => {});
  }

  requestSync(): void {
    void this.bootstrapFromServer();
    this.channel?.postMessage({
      type: "REQUEST_SYNC",
      senderId: this.clientId,
    } satisfies SyncMessage);
  }

  close(): void {
    this.closed = true;
    if (this.reconnectTimer !== null) {
      window.clearTimeout(this.reconnectTimer);
      this.reconnectTimer = null;
    }
    if (this.postThrottleTimer !== null) {
      window.clearTimeout(this.postThrottleTimer);
      this.postThrottleTimer = null;
    }
    this.eventSource?.close();
    this.eventSource = null;
    this.channel?.close();
    this.channel = null;
  }
}
