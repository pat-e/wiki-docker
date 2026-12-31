import { FileSearch, LoaderCircle, Search } from 'lucide-react'
import { useEffect, useRef, useState, type KeyboardEvent, type ReactNode } from 'react'
import { useNavigate } from 'react-router-dom'
import { api, errorMessage } from '@/lib/api'
import type { SearchResult } from '@/lib/types'
import { cx, pageHref } from '@/lib/utils'
import { Kbd, VisibilityGlyph } from '../ui/Bits'
import { Modal } from '../ui/Modal'

const DEBOUNCE = 180

/**
 * Snippets are raw page text with <mark> around matches. Only that tag is interpreted;
 * everything else stays a text node, so page content can never become markup here.
 */
function Snippet({ text }: { text: string }) {
  const out: ReactNode[] = []
  let marked = false
  text.split(/(<\/?mark>)/).forEach((part, i) => {
    if (part === '<mark>') marked = true
    else if (part === '</mark>') marked = false
    else if (part) {
      out.push(
        marked ? (
          <mark key={i} className="rounded-xs bg-(--mark) text-inherit">
            {part}
          </mark>
        ) : (
          part
        ),
      )
    }
  })
  return <>{out}</>
}

export function SearchModal({ onClose }: { onClose: () => void }) {
  const navigate = useNavigate()
  const [query, setQuery] = useState('')
  const [results, setResults] = useState<SearchResult[] | null>(null)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const [selected, setSelected] = useState(0)
  const list = useRef<HTMLUListElement>(null)
  const q = query.trim()

  useEffect(() => {
    if (!q) {
      setResults(null)
      setBusy(false)
      setError('')
      return
    }
    const ctrl = new AbortController()
    setBusy(true)
    const timer = setTimeout(() => {
      api.search(q, ctrl.signal).then(
        (r) => {
          setResults(r)
          setSelected(0)
          setError('')
          setBusy(false)
        },
        (err) => {
          if (ctrl.signal.aborted) return
          setError(errorMessage(err))
          setBusy(false)
        },
      )
    }, DEBOUNCE)
    return () => {
      clearTimeout(timer)
      ctrl.abort()
    }
  }, [q])

  useEffect(() => {
    list.current?.children[selected]?.scrollIntoView({ block: 'nearest' })
  }, [selected])

  const open = (r: SearchResult) => {
    onClose()
    navigate(pageHref(r.spaceSlug, r.slug))
  }

  const onKeyDown = (e: KeyboardEvent) => {
    if (e.nativeEvent.isComposing || !results?.length) return
    if (e.key === 'ArrowDown' || e.key === 'ArrowUp') {
      e.preventDefault()
      setSelected((s) => (s + (e.key === 'ArrowDown' ? 1 : -1) + results.length) % results.length)
    } else if (e.key === 'Enter') {
      e.preventDefault()
      const hit = results[selected]
      if (hit) open(hit)
    }
  }

  return (
    <Modal title="Search" onClose={onClose} width="max-w-2xl" bare>
      <div className="sticky top-0 z-10 flex items-center gap-3 border-b bg-raised px-4">
        {busy ? (
          <LoaderCircle size={17} className="shrink-0 animate-spin text-faint" />
        ) : (
          <Search size={17} className="shrink-0 text-faint" />
        )}
        <input
          autoFocus
          type="text"
          role="combobox"
          aria-expanded={!!results?.length}
          aria-controls="search-results"
          aria-activedescendant={results?.[selected] ? `search-${results[selected].id}` : undefined}
          aria-label="Search pages"
          placeholder="Search pages"
          value={query}
          onChange={(e) => setQuery(e.target.value)}
          onKeyDown={onKeyDown}
          className="h-13 min-w-0 flex-1 bg-transparent text-base outline-none placeholder:text-faint"
        />
        <Kbd>Esc</Kbd>
      </div>

      {error ? (
        <p role="alert" className="px-5 py-8 text-center text-danger">
          {error}
        </p>
      ) : !results ? (
        <p className="px-5 py-8 text-center text-muted">Search titles and page text across every space you can read.</p>
      ) : results.length === 0 ? (
        <div className="px-5 py-10 text-center text-muted">
          <FileSearch size={22} className="mx-auto mb-2 text-faint" />
          Nothing matches “{q}”.
        </div>
      ) : (
        <ul id="search-results" role="listbox" aria-label="Results" ref={list} className={cx('p-2', busy && 'opacity-60')}>
          {results.map((r, i) => (
            <li
              key={r.id}
              id={`search-${r.id}`}
              role="option"
              aria-selected={i === selected}
              onMouseMove={() => setSelected(i)}
              onClick={() => open(r)}
              className={cx('cursor-pointer rounded-md px-3 py-2', i === selected && 'bg-accent-soft')}
            >
              <div className="flex items-center gap-2">
                <span className="min-w-0 truncate font-medium">{r.title}</span>
                <VisibilityGlyph value={r.visibility} />
                <span className="ml-auto max-w-40 shrink-0 truncate text-xs text-muted">
                  {r.spaceIcon} {r.spaceName}
                </span>
              </div>
              {r.snippet && (
                <p className="mt-0.5 line-clamp-2 text-[13px] text-muted">
                  <Snippet text={r.snippet} />
                </p>
              )}
            </li>
          ))}
        </ul>
      )}
    </Modal>
  )
}
