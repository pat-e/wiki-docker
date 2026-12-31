import { LoaderCircle } from 'lucide-react'
import { createBrowserRouter, Navigate, Outlet, RouterProvider, useLocation } from 'react-router-dom'
import { SettingsPage } from './components/admin/SettingsPage'
import { settingsHref } from './components/admin/sections'
import { LoginPage } from './components/auth/LoginPage'
import { SetupPage } from './components/auth/SetupPage'
import { HomeView } from './components/home/HomeView'
import { SpaceView } from './components/home/SpaceView'
import { Shell } from './components/layout/Shell'
import { TrashView } from './components/trash/TrashView'
import { PageRoute, PermalinkRoute } from './components/page/PageRoute'
import { NotFound } from './components/page/PageProblem'
import { Button } from './components/ui/Button'
import { FeedbackProvider } from './components/ui/Feedback'
import { AppProvider, useApp } from './context/AppContext'
import { WikiProvider } from './context/WikiContext'

/** Remounts the wiki when the account changes, so no data fetched for one user is shown to another. */
function Root() {
  const { user } = useApp()
  return (
    <WikiProvider key={user?.id ?? 'guest'}>
      <Shell>
        <Outlet />
      </Shell>
    </WikiProvider>
  )
}

/** `/settings` opens the first section, keeping the way back. */
function SettingsIndex() {
  const { state } = useLocation()
  return <Navigate to={settingsHref('general')} replace state={state} />
}

const router = createBrowserRouter([
  {
    element: <Root />,
    children: [
      { path: '/', element: <HomeView /> },
      { path: '/s/:spaceSlug', element: <SpaceView /> },
      { path: '/s/:spaceSlug/:pageSlug', element: <PageRoute /> },
      { path: '/trash', element: <TrashView /> },
      { path: '/settings', element: <SettingsIndex /> },
      { path: '/settings/:section', element: <SettingsPage /> },
      { path: '/p/:pageId', element: <PermalinkRoute /> },
      { path: '*', element: <NotFound /> },
    ],
  },
])

function Gate() {
  const { loading, bootError, needsSetup, user, settings, boot } = useApp()

  if (loading) {
    return (
      <div role="status" aria-label="Loading" className="grid h-dvh place-items-center text-faint">
        <LoaderCircle className="animate-spin" />
      </div>
    )
  }
  if (bootError) {
    return (
      <div className="grid h-dvh place-items-center p-6 text-center">
        <div>
          <h1 className="text-lg font-semibold">The wiki isn’t responding</h1>
          <p className="mt-1 mb-4 text-muted">{bootError}</p>
          <Button variant="primary" onClick={() => void boot()}>
            Try again
          </Button>
        </div>
      </div>
    )
  }
  if (needsSetup) return <SetupPage />
  if (!user && !settings.allowAnonymousRead) return <LoginPage />
  return <RouterProvider router={router} />
}

export function App() {
  return (
    <AppProvider>
      <FeedbackProvider>
        <Gate />
      </FeedbackProvider>
    </AppProvider>
  )
}
