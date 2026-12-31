import { createContext, useCallback, useContext, useEffect, useMemo, useState, type ReactNode } from 'react'
import { api, errorMessage, setUnauthorizedHandler } from '@/lib/api'
import type { AppSettings, User } from '@/lib/types'

interface AppState {
  loading: boolean
  bootError: string | null
  needsSetup: boolean
  user: User | null
  settings: AppSettings
  /** Set when a signed-in session was rejected by the server; the UI asks for a new sign-in in place. */
  loginOpen: boolean
  setLoginOpen: (open: boolean) => void
  boot: () => Promise<void>
  signedIn: (user: User) => void
  signedOut: () => void
  setUser: (user: User) => void
  setSettings: (settings: AppSettings) => void
}

const AppContext = createContext<AppState | null>(null)

export function useApp(): AppState {
  const ctx = useContext(AppContext)
  if (!ctx) throw new Error('useApp must be used inside AppProvider')
  return ctx
}

export function AppProvider({ children }: { children: ReactNode }) {
  const [loading, setLoading] = useState(true)
  const [bootError, setBootError] = useState<string | null>(null)
  const [needsSetup, setNeedsSetup] = useState(false)
  const [user, setUser] = useState<User | null>(null)
  const [settings, setSettings] = useState<AppSettings>({
    siteTitle: 'Wiki',
    allowAnonymousRead: false,
    defaultVisibility: 'authenticated',
    passwordMinLength: 1,
    passwordRequireSpecial: false,
    openInternalLinksInNewTab: false,
    openExternalLinksInNewTab: true,
    trashRetentionDays: 0,
  })
  const [loginOpen, setLoginOpen] = useState(false)

  const boot = useCallback(async () => {
    setBootError(null)
    try {
      const status = await api.authStatus()
      setNeedsSetup(status.needsSetup)
      setUser(status.user)
      setSettings(status.settings)
    } catch (err) {
      setBootError(errorMessage(err))
    } finally {
      setLoading(false)
    }
  }, [])

  useEffect(() => void boot(), [boot])

  // An expired session keeps the current screen (and any unsaved edits) mounted behind the sign-in dialog.
  const signedInNow = user !== null
  useEffect(() => {
    setUnauthorizedHandler(signedInNow ? () => setLoginOpen(true) : null)
    return () => setUnauthorizedHandler(null)
  }, [signedInNow])

  const value = useMemo<AppState>(
    () => ({
      loading,
      bootError,
      needsSetup,
      user,
      settings,
      loginOpen,
      setLoginOpen,
      boot,
      signedIn: (u) => {
        setUser(u)
        setNeedsSetup(false)
        setLoginOpen(false)
      },
      signedOut: () => {
        setUser(null)
        setLoginOpen(false)
        // An admin may have changed guest access since this tab loaded.
        void boot()
      },
      setUser,
      setSettings,
    }),
    [loading, bootError, needsSetup, user, settings, loginOpen, boot],
  )
  return <AppContext.Provider value={value}>{children}</AppContext.Provider>
}
