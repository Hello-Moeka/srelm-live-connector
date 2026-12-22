import { useCallback, useEffect, useState } from 'react'
import { ArrowLeft, ArrowRight, Bomb, Check, Compass, Globe, Monitor, Sparkles, X } from 'lucide-react'

export const ONBOARDING_STORAGE_KEY = 'srelm_bomb_tour_v1_done'

export interface TourStep {
  id: string
  target?: string
  title: string
  body: string
  tip?: string
}

export const CONTROL_TOUR_STEPS: TourStep[] = [
  {
    id: 'welcome',
    title: '欢迎来到数字炸弹',
    body: '主播与观众同局轮流猜数避雷！开启报名后，观众发弹幕即可自动加入，轮到自己时发数字就自动落子。支持单机互动与多主播分享链接同房联机。',
    tip: '随时点击右上角「?」可重新打开本向导。',
  },
  {
    id: 'style',
    target: 'style-toggle',
    title: '双套界面风格实时切换',
    body: '点击这里可在「桌游毛玻璃（立体 3D 键帽卡片）」与「悬浮极简（去底框透出画面）」之间一键切换，浏览器控制台与 OBS 源会实时同步。',
    tip: '也可以在「OBS」面板复制带 ?style= 的专属链接。',
  },
  {
    id: 'spotlight',
    target: 'spotlight',
    title: '回合聚光与紧张度条',
    body: '实时显示当前轮到谁、剩余安全范围与炸弹数量；进度条会随剩余格数减少从主色过渡到暖橙与警示绯红。',
    tip: '轮到观众时发送数字弹幕即自动落子，房主也可点击棋盘代选。',
  },
  {
    id: 'board',
    target: 'board',
    title: '7 种消除玩法与防算死规则',
    body: '棋盘默认采用正方形实体键帽。「冷热雷达」只消除点击的那 1 格，并以红/橙/蓝/灰四档纯色提示大致冷热（无精确距离数字）；十字、斜切与行列也已收敛单次消除量，多人局更耐玩！',
    tip: '点底部「玩法」可切换全部 7 种模式、乱序排布与 1~5 颗多雷。',
  },
  {
    id: 'dock',
    target: 'dock',
    title: '报名控制与快捷开局',
    body: '点击「报名」开启观众弹幕入局（无倒计时，由主播手动点击「停止报名」锁定名单），再点「开始游戏 / 再来一局」即可埋雷开战。',
    tip: '支持一键跳过当前回合或重置棋盘。',
  },
  {
    id: 'nav',
    target: 'nav',
    title: '五个常用按钮都在这里',
    body: '• 玩家：加减玩家、打乱顺序\n• 玩法：切换 7 种模式、格子数量和音效\n• 主题：一键换 6 套漂亮皮肤\n• 联机：发链接约别的主播一起玩\n• OBS：复制画面链接放进 OBS 或哔哩哔哩直播姬（直播姬记得点开【高级设置】填宽高！）',
  },
]

export function hasCompletedOnboarding(): boolean {
  try {
    return typeof window !== 'undefined' && window.localStorage.getItem(ONBOARDING_STORAGE_KEY) === '1'
  } catch {
    return false
  }
}

export function markOnboardingCompleted(): void {
  try {
    if (typeof window !== 'undefined') {
      window.localStorage.setItem(ONBOARDING_STORAGE_KEY, '1')
    }
  } catch {
    // ignore storage restrictions / privacy mode
  }
}

interface OnboardingTourProps {
  open: boolean
  onClose: () => void
}

interface RectBox {
  top: number
  left: number
  width: number
  height: number
}

export function OnboardingTour({ open, onClose }: OnboardingTourProps) {
  const [stepIdx, setStepIdx] = useState(0)
  const [targetRect, setTargetRect] = useState<RectBox | null>(null)
  const [vp, setVp] = useState<{ w: number; h: number }>({ w: 1280, h: 800 })

  const step = CONTROL_TOUR_STEPS[stepIdx] ?? CONTROL_TOUR_STEPS[0]
  const isFirst = stepIdx === 0
  const isLast = stepIdx === CONTROL_TOUR_STEPS.length - 1

  const measure = useCallback(() => {
    setVp({ w: window.innerWidth, h: window.innerHeight })
    if (!step.target) {
      setTargetRect(null)
      return
    }
    const el = document.querySelector(`[data-tour="${step.target}"]`)
    if (!el) {
      setTargetRect(null)
      return
    }
    const r = el.getBoundingClientRect()
    if (r.width <= 0 || r.height <= 0) {
      setTargetRect(null)
      return
    }
    setTargetRect({
      top: r.top,
      left: r.left,
      width: r.width,
      height: r.height,
    })
  }, [step.target])

  useEffect(() => {
    if (!open) return
    setStepIdx(0)
  }, [open])

  useEffect(() => {
    if (!open) return
    measure()
    const onResize = () => measure()
    window.addEventListener('resize', onResize)
    return () => window.removeEventListener('resize', onResize)
  }, [open, measure])

  useEffect(() => {
    if (!open) return
    const onKey = (e: KeyboardEvent) => {
      if (e.key === 'Escape') {
        e.preventDefault()
        onClose()
      } else if (e.key === 'ArrowRight') {
        e.preventDefault()
        if (isLast) onClose()
        else setStepIdx((i) => Math.min(CONTROL_TOUR_STEPS.length - 1, i + 1))
      } else if (e.key === 'ArrowLeft') {
        e.preventDefault()
        setStepIdx((i) => Math.max(0, i - 1))
      }
    }
    window.addEventListener('keydown', onKey)
    return () => window.removeEventListener('keydown', onKey)
  }, [open, isLast, onClose])

  if (!open) return null

  const pad = 6
  const popWidth = Math.min(336, Math.max(260, vp.w - 28))
  let popoverStyle: React.CSSProperties

  if (!targetRect) {
    popoverStyle = {
      width: `${popWidth}px`,
      left: '50%',
      top: '50%',
      transform: 'translate(-50%, -50%)',
    }
  } else {
    const spaceBelow = vp.h - (targetRect.top + targetRect.height + pad)
    const spaceAbove = targetRect.top - pad
    const spaceRight = vp.w - (targetRect.left + targetRect.width + pad)
    const estH = 228

    if (spaceRight >= popWidth + 24 && vp.w >= 860 && targetRect.height >= 120) {
      // Place cleanly to the right of large vertical targets (like the board)
      const left = Math.min(vp.w - popWidth - 14, targetRect.left + targetRect.width + 16)
      const top = Math.max(14, Math.min(vp.h - estH - 14, targetRect.top + targetRect.height / 2 - estH / 2))
      popoverStyle = { width: `${popWidth}px`, left: `${Math.round(left)}px`, top: `${Math.round(top)}px` }
    } else if (spaceBelow >= estH + 14 || spaceBelow >= spaceAbove) {
      const left = Math.max(14, Math.min(vp.w - popWidth - 14, targetRect.left + targetRect.width / 2 - popWidth / 2))
      const top = Math.max(14, Math.min(vp.h - estH - 14, targetRect.top + targetRect.height + 14))
      popoverStyle = { width: `${popWidth}px`, left: `${Math.round(left)}px`, top: `${Math.round(top)}px` }
    } else {
      const left = Math.max(14, Math.min(vp.w - popWidth - 14, targetRect.left + targetRect.width / 2 - popWidth / 2))
      const bottom = Math.max(14, Math.min(vp.h - estH - 14, vp.h - targetRect.top + 14))
      popoverStyle = { width: `${popWidth}px`, left: `${Math.round(left)}px`, bottom: `${Math.round(bottom)}px` }
    }
  }

  return (
    <div className="tour-layer" role="dialog" aria-modal="true" aria-label="数字炸弹新手向导">
      <div className={`tour-backdrop ${targetRect ? 'has-spot' : ''}`} onClick={onClose} />

      {targetRect && (
        <div
          className="tour-highlight"
          aria-hidden="true"
          style={{
            top: `${Math.max(2, targetRect.top - pad)}px`,
            left: `${Math.max(2, targetRect.left - pad)}px`,
            width: `${targetRect.width + pad * 2}px`,
            height: `${targetRect.height + pad * 2}px`,
          }}
        />
      )}

      <div className="tour-popover" style={popoverStyle}>
        <div className="tour-header">
          <span className="tour-badge">
            <Compass size={12} />
            新手向导 · {stepIdx + 1}/{CONTROL_TOUR_STEPS.length}
          </span>
          <button type="button" className="round-icon-btn tour-close" onClick={onClose} title="跳过向导">
            <X size={13} />
          </button>
        </div>

        <h3 className="tour-title">{step.title}</h3>
        <p className="tour-body">{step.body}</p>
        {step.tip && <div className="tour-tip">{step.tip}</div>}

        <div className="tour-footer">
          <div className="tour-dots" aria-hidden="true">
            {CONTROL_TOUR_STEPS.map((s, idx) => (
              <span key={s.id} className={idx === stepIdx ? 'active' : idx < stepIdx ? 'done' : ''} />
            ))}
          </div>

          <div className="tour-actions">
            {isFirst ? (
              <button type="button" className="btn ghost compact-btn" onClick={onClose}>
                跳过
              </button>
            ) : (
              <button
                type="button"
                className="btn secondary compact-btn"
                onClick={() => setStepIdx((i) => Math.max(0, i - 1))}
              >
                <ArrowLeft size={13} />
                上一步
              </button>
            )}

            <button
              type="button"
              className="btn primary compact-btn"
              onClick={() => {
                if (isLast) onClose()
                else setStepIdx((i) => Math.min(CONTROL_TOUR_STEPS.length - 1, i + 1))
              }}
            >
              {isLast ? (
                <>
                  <Check size={13} />
                  开始游玩
                </>
              ) : (
                <>
                  下一步
                  <ArrowRight size={13} />
                </>
              )}
            </button>
          </div>
        </div>
      </div>
    </div>
  )
}

interface LobbyGuideModalProps {
  open: boolean
  onClose: () => void
}

export function LobbyGuideModal({ open, onClose }: LobbyGuideModalProps) {
  useEffect(() => {
    if (!open) return
    const onKey = (e: KeyboardEvent) => {
      if (e.key === 'Escape') {
        e.preventDefault()
        onClose()
      }
    }
    window.addEventListener('keydown', onKey)
    return () => window.removeEventListener('keydown', onKey)
  }, [open, onClose])

  if (!open) return null

  return (
    <div className="tour-layer" role="dialog" aria-modal="true" aria-label="数字炸弹联机大厅新手向导">
      <div className="tour-backdrop" onClick={onClose} />
      <div className="lobby-guide-modal">
        <div className="tour-header">
          <span className="tour-badge">
            <Sparkles size={12} />
            30 秒快速上手
          </span>
          <button type="button" className="round-icon-btn tour-close" onClick={onClose} title="关闭">
            <X size={13} />
          </button>
        </div>

        <h3 className="tour-title">怎么和朋友 / 观众一起玩？</h3>

        <div className="lobby-guide-list">
          <div className="lobby-guide-item">
            <span className="guide-ico">
              <Globe size={15} />
            </span>
            <div>
              <strong>1. 创建房间或输入 6 位码加入</strong>
              <p>房主创建后复制邀请链接发给其他主播，对方无需安装软件，打开网页即可同局竞技。</p>
            </div>
          </div>

          <div className="lobby-guide-item">
            <span className="guide-ico">
              <Bomb size={15} />
            </span>
            <div>
              <strong>2. 7 种玩法 & 纯色冷热雷达</strong>
              <p>冷热雷达仅消除点击格并以红/橙/蓝/灰提示大致冷热（不标精确数字）；十字、斜切与行列已收敛消除量，多人局更耐玩。</p>
            </div>
          </div>

          <div className="lobby-guide-item">
            <span className="guide-ico">
              <Monitor size={15} />
            </span>
            <div>
              <strong>3. 放进 OBS 或哔哩哔哩直播姬</strong>
              <p>OBS 选「浏览器」粘贴；哔哩哔哩直播姬选「浏览器源」并务必点开【高级设置】填写推荐宽高（竖版 380×560 / 小横 480×360 / 挂件 540×310）。</p>
            </div>
          </div>
        </div>

        <button type="button" className="btn primary full-btn" style={{ marginTop: 12 }} onClick={onClose}>
          <Check size={14} />
          知道了，开始开房
        </button>
      </div>
    </div>
  )
}
