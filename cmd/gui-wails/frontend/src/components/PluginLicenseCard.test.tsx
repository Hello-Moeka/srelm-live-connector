import { renderToStaticMarkup } from 'react-dom/server'
import { describe, expect, it } from 'vitest'
import { main, plugin } from '../../wailsjs/go/models'
import { InstallablePluginsSection } from './OnlinePluginList'
import {
  PluginLicenseCard,
  canUnbindLicense,
  getCooldownHint,
  getLicenseStateMeta,
  shouldShowActivationForm,
} from './PluginLicenseCard'

describe('PluginLicenseCard', () => {
  it('renders nothing when license config is absent or not required', () => {
    const absentHtml = renderToStaticMarkup(
      <PluginLicenseCard pluginName="example-open-plugin" />,
    )
    expect(absentHtml).toBe('')

    const optionalHtml = renderToStaticMarkup(
      <PluginLicenseCard
        pluginName="example-open-plugin"
        license={plugin.LicenseConfig.createFrom({ required: false })}
      />,
    )
    expect(optionalHtml).toBe('')
  })

  it('renders activation form and external links when unlicensed', () => {
    const html = renderToStaticMarkup(
      <PluginLicenseCard
        pluginName="example-paid-plugin"
        license={plugin.LicenseConfig.createFrom({
          required: true,
          purchaseUrl: 'https://example.com/buy',
          consoleUrl: 'https://example.com/console',
        })}
        licenseState={main.PluginLicenseStatus.createFrom({
          state: 'unlicensed',
          message: '请先输入激活码完成设备绑定',
        })}
      />,
    )

    expect(html).toContain('未激活')
    expect(html).toContain('请输入激活码')
    expect(html).toContain('激活')
    expect(html).toContain('刷新状态')
    expect(html).toContain('获取激活码')
    expect(html).toContain('https://example.com/buy')
    expect(html).toContain('用户控制台')
    expect(html).toContain('https://example.com/console')
    expect(html).toContain('请先输入激活码完成设备绑定')
    expect(html).not.toContain('解绑换机')
  })

  it('omits unsafe external URLs', () => {
    const html = renderToStaticMarkup(
      <PluginLicenseCard
        pluginName="example-paid-plugin"
        license={plugin.LicenseConfig.createFrom({
          required: true,
          purchaseUrl: 'javascript:alert(1)',
          consoleUrl: 'file:///C:/Windows/win.ini',
        })}
        licenseState={main.PluginLicenseStatus.createFrom({ state: 'unlicensed' })}
      />,
    )

    expect(html).not.toContain('获取激活码')
    expect(html).not.toContain('用户控制台')
  })

  it('renders masked key, cooldown hint and unbind action when active', () => {
    const html = renderToStaticMarkup(
      <PluginLicenseCard
        pluginName="example-paid-plugin"
        license={plugin.LicenseConfig.createFrom({
          required: true,
          purchaseUrl: 'https://example.com/buy',
        })}
        licenseState={main.PluginLicenseStatus.createFrom({
          state: 'active',
          maskedKey: 'KEY1-****-****-9999',
          activatedAt: '2026-12-01T10:00:00Z',
          unbindAvailableAt: '2099-01-01T00:00:00Z',
          message: '授权校验通过',
        })}
      />,
    )

    expect(html).toContain('已激活')
    expect(html).toContain('KEY1-****-****-9999')
    expect(html).toContain('解绑冷却中')
    expect(html).toContain('授权校验通过')
    expect(html).toContain('解绑换机')
    expect(html).toContain('刷新状态')
    expect(html).not.toContain('请输入激活码')

    const confirmHtml = renderToStaticMarkup(
      <PluginLicenseCard
        pluginName="example-paid-plugin"
        license={plugin.LicenseConfig.createFrom({ required: true })}
        licenseState={main.PluginLicenseStatus.createFrom({
          state: 'active',
          maskedKey: 'KEY1-****-****-9999',
        })}
        defaultConfirmUnbind
      />,
    )
    expect(confirmHtml).toContain('确认解绑当前设备')
    expect(confirmHtml).toContain('确认解绑')
    expect(confirmHtml).toContain('取消')
  })

  it('renders masked key and unbind action when offline_locked', () => {
    const html = renderToStaticMarkup(
      <PluginLicenseCard
        pluginName="example-paid-plugin"
        license={plugin.LicenseConfig.createFrom({ required: true })}
        licenseState={main.PluginLicenseStatus.createFrom({
          state: 'offline_locked',
          maskedKey: 'KEY2-****-****-8888',
          activatedAt: '2026-12-01T10:00:00Z',
          unbindAvailableAt: '2026-12-05T10:00:00Z',
          message: '离线超限，请联网刷新',
        })}
      />,
    )

    expect(html).toContain('离线锁定')
    expect(html).toContain('KEY2-****-****-8888')
    expect(html).toContain('解绑换机')
    expect(html).toContain('离线超限，请联网刷新')
  })

  it('renders revoked badge and reactivation form when revoked, and handles unknown state', () => {
    const revokedHtml = renderToStaticMarkup(
      <PluginLicenseCard
        pluginName="example-paid-plugin"
        license={plugin.LicenseConfig.createFrom({ required: true })}
        licenseState={main.PluginLicenseStatus.createFrom({
          state: 'revoked',
          maskedKey: 'KEY3-****-****-7777',
          message: '授权已被管理员撤销',
        })}
      />,
    )
    expect(revokedHtml).toContain('已吊销')
    expect(revokedHtml).toContain('KEY3-****-****-7777')
    expect(revokedHtml).toContain('请输入激活码')

    const unknownHtml = renderToStaticMarkup(
      <PluginLicenseCard
        pluginName="example-paid-plugin"
        license={plugin.LicenseConfig.createFrom({ required: true })}
        licenseState={main.PluginLicenseStatus.createFrom({ state: 'custom_pending' })}
      />,
    )
    expect(unknownHtml).toContain('未知状态 (custom_pending)')
    expect(getLicenseStateMeta('custom_pending').tone).toBe('muted')
    expect(shouldShowActivationForm('unlicensed')).toBe(true)
    expect(shouldShowActivationForm('active')).toBe(false)
    expect(canUnbindLicense('active')).toBe(true)
    expect(canUnbindLicense('offline_locked')).toBe(true)
    expect(canUnbindLicense('unlicensed')).toBe(false)
    expect(getCooldownHint('2099-01-01T00:00:00Z', Date.parse('2026-12-17T00:00:00Z'))?.inCooldown).toBe(true)
    expect(getCooldownHint('2026-01-01T00:00:00Z', Date.parse('2026-12-17T00:00:00Z'))?.inCooldown).toBe(false)
  })
})

describe('InstallablePluginsSection licenseRequired UI', () => {
  it('renders 需激活 badge and 购买/说明 link for licenseRequired plugins while keeping open plugins unchanged', () => {
    const paidPlugin = main.InstallablePluginView.createFrom({
      name: 'example-paid-plugin',
      displayName: '示例付费插件',
      version: '1.0.0',
      compatible: true,
      requiresBaseUpdate: false,
      minBaseVersion: '1.3.0',
      incompatReason: '',
      changelog: '首版发布',
      size: 1024,
      assetId: 'asset-paid',
      licenseRequired: true,
      purchaseUrl: 'https://example.com/shop',
    })
    const openPlugin = main.InstallablePluginView.createFrom({
      name: 'example-open-plugin',
      displayName: '示例开源插件',
      version: '1.0.0',
      compatible: true,
      requiresBaseUpdate: false,
      minBaseVersion: '',
      incompatReason: '',
      changelog: '开源版本',
      size: 512,
      assetId: 'asset-open',
      licenseRequired: false,
      purchaseUrl: '',
    })

    const paidHtml = renderToStaticMarkup(
      <InstallablePluginsSection
        installable={[paidPlugin]}
        open
        onToggleOpen={() => {}}
        anyBusy={false}
        isBusyKey={() => false}
        baseStaged={false}
        formatBytes={(b) => `${b} B`}
        onInstallOnline={() => {}}
        onUpgradeBase={() => {}}
      />,
    )
    expect(paidHtml).toContain('需激活')
    expect(paidHtml).toContain('购买/说明')
    expect(paidHtml).toContain('https://example.com/shop')
    expect(paidHtml).toContain('在线安装')

    const openHtml = renderToStaticMarkup(
      <InstallablePluginsSection
        installable={[openPlugin]}
        open
        onToggleOpen={() => {}}
        anyBusy={false}
        isBusyKey={() => false}
        baseStaged={false}
        formatBytes={(b) => `${b} B`}
        onInstallOnline={() => {}}
        onUpgradeBase={() => {}}
      />,
    )
    expect(openHtml).not.toContain('需激活')
    expect(openHtml).not.toContain('购买/说明')
    expect(openHtml).toContain('在线安装')
  })
})
