export function shouldFollowLogs(
  element: Pick<HTMLElement, 'scrollHeight' | 'scrollTop' | 'clientHeight'>,
) {
  return element.scrollHeight - element.scrollTop - element.clientHeight < 48
}

export function formatError(error: unknown): string {
  if (error instanceof Error) return error.message
  if (typeof error === 'string') return error
  if (error && typeof error === 'object' && 'message' in error) {
    return String((error as { message: unknown }).message)
  }
  return String(error)
}

export function sanitizeBrowserSourceUrl(raw: string): string {
  const trimmed = String(raw || '').trim()
  if (!trimmed) return ''
  try {
    const parsed = new URL(trimmed)
    if (parsed.protocol !== 'http:' && parsed.protocol !== 'https:') {
      return ''
    }
    return trimmed
  } catch {
    return ''
  }
}

export function openExternalUrl(raw: string): boolean {
  const safe = sanitizeBrowserSourceUrl(raw)
  if (!safe) return false
  const runtimeObj =
    typeof window !== 'undefined'
      ? (window as unknown as { runtime?: { BrowserOpenURL?: (target: string) => void } }).runtime
      : undefined
  if (runtimeObj?.BrowserOpenURL) {
    runtimeObj.BrowserOpenURL(safe)
    return true
  }
  if (typeof window !== 'undefined' && typeof window.open === 'function') {
    window.open(safe, '_blank', 'noopener,noreferrer')
    return true
  }
  return false
}

export async function copyTextToClipboard(
  text: string,
  wailsCopy?: (value: string) => Promise<boolean>,
): Promise<boolean> {
  const hasWailsClipboard =
    typeof window !== 'undefined' &&
    Boolean(
      (window as unknown as { runtime?: { ClipboardSetText?: unknown } }).runtime
        ?.ClipboardSetText,
    )
  if (hasWailsClipboard && wailsCopy) {
    return Boolean(await wailsCopy(text))
  }
  if (typeof navigator !== 'undefined' && typeof navigator.clipboard?.writeText === 'function') {
    await navigator.clipboard.writeText(text)
    return true
  }
  return false
}

export type LogEntry = {
  id: number
  line: string
}

export function reconcileLogEntries(
  prev: LogEntry[],
  incoming: string[],
  allocateId: () => number,
): LogEntry[] {
  if (!Array.isArray(incoming) || incoming.length === 0) {
    return prev.length === 0 ? prev : []
  }
  const maxOverlap = Math.min(prev.length, incoming.length)
  let overlap = 0
  for (let k = maxOverlap; k >= 1; k -= 1) {
    let matched = true
    const offset = prev.length - k
    for (let i = 0; i < k; i += 1) {
      if (prev[offset + i].line !== incoming[i]) {
        matched = false
        break
      }
    }
    if (matched) {
      overlap = k
      break
    }
  }
  if (overlap === incoming.length && prev.length === incoming.length) {
    return prev
  }
  const kept = overlap > 0 ? prev.slice(prev.length - overlap) : []
  const appended: LogEntry[] = []
  for (let i = overlap; i < incoming.length; i += 1) {
    appended.push({ id: allocateId(), line: incoming[i] })
  }
  return [...kept, ...appended]
}

export function shouldShowElevationAction(
  isElevated: boolean | undefined,
  plugins: ReadonlyArray<{ enabled?: boolean; permissions?: Record<string, boolean> }> | undefined,
): boolean {
  if (isElevated || !Array.isArray(plugins)) return false
  return plugins.some((plugin) => Boolean(plugin?.enabled && plugin?.permissions?.keyboardMouse))
}

export function needsPluginElevationNotice(
  isElevated: boolean | undefined,
  plugin: { permissions?: Record<string, boolean> } | null | undefined,
): boolean {
  if (isElevated || !plugin) return false
  return Boolean(plugin.permissions?.keyboardMouse)
}

export function isElevationCancelledError(error: unknown): boolean {
  const message = formatError(error).toLowerCase()
  return message.includes('已取消管理员权限授权') || message.includes('elevation cancelled')
}
