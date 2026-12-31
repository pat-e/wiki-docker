import { useState, type FormEvent } from 'react'
import { useApp } from '@/context/AppContext'
import { api, errorMessage } from '@/lib/api'
import { Button } from '../ui/Button'
import { Field, FormError } from '../ui/Field'

export function LoginForm({ onDone }: { onDone?: () => void }) {
  const { signedIn } = useApp()
  const [identifier, setIdentifier] = useState('')
  const [password, setPassword] = useState('')
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)

  const submit = async (e: FormEvent) => {
    e.preventDefault()
    setBusy(true)
    setError('')
    try {
      const user = await api.login(identifier.trim(), password)
      onDone?.()
      signedIn(user)
    } catch (err) {
      setError(errorMessage(err))
      setBusy(false)
    }
  }

  return (
    <form onSubmit={submit} className="space-y-4">
      <Field
        label="Username or email"
        value={identifier}
        onChange={(e) => setIdentifier(e.target.value)}
        autoComplete="username"
        autoCapitalize="none"
        autoFocus
        required
      />
      <Field
        label="Password"
        type="password"
        value={password}
        onChange={(e) => setPassword(e.target.value)}
        autoComplete="current-password"
        required
      />
      <FormError>{error}</FormError>
      <Button type="submit" variant="primary" loading={busy} className="w-full">
        Sign in
      </Button>
    </form>
  )
}
