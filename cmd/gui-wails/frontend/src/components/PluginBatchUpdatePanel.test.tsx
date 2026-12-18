import { renderToStaticMarkup } from 'react-dom/server'
import { describe, expect, it } from 'vitest'
import { main } from '../../wailsjs/go/models'
import {
  PluginBatchUpdatePanel,
  collectUpdatablePlugins,
  findHighPrivilegeRunningTargets,
  reconcileBatchUpdateSelection,
  summarizeBatchRun,
  type BatchUpdateRunState,
  type UpdatablePluginEntry,
} from './PluginBatchUpdatePanel'

function makePlugin(
  name: string,
  displayName: string,
  version: string,
  options: { running?: boolean; keyboardMouse?: boolean; overlay?: boolean } = {},
): main.PluginView {
  return main.PluginView.createFrom({
    name,
    displayName,
    version,
    enabled: true,
    running: Boolean(options.running),
    crashed: false,
    status: options.running ? 'running' : 'stopped',
    lastError: '',
    subscribe: [],
    permissions: {
      keyboardMouse: Boolean(options.keyboardMouse),
      overlay: Boolean(options.overlay),
    },
    configSchema: {},
    actions: [],
    statusFields: [],
    editableFiles: [],
    state: {},
    stats: {},
  })
}

function makeUpdate(
  name: string,
  displayName: string,
  currentVersion: string,
  latestVersion: string,
  options: {
    updateAvailable?: boolean
    compatible?: boolean
    requiresBaseUpdate?: boolean
    incompatReason?: string
    size?: number
    changelog?: string
    licenseRequired?: boolean
    purchaseUrl?: string
  } = {},
): main.PluginUpdateView {
  return main.PluginUpdateView.createFrom({
    name,
    displayName,
    currentVersion,
    latestVersion,
    updateAvailable: options.updateAvailable ?? true,
    compatible: options.compatible ?? true,
    requiresBaseUpdate: options.requiresBaseUpdate ?? false,
    minBaseVersion: '1.3.0',
    incompatReason: options.incompatReason ?? '',
    changelog: options.changelog ?? '',
    size: options.size ?? 1024,
    assetId: `plugin:${name}:${latestVersion}`,
    licenseRequired: options.licenseRequired ?? false,
    purchaseUrl: options.purchaseUrl ?? '',
  })
}

describe('PluginBatchUpdatePanel helpers', () => {
  it('collectUpdatablePlugins filters updateAvailable and preserves plugin order', () => {
    const plugins = [
      makePlugin('alpha', '插件 Alpha', '1.0.0'),
      makePlugin('beta', '插件 Beta', '1.2.0'),
      makePlugin('gamma', '插件 Gamma', '2.0.0'),
    ]
    const updates: Record<string, main.PluginUpdateView> = {
      gamma: makeUpdate('gamma', '插件 Gamma', '2.0.0', '2.1.0', { updateAvailable: true }),
      beta: makeUpdate('beta', '插件 Beta', '1.2.0', '1.2.0', { updateAvailable: false }),
      alpha: makeUpdate('alpha', '插件 Alpha', '1.0.0', '1.1.0', { updateAvailable: true }),
    }

    const list = collectUpdatablePlugins(plugins, updates)
    expect(list.map((item) => item.plugin.name)).toEqual(['alpha', 'gamma'])
  })

  it('reconcileBatchUpdateSelection auto-selects newly discovered items without overriding user deselection', () => {
    const first = reconcileBatchUpdateSelection([], [], ['alpha', 'beta'])
    expect(first.selected).toEqual(['alpha', 'beta'])
    expect(first.known).toEqual(['alpha', 'beta'])

    // 模拟用户取消勾选 alpha 后列表刷新
    const afterUserUncheck = reconcileBatchUpdateSelection(['beta'], first.known, ['alpha', 'beta'])
    expect(afterUserUncheck.selected).toEqual(['beta'])

    // 新出现可更新插件 gamma 时自动勾选 gamma，同时保留 alpha 取消勾选偏好
    const withNewPlugin = reconcileBatchUpdateSelection(
      afterUserUncheck.selected,
      afterUserUncheck.known,
      ['alpha', 'beta', 'gamma'],
    )
    expect(withNewPlugin.selected).toEqual(['beta', 'gamma'])

    // beta 更新完成后从列表移除
    const afterDone = reconcileBatchUpdateSelection(
      withNewPlugin.selected,
      withNewPlugin.known,
      ['alpha', 'gamma'],
    )
    expect(afterDone.selected).toEqual(['gamma'])

    // 清空列表
    const empty = reconcileBatchUpdateSelection(afterDone.selected, afterDone.known, [])
    expect(empty.selected).toEqual([])
    expect(empty.known).toEqual([])
  })

  it('findHighPrivilegeRunningTargets only matches running keyboardMouse/overlay plugins', () => {
    const plugins = [
      makePlugin('chain', '把你电脑锁起来', '1.1.0', { running: true, keyboardMouse: true }),
      makePlugin('leaf', '我爱捡叶子', '1.0.0', { running: true }),
      makePlugin('stopped-overlay', '已停覆盖层', '1.0.0', { running: false, overlay: true }),
    ]
    const hits = findHighPrivilegeRunningTargets(plugins, ['leaf', 'chain', 'stopped-overlay'])
    expect(hits.map((item) => item.name)).toEqual(['chain'])
  })

  it('summarizeBatchRun counts all statuses accurately', () => {
    const state: BatchUpdateRunState = {
      running: false,
      cancelRequested: true,
      total: 5,
      completedCount: 1,
      currentName: '',
      currentIndex: 5,
      order: ['a', 'b', 'c', 'd', 'e'],
      items: {
        a: { name: 'a', displayName: 'A', fromVersion: '1.0.0', toVersion: '1.1.0', status: 'done' },
        b: {
          name: 'b',
          displayName: 'B',
          fromVersion: '1.0.0',
          toVersion: '1.1.0',
          status: 'error',
          error: '网络超时',
        },
        c: {
          name: 'c',
          displayName: 'C',
          fromVersion: '1.0.0',
          toVersion: '1.1.0',
          status: 'cancelled',
        },
        d: {
          name: 'd',
          displayName: 'D',
          fromVersion: '1.0.0',
          toVersion: '1.1.0',
          status: 'updating',
        },
        e: {
          name: 'e',
          displayName: 'E',
          fromVersion: '1.0.0',
          toVersion: '1.1.0',
          status: 'pending',
        },
      },
    }
    expect(summarizeBatchRun(state)).toEqual({
      done: 1,
      error: 1,
      cancelled: 1,
      pending: 1,
      updating: 1,
    })
  })
})

describe('PluginBatchUpdatePanel rendering', () => {
  const noop = () => {}
  const formatBytes = (bytes: number) => (bytes > 0 ? `${bytes} B` : '')
  const formatProgressText = (p: { message: string; percent: number }) =>
    `${p.message} (${p.percent}%)`

  it('renders nothing when there are no updatable plugins and no batchRun', () => {
    const html = renderToStaticMarkup(
      <PluginBatchUpdatePanel
        updatable={[]}
        selectedNames={[]}
        batchRun={null}
        updateProgress={null}
        open
        anyBusy={false}
        baseStaged={false}
        formatBytes={formatBytes}
        formatProgressText={formatProgressText}
        onToggleOpen={noop}
        onToggleSelect={noop}
        onToggleSelectAll={noop}
        onUpdateSelected={noop}
        onRetryFailed={noop}
        onCancelRemaining={noop}
        onDismissBatchRun={noop}
        onUpgradeBase={noop}
      />,
    )
    expect(html).toBe('')
  })

  it('renders multi-select checkboxes, license badges, incompatible base prompt and selected summary', () => {
    const updatable: UpdatablePluginEntry[] = [
      {
        plugin: makePlugin('srelm-chain', '把你电脑锁起来', '1.1.13', {
          running: true,
          keyboardMouse: true,
        }),
        update: makeUpdate('srelm-chain', '把你电脑锁起来', '1.1.13', '1.1.14', {
          size: 2048,
        }),
      },
      {
        plugin: makePlugin('paid-plugin', '商业玩法', '1.0.0'),
        update: makeUpdate('paid-plugin', '商业玩法', '1.0.0', '1.1.0', {
          size: 1024,
          licenseRequired: true,
          purchaseUrl: 'https://example.com/buy',
        }),
      },
      {
        plugin: makePlugin('unsafe-url-plugin', '非法链接插件', '1.0.0'),
        update: makeUpdate('unsafe-url-plugin', '非法链接插件', '1.0.0', '1.0.1', {
          size: 512,
          licenseRequired: true,
          purchaseUrl: 'javascript:alert(1)',
        }),
      },
      {
        plugin: makePlugin('blocked-plugin', '新底座插件', '1.0.0'),
        update: makeUpdate('blocked-plugin', '新底座插件', '1.0.0', '2.0.0', {
          compatible: false,
          requiresBaseUpdate: true,
          incompatReason: '需先将底座升级至 v1.4.0',
          size: 4096,
        }),
      },
    ]

    const html = renderToStaticMarkup(
      <PluginBatchUpdatePanel
        updatable={updatable}
        selectedNames={['srelm-chain', 'paid-plugin']}
        batchRun={null}
        updateProgress={null}
        open
        anyBusy={false}
        baseStaged={false}
        formatBytes={formatBytes}
        formatProgressText={formatProgressText}
        onToggleOpen={noop}
        onToggleSelect={noop}
        onToggleSelectAll={noop}
        onUpdateSelected={noop}
        onRetryFailed={noop}
        onCancelRemaining={noop}
        onDismissBatchRun={noop}
        onUpgradeBase={noop}
      />,
    )

    expect(html).toContain('发现 4 个插件可用更新')
    expect(html).toContain('已选 2 / 3 个可热更新')
    expect(html).toContain('共 3072 B')
    expect(html).toContain('1 个需先升级底座')
    expect(html).toContain('一键更新所选 (2)')
    expect(html).toContain('全选')
    expect(html).toContain('需激活')
    expect(html).toContain('https://example.com/buy')
    expect(html).not.toContain('javascript:alert(1)')
    expect(html).toContain('需先将底座升级至 v1.4.0')
    expect(html).toContain('先升级底座')
  })

  it('renders live batch progress and per-item status while running', () => {
    const updatable: UpdatablePluginEntry[] = [
      {
        plugin: makePlugin('plugin-b', '插件 B', '1.0.0'),
        update: makeUpdate('plugin-b', '插件 B', '1.0.0', '1.1.0', { size: 1000 }),
      },
      {
        plugin: makePlugin('plugin-c', '插件 C', '1.0.0'),
        update: makeUpdate('plugin-c', '插件 C', '1.0.0', '1.1.0', { size: 1000 }),
      },
    ]
    const batchRun: BatchUpdateRunState = {
      running: true,
      cancelRequested: false,
      total: 3,
      completedCount: 1,
      currentName: 'plugin-b',
      currentIndex: 2,
      order: ['plugin-a', 'plugin-b', 'plugin-c'],
      items: {
        'plugin-a': {
          name: 'plugin-a',
          displayName: '插件 A',
          fromVersion: '1.0.0',
          toVersion: '1.0.1',
          status: 'done',
        },
        'plugin-b': {
          name: 'plugin-b',
          displayName: '插件 B',
          fromVersion: '1.0.0',
          toVersion: '1.1.0',
          status: 'updating',
        },
        'plugin-c': {
          name: 'plugin-c',
          displayName: '插件 C',
          fromVersion: '1.0.0',
          toVersion: '1.1.0',
          status: 'pending',
        },
      },
    }

    const html = renderToStaticMarkup(
      <PluginBatchUpdatePanel
        updatable={updatable}
        selectedNames={['plugin-b', 'plugin-c']}
        batchRun={batchRun}
        updateProgress={{
          target: 'plugin-b',
          stage: 'downloading',
          source: 'primary',
          message: '正在下载插件更新包',
          downloaded: 500,
          total: 1000,
          percent: 50,
        }}
        open
        anyBusy
        baseStaged={false}
        formatBytes={formatBytes}
        formatProgressText={formatProgressText}
        onToggleOpen={noop}
        onToggleSelect={noop}
        onToggleSelectAll={noop}
        onUpdateSelected={noop}
        onRetryFailed={noop}
        onCancelRemaining={noop}
        onDismissBatchRun={noop}
        onUpgradeBase={noop}
      />,
    )

    expect(html).toContain('正在批量热更新插件 (2/3)')
    expect(html).toContain('停止剩余')
    expect(html).toContain('正在下载插件更新包 (50%)')
    expect(html).toContain('插件 A')
    expect(html).toContain('已更新')
    expect(html).toContain('更新中…')
    expect(html).toContain('排队中')
  })

  it('renders failure summary, retry button and dismiss action when finished with errors', () => {
    const updatable: UpdatablePluginEntry[] = [
      {
        plugin: makePlugin('plugin-b', '插件 B', '1.0.0'),
        update: makeUpdate('plugin-b', '插件 B', '1.0.0', '1.1.0', { size: 1000 }),
      },
    ]
    const batchRun: BatchUpdateRunState = {
      running: false,
      cancelRequested: false,
      total: 2,
      completedCount: 1,
      currentName: '',
      currentIndex: 2,
      order: ['plugin-a', 'plugin-b'],
      items: {
        'plugin-a': {
          name: 'plugin-a',
          displayName: '插件 A',
          fromVersion: '1.0.0',
          toVersion: '1.0.1',
          status: 'done',
        },
        'plugin-b': {
          name: 'plugin-b',
          displayName: '插件 B',
          fromVersion: '1.0.0',
          toVersion: '1.1.0',
          status: 'error',
          error: '下载插件 plugin-b 更新包失败：连接超时',
        },
      },
    }

    const html = renderToStaticMarkup(
      <PluginBatchUpdatePanel
        updatable={updatable}
        selectedNames={['plugin-b']}
        batchRun={batchRun}
        updateProgress={null}
        open
        anyBusy={false}
        baseStaged={false}
        formatBytes={formatBytes}
        formatProgressText={formatProgressText}
        onToggleOpen={noop}
        onToggleSelect={noop}
        onToggleSelectAll={noop}
        onUpdateSelected={noop}
        onRetryFailed={noop}
        onCancelRemaining={noop}
        onDismissBatchRun={noop}
        onUpgradeBase={noop}
      />,
    )

    expect(html).toContain('批量热更新已结束：成功 1 个，失败 1 个')
    expect(html).toContain('下载插件 plugin-b 更新包失败：连接超时')
    expect(html).toContain('重试失败项 (1)')
    expect(html).toContain('关闭记录')
  })
})
