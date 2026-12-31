import { Pencil, Plus, Trash2 } from 'lucide-react'
import { useEffect, useState, type FormEvent } from 'react'
import { useApp } from '@/context/AppContext'
import { api, errorMessage } from '@/lib/api'
import type { Role, User } from '@/lib/types'
import { PasswordField } from '../auth/PasswordField'
import { Avatar, Skeleton } from '../ui/Bits'
import { Button, IconButton } from '../ui/Button'
import { useFeedback } from '../ui/Feedback'
import { Field, FormError } from '../ui/Field'

export function UsersSettings() {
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
    <form onSubmit={submit} className="max-w-2xl space-y-4">
      <h2 className="text-base font-semibold">{user ? `Edit ${user.displayName}` : 'Add user'}</h2>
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
