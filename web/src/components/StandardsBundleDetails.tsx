import { ExternalLink } from 'lucide-react'
import { releaseDate, type StandardsBundle } from '../standards'

export default function StandardsBundleDetails({ bundle, commit }: { bundle: StandardsBundle; commit?: string }) {
  return <dl className="standards-bundle-details">
    {bundle.editions?.map(edition => <div key={edition.name} className="standards-bundle-row">
      <dt>{edition.name} {edition.version}</dt>
      <dd>
        <a href={edition.url} target="_blank" rel="noreferrer">
          {edition.document ?? (bundle.status === 'preview' ? 'Preview notes' : 'OMG specification')}
          <ExternalLink size={11} aria-hidden="true" />
        </a>
        {edition.revised && <span>Revised {edition.revised}</span>}
      </dd>
    </div>)}
    <div className="standards-bundle-row">
      <dt>Standards bundle</dt>
      <dd>
        {bundle.url
          ? <a href={bundle.url} target="_blank" rel="noreferrer">{bundle.release}<ExternalLink size={11} aria-hidden="true" /></a>
          : <span>{bundle.release}</span>}
        {bundle.status === 'preview' && <span>Preview</span>}
        {bundle.publishedAt && <span>Published {releaseDate(bundle.publishedAt)}</span>}
      </dd>
    </div>
    {commit && <div className="standards-bundle-row">
      <dt>Source revision</dt>
      <dd><a className="mono" href={`https://github.com/Systems-Modeling/SysML-v2-Release/tree/${commit}`}
        target="_blank" rel="noreferrer" title={commit}>{commit.slice(0, 12)}<ExternalLink size={11} aria-hidden="true" /></a></dd>
    </div>}
  </dl>
}
