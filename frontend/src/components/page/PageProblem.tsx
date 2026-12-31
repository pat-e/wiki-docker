import type { ReactNode } from 'react'
import { useEffect } from 'react'
import { Link } from 'react-router-dom'
import { useApp } from '@/context/AppContext'
import { ApiError, errorMessage } from '@/lib/api'
import { Button } from '../ui/Button'

export function Problem({ title, children, action }: { title: string; children: ReactNode; action?: ReactNode }) {
  const { settings } = useApp()
  useEffect(() => {
    document.title = `${title} · ${settings.siteTitle}`
  }, [title, settings.siteTitle])
  return (
    <div className="mx-auto max-w-md px-6 py-24 text-center">
      <h1 className="text-xl font-semibold">{title}</h1>
      <p className="mt-2 mb-5 text-muted">{children}</p>
      <div className="flex items-center justify-center gap-3">
        {action}
        <Link to="/" className="text-accent hover:underline">
          Go to Home
        </Link>
      </div>
    </div>
  )
}

export function NotFound({ what = 'page' }: { what?: string }) {
  const { user, setLoginOpen } = useApp()
  return (
    <Problem
      title={`This ${what} doesn’t exist`}
      action={
        !user && (
          <Button variant="primary" onClick={() => setLoginOpen(true)}>
            Sign in
          </Button>
        )
      }
    >
      It may have been renamed, moved or deleted.{!user && ' Some content is only visible after signing in.'}
    </Problem>
  )
}

export function PageProblem({ error, onRetry }: { error: unknown; onRetry: () => void }) {
  const { user, setLoginOpen } = useApp()
  const status = error instanceof ApiError ? error.status : 0
  if (status === 404) return <NotFound />
  if (status === 401 || (status === 403 && !user)) {
    return (
      <Problem
        title="Sign in to read this page"
        action={
          <Button variant="primary" onClick={() => setLoginOpen(true)}>
            Sign in
          </Button>
        }
      >
        This page isn’t open to guests.
      </Problem>
    )
  }
  if (status === 403) {
    return <Problem title="This page is private">Ask its owner or an admin to share it with you.</Problem>
  }
  return (
    <Problem
      title="The page couldn’t be loaded"
      action={
        <Button variant="primary" onClick={onRetry}>
          Try again
        </Button>
      }
    >
      {errorMessage(error)}
    </Problem>
  )
}
