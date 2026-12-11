import { useEffect, useRef, type ComponentProps } from 'react'
import Modal from './Modal'

type Props = ComponentProps<typeof Modal> & {
  inline?: boolean
  busy?: boolean
  viewExposure?: { checked: boolean; onChange: (checked: boolean) => void }
}

export default function RelationshipFormFrame({ inline, busy, viewExposure, children, ...props }: Props) {
  return inline ? <InspectorForm {...props} busy={busy}>{children}</InspectorForm> : <Modal {...props}>
    {children}
    {viewExposure && <label>
      <input type="checkbox" checked={viewExposure.checked} disabled={busy}
        onChange={event => viewExposure.onChange(event.target.checked)} />{' '}Show missing endpoints in this view
    </label>}
  </Modal>
}

function InspectorForm({ title, children, footer, onClose, busy }: Props) {
  const region = useRef<HTMLElement>(null)
  useEffect(() => {
    const form = region.current
    const firstField = form?.querySelector<HTMLElement>('input:not(:disabled), select:not(:disabled)') ?? form
    firstField?.focus()
  }, [])
  return <section ref={region} aria-label={title} className="inspector-relationship-form" tabIndex={-1} onKeyDown={event => {
    if (event.key !== 'Escape' || event.defaultPrevented || busy) return
    event.preventDefault()
    event.stopPropagation()
    onClose()
  }}>
    {children}
    <div className="inspector-relationship-actions">{footer}</div>
  </section>
}
