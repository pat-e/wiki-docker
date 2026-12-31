import type { JSONContent } from '@tiptap/core'
import { EditorContent, useEditor } from '@tiptap/react'
import { viewerExtensions } from './extensions'
import { PageIdProvider } from './PageIdContext'
import { useContentLinks } from './useContentLinks'

/** Read-only rendering through the editor schema, so live blocks and copy buttons work while reading. */
export function PageViewer({ pageId, content }: { pageId: string; content: JSONContent }) {
  const onClick = useContentLinks(false)
  const editor = useEditor({
    editable: false,
    content,
    extensions: viewerExtensions,
    shouldRerenderOnTransaction: false,
    // A read-only document isn't a text box; keep it out of the tab order and the accessibility role.
    editorProps: { attributes: { role: 'document', tabindex: '-1' } },
  })
  return (
    <PageIdProvider value={pageId}>
      <EditorContent editor={editor} className="wiki-content" onClick={onClick} />
    </PageIdProvider>
  )
}
