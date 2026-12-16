import type {
  CopybookSettings,
  InkStroke,
  LiveStrokePayload,
  Rule,
  RuntimeSnapshot,
  StrokeCharData,
} from "./types";

interface DesktopBridgeAPI {
  GetRuntimeInfo?: () => Promise<{
    httpBase: string;
    wsUrl: string;
    browserSourceUrl: string;
    alwaysOnTop: boolean;
    isDesktop: boolean;
  }>;
  SetAlwaysOnTop?: (on: boolean) => Promise<boolean>;
  HideWindow?: () => Promise<void>;
  ShowWindow?: () => Promise<void>;
  SavePNGDataURL?: (defaultFileName: string, dataURL: string) => Promise<string>;
}

declare global {
  interface Window {
    go?: {
      main?: {
        DesktopBridge?: DesktopBridgeAPI;
      };
    };
  }
}

export function getDesktopBridge(): DesktopBridgeAPI | null {
  return window.go?.main?.DesktopBridge ?? null;
}

async function postJSON<T>(url: string, body: unknown): Promise<T> {
  const res = await fetch(url, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(body),
  });
  const data = (await res.json()) as T & { ok?: boolean; error?: string };
  if (!res.ok || data.ok === false) {
    throw new Error(data.error || `HTTP ${res.status}`);
  }
  return data;
}

export async function fetchRuntimeInfo(): Promise<{
  httpBase: string;
  wsUrl: string;
  browserSourceUrl: string;
  isDesktop: boolean;
}> {
  const bridge = getDesktopBridge();
  if (bridge?.GetRuntimeInfo) {
    try {
      return await bridge.GetRuntimeInfo();
    } catch {
      // fallback to /api/runtime
    }
  }
  const res = await fetch("/api/runtime");
  if (!res.ok) {
    const proto = window.location.protocol === "https:" ? "wss:" : "ws:";
    return {
      httpBase: window.location.origin,
      wsUrl: `${proto}//${window.location.host}/ws`,
      browserSourceUrl: `${window.location.origin}/?mode=overlay`,
      isDesktop: false,
    };
  }
  return res.json();
}

export async function fetchState(): Promise<RuntimeSnapshot> {
  const res = await fetch("/api/state");
  const data = (await res.json()) as { ok: boolean; state: RuntimeSnapshot; error?: string };
  if (!res.ok || !data.ok) {
    throw new Error(data.error || "加载状态失败");
  }
  return data.state;
}

export async function completeCharAPI(
  cardId: string,
  charIndex: number,
  strokes: InkStroke[],
): Promise<RuntimeSnapshot> {
  const data = await postJSON<{ state: RuntimeSnapshot }>("/api/char/complete", {
    cardId,
    charIndex,
    strokes,
  });
  return data.state;
}

export async function skipCharAPI(cardId: string, charIndex: number): Promise<RuntimeSnapshot> {
  const data = await postJSON<{ state: RuntimeSnapshot }>("/api/char/skip", {
    cardId,
    charIndex,
  });
  return data.state;
}

export async function selectCardAPI(cardId: string, charIndex: number): Promise<RuntimeSnapshot> {
  const data = await postJSON<{ state: RuntimeSnapshot }>("/api/card/select", {
    cardId,
    charIndex,
  });
  return data.state;
}

export async function sealCardAPI(cardId: string): Promise<RuntimeSnapshot> {
  const data = await postJSON<{ state: RuntimeSnapshot }>("/api/card/seal", { cardId });
  return data.state;
}

export async function deleteCardAPI(cardId: string): Promise<RuntimeSnapshot> {
  const data = await postJSON<{ state: RuntimeSnapshot }>("/api/card/delete", { cardId });
  return data.state;
}

export async function addManualCardAPI(uname: string, text: string): Promise<RuntimeSnapshot> {
  const data = await postJSON<{ state: RuntimeSnapshot }>("/api/card/manual", { uname, text });
  return data.state;
}

export async function clearQueueAPI(): Promise<RuntimeSnapshot> {
  const data = await postJSON<{ state: RuntimeSnapshot }>("/api/queue/clear", {});
  return data.state;
}

export async function updateSettingsAPI(settings: CopybookSettings): Promise<RuntimeSnapshot> {
  const data = await postJSON<{ state: RuntimeSnapshot }>("/api/settings", settings);
  return data.state;
}

export async function saveRulesAPI(rules: Rule[]): Promise<RuntimeSnapshot> {
  const data = await postJSON<{ state: RuntimeSnapshot }>("/api/rules", { rules });
  return data.state;
}

const strokeCache = new Map<string, StrokeCharData | null>();

export async function fetchCharStrokes(ch: string): Promise<StrokeCharData | null> {
  if (!ch) return null;
  if (strokeCache.has(ch)) {
    return strokeCache.get(ch) ?? null;
  }
  try {
    const res = await fetch(`/api/strokes?char=${encodeURIComponent(ch)}`);
    if (!res.ok) {
      strokeCache.set(ch, null);
      return null;
    }
    const data = (await res.json()) as StrokeCharData;
    strokeCache.set(ch, data);
    return data;
  } catch {
    return null;
  }
}

export async function fetchSystemFonts(refresh = false): Promise<string[]> {
  try {
    const res = await fetch(`/api/system-fonts${refresh ? "?refresh=1" : ""}`);
    const data = (await res.json()) as { ok: boolean; fonts: string[] };
    return Array.isArray(data.fonts) ? data.fonts : [];
  } catch {
    return ["KaiTi", "FangSong", "SimSun", "SimHei", "Microsoft YaHei"];
  }
}

export async function uploadCustomFont(file: File): Promise<{ url: string; fileName: string }> {
  const buf = await file.arrayBuffer();
  const res = await fetch(`/api/custom-font?name=${encodeURIComponent(file.name)}`, {
    method: "POST",
    body: buf,
  });
  const data = (await res.json()) as {
    ok: boolean;
    customFont?: { url: string; fileName: string };
    error?: string;
  };
  if (!res.ok || !data.ok || !data.customFont) {
    throw new Error(data.error || "上传字体失败");
  }
  return data.customFont;
}

export async function deleteCustomFont(): Promise<void> {
  await fetch("/api/custom-font", { method: "DELETE" });
}

export async function savePNGWithNativeFallback(fileName: string, dataUrl: string): Promise<string> {
  const bridge = getDesktopBridge();
  if (bridge?.SavePNGDataURL) {
    return bridge.SavePNGDataURL(fileName, dataUrl);
  }
  const a = document.createElement("a");
  a.href = dataUrl;
  a.download = fileName;
  document.body.appendChild(a);
  a.click();
  document.body.removeChild(a);
  return fileName;
}

let loadedFontUrl = "";
export async function ensureCustomFontLoaded(fontUrl?: string): Promise<void> {
  if (!fontUrl || fontUrl === loadedFontUrl) return;
  try {
    const face = new FontFace("CopybookCustomFont", `url(${fontUrl})`);
    const loaded = await face.load();
    document.fonts.add(loaded);
    loadedFontUrl = fontUrl;
  } catch {
    // ignore broken font
  }
}

export function resolveFontFamilyCSS(fontFamily: string, hasCustomFont: boolean): string {
  if (fontFamily === "__custom__" && hasCustomFont) {
    return '"CopybookCustomFont", "KaiTi", "STKaiti", serif';
  }
  const safe = fontFamily.replace(/["\\]/g, "");
  return `"${safe}", "KaiTi", "STKaiti", "楷体", serif`;
}

export interface ObsPresetMeta {
  width: number;
  height: number;
  label: string;
  hint: string;
}

export function getObsPresetMeta(
  layout: "full" | "compact",
  orientation: "landscape" | "portrait",
): ObsPresetMeta {
  if (layout === "compact") {
    return {
      width: 340,
      height: 380,
      label: "紧凑单格版",
      hint: "只展示当前正在写的字，横竖屏直播间通用",
    };
  }
  if (orientation === "portrait") {
    return {
      width: 400,
      height: 680,
      label: "竖屏完整版",
      hint: "上方写大字、下方展示整段字帖墨迹，适合竖屏或侧边挂件",
    };
  }
  return {
    width: 840,
    height: 380,
    label: "横屏完整版",
    hint: "左侧写大字、右侧展示整段字帖墨迹，适合横屏直播间",
  };
}

export function buildObsUrl(
  baseOverlayUrl: string,
  opts?: {
    layout?: "full" | "compact";
    orientation?: "landscape" | "portrait";
    theme?: "transparent" | "paper";
  },
): string {
  try {
    const u = new URL(baseOverlayUrl);
    u.searchParams.set("mode", "overlay");
    if (opts?.layout) u.searchParams.set("layout", opts.layout);
    if (opts?.orientation) u.searchParams.set("orientation", opts.orientation);
    if (opts?.theme) u.searchParams.set("theme", opts.theme);
    return u.toString();
  } catch {
    return baseOverlayUrl;
  }
}

export class CopybookWSClient {
  private ws: WebSocket | null = null;
  private closed = false;
  private retryTimer: number | null = null;
  private wsUrl = "";

  constructor(
    private clientKind: "studio" | "overlay",
    private onStateSync: (snap: RuntimeSnapshot) => void,
    private onLiveStroke: (payload: LiveStrokePayload) => void,
    private onConnectionChange?: (connected: boolean) => void,
  ) {}

  connect(baseWsUrl: string) {
    const sep = baseWsUrl.includes("?") ? "&" : "?";
    this.wsUrl = `${baseWsUrl}${sep}client=${this.clientKind}`;
    this.closed = false;
    this.openSocket();
  }

  private openSocket() {
    if (this.closed || !this.wsUrl) return;
    try {
      const ws = new WebSocket(this.wsUrl);
      this.ws = ws;
      ws.onopen = () => {
        this.onConnectionChange?.(true);
      };
      ws.onmessage = (ev) => {
        try {
          const msg = JSON.parse(ev.data) as { type: string; data: unknown };
          if (msg.type === "state_sync" && msg.data) {
            this.onStateSync(msg.data as RuntimeSnapshot);
          } else if (msg.type === "live_stroke" && msg.data) {
            this.onLiveStroke(msg.data as LiveStrokePayload);
          }
        } catch {
          // ignore invalid frame
        }
      };
      ws.onclose = () => {
        this.onConnectionChange?.(false);
        this.ws = null;
        if (!this.closed) {
          this.retryTimer = window.setTimeout(() => this.openSocket(), 1500);
        }
      };
      ws.onerror = () => {
        ws.close();
      };
    } catch {
      this.onConnectionChange?.(false);
      if (!this.closed) {
        this.retryTimer = window.setTimeout(() => this.openSocket(), 2000);
      }
    }
  }

  sendLiveStroke(payload: LiveStrokePayload) {
    if (this.ws && this.ws.readyState === WebSocket.OPEN) {
      this.ws.send(JSON.stringify({ type: "live_stroke", data: payload }));
    }
  }

  dispose() {
    this.closed = true;
    if (this.retryTimer !== null) {
      clearTimeout(this.retryTimer);
      this.retryTimer = null;
    }
    this.ws?.close();
    this.ws = null;
  }
}
