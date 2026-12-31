import type { ReactNode } from 'react'
import { ThemeToggle } from '../layout/ThemeToggle'

export function AuthLayout({ title, subtitle, children }: { title: string; subtitle: string; children: ReactNode }) {
  return (
    <div className="min-h-dvh bg-sidebar">
      <div className="absolute top-3 right-3">
        <ThemeToggle />
      </div>
      <main className="mx-auto flex min-h-dvh max-w-md flex-col justify-center px-4 py-12">
        <img src="/favicon.svg" alt="" className="mb-5 size-10" />
        <h1 className="text-2xl font-semibold tracking-tight">{title}</h1>
        <p className="mt-1 mb-6 text-muted">{subtitle}</p>
        <div className="rounded-xl border bg-raised p-6">{children}</div>
      </main>
    </div>
  )
}
