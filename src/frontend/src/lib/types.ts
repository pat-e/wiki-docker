import type { JSONContent } from '@tiptap/core'

// Mirrors internal/models/models.go. Fields tagged `omitempty` there are optional here.

export type Role = 'admin' | 'editor'
export type Visibility = 'public' | 'authenticated' | 'private'
export type SortMode = 'alpha' | 'manual'

export interface User {
  id: string
  username: string
  /** Blank for other users when the viewer is not an admin. */
  email: string
  displayName: string
  role: Role
  createdAt: string
  updatedAt: string
}

export interface AppSettings {
  siteTitle: string
  allowAnonymousRead: boolean
  defaultVisibility: Visibility
  /** 1–72, the most bcrypt can hash */
  passwordMinLength: number
  passwordRequireSpecial: boolean
  /** Days until deleted pages are purged; 0 keeps them forever. */
  openInternalLinksInNewTab: boolean
  openExternalLinksInNewTab: boolean
  trashRetentionDays: number
}

export interface AuthStatus {
  needsSetup: boolean
  user: User | null
  settings: AppSettings
}

export interface Space {
  id: string
  slug: string
  name: string
  description: string
  icon: string
  sortMode: SortMode
  pageCount?: number
  createdBy?: string
  createdAt: string
  updatedAt: string
}

export interface PagePermission {
  userId: string
  username?: string
  displayName?: string
  email?: string
  canEdit: boolean
}

export interface PageSummary {
  id: string
  spaceId: string
  spaceSlug?: string
  spaceName?: string
  spaceIcon?: string
  parentId: string | null
  slug: string
  title: string
  visibility: Visibility
  sortOrder: number
  version: number
  hasChildren: boolean
  createdBy?: string
  updatedBy?: string
  updatedByName?: string
  createdAt: string
  updatedAt: string
  viewedAt?: string
  /** The viewer's own last edit. */
  workedAt?: string
  /** When the viewer saved it for later. */
  bookmarkedAt?: string
}

/** Everything but `recentlyUpdated` is personal and empty for guests. */
export interface RecentData {
  recentlyUpdated: PageSummary[]
  recentlyVisited: PageSummary[]
  recentlyWorkedOn: PageSummary[]
  savedForLater: PageSummary[]
}

export interface PageTreeNode {
  id: string
  spaceId: string
  parentId: string | null
  slug: string
  title: string
  visibility: Visibility
  sortOrder: number
  updatedAt: string
  children: PageTreeNode[]
}

export interface Breadcrumb {
  id: string
  slug: string
  title: string
}

export interface Attachment {
  id: string
  pageId?: string
  filename: string
  mimeType: string
  sizeBytes: number
  url: string
  isImage: boolean
  uploadedBy?: string
  uploadedByName?: string
  createdAt: string
}

export interface Page {
  id: string
  spaceId: string
  spaceSlug: string
  spaceName: string
  spaceIcon: string
  parentId: string | null
  slug: string
  title: string
  contentJson: JSONContent
  contentHtml: string
  contentText: string
  visibility: Visibility
  sortOrder: number
  version: number
  canEdit: boolean
  canManagePermissions: boolean
  /** Saved for later by the viewer. */
  bookmarked?: boolean
  createdBy?: string
  createdByName?: string
  updatedBy?: string
  updatedByName?: string
  createdAt: string
  updatedAt: string
  /** Root ancestor first; the page itself is the last entry. */
  breadcrumbs: Breadcrumb[]
  permissions?: PagePermission[]
  attachments?: Attachment[]
}

export interface PageRevision {
  id: string
  pageId: string
  version: number
  title: string
  contentJson?: JSONContent
  contentHtml?: string
  contentText?: string
  changeNote: string
  createdBy?: string
  createdByName?: string
  createdAt: string
}

export interface TrashItem {
  id: string
  spaceId: string
  spaceName: string
  spaceIcon: string
  title: string
  /** Set when the parent is in the recycle bin too, but was deleted separately. */
  parentTitle?: string
  /** Deleted pages below this one. */
  childCount: number
  deletedAt: string
  deletedByName?: string
  /** Missing when deleted pages are kept forever. */
  expiresAt?: string
}

export interface SearchResult {
  id: string
  spaceId: string
  spaceSlug: string
  spaceName: string
  spaceIcon: string
  slug: string
  title: string
  visibility: Visibility
  snippet: string
  updatedAt: string
}

export interface EditActivity {
  scope: 'all' | 'mine'
  year: string
  today: string
  years: number[]
  total: number
  days: { date: string; count: number }[]
  recent: {
    date: string
    count: number
    pages: { id: string; spaceSlug: string; slug: string; title: string }[]
  }[]
}

export interface Scratchpad {
  content: string
  updatedAt: string | null
}

export interface PinnedImage {
  filename: string
  mimeType: string
  sizeBytes: number
  caption: string
  url: string
  updatedAt: string
}

// Imports (admins only); mirrors internal/importer.

export interface PreviousImport {
  id: string
  filename: string
  targetSpaceName: string
  pagesImported: number
  attachmentsImported: number
  importedAt: string
}

export interface ImportHistoryEntry extends PreviousImport {
  sourceType: string
  sha256: string
  fileSizeBytes: number
  targetSpaceId: string | null
  /** Null once the space is gone. */
  targetSpaceSlug: string | null
}

export interface ImportFile {
  filename: string
  sizeBytes: number
  modifiedAt: string
  sha256: string
  previousImport: PreviousImport | null
}

export interface ImportListing {
  /** The import folder on the server. */
  directory: string
  files: ImportFile[]
  history: ImportHistoryEntry[]
  maxUploadBytes: number
  /** Blank when no import is running. */
  activeJobId: string
}

export type ImportSource = 'server' | 'upload'

export interface ImportInspection {
  source: ImportSource
  filename: string
  uploadToken?: string
  sizeBytes: number
  sha256: string
  spaceName: string
  spaceKey: string
  pageCount: number
  attachmentCount: number
  homePageTitle?: string
  /** Unwrapping drops the home page, as it has no content of its own. */
  homePageEmpty: boolean
  warnings: string[]
  previousImport: PreviousImport | null
}

export interface ImportStartBody {
  source: ImportSource
  filename?: string
  uploadToken?: string
  spaceMode: 'new' | 'existing'
  spaceName?: string
  spaceId?: string
  visibility: Visibility
  unwrapHome: boolean
  ignoreDuplicate?: boolean
}

export interface ImportJob {
  id: string
  status: 'running' | 'completed' | 'failed'
  phase: 'reading' | 'attachments' | 'pages' | 'saving' | 'done'
  source: ImportSource
  filename: string
  pagesTotal: number
  pagesDone: number
  attachmentsTotal: number
  attachmentsDone: number
  spaceId: string
  spaceSlug: string
  spaceName: string
  warnings: string[]
  error: string
}

export interface BackupSettings {
  schedule: 'off' | 'daily' | 'weekly' | 'monthly'
  time: string
  weekday: number
  monthday: number
  retainCount: number
  skipIfUnchanged: boolean
}

export interface BackupFile {
  filename: string
  modifiedAt: string
  sizeBytes: number
}

export interface BackupListing {
  backups: BackupFile[]
  importFiles: BackupFile[]
}

export interface BackupStatus extends BackupListing {
  settings: BackupSettings
  serverTimezone: string
  status: {
    lastRunAt: string
    lastStatus: '' | 'ok' | 'skipped' | 'error'
    lastMessage: string
    lastFile: string
    running: string
  }
}

export interface BackupSource {
  source: 'backup' | 'import' | 'upload'
  filename: string
  uploadToken?: string
}

export interface BackupInspection extends BackupSource {
  sizeBytes: number
  manifest: {
    formatVersion: number
    createdAt: string
    stats: { users: number; spaces: number; pages: number; revisions: number; attachments: number; uploadFiles: number }
  }
}

export interface RestoreSummary {
  spacesRestored: number
  pagesRestored: number
  pagesRenamed: number
  attachmentsRestored: number
  reloginRequired: boolean
}
