import { useCallback, useEffect, useRef, useState, type CSSProperties } from "react";
import { CrossWindowSync, loadPersistedState } from "../engine/syncChannel";
import {
  buildSurfaceCssVars,
  findPresetById,
  syncUploadedFontFace,
  UI_STYLE_LIST,
} from "../engine/themeEngine";
import type {
  GameState,
  PalettePresetId,
  RollAnimationEvent,
  UIStyleId,
} from "../types/monopoly";
import { BackdropCanvas } from "./BackdropCanvas";
import { MonopolyBoard } from "./MonopolyBoard";
import { PlayerQueuePanel } from "./PlayerQueuePanel";
import { StudioButton } from "./ui/StudioControls";

/**
 * OBS 半透明浏览器源窗口 (?mode=overlay)
 * 全元素跟随画布自适应等比放大，同步自定义字体与字体比例。
 */
export function OverlayWindow() {
  const [state, setState] = useState<GameState>(() => loadPersistedState());
  const [activeRoll, setActiveRoll] = useState<RollAnimationEvent | null>(null);
  const [animatedPosOverride, setAnimatedPosOverride] = useState<{
    playerId: string;
    position: number;
  } | null>(null);
  const [previewTestBg, setPreviewTestBg] = useState(false);
  const [overlayScale, setOverlayScale] = useState(1);

  const rootRef = useRef<HTMLDivElement | null>(null);
  const playedRollIdsRef = useRef<Set<string>>(new Set());

  const params = new URLSearchParams(window.location.search);
  const queryOpacity = params.get("opacity");
  const queryStyle = params.get("style");
  const queryPreset = params.get("preset");
  const queryShowList = params.get("showList");
  const queryShowRules = params.get("showRules");
  const queryShowArrows = params.get("showArrows");

  const effectiveOpacity =
    queryOpacity !== null && !Number.isNaN(Number(queryOpacity))
      ? Math.min(100, Math.max(10, Number(queryOpacity)))
      : state.appearance.overlayOpacity;

  const validStyle = UI_STYLE_LIST.some((s) => s.id === queryStyle)
    ? (queryStyle as UIStyleId)
    : state.appearance.uiStyle;

  const queryPalette = queryPreset
    ? findPresetById(queryPreset as PalettePresetId)
    : null;

  const effectiveAppearance = {
    ...state.appearance,
    overlayOpacity: effectiveOpacity,
    uiStyle: validStyle,
    palette: queryPalette ?? state.appearance.palette,
  };

  const showList =
    queryShowList === "0"
      ? false
      : queryShowList === "1"
        ? true
        : state.appearance.showOverlayPlayerList;

  const showRules =
    queryShowRules === "0"
      ? false
      : queryShowRules === "1"
        ? true
        : state.appearance.showGiftRuleBar;

  const showArrows =
    queryShowArrows === "0"
      ? false
      : queryShowArrows === "1"
        ? true
        : state.appearance.showDirectionArrows;

  const syncRef = useRef<CrossWindowSync | null>(null);

  useEffect(() => {
    const el = rootRef.current;
    if (!el) return;
    const measure = () => {
      const rect = el.getBoundingClientRect();
      if (rect.width > 0 && rect.height > 0) {
        const s = Math.max(
          0.92,
          Math.min(1.9, Math.sqrt((rect.width * rect.height) / (1120 * 660))),
        );
        setOverlayScale(Math.round(s * 100) / 100);
      }
    };
    measure();
    const ro = new ResizeObserver(measure);
    ro.observe(el);
    return () => ro.disconnect();
  }, []);

  useEffect(() => {
    document.documentElement.classList.add("overlay-transparent");
    document.body.classList.add("overlay-transparent");

    const sync = new CrossWindowSync("overlay", (msg) => {
      if (msg.type === "STATE_SYNC") {
        setState(msg.state);
      } else if (msg.type === "ROLL_TRIGGER") {
        setState(msg.state);
        const rollId = msg.rollEvent?.rollId;
        if (rollId && playedRollIdsRef.current.has(rollId)) {
          return;
        }
        if (rollId) {
          playedRollIdsRef.current.add(rollId);
          if (playedRollIdsRef.current.size > 128) {
            const first = playedRollIdsRef.current.values().next().value;
            if (first) playedRollIdsRef.current.delete(first);
          }
        }
        setActiveRoll(msg.rollEvent);
      }
    });
    syncRef.current = sync;

    return () => {
      sync.close();
      document.documentElement.classList.remove("overlay-transparent");
      document.body.classList.remove("overlay-transparent");
    };
  }, []);

  useEffect(() => {
    document.documentElement.setAttribute("data-ui-style", validStyle);
  }, [validStyle]);

  useEffect(() => {
    syncUploadedFontFace(state.appearance.uploadedFontUrl);
  }, [state.appearance.uploadedFontUrl]);

  const surfaceStyle = {
    ...buildSurfaceCssVars(effectiveAppearance),
    "--overlay-scale": overlayScale,
  } as CSSProperties;

  const fontScaleRatio = Math.min(1.5, Math.max(0.7, state.appearance.fontScale / 100));
  const fontSignature = `${state.appearance.fontPreset}:${state.appearance.customFontName}:${state.appearance.uploadedFontUrl}`;

  const handleAnimationComplete = useCallback(() => {
    setActiveRoll(null);
    setAnimatedPosOverride(null);
  }, []);

  return (
    <div
      ref={rootRef}
      className={`overlay-root ${showList ? "has-player-list" : ""}`}
      data-ui-style={validStyle}
      style={surfaceStyle}
    >
      <BackdropCanvas
        preset={state.appearance.previewBackdrop}
        transparent={!previewTestBg}
      />

      <div className="overlay-board-wrap" style={{ zIndex: 2 }}>
        <MonopolyBoard
          tiles={state.tiles}
          players={state.players}
          giftRules={state.giftRules}
          showGiftRuleBar={showRules}
          showTileSubtitle={state.appearance.showTileSubtitle}
          showDirectionArrows={showArrows}
          colorfulTiles={state.appearance.colorfulTiles}
          strongTextOutline={state.appearance.strongTextOutline}
          fontScaleRatio={fontScaleRatio}
          fontSignature={fontSignature}
          selectedPlayerId={state.selectedPlayerId}
          diceSides={state.appearance.diceSides}
          activeRoll={activeRoll}
          lastRoll={state.lastRoll}
          interactive={false}
          onAnimationStep={setAnimatedPosOverride}
          onAnimationComplete={handleAnimationComplete}
        />
      </div>

      {showList ? (
        <div style={{ zIndex: 2, minHeight: 0 }}>
          <PlayerQueuePanel
            players={state.players}
            selectedPlayerId={state.selectedPlayerId}
            tileCount={state.tiles.length}
            mode="overlay"
            positionOverride={animatedPosOverride}
            strongTextOutline={state.appearance.strongTextOutline}
            overlayScale={overlayScale}
            fontScaleRatio={fontScaleRatio}
          />
        </div>
      ) : null}

      <div className="overlay-hint">
        <StudioButton
          size="sm"
          onClick={() => setPreviewTestBg((v) => !v)}
        >
          {previewTestBg
            ? "切回纯透明背景"
            : "透明直播画面 · 点击预览背景对比"}
        </StudioButton>
      </div>
    </div>
  );
}
