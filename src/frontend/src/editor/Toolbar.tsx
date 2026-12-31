import { useEditorState, type Editor } from '@tiptap/react'
import {
  Bold,
  ChevronDown,
  Code,
  Columns3,
  Highlighter,
  Image,
  Info,
  Italic,
  List,
  ListChecks,
  ListOrdered,
  ListTree,
  Minus,
  Paperclip,
  Quote,
  Redo2,
  Rows3,
  SquareCode,
  Strikethrough,
  Table,
  TableProperties,
  Trash2,
  Underline,
  Undo2,
} from 'lucide-react'
import type { ReactNode } from 'react'
import { IconButton } from '@/components/ui/Button'
import { Menu, MenuItem, MenuSeparator } from '@/components/ui/Menu'
import { modKey } from '@/lib/utils'
import { LinkButton } from './LinkButton'
import { CALLOUTS } from './nodes/Callout'
import { pickFiles } from './uploads'

const HEADINGS = [1, 2, 3, 4] as const

function Tool({
  label,
  active,
  disabled,
  onClick,
  children,
}: {
  label: string
  active?: boolean
  disabled?: boolean
  onClick: () => void
  children: ReactNode
}) {
  return (
    <IconButton label={label} active={active} disabled={disabled} size="sm" onMouseDown={(e) => e.preventDefault()} onClick={onClick}>
      {children}
    </IconButton>
  )
}

const Divider = () => <span aria-hidden className="mx-1 h-5 w-px shrink-0 bg-line" />

const dropdownClass =
  'inline-flex h-7 items-center gap-1 rounded-md px-1.5 text-[13px] text-muted hover:bg-sunken hover:text-ink'

export function Toolbar({ editor }: { editor: Editor }) {
  const s = useEditorState({
    editor,
    selector: ({ editor: e }) => ({
      heading: HEADINGS.find((level) => e.isActive('heading', { level })) ?? null,
      bold: e.isActive('bold'),
      italic: e.isActive('italic'),
      underline: e.isActive('underline'),
      strike: e.isActive('strike'),
      code: e.isActive('code'),
      highlight: e.isActive('highlight'),
      bullet: e.isActive('bulletList'),
      ordered: e.isActive('orderedList'),
      task: e.isActive('taskList'),
      quote: e.isActive('blockquote'),
      codeBlock: e.isActive('codeBlock'),
      callout: e.isActive('callout') ? (e.getAttributes('callout').variant as string) : null,
      table: e.isActive('table'),
      canUndo: e.can().undo(),
      canRedo: e.can().redo(),
    }),
  })
  const cmd = () => editor.chain().focus()

  return (
    <div role="toolbar" aria-label="Formatting" className="flex flex-col">
      <div className="flex items-center gap-px max-sm:overflow-x-auto sm:flex-wrap">
        <Tool label={`Undo (${modKey}+Z)`} disabled={!s.canUndo} onClick={() => cmd().undo().run()}>
          <Undo2 size={15} />
        </Tool>
        <Tool label={`Redo (${modKey}+Shift+Z)`} disabled={!s.canRedo} onClick={() => cmd().redo().run()}>
          <Redo2 size={15} />
        </Tool>
        <Divider />
        <Menu
          label="Text style"
          align="start"
          className="min-w-44"
          trigger={(p) => (
            <button type="button" {...p} className={`${dropdownClass} w-28 justify-between`}>
              {s.heading ? `Heading ${s.heading}` : 'Text'} <ChevronDown size={13} />
            </button>
          )}
        >
          {(close) => (
            <>
              <MenuItem
                checked={!s.heading}
                onSelect={() => {
                  close()
                  cmd().setParagraph().run()
                }}
              >
                Text
              </MenuItem>
              {HEADINGS.map((level) => (
                <MenuItem
                  key={level}
                  checked={s.heading === level}
                  onSelect={() => {
                    close()
                    cmd().setHeading({ level }).run()
                  }}
                >
                  <span className="font-semibold" style={{ fontSize: `${1.3 - level * 0.1}rem` }}>
                    Heading {level}
                  </span>
                </MenuItem>
              ))}
            </>
          )}
        </Menu>
        <Divider />
        <Tool label={`Bold (${modKey}+B)`} active={s.bold} onClick={() => cmd().toggleBold().run()}>
          <Bold size={15} />
        </Tool>
        <Tool label={`Italic (${modKey}+I)`} active={s.italic} onClick={() => cmd().toggleItalic().run()}>
          <Italic size={15} />
        </Tool>
        <Tool label={`Underline (${modKey}+U)`} active={s.underline} onClick={() => cmd().toggleUnderline().run()}>
          <Underline size={15} />
        </Tool>
        <Tool label="Strikethrough" active={s.strike} onClick={() => cmd().toggleStrike().run()}>
          <Strikethrough size={15} />
        </Tool>
        <Tool label={`Inline code (${modKey}+E)`} active={s.code} onClick={() => cmd().toggleCode().run()}>
          <Code size={15} />
        </Tool>
        <Tool label="Highlight" active={s.highlight} onClick={() => cmd().toggleHighlight().run()}>
          <Highlighter size={15} />
        </Tool>
        <LinkButton editor={editor} />
        <Divider />
        <Tool label="Bullet list" active={s.bullet} onClick={() => cmd().toggleBulletList().run()}>
          <List size={15} />
        </Tool>
        <Tool label="Numbered list" active={s.ordered} onClick={() => cmd().toggleOrderedList().run()}>
          <ListOrdered size={15} />
        </Tool>
        <Tool label="Checklist" active={s.task} onClick={() => cmd().toggleTaskList().run()}>
          <ListChecks size={15} />
        </Tool>
        <Tool label="Quote" active={s.quote} onClick={() => cmd().toggleBlockquote().run()}>
          <Quote size={15} />
        </Tool>
        <Tool label="Divider" onClick={() => cmd().setHorizontalRule().run()}>
          <Minus size={15} />
        </Tool>
        <Divider />
        <Tool label="Code block" active={s.codeBlock} onClick={() => cmd().toggleCodeBlock().run()}>
          <SquareCode size={15} />
        </Tool>
        <Menu
          label="Callout"
          align="start"
          className="min-w-44"
          trigger={(p) => (
            <button
              type="button"
              {...p}
              title="Callout"
              aria-label="Callout"
              className={`${dropdownClass} ${s.callout ? 'bg-accent-soft text-accent' : ''}`}
            >
              <Info size={15} /> <ChevronDown size={12} />
            </button>
          )}
        >
          {(close) => (
            <>
              {CALLOUTS.map((c) => (
                <MenuItem
                  key={c.id}
                  icon={<c.icon size={15} />}
                  checked={s.callout === c.id}
                  onSelect={() => {
                    close()
                    cmd().setCallout(c.id).run()
                  }}
                >
                  {c.label}
                </MenuItem>
              ))}
              {s.callout && (
                <>
                  <MenuSeparator />
                  <MenuItem
                    icon={<Trash2 size={15} />}
                    onSelect={() => {
                      close()
                      cmd().unsetCallout().run()
                    }}
                  >
                    Remove callout
                  </MenuItem>
                </>
              )}
            </>
          )}
        </Menu>
        <Tool
          label="Table"
          active={s.table}
          disabled={s.table}
          onClick={() => cmd().insertTable({ rows: 3, cols: 3, withHeaderRow: true }).run()}
        >
          <Table size={15} />
        </Tool>
        <Tool label="Upload image" onClick={() => pickFiles(editor, 'image')}>
          <Image size={15} />
        </Tool>
        <Tool label="Attach file" onClick={() => pickFiles(editor, 'file')}>
          <Paperclip size={15} />
        </Tool>
        <Tool label="Subpages list" onClick={() => cmd().insertContent({ type: 'childrenBlock' }).run()}>
          <ListTree size={15} />
        </Tool>
      </div>
      {s.table && <TableControls editor={editor} />}
    </div>
  )
}

function TableControls({ editor }: { editor: Editor }) {
  const cmd = () => editor.chain().focus()
  const item = (label: string, run: () => void, danger?: boolean) => (
    <button
      type="button"
      onMouseDown={(e) => e.preventDefault()}
      onClick={run}
      className={`h-6 rounded px-1.5 text-[13px] hover:bg-sunken ${danger ? 'text-danger' : 'text-muted hover:text-ink'}`}
    >
      {label}
    </button>
  )
  return (
    <div role="group" aria-label="Table" className="mt-1 flex flex-wrap items-center gap-x-1 border-t pt-1">
      <Rows3 size={14} className="mx-1 text-faint" aria-label="Rows" />
      {item('Add above', () => cmd().addRowBefore().run())}
      {item('Add below', () => cmd().addRowAfter().run())}
      {item('Delete row', () => cmd().deleteRow().run())}
      <Divider />
      <Columns3 size={14} className="mx-1 text-faint" aria-label="Columns" />
      {item('Add left', () => cmd().addColumnBefore().run())}
      {item('Add right', () => cmd().addColumnAfter().run())}
      {item('Delete column', () => cmd().deleteColumn().run())}
      <Divider />
      <TableProperties size={14} className="mx-1 text-faint" aria-label="Table" />
      {item('Header row', () => cmd().toggleHeaderRow().run())}
      {item('Merge or split', () => cmd().mergeOrSplit().run())}
      {item('Delete table', () => cmd().deleteTable().run(), true)}
    </div>
  )
}
