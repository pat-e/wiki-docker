import { useEffect } from 'react'
import { useApp } from '@/context/AppContext'
import { AuthLayout } from './AuthLayout'
import { LoginForm } from './LoginForm'

export function LoginPage() {
  const { settings } = useApp()
  useEffect(() => {
    document.title = `Sign in · ${settings.siteTitle}`
  }, [settings.siteTitle])
  return (
    <AuthLayout title={settings.siteTitle} subtitle="Sign in to read and edit this wiki.">
      <LoginForm />
    </AuthLayout>
  )
}
