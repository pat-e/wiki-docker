import { CornerUpLeft, Download, File, FileArchive, FileText, Image, Trash2, Upload, type LucideIcon } from 'lucide-react'
import { useRef, useState } from 'react'
import { api } from '@/lib/api'
import type { Attachment, Page } from '@/lib/types'
import { formatBytes, fullDate, relativeTime } from '@/lib/utils'
import { Button, IconButton } from '../ui/Button'
import { ImageLightbox } from '../ui/ImageLightbox'
import { useFeedback } from '../ui/Feedback'

function iconFor(a: Attachment): LucideIcon {
  if (a.isImage) return Image
  if (/zip|tar|gzip|7z|rar|compressed/.test(a.mimeType)) return FileArchive
  if (/pdf|text|document|msword/.test(a.mimeType)) return FileText
  return File
}

interface Props {
  page: Page
  onChange: (next: (p: Page) => Page) => void
  /** Present while editing. */
  onInsert?: (a: Attachment) => void
}

export function AttachmentsSection({ page, onChange, onInsert }: Props) {
  const { confirm, toast, toastError } = useFeedback()
  const [busy, setBusy] = useState(false)
  const [viewing, setViewing] = useState<number | null>(null)
  const input = useRef<HTMLInputElement>(null)
  const list = page.attachments ?? []
  if (list.length === 0 && !page.canEdit) return null
  const images = list.filter((a) => a.isImage)

  const upload = async (files: File[]) => {
    setBusy(true)
    for (const file of files) {
      try {
        const a = await api.upload(file, page.id)
        onChange((p) => ({ ...p, attachments: [a, ...(p.attachments ?? [])] }))
      } catch (err) {
        toastError(err)
      }
    }
    setBusy(false)
  }

  const remove = async (a: Attachment) => {
    const ok = await confirm({
      title: `Delete ${a.filename}?`,
      body: 'Images and links on this page that use the file will stop working, including in older versions.',
      confirmLabel: 'Delete file',
      danger: true,
    })
    if (!ok) return
    try {
      await api.deleteAttachment(a.id)
      onChange((p) => ({ ...p, attachments: p.attachments?.filter((x) => x.id !== a.id) }))
      toast(`Deleted ${a.filename}`)
    } catch (err) {
      toastError(err)
    }
  }

  return (
    <section aria-label="Attachments" className="mt-14 border-t pt-4">
      <div className="flex h-8 items-center justify-between">
        <h2 className="font-semibold">
          Attachments {list.length > 0 && <span className="font-normal text-faint">{list.length}</span>}
        </h2>
        {page.canEdit && (
          <>
            <input
              ref={input}
              type="file"
              multiple
              hidden
              onChange={(e) => {
                const files = [...(e.target.files ?? [])]
                e.target.value = ''
                void upload(files)
              }}
            />
            <Button size="sm" variant="ghost" loading={busy} onClick={() => input.current?.click()}>
              {!busy && <Upload size={14} />} Upload
            </Button>
          </>
        )}
      </div>
      {list.length > 0 && (
        <ul className="mt-2 divide-y">
          {list.map((a) => {
            const Icon = iconFor(a)
            return (
              <li key={a.id} className="flex items-center gap-3 py-2">
                <Icon size={16} className="shrink-0 text-faint" />
                <div className="min-w-0 flex-1">
                  {a.isImage ? (
                    <button
                      type="button"
                      onClick={() => setViewing(images.indexOf(a))}
                      className="block max-w-full truncate text-left hover:text-accent hover:underline"
                    >
                      {a.filename}
                    </button>
                  ) : (
                    <a href={a.url} target="_blank" rel="noopener noreferrer" className="block truncate hover:text-accent hover:underline">
                      {a.filename}
                    </a>
                  )}
                  <p className="text-xs text-muted" title={fullDate(a.createdAt)}>
                    {formatBytes(a.sizeBytes)} · {relativeTime(a.createdAt)}
                    {a.uploadedByName && ` · ${a.uploadedByName}`}
                  </p>
                </div>
                {onInsert && (
                  <Button size="sm" variant="ghost" onClick={() => onInsert(a)}>
                    <CornerUpLeft size={14} /> Insert
                  </Button>
                )}
                <a
                  href={`${a.url}?download=1`}
                  download={a.filename}
                  aria-label={`Download ${a.filename}`}
                  title="Download"
                  className="grid size-7 place-items-center rounded-md text-muted hover:bg-sunken hover:text-ink"
                >
                  <Download size={15} />
                </a>
                {page.canEdit && (
                  <IconButton label={`Delete ${a.filename}`} size="sm" onClick={() => void remove(a)}>
                    <Trash2 size={15} />
                  </IconButton>
                )}
              </li>
            )
          })}
        </ul>
      )}
      {viewing !== null && (
        <ImageLightbox
          items={images.map((a) => ({ src: a.url, title: a.filename, filename: a.filename }))}
          initialIndex={viewing}
          onClose={() => setViewing(null)}
        />
      )}
    </section>
  )
}
