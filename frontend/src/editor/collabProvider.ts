import type { JSONContent } from '@tiptap/core'
import type { Node as ProseMirrorNode, Schema } from '@tiptap/pm/model'
import { prosemirrorToYXmlFragment } from 'y-prosemirror'
import { applyAwarenessUpdate, Awareness, encodeAwarenessUpdate, removeAwarenessStates } from 'y-protocols/awareness'
import * as Y from 'yjs'
import { api, ApiError } from '@/lib/api'
import type { Page } from '@/lib/types'

/** Message types; see internal/collab/hub.go. */
const MSG = {
  sync: 0x00,
  awareness: 0x01,
  hello: 0x02,
  ready: 0x03,
  presence: 0x04,
  saved: 0x05,
  title: 0x06,
  snapshot: 0x07,
} as const

const CLOSE_RESET = 4001
const CLOSE_REVOKED = 4003

/** Origin of changes that came from the server and must not be sent back. */
const REMOTE = 'remote'

const OPEN_TIMEOUT = 6_000
/** Longer than the server lets joining clients wait for the first one's content. */
const READY_TIMEOUT = 20_000
const MAX_RETRY_DELAY = 10_000

export interface Peer {
  id: string
  userId: string
  name: string
  color: string
}

export interface SavedInfo {
  version: number
  title: string
  updatedBy: string
  updatedAt: string
}

/**
 * - `solo`: this editor works on its own copy, for good. Saving then relies on the version check.
 */
export type CollabStatus = 'connecting' | 'live' | 'reconnecting' | 'solo'

/**
 * Why a live session ended for good:
 * - `unavailable`: it never started, e.g. because a proxy doesn't pass WebSockets on
 * - `reset`: the stored page was restored to an older version or deleted
 * - `outdated`: the page moved on without us while we were disconnected
 * - `revoked`: signed out, or no longer allowed to edit
 */
export type SoloReason = 'unavailable' | 'reset' | 'outdated' | 'revoked'

export interface CollabState {
  status: CollabStatus
  soloReason: SoloReason | null
  self: string
  color: string
  peers: Peer[]
  title: string
  /** The latest save by somebody else during this session. */
  saved: SavedInfo | null
}

interface ReadyMessage {
  hasState: boolean
  self: string
  color: string
  peers: Peer[]
  title?: string
}

/** Page content as a document of the given schema. Pages that were never written to get one empty line. */
export function contentDoc(schema: Schema, content: JSONContent): ProseMirrorNode {
  try {
    const doc = schema.nodeFromJSON(content)
    if (doc.type === schema.topNodeType && doc.childCount > 0) return doc
  } catch (err) {
    if (content?.content?.length) console.warn('Page content could not be read', err)
  }
  return schema.topNodeType.createAndFill()!
}

/**
 * Connects one editor to the live session of a page.
 *
 * The first client in a session fills the shared document from the saved page; everyone else receives it. Two
 * documents that were filled separately can't be merged (all text would appear twice), so each carries a
 * `lineage` id, and a client that returns to a session with a different one leaves it alone.
 */
export class CollabProvider {
  readonly ydoc = new Y.Doc()
  readonly awareness = new Awareness(this.ydoc)
  /** Resolves once the document has its content, with or without a connection. */
  readonly ready: Promise<void>

  private readonly fragment = this.ydoc.getXmlFragment('default')
  /** Travels with the document: `lineage`, and the saved `version` that the content is based on. */
  private readonly meta = this.ydoc.getMap<string | number>('meta')
  private resolveReady!: () => void
  private ws: WebSocket | null = null
  private timer: ReturnType<typeof setTimeout> | undefined
  private failures = 0
  /** The document has content, either our own or the session's. */
  private filled = false
  private destroyed = false
  /** Updates received before Ready. Whether they fit our document is only known then. */
  private replay: Uint8Array[] = []
  private savedVersion = 0
  /** Somebody changed the title in this session. */
  private titleTouched = false
  /** The title was changed here while disconnected. */
  private titleUnsent = false
  private listeners = new Set<() => void>()
  private state: CollabState

  constructor(
    private readonly page: Page,
    private readonly schema: Schema,
    private readonly userName: string,
  ) {
    this.state = {
      status: 'connecting',
      soloReason: null,
      self: '',
      color: '#2563eb',
      peers: [],
      title: page.title,
      saved: null,
    }
    this.ready = new Promise((resolve) => (this.resolveReady = resolve))
    this.ydoc.on('update', (update: Uint8Array, origin: unknown) => {
      if (origin !== REMOTE && this.state.status === 'live') this.send(MSG.sync, update)
    })
    this.awareness.on('update', (_changes: unknown, origin: unknown) => {
      if (origin !== REMOTE && this.state.status === 'live') this.sendAwareness()
    })
    this.connect()
  }

  // --- State for React ---

  subscribe = (cb: () => void) => {
    this.listeners.add(cb)
    return () => void this.listeners.delete(cb)
  }
  getState = () => this.state

  private set(patch: Partial<CollabState>) {
    if (this.destroyed) return
    this.state = { ...this.state, ...patch }
    this.listeners.forEach((l) => l())
  }

  /** The saved version that the shared document is based on. */
  get version(): number {
    return Math.max(this.savedVersion, Number(this.meta.get('version')) || 0)
  }

  /** How our cursor is labelled for others. */
  get user() {
    return { name: this.userName, color: this.state.color }
  }

  // --- Actions of the editor ---

  setTitle(title: string) {
    this.titleTouched = true
    this.set({ title })
    if (this.state.status === 'live') this.sendJSON(MSG.title, { title })
    else this.titleUnsent = true
  }

  /** The stored title changed. Follows it unless the title is being edited. */
  followTitle(previous: string, next: string) {
    if (this.state.title === previous) this.set({ title: next })
  }

  /** Tells everyone that the shared document is now stored as this version. */
  markSaved(page: Page) {
    this.meta.set('version', page.version)
    if (this.state.status !== 'live') return
    const info: SavedInfo = {
      version: page.version,
      title: page.title,
      updatedBy: page.updatedByName ?? this.userName,
      updatedAt: page.updatedAt,
    }
    this.sendJSON(MSG.saved, info)
  }

  /** A save by someone else can be visible in the database slightly before their message gets here. */
  async waitForVersion(version: number, ms = 800): Promise<void> {
    const until = Date.now() + ms
    while (this.version < version && this.state.status === 'live' && Date.now() < until) {
      await new Promise((r) => setTimeout(r, 40))
    }
  }

  destroy() {
    if (this.destroyed) return
    this.awareness.destroy()
    this.destroyed = true
    this.listeners.clear()
    this.disconnect()
  }

  // --- Connection ---

  private connect() {
    const proto = location.protocol === 'https:' ? 'wss:' : 'ws:'
    const ws = new WebSocket(`${proto}//${location.host}/api/ws/pages/${this.page.id}`)
    ws.binaryType = 'arraybuffer'
    this.ws = ws
    this.replay = []
    this.timer = setTimeout(() => this.lost(ws), OPEN_TIMEOUT)

    ws.onopen = () => {
      if (ws !== this.ws) return
      clearTimeout(this.timer)
      this.timer = setTimeout(() => this.lost(ws), READY_TIMEOUT)
      this.sendJSON(MSG.hello, { awarenessClientId: this.ydoc.clientID })
    }
    ws.onmessage = (e) => {
      if (ws === this.ws && e.data instanceof ArrayBuffer) this.receive(ws, new Uint8Array(e.data))
    }
    ws.onclose = (e) => this.lost(ws, e.code)
  }

  private disconnect() {
    clearTimeout(this.timer)
    const ws = this.ws
    this.ws = null
    ws?.close()
  }

  private lost(ws: WebSocket, code?: number) {
    if (ws !== this.ws) return
    this.disconnect()

    const others = [...this.awareness.getStates().keys()].filter((id) => id !== this.awareness.clientID)
    this.forget(others)

    if (this.filled) {
      if (code === CLOSE_RESET) return this.goSolo('reset')
      if (code === CLOSE_REVOKED) return this.goSolo('revoked')
    }
    this.failures++
    if (!this.filled && this.failures >= 2) return this.goSolo('unavailable')
    this.set({
      status: this.filled ? 'reconnecting' : 'connecting',
      peers: this.state.peers.filter((p) => p.id === this.state.self),
    })
    const delay = Math.min(MAX_RETRY_DELAY, 400 * 2 ** (this.failures - 1)) * (0.75 + Math.random() / 2)
    this.timer = setTimeout(() => this.connect(), delay)
  }

  private goSolo(soloReason: SoloReason) {
    this.disconnect()
    if (!this.filled) this.fill(this.page)
    this.set({ status: 'solo', soloReason, peers: this.state.peers.filter((p) => p.id === this.state.self) })
    this.resolveReady()
  }

  private send(type: number, payload: Uint8Array) {
    if (this.ws?.readyState !== WebSocket.OPEN) return
    const msg = new Uint8Array(payload.length + 1)
    msg[0] = type
    msg.set(payload, 1)
    this.ws.send(msg)
  }

  private sendJSON(type: number, value: unknown) {
    this.send(type, new TextEncoder().encode(JSON.stringify(value)))
  }

  private sendAwareness() {
    this.send(MSG.awareness, encodeAwarenessUpdate(this.awareness, [this.awareness.clientID]))
  }

  private receive(ws: WebSocket, msg: Uint8Array) {
    const payload = msg.subarray(1)
    const json = <T>() => JSON.parse(new TextDecoder().decode(payload)) as T
    switch (msg[0]) {
      case MSG.sync:
        if (this.state.status === 'live') Y.applyUpdate(this.ydoc, payload, REMOTE)
        else this.replay.push(payload)
        break
      case MSG.awareness:
        applyAwarenessUpdate(this.awareness, payload, REMOTE)
        break
      case MSG.ready:
        void this.start(ws, json<ReadyMessage>())
        break
      case MSG.presence: {
        const { peers, removedAwarenessClientId: gone } = json<{ peers: Peer[]; removedAwarenessClientId?: number }>()
        if (gone !== undefined) this.forget([gone])
        this.set({ peers })
        break
      }
      case MSG.saved: {
        const saved = json<SavedInfo>()
        this.savedVersion = Math.max(this.savedVersion, saved.version)
        this.set({ saved })
        break
      }
      case MSG.title:
        this.titleTouched = true
        this.set({ title: json<{ title: string }>().title })
        break
      case MSG.snapshot:
        this.send(MSG.snapshot, Y.encodeStateAsUpdate(this.ydoc))
        break
    }
  }

  /** Brings our document and the session's together. */
  private async start(ws: WebSocket, info: ReadyMessage) {
    const replay = this.replay
    this.replay = []
    let outgoing: Uint8Array | null = null
    // Right away: others may join, and announce themselves, while we are still loading below.
    this.set({ self: info.self, color: info.color, peers: info.peers })

    if (!this.filled && info.hasState) {
      for (const update of replay) Y.applyUpdate(this.ydoc, update, REMOTE)
      this.filled = true
    } else if (!this.filled) {
      // The page may have been open for a while before editing started; everyone would inherit an old version.
      const latest = await api.page(this.page.id).catch(() => this.page)
      if (ws !== this.ws) return
      this.fill(latest)
      this.set({ title: latest.title })
      outgoing = Y.encodeStateAsUpdate(this.ydoc)
    } else if (info.hasState) {
      const theirs = new Y.Doc()
      for (const update of replay) Y.applyUpdate(theirs, update)
      if (theirs.getMap('meta').get('lineage') !== this.meta.get('lineage')) return this.goSolo('outdated')
      for (const update of replay) Y.applyUpdate(this.ydoc, update, REMOTE)
      outgoing = Y.encodeStateAsUpdate(this.ydoc, Y.encodeStateVector(theirs))
      theirs.destroy()
    } else {
      // Everyone lost the connection, so we bring the document back, unless it is no longer the current one.
      try {
        const latest = await api.page(this.page.id)
        if (ws !== this.ws) return
        if (latest.version !== this.version) return this.goSolo('outdated')
      } catch (err) {
        if (ws !== this.ws) return
        if (err instanceof ApiError && err.status === 404) return this.goSolo('reset')
        return this.lost(ws)
      }
      outgoing = Y.encodeStateAsUpdate(this.ydoc)
    }

    clearTimeout(this.timer)
    this.failures = 0
    this.set({ status: 'live' })
    if (outgoing) this.send(MSG.sync, outgoing)

    if (this.titleUnsent || (this.titleTouched && !info.hasState)) {
      this.sendJSON(MSG.title, { title: this.state.title })
    } else if (info.title !== undefined) {
      this.titleTouched = true
      this.set({ title: info.title })
    }
    this.titleUnsent = false

    // Also raises the clock of our state, without which others would ignore it after a reconnect.
    this.awareness.setLocalStateField('user', this.user)
    this.resolveReady()
  }

  private fill(page: Page) {
    this.ydoc.transact(() => {
      prosemirrorToYXmlFragment(contentDoc(this.schema, page.contentJson), this.fragment)
      this.meta.set('version', page.version)
      this.meta.set('lineage', `${this.ydoc.clientID}-${Date.now()}`)
    })
    this.filled = true
  }

  /** Removes cursors of others, including the clocks that would keep them from coming back. */
  private forget(clients: number[]) {
    removeAwarenessStates(this.awareness, clients, REMOTE)
    clients.forEach((id) => this.awareness.meta.delete(id))
  }
}
