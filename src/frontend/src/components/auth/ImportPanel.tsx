import {
  ArrowLeft,
  ArrowRight,
  CircleCheck,
  FileArchive,
  LoaderCircle,
  RefreshCw,
  TriangleAlert,
  Upload,
} from 'lucide-react'
import { useCallback, useEffect, useRef, useState, type FormEvent } from 'react'
import { Link, useNavigate } from 'react-router-dom'
import { useApp } from '@/context/AppContext'
import { useWiki } from '@/context/WikiContext'
import { api, ApiError, errorMessage } from '@/lib/api'
import type {
  ImportHistoryEntry,
  ImportInspection,
  ImportJob,
  ImportListing,
  ImportSource,
  PreviousImport,
  Visibility,
} from '@/lib/types'
import { cx, formatBytes, fullDate, spaceHref } from '@/lib/utils'
import { VISIBILITY, VISIBILITY_ORDER } from '@/lib/visibility'
import { Skeleton } from '../ui/Bits'
import { Button } from '../ui/Button'
import { Field, FormError } from '../ui/Field'

const POLL_MS = 700

const PHASES: Record<ImportJob['phase'], string> = {
  reading: 'Reading the archive',
  attachments: 'Copying attachments',
  pages: 'Creating pages',
  saving: 'Saving',
  done: 'Done',
}

const count = (n: number, noun: string) => `${n.toLocaleString()} ${noun}${n === 1 ? '' : 's'}`

export function ImportPanel() {
  const { refresh } = useWiki()
  const [listing, setListing] = useState<ImportListing | null>(null)
  const [source, setSource] = useState<ImportSource>('server')
  const [inspection, setInspection] = useState<ImportInspection | null>(null)
  const [jobId, setJobId] = useState('')
  const [job, setJob] = useState<ImportJob | null>(null)
  const [reading, setReading] = useState('')
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState('')

  const load = useCallback(async () => {
    setLoading(true)
    try {
      const next = await api.importFiles()
      setListing(next)
      // An import keeps running after this page is left.
      if (next.activeJobId) setJobId(next.activeJobId)
    } catch (err) {
      setError(errorMessage(err))
    } finally {
      setLoading(false)
    }
  }, [])

  useEffect(() => {
    void load()
    // An import may have finished while this page wasn't shown.
    refresh()
  }, [load, refresh])

  useEffect(() => {
    if (!jobId) return
    const ctrl = new AbortController()
    let timer = 0
    const poll = async () => {
      try {
        const next = await api.importJob(jobId, ctrl.signal)
        setJob(next)
        setError('')
        if (next.status === 'running') {
          timer = window.setTimeout(poll, POLL_MS)
          return
        }
        refresh()
        void load()
      } catch (err) {
        if (ctrl.signal.aborted) return
        setError(errorMessage(err))
        if (err instanceof ApiError && [401, 403, 404].includes(err.status)) {
          setJobId('')
          setJob(null)
          return
        }
        timer = window.setTimeout(poll, POLL_MS * 4)
      }
    }
    void poll()
    return () => {
      ctrl.abort()
      clearTimeout(timer)
    }
  }, [jobId, load, refresh])

  const reset = () => {
    setInspection(null)
    setJobId('')
    setJob(null)
    setError('')
  }

  const inspect = async (name: string, request: () => Promise<ImportInspection>) => {
    setReading(name)
    setError('')
    try {
      setInspection(await request())
    } catch (err) {
      setError(errorMessage(err))
    } finally {
      setReading('')
    }
  }

  const upload = (file: File) => {
    if (!file.name.toLowerCase().endsWith('.zip')) {
      setError('Choose a .zip file.')
      return
    }
    if (listing && file.size > listing.maxUploadBytes) {
      setError(
        `${file.name} is ${formatBytes(file.size)}; the browser upload limit is ${formatBytes(listing.maxUploadBytes)}. ` +
          `Copy it into ${listing.directory}/ on the server instead.`,
      )
      return
    }
    void inspect(file.name, () => api.inspectImportUpload(file))
  }

  if (jobId) {
    return (
      <div className="space-y-4">
        <FormError>{error}</FormError>
        {job ? (
          <JobView job={job} directory={listing?.directory ?? '/data/import'} onDone={reset} />
        ) : (
          <Skeleton className="h-24" />
        )}
      </div>
    )
  }

  if (inspection) {
    return (
      <Preview
        inspection={inspection}
        onCancel={reset}
        onDuplicate={(previousImport) => setInspection({ ...inspection, previousImport })}
        onStarted={(id) => {
          setError('')
          setJob(null)
          setInspection(null)
          setJobId(id)
        }}
      />
    )
  }

  return (
    <div className="space-y-4">
      <div>
        <h3 className="font-medium">Import a Confluence HTML export</h3>
        <p className="mt-1 text-muted">Pages keep their hierarchy and attachments. You see a preview before anything is created.</p>
      </div>
      <div role="group" aria-label="Archive source" className="inline-flex rounded-md bg-sunken p-0.5">
        {(
          [
            ['server', `Server folder (${listing?.directory ?? '/data/import'})`],
            ['upload', 'Upload .zip'],
          ] as const
        ).map(([id, label]) => (
          <button
            key={id}
            type="button"
            aria-pressed={source === id}
            onClick={() => {
              setSource(id)
              setError('')
            }}
            className={cx(
              'h-7 rounded px-2.5 text-[13px]',
              source === id ? 'bg-canvas font-medium text-ink shadow-xs dark:bg-line-strong' : 'text-muted hover:text-ink',
            )}
          >
            {label}
          </button>
        ))}
      </div>
      <FormError>{error}</FormError>
      {source === 'server' ? (
        <ServerFolder
          listing={listing}
          loading={loading}
          reading={reading}
          onRefresh={() => {
            setError('')
            void load()
          }}
          onSelect={(name) => void inspect(name, () => api.inspectImportFile(name))}
        />
      ) : (
        <UploadArea reading={reading} maxBytes={listing?.maxUploadBytes} onFile={upload} />
      )}
      {!!listing?.history.length && <History entries={listing.history} />}
    </div>
  )
}

function ImportedPill({ previous }: { previous: PreviousImport }) {
  return (
    <span
      title={`Imported ${fullDate(previous.importedAt)} into ${previous.targetSpaceName}`}
      className="rounded-full bg-public-soft px-2 py-0.5 text-xs font-medium text-public"
    >
      Imported
    </span>
  )
}

function ServerFolder({
  listing,
  loading,
  reading,
  onRefresh,
  onSelect,
}: {
  listing: ImportListing | null
  loading: boolean
  reading: string
  onRefresh: () => void
  onSelect: (filename: string) => void
}) {
  return (
    <div className="space-y-2">
      <div className="flex items-start justify-between gap-3">
        <p className="text-[13px] text-muted">
          Copy large Confluence HTML exports into <code className="break-all">{listing?.directory ?? '/data/import'}/</code> on
          the server via SMB, SFTP or SSH.
        </p>
        <Button size="sm" onClick={onRefresh} disabled={loading}>
          <RefreshCw size={13} className={cx(loading && 'animate-spin')} /> Refresh
        </Button>
      </div>
      {!listing ? (
        loading && <Skeleton className="h-12" />
      ) : listing.files.length === 0 ? (
        <p className="rounded-lg border border-dashed px-3 py-6 text-center text-muted">No .zip files in the folder.</p>
      ) : (
        <ul className="divide-y overflow-hidden rounded-lg border">
          {listing.files.map((f) => (
            <li key={f.filename}>
              <button
                type="button"
                disabled={!!reading}
                onClick={() => onSelect(f.filename)}
                className="flex w-full items-center gap-3 px-3 py-2 text-left hover:bg-sunken disabled:cursor-default"
              >
                {reading === f.filename ? (
                  <LoaderCircle size={16} className="shrink-0 animate-spin text-muted" />
                ) : (
                  <FileArchive size={16} className="shrink-0 text-muted" />
                )}
                <span className="min-w-0 flex-1">
                  <span className="block font-medium break-all">{f.filename}</span>
                  <span className="block text-[13px] text-muted">
                    {reading === f.filename ? 'Reading…' : `${formatBytes(f.sizeBytes)} · ${fullDate(f.modifiedAt)}`}
                  </span>
                </span>
                {f.previousImport && <ImportedPill previous={f.previousImport} />}
              </button>
            </li>
          ))}
        </ul>
      )}
    </div>
  )
}

function UploadArea({ reading, maxBytes, onFile }: { reading: string; maxBytes?: number; onFile: (file: File) => void }) {
  const [over, setOver] = useState(false)
  const input = useRef<HTMLInputElement>(null)
  return (
    <div
      onDragOver={(e) => {
        e.preventDefault()
        setOver(true)
      }}
      onDragLeave={() => setOver(false)}
      onDrop={(e) => {
        e.preventDefault()
        setOver(false)
        const file = e.dataTransfer.files[0]
        if (file && !reading) onFile(file)
      }}
      className={cx('rounded-lg border border-dashed px-4 py-8 text-center', over && 'border-accent bg-accent-soft')}
    >
      {reading ? (
        <p role="status" className="flex items-center justify-center gap-2 text-muted">
          <LoaderCircle size={16} className="animate-spin" />
          <span className="break-all">Uploading and reading {reading}…</span>
        </p>
      ) : (
        <>
          <p className="mb-2 text-muted">Drop a Confluence HTML export here, or</p>
          <Button onClick={() => input.current?.click()}>
            <Upload size={14} /> Choose .zip file
          </Button>
          {maxBytes && <p className="mt-2 text-[13px] text-faint">Up to {formatBytes(maxBytes)}</p>}
        </>
      )}
      <input
        ref={input}
        type="file"
        accept=".zip,application/zip"
        aria-label="Confluence export ZIP"
        className="hidden"
        onChange={(e) => {
          const file = e.target.files?.[0]
          e.target.value = ''
          if (file) onFile(file)
        }}
      />
    </div>
  )
}

function Warnings({ warnings }: { warnings: string[] }) {
  if (!warnings.length) return null
  return (
    <details className="rounded-lg border px-3 py-2">
      <summary className="cursor-pointer font-medium">{count(warnings.length, 'warning')}</summary>
      <ul className="mt-2 max-h-40 list-disc space-y-1 overflow-y-auto pl-5 text-[13px] break-words text-muted">
        {warnings.map((w) => (
          <li key={w}>{w}</li>
        ))}
      </ul>
    </details>
  )
}

function Preview({
  inspection,
  onCancel,
  onStarted,
  onDuplicate,
}: {
  inspection: ImportInspection
  onCancel: () => void
  onStarted: (jobId: string) => void
  onDuplicate: (previous: PreviousImport) => void
}) {
  const { settings } = useApp()
  const { spaces } = useWiki()
  const [mode, setMode] = useState<'new' | 'existing'>('new')
  const [spaceName, setSpaceName] = useState(inspection.spaceName)
  const [spaceId, setSpaceId] = useState('')
  const [visibility, setVisibility] = useState<Visibility>(settings.defaultVisibility)
  const [unwrapHome, setUnwrapHome] = useState(!!inspection.homePageTitle)
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)
  const previous = inspection.previousImport
  const target = spaceId || spaces?.[0]?.id || ''

  const submit = async (e: FormEvent) => {
    e.preventDefault()
    setBusy(true)
    setError('')
    try {
      const { jobId } = await api.startImport({
        source: inspection.source,
        ...(inspection.source === 'upload' ? { uploadToken: inspection.uploadToken } : { filename: inspection.filename }),
        spaceMode: mode,
        ...(mode === 'new' ? { spaceName: spaceName.trim() } : { spaceId: target }),
        visibility,
        unwrapHome,
        ignoreDuplicate: !!previous,
      })
      onStarted(jobId)
    } catch (err) {
      const data = err instanceof ApiError ? (err.data as { previousImport?: PreviousImport } | null) : null
      if (data?.previousImport) onDuplicate(data.previousImport)
      else setError(errorMessage(err))
      setBusy(false)
    }
  }

  return (
    <form onSubmit={submit} className="space-y-5">
      <div className="rounded-lg border bg-sunken px-4 py-3">
        <p className="text-[13px] break-all text-muted">
          {inspection.filename} · {formatBytes(inspection.sizeBytes)}
        </p>
        <h3 className="text-base font-semibold break-words">
          {inspection.spaceName}
          {inspection.spaceKey && <span className="ml-2 text-[13px] font-normal text-faint">{inspection.spaceKey}</span>}
        </h3>
        <p className="text-muted">
          {count(inspection.pageCount, 'page')} · {count(inspection.attachmentCount, 'attachment')}
        </p>
      </div>

      {previous && (
        <div role="alert" className="flex gap-3 rounded-lg border-2 border-private bg-private-soft px-4 py-3">
          <TriangleAlert size={20} className="mt-0.5 shrink-0 text-private" />
          <div>
            <p className="font-semibold">Already imported</p>
            <p className="break-words">
              This archive was already imported on {fullDate(previous.importedAt)} (originally{' '}
              <code className="break-all">{previous.filename}</code> into {previous.targetSpaceName}).
            </p>
            <p className="mt-1 text-[13px] text-muted">Importing it again creates a second copy of every page.</p>
          </div>
        </div>
      )}

      <fieldset className="space-y-2">
        <legend className="mb-1 font-medium">Target space</legend>
        <label className="flex items-center gap-2">
          <input type="radio" name="space-mode" checked={mode === 'new'} onChange={() => setMode('new')} />
          Create new space
        </label>
        {mode === 'new' && (
          <Field label="Space name" value={spaceName} onChange={(e) => setSpaceName(e.target.value)} maxLength={200} required />
        )}
        <label className={cx('flex items-center gap-2', !spaces?.length && 'opacity-50')}>
          <input
            type="radio"
            name="space-mode"
            checked={mode === 'existing'}
            disabled={!spaces?.length}
            onChange={() => setMode('existing')}
          />
          Import into existing space
        </label>
        {mode === 'existing' && (
          <select aria-label="Existing space" className="field" value={target} onChange={(e) => setSpaceId(e.target.value)}>
            {spaces?.map((s) => (
              <option key={s.id} value={s.id}>
                {s.icon} {s.name}
              </option>
            ))}
          </select>
        )}
      </fieldset>

      <div>
        <label htmlFor="import-visibility" className="mb-1 block font-medium">
          Page visibility
        </label>
        <select
          id="import-visibility"
          className="field"
          value={visibility}
          onChange={(e) => setVisibility(e.target.value as Visibility)}
        >
          {VISIBILITY_ORDER.map((v) => (
            <option key={v} value={v}>
              {VISIBILITY[v].label} – {VISIBILITY[v].hint}
            </option>
          ))}
        </select>
      </div>

      {inspection.homePageTitle && (
        <label className="flex items-start gap-2">
          <input type="checkbox" className="mt-1" checked={unwrapHome} onChange={(e) => setUnwrapHome(e.target.checked)} />
          <span>
            <span className="block font-medium">Unwrap Confluence “{inspection.homePageTitle}” wrapper page</span>
            <span className="block text-[13px] text-muted">
              Its subpages become top-level pages.{' '}
              {inspection.homePageEmpty
                ? 'The page itself only holds Confluence widgets and is left out.'
                : 'The page itself has content of its own and is kept.'}
            </span>
          </span>
        </label>
      )}

      <Warnings warnings={inspection.warnings} />
      <FormError>{error}</FormError>
      <div className="flex justify-end gap-2">
        <Button onClick={onCancel}>Cancel</Button>
        <Button type="submit" variant={previous ? 'danger' : 'primary'} loading={busy}>
          {previous ? 'Import anyway' : 'Start import'}
        </Button>
      </div>
    </form>
  )
}

function JobView({ job, directory, onDone }: { job: ImportJob; directory: string; onDone: () => void }) {
  const { refresh } = useWiki()
  const navigate = useNavigate()

  if (job.status === 'failed') {
    return (
      <div className="space-y-4">
        <div role="alert" className="rounded-lg bg-danger-soft px-4 py-3 text-danger">
          <p className="font-semibold">Import failed</p>
          <p className="break-words">{job.error}</p>
          <p className="mt-1 text-[13px]">Nothing was added to the wiki.</p>
        </div>
        <Warnings warnings={job.warnings} />
        <Button onClick={onDone}>
          <ArrowLeft size={14} /> Back
        </Button>
      </div>
    )
  }

  if (job.status === 'running') {
    const total = job.pagesTotal + job.attachmentsTotal
    const percent = total ? Math.round(((job.pagesDone + job.attachmentsDone) / total) * 100) : 0
    return (
      <div className="space-y-3">
        <h3 className="font-medium break-all">Importing {job.filename}</h3>
        <p role="status" className="flex items-center gap-2 text-muted">
          <LoaderCircle size={14} className="animate-spin" /> {PHASES[job.phase]}…
        </p>
        <div
          role="progressbar"
          aria-label="Import progress"
          aria-valuemin={0}
          aria-valuemax={100}
          aria-valuenow={percent}
          className="h-2 overflow-hidden rounded-full bg-sunken"
        >
          <div className="h-full bg-accent-solid transition-[width]" style={{ width: `${percent}%` }} />
        </div>
        <p className="text-[13px] text-muted">
          Pages {job.pagesDone} / {job.pagesTotal} · Attachments {job.attachmentsDone} / {job.attachmentsTotal}
        </p>
        <p className="text-[13px] text-faint">You can leave this page; the import continues on the server.</p>
      </div>
    )
  }

  return (
    <div className="space-y-4">
      <div className="flex gap-3 rounded-lg border bg-public-soft px-4 py-3">
        <CircleCheck size={20} className="mt-0.5 shrink-0 text-public" />
        <div className="min-w-0 flex-1">
          <h3 className="font-semibold">Import complete</h3>
          <p className="break-words">
            {count(job.pagesDone, 'page')} and {count(job.attachmentsDone, 'attachment')} imported into {job.spaceName}.
          </p>
        </div>
      </div>
      {job.source === 'server' && (
        <p className="rounded-lg border border-private bg-private-soft px-4 py-3">
          Import successful. It is recommended to remove <code className="font-semibold break-all">{job.filename}</code> from{' '}
          <code className="break-all">{directory}/</code>.
        </p>
      )}
      <Warnings warnings={job.warnings} />
      <div className="flex justify-end gap-2">
        <Button onClick={onDone}>Import another</Button>
        <Button
          variant="primary"
          onClick={() => {
            refresh()
            navigate(spaceHref(job.spaceSlug))
          }}
        >
          Open space <ArrowRight size={14} />
        </Button>
      </div>
    </div>
  )
}

function History({ entries }: { entries: ImportHistoryEntry[] }) {
  return (
    <section className="border-t pt-4">
      <h3 className="mb-2 font-medium">Recent imports</h3>
      <ul className="divide-y text-[13px]">
        {entries.map((h) => (
          <li key={h.id} className="flex flex-wrap items-baseline gap-x-2 py-1.5">
            <span className="min-w-0 font-medium break-all">{h.filename}</span>
            <span className="text-muted">
              →{' '}
              {h.targetSpaceSlug ? (
                <Link to={spaceHref(h.targetSpaceSlug)} className="text-accent hover:underline">
                  {h.targetSpaceName}
                </Link>
              ) : (
                `${h.targetSpaceName} (deleted)`
              )}
            </span>
            <span className="ml-auto text-faint">
              {count(h.pagesImported, 'page')} · {count(h.attachmentsImported, 'file')} · {fullDate(h.importedAt)}
            </span>
          </li>
        ))}
      </ul>
    </section>
  )
}
