import { useEditorState, type Editor } from '@tiptap/react'
import { ExternalLink, Link as LinkIcon, Unlink } from 'lucide-react'
import { useEffect, useId, useRef, useState, type FormEvent, type KeyboardEvent } from 'react'
import { VisibilityGlyph } from '@/components/ui/Bits'
import { Button, IconButton } from '@/components/ui/Button'
import { Popover } from '@/components/ui/Menu'
import { api } from '@/lib/api'
import type { SearchResult } from '@/lib/types'
import { cx, openInNewTab, permalink } from '@/lib/utils'

const looksLikeUrl = (v: string) => /^([a-z][a-z0-9+.-]*:|\/|#)/i.test(v) || /^[^\s/]+\.[a-z]{2,}(\/|$|:|\?)/i.test(v)

const openers = new WeakMap<Editor, () => void>()

/** Opens the link picker of this editor's toolbar, e.g. from the quick menu. */
export function openLinkPicker(editor: Editor) {
  openers.get(editor)?.()
}

export function LinkButton({ editor }: { editor: Editor }) {
  const [open, setOpen] = useState(false)
  const anchor = useRef<HTMLButtonElement>(null)
  const active = useEditorState({ editor, selector: ({ editor: e }) => e.isActive('link') })
  useEffect(() => {
    openers.set(editor, () => setOpen(true))
    return () => void openers.delete(editor)
  }, [editor])
  return (
    <>
      <IconButton
        ref={anchor}
        label="Link"
        size="sm"
        active={active}
        onMouseDown={(e) => e.preventDefault()}
        onClick={() => setOpen((o) => !o)}
      >
        <LinkIcon size={15} />
      </IconButton>
      {open && (
        <Popover
          anchor={anchor}
          onClose={() => setOpen(false)}
          onEscape={() => editor.view.focus()}
          role="dialog" label="Edit link"
          className="w-80 p-2"
        >
          <LinkForm editor={editor} onDone={() => setOpen(false)} />
        </Popover>
      )}
    </>
  )
}

function LinkForm({ editor, onDone }: { editor: Editor; onDone: () => void }) {
  const [existing] = useState(() => (editor.getAttributes('link').href as string | undefined) ?? '')
  const [value, setValue] = useState(existing)
  const [pages, setPages] = useState<SearchResult[]>([])
  const [selected, setSelected] = useState(0)
  const [error, setError] = useState('')
  const listId = useId()
  const list = useRef<HTMLUListElement>(null)
  const query = value.trim()

  useEffect(() => {
    if (!query || looksLikeUrl(query)) return setPages([])
    const ctrl = new AbortController()
    const timer = setTimeout(() => {
      api.search(query, ctrl.signal).then(
        (r) => setPages(r.slice(0, 6)),
        () => {},
      )
    }, 180)
    return () => {
      clearTimeout(timer)
      ctrl.abort()
    }
  }, [query])

  useEffect(() => setSelected(0), [pages])

  useEffect(() => {
    list.current?.querySelector('[aria-selected="true"]')?.scrollIntoView({ block: 'nearest' })
  }, [selected, pages])

  const onKeyDown = (e: KeyboardEvent) => {
    if ((e.key !== 'ArrowDown' && e.key !== 'ArrowUp') || !pages.length) return
    e.preventDefault()
    const step = e.key === 'ArrowDown' ? 1 : -1
    setSelected((i) => (i + step + pages.length) % pages.length)
  }

  const apply = (href: string, label: string) => {
    const chain = editor.chain().focus()
    const ok =
      editor.state.selection.empty && !existing
        ? chain.insertContent({ type: 'text', text: label, marks: [{ type: 'link', attrs: { href } }] }).unsetMark('link').run()
        : chain.extendMarkRange('link').setLink({ href }).run()
    if (ok) {
      // Right away, so that the next keystroke already lands in the text.
      editor.view.focus()
      onDone()
    } else setError('That address can’t be used as a link.')
  }

  const submit = (e: FormEvent) => {
    e.preventDefault()
    e.stopPropagation()
    if (!query) return
    if (!looksLikeUrl(query)) {
      const page = pages[selected]
      if (page) apply(permalink(page.id), page.title)
      else setError('Enter a web address, or pick a page from the results.')
      return
    }
    if (/^(javascript|data|vbscript):/i.test(query)) return setError('That address can’t be used as a link.')
    const hasScheme = /^([a-z][a-z0-9+.-]*:(?!\d)|\/|#)/i.test(query)
    apply(hasScheme ? query : `https://${query}`, query)
  }

  return (
    <form onSubmit={submit}>
      <div className="flex gap-1.5">
        <input
          autoFocus
          className="field"
          aria-label="Web address or page title"
          placeholder="Paste a link or find a page"
          value={value}
          role="combobox"
          aria-expanded={pages.length > 0}
          aria-controls={listId}
          aria-activedescendant={pages[selected] ? `${listId}-${selected}` : undefined}
          onKeyDown={onKeyDown}
          onChange={(e) => {
            setValue(e.target.value)
            setError('')
          }}
        />
        <Button type="submit" variant="primary">
          Apply
        </Button>
      </div>
      {error && (
        <p role="alert" className="mt-1.5 px-1 text-[13px] text-danger">
          {error}
        </p>
      )}
      {pages.length > 0 && (
        <ul ref={list} id={listId} role="listbox" aria-label="Pages" className="mt-1.5">
          {pages.map((p, i) => (
            <li key={p.id} role="presentation">
              <button
                type="button"
                id={`${listId}-${i}`}
                role="option"
                tabIndex={-1}
                aria-selected={i === selected}
                onMouseMove={() => setSelected(i)}
                onMouseDown={(e) => e.preventDefault()}
                onClick={() => apply(permalink(p.id), p.title)}
                className={cx('flex w-full items-center gap-2 rounded-md px-2 py-1.5 text-left', i === selected && 'bg-accent-soft')}
              >
                <span className="min-w-0 flex-1 truncate">{p.title}</span>
                <VisibilityGlyph value={p.visibility} />
                <span className="max-w-24 truncate text-xs text-faint">{p.spaceName}</span>
              </button>
            </li>
          ))}
        </ul>
      )}
      {existing && (
        <div className="mt-1.5 flex gap-1 border-t pt-1.5">
          <Button size="sm" variant="ghost" onClick={() => openInNewTab(existing)}>
            <ExternalLink size={13} /> Open
          </Button>
          <Button
            size="sm"
            variant="ghost"
            onClick={() => {
              editor.chain().focus().extendMarkRange('link').unsetLink().run()
              onDone()
            }}
          >
            <Unlink size={13} /> Remove link
          </Button>
        </div>
      )}
    </form>
  )
}
