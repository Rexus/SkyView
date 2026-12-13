import type { RealizationLibrary } from './projects.ts'
import type { SysmlElement } from './types.ts'

const nativeKinds: Record<string, string> = {
  allocation: 'Allocation', attribute: 'Attribute', interface: 'Interface',
  item: 'Item', part: 'Part', port: 'Port',
}

export function compatibleRealizationDefinitions(library: RealizationLibrary | undefined, element: SysmlElement) {
  const kind = nativeKinds[element.kind]
  if (library?.status !== 'available' || !element.name || element.implicit || !kind) return []
  const nativeKind = kind + (element.isDef ? 'Definition' : 'Usage')
  return library.definitions?.filter(definition => definition.appliesTo?.includes(nativeKind)) ?? []
}
