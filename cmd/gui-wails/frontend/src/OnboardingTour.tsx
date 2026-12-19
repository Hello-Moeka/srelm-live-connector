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
      '这是连接各直播整蛊与互动插件的桌面底座。左侧导航依次对应四大工作区：\n• 直播连接：扫码登录 B站并接入真实直播间\n• 插件：启用、启动、导入/更新插件，以及进入插件详情页\n• 模拟触发：不开播也能离线模拟弹幕、礼物、上舰、SC 与互动\n• 运行日志：查看连接状态、插件投递与错误排查记录',
    tip: '所有设置、登录会话和插件数据都保存在当前程序目录，支持绿色便携运行。',
  },
  {
    id: 'base-auth',
    targetId: 'live-auth-panel',
    page: 'live',
    preferredSide: 'bottom',
    title: '第一步：扫码登录 B站账号',
    content:
      '点击「生成二维码」，使用手机 B站客户端扫码并在手机上确认登录。登录完成后，底座会自动验证账号并接管后续直播间鉴权。\n\n你的登录会话通过 Windows 当前用户 DPAPI 加密保存在本机 session.dat 中；插件只接收归一化后的直播事件，绝不会接触 Cookie、二维码凭证或认证 token。',
    tip: '如遇临时网络波动导致校验异常，可在登录区点击「重试会话校验」或「清除本地登录」重新扫码。',
  },
  {
    id: 'base-room',
    targetId: 'live-room-form',
    page: 'live',
    preferredSide: 'bottom',
    title: '第二步：保存默认直播间与自启选项',
    content:
      '登录成功后输入你的 B站直播间号（支持短号或真实房号），点击「保存连接」。\n\n如果勾选了「下次启动自动连接」，以后打开 SrelmB站玩法连接器 时会自动接入该直播间；未勾选时也会保留房间号，方便手动一键开连。',
    tip: '仅填房间号但尚未登录时输入框会保持锁定，请先完成上方的扫码登录。',
  },
  {
    id: 'base-connect',
    targetId: 'live-connection-panel',
    page: 'live',
    preferredSide: 'top',
    title: '第三步：建立连接与实时事件分发',
    content:
      '点击「连接直播间」后，底座会获取真实房号与主播信息并连接弹幕服务器，支持静默检测与断线自动重连。\n\n每个插件使用独立的异步事件分发队列，只有「已启动且订阅对应事件」的插件会收到实时事件，慢插件不会阻塞其他插件，下方「真实事件」列表会同步滚动展示最新消息。',
  },
  {
    id: 'base-plugins-toolbar',
    targetId: 'plugins-toolbar',
    page: 'plugins',
    preferredSide: 'bottom',
    title: '第四步：安装与覆盖升级插件',
    content:
      '如果你使用的是便携合集（bundle）或安装包，官方插件通常已预装好；也可以通过工具栏随时扩展或升级：\n• 导入 ZIP / 导入文件夹：安装新的插件包\n• 更新 ZIP / 更新文件夹：先在下方列表选中已有插件再点击，可原地覆盖升级为更高版本',
    tip: '更新插件会自动停止旧进程并完整保留 plugin-data/<插件名>/ 下的配置、事件规则与运行状态，更新后记得重新启动插件。',
  },
  {
    id: 'base-plugins-actions',
    targetId: 'plugins-actions-bar',
    page: 'plugins',
    preferredSide: 'top',
    title: '第五步：启用、启动并进入插件配置',
    content:
      '新导入的插件默认处于停用状态，需要按顺序操作：\n1. 勾选插件行左侧复选框将其「启用」\n2. 点击「启动」或「启动全部」运行插件进程\n3. 插件处于「运行中」状态后，双击该行或点击「进入插件」即可打开它的专属概览、配置、事件规则与文件页。',
    tip: '运行中进入自带引导的插件时，还会触发对应插件的专属新手引导。',
  },
  {
    id: 'base-simulator',
    targetId: 'simulator-panel',
    page: 'simulator',
    preferredSide: 'top',
    title: '不开播也能调试：模拟触发',
    content:
      '在配置好锁链规则或捡叶子效果后，不用连接真实直播间，就能在这里选择「弹幕」「礼物」「上舰」「醒目留言」「互动」并自定义文本、礼物名、数量、金额与模拟 UID，一键投递给当前运行中且订阅该事件的插件。',
    tip: '在页面下方「接收插件」标签栏可以看到本次发送会命中哪些插件，若为空请先到「插件」页启动对应插件。',
  },
  {
    id: 'base-logs',
    targetId: 'logs-panel',
    page: 'logs',
    preferredSide: 'top',
    title: '排错与反馈：运行日志',
    content:
      '这里实时记录应用启停、B站连接、插件心跳、规则/配置保存与异常信息（最多保留最近 500 行）。支持关键词筛选，以及一键「复制最新 20 条」快速分享排查信息。',
    tip: '之后随时可以点击底座右上角的「使用引导」重温本指引；点击关闭弹窗即可开始使用，祝直播顺利！',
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
  badgeLabel = '新手引导',
  ariaLabel = '首次使用引导',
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
              跳过引导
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
              {isLast ? '开始使用' : '下一步'}
            </button>
          </div>
        </div>
      </div>
    </div>
  )
}
