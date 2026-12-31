import { Extension, type Editor, type JSONContent } from '@tiptap/core'
import { isChangeOrigin } from '@tiptap/extension-collaboration'
import type { Node as ProseMirrorNode } from '@tiptap/pm/model'
import { Plugin, PluginKey } from '@tiptap/pm/state'
import { Mapping, StepMap } from '@tiptap/pm/transform'
import { Decoration, DecorationSet } from '@tiptap/pm/view'
import { api } from '@/lib/api'
import type { Attachment } from '@/lib/types'

export interface UploadHandlers {
  pageId: string
  onUploaded: (attachment: Attachment) => void
  onError: (err: unknown) => void
}

type Meta = { add: { id: object; pos: number; label: string } } | { remove: object }
const key = new PluginKey<DecorationSet>('uploads')

function placeholderPos(editor: Editor, id: object): number | null {
  const found = key.getState(editor.state)?.find(undefined, undefined, (spec) => spec.id === id)
  return found?.length ? found[0]!.from : null
}

/** Attachment as editor content: an image node, or a link that carries the file name. */
export function attachmentContent(a: Attachment, inline = false): JSONContent {
  if (a.isImage) return { type: 'image', attrs: { src: a.url, alt: a.filename.replace(/\.[^.]+$/, '') } }
  const link: JSONContent = { type: 'text', text: a.filename, marks: [{ type: 'link', attrs: { href: a.url } }] }
  return inline ? link : { type: 'paragraph', content: [link] }
}

export function insertAttachments(editor: Editor, list: Attachment[], at?: number) {
  const pos = at ?? editor.state.selection.to
  const $pos = editor.state.doc.resolve(pos)
  const inline = $pos.parent.isTextblock && $pos.parent.content.size > 0
  const single = list.length === 1 && list[0] && !list[0].isImage && inline
  const content = single ? [attachmentContent(list[0]!, true)] : list.map((a) => attachmentContent(a))
  editor.chain().insertContentAt(pos, content).unsetMark('link').focus().run()
}

/** Uploads to the page and inserts the result where the upload started, even if text has moved since. */
export async function uploadFiles(editor: Editor, files: File[], at?: number) {
  const { pageId, onUploaded, onError } = editor.extensionManager.extensions.find((e) => e.name === 'uploads')!
    .options as UploadHandlers
  if (!files.length) return

  const id = {}
  const label = files.length === 1 ? `Uploading ${files[0]!.name || 'image'}…` : `Uploading ${files.length} files…`
  const add: Meta = { add: { id, pos: at ?? editor.state.selection.to, label } }
  editor.view.dispatch(editor.state.tr.setMeta(key, add))

  const results = await Promise.allSettled(files.map((f) => api.upload(f, pageId)))
  const done: Attachment[] = []
  for (const r of results) {
    if (r.status === 'fulfilled') done.push(r.value)
    else onError(r.reason)
  }
  done.forEach(onUploaded)

  if (editor.isDestroyed) return
  const pos = placeholderPos(editor, id)
  const remove: Meta = { remove: id }
  editor.view.dispatch(editor.state.tr.setMeta(key, remove))
  // The surrounding text was deleted meanwhile: keep the file in the attachments list only.
  if (pos !== null && done.length) insertAttachments(editor, done, pos)
}

export function pickFiles(editor: Editor, kind: 'image' | 'file') {
  const input = document.createElement('input')
  input.type = 'file'
  input.multiple = true
  if (kind === 'image') input.accept = 'image/*'
  input.onchange = () => void uploadFiles(editor, [...(input.files ?? [])])
  input.click()
}

/**
 * Position mapping based on what differs between two documents. Edits by others replace the whole document, so
 * the transaction's own mapping would count everything as deleted.
 */
function diffMapping(before: ProseMirrorNode, after: ProseMirrorNode): Mapping {
  const start = before.content.findDiffStart(after.content)
  const end = before.content.findDiffEnd(after.content)
  if (start === null || !end) return new Mapping()
  // With repeated characters the common start and end can overlap.
  const overlap = Math.max(0, start - Math.min(end.a, end.b))
  return new Mapping([new StepMap([start, end.a + overlap - start, end.b + overlap - start])])
}

/** Office apps put a rendered picture next to rich HTML; the HTML is what people mean to paste. */
function clipboardIsOnlyFiles(data: DataTransfer): boolean {
  if (!data.files.length) return false
  const html = data.getData('text/html')
  if (!html) return true
  const doc = new DOMParser().parseFromString(html, 'text/html')
  return !doc.body.textContent?.trim() && doc.querySelectorAll('img').length <= 1
}

export const Uploads = Extension.create<UploadHandlers>({
  name: 'uploads',

  addOptions() {
    return { pageId: '', onUploaded: () => {}, onError: () => {} }
  },

  addProseMirrorPlugins() {
    const { editor } = this
    return [
      new Plugin<DecorationSet>({
        key,
        state: {
          init: () => DecorationSet.empty,
          apply(tr, set) {
            const next = set.map(isChangeOrigin(tr) ? diffMapping(tr.before, tr.doc) : tr.mapping, tr.doc)
            const meta = tr.getMeta(key) as Meta | undefined
            if (!meta) return next
            if ('remove' in meta) return next.remove(next.find(undefined, undefined, (s) => s.id === meta.remove))
            const el = document.createElement('span')
            el.className = 'upload-placeholder'
            el.setAttribute('role', 'status')
            el.textContent = meta.add.label
            return next.add(tr.doc, [Decoration.widget(meta.add.pos, el, { id: meta.add.id })])
          },
        },
        props: {
          decorations: (state) => key.getState(state),
          handlePaste: (_view, event) => {
            const data = event.clipboardData
            if (!data || !clipboardIsOnlyFiles(data)) return false
            event.preventDefault()
            void uploadFiles(editor, [...data.files])
            return true
          },
          handleDrop: (view, event, _slice, moved) => {
            const files = [...(event.dataTransfer?.files ?? [])]
            if (moved || !files.length) return false
            event.preventDefault()
            const pos = view.posAtCoords({ left: event.clientX, top: event.clientY })?.pos
            void uploadFiles(editor, files, pos)
            return true
          },
        },
      }),
    ]
  },
})
