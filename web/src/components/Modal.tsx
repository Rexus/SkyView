import { useEffect, useId, useRef, type ReactNode } from 'react'
import { X } from 'lucide-react'

interface ModalProps {
  title: string
  subtitle?: string
  icon?: ReactNode
  headerContent?: ReactNode
  children: ReactNode
  footer?: ReactNode
  wide?: boolean
  className?: string
  suspended?: boolean
  onClose: () => void
}

export default function Modal({ title, subtitle, icon, headerContent, children, footer, wide, className, suspended, onClose }: ModalProps) {
  const ref = useRef<HTMLDivElement>(null)
  const titleId = useId()

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (suspended || e.key !== 'Escape' || e.defaultPrevented) return
      const dialogs = document.querySelectorAll('.overlay > [aria-modal="true"]')
      if (dialogs[dialogs.length - 1] === ref.current) {
        e.preventDefault()
        onClose()
      }
    }
    window.addEventListener('keydown', onKey)
    return () => window.removeEventListener('keydown', onKey)
  }, [onClose, suspended])

  useEffect(() => {
    const previous = document.activeElement
    const field = ref.current?.querySelector<HTMLElement>(
      'input:not([type=checkbox]), textarea, select, button.primary-focus',
    )
    const first = field ?? ref.current?.querySelector('button')
    first?.focus()
    return () => {
      if (previous instanceof window.HTMLElement && previous.isConnected) previous.focus()
    }
  }, [])

  return (
    <div className="overlay" inert={suspended} onMouseDown={(e) => e.target === e.currentTarget && onClose()}>
      <div ref={ref} className={['modal', wide && 'wide', className].filter(Boolean).join(' ')}
        role="dialog" aria-modal="true" aria-labelledby={titleId}
        onKeyDown={event => {
          if (event.key !== 'Tab') return
          const tabbable = [...event.currentTarget.querySelectorAll<HTMLElement>(
            'a[href], button, input, select, textarea, summary, [tabindex]',
          )].filter(element => !element.matches(':disabled') && element.tabIndex >= 0 && element.getClientRects().length > 0)
          const first = tabbable[0], last = tabbable.at(-1)
          if (event.shiftKey ? document.activeElement === first : document.activeElement === last) {
            event.preventDefault()
            const next = event.shiftKey ? last : first
            next?.focus()
          }
        }}>
        <div className="modal-head">
          {icon && <div style={{ color: 'var(--accent)' }}>{icon}</div>}
          <div style={{ flex: 1, minWidth: 0 }}>
            <h2 id={titleId}>{title}</h2>
            {subtitle && <div className="sub">{subtitle}</div>}
          </div>
          <button className="icon-button" onClick={onClose} aria-label="Close">
            <X size={16} />
          </button>
          {headerContent}
        </div>
        <div className="modal-body">{children}</div>
        {footer && <div className="modal-foot">{footer}</div>}
      </div>
    </div>
  )
}
