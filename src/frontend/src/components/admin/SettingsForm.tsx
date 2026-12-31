import { useState, type FormEvent, type ReactNode } from 'react'
import { useApp } from '@/context/AppContext'
import { api, errorMessage } from '@/lib/api'
import type { AppSettings } from '@/lib/types'
import { Button } from '../ui/Button'
import { FormError } from '../ui/Field'

const pick = <K extends keyof AppSettings>(settings: AppSettings, keys: readonly K[]) =>
  Object.fromEntries(keys.map((key) => [key, settings[key]])) as Pick<AppSettings, K>

/** A draft of some of the settings. Saving sends only those, so one section never overwrites another's. */
export function useSettingsDraft<K extends keyof AppSettings>(keys: readonly K[]) {
  const { settings, setSettings } = useApp()
  const [draft, setDraft] = useState(() => pick(settings, keys))
  const [error, setError] = useState('')
  const [saved, setSaved] = useState(false)
  const [busy, setBusy] = useState(false)

  const update = (patch: Partial<Pick<AppSettings, K>>) => {
    setDraft((d) => ({ ...d, ...patch }))
    setSaved(false)
  }

  const submit = async (e: FormEvent) => {
    e.preventDefault()
    setBusy(true)
    setError('')
    try {
      const next = await api.updateSettings(draft as Partial<AppSettings>)
      setSettings(next)
      // The server may have tidied a value, such as spaces around the title.
      setDraft(pick(next, keys))
      setSaved(true)
    } catch (err) {
      setError(errorMessage(err))
    } finally {
      setBusy(false)
    }
  }

  return { draft, update, submit, error, saved, busy }
}

export function SettingsForm({
  form,
  children,
}: {
  form: { submit: (e: FormEvent) => void; error: string; saved: boolean; busy: boolean }
  children: ReactNode
}) {
  return (
    <form onSubmit={form.submit} className="max-w-2xl space-y-6">
      {children}
      <FormError>{form.error}</FormError>
      <div className="flex items-center gap-3 border-t pt-5">
        <Button type="submit" variant="primary" loading={form.busy}>
          Save settings
        </Button>
        {form.saved && (
          <span role="status" className="text-[13px] text-public">
            Settings saved
          </span>
        )}
      </div>
    </form>
  )
}
