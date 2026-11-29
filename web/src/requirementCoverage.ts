import type { SysmlElement, SysmlModel } from './types'
import { displayName } from './utils.ts'

export const satisfactionStatus = {
 asserted: { label: 'Assertion recorded', tone: 'positive' },
 negated: { label: 'Negative assertion', tone: 'negative' },
 mixed: { label: 'Mixed assertions', tone: 'pending' },
 unresolved: { label: 'Unresolved', tone: 'pending' },
 unassessed: { label: 'No assertion', tone: 'pending' },
 definition: { label: 'Definition', tone: 'neutral' },
} as const

export type SatisfactionStatus = keyof typeof satisfactionStatus
export type StatusTone = typeof satisfactionStatus[SatisfactionStatus]['tone']

export type LinkedRequirement = {
 key: string
 name: string
 requirement?: SysmlElement
 status: SatisfactionStatus
}

function linkedCoverage(links: LinkedRequirement[]) {
 const asserted = links.filter(link => link.status === 'asserted').length
 const tone: StatusTone = links.length === 0 ? 'neutral'
  : asserted === links.length ? 'positive'
  : links.some(link => link.status === 'negated') ? 'negative' : 'pending'
 return { links, tone, label: links.length ? `${asserted}/${links.length} asserted` : '' }
}

export type LinkedRequirementCoverage = ReturnType<typeof linkedCoverage>

export function requirementCoverage(model: SysmlModel, requirements: SysmlElement[]) {
 const elements = new Map(model.elements.map(element => [element.id, element]))
 const byRequirement = new Map(requirements.map(requirement => [requirement.id, requirement]))
 const assertions = new Map<string, SysmlElement[]>()
 const dependencies = new Map<string, SysmlElement[]>()
 const owned = new Map<string, SysmlElement[]>()
 const add = (map: Map<string, SysmlElement[]>, id: string, element: SysmlElement) => {
  const group = map.get(id)
  if (group) group.push(element)
  else map.set(id, [element])
 }
 for (const element of model.elements) {
  if (element.kind === 'satisfy' && element.requirementId) add(assertions, element.requirementId, element)
  if (element.kind === 'dependency' && element.sourceId) add(dependencies, element.sourceId, element)
 }
 for (const requirement of requirements) {
  if (!requirement.isDef && !requirement.direction && byRequirement.has(requirement.parentId)) {
   add(owned, requirement.parentId, requirement)
  }
 }

 const states = new Map(requirements.map(requirement => {
  const positive = new Map<string, SysmlElement>()
  const negative = new Map<string, SysmlElement>()
  const links = assertions.get(requirement.id) ?? []
  let unresolved = false
  for (const assertion of links) {
   const satisfier = assertion.satisfierId && elements.get(assertion.satisfierId)
   if (!satisfier) unresolved = true
   else (assertion.negated ? negative : positive).set(satisfier.id, satisfier)
  }
  const status: SatisfactionStatus = requirement.isDef ? 'definition'
   : positive.size && negative.size ? 'mixed' : unresolved ? 'unresolved'
   : positive.size ? 'asserted' : negative.size ? 'negated' : 'unassessed'
  return [requirement.id, { status, positive: [...positive.values()], negative: [...negative.values()], hasAssertions: !!links.length }]
 }))

 const linked = (requirement: SysmlElement): LinkedRequirement => ({
  key: requirement.id, name: displayName(requirement), requirement,
  status: states.get(requirement.id)?.status ?? 'unresolved',
 })
 return new Map(requirements.map(requirement => {
  const suppliers = new Map<string, LinkedRequirement>()
  for (const dependency of dependencies.get(requirement.id) ?? []) {
   const target = dependency.targetId && elements.get(dependency.targetId)
   if (target && target.kind !== 'requirement') continue
   const entry = target ? linked(target) : {
    key: dependency.target ?? dependency.id, name: dependency.target ?? displayName(dependency), status: 'unresolved' as const,
   }
   suppliers.set(entry.key, entry)
  }
  const children: LinkedRequirement[] = []
  const seen = new Set([requirement.id])
  const pending = [...(owned.get(requirement.id) ?? [])].reverse()
  while (pending.length) {
   const child = pending.pop()!
   if (seen.has(child.id)) continue
   seen.add(child.id)
   children.push(linked(child))
   const descendants = owned.get(child.id) ?? []
   for (let i = descendants.length - 1; i >= 0; i--) pending.push(descendants[i])
  }
  return [requirement.id, { ...states.get(requirement.id)!, dependencies: linkedCoverage([...suppliers.values()]),
   subrequirements: linkedCoverage(children) }]
 }))
}
