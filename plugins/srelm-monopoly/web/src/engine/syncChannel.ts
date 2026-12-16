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
import { normalizeHex, sanitizeUploadedFontUrl } from "./themeEngine";

const STORAGE_KEY = "srelm-monopoly-state-v6";
const CHANNEL_NAME = "srelm-monopoly-sync-v6";
const MAX_SEEN_ROLL_IDS = 128;

export interface SyncOptions {
  fetchImpl?: typeof fetch;
  skipAutoConnect?: boolean;
  throttleMs?: number;
}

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
    uploadedFontUrl: sanitizeUploadedFontUrl(
      typeof raw?.uploadedFontUrl === "string"
        ? raw.uploadedFontUrl
        : fallback.uploadedFontUrl,
    ),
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
    if (typeof window === "undefined" || !("localStorage" in window)) {
      return createInitialGameState();
    }
    const raw = window.localStorage.getItem(STORAGE_KEY);
    if (!raw) return createInitialGameState();
    return sanitizeState(JSON.parse(raw) as Partial<GameState>);
  } catch {
    return createInitialGameState();
  }
}

export function persistState(state: GameState): void {
  try {
    if (typeof window === "undefined" || !("localStorage" in window)) {
      return;
    }
    window.localStorage.setItem(STORAGE_KEY, JSON.stringify(state));
  } catch {
    // ignore
  }
}

export class CrossWindowSync {
  private channel: BroadcastChannel | null = null;
  private eventSource: EventSource | null = null;
  private reconnectTimer: ReturnType<typeof setTimeout> | null = null;
  private configThrottleTimer: ReturnType<typeof setTimeout> | null = null;
  private pendingConfigState: GameState | null = null;
  private inFlightConfigPost = false;
  private pendingSessionState: GameState | null = null;
  private inFlightSessionPost = false;
  private pendingFullState: { state: GameState; force: boolean } | null = null;
  private bootstrapped = false;
  private serverConfigRevision = 0;
  private serverSessionRevision = 0;
  private seenRollIds: string[] = [];
  private seenRollIdSet = new Set<string>();
  private closed = false;
  private readonly role: SyncRole;
  private readonly onMessage: (msg: SyncMessage) => void;
  private readonly fetchImpl: typeof fetch;
  private readonly throttleMs: number;
  readonly clientId: string;

  constructor(
    role: SyncRole,
    onMessage: (msg: SyncMessage) => void,
    _initialLocalState?: GameState,
    options?: SyncOptions,
  ) {
    this.role = role;
    this.onMessage = onMessage;
    this.fetchImpl =
      options?.fetchImpl ??
      ((...args: Parameters<typeof fetch>) => globalThis.fetch(...args));
    this.throttleMs = options?.throttleMs ?? 50;
    this.clientId = `${role}-${Math.random().toString(36).slice(2, 9)}`;

    if (
      !options?.skipAutoConnect &&
      typeof window !== "undefined" &&
      "BroadcastChannel" in window
    ) {
      this.channel = new BroadcastChannel(CHANNEL_NAME);
      this.channel.onmessage = (event: MessageEvent<SyncMessage>) => {
        const msg = event.data;
        if (!msg || ("senderId" in msg && msg.senderId === this.clientId)) return;
        this.deliverMessage(msg);
      };
    }

    if (!options?.skipAutoConnect) {
      this.connectSse();
      void this.bootstrapFromServer();
    }
  }

  hasPendingConfigSync(): boolean {
    return (
      this.configThrottleTimer !== null ||
      this.pendingConfigState !== null ||
      this.inFlightConfigPost
    );
  }

  hasPendingSessionSync(): boolean {
    return this.pendingSessionState !== null || this.inFlightSessionPost;
  }

  private recordServerRevisions(clean: GameState): void {
    if (typeof clean.configRevision === "number" && clean.configRevision > this.serverConfigRevision) {
      this.serverConfigRevision = clean.configRevision;
    }
    if (typeof clean.sessionRevision === "number" && clean.sessionRevision > this.serverSessionRevision) {
      this.serverSessionRevision = clean.sessionRevision;
    }
  }

  private isStaleSnapshot(clean: GameState): boolean {
    const cRev = clean.configRevision ?? 0;
    const sRev = clean.sessionRevision ?? 0;
    if (cRev <= 0 || sRev <= 0) {
      return false;
    }
    return cRev < this.serverConfigRevision || sRev < this.serverSessionRevision;
  }

  private markRollSeen(rollId: string | undefined): boolean {
    if (!rollId) return true;
    if (this.seenRollIdSet.has(rollId)) {
      return false;
    }
    this.seenRollIdSet.add(rollId);
    this.seenRollIds.push(rollId);
    if (this.seenRollIds.length > MAX_SEEN_ROLL_IDS) {
      const removed = this.seenRollIds.shift();
      if (removed) {
        this.seenRollIdSet.delete(removed);
      }
    }
    return true;
  }

  private deliverMessage(msg: SyncMessage) {
    if (msg.type === "STATE_SYNC") {
      const clean = sanitizeState(msg.state);
      if (!msg.conflict && this.isStaleSnapshot(clean)) {
        return;
      }
      this.recordServerRevisions(clean);
      if ((!this.hasPendingConfigSync() && !this.hasPendingSessionSync()) || msg.conflict) {
        persistState(clean);
      }
      this.onMessage({ ...msg, state: clean });
      return;
    }
    if (msg.type === "ROLL_TRIGGER") {
      if (!this.markRollSeen(msg.rollEvent?.rollId)) {
        return;
      }
      const clean = sanitizeState(msg.state);
      if (this.isStaleSnapshot(clean)) {
        return;
      }
      this.recordServerRevisions(clean);
      if (!this.hasPendingConfigSync() && !this.hasPendingSessionSync()) {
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
          this.reconnectTimer = globalThis.setTimeout(() => {
            this.reconnectTimer = null;
            this.connectSse();
          }, 1500);
        }
      };
    } catch {
      // ignore if EventSource fails in non-server context
    }
  }

  async bootstrapFromServer(): Promise<void> {
    try {
      const res = await this.fetchImpl(`/api/state?t=${Date.now()}`, {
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
        this.recordServerRevisions(clean);
        if (!this.hasPendingConfigSync() && !this.hasPendingSessionSync()) {
          persistState(clean);
        }
        this.onMessage({
          type: "STATE_SYNC",
          senderId: "server-bootstrap",
          state: clean,
          clients: data.clients,
        });
      }
    } catch {
      // ignore offline
    } finally {
      this.bootstrapped = true;
      if (!this.closed) {
        this.flushPendingAfterBootstrap();
      }
    }
  }

  private flushPendingAfterBootstrap(): void {
    if (this.pendingFullState) {
      const full = this.pendingFullState;
      this.pendingFullState = null;
      void this.postFullStateNow(
        {
          ...full.state,
          configRevision: Math.max(full.state.configRevision ?? 0, this.serverConfigRevision),
          sessionRevision: Math.max(full.state.sessionRevision ?? 0, this.serverSessionRevision),
        },
        full.force,
      );
    }
    if (this.pendingConfigState && this.configThrottleTimer === null && !this.inFlightConfigPost) {
      this.scheduleConfigFlush(0);
    }
    if (this.pendingSessionState && !this.inFlightSessionPost) {
      void this.flushSessionQueue();
    }
  }

  private scheduleConfigFlush(delayMs = this.throttleMs): void {
    if (this.closed || this.configThrottleTimer !== null) return;
    this.configThrottleTimer = globalThis.setTimeout(() => {
      this.configThrottleTimer = null;
      if (!this.closed && !this.inFlightConfigPost && this.pendingConfigState) {
        void this.flushConfigQueue();
      }
    }, delayMs);
  }

  private async flushConfigQueue(): Promise<void> {
    if (this.inFlightConfigPost || !this.bootstrapped || this.closed) {
      return;
    }
    this.inFlightConfigPost = true;
    try {
      while (this.pendingConfigState && !this.closed) {
        const state = this.pendingConfigState;
        this.pendingConfigState = null;
        const baseConfigRevision = Math.max(
          state.configRevision ?? 0,
          this.serverConfigRevision,
        );
        const res = await this.fetchImpl(`/api/config`, {
          method: "POST",
          headers: { "Content-Type": "application/json" },
          cache: "no-store",
          body: JSON.stringify({
            senderId: this.clientId,
            baseConfigRevision,
            config: {
              tiles: state.tiles,
              giftRules: state.giftRules,
              appearance: state.appearance,
            },
          }),
        });
        let data: {
          ok?: boolean;
          conflict?: boolean;
          state?: Partial<GameState>;
          clients?: number;
        } = {};
        try {
          data = (await res.json()) as typeof data;
        } catch {
          data = {};
        }
        if (this.closed) return;
        if (typeof data.clients === "number") {
          this.onMessage({ type: "CLIENTS_COUNT", clients: data.clients });
        }
        const isConflict = res.status === 409 || Boolean(data.conflict);
        if (data.state) {
          const clean = sanitizeState(data.state);
          this.recordServerRevisions(clean);
          if (isConflict) {
            this.pendingConfigState = null;
            persistState(clean);
            this.onMessage({
              type: "STATE_SYNC",
              senderId: "server-conflict",
              state: clean,
              clients: data.clients,
              conflict: true,
            });
            break;
          }
          const queuedConfig = this.pendingConfigState as GameState | null;
          if (queuedConfig) {
            this.pendingConfigState = {
              ...queuedConfig,
              configRevision: this.serverConfigRevision,
              sessionRevision: this.serverSessionRevision,
            };
          } else {
            if (!this.hasPendingSessionSync()) {
              persistState(clean);
            }
            this.onMessage({
              type: "STATE_SYNC",
              senderId: "server-ack",
              state: clean,
              clients: data.clients,
              conflict: false,
            });
          }
        } else if (!res.ok) {
          break;
        }
      }
    } catch {
      // ignore offline
    } finally {
      this.inFlightConfigPost = false;
    }
  }

  private async flushSessionQueue(): Promise<void> {
    if (this.inFlightSessionPost || !this.bootstrapped || this.closed) {
      return;
    }
    this.inFlightSessionPost = true;
    try {
      while (this.pendingSessionState && !this.closed) {
        const state = this.pendingSessionState;
        this.pendingSessionState = null;
        const baseSessionRevision = Math.max(
          state.sessionRevision ?? 0,
          this.serverSessionRevision,
        );
        const res = await this.fetchImpl(`/api/session`, {
          method: "POST",
          headers: { "Content-Type": "application/json" },
          cache: "no-store",
          body: JSON.stringify({
            senderId: this.clientId,
            baseSessionRevision,
            session: {
              players: state.players,
              selectedPlayerId: state.selectedPlayerId,
              logs: state.logs,
              lastRoll: state.lastRoll,
            },
          }),
        });
        let data: {
          ok?: boolean;
          conflict?: boolean;
          state?: Partial<GameState>;
          clients?: number;
        } = {};
        try {
          data = (await res.json()) as typeof data;
        } catch {
          data = {};
        }
        if (this.closed) return;
        if (typeof data.clients === "number") {
          this.onMessage({ type: "CLIENTS_COUNT", clients: data.clients });
        }
        const isConflict = res.status === 409 || Boolean(data.conflict);
        if (data.state) {
          const clean = sanitizeState(data.state);
          this.recordServerRevisions(clean);
          if (isConflict) {
            this.pendingSessionState = null;
            persistState(clean);
            this.onMessage({
              type: "STATE_SYNC",
              senderId: "server-conflict",
              state: clean,
              clients: data.clients,
              conflict: true,
            });
            break;
          }
          const queuedSession = this.pendingSessionState as GameState | null;
          if (queuedSession) {
            this.pendingSessionState = {
              ...queuedSession,
              configRevision: this.serverConfigRevision,
              sessionRevision: this.serverSessionRevision,
            };
          } else {
            if (!this.hasPendingConfigSync()) {
              persistState(clean);
            }
            this.onMessage({
              type: "STATE_SYNC",
              senderId: "server-ack",
              state: clean,
              clients: data.clients,
              conflict: false,
            });
          }
        } else if (!res.ok) {
          break;
        }
      }
    } catch {
      // ignore offline
    } finally {
      this.inFlightSessionPost = false;
    }
  }

  private async postFullStateNow(state: GameState, force: boolean) {
    try {
      const baseConfigRevision = Math.max(
        state.configRevision ?? 0,
        this.serverConfigRevision,
      );
      const baseSessionRevision = Math.max(
        state.sessionRevision ?? 0,
        this.serverSessionRevision,
      );
      const res = await this.fetchImpl(`/api/state`, {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        cache: "no-store",
        body: JSON.stringify({
          senderId: this.clientId,
          baseConfigRevision,
          baseSessionRevision,
          force,
          state,
        }),
      });
      let data: {
        ok?: boolean;
        conflict?: boolean;
        state?: Partial<GameState>;
        clients?: number;
      } = {};
      try {
        data = (await res.json()) as typeof data;
      } catch {
        data = {};
      }
      if (this.closed) return;
      if (typeof data.clients === "number") {
        this.onMessage({ type: "CLIENTS_COUNT", clients: data.clients });
      }
      const isConflict = res.status === 409 || Boolean(data.conflict);
      if (data.state) {
        const clean = sanitizeState(data.state);
        this.recordServerRevisions(clean);
        persistState(clean);
        this.onMessage({
          type: "STATE_SYNC",
          senderId: isConflict ? "server-conflict" : "server-ack",
          state: clean,
          clients: data.clients,
          conflict: isConflict,
        });
      }
    } catch {
      // ignore offline
    }
  }

  broadcastConfig(state: GameState): void {
    const stamped: GameState = {
      ...state,
      configRevision: Math.max(state.configRevision ?? 0, this.serverConfigRevision),
      sessionRevision: Math.max(state.sessionRevision ?? 0, this.serverSessionRevision),
    };
    persistState(stamped);
    this.channel?.postMessage({
      type: "STATE_SYNC",
      senderId: this.clientId,
      state: stamped,
    } satisfies SyncMessage);

    // 单飞串行 + 尾包节流，避免高频滑块/取色拖动自我触发 409
    this.pendingConfigState = stamped;
    if (!this.bootstrapped || this.inFlightConfigPost) {
      return;
    }
    this.scheduleConfigFlush(this.throttleMs);
  }

  broadcastSession(state: GameState): void {
    const stamped: GameState = {
      ...state,
      configRevision: Math.max(state.configRevision ?? 0, this.serverConfigRevision),
      sessionRevision: Math.max(state.sessionRevision ?? 0, this.serverSessionRevision),
    };
    persistState(stamped);
    this.channel?.postMessage({
      type: "STATE_SYNC",
      senderId: this.clientId,
      state: stamped,
    } satisfies SyncMessage);

    this.pendingSessionState = stamped;
    if (!this.bootstrapped || this.inFlightSessionPost) {
      return;
    }
    void this.flushSessionQueue();
  }

  broadcastFullState(state: GameState, force = true): void {
    persistState(state);
    if (this.configThrottleTimer !== null) {
      globalThis.clearTimeout(this.configThrottleTimer);
      this.configThrottleTimer = null;
    }
    this.pendingConfigState = null;
    this.pendingSessionState = null;
    this.channel?.postMessage({
      type: "STATE_SYNC",
      senderId: this.clientId,
      state,
    } satisfies SyncMessage);
    if (!this.bootstrapped && !force) {
      this.pendingFullState = { state, force };
      return;
    }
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
      this.markRollSeen(rollEvent.rollId);
      const baseSessionRevision = Math.max(
        state.sessionRevision ?? 0,
        this.serverSessionRevision,
      );
      const res = await this.fetchImpl(`/api/roll`, {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        cache: "no-store",
        body: JSON.stringify({
          senderId: this.clientId,
          baseSessionRevision,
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
          this.recordServerRevisions(clean);
          persistState(clean);
        }
        return { ok: false, conflict: true, state: clean };
      }
      if (!res.ok || !data.ok) {
        return { ok: false };
      }
      const clean = data.state ? sanitizeState(data.state) : state;
      this.recordServerRevisions(clean);
      if (!this.hasPendingConfigSync() && !this.hasPendingSessionSync()) {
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
      globalThis.clearTimeout(this.reconnectTimer);
      this.reconnectTimer = null;
    }
    if (this.configThrottleTimer !== null) {
      globalThis.clearTimeout(this.configThrottleTimer);
      this.configThrottleTimer = null;
    }
    this.pendingConfigState = null;
    this.pendingSessionState = null;
    this.pendingFullState = null;
    this.eventSource?.close();
    this.eventSource = null;
    this.channel?.close();
    this.channel = null;
  }
}
