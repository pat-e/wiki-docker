import { Check, ImageUp, Maximize2, Replace, Trash2, X, ZoomIn, ZoomOut } from 'lucide-react'
import { useEffect, useRef, useState } from 'react'
import { api, errorMessage } from '@/lib/api'
import type { PinnedImage } from '@/lib/types'
import { cx } from '@/lib/utils'
import { Skeleton } from '../ui/Bits'
import { Button, IconButton } from '../ui/Button'
import { useFeedback } from '../ui/Feedback'
import { FormError } from '../ui/Field'
import { Modal } from '../ui/Modal'

export function PinnedImagePanel() {
  const { confirm, toastError } = useFeedback()
  const fileInput = useRef<HTMLInputElement>(null)
  const [image, setImage] = useState<PinnedImage | null>()
  const [caption, setCaption] = useState('')
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)
  const [dragging, setDragging] = useState(false)
  const [open, setOpen] = useState(false)

  function display(next: PinnedImage | null) {
    setImage(next)
    setCaption(next?.caption ?? '')
  }

  useEffect(() => {
    let stale = false
    api.pinnedImage().then(
      (img) => !stale && display(img),
      (err) => !stale && setError(errorMessage(err)),
    )
    return () => { stale = true }
  }, [])

  async function update(save: () => Promise<PinnedImage | null>) {
    if (busy) return
    setBusy(true)
    try {
      display(await save())
    } catch (err) {
      toastError(err)
    } finally {
      setBusy(false)
    }
  }

  const pick = () => fileInput.current?.click()
  const upload = (file?: File) => {
    if (file) void update(() => api.pinImage(file, caption))
  }
  if (error) return <FormError>{error}</FormError>
  if (image === undefined) return <Skeleton className="h-44" />

  return (
    <div
      className={cx('rounded-lg', dragging && 'outline-2 outline-offset-2 outline-accent')}
      aria-busy={busy}
      onDragOver={(e) => {
        e.preventDefault()
        if (e.dataTransfer.types.includes('Files')) setDragging(true)
      }}
      onDragLeave={(e) => {
        if (!e.currentTarget.contains(e.relatedTarget as Node | null)) setDragging(false)
      }}
      onDrop={(e) => {
        e.preventDefault()
        setDragging(false)
        upload(e.dataTransfer.files[0])
      }}
      onPaste={(e) => {
        const file = e.clipboardData.files[0]
        if (file) {
          e.preventDefault()
          upload(file)
        }
      }}
    >
      <input
        ref={fileInput}
        type="file"
        hidden
        accept="image/png,image/jpeg,image/gif,image/webp,image/avif"
        onChange={(e) => {
          upload(e.target.files?.[0])
          e.target.value = ''
        }}
      />
      {image ? (
        <>
          <button
            className="group relative block w-full overflow-hidden rounded-lg border bg-sidebar hover:border-line-strong"
            onClick={() => setOpen(true)}
            aria-label="Open pinned image fullscreen"
          >
            <img className="mx-auto max-h-80 object-contain" src={image.url} alt={image.caption || image.filename} />
            <span className="absolute right-2 bottom-2 rounded-md border bg-raised p-1.5 text-muted group-hover:text-ink">
              <Maximize2 size={14} />
            </span>
          </button>
          <form
            className="my-2 flex items-center gap-1 border-b pb-1"
            onSubmit={(e) => {
              e.preventDefault()
              if (caption !== image.caption) void update(() => api.updatePinnedImage(caption))
            }}
          >
            <input
              aria-label="Image caption"
              className="h-7 min-w-0 flex-1 rounded px-1 text-[13px] placeholder:text-faint hover:bg-sidebar"
              placeholder="Add a caption…"
              maxLength={300}
              value={caption}
              disabled={busy}
              onChange={(e) => setCaption(e.target.value)}
              onKeyDown={(e) => {
                if (e.key === 'Escape') setCaption(image.caption)
              }}
            />
            {caption !== image.caption && (
              <IconButton type="submit" size="sm" label="Save caption" disabled={busy}>
                <Check size={15} />
              </IconButton>
            )}
          </form>
          <div className="flex items-center justify-between gap-2">
            <Button size="sm" loading={busy} onClick={pick}>
              <Replace size={14} /> Replace
            </Button>
            <Button
              size="sm"
              variant="ghost"
              disabled={busy}
              onClick={async () => {
                if (await confirm({
                  title: 'Remove pinned image?',
                  body: 'This will delete the image and its caption from your home panel.',
                  confirmLabel: 'Remove',
                  danger: true,
                })) await update(api.removePinnedImage)
              }}
            >
              <Trash2 size={14} /> Remove
            </Button>
          </div>
          {open && <Lightbox image={image} onClose={() => setOpen(false)} />}
        </>
      ) : (
        <button
          className="flex w-full flex-col items-center gap-1 rounded-lg border border-dashed border-line-strong px-3 py-8 hover:border-accent hover:bg-sidebar"
          onClick={pick}
          disabled={busy}
        >
          <ImageUp size={22} className="mb-1 text-muted" />
          <span className="font-medium text-accent">{busy ? 'Uploading…' : 'Choose image'}</span>
          <span className="text-[13px] text-muted">Drop a file here or paste an image</span>
        </button>
      )}
    </div>
  )
}

function Lightbox({ image, onClose }: { image: PinnedImage; onClose: () => void }) {
  const [zoom, setZoom] = useState(false)
  const title = image.caption || image.filename
  const toggle = () => setZoom(!zoom)
  return (
    <Modal title={title} onClose={onClose} bare width="max-w-none" className="mt-0! h-dvh max-h-none! w-screen! rounded-none! border-0!">
      <div className="flex h-full flex-col">
        <div className="flex items-center gap-2 border-b px-4 py-2">
          <span className="min-w-0 flex-1 truncate font-medium">{title}</span>
          <IconButton label={zoom ? 'Fit image' : 'Actual size'} onClick={toggle}>
            {zoom ? <ZoomOut size={17} /> : <ZoomIn size={17} />}
          </IconButton>
          <IconButton label="Close" onClick={onClose}><X size={18} /></IconButton>
        </div>
        <div className="flex min-h-0 flex-1 overflow-auto bg-sidebar">
          <img
            alt={title}
            src={image.url}
            className={cx('m-auto shrink-0', zoom ? 'max-w-none cursor-zoom-out' : 'max-h-full cursor-zoom-in object-contain')}
            onClick={toggle}
          />
        </div>
      </div>
    </Modal>
  )
}
