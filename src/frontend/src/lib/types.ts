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
