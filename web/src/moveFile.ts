import type { SysmlElement, SysmlModel } from './types'

export function moveFileOwners(model: SysmlModel) {
  return new Set(model.elements.filter(item => item.kind === 'root' || item.kind === 'package' && !item.implicit)
    .map(item => item.id))
}

export function canMoveToFile(element: SysmlElement | undefined, file: string, owners: ReadonlySet<string>): element is SysmlElement {
  const name = element?.spans?.name
  return file.endsWith('.sysml') && !!element && element.kind === 'part' && !!element.name &&
    !element.implicit && (!element.file || element.file === file) &&
    !!name && name.end > name.start && owners.has(element.parentId)
}

export function moveFilePath(folder: string, name: string) {
  const stem = name.trim().replace(/\.sysml$/i, '')
  if (!stem || /[/\\]/.test(stem)) return ''
  const withExtension = `${stem}.sysml`
  return folder === '.' ? withExtension : `${folder}/${withExtension}`
}
