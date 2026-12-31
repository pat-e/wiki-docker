import type { JSONContent } from '@tiptap/core'
import type {
  AppSettings,
  Attachment,
  AuthStatus,
  BackupFile,
  BackupInspection,
  BackupListing,
  BackupSettings,
  BackupSource,
  BackupStatus,
  RestoreSummary,
  EditActivity,
  ImportInspection,
  ImportJob,
  ImportListing,
  ImportStartBody,
  PinnedImage,
  Scratchpad,
  Page,
  PagePermission,
  PageRevision,
  PageSummary,
  PageTreeNode,
  RecentData,
  Role,
  SearchResult,
  SortMode,
  Space,
  TrashItem,
  User,
  Visibility,
} from './types'

export class ApiError extends Error {
  constructor(
    public status: number,
    message: string,
    /** The parsed response body, for errors that carry details. */
    public data: unknown = null,
  ) {
    super(message)
    this.name = 'ApiError'
  }
}

export function errorMessage(err: unknown): string {
  if (err instanceof ApiError || err instanceof Error) {
    const msg = err.message
    return msg.charAt(0).toUpperCase() + msg.slice(1)
  }
  return 'Something went wrong'
}

let onUnauthorized: (() => void) | null = null

/** Called on any 401 outside the auth endpoints, e.g. when a session expires mid-edit. */
export function setUnauthorizedHandler(fn: (() => void) | null) {
  onUnauthorized = fn
}

async function request<T>(method: string, path: string, body?: unknown, signal?: AbortSignal): Promise<T> {
  const isForm = body instanceof FormData
  let res: Response
  try {
    res = await fetch(`/api${path}`, {
      method,
      signal,
      credentials: 'same-origin',
      headers: body !== undefined && !isForm ? { 'Content-Type': 'application/json' } : undefined,
      body: body === undefined ? undefined : isForm ? body : JSON.stringify(body),
    })
  } catch (err) {
    if (err instanceof DOMException && err.name === 'AbortError') throw err
    throw new ApiError(0, 'Cannot reach the wiki server. Check your connection and try again.')
  }

  const text = await res.text()
  let data: unknown = null
  if (text) {
    try {
      data = JSON.parse(text)
    } catch {
      // Proxies answer with HTML error pages; the status code is all we can use.
    }
  }
  if (!res.ok) {
    if (res.status === 401 && !path.startsWith('/auth/')) onUnauthorized?.()
    const message =
      (data as { error?: string } | null)?.error ??
      (res.status === 413 ? 'That file is larger than the upload limit' : `Request failed (${res.status})`)
    throw new ApiError(res.status, message, data)
  }
  return data as T
}

const enc = encodeURIComponent

export interface MovePageBody {
  spaceId?: string
  parentId?: string | null
  setParent?: boolean
  orderedSiblingIds?: string[]
  switchToManual?: boolean
}

export interface UpdatePageBody {
  title?: string
  contentJson?: JSONContent
  contentHtml?: string
  contentText?: string
  visibility?: Visibility
  permissions?: Pick<PagePermission, 'userId' | 'canEdit'>[]
  changeNote?: string
}

export const backupUrl = (filename: string) => `/api/admin/backup/files/${enc(filename)}`

export const api = {
  backupStatus: () => request<BackupStatus>('GET', '/admin/backup/status'),
  setupBackups: () => request<BackupListing>('GET', '/setup/backups'),
  saveBackupSettings: (settings: BackupSettings) =>
    request<{ settings: BackupSettings }>('PUT', '/admin/backup/settings', settings),
  runBackup: () => request<BackupFile>('POST', '/admin/backup/run'),
  deleteBackup: (filename: string) => request('DELETE', `/admin/backup/files/${enc(filename)}`),
  inspectBackup: (setup: boolean, source: BackupSource | File) => {
    const body = source instanceof File ? new FormData() : source
    if (body instanceof FormData && source instanceof File) body.append('file', source)
    return request<BackupInspection>('POST', setup ? '/setup/restore/inspect' : '/admin/backup/restore/inspect', body)
  },
  restoreBackup: (setup: boolean, { source, filename, uploadToken }: BackupSource, mode: 'merge' | 'overwrite') =>
    request<RestoreSummary>('POST', setup ? '/setup/restore' : '/admin/backup/restore/start', {
      source, filename, uploadToken, mode,
    }),
  // Auth
  authStatus: () => request<AuthStatus>('GET', '/auth/status'),
  setup: (b: { siteTitle: string; username: string; email?: string; displayName: string; password: string }) =>
    request<{ user: User }>('POST', '/auth/setup', b).then((r) => r.user),
  login: (identifier: string, password: string) =>
    request<{ user: User }>('POST', '/auth/login', { identifier, password }).then((r) => r.user),
  logout: () => request<{ ok: boolean }>('POST', '/auth/logout'),
  updateMe: (b: { displayName?: string; email?: string; currentPassword?: string; newPassword?: string }) =>
    request<{ user: User }>('PATCH', '/auth/me', b).then((r) => r.user),

  // Users & settings
  users: () => request<{ users: User[] }>('GET', '/users').then((r) => r.users),
  createUser: (b: { username: string; email: string; displayName: string; password: string; role: Role }) =>
    request<{ user: User }>('POST', '/users', b).then((r) => r.user),
  updateUser: (id: string, b: { displayName?: string; email?: string; role?: Role; password?: string }) =>
    request<{ user: User }>('PATCH', `/users/${id}`, b).then((r) => r.user),
  deleteUser: (id: string) => request<{ ok: boolean }>('DELETE', `/users/${id}`),
  updateSettings: (b: Partial<AppSettings>) =>
    request<{ settings: AppSettings }>('PUT', '/settings', b).then((r) => r.settings),

  // Spaces
  spaces: () => request<{ spaces: Space[] }>('GET', '/spaces').then((r) => r.spaces),
  createSpace: (b: { name: string; description: string; icon: string; sortMode?: SortMode }) =>
    request<{ space: Space }>('POST', '/spaces', b).then((r) => r.space),
  updateSpace: (id: string, b: { name?: string; description?: string; icon?: string; sortMode?: SortMode }) =>
    request<{ space: Space }>('PATCH', `/spaces/${id}`, b).then((r) => r.space),
  deleteSpace: (id: string) => request<{ ok: boolean }>('DELETE', `/spaces/${id}`),
  spaceTree: (id: string, signal?: AbortSignal) =>
    request<{ sortMode: SortMode; tree: PageTreeNode[] }>('GET', `/spaces/${id}/tree`, undefined, signal),

  // Home widgets
  activity: (year: string, scope: EditActivity['scope'], signal: AbortSignal) =>
    request<EditActivity>('GET', `/widgets/activity?year=${enc(year)}&scope=${scope}`, undefined, signal),
  scratchpad: () => request<Scratchpad>('GET', '/widgets/scratchpad'),
  saveScratchpad: (content: string) => request<Scratchpad>('PUT', '/widgets/scratchpad', { content }),
  pinnedImage: () => request<{ image: PinnedImage | null }>('GET', '/widgets/pinned-image').then((r) => r.image),
  pinImage: (file: File, caption: string) => {
    const form = new FormData()
    form.append('file', file, file.name || 'pasted-image')
    form.append('caption', caption)
    return request<{ image: PinnedImage }>('POST', '/widgets/pinned-image', form).then((r) => r.image)
  },
  updatePinnedImage: (caption: string) =>
    request<{ image: PinnedImage }>('PATCH', '/widgets/pinned-image', { caption }).then((r) => r.image),
  removePinnedImage: () => request<{ image: null }>('DELETE', '/widgets/pinned-image').then((r) => r.image),

  // Pages
  recent: () => request<RecentData>('GET', '/recent'),
  bookmarkPage: (id: string) => request<{ bookmarked: boolean }>('POST', `/pages/${id}/bookmark`),
  unbookmarkPage: (id: string) => request<{ bookmarked: boolean }>('DELETE', `/pages/${id}/bookmark`),
  page: (id: string, signal?: AbortSignal) =>
    request<{ page: Page }>('GET', `/pages/${id}`, undefined, signal).then((r) => r.page),
  pageBySlug: (space: string, page: string, signal?: AbortSignal) =>
    request<{ page: Page }>('GET', `/pages/by-slug/${enc(space)}/${enc(page)}`, undefined, signal).then((r) => r.page),
  createPage: (b: {
    spaceId: string
    parentId: string | null
    title: string
    visibility: Visibility
  } & Pick<UpdatePageBody, 'contentJson' | 'contentHtml' | 'contentText'>) =>
    request<{ page: Page }>('POST', '/pages', b).then((r) => r.page),
  updatePage: (id: string, b: UpdatePageBody) => request<{ page: Page }>('PUT', `/pages/${id}`, b).then((r) => r.page),
  deletePage: (id: string) => request<{ ok: boolean }>('DELETE', `/pages/${id}`),
  movePage: (id: string, b: MovePageBody) => request<{ ok: boolean }>('POST', `/pages/${id}/move`, b),
  pageChildren: (id: string, depth: number, signal?: AbortSignal) =>
    request<{ children: PageTreeNode[]; sortMode: SortMode }>(
      'GET',
      `/pages/${id}/children?depth=${depth}`,
      undefined,
      signal,
    ).then((r) => r.children),
  updatePermissions: (
    id: string,
    b: { visibility: Visibility; permissions: Pick<PagePermission, 'userId' | 'canEdit'>[] },
  ) => request<{ page: Page }>('PUT', `/pages/${id}/permissions`, b).then((r) => r.page),

  // Recycle bin
  trash: () => request<{ items: TrashItem[]; retentionDays: number }>('GET', '/trash'),
  restoreTrashed: (id: string) =>
    request<{ page: PageSummary; restored: number }>('POST', `/trash/${id}/restore`),
  deleteTrashed: (id: string) => request<{ ok: boolean; deleted: number }>('DELETE', `/trash/${id}`),
  emptyTrash: () => request<{ ok: boolean; deleted: number }>('DELETE', '/trash'),

  // Revisions
  revisions: (id: string) =>
    request<{ revisions: PageRevision[] }>('GET', `/pages/${id}/revisions`).then((r) => r.revisions),
  revision: (id: string, version: number, signal?: AbortSignal) =>
    request<{ revision: PageRevision }>('GET', `/pages/${id}/revisions/${version}`, undefined, signal).then(
      (r) => r.revision,
    ),
  restoreRevision: (id: string, version: number) =>
    request<{ page: Page }>('POST', `/pages/${id}/revisions/${version}/restore`).then((r) => r.page),

  // Attachments
  upload: (file: File, pageId: string) => {
    const form = new FormData()
    form.append('pageId', pageId)
    form.append('file', file, file.name || 'pasted-image')
    return request<{ attachment: Attachment }>('POST', '/attachments', form).then((r) => r.attachment)
  },
  deleteAttachment: (id: string) => request<{ ok: boolean }>('DELETE', `/attachments/${id}`),

  // Imports (admins only)
  importFiles: () => request<ImportListing>('GET', '/admin/import/files'),
  inspectImportFile: (filename: string) =>
    request<ImportInspection>('POST', '/admin/import/confluence/inspect', { source: 'server', filename }),
  inspectImportUpload: (file: File) => {
    const form = new FormData()
    form.append('file', file, file.name)
    return request<ImportInspection>('POST', '/admin/import/confluence/inspect', form)
  },
  startImport: (b: ImportStartBody) => request<{ jobId: string }>('POST', '/admin/import/confluence/start', b),
  importJob: (id: string, signal?: AbortSignal) =>
    request<ImportJob>('GET', `/admin/import/jobs/${enc(id)}`, undefined, signal),

  // Search
  search: (q: string, signal?: AbortSignal) =>
    request<{ results: SearchResult[] }>('GET', `/search?q=${enc(q)}`, undefined, signal).then((r) => r.results),
}

export const exportUrl = {
  page: (id: string, format: 'md' | 'html') => `/api/export/page/${id}?format=${format}`,
  space: (id: string) => `/api/export/space/${id}`,
  all: '/api/export/all',
}
