import { Extension } from '@tiptap/core'
import { PluginKey } from '@tiptap/pm/state'
import Suggestion, { type SuggestionProps } from '@tiptap/suggestion'
import { filterCommands, type BlockCommand } from './commands'

export interface SlashState {
  items: BlockCommand[]
  selected: number
  rect: () => DOMRect | null
  choose: (item: BlockCommand) => void
}

/** Bridges the ProseMirror plugin, which owns the keyboard, and the React menu, which draws it. */
export class SlashStore {
  private state: SlashState | null = null
  private dismissed = false
  private listeners = new Set<() => void>()

  subscribe = (cb: () => void) => {
    this.listeners.add(cb)
    return () => void this.listeners.delete(cb)
  }
  get = () => this.state

  private set(state: SlashState | null) {
    this.state = state
    this.listeners.forEach((l) => l())
  }

  select = (selected: number) => {
    if (this.state && this.state.selected !== selected) this.set({ ...this.state, selected })
  }

  start(props: SuggestionProps<BlockCommand, BlockCommand>) {
    this.dismissed = false
    this.update(props)
  }

  update(props: SuggestionProps<BlockCommand, BlockCommand>) {
    if (this.dismissed || props.items.length === 0) return this.set(null)
    this.set({
      items: props.items,
      selected: 0,
      rect: () => props.clientRect?.() ?? null,
      choose: (item) => props.command(item),
    })
  }

  exit() {
    this.dismissed = false
    this.set(null)
  }

  keyDown(event: KeyboardEvent): boolean {
    const s = this.state
    if (!s) return false
    switch (event.key) {
      case 'ArrowDown':
        this.select((s.selected + 1) % s.items.length)
        return true
      case 'ArrowUp':
        this.select((s.selected - 1 + s.items.length) % s.items.length)
        return true
      case 'Enter':
      case 'Tab':
        s.choose(s.items[s.selected]!)
        return true
      case 'Escape':
        event.stopPropagation()
        this.dismissed = true
        this.set(null)
        return true
      default:
        return false
    }
  }
}

export const SlashCommands = Extension.create<{ store: SlashStore }>({
  name: 'slashCommands',

  addOptions() {
    return { store: new SlashStore() }
  },

  addProseMirrorPlugins() {
    const { store } = this.options
    return ['/', '{'].map((char) =>
      Suggestion<BlockCommand, BlockCommand>({
        editor: this.editor,
        char,
        pluginKey: new PluginKey(`slash-${char}`),
        decorationClass: 'slash-query',
        allow: ({ editor }) => !editor.isActive('codeBlock') && !editor.isActive('code'),
        items: ({ query }) => filterCommands(query),
        command: ({ editor, range, props }) => props.run(editor, range),
        render: () => ({
          onStart: (props) => store.start(props),
          onUpdate: (props) => store.update(props),
          onExit: () => store.exit(),
          onKeyDown: ({ event }) => store.keyDown(event),
        }),
      }),
    )
  },
})
