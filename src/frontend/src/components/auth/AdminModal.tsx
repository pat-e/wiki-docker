import { Download, Pencil, Plus, Trash2 } from 'lucide-react'
import { useEffect, useState, type FormEvent } from 'react'
import { useApp } from '@/context/AppContext'
import { api, errorMessage, exportUrl } from '@/lib/api'
import type { Role, User, Visibility } from '@/lib/types'
import { cx } from '@/lib/utils'
import { VISIBILITY, VISIBILITY_ORDER } from '@/lib/visibility'
import { Avatar, Skeleton } from '../ui/Bits'
import { Button, IconButton } from '../ui/Button'
import { useFeedback } from '../ui/Feedback'
import { Field, FormError, Switch } from '../ui/Field'
import { Modal } from '../ui/Modal'
import { PasswordField } from './PasswordField'

const RETENTION_DAYS = [30, 60, 90]

const TABS = [
  { id: 'general', label: 'General' },
  { id: 'users', label: 'Users' },
  { id: 'export', label: 'Export' },
] as const

export function AdminModal({ onClose }: { onClose: () => void }) {
  const [tab, setTab] = useState<(typeof TABS)[number]['id']>('general')
  return (
    <Modal title="Wiki settings" onClose={onClose} width="max-w-2xl">
      <div role="tablist" className="-mt-2 mb-5 flex gap-1 border-b">
        {TABS.map((t) => (
          <button
            key={t.id}
            type="button"
            role="tab"
            aria-selected={tab === t.id}
            onClick={() => setTab(t.id)}
            className={cx(
              '-mb-px border-b-2 px-3 py-2 font-medium',
              tab === t.id ? 'border-accent text-ink' : 'border-transparent text-muted hover:text-ink',
            )}
          >
            {t.label}
          </button>
        ))}
      </div>
      <div className="min-h-72">
        {tab === 'general' && <GeneralTab />}
        {tab === 'users' && <UsersTab />}
        {tab === 'export' && <ExportTab />}
      </div>
    </Modal>
  )
}

function GeneralTab() {
  const { settings, setSettings } = useApp()
  const [draft, setDraft] = useState(settings)
  const [error, setError] = useState('')
  const [saved, setSaved] = useState(false)
  const [busy, setBusy] = useState(false)

  // The API accepts any number of days, so the current value may not be one of ours.
  const retentionOptions = [...new Set([...RETENTION_DAYS, settings.trashRetentionDays])]
    .filter((days) => days > 0)
    .sort((a, b) => a - b)

  const update = (patch: Partial<typeof draft>) => {
    setDraft((d) => ({ ...d, ...patch }))
    setSaved(false)
  }

  const submit = async (e: FormEvent) => {
    e.preventDefault()
    setBusy(true)
    setError('')
    try {
      setSettings(await api.updateSettings(draft))
      setSaved(true)
    } catch (err) {
      setError(errorMessage(err))
    } finally {
      setBusy(false)
    }
  }

  return (
    <form onSubmit={submit} className="space-y-6">
      <Field label="Site title" value={draft.siteTitle} onChange={(e) => update({ siteTitle: e.target.value })} required />
      <Switch
        label="Allow guests to read public pages"
        hint="When off, everyone must sign in before seeing anything."
        checked={draft.allowAnonymousRead}
        onChange={(allowAnonymousRead) => update({ allowAnonymousRead })}
      />
      <div>
        <label htmlFor="default-visibility" className="mb-1 block font-medium">
          Visibility of new pages
        </label>
        <select
          id="default-visibility"
          className="field"
          value={draft.defaultVisibility}
          onChange={(e) => update({ defaultVisibility: e.target.value as Visibility })}
        >
          {VISIBILITY_ORDER.map((v) => (
            <option key={v} value={v}>
              {VISIBILITY[v].label} – {VISIBILITY[v].hint}
            </option>
          ))}
        </select>
      </div>
      <div>
        <label htmlFor="trash-retention" className="mb-1 block font-medium">
          Recycle bin
        </label>
        <select
          id="trash-retention"
          className="field"
          aria-describedby="trash-retention-hint"
          value={draft.trashRetentionDays}
          onChange={(e) => update({ trashRetentionDays: Number(e.target.value) })}
        >
          <option value={0}>Keep deleted pages forever</option>
          {retentionOptions.map((days) => (
            <option key={days} value={days}>
              Auto-delete after {days} {days === 1 ? 'day' : 'days'}
            </option>
          ))}
        </select>
        <p id="trash-retention-hint" className="mt-1 text-[13px] text-muted">
          {draft.trashRetentionDays > 0
            ? 'Also applies to pages that are in the recycle bin already. They can’t be recovered afterwards.'
            : 'Pages stay in the recycle bin until someone deletes them permanently.'}
        </p>
      </div>
      <fieldset className="border-t pt-5">
        <legend className="float-left mb-4 w-full font-semibold">Links</legend>
        <div className="clear-both grid gap-4 sm:grid-cols-2">
          {([
            ['openInternalLinksInNewTab', 'Internal page links'],
            ['openExternalLinksInNewTab', 'External links'],
          ] as const).map(([key, label]) => (
            <label key={key}>
              <span className="mb-1 block font-medium">{label}</span>
              <select
                className="field"
                value={String(draft[key])}
                onChange={(e) => update({ [key]: e.target.value === 'true' })}
              >
                <option value="false">Same tab</option>
                <option value="true">New tab</option>
              </select>
            </label>
          ))}
        </div>
      </fieldset>
      <fieldset className="space-y-4 border-t pt-5">
        <legend className="float-left mb-4 w-full font-semibold">Password rules</legend>
        <div className="clear-both flex items-center justify-between gap-4">
          <label htmlFor="password-min">
            <span className="block font-medium">Minimum length</span>
            <span className="block text-[13px] text-muted">Applies when a password is set or changed.</span>
          </label>
          <input
            id="password-min"
            type="number"
            min={1}
            max={72}
            required
            className="field w-20!"
            value={draft.passwordMinLength || ''}
            onChange={(e) => update({ passwordMinLength: e.target.valueAsNumber || 0 })}
          />
        </div>
        <Switch
          label="Require a special character"
          hint="Such as ! ? # or -"
          checked={draft.passwordRequireSpecial}
          onChange={(passwordRequireSpecial) => update({ passwordRequireSpecial })}
        />
      </fieldset>
      <FormError>{error}</FormError>
      <div className="flex items-center justify-end gap-3">
        {saved && (
          <span role="status" className="text-[13px] text-public">
            Settings saved
          </span>
        )}
        <Button type="submit" variant="primary" loading={busy}>
          Save settings
        </Button>
      </div>
    </form>
  )
}

function UsersTab() {
  const { user: me } = useApp()
  const { confirm } = useFeedback()
  const [users, setUsers] = useState<User[] | null>(null)
  const [editing, setEditing] = useState<User | 'new' | null>(null)
  const [error, setError] = useState('')

  const load = () => api.users().then(setUsers, (err) => setError(errorMessage(err)))
  useEffect(() => void load(), [])

  const remove = async (u: User) => {
    const ok = await confirm({
      title: `Delete ${u.displayName}?`,
      body: 'Their account is removed and they are signed out. Pages they wrote stay in the wiki.',
      confirmLabel: 'Delete account',
      danger: true,
    })
    if (!ok) return
    try {
      await api.deleteUser(u.id)
      setError('')
      await load()
    } catch (err) {
      setError(errorMessage(err))
    }
  }

  if (editing) {
    return (
      <UserForm
        user={editing === 'new' ? null : editing}
        isSelf={editing !== 'new' && editing.id === me?.id}
        onCancel={() => setEditing(null)}
        onSaved={() => {
          setEditing(null)
          void load()
        }}
      />
    )
  }

  return (
    <div>
      <div className="mb-3 flex items-center justify-between">
        <p className="text-muted">{users ? `${users.length} ${users.length === 1 ? 'account' : 'accounts'}` : ' '}</p>
        <Button size="sm" onClick={() => setEditing('new')}>
          <Plus size={14} /> Add user
        </Button>
      </div>
      <FormError>{error}</FormError>
      <ul className="divide-y rounded-lg border">
        {!users && !error && (
          <li className="p-3">
            <Skeleton className="h-9" />
          </li>
        )}
        {users?.map((u) => (
          <li key={u.id} className="flex items-center gap-3 px-3 py-2">
            <Avatar name={u.displayName} />
            <div className="min-w-0 flex-1">
              <p className="truncate font-medium">
                {u.displayName}
                {u.id === me?.id && <span className="font-normal text-faint"> (you)</span>}
              </p>
              <p className="truncate text-[13px] text-muted">
                {u.email ? `${u.username} · ${u.email}` : u.username}
              </p>
            </div>
            <span className="text-[13px] text-muted">{u.role === 'admin' ? 'Admin' : 'Editor'}</span>
            <div className="flex">
              <IconButton label={`Edit ${u.displayName}`} size="sm" onClick={() => setEditing(u)}>
                <Pencil size={14} />
              </IconButton>
              <IconButton
                label={`Delete ${u.displayName}`}
                size="sm"
                disabled={u.id === me?.id}
                onClick={() => void remove(u)}
              >
                <Trash2 size={14} />
              </IconButton>
            </div>
          </li>
        ))}
      </ul>
    </div>
  )
}

function UserForm({
  user,
  isSelf,
  onCancel,
  onSaved,
}: {
  user: User | null
  isSelf: boolean
  onCancel: () => void
  onSaved: () => void
}) {
  const { setUser } = useApp()
  const [form, setForm] = useState({
    username: user?.username ?? '',
    displayName: user?.displayName ?? '',
    email: user?.email ?? '',
    role: user?.role ?? ('editor' as Role),
    password: '',
  })
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)
  const set = (patch: Partial<typeof form>) => setForm((f) => ({ ...f, ...patch }))

  const submit = async (e: FormEvent) => {
    e.preventDefault()
    setBusy(true)
    setError('')
    try {
      if (user) {
        const { displayName, email, role, password } = form
        const updated = await api.updateUser(user.id, { displayName, email, role, ...(password ? { password } : {}) })
        if (isSelf) setUser(updated)
      } else {
        await api.createUser(form)
      }
      onSaved()
    } catch (err) {
      setError(errorMessage(err))
      setBusy(false)
    }
  }

  return (
    <form onSubmit={submit} className="space-y-4">
      <h3 className="font-semibold">{user ? `Edit ${user.displayName}` : 'Add user'}</h3>
      <div className="grid gap-4 sm:grid-cols-2">
        <Field
          label="Username"
          value={form.username}
          onChange={(e) => set({ username: e.target.value })}
          disabled={!!user}
          autoCapitalize="none"
          autoComplete="off"
          autoFocus={!user}
          required
        />
        <Field label="Display name" value={form.displayName} onChange={(e) => set({ displayName: e.target.value })} />
        <Field
          label="Email (optional)"
          type="email"
          value={form.email}
          onChange={(e) => set({ email: e.target.value })}
          placeholder="Informational only"
        />
        <div>
          <label htmlFor="user-role" className="mb-1 block text-[13px] font-medium">
            Role
          </label>
          <select
            id="user-role"
            className="field"
            value={form.role}
            disabled={isSelf}
            onChange={(e) => set({ role: e.target.value as Role })}
          >
            <option value="editor">Editor</option>
            <option value="admin">Admin</option>
          </select>
        </div>
      </div>
      <PasswordField
        label={user ? 'Reset password' : 'Password'}
        value={form.password}
        onChange={(e) => set({ password: e.target.value })}
        required={!user}
        note={user ? 'Leave blank to keep the current password.' : undefined}
      />
      <FormError>{error}</FormError>
      <div className="flex justify-end gap-2">
        <Button onClick={onCancel}>Back</Button>
        <Button type="submit" variant="primary" loading={busy}>
          {user ? 'Save user' : 'Add user'}
        </Button>
      </div>
    </form>
  )
}

function ExportTab() {
  return (
    <div className="space-y-4">
      <div>
        <h3 className="font-medium">Full wiki export</h3>
        <p className="mt-1 max-w-prose text-muted">
          A ZIP archive with one folder per space. Pages are saved as Markdown in their page hierarchy, with attachments
          alongside.
        </p>
      </div>
      <a
        href={exportUrl.all}
        download
        className="inline-flex h-8 items-center gap-1.5 rounded-md bg-accent-solid px-3 font-medium text-white hover:bg-accent-solid-hover"
      >
        <Download size={14} /> Download ZIP
      </a>
    </div>
  )
}
