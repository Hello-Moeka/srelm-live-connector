import { useCallback, useEffect, useLayoutEffect, useRef, useState } from 'react'
import { Lightbulb, Sparkles, X } from 'lucide-react'
import './OnboardingTour.css'

export type TourBubbleSide = 'right' | 'left' | 'bottom' | 'top'

export interface TourStep {
  id: string
  targetId: string
  page?: 'live' | 'plugins' | 'simulator' | 'logs'
  tab?: 'overview' | 'config' | 'rules' | 'files'
  title: string
  content: string
  tip?: string
  preferredSide: TourBubbleSide
}

export interface BoxRect {
  left: number
  top: number
  width: number
  height: number
}

export interface BubblePlacement {
  left: number
  top: number
  side: TourBubbleSide
  arrowLeft?: number
  arrowTop?: number
}

export const BASE_ONBOARDING_STORAGE_KEY = 'srelm-base-onboarding-v1'

export function pluginOnboardingStorageKey(pluginName: string): string {
  return `srelm-plugin-onboarding-v1:${pluginName}`
}

export function escapeTourTargetSelector(targetId: string): string {
  if (typeof CSS !== 'undefined' && typeof CSS.escape === 'function') {
    return `[data-tour-id="${CSS.escape(targetId)}"]`
  }
  const escaped = targetId.replace(/\\/g, '\\\\').replace(/"/g, '\\"')
  return `[data-tour-id="${escaped}"]`
}

export function findTourTarget(targetId: string): HTMLElement | null {
  if (!targetId || typeof document === 'undefined') return null
  try {
    return document.querySelector<HTMLElement>(escapeTourTargetSelector(targetId))
  } catch {
    return null
  }
}

export const BASE_ONBOARDING_STEPS: TourStep[] = [
  {
    id: 'base-nav',
    targetId: 'sidebar-nav',
    page: 'live',
    preferredSide: 'right',
    title: '欢迎使用 Srelm B站玩法连接器',
    content:
      '这个软件帮你把 B站观众的弹幕和礼物，变成直播间里的互动小游戏。\n只需 3 步就能开玩：① 连上直播间 → ② 启动想玩的插件 → ③ 把画面放进 OBS 或哔哩哔哩直播姬。',
    tip: '所有设置都会自动保存在软件文件夹里，下次打开直接接着用。',
  },
  {
    id: 'base-auth',
    targetId: 'live-auth-panel',
    page: 'live',
    preferredSide: 'bottom',
    title: '第 1 步：用手机 B站扫一扫登录',
    content:
      '点「生成二维码」，打开手机 B站 App 扫一扫并点确认登录。\n登录信息会安全保存在你自己电脑里，下次打开不用重复扫码，插件也不会看到你的账号密码。',
    tip: '如果网络不好提示登录失败，点「重试会话校验」或「清除本地登录」重新扫一次就行。',
  },
  {
    id: 'base-room',
    targetId: 'live-room-form',
    page: 'live',
    preferredSide: 'bottom',
    title: '第 2 步：填好自己的直播间号',
    content:
      '用浏览器打开你的 B站直播间，网址最后面那串数字就是房间号（短号或长号都可以）。\n填进去点「保存连接」，勾选「下次启动自动连接」以后打开软件就更省事。',
    tip: '还没扫码登录时输入框是锁住的，先完成上面扫码就能填写啦。',
  },
  {
    id: 'base-connect',
    targetId: 'live-connection-panel',
    page: 'live',
    preferredSide: 'top',
    title: '第 3 步：点一下连上直播间',
    content:
      '点「连接直播间」，看到绿色「已连上直播间」就成功啦！\n开播后观众发弹幕、送礼物都会实时出现在下面；网络闪断了软件也会自动帮你重连。',
  },
  {
    id: 'base-plugins-toolbar',
    targetId: 'plugins-toolbar',
    page: 'plugins',
    preferredSide: 'bottom',
    title: '第 4 步：下载新玩法与一键更新',
    content:
      '不用去网盘找压缩包：在下方「可在线安装的官方插件」点一下就能直接装好。\n有新版本时也能点「一键更新」，你之前设置好的规则和记录都会完整保留。',
    tip: '如果别人发给你一个玩法压缩包，也可以点「导入 ZIP」手动安装。',
  },
  {
    id: 'base-plugins-actions',
    targetId: 'plugins-actions-bar',
    page: 'plugins',
    preferredSide: 'top',
    title: '第 5 步：启动玩法并把画面放到直播软件里',
    content:
      '按顺序点 3 下：① 勾选左边「启用」 → ② 点「启动」 → ③ 点「打开玩法设置」。\n复制里面的画面链接：OBS 在来源点 + 选「浏览器」粘贴；哔哩哔哩直播姬在素材点 + 选「浏览器源」粘贴，并务必点开「高级设置」填好推荐的宽度和高度！',
    tip: '不要不填宽高直接在画面里硬拉边框，否则画面会模糊或比例变形。',
  },
  {
    id: 'base-simulator',
    targetId: 'simulator-panel',
    page: 'simulator',
    preferredSide: 'top',
    title: '开播前试玩：不用花钱也能测试',
    content:
      '不用真开播，也不用真的刷礼物！选好「弹幕」「礼物」「上舰」或「醒目留言」，点发送就能假装观众互动，马上看看游戏有没有反应。',
    tip: '如果下方「接收插件」是空的，说明还没有启动玩法，先回左边「插件」页点启动再回来试玩。',
  },
  {
    id: 'base-logs',
    targetId: 'logs-panel',
    page: 'logs',
    preferredSide: 'top',
    title: '问题排查日志（平时不用管）',
    content:
      '这里会自动记下软件的工作流水，正常运行期间完全不用看它。\n万一遇到断线或启动失败，点右上角「复制最新 20 条」发到 QQ 群，就能最快帮你解决。',
    tip: '随时都能点右上角「新手教学」重看一遍，点右下角按钮就开始用吧，祝开播愉快！',
  },
]

export function computeBubblePlacement(
  rect: BoxRect,
  preferred: TourBubbleSide,
  bubbleW: number,
  bubbleH: number,
  viewport?: { width: number; height: number },
): BubblePlacement {
  const vw = viewport?.width ?? window.innerWidth
  const vh = viewport?.height ?? window.innerHeight
  const gap = 16
  const safePad = 14

  const canRight = rect.left + rect.width + gap + bubbleW + safePad <= vw
  const canLeft = rect.left - gap - bubbleW - safePad >= 0
  const canBottom = rect.top + rect.height + gap + bubbleH + safePad <= vh
  const canTop = rect.top - gap - bubbleH - safePad >= 0

  let side: TourBubbleSide = preferred
  if (side === 'right' && !canRight) {
    side = canLeft ? 'left' : canBottom ? 'bottom' : canTop ? 'top' : 'right'
  } else if (side === 'left' && !canLeft) {
    side = canRight ? 'right' : canBottom ? 'bottom' : canTop ? 'top' : 'bottom'
  } else if (side === 'bottom' && !canBottom) {
    side = canTop ? 'top' : canRight ? 'right' : canLeft ? 'left' : 'bottom'
  } else if (side === 'top' && !canTop) {
    side = canBottom ? 'bottom' : canRight ? 'right' : canLeft ? 'left' : 'top'
  }

  const targetCenterX = rect.left + rect.width / 2
  const targetCenterY = rect.top + rect.height / 2

  let left = safePad
  let top = safePad

  if (side === 'right') {
    left = Math.min(vw - bubbleW - safePad, Math.max(safePad, rect.left + rect.width + gap))
    top = Math.max(safePad, Math.min(vh - bubbleH - safePad, targetCenterY - bubbleH / 2))
  } else if (side === 'left') {
    left = Math.max(safePad, Math.min(vw - bubbleW - safePad, rect.left - gap - bubbleW))
    top = Math.max(safePad, Math.min(vh - bubbleH - safePad, targetCenterY - bubbleH / 2))
  } else if (side === 'bottom') {
    left = Math.max(safePad, Math.min(vw - bubbleW - safePad, targetCenterX - bubbleW / 2))
    top = Math.max(safePad, Math.min(vh - bubbleH - safePad, rect.top + rect.height + gap))
  } else {
    left = Math.max(safePad, Math.min(vw - bubbleW - safePad, targetCenterX - bubbleW / 2))
    top = Math.max(safePad, Math.min(vh - bubbleH - safePad, rect.top - gap - bubbleH))
  }

  const arrowClampPad = 24
  if (side === 'top' || side === 'bottom') {
    const arrowLeft = Math.max(
      arrowClampPad,
      Math.min(bubbleW - arrowClampPad, targetCenterX - left),
    )
    return { left, top, side, arrowLeft }
  }

  const arrowTop = Math.max(
    arrowClampPad,
    Math.min(bubbleH - arrowClampPad, targetCenterY - top),
  )
  return { left, top, side, arrowTop }
}

interface OnboardingTourProps {
  open: boolean
  tourKey?: string
  steps: TourStep[]
  badgeLabel?: string
  ariaLabel?: string
  onClose: () => void
  onActivateStep?: (step: TourStep) => void
}

export function OnboardingTour({
  open,
  tourKey,
  steps,
  badgeLabel = '新手教学',
  ariaLabel = '首次使用新手教学',
  onClose,
  onActivateStep,
}: OnboardingTourProps) {
  const [stepIdx, setStepIdx] = useState(0)
  const [targetRect, setTargetRect] = useState<BoxRect | null>(null)
  const [bubbleSize, setBubbleSize] = useState<{ width: number; height: number }>({
    width: 380,
    height: 250,
  })
  const bubbleRef = useRef<HTMLDivElement | null>(null)
  const onActivateStepRef = useRef(onActivateStep)
  onActivateStepRef.current = onActivateStep

  const totalSteps = steps.length
  const safeIdx = totalSteps > 0 ? Math.min(stepIdx, totalSteps - 1) : 0
  const step = steps[safeIdx]
  const stepRef = useRef(step)
  stepRef.current = step
  const stepId = step?.id ?? ''
  const stepTargetId = step?.targetId ?? ''
  const stepPage = step?.page
  const stepTab = step?.tab

  useEffect(() => {
    if (open) {
      setStepIdx(0)
    }
  }, [open, tourKey])

  const measureTarget = useCallback(() => {
    if (!open || !stepTargetId) {
      setTargetRect(null)
      return
    }
    const el = findTourTarget(stepTargetId)
    if (!el) {
      setTargetRect(null)
      return
    }
    const r = el.getBoundingClientRect()
    if (r.width <= 0 || r.height <= 0) {
      setTargetRect(null)
      return
    }
    const pad = 6
    const left = Math.max(4, r.left - pad)
    const top = Math.max(4, r.top - pad)
    const right = Math.min(window.innerWidth - 4, r.right + pad)
    const bottom = Math.min(window.innerHeight - 4, r.bottom + pad)
    setTargetRect({
      left,
      top,
      width: Math.max(24, right - left),
      height: Math.max(24, bottom - top),
    })
  }, [open, stepTargetId])

  useEffect(() => {
    if (!open || !stepId || !stepTargetId) return
    if (stepRef.current) {
      onActivateStepRef.current?.(stepRef.current)
    }

    let scrolled = false
    const scrollAndMeasure = () => {
      const el = findTourTarget(stepTargetId)
      if (el && !scrolled) {
        scrolled = true
        el.scrollIntoView({ behavior: 'smooth', block: 'center', inline: 'nearest' })
      }
      measureTarget()
    }

    const rafId = window.requestAnimationFrame(scrollAndMeasure)
    const timer1 = window.setTimeout(scrollAndMeasure, 140)
    const timer2 = window.setTimeout(measureTarget, 340)

    return () => {
      window.cancelAnimationFrame(rafId)
      window.clearTimeout(timer1)
      window.clearTimeout(timer2)
    }
  }, [open, stepId, stepTargetId, stepPage, stepTab, measureTarget])

  useLayoutEffect(() => {
    if (!open) return
    const onReflow = () => measureTarget()
    window.addEventListener('resize', onReflow)
    window.addEventListener('scroll', onReflow, true)
    let observer: ResizeObserver | null = null
    const el = stepTargetId
      ? findTourTarget(stepTargetId)
      : null
    if (el && typeof ResizeObserver !== 'undefined') {
      observer = new ResizeObserver(onReflow)
      observer.observe(el)
    }
    return () => {
      window.removeEventListener('resize', onReflow)
      window.removeEventListener('scroll', onReflow, true)
      observer?.disconnect()
    }
  }, [open, stepTargetId, measureTarget])

  useLayoutEffect(() => {
    if (!open || !bubbleRef.current) return
    const rect = bubbleRef.current.getBoundingClientRect()
    if (rect.width > 0 && rect.height > 0) {
      setBubbleSize((prev) =>
        Math.abs(prev.width - rect.width) > 1 || Math.abs(prev.height - rect.height) > 1
          ? { width: rect.width, height: rect.height }
          : prev,
      )
    }
  }, [open, safeIdx, step?.content, step?.tip])

  useEffect(() => {
    if (!open || totalSteps === 0) return
    const onKeyDown = (event: KeyboardEvent) => {
      if (event.key === 'Escape') {
        event.preventDefault()
        onClose()
        return
      }
      const target = event.target as HTMLElement | null
      if (
        target &&
        (target.tagName === 'INPUT' ||
          target.tagName === 'TEXTAREA' ||
          target.tagName === 'SELECT')
      ) {
        return
      }
      if (event.key === 'ArrowRight') {
        event.preventDefault()
        setStepIdx((prev) => Math.min(totalSteps - 1, prev + 1))
      } else if (event.key === 'ArrowLeft') {
        event.preventDefault()
        setStepIdx((prev) => Math.max(0, prev - 1))
      }
    }
    window.addEventListener('keydown', onKeyDown)
    return () => window.removeEventListener('keydown', onKeyDown)
  }, [open, totalSteps, onClose])

  if (!open || !step) return null

  const bubbleW = Math.min(392, window.innerWidth - 28)
  const fallbackRect: BoxRect = {
    left: window.innerWidth / 2 - 160,
    top: window.innerHeight / 2 - 90,
    width: 320,
    height: 180,
  }
  const placement = computeBubblePlacement(
    targetRect ?? fallbackRect,
    step.preferredSide,
    bubbleW,
    bubbleSize.height,
  )

  const isFirst = safeIdx === 0
  const isLast = safeIdx === totalSteps - 1

  return (
    <div
      className="tour-overlay"
      role="dialog"
      aria-modal="true"
      aria-label={ariaLabel}
    >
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
      ) : (
        <div className="tour-fallback-backdrop" />
      )}

      <div
        key={step.id}
        ref={bubbleRef}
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
              placement.side === 'top' || placement.side === 'bottom'
                ? placement.arrowLeft
                : undefined,
            top:
              placement.side === 'left' || placement.side === 'right'
                ? placement.arrowTop
                : undefined,
          }}
        />

        <div className="tour-bubble-head">
          <span className="tour-step-pill">
            <Sparkles size={12} />
            <span>
              {badgeLabel} · 第 {safeIdx + 1} / {totalSteps} 步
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
        <div className="tour-bubble-desc">{step.content}</div>

        {step.tip && (
          <div className="tour-bubble-tip">
            <Lightbulb size={14} />
            <span>{step.tip}</span>
          </div>
        )}

        <div className="tour-bubble-footer">
          <div className="tour-dots" role="tablist" aria-label="引导步骤">
            {steps.map((item, idx) => (
              <button
                key={item.id}
                type="button"
                className={`tour-dot ${idx === safeIdx ? 'is-active' : ''}`}
                aria-label={`跳到第 ${idx + 1} 步：${item.title}`}
                aria-current={idx === safeIdx ? 'step' : undefined}
                onClick={() => setStepIdx(idx)}
              />
            ))}
          </div>

          <div className="tour-actions">
            <button
              type="button"
              className="button subtle tour-btn-sm"
              onClick={onClose}
            >
              跳过教学
            </button>
            {!isFirst && (
              <button
                type="button"
                className="button secondary tour-btn-sm"
                onClick={() => setStepIdx((prev) => Math.max(0, prev - 1))}
              >
                上一步
              </button>
            )}
            <button
              type="button"
              className="button primary tour-btn-sm"
              onClick={() => {
                if (isLast) {
                  onClose()
                } else {
                  setStepIdx((prev) => Math.min(totalSteps - 1, prev + 1))
                }
              }}
            >
              {isLast ? '我知道啦，开始使用' : '下一步'}
            </button>
          </div>
        </div>
      </div>
    </div>
  )
}
