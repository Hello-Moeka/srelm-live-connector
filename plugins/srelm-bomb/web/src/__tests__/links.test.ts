import { describe, expect, it } from 'vitest'
import { buildCloudObsUrl, buildInviteUrl, publicWebBaseFromServerUrl } from '../api/client'

describe('cloud links', () => {
  it('converts ws/wss urls to http/https web bases', () => {
    expect(publicWebBaseFromServerUrl('wss://bomb.app.srelm.cn/ws')).toBe('https://bomb.app.srelm.cn')
    expect(publicWebBaseFromServerUrl('ws://127.0.0.1:18082/ws')).toBe('http://127.0.0.1:18082')
  })

  it('builds uppercase invite and overlay URLs', () => {
    expect(buildInviteUrl('https://bomb.app.srelm.cn/', 'ab12cd')).toBe(
      'https://bomb.app.srelm.cn/?room=AB12CD',
    )
    expect(buildCloudObsUrl('https://bomb.app.srelm.cn', 'ab12cd', 'portrait')).toBe(
      'https://bomb.app.srelm.cn/overlay?room=AB12CD&layout=portrait',
    )
    expect(buildCloudObsUrl('https://bomb.app.srelm.cn', 'ab12cd', 'compact', 'minimal')).toBe(
      'https://bomb.app.srelm.cn/overlay?room=AB12CD&layout=compact&style=minimal',
    )
    expect(buildInviteUrl('https://bomb.app.srelm.cn', '')).toBe('')
  })
})
