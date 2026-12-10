import assert from 'node:assert/strict'
import test from 'node:test'
import { eligibleRelationshipEndpoints, relationshipCommands, relationshipEditStart } from '../src/relationshipAuthoring.ts'

const declaration = (id, kind, parentId, options = {}) => ({
  id, qname: id, name: id.split('::').at(-1), kind, parentId, spans: { name: { start: 5, end: 9 } }, ...options,
})
const owner = declaration('Design', 'package', 'root')
const system = declaration('Design::system', 'part', owner.id)
const actuator = declaration('Design::actuator', 'part', owner.id)
const setpoint = declaration('Design::setpoint', 'attribute', owner.id, { typeId: 'Integer' })
const measured = declaration('Design::measured', 'attribute', owner.id, { typeId: 'Integer' })
const label = declaration('Design::label', 'attribute', owner.id, { typeId: 'String' })
const requirement = declaration('Requirements::secure', 'requirement', 'Requirements', { file: 'Requirements.sysml' })
const template = declaration('Requirements::Template', 'requirement', 'Requirements', { isDef: true })
const inherited = declaration('Design::inherited', 'part', owner.id, { implicit: true })
const verification = declaration('Design::check', 'verification', owner.id)
const objective = declaration('Design::check::objective', 'objective', verification.id)
const incompleteCase = declaration('Design::incomplete', 'verification', owner.id)
const file = { name: 'Design.sysml', model: {
  elements: [owner, system, actuator, setpoint, measured, label, inherited, verification, objective, incompleteCase],
  external: [requirement, template],
} }

test('relationship choices use qualified role declarations and exclude invalid candidates', () => {
  assert.deepEqual(eligibleRelationshipEndpoints(file, owner, 'binding', 'target', setpoint), [measured])
  assert.deepEqual(eligibleRelationshipEndpoints(file, owner, 'satisfy', 'target', system), [requirement])
  assert.deepEqual(eligibleRelationshipEndpoints(file, owner, 'connection', 'target', system), [actuator])
  assert.deepEqual(eligibleRelationshipEndpoints(file, owner, 'verify', 'source', requirement), [verification])
})

test('diagram satisfaction actions prefill the clicked role in either direction', () => {
  const opened = []
  const open = request => opened.push(request)
  relationshipCommands(file, owner, system, open).find(item => item.label === 'Satisfies requirement…').run()
  relationshipCommands(file, owner, requirement, open).find(item => item.label === 'Satisfied by…').run()
  assert.deepEqual(opened, [
    { kind: 'satisfy', owner: owner.id, source: system.id, target: undefined },
    { kind: 'satisfy', owner: owner.id, source: undefined, target: requirement.id },
  ])
  assert.deepEqual(relationshipCommands(file, owner, inherited, open), [])
})

test('verification commands select only cases with an existing objective', () => {
  const opened = []
  const open = request => opened.push(request)
  relationshipCommands(file, owner, requirement, open).find(item => item.label === 'Verified by…').run()
  relationshipCommands(file, owner, verification, open).find(item => item.label === 'Verifies requirement…').run()
  assert.equal(relationshipCommands(file, owner, incompleteCase, open).some(item => item.label === 'Verifies requirement…'), false)
  assert.deepEqual(opened, [
    { kind: 'verify', owner: owner.id, source: undefined, target: requirement.id },
    { kind: 'verify', owner: owner.id, source: verification.id, target: undefined },
  ])
})

test('resolved relationships prefill both roles for editing and keep contextual refusal explicit', () => {
  const relationship = declaration('Design::satisfy_probe', 'satisfy', owner.id, {
    sourceId: system.id, targetId: requirement.id,
  })
  const extended = { ...file, model: { ...file.model, elements: [...file.model.elements, relationship] } }
  assert.deepEqual(relationshipEditStart(extended, relationship), {
    kind: 'satisfy', owner: owner.id, source: system.id, target: requirement.id, edit: relationship,
  })
  relationship.sourceNodeId = actuator.id
  assert.equal(relationshipEditStart(extended, relationship), undefined)
  relationship.sourceNodeId = system.id
  relationship.file = 'foreign.sysml'
  assert.equal(relationshipEditStart(extended, relationship), undefined)
})

test('diagram interface options pair compatible native port occurrences', () => {
  const content = 'Plant sender receiver same api Signal'
  const named = (id, kind, parentId, options) => {
    const element = declaration(id, kind, parentId, options)
    const start = content.indexOf(element.name)
    element.spans.name = { start, end: start + element.name.length }
    return element
  }
  const plant = named('Plant', 'package', 'root')
  const signal = named('Plant::Signal', 'port', plant.id, { isDef: true })
  const sender = named('Plant::sender', 'part', plant.id)
  const receiver = named('Plant::receiver', 'part', plant.id)
  const same = named('Plant::same', 'part', plant.id)
  const ports = [sender, receiver, same].map(part => named(`${part.id}::api`, 'port', part.id,
    { type: part === receiver ? '~Signal' : 'Signal', typeId: signal.id }))
  const fixture = { name: 'Plant.sysml', content, model: { elements: [plant, signal, sender, receiver, same, ...ports] } }
  const opened = []
  const controls = relationshipCommands(fixture, plant, sender, selection => opened.push(selection))
  controls.find(item => item.label === 'Add interface between ports…').run()
  assert.deepEqual(opened, [{ kind: 'interface', owner: plant.id, source: 'sender.api', portConnection: true }])
  const noConjugate = { ...fixture, model: { elements: fixture.model.elements.filter(element => element !== ports[1]) } }
  assert.equal(relationshipCommands(noConjugate, plant, sender, () => {}).some(item => item.label === 'Add interface between ports…'), false)
})

test('linear succession uses the shared picker only for sibling action usages', () => {
  const process = declaration('Design::process', 'action', owner.id, { isDef: true })
  const step = declaration('Design::process::startStep', 'action', process.id)
  const next = declaration('Design::process::nextStep', 'action', process.id)
  const opened = []
  const extended = { ...file, model: { ...file.model, elements: [...file.model.elements, process, step, next] } }
  relationshipCommands(extended, process, step, request => opened.push(request))
    .find(item => item.label === 'Add linear succession…').run()
  assert.deepEqual(opened, [{ kind: 'succession', owner: process.id, source: step.id, target: undefined }])
  assert.equal(relationshipCommands(extended, owner, system, () => {}).some(item => item.label === 'Add linear succession…'), false)
})
