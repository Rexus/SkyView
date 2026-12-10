import { useEffect, useMemo, useState } from 'react'
import { getLibraryCatalog, getLibrarySourceIndex, getSourceIndex } from '../api'
import { modelTypes } from '../modelTypes'
import type { SourceIndex } from '../sourceIntelligence'
import type { FileResponse, SysmlElement, SysmlModel } from '../types'
import ReferenceField, { type InlineReferenceEdit } from './ReferenceField'

export type TypeSource = Pick<FileResponse, 'name' | 'content' | 'revision'>

type TypeIndex = { standardsVersion: string; index: SourceIndex | null }
type ProjectTypeIndex = TypeIndex & { name: string; content: string }

export default function TypeReferenceField({ value, onChange, disabled, source, standardsVersion, model, element,
  inline, libraryOnly = false, onPick }: {
  value: string
  onChange: (value: string) => void
  disabled?: boolean
  source?: TypeSource
  standardsVersion?: string
  model: SysmlModel
  element: SysmlElement
  inline?: InlineReferenceEdit
  libraryOnly?: boolean
  onPick?: (reference: string) => void
}) {
  const [requested, setRequested] = useState(false)
  const [projectLookup, setProjectLookup] = useState<ProjectTypeIndex>()
  const [scalarLookup, setScalarLookup] = useState<TypeIndex>()
  const canLookup = Boolean(source && standardsVersion)
  const isAttribute = element.kind === 'attribute'
  const projectIndex = projectLookup && projectLookup.standardsVersion === standardsVersion &&
    projectLookup.name === source?.name && projectLookup.content === source?.content ? projectLookup.index : undefined
  const scalarIndex = scalarLookup && scalarLookup.standardsVersion === standardsVersion ? scalarLookup.index : undefined

  useEffect(() => {
    if (!requested || !source || !standardsVersion) return
    const controller = new AbortController()
    const { name, content } = source
    const accept = (index: SourceIndex | null) => {
      if (!controller.signal.aborted) setProjectLookup({ name, content, standardsVersion, index })
    }
    void getSourceIndex(name, content, controller.signal).then(accept).catch(() => accept(null))
    return () => controller.abort()
  }, [requested, source?.name, source?.content, standardsVersion])

  useEffect(() => {
    if (!requested || !isAttribute || !standardsVersion || scalarIndex !== undefined) return
    const controller = new AbortController()
    const accept = (index: SourceIndex | null) => {
      if (!controller.signal.aborted) setScalarLookup({ standardsVersion, index })
    }
    const load = async () => {
      try {
        const { files } = await getLibraryCatalog(controller.signal)
        const file = files.find(name => name.endsWith('/ScalarValues.kerml'))
        const result = file ? await getLibrarySourceIndex(file, controller.signal) : null
        accept(result)
      } catch {
        accept(null)
      }
    }
    void load()
    return () => controller.abort()
  }, [requested, isAttribute, standardsVersion, scalarIndex])

  const types = useMemo(() => modelTypes(model, element, source?.content, projectIndex ?? undefined,
    scalarIndex ?? undefined, libraryOnly), [model, element, source?.content, projectIndex, scalarIndex, libraryOnly])
  const loading = canLookup && (projectIndex === undefined || isAttribute && scalarIndex === undefined)
  return <ReferenceField label="Type" listLabel="Type suggestions" placeholder="Type name or qualified reference"
    emptyMessage={loading ? 'Looking up types…'
      : libraryOnly ? 'No matching standard-library types are available in this scope.' : 'No matching types found'}
    value={value} candidates={types} disabled={disabled} onChange={onChange}
    onPick={onPick} onRequest={() => setRequested(true)} inline={inline} helpTopic="choose-a-sysml-type" />
}
