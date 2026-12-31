import { useEditorState, type Editor } from '@tiptap/react'
import { ExternalLink, Link as LinkIcon, Unlink } from 'lucide-react'
import { useEffect, useRef, useState, type FormEvent } from 'react'
import { VisibilityGlyph } from '@/components/ui/Bits'
import { Button, IconButton } from '@/components/ui/Button'
import { Popover } from '@/components/ui/Menu'
import { api } from '@/lib/api'
import type { SearchResult } from '@/lib/types'
import { openInNewTab, permalink } from '@/lib/utils'

const looksLikeUrl = (v: string) => /^([a-z][a-z0-9+.-]*:|\/|#)/i.test(v) || /^[^\s/]+\.[a-z]{2,}(\/|$|:|\?)/i.test(v)

export function LinkButton({ editor }: { editor: Editor }) {
  const [open, setOpen] = useState(false)
  const anchor = useRef<HTMLButtonElement>(null)
  const active = useEditorState({ editor, selector: ({ editor: e }) => e.isActive('link') })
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
        <Popover anchor={anchor} onClose={() => setOpen(false)} role="dialog" label="Edit link" className="w-80 p-2">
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
  const [error, setError] = useState('')
  const query = value.trim()

  useEffect(() => {
    if (query.length < 2 || looksLikeUrl(query)) return setPages([])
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

  const apply = (href: string, label: string) => {
    const chain = editor.chain().focus()
    const ok =
      editor.state.selection.empty && !existing
        ? chain.insertContent({ type: 'text', text: label, marks: [{ type: 'link', attrs: { href } }] }).unsetMark('link').run()
        : chain.extendMarkRange('link').setLink({ href }).run()
    if (ok) onDone()
    else setError('That address can’t be used as a link.')
  }

  const submit = (e: FormEvent) => {
    e.preventDefault()
    e.stopPropagation()
    if (!query) return
    if (!looksLikeUrl(query)) {
      if (pages[0]) apply(permalink(pages[0].id), pages[0].title)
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
        <ul className="mt-1.5">
          {pages.map((p) => (
            <li key={p.id}>
              <button
                type="button"
                onClick={() => apply(permalink(p.id), p.title)}
                className="flex w-full items-center gap-2 rounded-md px-2 py-1.5 text-left hover:bg-sunken"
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
