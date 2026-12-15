import { useEffect, useId, useRef, useState } from 'react'
import { Calculator, CircleCheck } from 'lucide-react'
import type { CalculationResponse } from '../api'
import type { FileResponse, NativeValidation } from '../types'
import { plural } from '../utils'
import Modal from './Modal'

function useAnalysis<Result>() {
  const request = useRef<AbortController>(null)
  const [value, setValue] = useState<Result>()
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)
  useEffect(() => () => request.current?.abort(), [])

  function clear() {
    setValue(undefined)
    setError('')
  }

  async function run(operation: (signal: AbortSignal) => Promise<Result>) {
    if (request.current) return
    const controller = new AbortController()
    request.current = controller
    setBusy(true)
    clear()
    try {
      const result = await operation(controller.signal)
      if (!controller.signal.aborted) setValue(result)
    } catch (error) {
      if (!controller.signal.aborted) setError(error instanceof Error ? error.message : String(error))
    } finally {
      request.current = null
      if (!controller.signal.aborted) setBusy(false)
    }
  }
  return { value, error, busy, run, clear }
}

function argumentsOf(text: string) {
  return text.trim() ? text.split(',').map(field => {
    const value = field.trim()
    if (value === 'true' || value === 'false') return value === 'true'
    const number = Number(value)
    if (!/^[+-]?(?:\d+(?:\.\d*)?|\.\d+)(?:e[+-]?\d+)?$/i.test(value) || !Number.isFinite(number)) {
      throw new Error('Enter comma-separated numbers or Booleans such as 0.2, 0.5, true.')
    }
    return number
  }) : []
}

export function CalculationDialog({ file, names, evaluate, onClose, saved }: {
  file: string
  names: string[]
  evaluate: (name: string, args: (number | boolean)[], signal: AbortSignal) => Promise<CalculationResponse>
  onClose: () => void
  saved?: boolean
}) {
  const choices = useId()
  const [name, setName] = useState(names[0] ?? '')
  const [args, setArgs] = useState('')
  const { value, error, busy, run, clear } = useAnalysis<number | boolean>()
  return <Modal title="Evaluate calculation" subtitle={saved ? `${file} · Saved source` : file} icon={<Calculator size={20} />} onClose={onClose}>
    <form className="project-form" onChange={clear} onSubmit={event => {
      event.preventDefault()
      void run(async signal => {
        const result = await evaluate(name.trim(), argumentsOf(args), signal)
        if (result.value === undefined) throw new Error(result.evaluationError ?? 'The calculation returned no value.')
        return result.value
      })
    }}>
      <label className="field"><span className="field-label">Calculation</span>
        <input className="input mono" list={choices} required value={name} onChange={event => setName(event.target.value)} disabled={busy} />
        <datalist id={choices}>{names.map(option => <option key={option} value={option} />)}</datalist>
      </label>
      <label className="field"><span className="field-label">Arguments</span>
        <input className="input mono" value={args} onChange={event => setArgs(event.target.value)} disabled={busy} placeholder="0.2, 0.5" />
        <span className="form-hint">Enter numbers or Booleans in declaration order. Leave empty for a calculation without inputs.</span>
      </label>
      <button className="btn btn-primary" type="submit" disabled={busy}>{busy ? 'Evaluating…' : 'Evaluate'}</button>
      {error && <p className="form-error" role="alert">{error}</p>}
      {value !== undefined && <output aria-live="polite">Result <strong className="mono">{String(value)}</strong></output>}
    </form>
  </Modal>
}

export function modelCalculationNames(file: FileResponse) {
  return file.model.elements.filter(element => element.kind === 'calc' && element.isDef && element.name)
    .map(element => element.qname)
}

export function ProjectCalculationDialog({ file, loadModel, evaluate, onClose }: {
  file: string
  loadModel: (file: string, signal: AbortSignal) => Promise<FileResponse>
  evaluate: (name: string, args: (number | boolean)[], signal: AbortSignal) => Promise<CalculationResponse>
  onClose: () => void
}) {
  const [names, setNames] = useState<string[]>()
  const [error, setError] = useState('')
  useEffect(() => {
    const request = new AbortController()
    loadModel(file, request.signal).then(model => {
      if (!request.signal.aborted) setNames(modelCalculationNames(model))
    }).catch(error => {
      if (!request.signal.aborted) setError(error.message)
    })
    return () => request.abort()
  }, [file, loadModel])
  if (names?.length) return <CalculationDialog file={file} names={names} evaluate={evaluate} onClose={onClose} saved />
  return <Modal title="Evaluate calculation" subtitle={file} onClose={onClose}>
    {error ? <p className="form-error" role="alert">{error}</p> :
      <p role="status">{names ? 'No calculation definitions found in this file.' : 'Loading calculations…'}</p>}
  </Modal>
}

export function ProjectValidationDialog({ validate, onClose, practice }: {
  validate: (signal: AbortSignal) => Promise<NativeValidation>
  onClose: () => void
  practice?: boolean
}) {
  const { value, error, busy, run } = useAnalysis<NativeValidation>()
  const practicePassed = practice && !busy && value?.status === 'passed'
  return <Modal title="Validate project" icon={<CircleCheck size={20} />} onClose={onClose} className={practice ? 'practice-validation' : undefined}
    footer={<button className="btn btn-primary primary-focus" type="button" disabled={busy}
      data-practice-target="run-validation" data-practice-active={practice && !busy && !practicePassed || undefined}
      onClick={() => void run(validate)}>{busy ? 'Validating…' : value ? 'Validate again' : 'Validate'}</button>}>
    {practice ? <p className="practice-dialog-hint" data-practice-passed={practicePassed || undefined}>
      {practicePassed ? <>The saved model passed. Click <strong>Close</strong> in the top-right corner to finish the lesson.</>
        : <>Click <strong>{value ? 'Validate again' : 'Validate'}</strong> at the bottom right to check the saved model.</>}
    </p> : <p>Check the saved SysML and KerML files with the official pilot.</p>}
    {busy && <p role="status">Checking the project…</p>}
    {(error || value?.error) && <p className="form-error" role="alert">{error || value?.error}</p>}
    {value && value.status !== 'unavailable' && <>
      <p role="status">{value.status === 'passed' ? 'Project validation passed' : 'Project validation found issues'}
        {' · '}{plural(value.filesChecked, 'file')}{' · '}{value.release.release}</p>
      {!!value.diagnostics.length && <ul>{value.diagnostics.map((issue, index) =>
        <li key={index}>{issue.file}:{issue.line} · {issue.severity} · {issue.message}</li>)}</ul>}
      {!!value.libraryDiagnostics?.length && <details>
        <summary>{plural(value.libraryDiagnostics.length, 'official library issue')}</summary>
        <ul>{value.libraryDiagnostics.map((issue, index) => <li key={index}>{issue.file}:{issue.line} · {issue.message}</li>)}</ul>
      </details>}
    </>}
    {value?.status === 'unavailable' && !value.error && <p role="alert">The official pilot did not complete.</p>}
  </Modal>
}
