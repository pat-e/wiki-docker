import { useEffect, useState, type FormEvent } from 'react'
import { useApp } from '@/context/AppContext'
import { api, errorMessage } from '@/lib/api'
import { Button } from '../ui/Button'
import { Field, FormError } from '../ui/Field'
import { AuthLayout } from './AuthLayout'
import { SetupRestore } from './BackupPanel'
import { PasswordField } from './PasswordField'

export function SetupPage() {
  const { boot } = useApp()
  const [form, setForm] = useState({ siteTitle: 'Wiki', username: '', displayName: '', password: '' })
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)
  const [restore, setRestore] = useState(false)

  useEffect(() => {
    document.title = 'Set up your wiki'
  }, [])

  const bind = (key: keyof typeof form) => ({
    value: form[key],
    onChange: (e: { target: { value: string } }) => setForm((f) => ({ ...f, [key]: e.target.value })),
  })

  const submit = async (e: FormEvent) => {
    e.preventDefault()
    setBusy(true)
    setError('')
    try {
      await api.setup(form)
      await boot()
    } catch (err) {
      setError(errorMessage(err))
      setBusy(false)
    }
  }

  return (
    <AuthLayout
      title="Set up your wiki"
      subtitle={
        restore
          ? 'Restore your wiki, then sign in with a backed-up account.'
          : 'Name the site and create the first administrator account.'
      }
    >
      {restore ? (
        <SetupRestore onBusy={setBusy} />
      ) : (
        <form onSubmit={submit} className="space-y-4">
          <Field label="Site title" {...bind('siteTitle')} required autoFocus />
          <div className="grid gap-4 sm:grid-cols-2">
            <Field
              label="Admin username"
              {...bind('username')}
              autoComplete="username"
              autoCapitalize="none"
              required
            />
            <Field label="Display name" {...bind('displayName')} autoComplete="name" placeholder="Same as username" />
          </div>
          <PasswordField label="Password" {...bind('password')} required />
          <FormError>{error}</FormError>
          <Button type="submit" variant="primary" loading={busy} className="w-full">
            Create wiki
          </Button>
        </form>
      )}
      <div className="mt-5 border-t pt-4 text-center">
        <button
          type="button"
          className="font-medium text-accent hover:underline"
          disabled={busy}
          onClick={() => setRestore(!restore)}
        >
          {restore ? 'Create a new wiki instead' : 'Restore from a backup instead (.7z)'}
        </button>
      </div>
    </AuthLayout>
  )
}
