import { useEffect, useMemo, useState, type ReactNode, type DragEvent } from 'react'
import {
  ChevronDown,
  ChevronRight,
  ChevronsDownUp,
  ChevronsUpDown,
  CircleCheck,
  ListTree,
  Search,
  X,
} from 'lucide-react'
import type { SysmlElement, SysmlModel } from '../types'
import { PROJECT_ID } from '../api'
import { canPlaceElement, startElementDrag } from '../elementDrag'
import { canMoveToFile, moveFileOwners } from '../moveFile'
import { ContextMenu } from './SourceSymbolMenu'
import ModelKindIcon from './ModelKindIcon'
import { diagnosticKind } from './DiagnosticDetails'
import {
  ancestors,
  childrenOf,
  cx,
  elementDiagnostics,
  displayName,
  isContainer,
  kindLabel,
  score,
} from '../utils'

interface Props {
  partsOnly?: boolean
  canDrag?: boolean
  diagramElementIds?: ReadonlySet<string>
  controls?: ReactNode
  model: SysmlModel | null
  fileKey: string
  selectedId: string | null
  onSelect: (id: string) => void
  onMoveToFile?: (id: string) => void
}

const partTreeKinds = new Set(['root', 'package', 'part', 'item'])

export default function Sidebar({ model, fileKey, selectedId, onSelect, onMoveToFile, partsOnly = false, controls, canDrag, diagramElementIds }: Props) {
  const [query, setQuery] = useState('')
  const [expanded, setExpanded] = useState<Set<string>>(new Set())
  const [menu, setMenu] = useState<{ file: string; id: string; x: number; y: number; trigger: HTMLElement }>()
  const root = model?.elements.find((e) => e.kind === 'root')
  const moveOwners = useMemo(() => model && moveFileOwners(model), [model])

  useEffect(() => {
    if (!model || !root) return
    setExpanded(new Set([root.id, ...childrenOf(model, root.id).filter(isContainer).map((e) => e.id)]))
    setQuery('')
    setMenu(undefined)
  }, [fileKey, model?.rootId])

  useEffect(() => {
    if (!model || !selectedId) return
    const el = model.elements.find((e) => e.id === selectedId)
    if (!el) return
    const path = ancestors(model, el).map((a) => a.id)
    setExpanded((prev) => {
      const next = new Set(prev)
      path.forEach((id) => next.add(id))
      return next
    })
  }, [model, selectedId])

  const results = useMemo(() => {
    if (!model || !query.trim()) return []
    return model.elements
      .filter((e) => e.kind !== 'root' && (!partsOnly || ['part', 'item'].includes(e.kind)))
      .map((e) => ({
        el: e,
        s: score(query, `${e.name} ${e.qname} ${e.kind} ${e.doc ?? ''}`),
      }))
      .filter((r) => r.s > 0)
      .sort((a, b) => b.s - a.s)
      .slice(0, 120)
  }, [model, query, partsOnly])

  const branchesInView = useMemo(() => {
    const branches = new Set<string>()
    if (!model || !diagramElementIds?.size) return branches

    const parents = new Map(model.elements
      .filter(element => !partsOnly || partTreeKinds.has(element.kind))
      .map(element => [element.id, element.parentId]))
    for (const id of diagramElementIds) {
      let parent = parents.get(id)
      while (parent && parents.has(parent) && !branches.has(parent)) {
        branches.add(parent)
        parent = parents.get(parent)
      }
    }
    return branches
  }, [model, diagramElementIds, partsOnly])

  const toggle = (id: string) => {
    setExpanded((prev) => {
      const next = new Set(prev)
      if (next.has(id)) next.delete(id)
      else next.add(id)
      return next
    })
  }

  const collapseAll = () => {
    if (!root) return
    setExpanded(new Set([root.id]))
  }

  const expandAll = () => {
    if (!model) return
    setExpanded(new Set(model.elements.filter(isContainer).map((e) => e.id)))
  }

  const dragProps = (element: SysmlElement) => canDrag && canPlaceElement(element) ? {
    draggable: true,
    onDragStart: (event: DragEvent) => startElementDrag(event.dataTransfer, {
      project: PROJECT_ID, file: fileKey, id: element.id,
    }),
  } : {}

  function renderRow(el: SysmlElement, paddingLeft: number, hasKids = false) {
    const open = expanded.has(el.id)
    const issues = elementDiagnostics(model!, el.id)
    const firstIssue = issues.find(issue => issue.severity === 'error') ??
      issues.find(issue => issue.severity === 'warning') ?? issues[0]
    const kind = firstIssue && diagnosticKind(firstIssue)
    const shown = diagramElementIds?.has(el.id) && 'Shown in the current diagram'
    const containsShown = hasKids && !open && branchesInView.has(el.id) && 'Contains elements shown in the current diagram'
    const description = [shown, containsShown, kind && `${kind.name}: ${firstIssue.message}`]
      .filter(Boolean).join('. ')
    const movable = onMoveToFile && moveOwners && canMoveToFile(el, fileKey, moveOwners)
    return (
        <div
          key={el.id}
          className={cx('tree-row', el.id === selectedId && 'selected')}
          style={{ paddingLeft }}
          role="button" tabIndex={0} aria-pressed={el.id === selectedId}
          aria-description={description || undefined}
          aria-haspopup={movable ? 'menu' : undefined}
          onKeyDown={event => {
            if (movable && (event.key === 'ContextMenu' || event.shiftKey && event.key === 'F10')) {
              event.preventDefault()
              const { left, bottom } = event.currentTarget.getBoundingClientRect()
              setMenu({ file: fileKey, id: el.id, x: left, y: bottom, trigger: event.currentTarget })
            } else if (event.key === 'Enter' || event.key === ' ') {
              event.preventDefault()
              onSelect(el.id)
            }
          }}
          onContextMenu={movable ? event => {
            event.preventDefault()
            setMenu({ file: fileKey, id: el.id, x: event.clientX, y: event.clientY, trigger: event.currentTarget })
          } : undefined}
          onClick={() => onSelect(el.id)}
          title={el.qname}
          {...dragProps(el)}
        >
          {hasKids ? <button type="button" className="tree-toggle" aria-expanded={open}
            aria-label={(open ? 'Collapse ' : 'Expand ') + displayName(el)}
            onKeyDown={event => event.stopPropagation()} onClick={event => {
              event.stopPropagation()
              toggle(el.id)
            }}>{open ? <ChevronDown size={13} /> : <ChevronRight size={13} />}</button>
            : <span className="twisty" />}
          <ModelKindIcon element={el} />
          <span className="label">
            {displayName(el)}
            {el.kind !== 'root' && <span className="tree-keyword">«{kindLabel(el).toLowerCase()}»</span>}
          </span>
          {(shown || containsShown) && <span className="tree-diagram-status" aria-hidden="true">
            {containsShown && <span className="tree-contains-in-view" title={containsShown}><ListTree size={14} /></span>}
            {shown && <span className="tree-in-view" title={shown}><CircleCheck size={13} /></span>}
          </span>}
          {kind && (
            <span className={`row-badge diag-icon ${firstIssue.severity}`} title={`${firstIssue.message} · Select to see details`} aria-hidden="true">
              <kind.icon size={13} />
              {issues.length > 1 && <span>{issues.length}</span>}
            </span>
          )}
        </div>
    )
  }

  function renderNode(el: SysmlElement, depth: number) {
    if (partsOnly && !partTreeKinds.has(el.kind)) return null
    const kids = childrenOf(model!, el.id).filter(e => !partsOnly || partTreeKinds.has(e.kind))
    return (
      <div key={el.id}>
        {renderRow(el, 4 + depth * 13, kids.length > 0)}
        {expanded.has(el.id) && kids.map(child => renderNode(child, depth + 1))}
      </div>
    )
  }

  return (
    <aside className="sidebar">
      <div className="sidebar-head">
        <div className="search-box">
          <Search size={13} className="search-icon" />
          <input
            value={query}
            onChange={(e) => setQuery(e.target.value)}
            placeholder="Find an element…"
            aria-label="Find an element"
            spellCheck={false}
          />
          {query && (
            <button className="icon-button clear" aria-label="Clear element search" onClick={() => setQuery('')}>
              <X size={12} />
            </button>
          )}
        </div>
        <button className="icon-button" type="button" onClick={expandAll} title="Expand all" aria-label="Expand all">
          <ChevronsUpDown size={13} />
        </button>
        <button className="icon-button" type="button" onClick={collapseAll} title="Collapse all" aria-label="Collapse all">
          <ChevronsDownUp size={13} />
        </button>
        {controls}
      </div>

      <div className="tree">
        {!model && <div className="tree-empty">No model loaded.</div>}
        {model && !root && <div className="tree-empty">No root element found.</div>}
        {model && root && !query && childrenOf(model, root.id).map(element => renderNode(element, 0))}
        {model && query && results.length === 0 && <div className="tree-empty">No matches for “{query}”.</div>}
        {model && query && results.map(({ el }) => renderRow(el, 6))}
      </div>
      {menu?.file === fileKey && onMoveToFile && <ContextMenu label="Model element actions"
        target={{ ...menu, items: [{ label: 'Move to file…', run: () => onMoveToFile(menu.id) }] }}
        onDismiss={() => setMenu(undefined)} restoreFocus={() => menu.trigger.focus()} />}
    </aside>
  )
}
