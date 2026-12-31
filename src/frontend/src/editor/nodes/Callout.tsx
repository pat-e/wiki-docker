import { mergeAttributes, Node } from '@tiptap/core'
import { NodeViewContent, NodeViewWrapper, ReactNodeViewRenderer, type NodeViewProps } from '@tiptap/react'
import { Info, Lightbulb, OctagonAlert, TriangleAlert, type LucideIcon } from 'lucide-react'
import { cx } from '@/lib/utils'

export type CalloutVariant = 'info' | 'tip' | 'warning' | 'danger'

export const CALLOUTS: { id: CalloutVariant; label: string; icon: LucideIcon }[] = [
  { id: 'info', label: 'Info', icon: Info },
  { id: 'tip', label: 'Tip', icon: Lightbulb },
  { id: 'warning', label: 'Warning', icon: TriangleAlert },
  { id: 'danger', label: 'Danger', icon: OctagonAlert },
]

const asVariant = (v: unknown): CalloutVariant => CALLOUTS.find((c) => c.id === v)?.id ?? 'info'

declare module '@tiptap/core' {
  interface Commands<ReturnType> {
    callout: {
      /** Wraps the selection, or changes the variant when the cursor is already in a callout. */
      setCallout: (variant: CalloutVariant) => ReturnType
      unsetCallout: () => ReturnType
    }
  }
}

function CalloutView({ node, editor, updateAttributes }: NodeViewProps) {
  const variant = asVariant(node.attrs.variant)
  const { icon: Icon, label } = CALLOUTS.find((c) => c.id === variant)!
  return (
    <NodeViewWrapper className="callout group/callout relative" data-variant={variant} role="note" aria-label={label}>
      <span className="callout-icon" contentEditable={false}>
        <Icon size={18} aria-hidden />
      </span>
      <NodeViewContent className="callout-body" />
      {editor.isEditable && (
        <div
          contentEditable={false}
          role="group"
          aria-label="Callout type"
          className="absolute -top-4 right-2 flex rounded-md border bg-raised p-0.5 opacity-0 shadow-xs transition-opacity select-none group-focus-within/callout:opacity-100 group-hover/callout:opacity-100 focus-within:opacity-100"
        >
          {CALLOUTS.map((c) => (
            <button
              key={c.id}
              type="button"
              title={c.label}
              aria-label={c.label}
              aria-pressed={c.id === variant}
              onMouseDown={(e) => e.preventDefault()}
              onClick={() => updateAttributes({ variant: c.id })}
              className={cx(
                'grid size-6 place-items-center rounded',
                c.id === variant ? 'bg-sunken text-ink' : 'text-muted hover:bg-sunken',
              )}
            >
              <c.icon size={14} />
            </button>
          ))}
        </div>
      )}
    </NodeViewWrapper>
  )
}

/** Confluence's rendered info/tip/note/warning panels, mapped to ours when pasted. */
const CONFLUENCE: [string, CalloutVariant][] = [
  ['confluence-information-macro-tip', 'tip'],
  ['confluence-information-macro-note', 'warning'],
  ['confluence-information-macro-warning', 'danger'],
]

export const Callout = Node.create({
  name: 'callout',
  group: 'block',
  content: 'block+',
  defining: true,

  addAttributes() {
    return {
      variant: {
        default: 'info',
        parseHTML: (el) =>
          CONFLUENCE.find(([cls]) => el.classList.contains(cls))?.[1] ?? asVariant(el.getAttribute('data-variant')),
        renderHTML: (attrs) => ({ 'data-variant': attrs.variant }),
      },
    }
  },

  parseHTML() {
    return [
      { tag: 'div[data-type="callout"]' },
      {
        tag: 'div.confluence-information-macro',
        contentElement: (el) => (el as HTMLElement).querySelector<HTMLElement>('.confluence-information-macro-body') ?? (el as HTMLElement),
      },
    ]
  },

  renderHTML({ HTMLAttributes }) {
    return ['div', mergeAttributes(HTMLAttributes, { 'data-type': 'callout' }), 0]
  },

  addNodeView() {
    return ReactNodeViewRenderer(CalloutView)
  },

  addCommands() {
    return {
      setCallout:
        (variant) =>
        ({ commands, editor }) =>
          editor.isActive(this.name)
            ? commands.updateAttributes(this.name, { variant })
            : commands.wrapIn(this.name, { variant }),
      unsetCallout:
        () =>
        ({ commands }) =>
          commands.lift(this.name),
    }
  },
})
