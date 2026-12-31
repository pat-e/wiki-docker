import { useState, type FormEvent } from 'react'
import { useApp } from '@/context/AppContext'
import { api, errorMessage } from '@/lib/api'
import { HOME_WIDGETS, setHomeWidget, useHomeWidget } from '@/lib/homeWidget'
import { setPageWidth, usePageWidth, type PageWidth } from '@/lib/pageWidth'
import { setTreeExpand, useTreeExpand, type TreeExpand } from '@/lib/treeExpand'
import { Button } from '../ui/Button'
import { useFeedback } from '../ui/Feedback'
import { Field, FormError } from '../ui/Field'
import { Modal } from '../ui/Modal'
import { PasswordField } from './PasswordField'

const WIDTHS: { value: PageWidth; label: string }[] = [
  { value: 'full', label: 'Full width' },
  { value: 'compact', label: 'Compact centered' },
]

const TREE_EXPAND: { value: TreeExpand; label: string }[] = [
  { value: 'one', label: 'Expand 1 level' },
  { value: 'all', label: 'Expand all' },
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
  const widget = useHomeWidget()
  const treeExpand = useTreeExpand()
  return (
    <div className="mt-5 space-y-3 border-t pt-4">
      <RadioRow legend="Page width" name="page-width" options={WIDTHS} value={width} onChange={setPageWidth} />
      <RadioRow
        legend="Sidebar tree on open"
        name="tree-expand"
        options={TREE_EXPAND}
        value={treeExpand}
        onChange={setTreeExpand}
      />
      <RadioRow
        legend="Home right panel"
        name="home-widget"
        options={HOME_WIDGETS}
        value={widget}
        onChange={setHomeWidget}
      />
      <p id="display-hint" className="text-xs text-muted">
        Applies immediately, for this browser.
      </p>
    </div>
  )
}

function RadioRow<T extends string>({
  legend,
  name,
  options,
  value,
  onChange,
}: {
  legend: string
  name: string
  options: { value: T; label: string }[]
  value: T
  onChange: (value: T) => void
}) {
  return (
    <fieldset aria-describedby="display-hint">
      <legend className="mb-1 text-[13px] font-medium">{legend}</legend>
      <div className={options.length > 2 ? 'grid grid-cols-2 gap-y-1' : 'flex flex-wrap gap-x-5 gap-y-1'}>
        {options.map((o) => (
          <label key={o.value} className="flex items-center gap-2">
            <input type="radio" name={name} checked={value === o.value} onChange={() => onChange(o.value)} />
            {o.label}
          </label>
        ))}
      </div>
    </fieldset>
  )
}
