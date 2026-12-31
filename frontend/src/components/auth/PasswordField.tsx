import type { InputHTMLAttributes, ReactNode } from 'react'
import { useApp } from '@/context/AppContext'
import { Field } from '../ui/Field'

interface Props extends Omit<InputHTMLAttributes<HTMLInputElement>, 'type'> {
  label: string
  /** Shown before the password rules, e.g. that the field may stay empty. */
  note?: string
}

/** Field for choosing a new password; states the wiki's own rules, which the server enforces. */
export function PasswordField({ note, ...rest }: Props) {
  const { settings } = useApp()
  const { passwordMinLength: min, passwordRequireSpecial: special } = settings
  const rules = [min > 1 && `at least ${min} characters`, special && 'one special character'].filter(Boolean).join(' and ')
  const hint: ReactNode = [note, rules && `Use ${rules}.`].filter(Boolean).join(' ')
  return <Field type="password" autoComplete="new-password" minLength={min} hint={hint || undefined} {...rest} />
}
