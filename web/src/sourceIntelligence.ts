import { acceptCompletion, autocompletion, type CompletionContext } from '@codemirror/autocomplete'
import { syntaxTree } from '@codemirror/language'
import { Prec } from '@codemirror/state'
import { closeHoverTooltips, EditorView, hoverTooltip, keymap, type Tooltip } from '@codemirror/view'
import { keywords } from './sourceLanguage'

export interface SourceLocation { file: string; library: boolean; line: number; column: number }
export interface SourceSymbol {
  id: number
  name: string
  qualifiedName?: string
  kind: string
  documentation?: string
  location?: SourceLocation
}
export interface SourceSite {
  file: string
  from: number
  to: number
  line: number
  column: number
  symbol: number
  isImport: boolean
  declaration: boolean
}
export interface SourceIndex {
  symbols: SourceSymbol[]
  sites: SourceSite[]
  scopes: { from: number; to: number; symbols: number[] }[]
  truncated: boolean
}

export interface EditorActions {
  file: string
  latest?: { document: string; index: SourceIndex }
  indexFor: (document: string) => Promise<SourceIndex | undefined>
  navigate: (target: SourceLocation, view: EditorView) => void
  references: (symbol: SourceSymbol, sites: SourceSite[], truncated: boolean) => void
  notice: (message: string) => void
}

export const symbolKind = (kind: string) => kind.replace(/([a-z])([A-Z])/g, '$1 $2')

export function siteAt(index: SourceIndex, file: string, position: number, side = 1) {
  const at = (site: SourceSite) => side < 0 ? site.from < position && position <= site.to
    : site.from <= position && position < site.to
  return index.sites.filter(site => site.file === file && at(site))
    .sort((a, b) => (a.to - a.from) - (b.to - b.from))[0]
}

function complete(context: CompletionContext, latest: EditorActions['latest']) {
  const word = context.matchBefore(/'(?:[^'\\\n]|\\.)*'|[A-Za-z_$][\w$]*/)
  if (!word && !context.explicit) return null
  if (['comment', 'string'].includes(syntaxTree(context.state).resolveInner(context.pos, -1).name)) return null
  const from = word?.from ?? context.pos
  const before = context.state.doc.sliceString(context.state.doc.lineAt(from).from, from)
  const qualifier = before.match(/((?:'[^']+'|[\w$]+)(?:::(?:'[^']+'|[\w$]+))*)\s*::\s*$/)?.[1]
  const importing = /\bimport\s+(?:all\s+)?[^;{}]*$/.test(before)
  let symbols: SourceSymbol[] = []
  if (latest) {
    const { index } = latest
    if (qualifier) {
      const prefix = qualifier + '::'
      symbols = index.symbols.filter(symbol => symbol.qualifiedName?.startsWith(prefix) &&
        !symbol.qualifiedName.slice(prefix.length).includes('::'))
    } else if (importing) {
      symbols = index.symbols.filter(symbol => symbol.qualifiedName && !symbol.qualifiedName.includes('::'))
    } else {
      const position = Math.min(from, latest.document.length)
      const visible = new Set(index.scopes.filter(scope => scope.from <= position && position <= scope.to)
        .flatMap(scope => scope.symbols))
      symbols = index.symbols.filter(symbol => visible.has(symbol.id))
    }
  }
  const seen = new Set<string>()
  const options = symbols.filter(symbol => !seen.has(symbol.name) && seen.add(symbol.name)).map(symbol => ({
    label: symbol.name,
    detail: symbolKind(symbol.kind),
    type: symbol.kind.includes('Package') ? 'namespace' : 'type',
    info: symbol.documentation || symbol.qualifiedName,
  }))
  if (!qualifier && !importing) {
    for (const keyword of keywords) {
      if (!seen.has(keyword)) options.push({ label: keyword, detail: 'SysML keyword', type: 'keyword', info: undefined })
    }
  }
  return options.length ? { from, options } : null
}

const keywordHelp: Record<string, string> = {
  import: 'Makes a membership or namespace members available by name. Use ::* for namespace members and ::** for recursive import.',
  def: 'Declares a definition that can type usages of the same kind.',
  part: 'Models a structural element. Use part def to declare its definition or part name : Type to declare a usage.',
  port: 'Declares an interaction point through which a part can connect to other elements.',
  ref: 'Declares a reference usage. The referenced value can exist independently of this usage.',
  subsets: 'Constrains the values of this feature to those of another feature.',
  redefines: 'Redefines an inherited feature in the current context.',
  satisfy: 'Relates an element to a requirement it is intended to satisfy.',
  verify: 'Relates a verification case to a requirement it is intended to verify.',
}

function tooltipButton(label: string, action: () => void) {
  const button = document.createElement('button')
  button.type = 'button'
  button.className = 'btn btn-xs'
  button.textContent = label
  button.onclick = action
  return button
}

export function sourceIntelligence(actions: () => EditorActions) {
  const resolve = async (view: EditorView, position: number, side: -1 | 0 | 1 = 1) => {
    const doc = view.state.doc
    if (['comment', 'string'].includes(syntaxTree(view.state).resolveInner(position, side).name)) return
    const index = await actions().indexFor(doc.toString())
    if (!index || view.state.doc !== doc || !view.dom.isConnected) return
    const site = siteAt(index, actions().file, position, side) ??
      (side === 1 ? siteAt(index, actions().file, position, -1) : undefined)
    if (site) return { index, site, symbol: index.symbols.find(symbol => symbol.id === site.symbol) }
  }
  const findReferences = (index: SourceIndex, symbol: SourceSymbol) => {
    actions().references(symbol, index.sites.filter(site => site.symbol === symbol.id && !site.declaration), index.truncated)
  }
  const navigate = async (view: EditorView, position: number, references = false) => {
    try {
      const target = await resolve(view, position)
      if (!target?.symbol) {
        actions().notice('No resolved symbol at this position.')
      } else if (references) {
        findReferences(target.index, target.symbol)
      } else if (target.symbol.location) {
        actions().navigate(target.symbol.location, view)
      } else {
        actions().notice('The resolved symbol has no source declaration.')
      }
    } catch {
      actions().notice('Source assistance is unavailable. Check that the pinned SysML checker is ready.')
    }
  }
  return [
    autocompletion({ override: [async context => {
      if (!actions().latest && context.explicit) {
        try { await actions().indexFor(context.state.doc.toString()) } catch { /* keywords remain available */ }
      }
      return context.aborted ? null : complete(context, actions().latest)
    }] }),
    hoverTooltip(async (view, position, side): Promise<Tooltip | null> => {
      const node = syntaxTree(view.state).resolveInner(position, side)
      if (['keyword', 'modifier', 'control'].includes(node.name)) {
        const keyword = view.state.doc.sliceString(node.from, node.to)
        const help = keywordHelp[keyword]
        return help ? { pos: node.from, end: node.to, above: true, create: () => {
          const dom = document.createElement('div')
          dom.className = 'source-symbol-tooltip'
          const title = document.createElement('strong')
          title.textContent = keyword
          const description = document.createElement('div')
          description.textContent = help
          dom.append(title, description)
          return { dom }
        } } : null
      }
      if (!['namespace', 'definitionName', 'propertyName', 'typeName', 'variableName', 'shortName'].includes(node.name)) return null
      let target
      try { target = await resolve(view, position, side) }
      catch {
        return { pos: position, above: true, create: () => {
          const dom = document.createElement('div')
          dom.className = 'source-symbol-tooltip'
          dom.textContent = 'Native source assistance is unavailable.'
          return { dom }
        } }
      }
      if (!target) return null
      const { index, site, symbol } = target
      return {
        pos: site.from, end: site.to, above: true, create: () => {
          const dom = document.createElement('div')
          dom.className = 'source-symbol-tooltip'
          const heading = document.createElement('strong')
          heading.textContent = symbol?.qualifiedName ?? view.state.doc.sliceString(site.from, site.to)
          const detail = document.createElement('div')
          detail.textContent = symbol ? `${site.isImport ? 'Resolved import · ' : ''}${symbolKind(symbol.kind)}${symbol.location?.library ? ' · Official standard library' : ''}`
            : site.isImport ? 'Unresolved import' : 'Unresolved reference'
          dom.append(heading, detail)
          if (symbol?.documentation) {
            const documentation = document.createElement('p')
            documentation.textContent = symbol.documentation
            dom.append(documentation)
          }
          if (symbol) {
            const controls = document.createElement('div')
            controls.className = 'source-symbol-actions'
            const location = symbol.location
            if (location) controls.append(tooltipButton('Go to definition', () => {
              view.dispatch({ effects: closeHoverTooltips })
              actions().navigate(location, view)
            }))
            controls.append(tooltipButton('Find references', () => {
              view.dispatch({ effects: closeHoverTooltips })
              findReferences(index, symbol)
            }))
            dom.append(controls)
          }
          return { dom }
        },
      }
    }, { hideOnChange: true }),
    Prec.high(keymap.of([
      { key: 'Tab', run: acceptCompletion },
      { key: 'F12', run: view => { void navigate(view, view.state.selection.main.head); return true } },
      { key: 'Shift-F12', run: view => { void navigate(view, view.state.selection.main.head, true); return true } },
    ])),
    EditorView.domEventHandlers({
      mousedown(event, view) {
        if (event.button !== 0 || !(event.ctrlKey || event.metaKey)) return false
        const at = view.posAtCoords({ x: event.clientX, y: event.clientY })
        if (at == null) return false
        event.preventDefault()
        void navigate(view, at)
        return true
      },
    }),
  ]
}
