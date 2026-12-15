import { useId, useState } from 'react'
import { createPortal } from 'react-dom'
import type { NewElement } from '../api'
import type { SysmlElement, SysmlModel } from '../types'
import Modal from './Modal'
import ReferenceField from './ReferenceField'

type MemberKind = 'actor' | 'subject' | 'objective'
const labels = {
  actor: { action: 'Add actor', target: 'Actor type', hint: 'Choose a part definition for the role that participates in this use case.' },
  subject: { action: 'Set subject', target: 'System part', hint: 'Choose the part that this use case describes.' },
  objective: { action: 'Add verification objective', target: 'Requirement', hint: 'Choose the requirement that the verification case will check.' },
} satisfies Record<MemberKind, { action: string; target: string; hint: string }>

function isTarget(kind: MemberKind, target: SysmlElement) {
  if (target.implicit) return false
  if (kind === 'objective') return target.kind === 'requirement' && !target.isDef
  return target.kind === 'part' && target.isDef === (kind === 'actor')
}

export default function CaseMembers({ element, model, disabled, onCreate, onSelect }: {
  element: SysmlElement
  model: SysmlModel
  disabled?: boolean
  onCreate?: (member: NewElement) => Promise<void>
  onSelect: (id: string) => void
}) {
  const [dialog, setDialog] = useState<MemberKind>()
  const useCase = element.kind === 'use case'
  const verificationCase = element.kind === 'verification' || element.kind === 'verification case'
  if (!useCase && !verificationCase) return null

  const members = model.elements.filter(item => item.parentId === element.id && !item.implicit &&
    (useCase ? item.kind === 'actor' || item.kind === 'subject' : item.kind === 'objective'))
  const subject = members.find(item => item.kind === 'subject')
  const actions: MemberKind[] = useCase ? ['subject', 'actor'] : members.length ? [] : ['objective']
  return <div className="field">
    <span className="field-label">{useCase ? 'Use case participants' : 'Verification objective'}</span>
    {members.map(member => <button key={member.id} type="button" className="chip" onClick={() => onSelect(member.id)}>
      {member.kind === 'objective' ? 'Objective' : `${member.kind === 'actor' ? 'Actor' : 'Subject'} · ${member.name}`}
    </button>)}
    {!!onCreate && !element.isDef && actions.map(kind => <button
      key={kind} type="button" className="btn btn-xs" data-practice-target={'case-' + kind}
      disabled={disabled} onClick={() => setDialog(kind)}>{labels[kind].action}</button>)}
    {onCreate && dialog && createPortal(<CaseMemberDialog kind={dialog} element={element} model={model}
      existingName={dialog === 'subject' ? subject?.name : undefined}
      onClose={() => setDialog(undefined)} onCreate={onCreate} />, document.body)}
  </div>
}

function CaseMemberDialog({ kind, element, model, existingName, onClose, onCreate }: {
  kind: MemberKind
  element: SysmlElement
  model: SysmlModel
  existingName?: string
  onClose: () => void
  onCreate: (member: NewElement) => Promise<void>
}) {
  const nameId = useId()
  const formId = useId()
  const [name, setName] = useState(existingName ?? '')
  const [reference, setReference] = useState('')
  const [error, setError] = useState('')
  const [saving, setSaving] = useState(false)
  const label = labels[kind]
  const choices = [...model.elements, ...(model.external ?? [])].filter(target =>
    target.id !== element.id && isTarget(kind, target))
  const query = reference.trim()
  const qualified = choices.filter(target => target.qname === query)
  const matches = qualified.length ? qualified : choices.filter(target => target.name === query)
  const chosen = matches.length === 1 ? matches[0] : undefined
  const qualifiedName = /^[A-Za-z_][A-Za-z0-9_]*$/
  const needsName = kind === 'actor' || kind === 'subject' && !!name.trim()
  const ready = !!chosen && (!needsName || qualifiedName.test(name.trim()))
  const field = kind !== 'objective' && !existingName && (!name.trim() || !qualifiedName.test(name.trim()))
    ? 'name' : !chosen ? 'target' : 'submit'
  async function submit() {
    if (!ready || !chosen || saving) return
    setSaving(true)
    setError('')
    try {
      await onCreate({ kind, parent: element.id, isDef: false, targetId: chosen.id, name: name.trim() || undefined })
      onClose()
    } catch (reason) {
      setError(reason instanceof Error ? reason.message : String(reason))
    } finally { setSaving(false) }
  }
  return <Modal title={label.action} subtitle={element.qname} onClose={onClose} footer={<>
    <button type="button" className="btn" onClick={onClose}>Cancel</button>
    <button type="submit" form={formId} className="btn btn-primary" disabled={!ready || saving}
      data-practice-member-field={field === 'submit' && !saving ? kind : undefined}>{kind === 'objective' ? 'Add objective' : label.action}</button>
  </>}>
    <form id={formId} onSubmit={event => { event.preventDefault(); void submit() }}>
      <p className="form-hint">{label.hint}</p>
      {kind !== 'objective' && <label className="field" htmlFor={nameId}>
        <span className="field-label">{kind === 'actor' ? 'Actor role name' : 'Subject name (optional)'}</span>
        <input id={nameId} className="input mono" value={name} onChange={event => setName(event.target.value)}
          spellCheck={false} disabled={saving || !!existingName} data-practice-member-field={field === 'name' ? kind : undefined} />
      </label>}
      <div data-practice-member-field={field === 'target' ? kind : undefined}>
        <ReferenceField label={label.target} listLabel={label.target + ' suggestions'} placeholder="Search by name"
          emptyMessage="No matching declarations" value={reference} onChange={setReference}
          candidates={choices.map(target => ({ name: target.name, reference: target.qname, file: target.file }))}
          disabled={saving} />
      </div>
      {error && <p className="form-error" role="alert">{error}</p>}
    </form>
  </Modal>
}
