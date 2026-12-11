import assert from 'node:assert/strict'
import test from 'node:test'
import { directRelationshipTargets, eligibleRelationshipEndpoints, messageEvents, messagePayloads, relationshipCommands, relationshipEditStart } from '../src/relationshipAuthoring.ts'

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

test('drawing offers only sibling relationships and preserves satisfaction direction from either end', () => {
  const goal = declaration('Design::goal', 'requirement', owner.id)
  const derived = declaration('Design::derived', 'requirement', owner.id)
  const nested = declaration('Design::actuator::child', 'part', actuator.id)
  const connected = declaration('Design::link', 'connection', owner.id, { sourceId: actuator.id, targetId: system.id })
  const fixture = { ...file, model: { ...file.model, elements: [...file.model.elements, goal, derived, nested, connected] } }
  const from = directRelationshipTargets(fixture, owner, system)
  assert.deepEqual(from.get(actuator.id).map(item => item.kind), ['dependency', 'allocation'])
  assert.equal(from.has(requirement.id), false)
  assert.equal(from.has(nested.id), false)
  assert.equal(from.has(inherited.id), false)
  const reverse = directRelationshipTargets(fixture, owner, goal)
  assert.deepEqual(reverse.get(system.id).find(item => item.kind === 'satisfy'), {
    kind: 'satisfy', parent: owner.id, sourceId: system.id, targetId: goal.id,
  })
  assert.deepEqual(reverse.get(derived.id).find(item => item.kind === 'derivation'), {
    kind: 'derivation', parent: owner.id, sourceId: goal.id, targetId: derived.id,
  })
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

test('requirement derivation starts with the original usage and offers only sibling requirement usages', () => {
  const original = declaration('Design::systemGoal', 'requirement', owner.id)
  const derived = declaration('Design::moduleGoal', 'requirement', owner.id)
  const definition = declaration('Design::Template', 'requirement', owner.id, { isDef: true })
  const nested = declaration('Design::actuator::nestedGoal', 'requirement', actuator.id)
  const relation = declaration('Design::derivation', 'derivation', owner.id, {
    sourceId: original.id, targetId: derived.id, sourceNodeId: original.id, targetNodeId: derived.id,
  })
  const fixture = { ...file, model: { ...file.model, elements: [...file.model.elements, original, derived, definition, nested, relation] } }
  assert.deepEqual(eligibleRelationshipEndpoints(fixture, owner, 'derivation', 'target', original), [derived])
  assert.deepEqual(eligibleRelationshipEndpoints(fixture, actuator, 'derivation', 'target'), [])
  const opened = []
  relationshipCommands(fixture, owner, original, request => opened.push(request))
    .find(item => item.label === 'Add requirement derivation…').run()
  assert.deepEqual(opened, [{ kind: 'derivation', owner: owner.id, source: original.id, target: undefined }])
  assert.deepEqual(relationshipEditStart(fixture, relation), {
    kind: 'derivation', owner: owner.id, source: original.id, target: derived.id, edit: relation,
  })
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

test('message picking uses explicit sibling events and item definitions', () => {
  const scenario = declaration('Design::scenario', 'occurrence', owner.id)
  const sender = declaration('Design::scenario::sender', 'part', scenario.id)
  const receiver = declaration('Design::scenario::receiver', 'part', scenario.id)
  const sent = declaration('Design::scenario::sender::sent', 'event occurrence', sender.id)
  const arrived = declaration('Design::scenario::receiver::arrived', 'event occurrence', receiver.id)
  const inherited = declaration('Design::scenario::receiver::inherited', 'event occurrence', receiver.id, { implicit: true })
  const signal = declaration('Signals::Command', 'item', 'Signals', { isDef: true, file: 'Signals.sysml' })
  const wrong = declaration('Signals::Wrong', 'attribute', 'Signals', { isDef: true, file: 'Signals.sysml' })
  const message = declaration('Design::scenario::command', 'message', scenario.id, {
    typeId: signal.id, sourceId: sent.id, sourceNodeId: sender.id, targetId: arrived.id, targetNodeId: receiver.id,
  })
  const fixture = { ...file, model: { elements: [owner, scenario, sender, receiver, sent, arrived, inherited, message],
    external: [signal, wrong] } }
  const opened = []
  assert.deepEqual(messageEvents(fixture, scenario).map(endpoint => endpoint.name), ['receiver.arrived', 'sender.sent'])
  assert.deepEqual(messagePayloads(fixture), [signal])
  relationshipCommands(fixture, scenario, sender, selection => opened.push(selection))
    .find(item => item.label === 'Add message…').run()
  assert.deepEqual(opened, [{ kind: 'message', owner: scenario.id, source: sent.id }])
  assert.deepEqual(relationshipEditStart(fixture, message), {
    kind: 'message', owner: scenario.id, source: sent.id, target: arrived.id, edit: message,
  })
  message.spans.bodyOpen = 40
  assert.equal(relationshipEditStart(fixture, message), undefined)
  message.spans.bodyOpen = -1
  message.targetId = inherited.id
  assert.equal(relationshipEditStart(fixture, message), undefined)
  fixture.model.elements = fixture.model.elements.filter(element => element !== arrived)
  assert.equal(relationshipCommands(fixture, scenario, sender, () => {}).some(item => item.label === 'Add message…'), false)
})
