import { useMemo, useState } from 'react'
import { LibraryBig } from 'lucide-react'
import type { LibraryTypeRequest } from '../diagramAuthoring'
import type { FileResponse } from '../types'
import Modal from './Modal'
import TypeReferenceField from './TypeReferenceField'

export default function LibraryTypeDialog({ request, file, standardsVersion, onClose }: {
  request: LibraryTypeRequest
  file: FileResponse
  standardsVersion: string
  onClose: () => void
}) {
  const [type, setType] = useState('')
  const [selected, setSelected] = useState('')
  const element = useMemo(() => {
    const owner = request.owner
    // The prospective declaration is appended at the end of the selected scope.
    const start = owner.kind === 'root' ? new TextEncoder().encode(file.content).length
      : Math.max(owner.spans.decl.start, (owner.spans.bodyClose >= 0 ? owner.spans.bodyClose : owner.spans.decl.end) - 1)
    return { ...owner, kind: request.kind, spans: { ...owner.spans, type: { start, end: start } } }
  }, [file.content, request])
  return <Modal title={`Add ${request.name} from library`}
    subtitle={request.owner.kind === 'root' ? 'In the model root' : `Inside ${request.owner.qname}`}
    icon={<LibraryBig size={18} aria-hidden="true" />} onClose={onClose} footer={<>
      <button className="btn" type="button" onClick={onClose}>Cancel</button>
      <button className="btn btn-primary" type="button" disabled={!selected} onClick={() => {
        request.apply(selected)
        onClose()
      }}>Create {request.name}</button>
    </>}>
    <TypeReferenceField libraryOnly model={file.model} element={element} standardsVersion={standardsVersion} source={file}
      value={type} onChange={value => { setType(value); setSelected('') }} onPick={setSelected} />
  </Modal>
}
