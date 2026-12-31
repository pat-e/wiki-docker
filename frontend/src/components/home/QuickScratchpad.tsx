import { FilePlus2 } from 'lucide-react'
import { useCallback, useEffect, useRef, useState } from 'react'
import { useWiki } from '@/context/WikiContext'
import { api, errorMessage } from '@/lib/api'
import { NewPageModal } from '../page/NewPageModal'
import { Skeleton } from '../ui/Bits'
import { Button } from '../ui/Button'
import { useFeedback } from '../ui/Feedback'
import { FormError } from '../ui/Field'

// A quick switch away and back should wait for the outgoing widget's final save.
let pending = Promise.resolve()

export function QuickScratchpad() {
  const { spaces } = useWiki()
  const { confirm, toastError } = useFeedback()
  const [content, setContent] = useState<string | null>(null)
  const [status, setStatus] = useState('')
  const [error, setError] = useState('')
  const [tooLarge, setTooLarge] = useState(false)
  const [creating, setCreating] = useState(false)
  const draft = useRef<string | null>(null)
  const timer = useRef<number | undefined>(undefined)
  const version = useRef(0)

  const flush = useCallback(() => {
    window.clearTimeout(timer.current)
    const value = draft.current
    if (value === null) return pending
    const savedVersion = version.current
    draft.current = null
    setStatus('Saving…')
    pending = pending.then(async () => {
      try {
        await api.saveScratchpad(value)
        if (savedVersion === version.current) setStatus('Saved')
      } catch (err) {
        if (savedVersion === version.current) {
          draft.current = value
          setStatus('Unsaved')
          toastError(err)
        }
      }
    })
    return pending
  }, [toastError])

  useEffect(() => {
    let stale = false
    pending.then(() => api.scratchpad()).then(
      (pad) => !stale && setContent(pad.content),
      (err) => !stale && setError(errorMessage(err)),
    )
    const onVisibility = () => {
      if (document.hidden) void flush()
    }
    document.addEventListener('visibilitychange', onVisibility)
    return () => {
      stale = true
      document.removeEventListener('visibilitychange', onVisibility)
      void flush()
    }
  }, [flush])

  function change(value: string) {
    version.current++
    setContent(value)
    window.clearTimeout(timer.current)
    const overLimit = new Blob([value]).size > 200 * 1024
    setTooLarge(overLimit)
    draft.current = overLimit ? null : value
    if (overLimit) {
      setStatus('Unsaved')
      return
    }
    setStatus('Saving…')
    timer.current = window.setTimeout(flush, 600)
  }

  const clear = () => {
    change('')
    return flush()
  }

  if (error) return <FormError>{error}</FormError>
  if (content === null) return <Skeleton className="h-52" />

  return (
    <>
      <textarea
        aria-label="Quick scratchpad"
        className="field block min-h-32 resize-y leading-relaxed"
        rows={9}
        placeholder="Write a private note…"
        value={content}
        onChange={(e) => change(e.target.value)}
        onBlur={() => void flush()}
      />
      {tooLarge && <FormError>Note exceeds 200 KiB. Shorten it to resume autosaving.</FormError>}
      <div className="mt-2 flex flex-wrap items-center justify-end gap-2">
        <span role="status" className="mr-auto text-xs text-muted">
          {status === 'Unsaved' && !tooLarge ? (
            <button className="text-danger underline" onClick={() => void flush()}>Retry save</button>
          ) : status || 'Only you'}
        </span>
        <Button
          variant="ghost"
          size="sm"
          disabled={!content}
          onClick={async () => {
            if (await confirm({
              title: 'Clear scratchpad?',
              body: 'This will erase your note on all devices.',
              confirmLabel: 'Clear',
              danger: true,
            })) await clear()
          }}
        >
          Clear
        </Button>
        <Button
          variant="primary"
          size="sm"
          disabled={!content.trim() || !spaces?.length}
          onClick={() => setCreating(true)}
        >
          <FilePlus2 size={14} /> Save as wiki page
        </Button>
      </div>
      {creating && (
        <NewPageModal parentId={null} onClose={() => setCreating(false)} scratchpad={{ content, clear }} />
      )}
    </>
  )
}
