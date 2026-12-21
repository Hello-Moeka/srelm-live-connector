import { Check, Copy, MessageCircle } from 'lucide-react'

export const FEEDBACK_QQ_GROUP = '1138772780'

export interface SidebarFeedbackCardProps {
  groupNumber?: string
  copied: boolean
  onCopy: () => void
}

export function SidebarFeedbackCard({
  groupNumber = FEEDBACK_QQ_GROUP,
  copied,
  onCopy,
}: SidebarFeedbackCardProps) {
  return (
    <div className="sidebar-feedback">
      <button
        aria-label={`复制问题反馈QQ群号 ${groupNumber}`}
        className={`sidebar-feedback-card ${copied ? 'copied' : ''}`}
        onClick={onCopy}
        title={`点击复制问题反馈QQ群号：${groupNumber}`}
        type="button"
      >
        <span className="sidebar-feedback-head">
          <span className="sidebar-feedback-title">
            <MessageCircle size={13} />
            <span>问题反馈QQ群</span>
          </span>
          <span className="sidebar-feedback-action">
            {copied ? (
              <>
                <Check size={12} />
                <span>已复制</span>
              </>
            ) : (
              <>
                <Copy size={12} />
                <span>复制</span>
              </>
            )}
          </span>
        </span>
        <span className="sidebar-feedback-number">{groupNumber}</span>
      </button>
    </div>
  )
}
