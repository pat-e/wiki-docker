import { useState, type FormEvent } from 'react'
import { useApp } from '@/context/AppContext'
import { api, errorMessage } from '@/lib/api'
import { setPageWidth, usePageWidth, type PageWidth } from '@/lib/pageWidth'
import { Button } from '../ui/Button'
import { useFeedback } from '../ui/Feedback'
import { Field, FormError } from '../ui/Field'
import { Modal } from '../ui/Modal'
import { PasswordField } from './PasswordField'

const WIDTHS: { value: PageWidth; label: string }[] = [
  { value: 'full', label: 'Full width' },
  { value: 'compact', label: 'Compact centered' },
]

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
      <DisplaySettings />
    </Modal>
  )
}

/** Kept outside the form: these are stored in this browser and apply on click. */
function DisplaySettings() {
  const width = usePageWidth()
  return (
    <div className="mt-5 border-t pt-4">
      <fieldset aria-describedby="page-width-hint">
        <legend className="mb-1 text-[13px] font-medium">Page width</legend>
        <div className="flex flex-wrap gap-x-5 gap-y-1">
          {WIDTHS.map(({ value, label }) => (
            <label key={value} className="flex items-center gap-2">
              <input type="radio" name="page-width" checked={width === value} onChange={() => setPageWidth(value)} />
              {label}
            </label>
          ))}
        </div>
      </fieldset>
      <p id="page-width-hint" className="mt-1 text-xs text-muted">
        Applies immediately, for this browser.
      </p>
    </div>
  )
}
