export interface StandardEdition {
  name: string
  version: string
  document?: string
  revised?: string
  url: string
}

export interface StandardsBundle {
  release: string
  status: 'published' | 'preview' | ''
  publishedAt: string
  url: string
  editions?: StandardEdition[]
}

export interface ReleaseUpdates {
  checkedAt?: string
  disabled?: boolean
  published?: StandardsBundle
  preview?: StandardsBundle
  app?: { version: string; publishedAt: string; url: string; newer: boolean }
}

export const bundleLabel = (bundle: StandardsBundle) => bundle.editions?.map(edition => `${edition.name} ${edition.version}`).join(' / ') || ''
export const releaseDate = (date?: string) => date?.slice(0, 10) || ''
