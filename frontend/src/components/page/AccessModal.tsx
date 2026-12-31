import { X } from 'lucide-react'
import { useEffect, useState } from 'react'
import { useApp } from '@/context/AppContext'
import { api, errorMessage } from '@/lib/api'
import type { Page, User, Visibility } from '@/lib/types'
import { cx } from '@/lib/utils'
import { VISIBILITY, VISIBILITY_ORDER } from '@/lib/visibility'
import { Avatar } from '../ui/Bits'
import { Button, IconButton } from '../ui/Button'
import { FormError } from '../ui/Field'
import { Modal } from '../ui/Modal'

export function VisibilityPicker({ value, onChange }: { value: Visibility; onChange: (v: Visibility) => void }) {
  return (
    <div role="radiogroup" aria-label="Who can view" className="divide-y overflow-hidden rounded-lg border">
      {VISIBILITY_ORDER.map((v) => {
        const { label, hint, icon: Icon } = VISIBILITY[v]
        const checked = value === v
        return (
          <label
            key={v}
            className={cx(
              'flex items-center gap-3 px-3 py-2.5 has-focus-visible:outline-2 has-focus-visible:-outline-offset-2 has-focus-visible:outline-accent',
              checked ? 'bg-accent-soft' : 'hover:bg-sidebar',
            )}
          >
            <input type="radio" name="visibility" className="size-4" checked={checked} onChange={() => onChange(v)} />
            <Icon size={16} className={checked ? 'text-accent' : 'text-faint'} />
            <span>
              <span className="block font-medium">{label}</span>
              <span className="block text-[13px] text-muted">{hint}</span>
            </span>
          </label>
        )
      })}
    </div>
  )
}

interface Props {
  page: Page
  onClose: () => void
  onSaved: (page: Page) => void
}

export function AccessModal({ page, onClose, onSaved }: Props) {
  const { user: me, settings } = useApp()
  const [visibility, setVisibility] = useState(page.visibility)
  const [invited, setInvited] = useState(
    () => new Map((page.permissions ?? []).filter((p) => p.userId !== page.createdBy).map((p) => [p.userId, p.canEdit])),
  )
  const [users, setUsers] = useState<User[] | null>(null)
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)

  useEffect(() => {
    api.users().then(setUsers, (err) => setError(errorMessage(err)))
  }, [])

  const update = (fn: (m: Map<string, boolean>) => void) =>
    setInvited((prev) => {
      const next = new Map(prev)
      fn(next)
      return next
    })

  const owner = users?.find((u) => u.id === page.createdBy)
  const candidates = users?.filter((u) => u.id !== page.createdBy && !invited.has(u.id)) ?? []
  const nameOf = (id: string) =>
    users?.find((u) => u.id === id)?.displayName ??
    page.permissions?.find((p) => p.userId === id)?.displayName ??
    'Unknown account'

  const save = async () => {
    setBusy(true)
    setError('')
    try {
      await api.updatePermissions(page.id, {
        visibility,
        permissions: visibility === 'private' ? [...invited].map(([userId, canEdit]) => ({ userId, canEdit })) : [],
      })
      // Read it back: giving up ownership-level access changes what this account may do next.
      onSaved(await api.page(page.id))
      onClose()
    } catch (err) {
      setError(errorMessage(err))
      setBusy(false)
    }
  }

  return (
    <Modal
      title="Page access"
      onClose={onClose}
      footer={
        <>
          <Button onClick={onClose}>Cancel</Button>
          <Button variant="primary" loading={busy} onClick={() => void save()}>
            Save access
          </Button>
        </>
      }
    >
      <div className="space-y-4">
        <VisibilityPicker value={visibility} onChange={setVisibility} />
        {visibility === 'public' && !settings.allowAnonymousRead && (
          <p className="rounded-md bg-private-soft px-3 py-2 text-[13px] text-private">
            Guest reading is turned off for this wiki, so only members will see this page until an admin turns it on.
          </p>
        )}

        {visibility === 'private' && (
          <div>
            <h3 className="mb-2 text-[13px] font-medium">People with access</h3>
            <ul className="divide-y rounded-lg border">
              <li className="flex h-11 items-center gap-3 px-3">
                <Avatar name={owner?.displayName ?? page.createdByName ?? '?'} />
                <span className="min-w-0 flex-1 truncate">
                  {owner?.displayName ?? page.createdByName ?? 'No owner'}
                  {page.createdBy === me?.id && <span className="text-faint"> (you)</span>}
                </span>
                <span className="pr-1 text-[13px] text-muted">Owner</span>
              </li>
              {[...invited].map(([id, canEdit]) => (
                <li key={id} className="flex h-11 items-center gap-3 pr-1.5 pl-3">
                  <Avatar name={nameOf(id)} />
                  <span className="min-w-0 flex-1 truncate">
                    {nameOf(id)}
                    {id === me?.id && <span className="text-faint"> (you)</span>}
                  </span>
                  <label className="flex items-center gap-1.5 text-[13px]">
                    <input type="checkbox" checked={canEdit} onChange={(e) => update((m) => m.set(id, e.target.checked))} />
                    Can edit
                  </label>
                  <IconButton label={`Remove ${nameOf(id)}`} size="sm" onClick={() => update((m) => m.delete(id))}>
                    <X size={14} />
                  </IconButton>
                </li>
              ))}
            </ul>
            {candidates.length > 0 && (
              <select
                aria-label="Add a person"
                className="field mt-2"
                value=""
                onChange={(e) => e.target.value && update((m) => m.set(e.target.value, false))}
              >
                <option value="">Add a person…</option>
                {candidates.map((u) => (
                  <option key={u.id} value={u.id}>
                    {u.displayName} ({u.username})
                  </option>
                ))}
              </select>
            )}
            <p className="mt-2 text-[13px] text-muted">Admins can always open private pages.</p>
          </div>
        )}
        <FormError>{error}</FormError>
      </div>
    </Modal>
  )
}
