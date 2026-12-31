import type { Editor, Range } from '@tiptap/core'
import {
  Code,
  Heading1,
  Heading2,
  Heading3,
  Image,
  Info,
  Lightbulb,
  Link,
  List,
  ListChecks,
  ListOrdered,
  ListTree,
  Minus,
  OctagonAlert,
  Paperclip,
  Quote,
  Table,
  TriangleAlert,
  type LucideIcon,
} from 'lucide-react'
import type { CalloutVariant } from './nodes/Callout'
import { openLinkPicker } from './LinkButton'
import { pickFiles } from './uploads'

export interface BlockCommand {
  id: string
  title: string
  hint: string
  aliases: string[]
  icon: LucideIcon
  /** `range` is the typed trigger text to remove, when the command came from the quick menu. */
  run: (editor: Editor, range?: Range) => void
}

const start = (editor: Editor, range?: Range) => {
  const chain = editor.chain().focus()
  return range ? chain.deleteRange(range) : chain
}

const callout = (variant: CalloutVariant) => (editor: Editor, range?: Range) =>
  void start(editor, range).setCallout(variant).run()

export const BLOCK_COMMANDS: BlockCommand[] = [
  {
    id: 'children',
    title: 'Subpages',
    hint: 'Live list of pages below this one',
    aliases: ['children', 'subpages', 'index', 'toc'],
    icon: ListTree,
    run: (e, r) => void start(e, r).insertContent({ type: 'childrenBlock' }).run(),
  },
  {
    id: 'code',
    title: 'Code block',
    hint: 'Highlighted, with a copy button',
    aliases: ['code', 'codeblock', 'snippet', 'pre'],
    icon: Code,
    run: (e, r) => void start(e, r).setCodeBlock().run(),
  },
  { id: 'info', title: 'Info callout', hint: 'Background or context', aliases: ['info', 'callout', 'panel', 'note'], icon: Info, run: callout('info') },
  { id: 'tip', title: 'Tip callout', hint: 'A helpful suggestion', aliases: ['tip', 'callout', 'success'], icon: Lightbulb, run: callout('tip') },
  { id: 'warning', title: 'Warning callout', hint: 'Something to watch out for', aliases: ['warning', 'callout', 'caution'], icon: TriangleAlert, run: callout('warning') },
  { id: 'danger', title: 'Danger callout', hint: 'Risk of damage or data loss', aliases: ['danger', 'callout', 'error', 'critical'], icon: OctagonAlert, run: callout('danger') },
  {
    id: 'link',
    title: 'Link to page or URL',
    hint: 'Insert a permanent page link or web address',
    aliases: ['link', 'page', 'pagelink', 'url', 'href'],
    icon: Link,
    run: (e, r) => {
      // No focus() here: it runs a frame later and would pull focus back out of the picker.
      if (r) e.commands.deleteRange(r)
      openLinkPicker(e)
    },
  },
  {
    id: 'table',
    title: 'Table',
    hint: '3 × 3 with a header row',
    aliases: ['table', 'grid'],
    icon: Table,
    run: (e, r) => void start(e, r).insertTable({ rows: 3, cols: 3, withHeaderRow: true }).run(),
  },
  {
    id: 'image',
    title: 'Image',
    hint: 'Upload from your device',
    aliases: ['image', 'picture', 'photo', 'screenshot'],
    icon: Image,
    run: (e, r) => {
      start(e, r).run()
      pickFiles(e, 'image')
    },
  },
  {
    id: 'file',
    title: 'File attachment',
    hint: 'Upload and link a file',
    aliases: ['file', 'attachment', 'upload', 'pdf'],
    icon: Paperclip,
    run: (e, r) => {
      start(e, r).run()
      pickFiles(e, 'file')
    },
  },
  { id: 'h1', title: 'Heading 1', hint: 'Large section heading', aliases: ['h1', 'heading1', 'title'], icon: Heading1, run: (e, r) => void start(e, r).setHeading({ level: 1 }).run() },
  { id: 'h2', title: 'Heading 2', hint: 'Section heading', aliases: ['h2', 'heading2'], icon: Heading2, run: (e, r) => void start(e, r).setHeading({ level: 2 }).run() },
  { id: 'h3', title: 'Heading 3', hint: 'Subsection heading', aliases: ['h3', 'heading3'], icon: Heading3, run: (e, r) => void start(e, r).setHeading({ level: 3 }).run() },
  { id: 'bullet', title: 'Bullet list', hint: 'Unordered items', aliases: ['bullet', 'ul', 'list'], icon: List, run: (e, r) => void start(e, r).toggleBulletList().run() },
  { id: 'numbered', title: 'Numbered list', hint: 'Steps in order', aliases: ['numbered', 'ol', 'ordered', 'list'], icon: ListOrdered, run: (e, r) => void start(e, r).toggleOrderedList().run() },
  { id: 'todo', title: 'Checklist', hint: 'Items with checkboxes', aliases: ['todo', 'checklist', 'task', 'list'], icon: ListChecks, run: (e, r) => void start(e, r).toggleTaskList().run() },
  { id: 'quote', title: 'Quote', hint: 'Quoted passage', aliases: ['quote', 'blockquote'], icon: Quote, run: (e, r) => void start(e, r).toggleBlockquote().run() },
  { id: 'divider', title: 'Divider', hint: 'Horizontal line', aliases: ['divider', 'hr', 'line', 'rule'], icon: Minus, run: (e, r) => void start(e, r).setHorizontalRule().run() },
]

export function filterCommands(query: string): BlockCommand[] {
  const q = query.toLowerCase().replace(/\}$/, '')
  if (!q) return BLOCK_COMMANDS
  const score = (c: BlockCommand) => {
    if (c.id === q) return 0
    if (c.aliases.includes(q)) return 1
    if (c.aliases.some((a) => a.startsWith(q))) return 2
    return c.title.toLowerCase().includes(q) ? 3 : 9
  }
  return BLOCK_COMMANDS.map((c) => ({ c, s: score(c) }))
    .filter((x) => x.s < 9)
    .sort((a, b) => a.s - b.s)
    .map((x) => x.c)
}
