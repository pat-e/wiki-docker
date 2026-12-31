import { RotateCcw } from 'lucide-react'
import { useEffect, useState } from 'react'
import { PageViewer } from '@/editor/PageViewer'
import { api, errorMessage } from '@/lib/api'
import type { Page, PageRevision } from '@/lib/types'
import { cx, fullDate, relativeTime } from '@/lib/utils'
import { Skeleton } from '../ui/Bits'
import { Button } from '../ui/Button'
import { useFeedback } from '../ui/Feedback'
import { FormError } from '../ui/Field'
import { Modal } from '../ui/Modal'

interface Props {
  page: Page
  onClose: () => void
  onRestored: (page: Page, version: number) => void
}

export function HistoryModal({ page, onClose, onRestored }: Props) {
  const { confirm } = useFeedback()
  const [list, setList] = useState<PageRevision[] | null>(null)
  const [version, setVersion] = useState(page.version)
  const [detail, setDetail] = useState<PageRevision | null>(null)
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)

  useEffect(() => {
    api.revisions(page.id).then(setList, (err) => setError(errorMessage(err)))
  }, [page.id])

  useEffect(() => {
    const ctrl = new AbortController()
    setDetail(null)
    api.revision(page.id, version, ctrl.signal).then(
      (r) => {
        setDetail(r)
        setError('')
      },
      (err) => !ctrl.signal.aborted && setError(errorMessage(err)),
    )
    return () => ctrl.abort()
  }, [page.id, version])

  const isCurrent = version === page.version

  const restore = async () => {
    const ok = await confirm({
      title: `Restore version ${version}?`,
      body: `The page goes back to how it was on ${fullDate(detail?.createdAt)}. The current version stays in the history.`,
      confirmLabel: 'Restore version',
    })
    if (!ok) return
    setBusy(true)
    try {
      onRestored(await api.restoreRevision(page.id, version), version)
    } catch (err) {
      setError(errorMessage(err))
      setBusy(false)
    }
  }

  return (
    <Modal title="Version history" onClose={onClose} width="max-w-5xl" className="h-[84vh]" bare>
      <div className="flex h-full flex-col md:flex-row">
        <div className="flex shrink-0 flex-col border-b max-md:max-h-[34%] md:w-72 md:border-r md:border-b-0">
          <h2 className="px-4 pt-4 pb-2 text-base font-semibold">Version history</h2>
          <ol className="min-h-0 flex-1 overflow-y-auto px-2 pb-3">
            {!list && !error && [0, 1, 2].map((i) => <Skeleton key={i} className="m-2 h-9" />)}
            {list?.map((r) => (
              <li key={r.id}>
                <button
                  type="button"
                  aria-current={r.version === version}
                  onClick={() => setVersion(r.version)}
                  className={cx('w-full rounded-md px-2.5 py-2 text-left', r.version === version ? 'bg-accent-soft' : 'hover:bg-sunken')}
                >
                  <span className="flex items-baseline justify-between gap-2">
                    <span className="font-medium">
                      Version {r.version}
                      {r.version === page.version && <span className="font-normal text-muted"> (current)</span>}
                    </span>
                    <time dateTime={r.createdAt} title={fullDate(r.createdAt)} className="shrink-0 text-xs text-muted">
                      {relativeTime(r.createdAt)}
                    </time>
                  </span>
                  <span className="block truncate text-[13px] text-muted">
                    {r.createdByName || 'Deleted account'}
                    {r.changeNote && `: ${r.changeNote}`}
                  </span>
                </button>
              </li>
            ))}
          </ol>
        </div>
        <div className="flex min-h-0 min-w-0 flex-1 flex-col">
          <div className="flex min-h-14 shrink-0 items-center justify-between gap-3 border-b px-5">
            <p className="min-w-0 truncate text-muted">{detail ? fullDate(detail.createdAt) : ' '}</p>
            <div className="flex gap-2">
              {page.canEdit && !isCurrent && (
                <Button variant="primary" disabled={!detail} loading={busy} onClick={() => void restore()}>
                  <RotateCcw size={14} /> Restore this version
                </Button>
              )}
              <Button onClick={onClose}>Close</Button>
            </div>
          </div>
          <div className="min-h-0 flex-1 overflow-y-auto px-6 py-6">
            <FormError>{error}</FormError>
            {!detail && !error && <Skeleton className="h-8 w-1/2" />}
            {detail?.contentJson && (
              <>
                <h3 className="mb-5 text-[1.75rem] leading-tight font-semibold tracking-[-0.02em]">{detail.title}</h3>
                <PageViewer key={detail.id} pageId={page.id} content={detail.contentJson} attachments={page.attachments} />
              </>
            )}
          </div>
        </div>
      </div>
    </Modal>
  )
}
