import type { OverlayLayout, RuntimeInfo, Settings, StateSnapshot, UIStyle } from '../types'

export const DEFAULT_CLOUD_WS_URL = 'wss://bomb.app.srelm.cn/ws'
export const DEFAULT_CLOUD_WEB_BASE = 'https://bomb.app.srelm.cn'

const NICK_STORAGE_KEY = 'srelm_bomb_nickname'

export function getSavedNickname(): string {
  try {
    return window.localStorage.getItem(NICK_STORAGE_KEY) || ''
  } catch {
    return ''
  }
}

export function saveNickname(name: string): void {
  try {
    window.localStorage.setItem(NICK_STORAGE_KEY, name.trim().slice(0, 24))
  } catch {
    // ignore storage quota / privacy mode
  }
}

export function extractQueryParam(key: string): string {
  try {
    return new URLSearchParams(window.location.search).get(key)?.trim() ?? ''
  } catch {
    return ''
  }
}

export function publicWebBaseFromServerUrl(serverUrl?: string): string {
  const raw = (serverUrl || '').trim()
  if (!raw) return DEFAULT_CLOUD_WEB_BASE
  try {
    const withScheme = raw.includes('://') ? raw : `ws://${raw}`
    const u = new URL(withScheme)
    const scheme = u.protocol === 'wss:' || u.protocol === 'https:' ? 'https:' : 'http:'
    return `${scheme}//${u.host}`
  } catch {
    return DEFAULT_CLOUD_WEB_BASE
  }
}

export function buildInviteUrl(webBase: string, roomCode: string): string {
  const code = roomCode.trim().toUpperCase()
  if (!code) return ''
  const base = (webBase || DEFAULT_CLOUD_WEB_BASE).replace(/\/+$/, '')
  return `${base}/?room=${encodeURIComponent(code)}`
}

export function buildCloudObsUrl(
  webBase: string,
  roomCode: string,
  layout?: OverlayLayout | string,
  style?: UIStyle | string,
): string {
  const code = roomCode.trim().toUpperCase()
  if (!code) return ''
  const base = (webBase || DEFAULT_CLOUD_WEB_BASE).replace(/\/+$/, '')
  const u = new URL(`${base}/overlay`)
  u.searchParams.set('room', code)
  if (layout === 'landscape' || layout === 'portrait' || layout === 'compact') {
    u.searchParams.set('layout', layout)
  }
  if (style === 'glass' || style === 'minimal') {
    u.searchParams.set('style', style)
  }
  return u.toString()
}

let cachedWriteToken = extractQueryParam('token')
let activeMode: 'local' | 'cloud' = 'local'

export function getActiveMode(): 'local' | 'cloud' {
  return activeMode
}

export async function detectAndInitLocal(): Promise<{ mode: 'local'; state: StateSnapshot; info: RuntimeInfo } | { mode: 'cloud'; info: RuntimeInfo }> {
  const token = extractQueryParam('token')
  const origin = window.location.origin
  const port = Number(window.location.port) || (window.location.protocol === 'https:' ? 443 : 80)

  // If explicit ?token= is present, prefer local plugin mode immediately.
  if (token) {
    try {
      const res = await fetch(`/api/state?token=${encodeURIComponent(token)}`, { cache: 'no-store' })
      if (res.ok) {
        const data = (await res.json()) as { ok: boolean; state: StateSnapshot; port?: number; writeToken?: string }
        activeMode = 'local'
        if (data.writeToken) cachedWriteToken = data.writeToken
        const p = data.port ?? port
        const q = cachedWriteToken ? `?token=${encodeURIComponent(cachedWriteToken)}` : ''
        return {
          mode: 'local',
          state: data.state,
          info: {
            mode: 'local',
            port: p,
            token: cachedWriteToken,
            obsUrl: `${origin}/overlay${q}`,
            controlUrl: `${origin}/control${q}`,
            publicWebBase: publicWebBaseFromServerUrl(data.state.multiplayer?.serverUrl || DEFAULT_CLOUD_WS_URL),
            version: '1.0.3',
          },
        }
      }
    } catch {
      // fall through to cloud probe
    }
  }

  // Probe local plugin API (works when cookie session is already established).
  try {
    const res = await fetch('/api/state', { cache: 'no-store' })
    const ct = res.headers.get('content-type') || ''
    if (res.ok && ct.includes('application/json')) {
      const data = (await res.json()) as { ok: boolean; state: StateSnapshot; port?: number; writeToken?: string }
      if (data.ok && data.state) {
        activeMode = 'local'
        if (data.writeToken) cachedWriteToken = data.writeToken
        const p = data.port ?? port
        const q = cachedWriteToken ? `?token=${encodeURIComponent(cachedWriteToken)}` : ''
        return {
          mode: 'local',
          state: data.state,
          info: {
            mode: 'local',
            port: p,
            token: cachedWriteToken,
            obsUrl: `${origin}/overlay${q}`,
            controlUrl: `${origin}/control${q}`,
            publicWebBase: publicWebBaseFromServerUrl(data.state.multiplayer?.serverUrl || DEFAULT_CLOUD_WS_URL),
            version: '1.0.3',
          },
        }
      }
    } else if (res.status === 401) {
      // Local plugin server responded with 401 Unauthorized -> do not silently switch to cloud!
      throw new Error('缺少有效的访问令牌，请从 Srelm 底座重新打开控制台或复制完整 OBS 链接。')
    }
  } catch (err) {
    if (err instanceof Error && err.message.includes('访问令牌')) {
      throw err
    }
  }

  // Otherwise we are running on the public cloud room server (e.g. https://bomb.app.srelm.cn).
  activeMode = 'cloud'
  return {
    mode: 'cloud',
    info: {
      mode: 'cloud',
      port,
      token: '',
      obsUrl: `${origin}/overlay`,
      controlUrl: origin,
      publicWebBase: origin,
      version: '1.0.3',
    },
  }
}

export function subscribeLocalState(onState: (snap: StateSnapshot) => void): () => void {
  const token = extractQueryParam('token')
  const sseUrl = token ? `/api/events?token=${encodeURIComponent(token)}` : '/api/events'
  const es = new EventSource(sseUrl)
  const handle = (ev: MessageEvent) => {
    try {
      const snap = JSON.parse(String(ev.data)) as StateSnapshot
      onState(snap)
    } catch {
      // ignore malformed frame
    }
  }
  es.addEventListener('state', handle as EventListener)
  return () => {
    es.removeEventListener('state', handle as EventListener)
    es.close()
  }
}

// ====== Cloud Direct WebSocket Session ======

interface CloudEnvelope {
  type: string
  reqId?: string
  payload?: unknown
  error?: string
}

class CloudSession {
  private ws: WebSocket | null = null
  private reqSeq = 0
  private pending = new Map<string, { resolve: (e: CloudEnvelope) => void; reject: (err: Error) => void }>()
  private onState: ((s: StateSnapshot) => void) | null = null
  private onError: ((msg: string) => void) | null = null
  private manualClose = false
  private reconnectTimer: number | null = null
  private lastJoin: { kind: 'join' | 'watch'; roomCode: string; streamerName: string; secret: string } | null = null

  private wsUrl(): string {
    const proto = window.location.protocol === 'https:' ? 'wss:' : 'ws:'
    return `${proto}//${window.location.host}/ws`
  }

  setHandlers(onState: (s: StateSnapshot) => void, onError: (msg: string) => void) {
    this.onState = onState
    this.onError = onError
  }

  private async ensureConnected(): Promise<WebSocket> {
    if (this.ws && this.ws.readyState === WebSocket.OPEN) {
      return this.ws
    }
    this.manualClose = false
    return new Promise((resolve, reject) => {
      const ws = new WebSocket(this.wsUrl())
      this.ws = ws
      const timer = window.setTimeout(() => {
        ws.close()
        reject(new Error('连接联机服务器超时'))
      }, 8000)

      ws.addEventListener('open', () => {
        window.clearTimeout(timer)
        resolve(ws)
      }, { once: true })

      ws.addEventListener('error', () => {
        window.clearTimeout(timer)
        reject(new Error('无法连接到联机服务器'))
      }, { once: true })

      ws.addEventListener('message', (ev) => {
        try {
          const env = JSON.parse(String(ev.data)) as CloudEnvelope
          if (env.reqId && this.pending.has(env.reqId)) {
            const p = this.pending.get(env.reqId)!
            this.pending.delete(env.reqId)
            if (env.type === 'error') {
              p.reject(new Error(env.error || '请求失败'))
            } else {
              p.resolve(env)
            }
            if (env.type === 'error') return
          }
          if (env.type === 'room_joined' || env.type === 'room_state') {
            const snap = env.payload as StateSnapshot
            if (snap) {
              snap.multiplayer.serverUrl = this.wsUrl()
              this.onState?.(snap)
            }
          } else if (env.type === 'error' && env.error) {
            this.onError?.(env.error)
          }
        } catch {
          // ignore malformed frame
        }
      })

      ws.addEventListener('close', () => {
        if (this.ws === ws) this.ws = null
        for (const [, p] of this.pending) {
          p.reject(new Error('联机连接已断开'))
        }
        this.pending.clear()
        if (!this.manualClose && this.lastJoin) {
          this.scheduleReconnect()
        }
      })
    })
  }

  private scheduleReconnect() {
    if (this.reconnectTimer !== null) return
    this.reconnectTimer = window.setTimeout(() => {
      this.reconnectTimer = null
      const lj = this.lastJoin
      if (!lj || this.manualClose) return
      const retry = lj.kind === 'watch'
        ? this.watchRoom(lj.roomCode, lj.secret)
        : this.joinRoom(lj.roomCode, lj.streamerName, lj.secret)
      void retry.catch(() => this.scheduleReconnect())
    }, 2000)
  }

  private async request(type: string, payload: unknown, timeoutMs = 8000): Promise<CloudEnvelope> {
    const ws = await this.ensureConnected()
    const reqId = `w-${++this.reqSeq}`
    return new Promise((resolve, reject) => {
      const timer = window.setTimeout(() => {
        this.pending.delete(reqId)
        reject(new Error('等待服务器响应超时'))
      }, timeoutMs)
      this.pending.set(reqId, {
        resolve: (e) => {
          window.clearTimeout(timer)
          resolve(e)
        },
        reject: (err) => {
          window.clearTimeout(timer)
          reject(err)
        },
      })
      ws.send(JSON.stringify({ type, reqId, payload }))
    })
  }

  async createRoom(opts: {
    streamerName: string
    secret?: string
    mode?: Settings['mode']
    themeId?: Settings['themeId']
    uiStyle?: UIStyle
    allowAudienceDanmu: boolean
    sharedControl: boolean
  }): Promise<StateSnapshot> {
    this.lastJoin = null
    const name = opts.streamerName.trim() || '房主'
    saveNickname(name)
    const env = await this.request('create_room', {
      streamerName: name,
      secret: opts.secret || '',
      allowAudienceDanmu: opts.allowAudienceDanmu,
      sharedControl: opts.sharedControl,
      settings: {
        mode: opts.mode || 'standard',
        themeId: opts.themeId || 'mint-breeze',
        uiStyle: opts.uiStyle || 'glass',
        minNumber: 1,
        maxNumber: 100,
        bombCount: 1,
        hostName: name,
        hostParticipates: true,
        joinKeywords: ['加入', '参加', '1'],
        maxPlayers: 12,
        soundEnabled: true,
        soundVolume: 0.7,
        overlayLayout: 'portrait',
      },
    })
    const snap = env.payload as StateSnapshot
    snap.multiplayer.serverUrl = this.wsUrl()
    this.lastJoin = { kind: 'join', roomCode: snap.multiplayer.roomCode || '', streamerName: name, secret: opts.secret || '' }
    return snap
  }

  async joinRoom(roomCode: string, streamerName: string, secret = ''): Promise<StateSnapshot> {
    const code = roomCode.trim().toUpperCase()
    const name = streamerName.trim() || '联机主播'
    saveNickname(name)
    const env = await this.request('join_room', { roomCode: code, streamerName: name, secret })
    const snap = env.payload as StateSnapshot
    snap.multiplayer.serverUrl = this.wsUrl()
    this.lastJoin = { kind: 'join', roomCode: code, streamerName: name, secret }
    return snap
  }

  async watchRoom(roomCode: string, secret = ''): Promise<StateSnapshot> {
    const code = roomCode.trim().toUpperCase()
    const env = await this.request('watch_room', { roomCode: code, secret })
    const snap = env.payload as StateSnapshot
    snap.multiplayer.serverUrl = this.wsUrl()
    this.lastJoin = { kind: 'watch', roomCode: code, streamerName: '', secret }
    return snap
  }

  sendAction(actionType: string, payload: unknown): void {
    if (!this.ws || this.ws.readyState !== WebSocket.OPEN) {
      this.onError?.('尚未连接至房间服务器')
      return
    }
    const reqId = `a-${++this.reqSeq}`
    this.ws.send(JSON.stringify({
      type: 'action',
      reqId,
      payload: { actionType, payload: payload ?? {} },
    }))
  }

  leave(): void {
    this.manualClose = true
    this.lastJoin = null
    if (this.reconnectTimer !== null) {
      window.clearTimeout(this.reconnectTimer)
      this.reconnectTimer = null
    }
    if (this.ws && this.ws.readyState === WebSocket.OPEN) {
      this.ws.send(JSON.stringify({ type: 'leave_room' }))
    }
    this.ws?.close()
    this.ws = null
  }
}

export const cloudSession = new CloudSession()

export async function dispatchAction(
  actionType: string,
  payload: unknown = {},
  options?: { keepalive?: boolean },
): Promise<{ ok: boolean; error?: string; state?: StateSnapshot }> {
  if (activeMode === 'cloud') {
    if (actionType === 'mp_leave') {
      cloudSession.leave()
      return { ok: true }
    }
    if (actionType === 'mp_update_options') {
      cloudSession.sendAction('update_room_options', payload)
      return { ok: true }
    }
    cloudSession.sendAction(actionType, payload)
    return { ok: true }
  }

  const headers: Record<string, string> = { 'Content-Type': 'application/json' }
  if (cachedWriteToken) {
    headers['X-Srelm-Token'] = cachedWriteToken
  }
  const res = await fetch('/api/action', {
    method: 'POST',
    headers,
    body: JSON.stringify({ actionType, payload: payload ?? {} }),
    keepalive: Boolean(options?.keepalive),
  })
  const data = (await res.json().catch(() => ({ ok: false, error: `HTTP ${res.status}` }))) as {
    ok: boolean
    error?: string
    state?: StateSnapshot
  }
  return data
}

export async function copyToClipboard(text: string): Promise<boolean> {
  if (navigator.clipboard?.writeText) {
    try {
      await navigator.clipboard.writeText(text)
      return true
    } catch {
      // fallback below
    }
  }
  const el = document.createElement('textarea')
  el.value = text
  el.style.position = 'fixed'
  el.style.opacity = '0'
  document.body.appendChild(el)
  el.select()
  const ok = document.execCommand('copy')
  document.body.removeChild(el)
  return ok
}

export function openUrlInNewTab(target: string): void {
  window.open(target, '_blank', 'noopener,noreferrer')
}
