import { Extension, getSchema, type Extensions } from '@tiptap/core'
import Collaboration, { isChangeOrigin } from '@tiptap/extension-collaboration'
import CollaborationCursor from '@tiptap/extension-collaboration-cursor'
import Highlight from '@tiptap/extension-highlight'
import Link from '@tiptap/extension-link'
import Placeholder from '@tiptap/extension-placeholder'
import Table from '@tiptap/extension-table'
import TableCell from '@tiptap/extension-table-cell'
import TableHeader from '@tiptap/extension-table-header'
import TableRow from '@tiptap/extension-table-row'
import TaskItem from '@tiptap/extension-task-item'
import TaskList from '@tiptap/extension-task-list'
import Underline from '@tiptap/extension-underline'
import { Plugin, TextSelection } from '@tiptap/pm/state'
import StarterKit from '@tiptap/starter-kit'
import type { Awareness } from 'y-protocols/awareness'
import type * as Y from 'yjs'
import { Callout } from './nodes/Callout'
import { ChildrenBlock } from './nodes/ChildrenBlock'
import { CodeBlockWithCopy } from './nodes/CodeBlock'
import { ResizableImage } from './nodes/ResizableImage'
import { normalizeConfluenceCode } from './paste'
import { SlashCommands, type SlashStore } from './slash'
import { Uploads, type UploadHandlers } from './uploads'

/** Everything that defines the document format. Reader and editor must share this list. */
const schemaExtensions: Extensions = [
  // Undo comes from the Collaboration extension, which leaves other people's edits alone.
  StarterKit.configure({ history: false, codeBlock: false, dropcursor: { width: 2, color: 'var(--accent)' } }),
  Underline,
  Highlight,
  Link.configure({
    openOnClick: false,
    autolink: true,
    defaultProtocol: 'https',
    HTMLAttributes: { target: null, rel: 'noopener noreferrer' },
  }),
  TaskList,
  TaskItem.configure({ nested: true }),
  Table.configure({ resizable: true, renderWrapper: true }),
  TableRow,
  TableHeader,
  TableCell,
  CodeBlockWithCopy,
  ResizableImage,
  Callout,
  ChildrenBlock,
]

/** Keeps a line to type on below blocks that end the page (tables, code, images, subpage lists). */
const LastLine = Extension.create({
  name: 'lastLine',
  addProseMirrorPlugins() {
    const needsLine = (type?: string) => !!type && !['paragraph', 'heading', 'bulletList', 'orderedList', 'taskList'].includes(type)
    return [
      new Plugin({
        appendTransaction: (transactions, _old, state) => {
          // Only follow real edits; otherwise merely clicking into a page would mark it as changed.
          // Edits by others already come with the line that their editor added.
          if (!transactions.some((t) => t.docChanged && !isChangeOrigin(t)) || !needsLine(state.doc.lastChild?.type.name)) return null
          return state.tr.insert(state.doc.content.size, state.schema.nodes.paragraph!.create())
        },
        props: {
          handleClick: (view, _pos, event) => {
            const last = view.dom.lastElementChild
            if (event.target !== view.dom || !last || event.clientY <= last.getBoundingClientRect().bottom) return false
            const { doc, schema, tr } = view.state
            if (needsLine(doc.lastChild?.type.name)) tr.insert(doc.content.size, schema.nodes.paragraph!.create())
            view.dispatch(tr.setSelection(TextSelection.atEnd(tr.doc)).scrollIntoView())
            return true
          },
        },
      }),
    ]
  },
})

/**
 * Changes made by others (and undo) arrive as one replacement of the whole document. The autolinker takes that
 * for typing and would turn plain text into links.
 */
const RemoteChanges = Extension.create({
  name: 'remoteChanges',
  addProseMirrorPlugins() {
    return [
      new Plugin({
        filterTransaction: (tr) => {
          if (isChangeOrigin(tr)) tr.setMeta('preventAutolink', true)
          return true
        },
      }),
    ]
  },
})

export const viewerExtensions = schemaExtensions
export const documentSchema = getSchema(schemaExtensions)

export interface CollabOptions {
  ydoc: Y.Doc
  awareness: Awareness
  user: { name: string; color: string }
}

/** Colours come from other clients and end up in style attributes. */
const safeColor = (color: unknown) => (typeof color === 'string' && /^#[0-9a-f]{6}$/i.test(color) ? color : '#6e7789')

function renderCaret(user: { name?: unknown; color?: unknown }) {
  const caret = document.createElement('span')
  caret.className = 'collaboration-cursor__caret'
  caret.style.setProperty('--user', safeColor(user.color))
  const label = document.createElement('span')
  label.className = 'collaboration-cursor__label'
  label.textContent = String(user.name || 'Someone')
  // Without text next to it, browsers get stuck when one's own cursor is at the same position (End key).
  caret.append('\u2060', label, '\u2060')
  return caret
}

export function editorExtensions(uploads: UploadHandlers, store: SlashStore, collab: CollabOptions): Extensions {
  return [
    ...schemaExtensions,
    Placeholder.configure({
      showOnlyCurrent: true,
      placeholder: ({ node }) =>
        node.type.name === 'heading' ? `Heading ${node.attrs.level}` : 'Write something, or type / or { to insert a block',
    }),
    LastLine,
    RemoteChanges,
    Collaboration.configure({ document: collab.ydoc }),
    CollaborationCursor.configure({
      provider: { awareness: collab.awareness },
      user: collab.user,
      render: renderCaret,
      selectionRender: (user: { color?: unknown }) => ({
        class: 'collaboration-cursor__selection',
        style: `--user: ${safeColor(user.color)}`,
      }),
    }),
    Uploads.configure(uploads),
    SlashCommands.configure({ store }),
  ]
}

export function cleanPastedHTML(html: string): string {
  if (!/font-weight:\s*normal|syntaxhighlighter|codeContent|wysiwyg-macro|code-?block|class\s*=\s*["']code["']/i.test(html)) return html
  const doc = new DOMParser().parseFromString(html, 'text/html')
  normalizeConfluenceCode(doc)
  // Google Docs wraps every paste in a <b style="font-weight:normal">, which would turn it all bold.
  doc.querySelectorAll('b').forEach((b) => {
    if (b.style.fontWeight === 'normal') b.replaceWith(...b.childNodes)
  })
  return doc.body.innerHTML
}
