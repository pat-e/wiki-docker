import { useEffect, useRef, useState, type FormEvent } from 'react'
import { useNavigate } from 'react-router-dom'
import { useApp } from '@/context/AppContext'
import { useWiki } from '@/context/WikiContext'
import { api, errorMessage } from '@/lib/api'
import { scratchpadContent } from '@/lib/scratchpad'
import type { Visibility } from '@/lib/types'
import { pageHref } from '@/lib/utils'
import { VISIBILITY, VISIBILITY_ORDER } from '@/lib/visibility'
import { Button } from '../ui/Button'
import { Field, FormError } from '../ui/Field'
import { Modal } from '../ui/Modal'
import { ParentSelect } from './ParentSelect'

interface Props {
  spaceId?: string
  parentId: string | null
  onClose: () => void
  scratchpad?: { content: string; clear: () => Promise<void> }
}

export function NewPageModal({ spaceId, parentId, onClose, scratchpad }: Props) {
  const { settings } = useApp()
  const { spaces, currentSpace, refresh } = useWiki()
  const navigate = useNavigate()
  const [title, setTitle] = useState(() => scratchpad ? scratchpad.content.split('\n', 1)[0].trim() || 'Quick note' : '')
  const [clearAfterSave, setClearAfterSave] = useState(true)
  const [target, setTarget] = useState({ spaceId: spaceId ?? currentSpace?.id ?? '', parentId })
  const [visibility, setVisibility] = useState<Visibility>(settings.defaultVisibility)
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)
  const form = useRef<HTMLFormElement>(null)

  // The dialog opens after React's autoFocus has run and picks its close button; typing should start in the title.
  useEffect(() => form.current?.querySelector('input')?.focus(), [])

  const submit = async (e: FormEvent) => {
    e.preventDefault()
    if (busy) return
    setBusy(true)
    setError('')
    try {
      const page = await api.createPage({
        ...target,
        title: title.trim(),
        visibility,
        ...(scratchpad && scratchpadContent(scratchpad.content)),
      })
      if (scratchpad && clearAfterSave) await scratchpad.clear()
      onClose()
      navigate(pageHref(page.spaceSlug, page.slug), scratchpad ? {} : { state: { edit: true } })
      refresh()
    } catch (err) {
      setError(errorMessage(err))
      setBusy(false)
    }
  }

  return (
    <Modal title={scratchpad ? 'Save as wiki page' : 'New page'} onClose={() => !busy && onClose()}>
      <form ref={form} onSubmit={submit} className="space-y-4">
        <Field label="Title" value={title} onChange={(e) => setTitle(e.target.value)} required />
        <ParentSelect
          showParent
          spaces={spaces ?? []}
          spaceId={target.spaceId}
          parentId={target.parentId}
          onChange={(s, p) => setTarget({ spaceId: s, parentId: p })}
        />
        <div>
          <label htmlFor="new-page-visibility" className="mb-1 block text-[13px] font-medium">
            Who can view
          </label>
          <select
            id="new-page-visibility"
            className="field"
            value={visibility}
            onChange={(e) => setVisibility(e.target.value as Visibility)}
          >
            {VISIBILITY_ORDER.map((v) => (
              <option key={v} value={v}>
                {VISIBILITY[v].label} – {VISIBILITY[v].hint}
              </option>
            ))}
          </select>
        </div>
        {scratchpad && (
          <label className="flex items-center gap-2">
            <input type="checkbox" checked={clearAfterSave} onChange={(e) => setClearAfterSave(e.target.checked)} />
            Clear scratchpad after saving
          </label>
        )}
        <FormError>{error}</FormError>
        <div className="flex justify-end gap-2">
          <Button onClick={onClose} disabled={busy}>Cancel</Button>
          <Button type="submit" variant="primary" loading={busy} disabled={!target.spaceId || !title.trim()}>
            Create page
          </Button>
        </div>
      </form>
    </Modal>
  )
}
