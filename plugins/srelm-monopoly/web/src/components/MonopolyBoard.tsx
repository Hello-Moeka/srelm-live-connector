import { useEffect, useMemo, useRef, useState, type CSSProperties } from "react";
import { computeAdaptiveRingLayout } from "../engine/boardLayout";
import { getActionLabel } from "../engine/gameLogic";
import type { BoardTile, GiftRule, Player, RollAnimationEvent } from "../types/monopoly";
import { FittedTileBadge } from "./FittedTileBadge";
import { FittedTileText } from "./FittedTileText";
import { TileTokenCluster } from "./PlayerAvatarToken";
import { StudioDice3D } from "./StudioDice3D";
import { GiftRibbonIcon, PartyCircusIcon, SparkleStarIcon } from "./ui/PartyIcons";
import { StudioButton } from "./ui/StudioControls";

interface MonopolyBoardProps {
  tiles: BoardTile[];
  players: Player[];
  giftRules?: GiftRule[];
  showGiftRuleBar?: boolean;
  showTileSubtitle?: boolean;
  showDirectionArrows?: boolean;
  colorfulTiles?: boolean;
  strongTextOutline?: boolean;
  fontScaleRatio?: number;
  fontSignature?: string;
  selectedPlayerId: string | null;
  diceSides: number;
  activeRoll: RollAnimationEvent | null;
  lastRoll: RollAnimationEvent | null;
  interactive?: boolean;
  onTileClick?: (index: number) => void;
  onTriggerRoll?: () => void;
  onAnimationComplete?: (rollId: string) => void;
  onAnimationStep?: (override: { playerId: string; position: number } | null) => void;
  onEmptySetupClick?: () => void;
}

const ACTION_BADGE_COLORS: Record<string, string> = {
  random_teleport: "#8b5cf6",
  forward: "#16a34a",
  backward: "#ef4444",
  back_to_start: "#e11d48",
  goto_finish: "#d97706",
};

export function MonopolyBoard({
  tiles,
  players,
  giftRules = [],
  showGiftRuleBar = false,
  showTileSubtitle = false,
  showDirectionArrows = true,
  colorfulTiles = true,
  strongTextOutline = true,
  fontScaleRatio = 1,
  fontSignature = "",
  selectedPlayerId,
  diceSides,
  activeRoll,
  lastRoll,
  interactive = false,
  onTileClick,
  onTriggerRoll,
  onAnimationComplete,
  onAnimationStep,
  onEmptySetupClick,
}: MonopolyBoardProps) {
  const containerRef = useRef<HTMLDivElement | null>(null);
  const [size, setSize] = useState({ width: 880, height: 600 });

  const [isRolling, setIsRolling] = useState(false);
  const [displayDiceValue, setDisplayDiceValue] = useState<number>(
    lastRoll?.diceValue ?? 6,
  );
  const [movingOverride, setMovingOverride] = useState<{
    playerId: string;
    position: number;
  } | null>(null);
  const [highlightedIndex, setHighlightedIndex] = useState<number | null>(null);
  const [litArrowFromIndex, setLitArrowFromIndex] = useState<number | null>(null);
  const [effectToast, setEffectToast] = useState<string | null>(null);
  const onAnimationCompleteRef = useRef(onAnimationComplete);
  onAnimationCompleteRef.current = onAnimationComplete;
  const onAnimationStepRef = useRef(onAnimationStep);
  onAnimationStepRef.current = onAnimationStep;
  const activeRollRef = useRef(activeRoll);
  activeRollRef.current = activeRoll;

  useEffect(() => {
    const el = containerRef.current;
    if (!el) return;
    const update = () => {
      const rect = el.getBoundingClientRect();
      if (rect.width > 0 && rect.height > 0) {
        setSize({ width: rect.width, height: rect.height });
      }
    };
    update();
    const ro = new ResizeObserver(update);
    ro.observe(el);
    return () => ro.disconnect();
  }, []);

  useEffect(() => {
    const roll = activeRollRef.current;
    if (!roll) return;

    const applyStepOverride = (
      next: { playerId: string; position: number } | null,
    ) => {
      setMovingOverride(next);
      onAnimationStepRef.current?.(next);
    };

    const timers: number[] = [];
    setIsRolling(true);
    setEffectToast(null);
    setLitArrowFromIndex(null);
    applyStepOverride({
      playerId: roll.playerId,
      position: roll.startPosition,
    });
    setHighlightedIndex(roll.startPosition);

    const schedule = (ms: number, fn: () => void) => {
      const id = window.setTimeout(fn, ms);
      timers.push(id);
    };

    let cursorMs = 950;
    schedule(cursorMs, () => {
      setIsRolling(false);
      setDisplayDiceValue(roll.diceValue);
    });

    let prevStep = roll.startPosition;
    roll.stepsPath.forEach((stepIdx) => {
      const fromIdx = prevStep;
      prevStep = stepIdx;
      cursorMs += 240;
      schedule(cursorMs, () => {
        setLitArrowFromIndex(fromIdx);
        applyStepOverride({ playerId: roll.playerId, position: stepIdx });
        setHighlightedIndex(stepIdx);
      });
    });

    roll.effectTrace.forEach((eff) => {
      cursorMs += 400;
      schedule(cursorMs, () => {
        setLitArrowFromIndex(null);
        setEffectToast(eff.description);
      });
      cursorMs += 520;
      schedule(cursorMs, () => {
        applyStepOverride({
          playerId: roll.playerId,
          position: eff.targetIndex,
        });
        setHighlightedIndex(eff.targetIndex);
      });
    });

    cursorMs += 600;
    schedule(cursorMs, () => {
      applyStepOverride(null);
      setLitArrowFromIndex(null);
      setEffectToast(null);
      onAnimationCompleteRef.current?.(roll.rollId);
    });

    return () => {
      timers.forEach((t) => window.clearTimeout(t));
      onAnimationStepRef.current?.(null);
    };
  }, [activeRoll?.rollId]);

  const layout = useMemo(
    () =>
      computeAdaptiveRingLayout(tiles, size.width, size.height, {
        showSubtitle: showTileSubtitle,
      }),
    [tiles, size.width, size.height, showTileSubtitle],
  );

  const playersByTile = useMemo(() => {
    const map = new Map<number, Player[]>();
    players.forEach((player) => {
      const rawPos =
        movingOverride && movingOverride.playerId === player.id
          ? movingOverride.position
          : player.position;
      const clamped = Math.min(Math.max(0, rawPos), Math.max(0, tiles.length - 1));
      const list = map.get(clamped) ?? [];
      list.push(player);
      map.set(clamped, list);
    });
    return map;
  }, [players, movingOverride, tiles.length]);

  const selectedPlayer = useMemo(
    () => players.find((p) => p.id === selectedPlayerId) ?? players[0] ?? null,
    [players, selectedPlayerId],
  );

  const svgPaths = useMemo(() => {
    const outerItems = layout.items.filter((it) => it.ring === "outer");
    const innerItems = layout.items.filter((it) => it.ring === "inner");

    const toPts = (arr: typeof outerItems) =>
      arr.map(
        (it) => `${(it.x + it.width / 2).toFixed(1)},${(it.y + it.height / 2).toFixed(1)}`,
      );

    let outerPath = "";
    let innerPath = "";
    let bridgePath = "";

    if (outerItems.length >= 2) {
      const pts = toPts(outerItems);
      outerPath =
        innerItems.length > 0 ? `M ${pts.join(" L ")}` : `M ${pts.join(" L ")} Z`;
    }

    if (innerItems.length >= 2) {
      const pts = toPts(innerItems);
      innerPath = `M ${pts.join(" L ")}`;
      const lastOuter = outerItems[outerItems.length - 1];
      const firstInner = innerItems[0];
      bridgePath =
        `M ${(lastOuter.x + lastOuter.width / 2).toFixed(1)},${(lastOuter.y + lastOuter.height / 2).toFixed(1)} ` +
        `L ${(firstInner.x + firstInner.width / 2).toFixed(1)},${(firstInner.y + firstInner.height / 2).toFixed(1)}`;
    }

    return { outerPath, innerPath, bridgePath };
  }, [layout.items]);

  const enabledRules = giftRules.filter((r) => r.enabled);
  const giftIconPx = Math.round(
    18 * Math.min(1.6, Math.max(0.95, layout.uiScale)) * Math.min(1.3, fontScaleRatio),
  );

  return (
    <div
      className={`board-shell ${strongTextOutline ? "strong-text-outline" : ""}`}
      data-colorful-tiles={colorfulTiles ? "on" : "off"}
      style={{ "--board-scale": layout.uiScale } as CSSProperties}
    >
      {showGiftRuleBar && enabledRules.length > 0 ? (
        <div className="gift-rule-ribbon">
          <span className="gift-rule-title studio-readout">
            <GiftRibbonIcon size={giftIconPx} />
            <span>直播投喂加次：</span>
          </span>
          {enabledRules.slice(0, 6).map((rule) => (
            <span key={rule.id} className="gift-rule-chip">
              <span>{rule.giftName}</span>
              <span className="gift-rule-multiplier">+{rule.rollsPerUnit} 次</span>
            </span>
          ))}
          {layout.isDualRing ? (
            <span className="gift-rule-mode-pill">
              双圈模式 · 外{layout.outerCount} + 内{layout.innerCount}格
            </span>
          ) : null}
        </div>
      ) : null}

      <div className="board-frame-plate">
        <div ref={containerRef} className="board-root">
          <svg
            width={size.width}
            height={size.height}
            style={{
              position: "absolute",
              inset: 0,
              pointerEvents: "none",
              zIndex: 1,
            }}
          >
            {svgPaths.outerPath ? (
              <path
                d={svgPaths.outerPath}
                fill="none"
                stroke="var(--st-accent)"
                strokeOpacity={0.34}
                strokeWidth={3}
                strokeDasharray="6 6"
              />
            ) : null}
            {svgPaths.innerPath ? (
              <path
                d={svgPaths.innerPath}
                fill="none"
                stroke="#8b5cf6"
                strokeOpacity={0.38}
                strokeWidth={2.5}
                strokeDasharray="5 5"
              />
            ) : null}
            {svgPaths.bridgePath ? (
              <path
                d={svgPaths.bridgePath}
                fill="none"
                stroke="var(--st-accent)"
                strokeOpacity={0.58}
                strokeWidth={2.5}
                strokeDasharray="3 4"
              />
            ) : null}
          </svg>

          {layout.items.map((pos, idx) => {
            const tile = tiles[idx];
            if (!tile) return null;
            const isActive = highlightedIndex === idx;
            const tilePlayers = playersByTile.get(idx) ?? [];

            const rawBadge =
              tile.badge ||
              (tile.actionType !== "none"
                ? getActionLabel(tile.actionType, tile.actionSteps)
                : undefined);

            const tileTint =
              tile.actionType !== "none"
                ? ACTION_BADGE_COLORS[tile.actionType]
                : tile.tint || "var(--st-accent)";

            return (
              <div
                key={tile.id}
                className={`board-tile-wrapper ${isActive ? "is-active" : ""}`}
                style={{
                  left: pos.x,
                  top: pos.y,
                  width: pos.width,
                  height: pos.height,
                  zIndex: isActive ? 9 : pos.ring === "inner" ? 3 : 2,
                }}
              >
                <div
                  className={`studio-tile-card ${interactive ? "is-interactive" : ""} ${
                    pos.ring === "inner" ? "is-inner-ring" : ""
                  }`}
                  style={{ "--tile-tint": tileTint } as CSSProperties}
                  role={interactive ? "button" : undefined}
                  tabIndex={interactive ? 0 : undefined}
                  onClick={() => onTileClick?.(idx)}
                  onKeyDown={(e) => {
                    if (interactive && (e.key === "Enter" || e.key === " ")) {
                      e.preventDefault();
                      onTileClick?.(idx);
                    }
                  }}
                >
                  <div className="tile-accent-bar" />

                  <div className="tile-top-row">
                    <span className="tile-index">#{idx + 1}</span>
                    {rawBadge ? (
                      <FittedTileBadge
                        text={rawBadge}
                        isStart={tile.isStart}
                        isFinish={tile.isFinish}
                        actionType={tile.actionType}
                        uiScale={layout.uiScale}
                        fontScaleRatio={fontScaleRatio}
                        fontSignature={fontSignature}
                        boxWidth={pos.width}
                      />
                    ) : null}
                  </div>

                  <div className="tile-body">
                    <FittedTileText
                      text={tile.title}
                      preferredFontSize={pos.titleFontSize}
                      maxFontSize={pos.maxTitleFontSize}
                      fontScaleRatio={fontScaleRatio}
                      fontSignature={fontSignature}
                      boxWidth={pos.width}
                      boxHeight={pos.height}
                      className="tile-title"
                    />
                    {showTileSubtitle && tile.subtitle && !layout.ultraCompact ? (
                      <div
                        className="tile-subtitle"
                        style={{
                          fontSize: Math.round(pos.subtitleFontSize * fontScaleRatio * 10) / 10,
                        }}
                      >
                        {tile.subtitle}
                      </div>
                    ) : null}
                  </div>

                  <TileTokenCluster
                    players={tilePlayers}
                    movingPlayerId={movingOverride?.playerId}
                    compact={layout.compact}
                    tokenSize={Math.round(
                      Math.max(18, Math.min(44, Math.min(pos.width, pos.height) * 0.34)),
                    )}
                  />
                </div>
              </div>
            );
          })}

          {/* 放大后的正序走向标识箭头 */}
          {showDirectionArrows
            ? layout.arrows.map((arrow) => {
                const isLit = litArrowFromIndex === arrow.fromIndex;
                const scaleFactor = Math.min(1.5, Math.max(0.92, layout.uiScale));
                const arrowPx = arrow.isRingBridge
                  ? Math.max(26, Math.min(44, Math.round(30 * scaleFactor)))
                  : layout.isDualRing
                    ? Math.max(18, Math.min(30, Math.round(20 * scaleFactor)))
                    : Math.max(21, Math.min(36, Math.round(24 * scaleFactor)));
                const iconPx = Math.round(arrowPx * 0.64);
                return (
                  <div
                    key={`arrow-${arrow.fromIndex}-${arrow.toIndex}`}
                    className={`direction-arrow-pill ${
                      layout.isDualRing && !arrow.isRingBridge ? "is-compact" : ""
                    } ${arrow.isRingBridge ? "is-bridge" : ""} ${
                      arrow.isLoopClose ? "is-loop" : ""
                    } ${isLit ? "is-lit" : ""}`}
                    style={{
                      left: arrow.x,
                      top: arrow.y,
                      width: arrowPx,
                      height: arrowPx,
                    }}
                    title={
                      arrow.isRingBridge
                        ? `外圈 #${arrow.fromIndex + 1} 拐入内圈 #${arrow.toIndex + 1}`
                        : `#${arrow.fromIndex + 1} -> #${arrow.toIndex + 1}`
                    }
                  >
                    <svg
                      width={iconPx}
                      height={iconPx}
                      viewBox="0 0 16 16"
                      style={{
                        transform: `rotate(${arrow.angleDeg}deg)`,
                        display: "block",
                      }}
                    >
                      <path
                        d="M2 8h10M8.8 3.2L13.6 8l-4.8 4.8"
                        fill="none"
                        stroke="currentColor"
                        strokeWidth="3.2"
                        strokeLinecap="round"
                        strokeLinejoin="round"
                      />
                    </svg>
                  </div>
                );
              })
            : null}

          {tiles.length === 0 ? (
            <div className="board-empty-state">
              <div className="board-empty-card">
                <PartyCircusIcon size={34} />
                <div className="board-empty-title studio-readout">
                  {interactive ? "还没有设置棋盘格子" : "大富翁准备中"}
                </div>
                <div className="board-empty-desc studio-readout">
                  {interactive
                    ? "点击右侧「棋盘定制」可每行快速录入玩法，或一键选用常用格数模板。"
                    : "等待主播配置棋盘后自动展示"}
                </div>
                {interactive && onEmptySetupClick ? (
                  <StudioButton variant="filled" size="md" onClick={onEmptySetupClick}>
                    去配置棋盘
                  </StudioButton>
                ) : null}
              </div>
            </div>
          ) : (
            <div
              className="center-stage"
              style={{
                left: layout.centerRect.x,
                top: layout.centerRect.y,
                width: layout.centerRect.width,
                height: layout.centerRect.height,
                zIndex: 15,
              }}
            >
              <StudioDice3D
                diceValue={displayDiceValue}
                diceSides={diceSides}
                isRolling={isRolling}
                selectedPlayer={selectedPlayer}
                lastRoll={activeRoll ? null : lastRoll}
                interactive={interactive}
                compact={layout.centerCompact}
                cubeSize={layout.centerCubeSize}
                centerWidth={layout.centerRect.width}
                centerHeight={layout.centerRect.height}
                uiScale={layout.uiScale}
                fontScaleRatio={fontScaleRatio}
                onTriggerRoll={onTriggerRoll}
              />

              {effectToast ? (
                <div className="effect-toast-pill" style={{ zIndex: 18 }}>
                  <SparkleStarIcon size={15} />
                  <span>{effectToast}</span>
                </div>
              ) : null}
            </div>
          )}
        </div>
      </div>
    </div>
  );
}
