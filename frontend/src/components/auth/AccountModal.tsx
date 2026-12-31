import { useState, type FormEvent } from 'react'
import { useApp } from '@/context/AppContext'
import { api, errorMessage } from '@/lib/api'
import { Button } from '../ui/Button'
import { useFeedback } from '../ui/Feedback'
import { Field, FormError } from '../ui/Field'
import { Modal } from '../ui/Modal'
import { PasswordField } from './PasswordField'

export function AccountModal({ onClose }: { onClose: () => void }) {
  const { user, setUser } = useApp()
  const { toast } = useFeedback()
  const [displayName, setDisplayName] = useState(user?.displayName ?? '')
  const [email, setEmail] = useState(user?.email ?? '')
  const [currentPassword, setCurrent] = useState('')
  const [newPassword, setNew] = useState('')
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)

  const submit = async (e: FormEvent) => {
    e.preventDefault()
    setBusy(true)
    setError('')
    try {
      setUser(await api.updateMe({ displayName, email, ...(newPassword ? { currentPassword, newPassword } : {}) }))
      toast('Account updated')
      onClose()
    } catch (err) {
      setError(errorMessage(err))
      setBusy(false)
    }
  }

  return (
    <Modal title="Your account" onClose={onClose} width="max-w-md">
      <form onSubmit={submit} className="space-y-4">
        <Field label="Username" value={user?.username ?? ''} disabled readOnly />
        <Field label="Display name" value={displayName} onChange={(e) => setDisplayName(e.target.value)} required />
        <Field
          label="Email (optional)"
          type="email"
          value={email}
          onChange={(e) => setEmail(e.target.value)}
          placeholder="Informational only"
        />
        <fieldset className="space-y-4 border-t pt-4">
          <legend className="sr-only">Change password</legend>
          <PasswordField
            label="New password"
            value={newPassword}
            onChange={(e) => setNew(e.target.value)}
            note="Leave blank to keep your current password."
          />
          {newPassword && (
            <Field
              label="Current password"
              type="password"
              value={currentPassword}
              onChange={(e) => setCurrent(e.target.value)}
              autoComplete="current-password"
              required
            />
          )}
        </fieldset>
        <FormError>{error}</FormError>
        <div className="flex justify-end gap-2">
          <Button onClick={onClose}>Cancel</Button>
          <Button type="submit" variant="primary" loading={busy}>
            Save changes
          </Button>
        </div>
      </form>
    </Modal>
  )
}
