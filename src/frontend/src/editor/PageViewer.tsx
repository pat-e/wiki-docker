import type { JSONContent } from '@tiptap/core'
import { EditorContent, useEditor, type Editor } from '@tiptap/react'
import { useCallback, useRef, useState } from 'react'
import { ImageLightbox, type LightboxImage } from '@/components/ui/ImageLightbox'
import type { Attachment } from '@/lib/types'
import { viewerExtensions } from './extensions'
import { ImageLightboxProvider } from './ImageLightboxContext'
import { PageIdProvider } from './PageIdContext'
import { useContentLinks } from './useContentLinks'

function pathOf(src: string): string {
  const url = new URL(src, location.href)
  return url.origin === location.origin ? url.pathname : url.href
}

function basename(src: string): string {
  if (src.startsWith('data:')) return 'Image'
  const name = new URL(src, location.href).pathname.split('/').pop() || 'Image'
  try {
    return decodeURIComponent(name)
  } catch {
    return name
  }
}

/** The page's images in reading order, named after their attachment where there is one. */
function pageImages(editor: Editor, attachments: Attachment[]) {
  const list: (LightboxImage & { pos: number })[] = []
  editor.state.doc.descendants((node, pos) => {
    if (node.type.name !== 'image') return
    const { src, alt, title } = node.attrs as { src: string; alt: string | null; title: string | null }
    const file = attachments.find((a) => pathOf(a.url) === pathOf(src))
    // Uploads use the file name without its extension as alt text; repeating that says nothing.
    const caption = file && alt !== file.filename.replace(/\.[^.]+$/, '') ? alt || undefined : undefined
    list.push({ pos, src, caption, filename: file?.filename, title: file?.filename || alt || title || basename(src) })
  })
  return list
}

interface Props {
  pageId: string
  content: JSONContent
  attachments?: Attachment[]
}

/** Read-only rendering through the editor schema, so live blocks and copy buttons work while reading. */
export function PageViewer({ pageId, content, attachments }: Props) {
  const onClick = useContentLinks(false)
  const editor = useEditor({
    editable: false,
    content,
    extensions: viewerExtensions,
    shouldRerenderOnTransaction: false,
    // A read-only document isn't a text box; keep it out of the tab order and the accessibility role.
    editorProps: { attributes: { role: 'document', tabindex: '-1' } },
  })
  const [viewing, setViewing] = useState<{ items: LightboxImage[]; index: number } | null>(null)
  const files = useRef(attachments)
  files.current = attachments
  const openImage = useCallback(
    (pos: number) => {
      if (!editor) return
      const items = pageImages(editor, files.current ?? [])
      const index = items.findIndex((i) => i.pos === pos)
      if (index >= 0) setViewing({ items, index })
    },
    [editor],
  )
  return (
    <PageIdProvider value={pageId}>
      <ImageLightboxProvider value={openImage}>
        <EditorContent editor={editor} className="wiki-content" onClick={onClick} />
      </ImageLightboxProvider>
      {viewing && <ImageLightbox items={viewing.items} initialIndex={viewing.index} onClose={() => setViewing(null)} />}
    </PageIdProvider>
  )
}
