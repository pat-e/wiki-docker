import { Download, Trash2 } from 'lucide-react'
import { useState, type FormEvent } from 'react'
import { useNavigate } from 'react-router-dom'
import { useApp } from '@/context/AppContext'
import { useWiki } from '@/context/WikiContext'
import { api, errorMessage, exportUrl } from '@/lib/api'
import type { Space } from '@/lib/types'
import { cx, spaceHref } from '@/lib/utils'
import { Button } from '../ui/Button'
import { useFeedback } from '../ui/Feedback'
import { Field, FormError } from '../ui/Field'
import { Modal } from '../ui/Modal'

const ICONS = ['📚', '📘', '📝', '🏠', '💼', '🛠️', '💻', '🖥️', '🗄️', '🌐', '🔐', '🧪', '🎬', '🍳', '💡', '🚀']

export function SpaceModal({ space, onClose }: { space?: Space; onClose: () => void }) {
  const { user } = useApp()
  const { refresh } = useWiki()
  const { toast, confirm } = useFeedback()
  const navigate = useNavigate()
  const [name, setName] = useState(space?.name ?? '')
  const [icon, setIcon] = useState(space?.icon ?? '📚')
  const [description, setDescription] = useState(space?.description ?? '')
  const [error, setError] = useState('')
  const canDelete = user?.role === 'admin' || (!!user && space?.createdBy === user.id)
  const [busy, setBusy] = useState(false)

  const submit = async (e: FormEvent) => {
    e.preventDefault()
    setBusy(true)
    setError('')
    try {
      const body = { name, icon, description }
      const saved = space ? await api.updateSpace(space.id, body) : await api.createSpace(body)
      refresh()
      onClose()
      if (space) toast('Space updated')
      else navigate(spaceHref(saved.slug))
    } catch (err) {
      setError(errorMessage(err))
      setBusy(false)
    }
  }

  const remove = async () => {
    if (!space) return
    const count = space.pageCount ?? 0
    const ok = await confirm({
      title: `Delete ${space.name}?`,
      body: `This permanently deletes the space with ${count === 1 ? 'its page' : `all ${count} pages`}, including attachments, version history and deleted pages in the recycle bin. Export the space first if you may need it.`,
      confirmLabel: 'Delete space',
      danger: true,
      requireText: space.name,
    })
    if (!ok) return
    try {
      await api.deleteSpace(space.id)
      navigate('/')
      refresh()
      onClose()
      toast(`Deleted ${space.name}`)
    } catch (err) {
      setError(errorMessage(err))
    }
  }

  return (
    <Modal title={space ? 'Space settings' : 'New space'} onClose={onClose}>
      <form onSubmit={submit} className="space-y-4">
        <div className="flex gap-3">
          <div className="w-16 shrink-0">
            <Field label="Icon" value={icon} onChange={(e) => setIcon(e.target.value)} maxLength={8} required />
          </div>
          <div className="flex-1">
            <Field label="Name" value={name} onChange={(e) => setName(e.target.value)} autoFocus required />
          </div>
        </div>
        <div className="flex flex-wrap gap-1" role="group" aria-label="Suggested icons">
          {ICONS.map((i) => (
            <button
              key={i}
              type="button"
              aria-pressed={icon === i}
              onClick={() => setIcon(i)}
              className={cx('size-8 rounded-md text-base', icon === i ? 'bg-accent-soft outline-1 outline-accent' : 'hover:bg-sunken')}
            >
              {i}
            </button>
          ))}
        </div>
        <Field
          label="Description"
          value={description}
          onChange={(e) => setDescription(e.target.value)}
          placeholder="Optional"
        />
        <FormError>{error}</FormError>
        <div className="flex justify-end gap-2">
          <Button onClick={onClose}>Cancel</Button>
          <Button type="submit" variant="primary" loading={busy}>
            {space ? 'Save space' : 'Create space'}
          </Button>
        </div>
      </form>
      {space && (
        <div className="mt-6 flex flex-wrap items-center justify-between gap-2 border-t pt-4">
          <a
            href={exportUrl.space(space.id)}
            download
            className="inline-flex h-8 items-center gap-1.5 rounded-md border border-line-strong px-3 font-medium hover:bg-sunken"
          >
            <Download size={14} /> Export as ZIP
          </a>
          {canDelete && (
            <Button variant="ghost" className="text-danger hover:text-danger" onClick={() => void remove()}>
              <Trash2 size={14} /> Delete space
            </Button>
          )}
        </div>
      )}
    </Modal>
  )
}
