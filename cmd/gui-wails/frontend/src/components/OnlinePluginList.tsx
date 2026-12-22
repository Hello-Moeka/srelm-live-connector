import { ChevronDown, ChevronUp, Download, ExternalLink } from 'lucide-react'
import { main } from '../../wailsjs/go/models'
import { openExternalUrl, sanitizeBrowserSourceUrl } from '../uiUtils'

export function LicenseRequiredBadge() {
  return <span className="license-required-badge">需激活</span>
}

export function LicensePurchaseLink({
  purchaseUrl,
  compact = true,
}: {
  purchaseUrl?: string
  compact?: boolean
}) {
  const safeUrl = sanitizeBrowserSourceUrl(purchaseUrl || '')
  if (!safeUrl) return null
  return (
    <a
      className={`button secondary ${compact ? 'small-btn' : ''}`.trim()}
      href={safeUrl}
      rel="noopener noreferrer"
      target="_blank"
      onClick={(event) => {
        event.preventDefault()
        openExternalUrl(safeUrl)
      }}
    >
      <ExternalLink size={14} />
      购买/说明
    </a>
  )
}

export interface InstallablePluginsSectionProps {
  installable: main.InstallablePluginView[]
  open: boolean
  onToggleOpen: () => void
  anyBusy: boolean
  isBusyKey: (key: string) => boolean
  baseStaged: boolean
  formatBytes: (bytes: number) => string
  onInstallOnline: (name: string, displayName: string) => void
  onUpgradeBase: () => void
}

export function InstallablePluginsSection({
  installable,
  open,
  onToggleOpen,
  anyBusy,
  isBusyKey,
  baseStaged,
  formatBytes,
  onInstallOnline,
  onUpgradeBase,
}: InstallablePluginsSectionProps) {
  if (installable.length === 0) return null

  return (
    <section className="work-panel installable-panel">
      <button
        className="installable-header"
        onClick={onToggleOpen}
        type="button"
      >
        <div className="toolbar-title">
          <h3>可在线安装的官方插件</h3>
          <span>{installable.length} 个未安装（点一下就能装好，不用找压缩包）</span>
        </div>
        {open ? <ChevronUp size={16} /> : <ChevronDown size={16} />}
      </button>
      {open && (
        <div className="installable-list">
          {installable.map((item) => (
            <div className="installable-card" key={item.name}>
              <div className="installable-info">
                <div className="installable-title">
                  <strong>{item.displayName || item.name}</strong>
                  <span className="mono-badge">v{item.version}</span>
                  {item.stability === 'beta' && <span className="beta-badge">测试版</span>}
                  {item.size > 0 && <span className="update-size-pill">{formatBytes(item.size)}</span>}
                  {item.licenseRequired && <LicenseRequiredBadge />}
                </div>
                {item.changelog && <p>{item.changelog}</p>}
                {!item.compatible && item.incompatReason && (
                  <p className="error-text">{item.incompatReason}</p>
                )}
              </div>
              <div className="action-row">
                {item.licenseRequired && <LicensePurchaseLink purchaseUrl={item.purchaseUrl} />}
                {item.compatible ? (
                  <button
                    className="button primary small-btn"
                    disabled={anyBusy}
                    onClick={() => onInstallOnline(item.name, item.displayName)}
                    type="button"
                  >
                    <Download size={14} />
                    {isBusyKey(`online-install:${item.name}`) ? '安装中…' : '在线安装'}
                  </button>
                ) : item.requiresBaseUpdate ? (
                  <button
                    className="button primary small-btn"
                    disabled={anyBusy}
                    onClick={onUpgradeBase}
                    title={item.incompatReason}
                    type="button"
                  >
                    <Download size={14} />
                    {baseStaged ? '重启升级底座' : '先升级底座'}
                  </button>
                ) : (
                  <button
                    className="button primary small-btn"
                    disabled
                    title={item.incompatReason}
                    type="button"
                  >
                    <Download size={14} />
                    暂不兼容
                  </button>
                )}
              </div>
            </div>
          ))}
        </div>
      )}
    </section>
  )
}
