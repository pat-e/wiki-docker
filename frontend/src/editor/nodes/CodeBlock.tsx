import CodeBlockLowlight from '@tiptap/extension-code-block-lowlight'
import { NodeViewContent, NodeViewWrapper, ReactNodeViewRenderer, type NodeViewProps } from '@tiptap/react'
import { Check, Copy } from 'lucide-react'
import { useEffect, useRef, useState } from 'react'
import { copyText, cx } from '@/lib/utils'
import { canonicalLanguage, LANGUAGE_OPTIONS, languageName, lowlight } from '../languages'

function CodeBlockView({ node, editor, updateAttributes }: NodeViewProps) {
  const [copied, setCopied] = useState(false)
  const timer = useRef(0)
  useEffect(() => () => clearTimeout(timer.current), [])

  const language = node.attrs.language as string | null
  const current = language ? canonicalLanguage(language) : ''
  const known = !current || LANGUAGE_OPTIONS.some((l) => l.id === current)

  const copy = async () => {
    if (!(await copyText(node.textContent))) return
    setCopied(true)
    clearTimeout(timer.current)
    timer.current = window.setTimeout(() => setCopied(false), 1800)
  }

  return (
    <NodeViewWrapper className="code-block">
      <div
        contentEditable={false}
        className="flex h-8 items-center justify-between gap-2 border-b pr-1 pl-2 text-xs text-muted select-none"
      >
        {editor.isEditable ? (
          <select
            aria-label="Code language"
            value={current}
            onChange={(e) => updateAttributes({ language: e.target.value || null })}
            className="h-6 rounded bg-transparent px-1 hover:bg-sunken"
          >
            <option value="">Auto-detect</option>
            {!known && <option value={current}>{language}</option>}
            {LANGUAGE_OPTIONS.map((l) => (
              <option key={l.id} value={l.id}>
                {l.name}
              </option>
            ))}
          </select>
        ) : (
          <span className="px-1">{language ? languageName(language) : 'Code'}</span>
        )}
        <button
          type="button"
          onClick={() => void copy()}
          className={cx(
            'inline-flex h-6 items-center gap-1 rounded px-1.5 hover:bg-sunken',
            copied ? 'text-public' : 'hover:text-ink',
          )}
        >
          {copied ? <Check size={13} /> : <Copy size={13} />}
          <span aria-live="polite">{copied ? 'Copied!' : 'Copy'}</span>
        </button>
      </div>
      <pre spellCheck={false}>
        <NodeViewContent as="code" />
      </pre>
    </NodeViewWrapper>
  )
}

export const CodeBlockWithCopy = CodeBlockLowlight.extend({
  addNodeView() {
    return ReactNodeViewRenderer(CodeBlockView)
  },
  addKeyboardShortcuts() {
    return {
      ...this.parent?.(),
      Tab: ({ editor }) => editor.isActive(this.name) && editor.commands.insertContent('  '),
    }
  },
}).configure({ lowlight })
