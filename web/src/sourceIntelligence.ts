import { acceptCompletion, autocompletion, snippet, type Completion, type CompletionContext } from '@codemirror/autocomplete'
import { syntaxTree } from '@codemirror/language'
import { Prec, StateEffect } from '@codemirror/state'
import { closeHoverTooltips, Decoration, EditorView, hoverTooltip, keymap, ViewPlugin, type Tooltip, type ViewUpdate } from '@codemirror/view'
import type { RealizationDefinition } from './projects.ts'
import { keywords } from './sourceLanguage.ts'
import { keywordHelp, sysmlLanguageSpec } from './sourceHelp.ts'

export interface SourceLocation { file: string; library: boolean; line: number; column: number; artifact?: boolean }
export interface SourceSymbol {
  id: number
  name: string
  qualifiedName?: string
  kind: string
  documentation?: string
  location?: SourceLocation
  types?: string[]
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
  scopes: { from: number; to: number; owner?: number; symbols: number[] }[]
  truncated: boolean
  referencesIncomplete?: boolean
  savedSnapshot?: { fileRevision: string; projectRevision: string; standards: string }
}
export interface SourceRenameTarget { symbol: SourceSymbol; line: number; column: number }
export interface SourceRenamePreview {
  token: string
  changes: (SourceSite & { before: string; after: string })[]
}
export interface SourceReferencesResult {
  symbol: SourceSymbol
  sites: SourceSite[]
  truncated: boolean
}
type ReferenceMode = 'peek' | 'references'

export interface SourceSymbolMenuTarget {
  x: number
  y: number
  view: EditorView
  items: { label: string; shortcut: string; disabled?: boolean; run: () => void }[]
}

export interface SourceRealizationLibrary {
  path: string
  definitions: readonly Pick<RealizationDefinition, 'name' | 'qualifiedName' | 'kind' | 'support'>[]
}

export interface EditorActions {
  file: string
  latest?: { document: string; index: SourceIndex }
  realizationLibrary?: SourceRealizationLibrary
  indexFor: (document: string) => Promise<SourceIndex | undefined>
  suggestName?: (content: string, offset: number, kind: string, isDef: boolean) => Promise<string>
  navigate: (target: SourceLocation, view: EditorView) => void
  references?: (result: SourceReferencesResult, mode: ReferenceMode, from: number, editor: EditorView) => void
  rename?: (symbol: SourceSymbol, line: number, column: number) => void
  renameBlocked?: string
  openSymbolMenu?: (target: SourceSymbolMenuTarget) => void
  notice: (message: string) => void
}

export const symbolKind = (kind: string) => kind.replace(/([a-z])([A-Z])/g, '$1 $2')

export const visibleSymbols = (index: SourceIndex, position: number) => {
  const symbols = new Map(index.symbols.map(symbol => [symbol.id, symbol]))
  const visible = index.scopes.filter(scope => scope.from <= position && position <= scope.to)
    .sort((a, b) => (a.to - a.from) - (b.to - b.from))
  return visible.flatMap(scope => scope.symbols.flatMap(id => symbols.get(id) ?? []))
}

export function siteAt(index: SourceIndex, file: string, position: number, side = 1) {
  const at = (site: SourceSite) => side < 0 ? site.from < position && position <= site.to
    : site.from <= position && position < site.to
  return index.sites.filter(site => site.file === file && at(site))
    .sort((a, b) => (a.to - a.from) - (b.to - b.from))[0]
}

const declarationSnippets = [
  { kind: 'part', definition: false }, { kind: 'part', definition: true },
  { kind: 'port', definition: false }, { kind: 'port', definition: true },
  { kind: 'package', definition: true }, { kind: 'attribute', definition: false },
  { kind: 'requirement', definition: true }, { kind: 'action', definition: true },
]

const annotationReference = /@([\t ]*)((?:(?:'(?:[^'\\]|\\.)*'|[A-Za-z_$][\w$]*)[\t ]*::[\t ]*)*)('(?:[^'\\]|\\.)*'?|[A-Za-z_$][\w$]*)?$/

export function completeSource(context: CompletionContext, { file, latest, realizationLibrary, suggestName, notice }: EditorActions) {
  const tree = syntaxTree(context.state)
  if (['comment', 'documentationBody', 'string'].includes(tree.resolveInner(context.pos, -1).name)) return null
  const annotation = context.matchBefore(annotationReference)
  const metadata = annotation?.text.match(annotationReference)
  if (annotation && metadata) {
    const token = tree.resolveInner(annotation.from, 1)
    if (token.from < annotation.from && symbolTokens.has(token.name)) return null
    return completeMetadata(context, annotation.from, metadata, latest, realizationLibrary)
  }
  const word = context.matchBefore(/'(?:[^'\\\n]|\\.)*'?|[A-Za-z_$][\w$]*/)
  const from = word?.from ?? context.pos
  const line = context.state.doc.lineAt(from)
  const before = context.state.doc.sliceString(line.from, from)
  const phrase = context.state.doc.sliceString(line.from, context.pos)
    .match(/(?:^|[;{}])\s*([a-z]+(?:\s+[a-z]*)?)?$/i)
  const prefix = phrase?.[1] ?? ''
  if (suggestName && phrase && (prefix || context.explicit)) {
    const first = context.pos - prefix.length
    const options: Completion[] = declarationSnippets.map(({ kind, definition }) => {
      const label = kind + (definition && kind !== 'package' ? ' def' : '')
      return {
        label, detail: 'Declaration snippet', type: 'snippet', boost: 6,
        apply: async (view, item, start, end) => {
          const state = view.state
          const before = state.doc.sliceString(0, start)
          const draft = before + state.doc.sliceString(end)
          const offset = new TextEncoder().encode(before).length
          try {
            const name = await suggestName(draft, offset, kind, definition)
            if (!view.dom.isConnected || view.state.doc !== state.doc || !view.state.selection.eq(state.selection)) return
            const field = '${' + name + '}'
            const template = kind === 'package' || definition
              ? label + ' ' + field + ' {\n\t${}\n}' : label + ' ' + field + ';'
            snippet(template)(view, item, start, end)
          } catch (error) {
            notice(error instanceof Error ? error.message : String(error))
          }
        },
      }
    })
    if (options.some(option => option.label.startsWith(prefix.replace(/\s+/g, ' ')))) {
      if (first !== from) return { from: first, options }
      const normal = completeSymbols(context, file, latest, from, before, realizationLibrary)
      return { from, options: [...options, ...normal] }
    }
  }
  const options = completeSymbols(context, file, latest, from, before, realizationLibrary)
  return options.length ? { from, options } : null
}

function completeMetadata(context: CompletionContext, annotation: number, match: RegExpMatchArray,
  latest?: EditorActions['latest'], library?: SourceRealizationLibrary) {
  if (!latest) return null
  const qualifier = match[2].match(/'(?:[^'\\]|\\.)*'|[A-Za-z_$][\w$]*/g)?.join('::') ?? ''
  const partial = (match[3] ?? '').toLowerCase()
  const from = annotation + 1 + match[1].length
  const typed = qualifier ? qualifier.toLowerCase() + '::' + partial : partial
  const options: Completion[] = []
  const offered = new Set<number>()
  if (library) {
    const definitions = new Map(library.definitions.filter(item => item.kind === 'metadata')
      .map(item => [item.qualifiedName, item]))
    const resident = new Map<string, SourceSymbol>()
    const foreign = new Set<string>()
    for (const symbol of latest.index.symbols) {
      if (!symbol.qualifiedName || !symbol.location || !definitions.has(symbol.qualifiedName)) continue
      if (!inRealizationLibrary(symbol, library)) foreign.add(symbol.qualifiedName)
      else if (symbol.kind === 'MetadataDefinition') resident.set(symbol.qualifiedName, symbol)
    }
    for (const [qualified, definition] of definitions) {
      const local = qualified.slice(qualified.indexOf('::') + 2)
      const matchesName = qualified.toLowerCase().startsWith(typed) || local.toLowerCase().startsWith(typed) ||
        (!qualifier && definition.name.toLowerCase().startsWith(partial))
      if (!matchesName) continue
      const symbol = resident.get(qualified)
      if (!symbol || foreign.has(qualified)) continue
      offered.add(symbol.id)
      options.push({ label: definition.name, detail: definition.support, type: 'type',
        apply: qualified, info: () => symbolCard(symbol) })
    }
  }
  if (latest.document.slice(0, annotation) === context.state.doc.sliceString(0, annotation)) {
    const seen = new Set<string>()
    for (const symbol of visibleSymbols(latest.index, annotation)) {
      // Deduplicate by visible spelling before filtering kind so nearer declarations shadow metadata.
      const reference = qualifier ? symbol.qualifiedName : symbol.name
      if (!reference || seen.has(reference)) continue
      seen.add(reference)
      if (offered.has(symbol.id) || symbol.kind !== 'MetadataDefinition' || !symbol.name.toLowerCase().startsWith(partial)) continue
      if (qualifier && reference.slice(0, reference.lastIndexOf('::')) !== qualifier) continue
      options.push({ label: symbol.name, detail: symbolKind(symbol.kind), type: 'type',
        apply: reference, info: () => symbolCard(symbol) })
    }
  }
  return options.length ? { from, options, filter: false as const } : null
}

function inRealizationLibrary(symbol: SourceSymbol, library: SourceRealizationLibrary) {
  const { location } = symbol
  return !!location && location.file === library.path && !location.library && !location.artifact
}

function completeSymbols(context: CompletionContext, file: string, latest: EditorActions['latest'], from: number, before: string,
  library?: SourceRealizationLibrary) {
  const line = context.state.doc.lineAt(from)
  const member = before.match(/((?:'(?:[^'\\]|\\.)+'|[\w$]+)(?:\s*::\s*(?:'(?:[^'\\]|\\.)+'|[\w$]+))*)(\s*)(::|\.)\s*$/)
  if (from === context.pos && !context.explicit && !member) return []
  const importing = /\bimport\s+(?:all\s+)?[^;{}]*$/.test(before)
  let symbols: SourceSymbol[] = []
  if (latest) {
    const { index } = latest
    const indexedPrefix = (end: number) => latest.document.slice(0, end) === context.state.doc.sliceString(0, end)
    if (member) {
      const start = line.from + member.index!
      const end = start + member[1].length
      const ownerSite = indexedPrefix(end) ? siteAt(index, file, end, -1) : undefined
      const owner = index.symbols.find(symbol => symbol.id === ownerSite?.symbol) ??
        (indexedPrefix(start) ? visibleSymbols(index, start).find(symbol => symbol.name === member[1]) : undefined) ??
        index.symbols.find(symbol => symbol.qualifiedName === member[1])
      const owners = member[3] === '.' ? [owner?.qualifiedName, ...(owner?.types ?? [])] : [owner?.qualifiedName]
      symbols = index.symbols.filter(symbol => owners.some(qualified => qualified &&
        symbol.qualifiedName?.startsWith(qualified + '::') && !symbol.qualifiedName.slice(qualified.length + 2).includes('::')))
    } else if (importing) {
      symbols = index.symbols.filter(symbol => symbol.qualifiedName && !symbol.qualifiedName.includes('::') &&
        (symbol.kind.includes('Package') || symbol.kind === 'Namespace'))
    } else if (indexedPrefix(from)) {
      symbols = visibleSymbols(index, from)
    }
  }
  const seen = new Set<string>()
  const options: Completion[] = symbols.filter(symbol => !seen.has(symbol.name) && seen.add(symbol.name)).map(symbol => {
    const definition = library && symbol.kind === 'EnumerationDefinition' && inRealizationLibrary(symbol, library)
      ? library.definitions.find(item => item.kind === 'enumeration' && item.qualifiedName === symbol.qualifiedName)
      : undefined
    return {
      label: symbol.name,
      detail: definition?.support ?? symbolKind(symbol.kind),
      type: symbol.kind.includes('Package') ? 'namespace' : symbol.kind.endsWith('Usage') ? 'property' : 'type',
      info: () => symbolCard(symbol),
    }
  })
  if (!member && !importing) {
    for (const keyword of keywords) {
      if (seen.has(keyword)) continue
      const phrase = before.match(/([a-z]+)\s+$/)?.[1] + ' ' + keyword
      const title = keywordHelp(phrase) ? phrase : keyword
      options.push({ label: keyword, detail: 'SysML keyword', type: 'keyword',
        info: keywordHelp(title) ? () => keywordCard(title) : undefined })
    }
  }
  return options
}

export const refreshSourceSymbols = StateEffect.define<null>()
const occurrence = Decoration.mark({ class: 'cm-semantic-occurrence' })
const symbolTokens = new Set(['namespace', 'definitionName', 'propertyName', 'typeName', 'variableName', 'shortName'])

function tooltipButton(label: string, action: () => void) {
  const button = document.createElement('button')
  button.type = 'button'
  button.className = 'btn btn-xs'
  button.textContent = label
  button.onclick = action
  return button
}

function cardHeading(title: string, detail?: string) {
  const dom = document.createElement('div')
  dom.className = 'source-symbol-tooltip'
  const heading = document.createElement('strong')
  heading.textContent = title
  dom.append(heading)
  if (detail) {
    const subtitle = document.createElement('div')
    subtitle.textContent = detail
    dom.append(subtitle)
  }
  return dom
}

function keywordCard(keyword: string, link = false) {
  const help = keywordHelp(keyword)!
  const dom = cardHeading(keyword, 'SysML v2 syntax')
  const description = document.createElement('p')
  help.description.split('`').forEach((text, index) => {
    if (index % 2 === 0) description.append(text)
    else {
      const code = document.createElement('code')
      code.textContent = text
      description.append(code)
    }
  })
  dom.append(description)
  if (help.example) {
    const example = document.createElement('code')
    example.className = 'source-help-example'
    example.textContent = help.example
    dom.append(example)
  }
  if (link) {
    const spec = document.createElement('a')
    spec.href = sysmlLanguageSpec
    spec.target = '_blank'
    spec.rel = 'noopener noreferrer'
    spec.textContent = `OMG SysML v2 Language § ${help.section}`
    dom.append(spec)
  }
  return dom
}

function typeLocation(index: SourceIndex, qualifiedName: string) {
  const types = index.symbols.filter(candidate => candidate.qualifiedName === qualifiedName && candidate.location)
  return types.length === 1 ? types[0].location : undefined
}

function symbolCard(symbol: SourceSymbol, options?: {
  imported: boolean
  index: SourceIndex
  navigate: (location: SourceLocation) => void
}) {
  const location = symbol.location
  const detail = [options?.imported && 'Resolved import', symbolKind(symbol.kind), location?.library && 'Official standard library']
    .filter(Boolean).join(' · ')
  const dom = cardHeading(symbol.qualifiedName ?? symbol.name, detail)
  if (symbol.types?.length) {
    const row = document.createElement('div')
    row.className = 'source-symbol-facts'
    row.append('Type ')
    symbol.types.forEach((name, i) => {
      if (i) row.append(', ')
      const destination = options && typeLocation(options.index, name)
      row.append(options && destination ? tooltipButton(name, () => options.navigate(destination)) : name)
    })
    dom.append(row)
  }
  if (symbol.documentation) {
    const documentation = document.createElement('p')
    documentation.className = 'source-symbol-doc'
    documentation.textContent = symbol.documentation
    dom.append(documentation)
  }
  if (location) {
    const row = document.createElement('div')
    row.className = 'source-symbol-facts'
    const origin = `${location.file}:${location.line}:${location.column}`
    if (options) {
      const source = tooltipButton(origin, () => options.navigate(location))
      if (options.imported) source.setAttribute('aria-label', `Open import: ${origin}`)
      row.append('Source ', source)
    } else row.append('Source ', origin)
    dom.append(row)
  }
  return dom
}

async function resolveSourceSymbol(view: EditorView, position: number, actions: EditorActions, side: -1 | 0 | 1 = 1) {
  const doc = view.state.doc
  if (['comment', 'string'].includes(syntaxTree(view.state).resolveInner(position, side).name)) return
  const index = await actions.indexFor(doc.toString())
  if (!index || view.state.doc !== doc || !view.dom.isConnected) return
  const site = siteAt(index, actions.file, position, side) ??
    (side === 1 ? siteAt(index, actions.file, position, -1) : undefined)
  if (site) return { index, site, symbol: index.symbols.find(symbol => symbol.id === site.symbol) }
}

async function renameSourceSymbol(view: EditorView, actions: () => EditorActions, position = view.state.selection.main.head) {
  const { rename, renameBlocked, notice } = actions()
  if (!rename) return
  if (renameBlocked) {
    notice(renameBlocked)
    return
  }
  try {
    const target = await resolveSourceSymbol(view, position, actions())
    if (!target?.symbol) {
      notice('Place the cursor on the name of a resolved SysML symbol.')
      return
    }
    const location = target.symbol.location
    if (!location || location.library || !location.file.endsWith('.sysml')) {
      notice('Rename is available for declarations in project SysML files.')
      return
    }
    const current = actions()
    if (current.renameBlocked) {
      current.notice(current.renameBlocked)
      return
    }
    const line = view.state.doc.lineAt(target.site.from)
    current.rename?.(target.symbol, line.number, target.site.from - line.from + 1)
  } catch {
    notice('Reference indexing is unavailable. Use Retry reference links to try again.')
  }
}

export function sourceIntelligence(actions: () => EditorActions) {
  const findReferences = (index: SourceIndex, symbol: SourceSymbol, mode: ReferenceMode, from: number, view: EditorView) => {
    const sites = new Map<string, SourceSite>()
    for (const site of index.sites) {
      if (site.symbol === symbol.id && !site.declaration) sites.set(JSON.stringify([site.file, site.from]), site)
    }
    const sorted = [...sites.values()].sort((a, b) => a.file.localeCompare(b.file) || a.from - b.from)
    actions().references?.({ symbol, sites: sorted, truncated: index.truncated }, mode, from, view)
  }
  const navigate = async (view: EditorView, position: number, command: 'definition' | ReferenceMode) => {
    try {
      const target = await resolveSourceSymbol(view, position, actions())
      if (!target?.symbol) {
        actions().notice('No resolved symbol at this position.')
      } else if (command !== 'definition') {
        findReferences(target.index, target.symbol, command, target.site.from, view)
      } else if (target.symbol.location) {
        actions().navigate(target.symbol.location, view)
      } else {
        actions().notice('The resolved symbol has no source declaration.')
      }
    } catch {
      actions().notice('Source assistance is unavailable. Check that the pinned SysML checker is ready.')
    }
  }
  const openMenu = (view: EditorView, position: number, x: number, y: number, atCaret = false) => {
    const { file, latest, openSymbolMenu, rename, references } = actions()
    if (!openSymbolMenu) return false
    const doc = view.state.doc
    const cached = latest?.document === doc.toString() ? latest.index : undefined
    const site = cached && (siteAt(cached, file, position) ?? (atCaret ? siteAt(cached, file, position, -1) : undefined))
    const symbol = cached?.symbols.find(candidate => candidate.id === site?.symbol)
    const tree = syntaxTree(view.state)
    if (!symbol && (cached || !(symbolTokens.has(tree.resolveInner(position, 1).name) ||
      atCaret && symbolTokens.has(tree.resolveInner(position, -1).name)))) return false

    const target = site?.from ?? position
    const location = symbol?.location
    const types = cached && symbol?.types?.flatMap(name => typeLocation(cached, name) ?? [])
    const onCurrentDocument = (run: () => void) => () => {
      if (view.dom.isConnected && view.state.doc === doc) run()
    }
    view.dispatch({ effects: closeHoverTooltips })
    openSymbolMenu({ x, y, view, items: [
      { label: 'Rename symbol', shortcut: 'F2',
        disabled: !rename || !!symbol && (!location || location.library || !location.file.endsWith('.sysml')),
        run: onCurrentDocument(() => void renameSourceSymbol(view, actions, target)) },
      { label: 'Go to definition', shortcut: 'F12', disabled: !!symbol && !location,
        run: onCurrentDocument(() => void navigate(view, target, 'definition')) },
      ...(types?.length === 1 ? [{ label: 'Go to type definition', shortcut: '',
        run: onCurrentDocument(() => actions().navigate(types[0], view)) }] : []),
      { label: 'Peek references', shortcut: 'Shift+F12', disabled: !references,
        run: onCurrentDocument(() => void navigate(view, target, 'peek')) },
      { label: 'Find all references', shortcut: 'Shift+Alt+F12', disabled: !references,
        run: onCurrentDocument(() => void navigate(view, target, 'references')) },
    ] })
    return true
  }
  const openMenuAtCaret = (view: EditorView) => {
    const position = view.state.selection.main.head
    const point = view.coordsAtPos(position)
    return !!point && openMenu(view, position, point.left, point.bottom, true)
  }
  const decorations = (view: EditorView) => {
    const { file, latest } = actions()
    if (latest?.document !== view.state.doc.toString()) return Decoration.none
    const caret = view.state.selection.main.head
    const selected = siteAt(latest.index, file, caret) ?? siteAt(latest.index, file, caret, -1)
    const navigable = new Set(latest.index.symbols.filter(symbol => symbol.location).map(symbol => symbol.id))
    const ranges = latest.index.sites.filter(site => site.file === file && site.from >= 0 && site.to > site.from && site.to <= view.state.doc.length)
      .flatMap(site => [
        ...(selected?.symbol && site.symbol === selected.symbol ? [occurrence.range(site.from, site.to)] : []),
        ...(site.isImport && navigable.has(site.symbol) ? [Decoration.mark({ class: 'cm-source-import',
          attributes: { 'data-source-import': String(site.from) },
        }).range(site.from, site.to)] : []),
      ])
    return Decoration.set(ranges, true)
  }
  return [
    ViewPlugin.fromClass(class {
      decorations
      constructor(view: EditorView) { this.decorations = decorations(view) }
      update(update: ViewUpdate) {
        if (update.selectionSet || update.docChanged || update.transactions.some(t => t.effects.some(e => e.is(refreshSourceSymbols)))) {
          this.decorations = decorations(update.view)
        }
      }
    }, { decorations: plugin => plugin.decorations }),
    autocompletion({ override: [async context => {
      const available = completeSource(context, actions())
      if (!actions().latest && context.explicit && !available?.options.some(option => option.type === 'snippet')) {
        try { await actions().indexFor(context.state.doc.toString()) } catch { /* keywords remain available */ }
        return context.aborted ? null : completeSource(context, actions())
      }
      return context.aborted ? null : available ?? completeSource(context, actions())
    }] }),
    hoverTooltip(async (view, position, side): Promise<Tooltip | null> => {
      const node = syntaxTree(view.state).resolveInner(position, side)
      if (['keyword', 'modifier', 'control'].includes(node.name)) {
        const doc = view.state.doc
        for (const [from, to] of [[node.from, node.nextSibling?.to], [node.prevSibling?.from, node.to], [node.from, node.to]]) {
          if (from === undefined || to === undefined) continue
          const keyword = doc.sliceString(from, to).replace(/[ \t]+/g, ' ')
          if (keywordHelp(keyword)) return { pos: from, end: to, above: true, create: () => ({ dom: keywordCard(keyword, true) }) }
        }
        return null
      }
      if (!symbolTokens.has(node.name)) return null
      let target
      try { target = await resolveSourceSymbol(view, position, actions(), side) }
      catch {
        return { pos: position, above: true, create: () => ({ dom: cardHeading('Native source assistance is unavailable.') }) }
      }
      if (!target) return null
      const { index, site, symbol } = target
      return {
        pos: site.from, end: site.to, above: true, create: () => {
          const open = (location: SourceLocation) => {
            view.dispatch({ effects: closeHoverTooltips })
            actions().navigate(location, view)
          }
          const dom = symbol ? symbolCard(symbol, { imported: site.isImport, index, navigate: open })
            : cardHeading(view.state.doc.sliceString(site.from, site.to), site.isImport ? 'Unresolved import' : 'Unresolved reference')
          return { dom }
        },
      }
    }, { hideOnChange: true }),
    Prec.high(keymap.of([
      { key: 'Tab', run: acceptCompletion },
      { key: 'F12', run: view => { void navigate(view, view.state.selection.main.head, 'definition'); return true } },
      { key: 'Shift-F12', run: view => {
        if (!actions().references) return false
        void navigate(view, view.state.selection.main.head, 'peek')
        return true
      } },
      { key: 'Shift-Alt-F12', run: view => {
        if (!actions().references) return false
        void navigate(view, view.state.selection.main.head, 'references')
        return true
      } },
      { key: 'F2', run: view => {
        if (!actions().rename) return false
        void renameSourceSymbol(view, actions)
        return true
      } },
      { key: 'Shift-F10', run: openMenuAtCaret },
    ])),
    EditorView.domEventHandlers({
      contextmenu(event, view) {
        if (!actions().openSymbolMenu) return false
        if (event.clientX === 0 && event.clientY === 0 && event.button === 0) return openMenuAtCaret(view)
        if (!(event.target instanceof Element) || !view.contentDOM.contains(event.target)) return false
        const x = event.clientX
        const y = event.clientY
        const offset = view.posAtCoords({ x, y })
        if (offset == null) return false
        // The hit-test returns a caret between characters. Find the character actually under the mouse.
        const position = [offset, offset - 1].find(candidate => {
          if (candidate < 0 || candidate >= view.state.doc.length) return false
          const rect = view.coordsForChar(candidate)
          return rect && rect.left <= x && x <= rect.right && rect.top <= y && y <= rect.bottom
        })
        return position !== undefined && openMenu(view, position, x, y)
      },
      mousedown(event, view) {
        if (event.button !== 0) return false
        const link = (event.target as Element | null)?.closest('[data-source-import]')
        if (!link && !(event.ctrlKey || event.metaKey)) return false
        const at = link ? Number(link.getAttribute('data-source-import')) : view.posAtCoords({ x: event.clientX, y: event.clientY })
        if (at == null) return false
        event.preventDefault()
        void navigate(view, at, 'definition')
        return true
      },
    }),
  ]
}
