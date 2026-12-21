import { renderToStaticMarkup } from 'react-dom/server'
import { describe, expect, it } from 'vitest'
import { FEEDBACK_QQ_GROUP, SidebarFeedbackCard } from './SidebarFeedbackCard'

describe('SidebarFeedbackCard', () => {
  const noop = () => {}

  it('renders default state with group number and copy label', () => {
    const html = renderToStaticMarkup(
      <SidebarFeedbackCard copied={false} onCopy={noop} />,
    )

    expect(html).toContain('问题反馈QQ群')
    expect(html).toContain(FEEDBACK_QQ_GROUP)
    expect(html).toContain('复制')
    expect(html).not.toContain('已复制')
    expect(html).not.toContain('sidebar-feedback-card copied')
  })

  it('renders copied state when copied is true', () => {
    const html = renderToStaticMarkup(
      <SidebarFeedbackCard copied onCopy={noop} />,
    )

    expect(html).toContain('问题反馈QQ群')
    expect(html).toContain(FEEDBACK_QQ_GROUP)
    expect(html).toContain('已复制')
    expect(html).toContain('sidebar-feedback-card copied')
  })
})
