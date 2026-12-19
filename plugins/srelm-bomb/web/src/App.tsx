import { useEffect, useMemo, useRef, useState } from 'react'
import {
  cloudSession,
  detectAndInitLocal,
  extractQueryParam,
  subscribeLocalState,
} from './api/client'
import {
  DEFAULT_THEME_ID,
  buildThemeCSSVars,
  getThemePreset,
  isEffectiveLightTheme,
} from './themes'
import { soundEngine } from './utils/sound'
import type { OverlayLayout, RuntimeInfo, StateSnapshot, ThemeID, UIStyle } from './types'
import { CloudLobbyView } from './views/CloudLobbyView'
import { ControlView } from './views/ControlView'
import { OverlayView } from './views/OverlayView'

function parseViewMode(): {
  isOverlay: boolean
  layoutOverride: OverlayLayout | null
  styleOverride: UIStyle | null
  roomCode: string
} {
  const path = window.location.pathname.toLowerCase()
  const modeParam = extractQueryParam('mode').toLowerCase()
  const layoutParam = extractQueryParam('layout').toLowerCase()
  const styleParam = extractQueryParam('style').toLowerCase()
  const roomCode = extractQueryParam('room').toUpperCase()
  const isOverlay = path.endsWith('/overlay') || modeParam === 'overlay'
  let layoutOverride: OverlayLayout | null = null
  if (layoutParam === 'landscape' || layoutParam === 'portrait' || layoutParam === 'compact') {
    layoutOverride = layoutParam
  }
  let styleOverride: UIStyle | null = null
  if (styleParam === 'glass' || styleParam === 'minimal') {
    styleOverride = styleParam
  }
  return { isOverlay, layoutOverride, styleOverride, roomCode }
}

export default function App() {
  const { isOverlay, layoutOverride, styleOverride, roomCode } = useMemo(() => parseViewMode(), [])
  const [state, setState] = useState<StateSnapshot | null>(null)
  const [info, setInfo] = useState<RuntimeInfo | null>(null)
  const [cloudLobby, setCloudLobby] = useState(false)
  const [lobbyThemeId, setLobbyThemeId] = useState<ThemeID>(DEFAULT_THEME_ID)
  const [lobbyUIStyle, setLobbyUIStyle] = useState<UIStyle>('glass')
  const [error, setError] = useState('')
  const [toast, setToast] = useState<{ msg: string; tone: 'info' | 'error' | 'ok' } | null>(null)
  const lastSeqRef = useRef<number>(0)
  const toastTimerRef = useRef<number | null>(null)

  const showToast = (msg: string, tone: 'info' | 'error' | 'ok' = 'info') => {
    setToast({ msg, tone })
    if (toastTimerRef.current) {
      window.clearTimeout(toastTimerRef.current)
    }
    toastTimerRef.current = window.setTimeout(() => setToast(null), 2600)
  }

  useEffect(() => {
    document.body.classList.toggle('is-overlay-body', isOverlay)
    return () => {
      document.body.classList.remove('is-overlay-body')
    }
  }, [isOverlay])

  useEffect(() => {
    let active = true
    let unsub: (() => void) | null = null

    const handleNext = (snap: StateSnapshot) => {
      if (!active) return
      setState(snap)
      setCloudLobby(false)
      const seq = snap.lastEffect?.seq ?? 0
      if (seq > lastSeqRef.current) {
        const hadPrev = lastSeqRef.current > 0
        lastSeqRef.current = seq
        if (hadPrev && snap.settings.soundEnabled && snap.settings.soundVolume > 0 && !isOverlay) {
          const eff = snap.lastEffect
          if (eff?.kind === 'boom') {
            soundEngine.playBoom(snap.settings.soundVolume)
          } else if (eff?.kind === 'signup') {
            soundEngine.playSignup(snap.settings.soundVolume)
          } else if (eff?.kind === 'safe') {
            if (eff.cutAxis === 'radar') {
              soundEngine.playRadar(eff.radarHeat, snap.settings.soundVolume)
            } else {
              soundEngine.playSafe(eff.eliminatedNumbers?.length ?? 1, snap.settings.soundVolume)
            }
          }
        }
      }
    }

    detectAndInitLocal()
      .then((res) => {
        if (!active) return
        setInfo(res.info)
        if (res.mode === 'local') {
          lastSeqRef.current = res.state.lastEffect?.seq ?? 0
          setState(res.state)
          unsub = subscribeLocalState(handleNext)
          return
        }
        cloudSession.setHandlers(handleNext, (msg) => {
          if (active) showToast(msg, 'error')
        })
        if (isOverlay) {
          if (!roomCode) {
            setError('请在 OBS 浏览器源 URL 中附带 ?room=6位房间码')
            return
          }
          cloudSession
            .watchRoom(roomCode)
            .then((snap) => {
              if (!active) return
              lastSeqRef.current = snap.lastEffect?.seq ?? 0
              setState(snap)
            })
            .catch((err) => {
              if (active) setError(err instanceof Error ? err.message : '旁观房间失败')
            })
        } else {
          setCloudLobby(true)
        }
      })
      .catch((err) => {
        if (!active) return
        setError(err instanceof Error ? err.message : '连接失败')
      })

    return () => {
      active = false
      if (unsub) unsub()
      if (toastTimerRef.current) window.clearTimeout(toastTimerRef.current)
    }
  }, [isOverlay, roomCode])

  const activeThemeId: ThemeID = state ? state.settings.themeId : lobbyThemeId
  const customEnabled = state ? state.settings.customThemeEnabled : false

  const themeVars = useMemo(() => {
    if (!state) return buildThemeCSSVars(lobbyThemeId, false)
    return buildThemeCSSVars(
      state.settings.themeId,
      state.settings.customThemeEnabled,
      state.settings.customColors,
    )
  }, [state, lobbyThemeId])

  const isLightTheme = state
    ? isEffectiveLightTheme(state.settings.themeId, state.settings.customThemeEnabled, state.settings.customColors)
    : getThemePreset(lobbyThemeId).isLight

  const stylePreset = customEnabled ? 'tactile' : getThemePreset(activeThemeId).stylePreset
  const activeUIStyle: UIStyle =
    isOverlay && styleOverride
      ? styleOverride
      : state
        ? state.settings.uiStyle || 'glass'
        : lobbyUIStyle

  if (error) {
    return (
      <div
        className={`boot-screen ${isLightTheme ? 'theme-light' : ''}`}
        style={themeVars}
        data-style={stylePreset}
        data-ui={activeUIStyle}
      >
        <div className="boot-card">
          <strong>无法加载数字炸弹</strong>
          <p>{error}</p>
        </div>
      </div>
    )
  }

  if (cloudLobby && !state && !isOverlay) {
    return (
      <div
        className={`app-root mode-control ${isLightTheme ? 'theme-light' : 'theme-dark'}`}
        style={themeVars}
        data-style={stylePreset}
        data-ui={activeUIStyle}
      >
        <CloudLobbyView
          previewThemeId={lobbyThemeId}
          onPreviewThemeChange={setLobbyThemeId}
          previewUIStyle={lobbyUIStyle}
          onPreviewUIStyleChange={setLobbyUIStyle}
          onJoined={(snap) => {
            lastSeqRef.current = snap.lastEffect?.seq ?? 0
            setState(snap)
            setCloudLobby(false)
          }}
          onToast={showToast}
        />
        {toast && <div className={`toast toast-${toast.tone}`}>{toast.msg}</div>}
      </div>
    )
  }

  if (!state) {
    return (
      <div
        className={`boot-screen ${isLightTheme ? 'theme-light' : ''}`}
        style={themeVars}
        data-style={stylePreset}
        data-ui={activeUIStyle}
      >
        <div className="boot-card">正在初始化棋盘…</div>
      </div>
    )
  }

  return (
    <div
      className={`app-root ${isOverlay ? 'mode-overlay' : 'mode-control'} ${isLightTheme ? 'theme-light' : 'theme-dark'}`}
      style={themeVars}
      data-style={stylePreset}
      data-ui={activeUIStyle}
    >
      {isOverlay ? (
        <OverlayView state={state} layoutOverride={layoutOverride} styleOverride={styleOverride} />
      ) : (
        <ControlView
          state={state}
          info={info}
          onState={setState}
          onLeaveCloud={() => {
            setState(null)
            setCloudLobby(true)
          }}
          onToast={showToast}
        />
      )}
      {toast && !isOverlay && (
        <div className={`toast toast-${toast.tone}`}>{toast.msg}</div>
      )}
    </div>
  )
}
