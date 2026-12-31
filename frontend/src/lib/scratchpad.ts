import { generateHTML, type JSONContent } from '@tiptap/core'
import { viewerExtensions } from '@/editor/extensions'

/** Treat note text literally, except for complete fenced code blocks. TipTap escapes the HTML. */
export function scratchpadContent(contentText: string) {
  const lines = contentText.split(/\r?\n/)
  const content: JSONContent[] = []
  const text = (value: string) => value ? [{ type: 'text', text: value }] : []
  let unmatched = false
  for (let i = 0; i < lines.length; i++) {
    const fence = /^```([\w+-]*)\s*$/.exec(lines[i])
    if (fence && !unmatched) {
      let end = i + 1
      while (end < lines.length && !/^```\s*$/.test(lines[end])) end++
      if (end < lines.length) {
        content.push({
          type: 'codeBlock',
          attrs: { language: fence[1] || null },
          content: text(lines.slice(i + 1, end).join('\n')),
        })
        i = end
        continue
      }
      unmatched = true
    }
    content.push({ type: 'paragraph', content: text(lines[i]) })
  }
  const contentJson = { type: 'doc', content }
  return { contentJson, contentText, contentHtml: generateHTML(contentJson, viewerExtensions) }
}
