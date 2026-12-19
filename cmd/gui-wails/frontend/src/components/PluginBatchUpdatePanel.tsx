import { useEffect, useRef, useState } from 'react'
import {
  AlertCircle,
  ArrowUpCircle,
  CheckCircle2,
  ChevronDown,
  ChevronUp,
  Download,
  RotateCw,
  Square,
  X,
} from 'lucide-react'
import type { main } from '../../wailsjs/go/models'
import { LicensePurchaseLink, LicenseRequiredBadge } from './OnlinePluginList'

export interface UpdatablePluginEntry {
  plugin: main.PluginView
  update: main.PluginUpdateView
}

export type BatchPluginItemStatus = 'pending' | 'updating' | 'done' | 'error' | 'cancelled'

export interface BatchPluginItemState {
  name: string
  displayName: string
  fromVersion: string
  toVersion: string
  status: BatchPluginItemStatus
  error?: string
}

export interface BatchUpdateRunState {
  running: boolean
  cancelRequested: boolean
  total: number
  completedCount: number
  currentName: string
  currentIndex: number
  items: Record<string, BatchPluginItemState>
  order: string[]
}

export interface BatchUpdateProgressView {
  target: string
  stage: string
  source: string
  message: string
  downloaded: number
  total: number
  percent: number
}

export function collectUpdatablePlugins(
  plugins: main.PluginView[],
  pluginUpdates: Record<string, main.PluginUpdateView>,
): UpdatablePluginEntry[] {
  const result: UpdatablePluginEntry[] = []
  for (const item of plugins) {
    const update = pluginUpdates[item.name]
    if (update?.updateAvailable) {
      result.push({ plugin: item, update })
    }
  }
  return result
}

export function reconcileBatchUpdateSelection(
  prevSelected: string[],
  prevKnown: string[],
  compatibleNames: string[],
): { selected: string[]; known: string[] } {
  const uniqueCompatible: string[] = []
  const compatibleSet = new Set<string>()
  for (const name of compatibleNames) {
    if (!name || compatibleSet.has(name)) continue
    compatibleSet.add(name)
    uniqueCompatible.push(name)
  }

  const prevSelectedSet = new Set(prevSelected)
  const prevKnownSet = new Set(prevKnown)

  const nextSelected: string[] = []
  for (const name of uniqueCompatible) {
    if (prevSelectedSet.has(name) || !prevKnownSet.has(name)) {
      nextSelected.push(name)
    }
  }

  return {
    selected: nextSelected,
    known: uniqueCompatible,
  }
}

export function findHighPrivilegeRunningTargets(
  plugins: main.PluginView[],
  targetNames: string[],
): main.PluginView[] {
  const pluginByName = new Map<string, main.PluginView>()
  for (const item of plugins) {
    pluginByName.set(item.name, item)
  }
  const seen = new Set<string>()
  const hits: main.PluginView[] = []
  for (const name of targetNames) {
    if (seen.has(name)) continue
    seen.add(name)
    const item = pluginByName.get(name)
    if (
      item?.running &&
      Boolean(item.permissions?.keyboardMouse || item.permissions?.overlay)
    ) {
      hits.push(item)
    }
  }
  return hits
}

export function summarizeBatchRun(state: BatchUpdateRunState): {
  done: number
  error: number
  cancelled: number
  pending: number
  updating: number
} {
  let done = 0
  let error = 0
  let cancelled = 0
  let pending = 0
  let updating = 0
  for (const name of state.order) {
    const item = state.items[name]
    if (!item) continue
    switch (item.status) {
      case 'done':
        done += 1
        break
      case 'error':
        error += 1
        break
      case 'cancelled':
        cancelled += 1
        break
      case 'updating':
        updating += 1
        break
      case 'pending':
        pending += 1
        break
    }
  }
  return { done, error, cancelled, pending, updating }
}

export interface PluginBatchUpdatePanelProps {
  updatable: UpdatablePluginEntry[]
  selectedNames: string[]
  batchRun: BatchUpdateRunState | null
  updateProgress: BatchUpdateProgressView | null
  open: boolean
  anyBusy: boolean
  baseStaged: boolean
  formatBytes: (bytes: number) => string
  formatProgressText: (progress: BatchUpdateProgressView) => string
  onToggleOpen: () => void
  onToggleSelect: (name: string, checked: boolean) => void
  onToggleSelectAll: (checked: boolean) => void
  onUpdateSelected: () => void
  onRetryFailed: () => void
  onCancelRemaining: () => void
  onDismissBatchRun: () => void
  onUpgradeBase: () => void
}

const batchStatusLabel: Record<BatchPluginItemStatus, string> = {
  pending: '排队中',
  updating: '更新中…',
  done: '已更新',
  error: '更新失败',
  cancelled: '已取消',
}

export function PluginBatchUpdatePanel({
  updatable,
  selectedNames,
  batchRun,
  updateProgress,
  open,
  anyBusy,
  baseStaged,
  formatBytes,
  formatProgressText,
  onToggleOpen,
  onToggleSelect,
  onToggleSelectAll,
  onUpdateSelected,
  onRetryFailed,
  onCancelRemaining,
  onDismissBatchRun,
  onUpgradeBase,
}: PluginBatchUpdatePanelProps) {
  const [expandedChangelogs, setExpandedChangelogs] = useState<Record<string, boolean>>({})
  const selectAllRef = useRef<HTMLInputElement>(null)

  const selectedSet = new Set(selectedNames)
  const updatableByName = new Map<string, UpdatablePluginEntry>()
  for (const entry of updatable) {
    updatableByName.set(entry.plugin.name, entry)
  }

  const compatibleEntries = updatable.filter((entry) => entry.update.compatible)
  const compatibleCount = compatibleEntries.length
  const selectedCompatibleEntries = compatibleEntries.filter((entry) =>
    selectedSet.has(entry.plugin.name),
  )
  const selectedCompatibleCount = selectedCompatibleEntries.length
  const selectedTotalBytes = selectedCompatibleEntries.reduce(
    (sum, entry) => sum + (entry.update.size > 0 ? entry.update.size : 0),
    0,
  )
  const blockedBaseCount = updatable.filter(
    (entry) => !entry.update.compatible && entry.update.requiresBaseUpdate,
  ).length

  const allSelected = compatibleCount > 0 && selectedCompatibleCount === compatibleCount
  const someSelected = selectedCompatibleCount > 0 && selectedCompatibleCount < compatibleCount

  useEffect(() => {
    if (selectAllRef.current) {
      selectAllRef.current.indeterminate = someSelected
    }
  }, [someSelected])

  if (updatable.length === 0 && !batchRun) {
    return null
  }

  const summary = batchRun ? summarizeBatchRun(batchRun) : null
  const retryableFailedNames =
    batchRun && !batchRun.running
      ? batchRun.order.filter((name) => {
          const item = batchRun.items[name]
          const entry = updatableByName.get(name)
          return item?.status === 'error' && Boolean(entry?.update.compatible)
        })
      : []

  const rowNames: string[] = updatable.map((entry) => entry.plugin.name)
  const rowNameSet = new Set(rowNames)
  if (batchRun) {
    for (const name of batchRun.order) {
      if (!rowNameSet.has(name)) {
        rowNameSet.add(name)
        rowNames.push(name)
      }
    }
  }

  const activeProgress =
    batchRun?.running && updateProgress && updateProgress.target === batchRun.currentName
      ? updateProgress
      : null
  const currentRunItem = batchRun?.currentName ? batchRun.items[batchRun.currentName] : undefined
  const currentEntry = batchRun?.currentName ? updatableByName.get(batchRun.currentName) : undefined
  const currentDisplayName =
    currentRunItem?.displayName ||
    currentEntry?.update.displayName ||
    currentEntry?.plugin.displayName ||
    batchRun?.currentName ||
    ''

  let headerTitle = '批量更新结果汇总'
  if (batchRun?.running) {
    headerTitle = `正在批量热更新插件 (${batchRun.currentIndex}/${batchRun.total})`
  } else if (updatable.length > 0) {
    headerTitle = `发现 ${updatable.length} 个插件可用更新`
  }

  const subtitleParts: string[] = []
  if (batchRun?.running && summary) {
    subtitleParts.push(`已完成 ${summary.done} / ${batchRun.total}`)
    if (summary.error > 0) subtitleParts.push(`失败 ${summary.error} 个`)
  } else if (updatable.length > 0) {
    subtitleParts.push(`已选 ${selectedCompatibleCount} / ${compatibleCount} 个可热更新`)
    const formattedTotal = formatBytes(selectedTotalBytes)
    if (formattedTotal) {
      subtitleParts.push(`共 ${formattedTotal}`)
    }
    if (blockedBaseCount > 0) {
      subtitleParts.push(`${blockedBaseCount} 个需先升级底座`)
    }
  } else if (summary) {
    subtitleParts.push(`成功 ${summary.done} 个`)
    if (summary.error > 0) subtitleParts.push(`失败 ${summary.error} 个`)
    if (summary.cancelled > 0) subtitleParts.push(`已取消 ${summary.cancelled} 个`)
  }

  const toggleChangelog = (name: string) => {
    setExpandedChangelogs((prev) => ({ ...prev, [name]: !prev[name] }))
  }

  return (
    <section className="work-panel batch-update-panel" aria-label="插件多选批量热更新">
      <div className="batch-update-header">
        <div className="batch-update-heading">
          <div className="batch-update-icon">
            {batchRun?.running ? (
              <RotateCw className="spin" size={18} />
            ) : (
              <ArrowUpCircle size={18} />
            )}
          </div>
          <div className="toolbar-title">
            <h3>{headerTitle}</h3>
            <span>{subtitleParts.join(' · ')}</span>
          </div>
        </div>

        <div className="batch-update-controls">
          {!batchRun?.running && compatibleCount > 0 && (
            <>
              <label className="batch-select-all">
                <input
                  ref={selectAllRef}
                  aria-checked={allSelected ? 'true' : someSelected ? 'mixed' : 'false'}
                  checked={allSelected}
                  disabled={anyBusy}
                  onChange={(event) => onToggleSelectAll(event.target.checked)}
                  type="checkbox"
                />
                <span>全选</span>
              </label>
              <button
                className="button primary small-btn"
                disabled={selectedCompatibleCount === 0 || anyBusy}
                onClick={onUpdateSelected}
                type="button"
              >
                <Download size={14} />
                {`一键更新所选 (${selectedCompatibleCount})`}
              </button>
            </>
          )}

          {batchRun?.running && summary && (
            <button
              className="button secondary small-btn"
              disabled={batchRun.cancelRequested || summary.pending === 0}
              onClick={onCancelRemaining}
              type="button"
            >
              <Square size={13} />
              {batchRun.cancelRequested ? '等待当前完成…' : '停止剩余'}
            </button>
          )}

          {batchRun && !batchRun.running && (
            <>
              {retryableFailedNames.length > 0 && (
                <button
                  className="button primary small-btn"
                  disabled={anyBusy}
                  onClick={onRetryFailed}
                  type="button"
                >
                  <RotateCw size={14} />
                  {`重试失败项 (${retryableFailedNames.length})`}
                </button>
              )}
              <button
                className="button subtle small-btn"
                disabled={anyBusy}
                onClick={onDismissBatchRun}
                type="button"
              >
                <X size={14} />
                关闭记录
              </button>
            </>
          )}

          <button
            aria-expanded={open}
            aria-label={open ? '收起可更新插件列表' : '展开可更新插件列表'}
            className="button subtle small-btn"
            onClick={onToggleOpen}
            type="button"
          >
            {open ? <ChevronUp size={16} /> : <ChevronDown size={16} />}
          </button>
        </div>
      </div>

      {batchRun?.running && (
        <div className="batch-update-progress">
          <div className="update-progress-bar">
            <div
              className="update-progress-fill"
              style={{
                width: `${Math.min(100, Math.max(6, activeProgress?.percent ?? 12))}%`,
              }}
            />
          </div>
          <span className="update-progress-text">
            {`[${batchRun.currentIndex}/${batchRun.total}] ${currentDisplayName}`}
            {activeProgress ? ` · ${formatProgressText(activeProgress)}` : ' · 正在执行热更新…'}
          </span>
        </div>
      )}

      {batchRun && !batchRun.running && summary && (summary.error > 0 || summary.cancelled > 0) && (
        <div className={`batch-update-summary ${summary.error > 0 ? 'error' : 'warn'}`}>
          {summary.error > 0 ? <AlertCircle size={15} /> : <CheckCircle2 size={15} />}
          <span>
            {`批量热更新已结束：成功 ${summary.done} 个`}
            {summary.error > 0 ? `，失败 ${summary.error} 个` : ''}
            {summary.cancelled > 0 ? `，已取消 ${summary.cancelled} 个` : ''}
            。
          </span>
        </div>
      )}

      {open && (
        <div className="batch-update-list">
          {rowNames.map((name) => {
            const entry = updatableByName.get(name)
            const runItem = batchRun?.items[name]
            const displayName =
              entry?.update.displayName ||
              entry?.plugin.displayName ||
              runItem?.displayName ||
              name
            const fromVersion = entry?.plugin.version || runItem?.fromVersion || ''
            const toVersion = entry?.update.latestVersion || runItem?.toVersion || ''
            const compatible = entry ? entry.update.compatible : true
            const isChecked = compatible && selectedSet.has(name)
            const checkDisabled = !compatible || Boolean(batchRun?.running) || anyBusy
            const changelog = entry?.update.changelog || ''
            const changelogOpen = Boolean(expandedChangelogs[name])
            const rowClasses = [
              'batch-update-row',
              isChecked ? 'is-selected' : '',
              entry && !compatible ? 'is-incompatible' : '',
              runItem?.status === 'done' ? 'is-done' : '',
              runItem?.status === 'error' ? 'is-error' : '',
            ]
              .filter(Boolean)
              .join(' ')

            return (
              <div className={rowClasses} key={name}>
                <label className="batch-row-check">
                  <input
                    aria-label={`选择更新 ${displayName}`}
                    checked={isChecked}
                    disabled={checkDisabled}
                    onChange={(event) => onToggleSelect(name, event.target.checked)}
                    type="checkbox"
                  />
                </label>

                <div className="batch-row-main">
                  <div className="batch-row-title">
                    <strong>{displayName}</strong>
                    {fromVersion && toVersion && (
                      <span className="startup-update-ver">
                        v{fromVersion} → v{toVersion}
                      </span>
                    )}
                    {entry?.update.latestStability === 'beta' && (
                      <span className="beta-badge">测试版</span>
                    )}
                    {entry?.update.rollbackRequired && (
                      <span className="yanked-badge">需回退至稳定版</span>
                    )}
                    {entry && entry.update.size > 0 && (
                      <span className="update-size-pill">{formatBytes(entry.update.size)}</span>
                    )}
                    {entry?.plugin.running && <span className="mini-tag">运行中</span>}
                    {entry?.update.licenseRequired && <LicenseRequiredBadge />}
                    {runItem ? (
                      <span className={`batch-status-pill ${runItem.status}`}>
                        {batchStatusLabel[runItem.status]}
                      </span>
                    ) : entry ? (
                      <span className={`plugin-update-pill ${entry.update.rollbackRequired ? 'rollback' : compatible ? '' : 'blocked'}`}>
                        {entry.update.rollbackRequired
                          ? '强制回退'
                          : compatible
                            ? '可热更新'
                            : entry.update.requiresBaseUpdate
                              ? '需升级底座'
                              : '暂不兼容'}
                      </span>
                    ) : null}
                  </div>

                  {runItem?.status === 'error' && runItem.error && (
                    <p className="error-text" title={runItem.error}>
                      {runItem.error}
                    </p>
                  )}

                  {entry && !compatible && entry.update.incompatReason && (
                    <p className="startup-update-note warn">{entry.update.incompatReason}</p>
                  )}

                  {changelog && (
                    <div className="batch-row-changelog">
                      <button
                        className="button subtle small-btn"
                        onClick={() => toggleChangelog(name)}
                        type="button"
                      >
                        {changelogOpen ? '收起说明' : '更新说明'}
                      </button>
                      {changelogOpen && <pre className="update-changelog">{changelog}</pre>}
                    </div>
                  )}
                </div>

                <div className="batch-row-actions">
                  {entry?.update.licenseRequired && (
                    <LicensePurchaseLink purchaseUrl={entry.update.purchaseUrl} />
                  )}
                  {entry && !compatible && entry.update.requiresBaseUpdate && (
                    <button
                      className="button primary small-btn"
                      disabled={anyBusy}
                      onClick={onUpgradeBase}
                      title={entry.update.incompatReason}
                      type="button"
                    >
                      <Download size={14} />
                      {baseStaged ? '重启升级底座' : '先升级底座'}
                    </button>
                  )}
                </div>
              </div>
            )
          })}
        </div>
      )}
    </section>
  )
}
