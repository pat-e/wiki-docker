import { Download, RefreshCw, Trash2 } from 'lucide-react'
import { useCallback, useEffect, useRef, useState, type FormEvent } from 'react'
import { useApp } from '@/context/AppContext'
import { useWiki } from '@/context/WikiContext'
import { api, backupUrl, errorMessage } from '@/lib/api'
import type { BackupInspection, BackupListing, BackupSettings, BackupSource, BackupStatus } from '@/lib/types'
import { formatBytes, fullDate } from '@/lib/utils'
import { Button, IconButton } from '../ui/Button'
import { useFeedback } from '../ui/Feedback'
import { Field, FormError, Switch } from '../ui/Field'

const count = (n: number, label: string) => n.toLocaleString() + ' ' + label + (n === 1 ? '' : 's')

export function BackupPanel() {
  const { refresh } = useWiki()
  const { confirm, toastError } = useFeedback()
  const [data, setData] = useState<BackupStatus | null>(null)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const [selected, setSelected] = useState<BackupSource>()
  const [restoring, setRestoring] = useState(false)
  const load = useCallback(async () => {
    try {
      setData(await api.backupStatus())
      setError('')
    } catch (err) {
      setError(errorMessage(err))
    }
  }, [])

  useEffect(() => {
    void load()
  }, [load])
  useEffect(() => {
    if (!data?.status.running) return
    const timer = window.setTimeout(load, 1500)
    return () => clearTimeout(timer)
  }, [data, load])

  const run = async (filename?: string) => {
    if (
      filename &&
      !(await confirm({
        title: 'Delete this backup?',
        body: filename,
        confirmLabel: 'Delete backup',
        danger: true,
      }))
    )
      return
    setBusy(true)
    try {
      if (filename) {
        await api.deleteBackup(filename)
        if (selected?.filename === filename) setSelected(undefined)
      } else {
        await api.runBackup()
      }
    } catch (err) {
      toastError(err)
    } finally {
      await load()
      setBusy(false)
    }
  }

  if (!data) return error ? <FormError>{error}</FormError> : <p role="status">Loading backups…</p>
  const { status, backups, settings, serverTimezone } = data
  return (
    <div className="space-y-5">
      <FormError>{error}</FormError>
      <section className="flex flex-wrap items-center justify-between gap-3">
        <div role="status">
          <h3 className="font-semibold">{status.running ? 'Running ' + status.running + '…' : 'Full wiki backup'}</h3>
          <p className={status.lastStatus === 'error' ? 'text-danger' : 'text-muted'}>
            {status.lastRunAt ? fullDate(status.lastRunAt) + ' · ' + status.lastMessage : 'No backups run yet'}
          </p>
        </div>
        <Button variant="primary" loading={busy} disabled={restoring || !!status.running} onClick={() => void run()}>
          Back up now
        </Button>
      </section>
      <Schedule initial={settings} timezone={serverTimezone} onSave={load} />
      <section className="border-t pt-4">
        <div className="flex items-center justify-between gap-2">
          <h3 className="font-semibold">
            Saved backups <span className="font-normal text-muted">/data/backup/</span>
          </h3>
          <IconButton label="Refresh backups" onClick={load}>
            <RefreshCw size={15} />
          </IconButton>
        </div>
        <p className="mt-1 text-[13px] text-muted">
          Archives include private pages and password hashes. Store downloads securely.
        </p>
        {!backups.length && <p className="mt-3 text-muted">No saved backups.</p>}
        <ul className="mt-2 divide-y">
          {backups.map((file) => (
            <li key={file.filename} className="flex flex-wrap items-center justify-between gap-2 py-2">
              <div className="min-w-0">
                <p className="break-all">{file.filename}</p>
                <p className="text-xs text-muted">
                  {fullDate(file.modifiedAt)} · {formatBytes(file.sizeBytes)}
                </p>
              </div>
              <div className="flex items-center gap-2">
                <a
                  className="inline-flex items-center gap-1 text-[13px] text-accent"
                  href={backupUrl(file.filename)}
                  download
                >
                  <Download size={14} /> Download
                </a>
                <Button
                  size="sm"
                  disabled={busy || restoring}
                  onClick={() => setSelected({ source: 'backup', filename: file.filename })}
                >
                  Restore
                </Button>
                <IconButton
                  label={'Delete ' + file.filename}
                  disabled={busy || restoring}
                  onClick={() => void run(file.filename)}
                >
                  <Trash2 size={15} />
                </IconButton>
              </div>
            </li>
          ))}
        </ul>
      </section>
      <section className="space-y-3 border-t pt-4">
        <h3 className="font-semibold">Restore from backup</h3>
        <RestoreForm files={data} selected={selected} onMerge={refresh} onBusy={setRestoring} />
      </section>
    </div>
  )
}

function Schedule({
  initial,
  timezone,
  onSave,
}: {
  initial: BackupSettings
  timezone: string
  onSave: () => Promise<void>
}) {
  const { toast, toastError } = useFeedback()
  const [draft, setDraft] = useState(initial)
  const [saving, setSaving] = useState(false)
  const update = (patch: Partial<BackupSettings>) => setDraft((d) => ({ ...d, ...patch }))
  const submit = async (e: FormEvent) => {
    e.preventDefault()
    setSaving(true)
    try {
      await api.saveBackupSettings(draft)
      await onSave()
      toast('Backup settings saved')
    } catch (err) {
      toastError(err)
    } finally {
      setSaving(false)
    }
  }
  return (
    <form className="space-y-3 border-t pt-4" onSubmit={submit}>
      <h3 className="font-semibold">Automated backups</h3>
      <div className="grid gap-3 sm:grid-cols-2">
        <label>
          <span className="mb-1 block text-[13px] font-medium">Schedule</span>
          <select
            className="field"
            value={draft.schedule}
            onChange={(e) => update({ schedule: e.target.value as BackupSettings['schedule'] })}
          >
            <option value="off">Off</option>
            <option value="daily">Daily</option>
            <option value="weekly">Weekly</option>
            <option value="monthly">Monthly</option>
          </select>
        </label>
        <Field
          type="time"
          required
          label={'Time (' + timezone + ')'}
          value={draft.time}
          onChange={(e) => update({ time: e.target.value })}
        />
        {draft.schedule === 'weekly' && (
          <label>
            <span className="mb-1 block text-[13px] font-medium">Day of week</span>
            <select
              className="field"
              value={draft.weekday}
              onChange={(e) => update({ weekday: Number(e.target.value) })}
            >
              {['Sunday', 'Monday', 'Tuesday', 'Wednesday', 'Thursday', 'Friday', 'Saturday'].map((day, i) => (
                <option key={day} value={i}>
                  {day}
                </option>
              ))}
            </select>
          </label>
        )}
        {draft.schedule === 'monthly' && (
          <Field
            label="Day of month (1–28)"
            type="number"
            min={1}
            max={28}
            required
            value={draft.monthday || ''}
            onChange={(e) => update({ monthday: Number(e.target.value) })}
          />
        )}
        <Field
          label="Keep last N backups"
          type="number"
          min={1}
          max={365}
          required
          value={draft.retainCount || ''}
          onChange={(e) => update({ retainCount: Number(e.target.value) })}
        />
      </div>
      <Switch
        label="Skip if nothing changed since last backup"
        hint="Skipped runs keep every saved backup."
        checked={draft.skipIfUnchanged}
        onChange={(skipIfUnchanged) => update({ skipIfUnchanged })}
      />
      <Button type="submit" loading={saving}>
        Save backup settings
      </Button>
    </form>
  )
}

export function SetupRestore({ onBusy }: { onBusy: (busy: boolean) => void }) {
  const [files, setFiles] = useState<BackupListing>({ backups: [], importFiles: [] })
  const [error, setError] = useState('')
  useEffect(() => {
    api.setupBackups().then(setFiles, (err) => setError(errorMessage(err)))
  }, [])
  return (
    <>
      <FormError>{error}</FormError>
      <RestoreForm files={files} setup onBusy={onBusy} />
    </>
  )
}

function RestoreForm({
  files,
  setup = false,
  selected,
  onMerge,
  onBusy,
}: {
  files: BackupListing
  setup?: boolean
  selected?: BackupSource
  onMerge?: () => void
  onBusy: (busy: boolean) => void
}) {
  const { boot, setLoginOpen } = useApp()
  const { confirm, toast } = useFeedback()
  const [preview, setPreview] = useState<BackupInspection>()
  const [mode, setMode] = useState<'merge' | 'overwrite'>(setup ? 'overwrite' : 'merge')
  const [busy, setBusy] = useState('')
  const [message, setMessage] = useState('')
  const [error, setError] = useState('')
  const panel = useRef<HTMLDivElement>(null)
  const sequence = useRef(0)

  const inspect = useCallback(
    async (source: BackupSource | File) => {
      const id = ++sequence.current
      setPreview(undefined)
      setMessage('')
      setBusy('Reading archive…')
      setError('')
      setMode(setup ? 'overwrite' : 'merge')
      try {
        const result = await api.inspectBackup(setup, source)
        if (id === sequence.current) setPreview(result)
      } catch (err) {
        if (id === sequence.current) setError(errorMessage(err))
      } finally {
        if (id === sequence.current) setBusy('')
      }
    },
    [setup],
  )

  useEffect(() => {
    if (selected) void inspect(selected)
  }, [selected, inspect])

  useEffect(() => {
    if (preview || error) panel.current?.scrollIntoView({ block: 'nearest' })
  }, [preview, error])

  useEffect(() => {
    if (preview?.source === 'backup' && !files.backups.some((file) => file.filename === preview.filename))
      setPreview(undefined)
  }, [files, preview])

  const restore = async () => {
    if (!preview) return
    if (
      !setup &&
      mode === 'overwrite' &&
      !(await confirm({
        title: 'Replace the entire wiki?',
        body: 'This replaces all accounts, pages, settings and uploads and signs everyone out. Changes made since this backup will be lost.',
        danger: true,
        requireText: 'OVERWRITE',
        confirmLabel: 'Replace wiki',
      }))
    )
      return
    onBusy(true)
    setBusy('Restoring wiki…')
    setError('')
    try {
      const result = await api.restoreBackup(setup, preview, mode)
      const summary =
        `Restored ${count(result.spacesRestored, 'space')}, ${count(result.pagesRestored, 'page')} and ${count(result.attachmentsRestored, 'attachment')}.` +
        (mode === 'merge' ? ` ${count(result.pagesRenamed, 'page')} renamed.` : '')
      setPreview(undefined)
      if (result.reloginRequired) {
        toast(summary)
        await boot()
        setLoginOpen(true)
      } else {
        setMessage(summary)
        onMerge?.()
      }
    } catch (err) {
      setError(errorMessage(err))
      if (preview.source === 'upload') setPreview(undefined)
    } finally {
      onBusy(false)
      setBusy('')
    }
  }

  const choices = [
    ...files.backups.map(({ filename, sizeBytes }) => ({ source: 'backup' as const, filename, sizeBytes })),
    ...files.importFiles.map(({ filename, sizeBytes }) => ({ source: 'import' as const, filename, sizeBytes })),
  ]

  return (
    <div ref={panel} className="space-y-3">
      {choices.length > 0 && (
        <label className="block">
          <span className="mb-1 block text-[13px] font-medium">Server archive</span>
          <select
            disabled={!!busy}
            className="field"
            value=""
            onChange={(e) => {
              void inspect(choices[Number(e.target.value)])
            }}
          >
            <option value="" disabled>
              Choose a .7z backup…
            </option>
            {choices.map((file, i) => (
              <option key={file.source + '/' + file.filename} value={i}>
                /data/{file.source}/{file.filename} · {formatBytes(file.sizeBytes)}
              </option>
            ))}
          </select>
        </label>
      )}
      <Field
        label="Upload a .7z backup (up to 512 MiB)"
        type="file"
        accept=".7z"
        disabled={!!busy}
        onChange={(e) => {
          const file = e.target.files?.[0]
          if (file) void inspect(file)
          e.target.value = ''
        }}
      />
      <FormError>{error}</FormError>
      {(busy || message) && <p role="status">{busy || message}</p>}
      {preview && (
        <div className="space-y-3 rounded-lg border bg-sunken p-3">
          <div className="break-words">
            <p className="font-medium">{preview.filename}</p>
            <p className="text-[13px] text-muted">
              {fullDate(preview.manifest.createdAt)} · {formatBytes(preview.sizeBytes)}
            </p>
          </div>
          <dl className="grid grid-cols-2 gap-2 text-[13px]">
            {Object.entries(preview.manifest.stats).map(([label, count]) => (
              <div className="flex gap-1" key={label}>
                <dt className="order-last">{label === 'uploadFiles' ? 'upload files' : label}</dt>
                <dd className="font-semibold">{count}</dd>
              </div>
            ))}
          </dl>
          {!setup && (
            <fieldset className="space-y-2" disabled={!!busy}>
              <legend className="mb-1 font-medium">Restore mode</legend>
              <label className="flex items-start gap-2">
                <input
                  type="radio"
                  name="mode"
                  className="mt-1"
                  checked={mode === 'merge'}
                  onChange={() => setMode('merge')}
                />
                Merge — keep existing pages and add “(restored)” to conflicting titles.
              </label>
              <label className="flex items-start gap-2 text-danger">
                <input
                  type="radio"
                  name="mode"
                  className="mt-1"
                  checked={mode === 'overwrite'}
                  onChange={() => setMode('overwrite')}
                />
                Overwrite — replace the entire wiki and sign everyone out.
              </label>
            </fieldset>
          )}
          <Button variant={!setup && mode === 'overwrite' ? 'danger' : 'primary'} loading={!!busy} onClick={restore}>
            {setup ? 'Restore wiki' : mode === 'merge' ? 'Merge backup' : 'Overwrite wiki'}
          </Button>
        </div>
      )}
    </div>
  )
}
