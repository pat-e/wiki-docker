import type { PageTreeNode } from './types'

export function cx(...parts: (string | false | null | undefined)[]): string {
  return parts.filter(Boolean).join(' ')
}

export function initials(name: string): string {
  const letters = name
    .split(/\s+/)
    .slice(0, 2)
    .map((w) => w[0]?.toUpperCase())
    .join('')
  return letters || '?'
}

const rtf = new Intl.RelativeTimeFormat('en', { numeric: 'auto' })

export function relativeTime(iso: string | undefined): string {
  if (!iso) return ''
  const seconds = (new Date(iso).getTime() - Date.now()) / 1000
  const abs = Math.abs(seconds)
  if (abs < 45) return 'just now'
  if (abs < 3600) return rtf.format(Math.round(seconds / 60), 'minute')
  if (abs < 86_400) return rtf.format(Math.round(seconds / 3600), 'hour')
  if (abs < 86_400 * 7) return rtf.format(Math.round(seconds / 86_400), 'day')
  return new Date(iso).toLocaleDateString(undefined, { day: 'numeric', month: 'short', year: 'numeric' })
}

export function fullDate(iso: string | undefined): string {
  return iso ? new Date(iso).toLocaleString(undefined, { dateStyle: 'medium', timeStyle: 'short' }) : ''
}

export function formatBytes(n: number): string {
  if (n < 1024) return `${n} B`
  const units = ['KB', 'MB', 'GB']
  let value = n / 1024
  let i = 0
  while (value >= 1024 && i < units.length - 1) {
    value /= 1024
    i++
  }
  return `${value < 10 ? value.toFixed(1) : Math.round(value)} ${units[i]}`
}

export const pageHref = (spaceSlug: string, pageSlug: string) => `/s/${spaceSlug}/${pageSlug}`
export const spaceHref = (spaceSlug: string) => `/s/${spaceSlug}`
/** Survives renames and moves; resolves to the readable URL when opened. */
export const permalink = (pageId: string) => `/p/${pageId}`

export function findNode(nodes: PageTreeNode[], id: string): PageTreeNode | null {
  for (const n of nodes) {
    if (n.id === id) return n
    const hit = findNode(n.children, id)
    if (hit) return hit
  }
  return null
}

/** Ids of every ancestor of `id`, outermost first. */
export function ancestorIds(nodes: PageTreeNode[], id: string): string[] {
  for (const n of nodes) {
    if (n.id === id) return []
    if (findNode(n.children, id)) return [n.id, ...ancestorIds(n.children, id)]
  }
  return []
}

export function countNodes(nodes: PageTreeNode[]): number {
  return nodes.reduce((sum, n) => sum + 1 + countNodes(n.children), 0)
}

export function flattenTree(nodes: PageTreeNode[], depth = 0): { node: PageTreeNode; depth: number }[] {
  return nodes.flatMap((node) => [{ node, depth }, ...flattenTree(node.children, depth + 1)])
}

export const isMac = /mac|iphone|ipad/i.test(navigator.platform)
export const modKey = isMac ? '⌘' : 'Ctrl'

/** True when a keystroke belongs to a text field or an open dialog rather than to page shortcuts. */
export function isTypingTarget(target: EventTarget | null): boolean {
  if (document.querySelector('dialog[open]')) return true
  return target instanceof HTMLElement && (target.isContentEditable || !!target.closest('input, textarea, select'))
}

export async function copyText(text: string): Promise<boolean> {
  try {
    // navigator.clipboard only exists on HTTPS/localhost; LAN installs often run on plain HTTP.
    if (navigator.clipboard) {
      await navigator.clipboard.writeText(text)
      return true
    }
  } catch {
    // Permission denied: fall through to the legacy path.
  }
  const area = document.createElement('textarea')
  area.value = text
  area.style.cssText = 'position:fixed;opacity:0'
  const previous = document.activeElement
  document.body.append(area)
  area.select()
  const ok = document.execCommand('copy')
  area.remove()
  if (previous instanceof HTMLElement) previous.focus()
  return ok
}

export function readStorage<T>(key: string, fallback: T): T {
  try {
    const raw = localStorage.getItem(key)
    return raw ? (JSON.parse(raw) as T) : fallback
  } catch {
    return fallback
  }
}

export function writeStorage(key: string, value: unknown) {
  try {
    localStorage.setItem(key, JSON.stringify(value))
  } catch {
    // Storage may be disabled or full; these values are conveniences only.
  }
}

/** Opens a link from page content in a new tab. Content is user input, so script URLs are refused. */
export function openInNewTab(href: string) {
  const url = new URL(href, location.href)
  if (/^(https?|mailto|tel|ftp):$/.test(url.protocol)) window.open(url.href, '_blank', 'noopener,noreferrer')
}
