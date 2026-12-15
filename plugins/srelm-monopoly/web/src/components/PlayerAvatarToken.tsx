import { useEffect, useState } from "react";
import type { Player } from "../types/monopoly";

interface PlayerAvatarTokenProps {
  player: Player;
  size?: number;
  isMoving?: boolean;
  showNameTag?: boolean;
}

/**
 * 单个观众头像棋子：
 * 1) 优先展示主播自定义绑定头像 (customAvatarUrl)
 * 2) 其次展示代理/远端头像 (avatarUrl)
 * 3) 若未获取或加载失败，自动降级为确定性渐变首字徽章（零破图）
 */
export function PlayerAvatarToken({
  player,
  size = 28,
  isMoving = false,
  showNameTag = false,
}: PlayerAvatarTokenProps) {
  const [imgFailed, setImgFailed] = useState(false);
  const src = player.customAvatarUrl || player.avatarUrl;
  const initial = Array.from(player.name.trim())[0] || "玩";

  useEffect(() => {
    setImgFailed(false);
  }, [src]);

  return (
    <div
      className={`avatar-token ${isMoving ? "is-moving" : ""}`}
      title={`${player.name} · 剩余 ${player.rollsLeft} 次`}
      style={{
        width: size,
        height: size,
        fontSize: Math.max(11, Math.round(size * 0.46)),
        background: `linear-gradient(135deg, ${player.accentColor}, #7c5cff)`,
      }}
    >
      <div className="avatar-token-inner">
        {src && !imgFailed ? (
          <img
            src={src}
            alt={player.name}
            onError={() => setImgFailed(true)}
            referrerPolicy="no-referrer"
          />
        ) : (
          <span>{initial}</span>
        )}
      </div>
      {showNameTag ? (
        <span className="avatar-token-label">{player.name}</span>
      ) : null}
    </div>
  );
}

interface TileTokenClusterProps {
  players: Player[];
  movingPlayerId?: string | null;
  compact?: boolean;
  tokenSize?: number;
}

/**
 * 同格多棋子防遮挡簇排渲染器
 */
export function TileTokenCluster({
  players,
  movingPlayerId,
  compact = false,
  tokenSize,
}: TileTokenClusterProps) {
  if (players.length === 0) return null;

  const defaultSize = compact ? 22 : players.length === 1 ? 28 : 23;
  const baseSize = tokenSize
    ? players.length === 1
      ? tokenSize
      : Math.max(18, Math.round(tokenSize * 0.86))
    : defaultSize;
  const visible = players.slice(0, 3);
  const overflow = players.length - visible.length;

  return (
    <div className="token-cluster">
      {visible.map((player, idx) => {
        const isMoving = player.id === movingPlayerId;
        return (
          <div
            key={player.id}
            style={{
              marginLeft: idx === 0 ? 0 : -Math.round(baseSize * 0.34),
              zIndex: isMoving ? 10 : idx + 1,
            }}
          >
            <PlayerAvatarToken
              player={player}
              size={baseSize}
              isMoving={isMoving}
              showNameTag={isMoving}
            />
          </div>
        );
      })}
      {overflow > 0 ? (
        <div
          className="avatar-token"
          style={{
            width: baseSize,
            height: baseSize,
            marginLeft: -Math.round(baseSize * 0.3),
            fontSize: 10,
            background: "#1e293b",
          }}
        >
          +{overflow}
        </div>
      ) : null}
    </div>
  );
}
