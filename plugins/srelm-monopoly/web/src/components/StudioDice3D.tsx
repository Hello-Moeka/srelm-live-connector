import { Dices } from "lucide-react";
import type { Player, RollAnimationEvent } from "../types/monopoly";
import { PlayerAvatarToken } from "./PlayerAvatarToken";
import { DiceBadgeIcon, SparkleStarIcon } from "./ui/PartyIcons";
import { StudioButton } from "./ui/StudioControls";

interface StudioDice3DProps {
  diceValue: number;
  diceSides: number;
  isRolling: boolean;
  selectedPlayer: Player | null;
  lastRoll: RollAnimationEvent | null;
  interactive?: boolean;
  compact?: boolean;
  cubeSize?: number;
  centerWidth?: number;
  centerHeight?: number;
  uiScale?: number;
  fontScaleRatio?: number;
  onTriggerRoll?: () => void;
}

const FACE_TRANSFORMS: Record<number, string> = {
  1: "rotateX(-14deg) rotateY(16deg)",
  2: "rotateX(-14deg) rotateY(-74deg)",
  3: "rotateX(-104deg) rotateY(14deg)",
  4: "rotateX(76deg) rotateY(14deg)",
  5: "rotateX(-14deg) rotateY(106deg)",
  6: "rotateX(-14deg) rotateY(196deg)",
};

const PIP_COORDS: Record<number, Array<[number, number]>> = {
  1: [[50, 50]],
  2: [
    [27, 27],
    [73, 73],
  ],
  3: [
    [25, 25],
    [50, 50],
    [75, 75],
  ],
  4: [
    [27, 27],
    [73, 27],
    [27, 73],
    [73, 73],
  ],
  5: [
    [25, 25],
    [75, 25],
    [50, 50],
    [25, 75],
    [75, 75],
  ],
  6: [
    [27, 23],
    [73, 23],
    [27, 50],
    [73, 50],
    [27, 77],
    [73, 77],
  ],
};

function renderDiceFace(
  faceNumber: number,
  cubeSize: number,
  customValue?: number,
) {
  if (customValue !== undefined) {
    return (
      <span
        className="dice-custom-number"
        style={{ fontSize: Math.round(cubeSize * 0.42) }}
      >
        {customValue}
      </span>
    );
  }
  const coords = PIP_COORDS[faceNumber] ?? PIP_COORDS[1];
  const isRedFace = faceNumber === 1 || faceNumber === 4;
  const pipSize =
    faceNumber === 1
      ? Math.max(12, Math.round(cubeSize * 0.25))
      : Math.max(8, Math.round(cubeSize * 0.16));

  return coords.map(([leftPct, topPct], idx) => (
    <span
      key={idx}
      className={`dice-pip ${isRedFace ? "is-red" : ""}`}
      style={{
        left: `${leftPct}%`,
        top: `${topPct}%`,
        width: pipSize,
        height: pipSize,
      }}
    />
  ));
}

export function StudioDice3D({
  diceValue,
  diceSides,
  isRolling,
  selectedPlayer,
  lastRoll,
  interactive = false,
  compact = false,
  cubeSize: propCubeSize,
  centerWidth,
  centerHeight,
  uiScale = 1,
  fontScaleRatio = 1,
  onTriggerRoll,
}: StudioDice3DProps) {
  const safeVal = Math.max(1, Math.min(diceSides, diceValue || 1));
  const useCustomFace = diceSides > 6 && safeVal > 6;
  const cubeTransform = useCustomFace
    ? FACE_TRANSFORMS[1]
    : FACE_TRANSFORMS[safeVal] ?? FACE_TRANSFORMS[1];

  const isTight = typeof centerHeight === "number" && centerHeight < 250;
  const isVeryTight = typeof centerHeight === "number" && centerHeight < 200;

  const baseCubeSize = propCubeSize ?? (compact ? 64 : 84);
  const reserveHeight = interactive
    ? lastRoll && !isRolling
      ? isVeryTight
        ? 112
        : 132
      : 98
    : lastRoll && !isRolling
      ? isVeryTight
        ? 86
        : 100
      : 72;
  const effectiveCubeSize =
    typeof centerHeight === "number" && isTight
      ? Math.min(
          baseCubeSize,
          Math.max(
            isVeryTight ? 36 : 42,
            Math.floor((centerHeight - reserveHeight) * (isVeryTight ? 0.84 : 0.88)),
          ),
        )
      : baseCubeSize;

  const halfDepth = effectiveCubeSize / 2;
  const faceRadius = Math.max(10, Math.round(effectiveCubeSize * 0.2));

  const scale = Math.max(0.88, Math.min(1.85, uiScale));
  const fsScale = Math.min(1.4, Math.max(0.75, fontScaleRatio));
  const tightTextFactor = isVeryTight ? 0.76 : isTight ? 0.84 : 1;
  const textScale = scale * fsScale * (compact ? 0.94 : 1) * tightTextFactor;

  const avatarSize = Math.round(
    (compact ? 26 : 34) * Math.min(1.5, scale) * (isVeryTight ? 0.78 : isTight ? 0.86 : 1),
  );
  const nameFs = Math.round((compact ? 14.5 : 17) * textScale * 10) / 10;
  const badgeFs = Math.round((compact ? 12.5 : 14.5) * textScale * 10) / 10;
  const readoutFs = Math.round((compact ? 13.5 : 16) * textScale * 10) / 10;
  const bannerTitleFs = Math.round((compact ? 14 : 17) * textScale * 10) / 10;
  const bannerSubFs = Math.round((compact ? 12 : 14) * textScale * 10) / 10;
  const sceneMarginY = isVeryTight
    ? 3
    : isTight
      ? 5
      : Math.round(effectiveCubeSize * 0.12);

  const stackGap = isVeryTight
    ? 4
    : isTight
      ? 5
      : Math.round((compact ? 7 : 10) * Math.min(1.4, scale));
  const pedestalPadV = isVeryTight
    ? 5
    : isTight
      ? 7
      : Math.round((compact ? 10 : 14) * Math.min(1.4, scale));
  const pedestalPadH = isVeryTight
    ? 12
    : isTight
      ? 14
      : Math.round((compact ? 16 : 24) * Math.min(1.4, scale));
  const pedestalGap = isVeryTight
    ? 3
    : isTight
      ? 4
      : Math.round((compact ? 6 : 8) * Math.min(1.3, scale));

  const maxBannerW =
    typeof centerWidth === "number" ? Math.max(160, centerWidth - 16) : undefined;

  return (
    <div
      style={{
        display: "flex",
        flexDirection: "column",
        alignItems: "center",
        justifyContent: "center",
        gap: stackGap,
        maxWidth: "100%",
        maxHeight: "100%",
      }}
    >
      <div
        className={`dice-pedestal-card ${compact || isTight ? "is-compact" : ""}`}
        style={{
          padding: `${pedestalPadV}px ${pedestalPadH}px`,
          gap: pedestalGap,
          maxWidth: maxBannerW,
        }}
      >
        {selectedPlayer ? (
          <div
            style={{
              display: "flex",
              alignItems: "center",
              gap: Math.round((isTight ? 5 : 8) * Math.min(1.3, scale)),
              fontSize: nameFs,
              fontWeight: 900,
              maxWidth: "100%",
            }}
          >
            <PlayerAvatarToken player={selectedPlayer} size={avatarSize} />
            <span
              className="studio-readout"
              style={{
                overflow: "hidden",
                textOverflow: "ellipsis",
                whiteSpace: "nowrap",
                maxWidth: isTight ? 110 : 160,
              }}
            >
              {selectedPlayer.name}
            </span>
            <span
              style={{
                padding: `${Math.round((isTight ? 1 : 2) * Math.min(1.3, scale))}px ${Math.round(
                  (isTight ? 7 : 9) * Math.min(1.3, scale),
                )}px`,
                borderRadius: 999,
                background: "var(--st-accent)",
                color: "#ffffff",
                fontSize: badgeFs,
                fontWeight: 900,
                flexShrink: 0,
              }}
            >
              余 {selectedPlayer.rollsLeft} 次
            </span>
          </div>
        ) : (
          <div className="studio-readout" style={{ fontSize: nameFs, fontWeight: 800 }}>
            等待观众投喂入场
          </div>
        )}

        <div
          className="dice-scene"
          style={{
            width: effectiveCubeSize,
            height: effectiveCubeSize,
            margin: `${sceneMarginY}px 0`,
          }}
          role={interactive ? "button" : undefined}
          tabIndex={interactive ? 0 : undefined}
          title={interactive ? "点击旋转骰子" : undefined}
          onClick={() => {
            if (interactive && !isRolling) onTriggerRoll?.();
          }}
          onKeyDown={(e) => {
            if (interactive && !isRolling && (e.key === "Enter" || e.key === " ")) {
              e.preventDefault();
              onTriggerRoll?.();
            }
          }}
        >
          <div
            className={`dice-cube ${isRolling ? "is-rolling" : ""}`}
            style={!isRolling ? { transform: cubeTransform } : undefined}
          >
            <div
              className="dice-face"
              style={{
                borderRadius: faceRadius,
                transform: `rotateY(0deg) translateZ(${halfDepth}px)`,
              }}
            >
              {renderDiceFace(1, effectiveCubeSize, useCustomFace ? safeVal : undefined)}
            </div>
            <div
              className="dice-face"
              style={{
                borderRadius: faceRadius,
                transform: `rotateY(90deg) translateZ(${halfDepth}px)`,
              }}
            >
              {renderDiceFace(2, effectiveCubeSize)}
            </div>
            <div
              className="dice-face"
              style={{
                borderRadius: faceRadius,
                transform: `rotateX(90deg) translateZ(${halfDepth}px)`,
              }}
            >
              {renderDiceFace(3, effectiveCubeSize)}
            </div>
            <div
              className="dice-face"
              style={{
                borderRadius: faceRadius,
                transform: `rotateX(-90deg) translateZ(${halfDepth}px)`,
              }}
            >
              {renderDiceFace(4, effectiveCubeSize)}
            </div>
            <div
              className="dice-face"
              style={{
                borderRadius: faceRadius,
                transform: `rotateY(-90deg) translateZ(${halfDepth}px)`,
              }}
            >
              {renderDiceFace(5, effectiveCubeSize)}
            </div>
            <div
              className="dice-face"
              style={{
                borderRadius: faceRadius,
                transform: `rotateY(180deg) translateZ(${halfDepth}px)`,
              }}
            >
              {renderDiceFace(6, effectiveCubeSize)}
            </div>
          </div>
        </div>

        <div
          className="studio-readout"
          style={{
            fontSize: readoutFs,
            fontWeight: 900,
            display: "inline-flex",
            alignItems: "center",
            gap: 5,
          }}
        >
          {isRolling ? (
            <>
              <SparkleStarIcon size={Math.round(readoutFs)} />
              <span>好运旋转中…</span>
            </>
          ) : (
            <>
              <DiceBadgeIcon size={Math.round(readoutFs)} />
              <span>当前 {safeVal} 点（{diceSides} 面骰）</span>
            </>
          )}
        </div>
      </div>

      {interactive ? (
        <StudioButton
          variant="filled"
          size={compact || isTight ? "sm" : "md"}
          icon={<Dices size={compact || isTight ? 13 : 16} />}
          loading={isRolling}
          disabled={!selectedPlayer || selectedPlayer.rollsLeft <= 0}
          onClick={onTriggerRoll}
        >
          {selectedPlayer
            ? selectedPlayer.rollsLeft > 0
              ? `给 ${selectedPlayer.name} 摇起来！`
              : `${selectedPlayer.name} 次数用完啦`
            : "请先选择玩家"}
        </StudioButton>
      ) : null}

      {lastRoll && !isRolling ? (
        <div
          className={`result-banner-card ${compact || isTight ? "is-compact" : ""}`}
          style={{
            maxWidth: maxBannerW ?? "96%",
            padding: `${isVeryTight ? 3 : Math.round((compact || isTight ? 4 : 8) * Math.min(1.4, scale))}px ${
              isVeryTight ? 9 : Math.round((compact || isTight ? 10 : 16) * Math.min(1.4, scale))
            }px`,
          }}
        >
          <div
            className="studio-readout"
            style={{
              fontSize: bannerTitleFs,
              fontWeight: 900,
              display: isTight ? "flex" : "inline-flex",
              alignItems: "center",
              justifyContent: "center",
              gap: 5,
              flexWrap: isTight ? "nowrap" : "wrap",
              maxWidth: "100%",
              overflow: "hidden",
            }}
          >
            <span style={{ flexShrink: 0, display: "inline-flex" }}>
              <DiceBadgeIcon size={Math.round(bannerTitleFs)} />
            </span>
            <span
              style={
                isTight
                  ? {
                      overflow: "hidden",
                      textOverflow: "ellipsis",
                      whiteSpace: "nowrap",
                      minWidth: 0,
                    }
                  : undefined
              }
            >
              {lastRoll.playerName} 掷出 {lastRoll.diceValue} 点 →「{lastRoll.triggeredTileTitle}」
              {isVeryTight && lastRoll.effectTrace.length > 0
                ? ` · ${lastRoll.effectTrace.map((e) => e.description).join(" → ")}`
                : ""}
            </span>
          </div>
          {!isVeryTight && lastRoll.effectTrace.length > 0 ? (
            <div
              className="studio-readout"
              style={{
                fontSize: bannerSubFs,
                fontWeight: 800,
                marginTop: isTight ? 2 : 4,
                display: "flex",
                alignItems: "center",
                justifyContent: "center",
                gap: 4,
                flexWrap: isTight ? "nowrap" : "wrap",
                maxWidth: "100%",
                overflow: "hidden",
              }}
            >
              <span style={{ flexShrink: 0, display: "inline-flex" }}>
                <SparkleStarIcon size={Math.round(bannerSubFs)} />
              </span>
              <span
                style={
                  isTight
                    ? {
                        overflow: "hidden",
                        textOverflow: "ellipsis",
                        whiteSpace: "nowrap",
                        minWidth: 0,
                      }
                    : undefined
                }
              >
                {lastRoll.effectTrace.map((e) => e.description).join(" → ")}
              </span>
            </div>
          ) : !isVeryTight && lastRoll.triggeredTileSubtitle ? (
            <div
              className="studio-readout"
              style={{
                fontSize: bannerSubFs,
                fontWeight: 700,
                marginTop: 3,
                overflow: "hidden",
                textOverflow: "ellipsis",
                whiteSpace: "nowrap",
              }}
            >
              {lastRoll.triggeredTileSubtitle}
            </div>
          ) : null}
        </div>
      ) : null}
    </div>
  );
}
