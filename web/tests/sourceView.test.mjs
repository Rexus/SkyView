import assert from 'node:assert/strict'
import test from 'node:test'
import { mkdtemp, rm } from 'node:fs/promises'
import { pathToFileURL, fileURLToPath } from 'node:url'
import { build } from 'esbuild'
import { JSDOM } from 'jsdom'

test('source validation highlights drafts, explains fixes and rejects obsolete results', async () => {
  const dom = new JSDOM('<div id="root"></div>', { pretendToBeVisual: true })
  const savedGlobals = new Map()
  for (const name of ['window', 'Window', 'document', 'navigator', 'HTMLElement', 'Element', 'Node', 'Text',
    'MutationObserver', 'getComputedStyle', 'requestAnimationFrame', 'cancelAnimationFrame']) {
    savedGlobals.set(name, Object.getOwnPropertyDescriptor(globalThis, name))
    Object.defineProperty(globalThis, name, { configurable: true, value: dom.window[name] })
  }
  // jsdom has no layout engine. Supply rectangles for CodeMirror's measurement;
  // these checks verify behavior and tooltip content, not visual positioning.
  const rect = () => ({ x: 0, y: 0, top: 0, left: 0, bottom: 20, right: 300, width: 300, height: 20 })
  dom.window.Range.prototype.getBoundingClientRect = rect
  dom.window.Range.prototype.getClientRects = () => [rect()]
  const temp = await mkdtemp(fileURLToPath(new URL('./.source-view-', import.meta.url)))
  let root
  const previousAct = globalThis.IS_REACT_ACT_ENVIRONMENT
  globalThis.IS_REACT_ACT_ENVIRONMENT = true
  try {
    await build({
      entryPoints: [fileURLToPath(new URL('../src/components/SourceView.tsx', import.meta.url))],
      outfile: `${temp}/SourceView.mjs`, bundle: true, packages: 'external',
      format: 'esm', platform: 'node', jsx: 'automatic',
    })
    const { createElement, act, useState } = await import('react')
    const { createRoot } = await import('react-dom/client')
    const { EditorView } = await import('@codemirror/view')
    const { diagnosticCount } = await import('@codemirror/lint')
    const { currentCompletions, startCompletion } = await import('@codemirror/autocomplete')
    const { foldEffect, foldedRanges } = await import('@codemirror/language')
    const { default: SourceView } = await import(pathToFileURL(`${temp}/SourceView.mjs`).href)
    const host = document.querySelector('#root')
    root = createRoot(host)
    const requests = []
    const nativeRequests = []
    let saves = 0
    let caretElement
    let waitPreference
    const source = 'package Example {\n  part rover : Vehcle;\n}'
    const from = source.indexOf('Vehcle')
    const diagnostic = { severity: 'warning', message: 'Unresolved type Vehcle',
      range: { start: from, end: from + 6 }, line: 2, column: 16, hint: 'Check the type name.' }
    const props = {
      file: { name: 'Example.sysml', content: source, revision: 'one', diagnostics: [diagnostic], model: { elements: [
        { id: 'rover', kind: 'part', spans: {
          decl: { start: source.indexOf('part'), end: source.indexOf(';') + 1 },
          name: { start: source.indexOf('rover'), end: source.indexOf('rover') + 5 },
        } },
      ] } },
      linkedElement: { id: 'rover' }, onCaretElement: id => { caretElement = id },
      diagramVisible: true,
      jumpLine: null, jumpNonce: 0, saving: false,
      onSave: async () => { saves++ }, onDirtyChange: () => {},
      onWaitForReferences: wait => { waitPreference = wait },
      onNativeValidate: content => new Promise((resolve, reject) => nativeRequests.push({ content, resolve, reject })),
      onValidate: content => new Promise((resolve, reject) => requests.push({ content, resolve, reject })),
    }
    const pause = ms => act(() => new Promise(resolve => setTimeout(resolve, ms)))
    const validationMenu = () => host.querySelector('summary[aria-label="Validation"]')
    const projectState = (state, description) => {
      const trigger = validationMenu()
      assert.ok(trigger.parentElement.classList.contains(`validation-${state}`))
      assert.equal(trigger.getAttribute('aria-description'), description)
      assert.equal(trigger.title, description)
    }
    const validate = async () => {
      await act(async () => validationMenu().click())
      await act(async () => host.querySelector('button[aria-label="Check current file"]').click())
      await pause(20)
    }
    const edit = async text => {
      await act(async () => {
        const view = EditorView.findFromDOM(host.querySelector('.cm-editor'))
        view.dispatch({ changes: { from: 0, to: view.state.doc.length, insert: text } })
        assert.equal(diagnosticCount(view.state), 0, 'an edit immediately removes stale highlights')
      })
    }
    await act(async () => root.render(createElement(SourceView, { ...props, key: 'project-one/Example.sysml' })))
    const help = host.querySelector('.source-toolbar > .context-help [aria-label="Help for Code"]')
    assert.ok(help.querySelector('.lucide-circle-help'))
    assert.ok(validationMenu().querySelector('.lucide-list-checks'))
    assert.equal(validationMenu().parentElement.closest('.source-toolbar-main').nextElementSibling, help.parentElement)
    const validationOptions = () => [...validationMenu().parentElement.querySelectorAll('.action-menu-items button')]
    assert.deepEqual(validationOptions().map(button => button.getAttribute('aria-label')),
      ['Check current file', 'Validate project', 'Wait for reference index'])
    assert.deepEqual(validationOptions().map(button => [...button.querySelector('svg').classList]), [
      ['lucide', 'lucide-file-check'], ['lucide', 'lucide-folder-check'], ['lucide', 'lucide-database'],
    ])
    assert.ok(validationOptions().every(button => button.querySelector('svg').getAttribute('aria-hidden') === 'true'))
    const waitOption = validationOptions()[2]
    assert.equal(waitOption.getAttribute('aria-pressed'), 'false')
    assert.equal(waitOption.querySelector('.validation-option-check'), null)
    await act(async () => validationMenu().click())
    await act(async () => waitOption.click())
    assert.equal(waitPreference, true)
    assert.equal(document.activeElement, validationMenu(), 'a menu action returns focus to its trigger')
    await act(async () => validationMenu().click())
    validationOptions()[0].focus()
    await act(async () => validationOptions()[0].dispatchEvent(new dom.window.KeyboardEvent('keydown', {
      key: 'Escape', bubbles: true,
    })))
    assert.equal(validationMenu().parentElement.open, false)
    assert.equal(document.activeElement, validationMenu(), 'Escape restores focus to the validation trigger')
    const panShortcut = event => { if (event.code === 'Space') event.preventDefault() }
    window.addEventListener('keydown', panShortcut)
    try {
      assert.equal(validationMenu().dispatchEvent(new dom.window.KeyboardEvent('keydown', {
        key: ' ', code: 'Space', bubbles: true, cancelable: true,
      })), true, 'the diagram shortcut cannot cancel native Space activation')
    } finally {
      window.removeEventListener('keydown', panShortcut)
    }
    await pause(550)
    assert.deepEqual([...host.querySelectorAll('.cm-line.cm-linked-declaration')].map(line => line.textContent),
      ['  part rover : Vehcle;'])
    assert.equal(caretElement, undefined, 'revealing a declaration does not report an editor-driven selection')
    assert.equal(requests.length, 0, 'the saved projection already includes diagnostics')
    assert.equal(host.querySelector('.cm-lintRange-warning')?.textContent, 'Vehcle',
      'saved diagnostics are shown without another projection request')
    await validate()
    assert.equal(requests.length, 1, 'an explicit check still runs for unchanged source')
    assert.equal(requests[0].content, source)
    await act(async () => requests[0].resolve([diagnostic]))
    assert.equal(host.querySelector('.cm-lintRange-warning')?.textContent, 'Vehcle')
    const marker = host.querySelector('.cm-lint-marker-warning')
    assert.ok(marker, 'the affected line has a gutter marker')
    await act(async () => marker.dispatchEvent(new dom.window.MouseEvent('mouseover', { bubbles: true })))
    await pause(350)
    const tooltip = host.querySelector('.cm-tooltip-lint')
    assert.match(tooltip?.textContent ?? '', /Unresolved type Vehcle/)
    assert.match(tooltip.textContent, /Next step: Check the type name\./)
    const overview = host.querySelector('[aria-label="Scrollbar diagnostics"]')
    assert.match(overview.querySelector('.warning').getAttribute('aria-label'), /Line 2.*Unresolved type Vehcle/)
    await act(async () => overview.querySelector('.warning').click())
    assert.equal(caretElement, 'rover')
    let view = EditorView.findFromDOM(host.querySelector('.cm-editor'))
    assert.equal(view.state.selection.main.from, from)
    assert.equal(view.state.selection.main.to, from + 6)
    assert.equal(host.querySelector('.cm-linked-declaration'), null, 'selecting a diagnostic clears the linked background')

    await edit(source.replace('Vehcle', 'Missing'))
    assert.equal(overview.querySelectorAll('button').length, 0, 'draft edits clear the overview markers')
    await validate()
    assert.equal(requests.length, 2)
    assert.match(requests[1].content, /Missing/, 'validation uses the unsaved draft')
    await edit('package Correct { part def Vehicle; }')
    await validate()
    assert.equal(requests.length, 3)
    await act(async () => requests[2].resolve([]))
    await act(async () => requests[1].resolve([diagnostic]))
    assert.equal(diagnosticCount(view.state), 0, 'a delayed older response cannot restore diagnostics')
    assert.match(host.querySelector('[data-testid=projection-status]').textContent, /No issues found/)
    projectState('pending', 'Project validation needed')

    await validate()
    await act(async () => requests[3].reject(new Error('Server disconnected')))
    assert.match(host.querySelector('[data-testid=projection-status]').textContent, /Validation unavailable: Server disconnected/)
    assert.doesNotMatch(host.querySelector('[data-testid=projection-status]').textContent, /No issues found/)

    await validate()
    await act(async () => root.render(createElement(SourceView, { ...props,
      key: 'project-two/Example.sysml', file: { ...props.file, content: 'package Second {}' } })))
    await validate()
    assert.equal(requests.length, 6)
    await act(async () => requests[5].resolve([]))
    await act(async () => requests[4].resolve([diagnostic]))
    view = EditorView.findFromDOM(host.querySelector('.cm-editor'))
    assert.equal(view.state.doc.toString(), 'package Second {}')
    assert.equal(diagnosticCount(view.state), 0, 'switching projects discards the previous file result')
    const runNative = async () => {
      await act(async () => validationMenu().click())
      await act(async () => host.querySelector('button[aria-label="Validate project"]').click())
    }
    const nativeStatus = () => host.querySelector('[data-testid=native-status]')?.textContent ?? ''
    assert.equal(nativeStatus(), '', 'there is no status row before project validation')
    const nativeResult = { status: 'passed', release: { release: '2026-09.1', releaseContents: 'Pilot baseline' },
      sourceSHA256: '0123456789', filesChecked: 2, diagnostics: [] }
    await runNative()
    projectState('checking', 'Validating project…')
    assert.equal(nativeRequests[0].content, 'package Second {}')
    await act(async () => nativeRequests[0].resolve(nativeResult))
    assert.match(nativeStatus(), /Official release 2026-09.1: passed.*2 files/)
    projectState('passed', 'Project validation passed')
    await edit('package Third {}')
    assert.equal(nativeStatus(), '', 'editing immediately invalidates the native pass')
    projectState('pending', 'Project validation needed')
    await runNative()
    await edit('package Fourth {}')
    await act(async () => nativeRequests[1].resolve(nativeResult))
    assert.equal(nativeStatus(), '', 'a late native response cannot validate a different draft')
    projectState('pending', 'Project validation needed')
    await runNative()
    await act(async () => nativeRequests[2].resolve({ ...nativeResult, status: 'unavailable', error: 'Missing toolchain' }))
    assert.match(nativeStatus(), /unavailable: Missing toolchain/)
    assert.doesNotMatch(nativeStatus(), /passed/)
    projectState('unavailable', 'Project validation unavailable')
    await runNative()
    await act(async () => nativeRequests[3].resolve({ ...nativeResult, status: 'failed', diagnostics: [
      { ...diagnostic, file: 'Elsewhere.sysml', severity: 'error', source: 'Official SysML pilot' },
    ] }))
    assert.match(nativeStatus(), /issues found/)
    projectState('failed', 'Project validation found issues')
    assert.match(host.textContent, /Elsewhere.sysml:2/)
    assert.equal(diagnosticCount(view.state), 0, 'errors in another file never underline the active document')
    await pause(40)
    assert.equal(host.querySelectorAll('.source-overview-marker').length, 0)
    await runNative()
    await act(async () => nativeRequests[4].resolve({ ...nativeResult, status: 'failed', diagnostics: [
      { ...diagnostic, file: 'Example.sysml', line: 1, range: { start: 8, end: 14 }, severity: 'error' },
    ] }))
    await pause(40)
    assert.match(host.querySelector('.source-overview-marker.error')?.getAttribute('aria-label') ?? '', /Line 1/)
    await act(async () => host.querySelector('.source-overview-marker.error').click())
    assert.equal(view.state.selection.main.from, 8)
    await runNative()
    await act(async () => nativeRequests[5].resolve({ ...nativeResult, diagnostics: [
      { ...diagnostic, file: 'Elsewhere.sysml' },
    ] }))
    projectState('warnings', 'Project validation passed with warnings')
    assert.ok(validationMenu().querySelector('.lucide-triangle-alert'))
    assert.equal(saves, 0, 'validation never saves source')

    const completionDraft = 'package Example { attribute measure : Rea; }'
    const completeAt = completionDraft.indexOf('Rea;') + 3
    await act(async () => root.render(createElement(SourceView, {
      ...props, key: 'completion/Example.sysml', linkedElement: null,
      file: { ...props.file, content: completionDraft },
      onIndexSource: async () => ({
        symbols: [{ id: 1, name: 'Real', qualifiedName: 'ScalarValues::Real', kind: 'DataType' }],
        sites: [],
        scopes: [{ from: 0, to: completionDraft.length, symbols: [1] }],
        truncated: false,
      }),
    })))
    view = EditorView.findFromDOM(host.querySelector('.cm-editor'))
    await act(async () => {
      view.dispatch({ selection: { anchor: completeAt } })
      assert.equal(startCompletion(view), true)
    })
    await pause(250)
    assert.ok(currentCompletions(view.state).some(option => option.label === 'Real'))
    await act(async () => view.contentDOM.dispatchEvent(new dom.window.KeyboardEvent('keydown', {
      key: 'Tab', bubbles: true, cancelable: true,
    })))
    assert.equal(view.state.doc.toString(), completionDraft.replace('Rea;', 'Real;'),
      'accept the suggestion before the editor handles Tab as indentation')

    const sourceButton = label => host.querySelector(`.source-toolbar button[aria-label="${label}"]`)
    const toolbar = host.querySelector('.source-toolbar')
    const editGroup = toolbar.querySelector('.view-history')
    assert.equal(editGroup.getAttribute('aria-label'), 'Code edit history')
    assert.deepEqual([...editGroup.querySelectorAll('button')].map(button => button.getAttribute('aria-label') || button.textContent.trim()),
      ['Undo', 'Redo', 'Revert', 'Save'])
    assert.equal(sourceButton('Revert').textContent.trim(), '')
    assert.equal(sourceButton('Save').textContent.trim(), '')
    assert.equal(sourceButton('Save').dataset.tip, 'Save')
    assert.equal(sourceButton('Save').disabled, false)
    const breadcrumbBar = host.querySelector('[aria-label="Code location"]')
    assert.equal(toolbar.contains(breadcrumbBar), false)
    assert.equal(breadcrumbBar.nextElementSibling, host.querySelector('.source-workarea'))
    assert.doesNotMatch(breadcrumbBar.textContent, /Example\.sysml/)
    assert.ok(toolbar.querySelector('.source-toolbar-status .source-line-count'))
    await act(async () => sourceButton('Undo').click())
    assert.equal(view.state.doc.toString(), completionDraft)
    await act(async () => sourceButton('Redo').click())
    assert.equal(view.state.doc.toString(), completionDraft.replace('Rea;', 'Real;'))
    assert.equal(saves, 0, 'undo and redo only edit the draft')

    const nested = 'package Example {\n  part component {\n    attribute length;\n  }\n}'
    await edit(nested)
    const fold = sourceButton('Fold all')
    const unfold = sourceButton('Unfold all')
    const foldControls = toolbar.querySelector('.source-toolbar-actions').firstElementChild
    assert.deepEqual([...foldControls.querySelectorAll('button')], [unfold, fold], 'both fold controls sit above the gutter')
    assert.equal(fold.disabled, false)
    assert.equal(unfold.disabled, true)
    const inner = nested.indexOf('{', nested.indexOf('{') + 1) + 1
    await act(async () => view.dispatch({ effects: foldEffect.of({ from: inner, to: nested.indexOf('}', inner) }) }))
    assert.equal(foldedRanges(view.state).size, 1)
    assert.equal(fold.disabled, false)
    assert.equal(unfold.disabled, false)
    await act(async () => fold.click())
    assert.equal(foldedRanges(view.state).size, 2, 'both the package and its nested block are folded')
    assert.equal(fold.disabled, true)
    await act(async () => unfold.click())
    assert.equal(foldedRanges(view.state).size, 0)
    assert.equal(unfold.disabled, true)
    assert.equal(view.state.doc.toString(), nested, 'folding and unfolding preserve the draft')

    const blocks = `package Example {
  doc /* } */
  part 'Name { ignored' {
    attribute label : String = "}";
  }
}`
    await edit(blocks)
    const pointAt = async (anchor, head = anchor) => await act(async () => view.dispatch({ selection: { anchor, head } }))
    const markedLines = () => [...host.querySelectorAll('.cm-matchingBracket')].map(mark => mark.closest('.cm-line').textContent)
    const outerClose = blocks.lastIndexOf('}')
    await pointAt(outerClose + 1)
    assert.deepEqual(markedLines(), ['package Example {', '}'], 'the closing brace points back to its own block')
    const innerOpen = blocks.indexOf("' {") + 2
    await pointAt(innerOpen)
    assert.deepEqual(markedLines(), ["  part 'Name { ignored' {", '  }'], 'the inner opening brace skips quoted text')
    await pointAt(innerOpen + 1, innerOpen)
    assert.equal(markedLines().length, 2, 'selecting the brace also highlights the pair')
    for (const decoy of [blocks.indexOf('/* }') + 3, blocks.indexOf('Name {') + 5, blocks.indexOf('"}"') + 1]) {
      await pointAt(decoy)
      assert.equal(host.querySelector('.cm-matchingBracket, .cm-nonmatchingBracket'), null)
    }
    await pointAt(outerClose)
    await act(async () => view.dispatch({ changes: { from: outerClose, to: outerClose + 1 }, selection: { anchor: blocks.indexOf('{') } }))
    assert.equal(markedLines().length, 0)
    assert.equal(host.querySelector('.cm-nonmatchingBracket')?.textContent, '{', 'removing the partner marks the remaining brace')

    const model = 'package Example { part rover : Vehicle; part spare : Vehicle; }'
    const rover = model.indexOf('rover')
    const start = model.indexOf('Vehicle')
    const next = model.lastIndexOf('Vehicle')
    const first = { file: 'Example.sysml', from: start, to: start + 7, line: 1, column: start + 1, symbol: 1 }
    let applied, contextDefinition
    const memberIndexRequests = []
    function WithReferences(props) {
      const [selection, setSelection] = useState()
      return createElement(SourceView, { ...props, referenceSelection: selection, onReferenceSelection: setSelection })
    }
    await act(async () => root.render(createElement(WithReferences, {
      ...props, key: 'rename/Example.sysml', linkedElement: null, file: { ...props.file, content: model },
      onIndexSource: async document => {
        memberIndexRequests.push(document)
        return {
          symbols: [
            { id: 1, name: 'Vehicle', qualifiedName: 'Types::Vehicle', kind: 'PartDefinition', location: { file: 'Types.sysml', line: 1, column: 1, library: false } },
            { id: 2, name: 'rover', qualifiedName: 'Example::rover', types: ['Types::Vehicle'], kind: 'PartUsage',
              location: { file: 'Example.sysml', line: 1, column: rover + 1, library: false } },
            { id: 3, name: 'camera', qualifiedName: 'Types::Vehicle::camera', kind: 'PartUsage', documentation: 'Captures inspection images.',
              location: { file: 'Types.sysml', line: 3, column: 5, library: false } },
            { id: 4, name: 'Example', qualifiedName: 'Example', kind: 'Package',
              location: { file: 'Example.sysml', line: 1, column: 9, library: false } },
          ],
          sites: [first, { ...first, from: next, to: next + 7, column: next + 1 }, { ...first, from: rover, to: rover + 5, symbol: 2 }],
          scopes: [{ from: 0, to: model.length, owner: 4, symbols: [1, 2] },
            { from: model.indexOf('part'), to: start + 8, owner: 2, symbols: [] }], truncated: false,
        }
      },
      onPreviewRename: async (line, column, name) => {
        assert.deepEqual([line, column, name], [1, start + 1, 'Aircraft'])
        return { token: 'approved', changes: [{ ...first, before: 'Vehicle', after: 'Aircraft' },
          { ...first, file: 'Types.sysml', from: 0, before: 'Vehicle', after: 'Aircraft' }] }
      },
      onApplyRename: async token => { applied = token },
      onOpenSource: location => { contextDefinition = location },
    })))
    view = EditorView.findFromDOM(host.querySelector('.cm-editor'))
    await pause(310)
    await act(async () => view.dispatch({ selection: { anchor: rover + 1 } }))
    const breadcrumbs = host.querySelector('[aria-label="Code location"]')
    assert.deepEqual([...breadcrumbs.querySelectorAll('button')].map(button => button.textContent), ['Example', 'rover'])
    assert.equal(breadcrumbs.firstElementChild.firstElementChild.tagName, 'BUTTON')
    await act(async () => breadcrumbs.querySelector('button').click())
    assert.equal(view.state.selection.main.head, model.indexOf('Example'))
    await act(async () => view.dispatch({ selection: { anchor: rover + 1 } }))
    const savedHitTest = view.posAtCoords
    const savedCharBounds = view.coordsForChar
    view.posAtCoords = () => start
    view.coordsForChar = position => ({
      left: position === start ? 32 : 20, right: position === start ? 44 : 32, top: 15, bottom: 30,
    })
    const openContext = async x => {
      const event = new dom.window.MouseEvent('contextmenu', { button: 2, clientX: x, clientY: 20, bubbles: true, cancelable: true })
      await act(async () => view.contentDOM.dispatchEvent(event))
      return event.defaultPrevented
    }
    const menu = () => document.querySelector('[role="menu"][aria-label="Code symbol actions"]')
    const menuButton = label => [...menu().querySelectorAll('button')].find(button => button.firstElementChild.textContent === label)
    assert.equal(await openContext(26), false, 'whitespace keeps the browser menu')
    assert.equal(await openContext(36), true, 'right click on a symbol opens code actions')
    assert.equal(view.state.selection.main.head, rover + 1, 'the menu uses the pointer and preserves the caret')
    assert.equal(document.activeElement, menuButton('Rename symbol'))
    await act(async () => menuButton('Find all references').click())
    assert.equal(document.querySelector('[role="dialog"]'), null)
    const references = host.querySelector('[aria-label="References"]')
    assert.match(references.textContent, /Types::Vehicle/)
    assert.equal(references.querySelectorAll('details li').length, 2)
    await act(async () => references.querySelector('li button').click())
    assert.equal(view.state.selection.main.head, start)
    assert.ok(references.isConnected)
    await act(async () => references.querySelector('[aria-label="Close references"]').click())
    await openContext(36)
    await act(async () => menuButton('Peek references').click())
    const peek = host.querySelector('.cm-editor [aria-label="Peek references"]')
    assert.equal(peek.querySelector('mark').textContent, 'Vehicle')
    await act(async () => peek.querySelector('[aria-label="Next reference"]').click())
    assert.match(peek.querySelector('[aria-current="location"]').getAttribute('title'), new RegExp(`:${next + 1}$`))
    await act(async () => peek.querySelector('[aria-label="Close peek"]').click())
    assert.equal(host.querySelector('[aria-label="Peek references"]'), null)
    await openContext(36)
    await act(async () => menuButton('Go to definition').click())
    assert.deepEqual(contextDefinition, { file: 'Types.sysml', line: 1, column: 1, library: false })
    await openContext(36)
    await act(async () => menuButton('Rename symbol').click())
    const contextDialog = document.querySelector('[role="dialog"]')
    assert.match(contextDialog.textContent, /Rename symbol.*Types::Vehicle/)
    await act(async () => contextDialog.querySelector('[aria-label="Close"]').click())
    contextDefinition = undefined
    view.posAtCoords = () => rover
    view.coordsForChar = position => ({ left: position === rover ? 32 : 20, right: position === rover ? 44 : 32, top: 15, bottom: 30 })
    await openContext(36)
    await act(async () => menuButton('Go to type definition').click())
    assert.deepEqual(contextDefinition, { file: 'Types.sysml', line: 1, column: 1, library: false })
    view.posAtCoords = savedHitTest
    view.coordsForChar = savedCharBounds
    await act(async () => {
      view.dispatch({ selection: { anchor: start + 1 } })
      view.contentDOM.dispatchEvent(new dom.window.KeyboardEvent('keydown', { key: 'F2', bubbles: true, cancelable: true }))
    })
    const occurrenceRanges = [...view.contentDOM.querySelectorAll('.cm-semantic-occurrence')]
      .map(mark => [view.posAtDOM(mark), view.posAtDOM(mark, mark.childNodes.length)])
      .sort(([a], [b]) => a - b)
    const highlighted = []
    for (const [from, to] of occurrenceRanges) {
      const previous = highlighted.at(-1)
      assert.ok(to > from, 'each semantic decoration covers source text')
      if (previous && from <= previous[1]) previous[1] = Math.max(previous[1], to)
      else highlighted.push([from, to])
    }
    assert.deepEqual(highlighted, [[start, start + 'Vehicle'.length], [next, next + 'Vehicle'.length]],
      'only the two resolved Vehicle occurrences are highlighted, even if a separate decoration splits a token span')
    assert.ok(document.querySelector('[role="dialog"]'), 'F2 opens semantic rename')
    assert.doesNotMatch(host.querySelector('.source-toolbar').textContent, /Rename symbol/)
    const rename = document.querySelector('[role="dialog"]')
    const name = rename.querySelector('input')
    await act(async () => {
      Object.getOwnPropertyDescriptor(dom.window.HTMLInputElement.prototype, 'value').set.call(name, 'Aircraft')
      name.dispatchEvent(new dom.window.Event('input', { bubbles: true }))
    })
    await act(async () => rename.querySelector('form').dispatchEvent(new dom.window.Event('submit', { bubbles: true, cancelable: true })))
    assert.match(rename.textContent, /2 changes in 2 files/)
    assert.equal(applied, undefined, 'preview does not save files')
    await act(async () => [...rename.querySelectorAll('button')].find(button => button.textContent === 'Apply and save').click())
    assert.equal(applied, 'approved')
    assert.deepEqual(memberIndexRequests, [model], 'the current saved source has one verified index request')
    await act(async () => view.dispatch({ changes: { from: rover + 5, insert: '.' }, selection: { anchor: rover + 6 }, userEvent: 'input.type' }))
    await pause(250)
    const camera = currentCompletions(view.state).find(option => option.label === 'camera')
    assert.ok(camera, 'dot opens members of the resolved feature type')
    assert.match(camera.info(camera).textContent, /Captures inspection images.*Source Types.sysml:3:5/)
    assert.deepEqual(memberIndexRequests, [model], 'dot completion uses the unchanged owner prefix before delayed draft indexing')
    const importing = 'package Example { private import ScalarValues::*; private import Missing::*; }'
    const scalar = importing.indexOf('ScalarValues')
    const missing = importing.indexOf('Missing')
    const library = { file: 'Kernel Libraries/Kernel Data Type Library/ScalarValues.kerml', library: true, line: 8, column: 1 }
    const importIndex = {
      sites: [
        { file: props.file.name, from: scalar, to: scalar + 'ScalarValues'.length, symbol: 1, isImport: true },
        { file: props.file.name, from: missing, to: missing + 'Missing'.length, symbol: 0, isImport: true },
      ],
      symbols: [{ id: 1, name: 'ScalarValues', kind: 'LibraryPackage', location: library }],
      scopes: [], truncated: false,
    }
    const resolvedImportFragments = () => {
      const current = EditorView.findFromDOM(host.querySelector('.cm-editor'))
      const fragments = [...current.contentDOM.querySelectorAll('.cm-source-import')]
      const offsets = new Set(fragments.map(fragment => fragment.dataset.sourceImport))
      assert.deepEqual([...offsets], [String(scalar)], 'only the resolved ScalarValues import has a native link')
      const ranges = fragments.map(fragment => ({
        fragment, from: current.posAtDOM(fragment), to: current.posAtDOM(fragment, fragment.childNodes.length),
      })).sort((a, b) => a.from - b.from)
      let end = scalar
      for (const { fragment, from, to } of ranges) {
        assert.equal(from, end, 'linked import fragments cover adjacent source text')
        assert.ok(to > from)
        assert.equal(fragment.textContent, importing.slice(from, to))
        end = to
      }
      assert.equal(end, scalar + 'ScalarValues'.length, 'the native link covers the whole resolved import token')
      return fragments
    }
    let openedImport
    const checkImportNavigation = async destination => {
      for (const fragment of resolvedImportFragments()) {
        openedImport = undefined
        await act(async () => fragment.dispatchEvent(new dom.window.MouseEvent('mousedown', { bubbles: true, cancelable: true })))
        assert.deepEqual(openedImport, destination, 'plain click on each fragment opens the resolved read-only source')
      }
    }
    let resolveIndex, rejectIndex
    const delayedIndex = () => new Promise((resolve, reject) => { resolveIndex = resolve; rejectIndex = reject })
    const renderImports = version => act(async () => root.render(createElement(SourceView, {
      ...props, key: 'imports/Example.sysml', linkedElement: null,
      file: { ...props.file, content: importing },
      onOpenSource: location => { openedImport = location },
      onIndexSource: delayedIndex, sourceIndexVersion: version,
    })))
    await renderImports('project-source-before-edit')
    await pause(25)
    const notice = () => host.querySelector('.source-index-notice')
    assert.equal(notice(), null, 'quick index loads do not flash the notice')
    await pause(250)
    assert.match(notice().textContent, /Indexing references/)
    assert.ok(notice().nextElementSibling.matches('.source-breadcrumbs'), 'the notice stays above the code breadcrumb')
    assert.equal(host.querySelector('.source-editor').hasAttribute('inert'), false, 'Code opens while indexing by default')
    await act(async () => resolveIndex(importIndex))
    await checkImportNavigation(library)
    await renderImports('project-source-after-edit')
    await pause(25)
    assert.equal(host.querySelector('.cm-source-import'), null, 'a changed sibling file clears obsolete links')
    await act(async () => resolveIndex({
      ...importIndex, symbols: [{ ...importIndex.symbols[0], location: { ...library, file: 'Renamed.kerml' } }],
    }))
    await checkImportNavigation({ ...library, file: 'Renamed.kerml' })

    const savedRequests = []
    const cacheIdentity = { project: '/api/projects/cache-example', projectRevision: 'initial-snapshot', standards: 'pinned-lock', epoch: 0 }
    const verifiedSaved = { fileRevision: 'saved-file-rev', projectRevision: cacheIdentity.projectRevision, standards: cacheIdentity.standards }
    const renderCachedSource = (key, identity = cacheIdentity, receipt = verifiedSaved, changes = {}) =>
      act(async () => root.render(createElement(SourceView, {
        ...props, key, linkedElement: null, waitForReferences: true,
        file: { ...props.file, content: importing, revision: verifiedSaved.fileRevision, ...changes },
        sourceIndexVersion: 'saved-reference-cache-fixture', sourceIndexIdentity: identity,
        onIndexSource: async document => {
          savedRequests.push(document)
          return { ...importIndex, truncated: true, referencesIncomplete: true, savedSnapshot: receipt }
        },
      })))
    await renderCachedSource('cache-load')
    await pause(25)
    assert.deepEqual(savedRequests, [importing])
    resolvedImportFragments()
    await renderCachedSource('cache-remount')
    assert.equal(host.querySelector('.source-editor[inert]'), null, 'the verified saved index opens without a preparation wait')
    resolvedImportFragments()
    await pause(25)
    assert.equal(savedRequests.length, 1, 'a remount at the same verified snapshot does not request another index')

    await renderCachedSource('cache-remount', { ...cacheIdentity, epoch: 1 })
    await pause(25)
    assert.equal(savedRequests.length, 2, 'an explicit project retry invalidates a successful same-revision result')
    await renderCachedSource('same-bytes-new-file', cacheIdentity, verifiedSaved, { name: 'Another.sysml' })
    await pause(25)
    assert.equal(savedRequests.length, 3, 'an identical saved source in another file has a different index')
    await renderCachedSource('changed-file-revision', cacheIdentity, verifiedSaved, { revision: 'new-file-rev' })
    await pause(25)
    assert.equal(savedRequests.length, 4, 'the raw active-file revision is part of the key')
    const changedProject = { ...cacheIdentity, projectRevision: 'new-sibling-snapshot' }
    await renderCachedSource('receipt-mismatch', changedProject)
    await pause(25)
    assert.equal(savedRequests.length, 5, 'a sibling edit requests the new project snapshot')
    await renderCachedSource('receipt-mismatch-remount', changedProject)
    await pause(25)
    assert.equal(savedRequests.length, 6, 'a live result without a matching saved snapshot receipt cannot be reused')
    const changedStandards = { ...cacheIdentity, standards: 'new-standards-lock' }
    await renderCachedSource('changed-standards', changedStandards)
    await pause(25)
    assert.equal(savedRequests.length, 7, 'a different standards bundle does not receive cached links')
    await renderCachedSource('project-scope', { ...cacheIdentity, project: '/api/projects/other-project' })
    await pause(25)
    assert.equal(savedRequests.length, 8, 'a separate project does not receive cached links')

    const renderWaiting = async key => {
      await act(async () => root.render(createElement(SourceView, {
        ...props, key, linkedElement: null, waitForReferences: true,
        file: { ...props.file, content: importing }, onIndexSource: delayedIndex,
      })))
      await pause(25)
      assert.ok(host.querySelector('.source-editor[inert]'))
      assert.match(notice().textContent, /Indexing references/)
      const waitAction = host.querySelector('[aria-label="Wait for reference index"]')
      assert.equal(waitAction.getAttribute('aria-pressed'), 'true')
      assert.ok(waitAction.querySelector('.lucide-database'))
      assert.ok(waitAction.querySelector('.validation-option-check'))
    }
    await renderWaiting('wait/Example.sysml')
    await act(async () => rejectIndex(new Error('Checker disconnected')))
    assert.match(notice().textContent, /Checker disconnected/)
    await act(async () => [...host.querySelectorAll('.source-index-actions button')]
      .find(button => button.textContent === 'Retry').click())
    await act(async () => resolveIndex(importIndex))
    assert.equal(host.querySelector('.source-editor[inert], .source-index-notice'), null, 'ready links open the waiting editor')
    resolvedImportFragments()

    await renderWaiting('override-wait/Example.sysml')
    await act(async () => [...host.querySelectorAll('.source-index-actions button')]
      .find(button => button.textContent === 'Open Code now').click())
    assert.equal(host.querySelector('.source-editor[inert]'), null)
    assert.match(notice().textContent, /Indexing references/)
    await act(async () => resolveIndex(importIndex))
    resolvedImportFragments()

    let projectIndexRetries = 0
    const renderProjectIndex = projectIndex => act(async () => root.render(createElement(SourceView, {
      ...props, projectIndex, key: 'project-index/Example.sysml',
      onRetryProjectIndex: async () => { projectIndexRetries++; return true },
    })))
    await renderProjectIndex({ state: 'preparing', phase: 'inventory', completed: 0, total: 4 })
    assert.match(notice().textContent, /Finding project model files/)
    await renderProjectIndex({ state: 'preparing', phase: 'queue', completed: 0, total: 4 })
    assert.match(notice().textContent, /Waiting for the SysML checker/)
    assert.doesNotMatch(notice().textContent, /0 of 4 model files prepared/)
    await renderProjectIndex({ state: 'preparing', phase: 'native', completed: 0, total: 4 })
    assert.match(notice().textContent, /Indexing references with the SysML checker/)
    assert.doesNotMatch(notice().textContent, /0 of 4 model files prepared/)
    await renderProjectIndex({ state: 'preparing', phase: 'processing', completed: 2, total: 4 })
    assert.match(notice().textContent, /Preparing reference links/)
    assert.match(notice().textContent, /2 of 4 model files prepared/)
    await renderProjectIndex({ state: 'preparing', phase: 'publication', completed: 2, total: 4 })
    assert.match(notice().textContent, /Saving the reference index/)
    await renderProjectIndex({ state: 'unavailable', phase: 'native', completed: 2, total: 4,
      failure: { code: 'timeout', message: 'The SysML checker timed out. Retry indexing after current checks finish.' } })
    assert.match(notice().textContent, /Project indexing unavailable/)
    assert.match(notice().textContent, /The SysML checker timed out/)
    await act(async () => notice().querySelector('button').click())
    assert.equal(projectIndexRetries, 1)
    await renderProjectIndex({ state: 'ready', completed: 4, total: 4 })
    assert.equal(notice(), null)

    const renderRecovering = (key, projectIndex) => act(async () => root.render(createElement(SourceView, {
      ...props, key, projectIndex, linkedElement: null, waitForReferences: true,
      file: { ...props.file, content: importing }, onIndexSource: delayedIndex,
      onRetryProjectIndex: async () => { projectIndexRetries++; return true },
    })))
    const readyProject = { state: 'ready', completed: 4, total: 4 }
    const failedProject = { state: 'unavailable', phase: 'native', completed: 0, total: 4 }
    await renderRecovering('retry-saved/Example.sysml', readyProject)
    await pause(25)
    await act(async () => rejectIndex(new Error('Native reference check timed out')))
    assert.match(notice().textContent, /Reference index unavailable/)
    assert.ok(host.querySelector('.source-editor[inert]'))
    await act(async () => [...notice().querySelectorAll('button')]
      .find(button => button.textContent === 'Retry project indexing').click())
    assert.equal(projectIndexRetries, 2, 'a saved-file failure queues a project retry before progress polling catches up')
    await act(async () => resolveIndex(importIndex))
    assert.equal(host.querySelector('.source-editor[inert], .source-index-notice'), null)
    resolvedImportFragments()

    await renderRecovering('project-recovered/Example.sysml', failedProject)
    await pause(25)
    await act(async () => rejectIndex(new Error('Native reference check timed out')))
    await renderRecovering('project-recovered/Example.sysml', readyProject)
    await act(async () => resolveIndex(importIndex))
    assert.equal(host.querySelector('.source-editor[inert], .source-index-notice'), null,
      'background recovery attaches the saved document at the same revision')
    resolvedImportFragments()

    const retryAccepted = Promise.withResolvers()
    const requestedDocuments = []
    await act(async () => root.render(createElement(SourceView, {
      ...props, key: 'edit-during-retry/Example.sysml', linkedElement: null, projectIndex: failedProject,
      file: { ...props.file, content: importing }, onIndexSource: document => {
        requestedDocuments.push(document)
        return delayedIndex()
      }, onRetryProjectIndex: () => retryAccepted.promise,
    })))
    await pause(25)
    await act(async () => rejectIndex(new Error('Native reference check timed out')))
    await act(async () => notice().querySelector('button').click())
    view = EditorView.findFromDOM(host.querySelector('.cm-editor'))
    const comment = '\n// Unsaved reference work\n'
    await act(async () => view.dispatch({ changes: { from: view.state.doc.length, insert: comment }, userEvent: 'input.type' }))
    await act(async () => retryAccepted.resolve(true))
    assert.equal(view.state.doc.toString(), importing + comment)
    assert.deepEqual(requestedDocuments, [importing], 'the saved retry must not restart after the user edits the draft')

    const saved = 'package Example {\n  part removed;\n  part kept;\n  part changed;\n  part alsoKept;\n}'
    await act(async () => root.render(createElement(SourceView, {
      ...props, key: 'changes/Example.sysml', linkedElement: null, file: { ...props.file, content: saved },
    })))
    view = EditorView.findFromDOM(host.querySelector('.cm-editor'))
    const removed = view.state.doc.line(2).from
    const changed = saved.indexOf('changed')
    const added = view.state.doc.line(6).from
    await act(async () => view.dispatch({ changes: [
      { from: removed, to: view.state.doc.line(3).from },
      { from: changed, to: changed + 'changed'.length, insert: 'renamed' },
      { from: added, insert: '  part added;\n' },
    ] }))
    assert.equal(host.querySelectorAll('.cm-source-change--modified').length, 1)
    assert.equal(host.querySelectorAll('.cm-source-change--added').length, 1)
    assert.equal(host.querySelectorAll('.cm-source-change[data-deleted="above"]').length, 1)
    await act(async () => sourceButton('Revert').click())
    for (let attempt = 0; attempt < 20 && view.state.doc.toString() !== saved; attempt++) await pause(75)
    assert.equal(view.state.doc.toString(), saved)
    assert.equal(host.querySelector('.cm-source-change'), null)

    const openSource = diskChange => act(async () => root.render(createElement(SourceView, {
      ...props, key: 'changes/Example.sysml', linkedElement: null, file: { ...props.file, content: saved }, diskChange,
    })))
    await openSource('changed')
    assert.equal(host.querySelector('.source-sync-status'), null)
    const retainedDraft = saved + '\n// unsaved draft'
    await edit(retainedDraft)
    assert.equal(sourceButton('Save').disabled, false, 'a stale save is still checked by the server')
    await openSource('missing')
    assert.equal(view.state.doc.toString(), retainedDraft)
    assert.equal(view.state.readOnly, true)
    assert.equal(sourceButton('Save').disabled, true)
    await openSource(undefined)
    assert.equal(view.state.doc.toString(), retainedDraft)
    assert.equal(view.state.readOnly, false)
    assert.equal(sourceButton('Save').disabled, false)

    await act(async () => root.unmount())
    root = null
  } finally {
    if (root) root.unmount()
    await rm(temp, { recursive: true, force: true })
    dom.window.close()
    for (const [name, descriptor] of savedGlobals) {
      if (descriptor) Object.defineProperty(globalThis, name, descriptor)
      else delete globalThis[name]
    }
    globalThis.IS_REACT_ACT_ENVIRONMENT = previousAct
  }
})
