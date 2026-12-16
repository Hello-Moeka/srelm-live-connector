import { useCallback, useEffect, useLayoutEffect, useState } from "react";
import { Sparkles, X } from "lucide-react";
import { StudioButton } from "./ui/StudioControls";

export type TourControlTab = "play" | "board" | "gifts" | "appearance";

export interface TourStep {
  id: string;
  targetId: string;
  tab?: TourControlTab;
  title: string;
  content: string;
  preferredSide: "right" | "left" | "bottom" | "top";
}

export const ONBOARDING_STEPS: TourStep[] = [
  {
    id: "welcome-board",
    targetId: "board-stage",
    tab: "play",
    preferredSide: "right",
    title: "欢迎来到直播活动大富翁",
    content:
      "当前展示的是示例预览（结束引导后可自由录入自己的玩法）。棋盘最多支持 60 格，超过 24 格会自动排成双圈，点击任意格子可直接修改内容。",
  },
  {
    id: "roll-control",
    targetId: "play-roll-card",
    tab: "play",
    preferredSide: "left",
    title: "给观众摇骰子",
    content:
      "在下方列表选中一位观众后，点「摇骰子」或直接点击棋盘正中的 3D 骰子，棋子就会顺着箭头自动前进并触发落点玩法。",
  },
  {
    id: "bulk-tiles",
    targetId: "board-bulk-box",
    tab: "board",
    preferredSide: "left",
    title: "快速写好全部格子",
    content:
      "在「棋盘定制」里可以切换常用格数，也可以在文本框里每行写一个玩法，一键生成或批量调整整张棋盘。",
  },
  {
    id: "gift-rules",
    targetId: "gift-rules-list",
    tab: "gifts",
    preferredSide: "left",
    title: "设置送礼自动加次数",
    content:
      "在这里添加直播间礼物名称和对应次数（比如送 1 个心动盲盒 +1 次），观众送礼后会自动入场并累积摇骰次数。",
  },
  {
    id: "obs-capture",
    targetId: "obs-actions",
    tab: "play",
    preferredSide: "bottom",
    title: "添加到直播间（OBS）",
    content:
      "点「复制画面地址」，在 OBS 中添加「浏览器」来源粘贴即可捕获透明棋盘。之后在「界面外观」调整配色、字体或透明度，直播画面都会实时同步。",
  },
];

interface OnboardingTourProps {
  open: boolean;
  onClose: () => void;
  onSelectTab: (tab: TourControlTab) => void;
}

interface BoxRect {
  left: number;
  top: number;
  width: number;
  height: number;
}

type BubbleSide = "right" | "left" | "bottom" | "top";

interface BubblePlacement {
  left: number;
  top: number;
  side: BubbleSide;
  arrowLeft?: number;
  arrowTop?: number;
}

function computeBubblePlacement(
  rect: BoxRect,
  preferred: BubbleSide,
  bubbleW: number,
  bubbleH: number,
): BubblePlacement {
  const vw = window.innerWidth;
  const vh = window.innerHeight;
  const gap = 16;
  const safePad = 12;

  const canRight = rect.left + rect.width + gap + bubbleW + safePad <= vw;
  const canLeft = rect.left - gap - bubbleW - safePad >= 0;
  const canBottom = rect.top + rect.height + gap + bubbleH + safePad <= vh;
  const canTop = rect.top - gap - bubbleH - safePad >= 0;

  let side: BubbleSide = preferred;
  if (side === "right" && !canRight) {
    side = canLeft ? "left" : canBottom ? "bottom" : canTop ? "top" : "left";
  } else if (side === "left" && !canLeft) {
    side = canRight ? "right" : canBottom ? "bottom" : canTop ? "top" : "bottom";
  } else if (side === "bottom" && !canBottom) {
    side = canTop ? "top" : canLeft ? "left" : canRight ? "right" : "bottom";
  } else if (side === "top" && !canTop) {
    side = canBottom ? "bottom" : canLeft ? "left" : canRight ? "right" : "bottom";
  }

  // 若目标区域特别大（例如整个大棋盘），气泡优先放到右侧面板边界或居中偏右不遮挡中心
  const targetCenterX = rect.left + rect.width / 2;
  const targetCenterY = rect.top + rect.height / 2;

  let left = safePad;
  let top = safePad;

  if (side === "right") {
    left = Math.min(vw - bubbleW - safePad, rect.left + rect.width + gap);
    top = Math.max(safePad, Math.min(vh - bubbleH - safePad, targetCenterY - bubbleH / 2));
  } else if (side === "left") {
    left = Math.max(safePad, rect.left - gap - bubbleW);
    top = Math.max(safePad, Math.min(vh - bubbleH - safePad, targetCenterY - bubbleH / 2));
  } else if (side === "bottom") {
    left = Math.max(safePad, Math.min(vw - bubbleW - safePad, targetCenterX - bubbleW / 2));
    top = Math.min(vh - bubbleH - safePad, rect.top + rect.height + gap);
  } else {
    left = Math.max(safePad, Math.min(vw - bubbleW - safePad, targetCenterX - bubbleW / 2));
    top = Math.max(safePad, rect.top - gap - bubbleH);
  }

  // 如果目标在屏幕左侧占据大面积（如棋盘），向右放置时避免越过屏幕边缘
  if (side === "right" && rect.left + rect.width > vw - bubbleW - safePad * 2) {
    left = Math.max(safePad, vw - bubbleW - safePad * 2);
  }

  const arrowClampPad = 24;
  if (side === "top" || side === "bottom") {
    const arrowLeft = Math.max(
      arrowClampPad,
      Math.min(bubbleW - arrowClampPad, targetCenterX - left),
    );
    return { left, top, side, arrowLeft };
  }

  const arrowTop = Math.max(
    arrowClampPad,
    Math.min(bubbleH - arrowClampPad, targetCenterY - top),
  );
  return { left, top, side, arrowTop };
}

export function OnboardingTour({
  open,
  onClose,
  onSelectTab,
}: OnboardingTourProps) {
  const [stepIdx, setStepIdx] = useState(0);
  const [targetRect, setTargetRect] = useState<BoxRect | null>(null);

  const step = ONBOARDING_STEPS[stepIdx] ?? ONBOARDING_STEPS[0];
  const totalSteps = ONBOARDING_STEPS.length;

  useEffect(() => {
    if (open) {
      setStepIdx(0);
    }
  }, [open]);

  const measureTarget = useCallback(() => {
    if (!open || !step) return;
    const el = document.querySelector<HTMLElement>(
      `[data-tour-id="${step.targetId}"]`,
    );
    if (!el) {
      setTargetRect(null);
      return;
    }
    const r = el.getBoundingClientRect();
    const pad = 6;
    setTargetRect({
      left: Math.max(4, r.left - pad),
      top: Math.max(4, r.top - pad),
      width: Math.min(window.innerWidth - 8, r.width + pad * 2),
      height: Math.min(window.innerHeight - 8, r.height + pad * 2),
    });
  }, [open, step]);

  useEffect(() => {
    if (!open) return;
    if (step.tab) {
      onSelectTab(step.tab);
    }

    const scrollAndMeasure = () => {
      const el = document.querySelector<HTMLElement>(
        `[data-tour-id="${step.targetId}"]`,
      );
      if (el && step.targetId !== "board-stage") {
        el.scrollIntoView({ behavior: "smooth", block: "nearest" });
      }
      measureTarget();
    };

    const rafId = requestAnimationFrame(scrollAndMeasure);
    const timerId = window.setTimeout(scrollAndMeasure, 140);

    return () => {
      cancelAnimationFrame(rafId);
      window.clearTimeout(timerId);
    };
  }, [open, step, onSelectTab, measureTarget]);

  useLayoutEffect(() => {
    if (!open) return;
    const onReflow = () => measureTarget();
    window.addEventListener("resize", onReflow);
    window.addEventListener("scroll", onReflow, true);
    return () => {
      window.removeEventListener("resize", onReflow);
      window.removeEventListener("scroll", onReflow, true);
    };
  }, [open, measureTarget]);

  useEffect(() => {
    if (!open) return;
    const onKeyDown = (e: KeyboardEvent) => {
      if (e.key === "Escape") {
        onClose();
      }
    };
    window.addEventListener("keydown", onKeyDown);
    return () => window.removeEventListener("keydown", onKeyDown);
  }, [open, onClose]);

  if (!open) return null;

  const bubbleW = Math.min(344, window.innerWidth - 24);
  const bubbleH = 212;
  const fallbackRect: BoxRect = {
    left: window.innerWidth / 2 - 140,
    top: window.innerHeight / 2 - 80,
    width: 280,
    height: 160,
  };
  const placement = computeBubblePlacement(
    targetRect ?? fallbackRect,
    step.preferredSide,
    bubbleW,
    bubbleH,
  );

  const isFirst = stepIdx === 0;
  const isLast = stepIdx === totalSteps - 1;

  return (
    <div className="tour-overlay" role="dialog" aria-modal="true" aria-label="首次使用引导">
      {targetRect ? (
        <div
          className="tour-spotlight"
          style={{
            left: targetRect.left,
            top: targetRect.top,
            width: targetRect.width,
            height: targetRect.height,
          }}
        />
      ) : null}

      <div
        key={step.id}
        className={`tour-bubble-card is-side-${placement.side}`}
        style={{
          left: placement.left,
          top: placement.top,
          width: bubbleW,
        }}
      >
        <span
          className={`tour-bubble-arrow is-side-${placement.side}`}
          style={{
            left:
              placement.side === "top" || placement.side === "bottom"
                ? placement.arrowLeft
                : undefined,
            top:
              placement.side === "left" || placement.side === "right"
                ? placement.arrowTop
                : undefined,
          }}
        />

        <div className="tour-bubble-head">
          <span className="tour-step-pill">
            <Sparkles size={12} />
            <span>
              新手引导 · 第 {stepIdx + 1} / {totalSteps} 步
            </span>
          </span>
          <button
            type="button"
            className="tour-close-btn"
            aria-label="关闭引导"
            onClick={onClose}
          >
            <X size={14} />
          </button>
        </div>

        <h3 className="tour-bubble-title">{step.title}</h3>
        <p className="tour-bubble-desc">{step.content}</p>

        <div className="tour-bubble-footer">
          <div className="tour-dots" aria-hidden="true">
            {ONBOARDING_STEPS.map((item, idx) => (
              <span
                key={item.id}
                className={`tour-dot ${idx === stepIdx ? "is-active" : ""}`}
              />
            ))}
          </div>

          <div style={{ display: "flex", alignItems: "center", gap: 6 }}>
            <StudioButton size="sm" variant="ghost" onClick={onClose}>
              跳过引导
            </StudioButton>
            {!isFirst ? (
              <StudioButton
                size="sm"
                onClick={() => setStepIdx((prev) => Math.max(0, prev - 1))}
              >
                上一步
              </StudioButton>
            ) : null}
            <StudioButton
              size="sm"
              variant="filled"
              onClick={() => {
                if (isLast) {
                  onClose();
                } else {
                  setStepIdx((prev) => Math.min(totalSteps - 1, prev + 1));
                }
              }}
            >
              {isLast ? "开始使用" : "下一步"}
            </StudioButton>
          </div>
        </div>
      </div>
    </div>
  );
}
