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
  | {
      type: "STATE_SYNC";
      senderId: string;
      state: GameState;
      clients?: number;
      conflict?: boolean;
    }
  | {
      type: "ROLL_TRIGGER";
      senderId: string;
      state: GameState;
      rollEvent: RollAnimationEvent;
      clients?: number;
    }
  | { type: "CLIENTS_COUNT"; clients: number }
  | { type: "REQUEST_SYNC"; senderId: string };

export interface RollSyncResult {
  ok: boolean;
  conflict?: boolean;
  state?: GameState;
}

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
    configRevision:
      typeof raw.configRevision === "number" && Number.isFinite(raw.configRevision)
        ? raw.configRevision
        : undefined,
    sessionRevision:
      typeof raw.sessionRevision === "number" && Number.isFinite(raw.sessionRevision)
        ? raw.sessionRevision
        : undefined,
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
  private configThrottleTimer: number | null = null;
  private pendingConfigState: GameState | null = null;
  private inFlightConfigPost = false;
  private closed = false;
  private readonly role: SyncRole;
  private readonly onMessage: (msg: SyncMessage) => void;
  readonly clientId: string;

  constructor(
    role: SyncRole,
    onMessage: (msg: SyncMessage) => void,
    _initialLocalState?: GameState,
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
    void this.bootstrapFromServer();
  }

  hasPendingConfigSync(): boolean {
    return (
      this.configThrottleTimer !== null ||
      this.pendingConfigState !== null ||
      this.inFlightConfigPost
    );
  }

  private deliverMessage(msg: SyncMessage) {
    if (msg.type === "STATE_SYNC") {
      const clean = sanitizeState(msg.state);
      if (!this.hasPendingConfigSync() || msg.conflict) {
        persistState(clean);
      }
      this.onMessage({ ...msg, state: clean });
      return;
    }
    if (msg.type === "ROLL_TRIGGER") {
      const clean = sanitizeState(msg.state);
      if (!this.hasPendingConfigSync()) {
        persistState(clean);
      }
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

  private async bootstrapFromServer() {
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
      }
    } catch {
      // ignore offline
    }
  }

  private async postConfigNow(state: GameState) {
    this.inFlightConfigPost = true;
    try {
      const res = await fetch(`/api/config`, {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        cache: "no-store",
        body: JSON.stringify({
          senderId: this.clientId,
          baseConfigRevision: state.configRevision ?? 0,
          config: {
            tiles: state.tiles,
            giftRules: state.giftRules,
            appearance: state.appearance,
          },
        }),
      });
      const data = (await res.json()) as {
        ok?: boolean;
        conflict?: boolean;
        state?: Partial<GameState>;
        clients?: number;
      };
      if (this.closed) return;
      if (typeof data.clients === "number") {
        this.onMessage({ type: "CLIENTS_COUNT", clients: data.clients });
      }
      if (data.state) {
        const clean = sanitizeState(data.state);
        if (data.conflict && this.pendingConfigState) {
          this.pendingConfigState = {
            ...this.pendingConfigState,
            configRevision: clean.configRevision,
            sessionRevision: clean.sessionRevision,
          };
        }
        const stillEditing =
          this.pendingConfigState !== null || this.configThrottleTimer !== null;
        if (!stillEditing || data.conflict) {
          persistState(clean);
        }
        this.onMessage({
          type: "STATE_SYNC",
          senderId: data.conflict ? "server-conflict" : "server-ack",
          state: clean,
          clients: data.clients,
          conflict: Boolean(data.conflict),
        });
      }
    } catch {
      // ignore offline
    } finally {
      this.inFlightConfigPost = false;
    }
  }

  private async postSessionNow(state: GameState) {
    try {
      const res = await fetch(`/api/session`, {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        cache: "no-store",
        body: JSON.stringify({
          senderId: this.clientId,
          baseSessionRevision: state.sessionRevision ?? 0,
          session: {
            players: state.players,
            selectedPlayerId: state.selectedPlayerId,
            logs: state.logs,
            lastRoll: state.lastRoll,
          },
        }),
      });
      const data = (await res.json()) as {
        ok?: boolean;
        conflict?: boolean;
        state?: Partial<GameState>;
        clients?: number;
      };
      if (this.closed) return;
      if (typeof data.clients === "number") {
        this.onMessage({ type: "CLIENTS_COUNT", clients: data.clients });
      }
      if (data.state) {
        const clean = sanitizeState(data.state);
        if (!this.hasPendingConfigSync() || data.conflict) {
          persistState(clean);
        }
        this.onMessage({
          type: "STATE_SYNC",
          senderId: data.conflict ? "server-conflict" : "server-ack",
          state: clean,
          clients: data.clients,
          conflict: Boolean(data.conflict),
        });
      }
    } catch {
      // ignore offline
    }
  }

  private async postFullStateNow(state: GameState, force: boolean) {
    try {
      const res = await fetch(`/api/state`, {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        cache: "no-store",
        body: JSON.stringify({
          senderId: this.clientId,
          baseConfigRevision: state.configRevision ?? 0,
          baseSessionRevision: state.sessionRevision ?? 0,
          force,
          state,
        }),
      });
      const data = (await res.json()) as {
        ok?: boolean;
        conflict?: boolean;
        state?: Partial<GameState>;
        clients?: number;
      };
      if (this.closed) return;
      if (typeof data.clients === "number") {
        this.onMessage({ type: "CLIENTS_COUNT", clients: data.clients });
      }
      if (data.state) {
        const clean = sanitizeState(data.state);
        persistState(clean);
        this.onMessage({
          type: "STATE_SYNC",
          senderId: data.conflict ? "server-conflict" : "server-ack",
          state: clean,
          clients: data.clients,
          conflict: Boolean(data.conflict),
        });
      }
    } catch {
      // ignore offline
    }
  }

  broadcastConfig(state: GameState): void {
    persistState(state);
    this.channel?.postMessage({
      type: "STATE_SYNC",
      senderId: this.clientId,
      state,
    } satisfies SyncMessage);

    // 50ms 尾包节流，避免高频滑块/取色拖动淹没本地接口
    this.pendingConfigState = state;
    if (this.configThrottleTimer === null) {
      this.configThrottleTimer = window.setTimeout(() => {
        this.configThrottleTimer = null;
        const latest = this.pendingConfigState;
        this.pendingConfigState = null;
        if (latest && !this.closed) {
          void this.postConfigNow(latest);
        }
      }, 50);
    }
  }

  broadcastSession(state: GameState): void {
    persistState(state);
    this.channel?.postMessage({
      type: "STATE_SYNC",
      senderId: this.clientId,
      state,
    } satisfies SyncMessage);
    void this.postSessionNow(state);
  }

  broadcastFullState(state: GameState, force = true): void {
    persistState(state);
    if (this.configThrottleTimer !== null) {
      window.clearTimeout(this.configThrottleTimer);
      this.configThrottleTimer = null;
      this.pendingConfigState = null;
    }
    this.channel?.postMessage({
      type: "STATE_SYNC",
      senderId: this.clientId,
      state,
    } satisfies SyncMessage);
    void this.postFullStateNow(state, force);
  }

  broadcastState(state: GameState): void {
    this.broadcastFullState(state, false);
  }

  replyLocalSync(state: GameState): void {
    this.channel?.postMessage({
      type: "STATE_SYNC",
      senderId: this.clientId,
      state,
    } satisfies SyncMessage);
  }

  async broadcastRoll(
    state: GameState,
    rollEvent: RollAnimationEvent,
  ): Promise<RollSyncResult> {
    try {
      const res = await fetch(`/api/roll`, {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        cache: "no-store",
        body: JSON.stringify({
          senderId: this.clientId,
          baseSessionRevision: state.sessionRevision ?? 0,
          session: {
            players: state.players,
            selectedPlayerId: state.selectedPlayerId,
            logs: state.logs,
            lastRoll: state.lastRoll,
          },
          rollEvent,
        }),
      });
      const data = (await res.json()) as {
        ok?: boolean;
        conflict?: boolean;
        state?: Partial<GameState>;
        clients?: number;
      };
      if (typeof data.clients === "number") {
        this.onMessage({ type: "CLIENTS_COUNT", clients: data.clients });
      }
      if (res.status === 409 || data.conflict) {
        const clean = data.state ? sanitizeState(data.state) : undefined;
        if (clean) {
          persistState(clean);
        }
        return { ok: false, conflict: true, state: clean };
      }
      if (!res.ok || !data.ok) {
        return { ok: false };
      }
      const clean = data.state ? sanitizeState(data.state) : state;
      if (!this.hasPendingConfigSync()) {
        persistState(clean);
      }
      this.channel?.postMessage({
        type: "ROLL_TRIGGER",
        senderId: this.clientId,
        state: clean,
        rollEvent,
      } satisfies SyncMessage);
      return { ok: true, state: clean };
    } catch {
      return { ok: false };
    }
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
    if (this.configThrottleTimer !== null) {
      window.clearTimeout(this.configThrottleTimer);
      this.configThrottleTimer = null;
    }
    this.eventSource?.close();
    this.eventSource = null;
    this.channel?.close();
    this.channel = null;
  }
}
