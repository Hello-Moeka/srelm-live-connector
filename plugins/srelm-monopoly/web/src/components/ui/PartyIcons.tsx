import type { CSSProperties } from "react";
import type { TileActionType } from "../../types/monopoly";

interface IconProps {
  size?: number;
  className?: string;
  style?: CSSProperties;
}

const baseStyle = (size: number, extra?: CSSProperties): CSSProperties => ({
  width: size,
  height: size,
  display: "inline-block",
  flexShrink: 0,
  verticalAlign: "middle",
  ...extra,
});

export function PartyCircusIcon({ size = 18, className, style }: IconProps) {
  return (
    <svg viewBox="0 0 24 24" className={className} style={baseStyle(size, style)} aria-hidden="true">
      <path d="M12 3l8 6H4l8-6z" fill="var(--st-accent)" stroke="currentColor" strokeWidth="1.6" strokeLinejoin="round" />
      <path d="M5 9v10h14V9" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinejoin="round" />
      <path d="M10 19v-5a2 2 0 0 1 4 0v5" fill="var(--st-accent-strong)" />
      <circle cx="12" cy="2.5" r="1.4" fill="var(--st-accent-strong)" />
    </svg>
  );
}

export function TargetHintIcon({ size = 14, className, style }: IconProps) {
  return (
    <svg viewBox="0 0 24 24" className={className} style={baseStyle(size, style)} aria-hidden="true">
      <circle cx="12" cy="12" r="9" fill="none" stroke="var(--st-accent)" strokeWidth="2.2" />
      <circle cx="12" cy="12" r="5" fill="none" stroke="var(--st-accent-strong)" strokeWidth="2" />
      <circle cx="12" cy="12" r="2" fill="var(--st-accent)" />
    </svg>
  );
}

export function GiftRibbonIcon({ size = 16, className, style }: IconProps) {
  return (
    <svg viewBox="0 0 24 24" className={className} style={baseStyle(size, style)} aria-hidden="true">
      <rect x="3" y="8" width="18" height="4" rx="1.5" fill="var(--st-accent)" />
      <rect x="5" y="12" width="14" height="9" rx="2" fill="var(--st-accent-soft)" stroke="var(--st-accent)" strokeWidth="1.8" />
      <path d="M12 8v13" stroke="var(--st-accent)" strokeWidth="2" />
      <path d="M12 8c-2-3.5-6-3-6-.5s4 1.5 6 .5zm0 0c2-3.5 6-3 6-.5s-4 1.5-6 .5z" fill="var(--st-accent-strong)" />
    </svg>
  );
}

export function DiceBadgeIcon({ size = 15, className, style }: IconProps) {
  return (
    <svg viewBox="0 0 24 24" className={className} style={baseStyle(size, style)} aria-hidden="true">
      <rect x="3" y="3" width="18" height="18" rx="4.5" fill="currentColor" fillOpacity="0.12" stroke="currentColor" strokeWidth="2" />
      <circle cx="8.5" cy="8.5" r="1.7" fill="currentColor" />
      <circle cx="15.5" cy="8.5" r="1.7" fill="currentColor" />
      <circle cx="12" cy="12" r="1.7" fill="currentColor" />
      <circle cx="8.5" cy="15.5" r="1.7" fill="currentColor" />
      <circle cx="15.5" cy="15.5" r="1.7" fill="currentColor" />
    </svg>
  );
}

export function SparkleStarIcon({ size = 15, className, style }: IconProps) {
  return (
    <svg viewBox="0 0 24 24" className={className} style={baseStyle(size, style)} aria-hidden="true">
      <path
        d="M12 2l2.2 6.6L21 11l-6.8 2.4L12 20l-2.2-6.6L3 11l6.8-2.4L12 2z"
        fill="currentColor"
      />
      <circle cx="19" cy="5" r="1.5" fill="currentColor" opacity="0.75" />
    </svg>
  );
}

export function BoltEffectIcon({ size = 13, className, style }: IconProps) {
  return (
    <svg viewBox="0 0 24 24" className={className} style={baseStyle(size, style)} aria-hidden="true">
      <path
        d="M13 2L4 14h7l-1 8 10-12h-7l0-8z"
        fill="currentColor"
        strokeLinejoin="round"
      />
    </svg>
  );
}

export function FlagStartIcon({ size = 13, className, style }: IconProps) {
  return (
    <svg viewBox="0 0 24 24" className={className} style={baseStyle(size, style)} aria-hidden="true">
      <path d="M6 3v18" stroke="currentColor" strokeWidth="2.4" strokeLinecap="round" />
      <path d="M6 4h11l-2.2 4L17 12H6V4z" fill="currentColor" stroke="currentColor" strokeWidth="1.4" strokeLinejoin="round" />
    </svg>
  );
}

export function TrophyFinishIcon({ size = 13, className, style }: IconProps) {
  return (
    <svg viewBox="0 0 24 24" className={className} style={baseStyle(size, style)} aria-hidden="true">
      <path d="M7 4h10v5a5 5 0 0 1-10 0V4z" fill="currentColor" />
      <path d="M7 6H4a2 2 0 0 0 0 4h3m10-4h3a2 2 0 0 1 0 4h-3" fill="none" stroke="currentColor" strokeWidth="2" />
      <path d="M12 14v5m-4 2h8" stroke="currentColor" strokeWidth="2.2" strokeLinecap="round" />
    </svg>
  );
}

export function RocketForwardIcon({ size = 13, className, style }: IconProps) {
  return (
    <svg viewBox="0 0 24 24" className={className} style={baseStyle(size, style)} aria-hidden="true">
      <path d="M5 12h12m-5-5l6 5-6 5" fill="none" stroke="currentColor" strokeWidth="2.8" strokeLinecap="round" strokeLinejoin="round" />
      <path d="M3 8h3M3 16h3" stroke="currentColor" strokeWidth="2.2" strokeLinecap="round" />
    </svg>
  );
}

export function RewindBackwardIcon({ size = 13, className, style }: IconProps) {
  return (
    <svg viewBox="0 0 24 24" className={className} style={baseStyle(size, style)} aria-hidden="true">
      <path d="M19 12H7m5-5l-6 5 6 5" fill="none" stroke="currentColor" strokeWidth="2.8" strokeLinecap="round" strokeLinejoin="round" />
    </svg>
  );
}

export function PortalTeleportIcon({ size = 13, className, style }: IconProps) {
  return (
    <svg viewBox="0 0 24 24" className={className} style={baseStyle(size, style)} aria-hidden="true">
      <path
        d="M12 4a8 8 0 1 1-7.5 5.3"
        fill="none"
        stroke="currentColor"
        strokeWidth="2.4"
        strokeLinecap="round"
      />
      <path
        d="M12 8a4 4 0 1 1-3.5 5.9"
        fill="none"
        stroke="currentColor"
        strokeWidth="2.2"
        strokeLinecap="round"
      />
      <circle cx="12" cy="12" r="1.8" fill="currentColor" />
    </svg>
  );
}

export function HomeResetIcon({ size = 13, className, style }: IconProps) {
  return (
    <svg viewBox="0 0 24 24" className={className} style={baseStyle(size, style)} aria-hidden="true">
      <path d="M4 11l8-7 8 7v9H4v-9z" fill="currentColor" fillOpacity="0.25" stroke="currentColor" strokeWidth="2" strokeLinejoin="round" />
      <rect x="10" y="13" width="4" height="7" rx="0.8" fill="currentColor" />
    </svg>
  );
}

export function CrownSprintIcon({ size = 13, className, style }: IconProps) {
  return (
    <svg viewBox="0 0 24 24" className={className} style={baseStyle(size, style)} aria-hidden="true">
      <path d="M3 18h18l-1.5-10-4.5 4-3-6-3 6-4.5-4L3 18z" fill="currentColor" stroke="currentColor" strokeWidth="1.4" strokeLinejoin="round" />
    </svg>
  );
}

export function TileBadgeIcon({
  isStart,
  isFinish,
  actionType,
  size = 12,
}: {
  isStart?: boolean;
  isFinish?: boolean;
  actionType: TileActionType;
  size?: number;
}) {
  if (isStart) return <FlagStartIcon size={size} />;
  if (isFinish) return <TrophyFinishIcon size={size} />;
  switch (actionType) {
    case "forward":
      return <RocketForwardIcon size={size} />;
    case "backward":
      return <RewindBackwardIcon size={size} />;
    case "random_teleport":
      return <PortalTeleportIcon size={size} />;
    case "back_to_start":
      return <HomeResetIcon size={size} />;
    case "goto_finish":
      return <CrownSprintIcon size={size} />;
    default:
      return null;
  }
}
