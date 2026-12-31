import { canonicalLanguage, lowlight } from './languages'

const brushes: Record<string, string> = {
  jscript: 'javascript',
  ps: 'powershell',
  'c-sharp': 'csharp',
  'c#': 'csharp',
  'html/xml': 'xml',
  xhtml: 'xml',
  xslt: 'xml',
  patch: 'diff',
  vb: 'vbnet',
  plain: 'plaintext',
  none: 'plaintext',
}

function languageId(brush: string) {
  const name = brush.trim().toLowerCase()
  if (Object.hasOwn(Object.prototype, name)) return
  const id = canonicalLanguage(brushes[name] ?? name)
  return lowlight.registered(id) ? id : undefined
}

function replaceBlock(target: Element, text: string, language?: string, title?: string) {
  const doc = target.ownerDocument
  if (title?.trim()) {
    const paragraph = doc.createElement('p')
    const strong = doc.createElement('strong')
    strong.textContent = title.trim()
    paragraph.append(strong)
    target.before(paragraph)
  }
  const pre = doc.createElement('pre')
  const code = doc.createElement('code')
  if (language) code.className = 'language-' + language
  code.textContent = text.replaceAll('\u00a0', ' ')
  pre.append(code)
  target.replaceWith(pre)
}

// Detached clipboard HTML has no layout, so innerText cannot supply the line breaks.
function codeText(root: Element): string {
  for (const block of root.querySelectorAll('p, div')) {
    if (block.childNodes.length === 1 && block.firstChild?.nodeName === 'BR') block.replaceChildren()
    if (block.previousSibling?.nodeType === Node.TEXT_NODE && block.previousSibling.textContent?.trim()) {
      block.before('\n')
    }
    if (block.nextSibling) block.after('\n')
  }
  root.querySelectorAll('br').forEach((br) => br.replaceWith('\n'))
  return root.textContent ?? ''
}

function serverBlock(source: Element) {
  const panel = source.closest('.code.panel')
  const highlighter = source.closest('.syntaxhighlighter')
  const table = source.matches('td') ? source.closest('table') : null
  const target = panel ?? source.closest('.codeContent') ?? highlighter ?? table ?? source
  const params = target.getAttribute('data-syntaxhighlighter-params')
    ?? target.querySelector('[data-syntaxhighlighter-params]')?.getAttribute('data-syntaxhighlighter-params')
  const brush = params?.match(/\bbrush:\s*([^;\s]+)/i)?.[1]
  const token = source.querySelector('.line code[class]')?.classList[0]
  // Utility classes such as nogutter and collapsed aren't registered languages.
  const classLanguage = Array.from(highlighter?.classList ?? [], languageId).find(Boolean)
  const language = brush ? languageId(brush) : classLanguage ?? (token && languageId(token))
  const title = panel?.querySelector('.codeHeader, .panelHeader')?.textContent ?? ''

  if (source.matches('pre')) {
    replaceBlock(target, codeText(source), language, title)
    return
  }
  // Start at the code cell so the gutter and its numbered lines are never included.
  const lines = source.querySelectorAll('.line')
  if (!lines.length) return
  const text = Array.from(lines, (line) => {
    const value = line.textContent ?? ''
    return value.trim() ? value : ''
  }).join('\n')
  replaceBlock(target, text, language, title)
}

function editBlock(macro: Element) {
  const body = macro.querySelector('.wysiwyg-macro-body')
  if (!body) return
  const params = macro.getAttribute('data-macro-parameters') ?? ''
  const language = params.match(/(?:^|\|)language=([^|]+)/i)?.[1]
  const title = params.match(/(?:^|\|)title=([^|]+)/i)?.[1]
  replaceBlock(macro, codeText(body.querySelector('pre') ?? body), language && languageId(language), title)
}

function cloudBlock(block: Element) {
  const content = block.querySelector('pre') ?? block.querySelector('code')
  if (!content) return
  block.querySelectorAll('.linenumber, [data-ds--code--line-number]').forEach((number) => number.remove())
  const language = block.getAttribute('data-language')
    ?? block.querySelector('[data-language]')?.getAttribute('data-language')
    ?? [block, content, content.querySelector('code')].flatMap((el) => [...(el?.classList ?? [])])
      .find((name) => name.startsWith('language-'))?.slice(9)
  replaceBlock(block, codeText(content), language && languageId(language))
}

export function normalizeConfluenceCode(doc: Document) {
  const macros = 'table.wysiwyg-macro:is([data-macro-name="code"], [data-macro-name="noformat"])'
  const cloud = '[data-node-type="codeBlock"], .code-block'
  for (const source of doc.querySelectorAll(`${macros}, ${cloud}, pre.syntaxhighlighter-pre, td.code`)) {
    // Replacing an outer wrapper also removes any nested matches from the document.
    if (!source.isConnected) continue
    if (source.matches(macros)) editBlock(source)
    else if (source.matches(cloud)) cloudBlock(source)
    else serverBlock(source)
  }
}
