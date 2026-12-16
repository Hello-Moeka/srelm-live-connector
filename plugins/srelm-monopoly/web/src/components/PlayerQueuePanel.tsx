import { Dices, Minus, Plus } from "lucide-react";
import type { Player } from "../types/monopoly";
import { PlayerAvatarToken } from "./PlayerAvatarToken";
import { StudioButton } from "./ui/StudioControls";

interface PlayerQueuePanelProps {
  players: Player[];
  selectedPlayerId: string | null;
  tileCount: number;
  mode: "control" | "overlay";
  isRolling?: boolean;
  positionOverride?: { playerId: string; position: number } | null;
  strongTextOutline?: boolean;
  overlayScale?: number;
  fontScaleRatio?: number;
  onSelectPlayer?: (playerId: string) => void;
  onAdjustRolls?: (playerId: string, delta: number) => void;
  onRollPlayer?: (playerId: string) => void;
}

export function PlayerQueuePanel({
  players,
  selectedPlayerId,
  tileCount,
  mode,
  isRolling = false,
  positionOverride = null,
  strongTextOutline = true,
  overlayScale = 1,
  fontScaleRatio = 1,
  onSelectPlayer,
  onAdjustRolls,
  onRollPlayer,
}: PlayerQueuePanelProps) {
  const sorted = [...players].sort((a, b) => {
    if (b.rollsLeft !== a.rollsLeft) return b.rollsLeft - a.rollsLeft;
    return b.laps - a.laps || b.position - a.position;
  });

  if (mode === "overlay") {
    const baseS = Math.max(0.9, Math.min(1.85, overlayScale));
    const fsRatio = Math.min(1.35, Math.max(0.75, fontScaleRatio));
    const s = baseS * fsRatio;
    const avatarPx = Math.round(42 * baseS);
    return (
      <div
        className={`overlay-queue-card ${
          strongTextOutline ? "strong-text-outline" : ""
        }`}
        style={{
          padding: Math.round(14 * baseS),
          gap: Math.round(11 * baseS),
        }}
      >
        <div className="row-between">
          <span
            className="studio-readout"
            style={{ fontSize: Math.round(19 * s), fontWeight: 900 }}
          >
            参与玩家次数榜
          </span>
          <span
            className="studio-readout"
            style={{ fontSize: Math.round(15 * s), fontWeight: 800, opacity: 0.88 }}
          >
            {players.length} 人
          </span>
        </div>

        <div
          style={{
            display: "flex",
            flexDirection: "column",
            gap: Math.round(9 * baseS),
            overflowY: "auto",
            minHeight: 0,
            flex: 1,
          }}
        >
          {sorted.length === 0 ? (
            <div
              className="empty-list-hint studio-readout"
              style={{ fontSize: Math.round(14 * s), margin: "auto 0" }}
            >
              等待观众送礼参与
            </div>
          ) : (
            sorted.map((player) => {
            const isSelected = player.id === selectedPlayerId;
            return (
              <div
                key={player.id}
                className={`player-row-card ${isSelected ? "is-selected" : ""}`}
                style={{
                  cursor: "default",
                  padding: `${Math.round(10 * baseS)}px ${Math.round(12 * baseS)}px`,
                  gap: Math.round(9 * baseS),
                }}
              >
                <div
                  style={{
                    display: "flex",
                    alignItems: "center",
                    gap: Math.round(10 * baseS),
                    minWidth: 0,
                    flex: 1,
                  }}
                >
                  <PlayerAvatarToken player={player} size={avatarPx} />
                  <div style={{ minWidth: 0, flex: 1 }}>
                    <div
                      className="studio-readout"
                      style={{
                        fontSize: Math.round(17 * s),
                        fontWeight: 900,
                        whiteSpace: "nowrap",
                        overflow: "hidden",
                        textOverflow: "ellipsis",
                      }}
                    >
                      {player.name}
                    </div>
                    <div
                      className="studio-readout"
                      style={{
                        fontSize: Math.round(13.5 * s),
                        fontWeight: 800,
                        opacity: 0.86,
                        marginTop: 2,
                      }}
                    >
                      {tileCount <= 0
                        ? `待配置棋盘 · ${player.laps} 圈`
                        : `第 #${Math.min((positionOverride && positionOverride.playerId === player.id ? positionOverride.position : player.position) + 1, tileCount)} 格 · ${player.laps} 圈`}
                    </div>
                  </div>
                </div>
                <span
                  style={{
                    fontSize: Math.round(15.5 * s),
                    fontWeight: 900,
                    padding: `${Math.round(4 * baseS)}px ${Math.round(11 * baseS)}px`,
                    borderRadius: 999,
                    background:
                      player.rollsLeft > 0
                        ? "var(--st-accent)"
                        : "rgba(148, 163, 184, 0.55)",
                    color: "#ffffff",
                    whiteSpace: "nowrap",
                    flexShrink: 0,
                  }}
                >
                  {player.rollsLeft} 次
                </span>
              </div>
            );
            })
          )}
        </div>
      </div>
    );
  }

  if (sorted.length === 0) {
    return (
      <div className="empty-list-hint">
        暂无参与玩家，观众送礼后自动入场，也可点右上角「新增玩家」
      </div>
    );
  }

  return (
    <div style={{ display: "flex", flexDirection: "column", gap: 8 }}>
      {sorted.map((player) => {
        const isSelected = player.id === selectedPlayerId;
        return (
          <div
            key={player.id}
            className={`player-row-card ${isSelected ? "is-selected" : ""}`}
            onClick={() => onSelectPlayer?.(player.id)}
          >
            <div style={{ display: "flex", alignItems: "center", gap: 8, minWidth: 0, flex: 1 }}>
              <PlayerAvatarToken player={player} size={32} />
              <div style={{ minWidth: 0 }}>
                <div
                  style={{
                    fontSize: 13.5,
                    fontWeight: 800,
                    whiteSpace: "nowrap",
                    overflow: "hidden",
                    textOverflow: "ellipsis",
                  }}
                >
                  {player.name}
                </div>
                <div className="muted-note" style={{ fontSize: 11.5 }}>
                  {tileCount <= 0
                    ? `待配置棋盘 · 第 ${player.laps + 1} 轮`
                    : `第 #${Math.min((positionOverride && positionOverride.playerId === player.id ? positionOverride.position : player.position) + 1, tileCount)} 格 · 第 ${player.laps + 1} 轮`}
                  {player.lastGiftText ? ` · ${player.lastGiftText}` : ""}
                </div>
              </div>
            </div>

            <div
              style={{ display: "flex", alignItems: "center", gap: 4 }}
              onClick={(e) => e.stopPropagation()}
            >
              <StudioButton
                size="sm"
                icon={<Minus size={12} />}
                aria-label={`减少 ${player.name} 次数`}
                disabled={player.rollsLeft <= 0}
                onClick={() => onAdjustRolls?.(player.id, -1)}
              />
              <span
                style={{
                  minWidth: 36,
                  textAlign: "center",
                  fontSize: 12.5,
                  fontWeight: 800,
                  fontVariantNumeric: "tabular-nums",
                }}
              >
                {player.rollsLeft}次
              </span>
              <StudioButton
                size="sm"
                icon={<Plus size={12} />}
                aria-label={`增加 ${player.name} 次数`}
                onClick={() => onAdjustRolls?.(player.id, 1)}
              />
              <StudioButton
                size="sm"
                variant={isSelected ? "filled" : "default"}
                icon={<Dices size={13} />}
                aria-label={`为 ${player.name} 摇骰子`}
                disabled={isRolling || player.rollsLeft <= 0}
                onClick={() => onRollPlayer?.(player.id)}
              />
            </div>
          </div>
        );
      })}
    </div>
  );
}
