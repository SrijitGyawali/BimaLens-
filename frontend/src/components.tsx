import { useEffect, useRef } from 'react'
import type { ReactNode } from 'react'
import { AlertCircle, ArrowDownRight, ArrowUpRight, Database, ExternalLink, FileText, X } from 'lucide-react'
import { useResource } from './api'
import type { Fact, Metric, Period, Source, TrendPoint } from './api'
import { humanize, metricValue, npr, periodLabel, periodShort, shortNpr } from './format'
import type { ValueFormat } from './format'

export type OpenSource = (id: string) => void

export function PageHeading({ title, children }: { title: string; children: ReactNode }) {
  return <header className="page-heading"><h1>{title}</h1><p>{children}</p></header>
}

export function State({ type, children, retry }: { type: 'loading' | 'error' | 'empty'; children: ReactNode; retry?: () => void }) {
  return <div className={'state state-' + type} role={type === 'error' ? 'alert' : 'status'}>
    {type === 'loading' ? <span className="spinner" /> : type === 'error' ? <AlertCircle size={23} /> : <Database size={23} />}
    <p>{children}</p>
    {retry && <button className="button" onClick={retry}>Try again</button>}
  </div>
}

export function Warnings({ warnings }: { warnings?: string[] }) {
  if (!warnings?.length) return null
  return <aside className="warnings" aria-label="Data notes">
    <AlertCircle size={17} /><ul>{[...new Set(warnings)].map(warning => <li key={warning}>{warning}</li>)}</ul>
  </aside>
}

export function Evidence({ ids, open }: { ids?: string[]; open: OpenSource }) {
  if (!ids?.length) return null
  return <span className="evidence">
    {[...new Set(ids)].map((id, index) => <button key={id} onClick={() => open(id)} className="evidence-button" aria-label={'Open source ' + (index + 1)}>
      <FileText size={13} /> Source{ids.length > 1 ? ' ' + (index + 1) : ''}
    </button>)}
  </span>
}

export function Value({ metric, format, open, directional = false }: {
  metric?: Metric; format: ValueFormat; open: OpenSource; directional?: boolean
}) {
  const available = metric?.status === 'available' && metric.value !== null
  const direction = available && directional ? Math.sign(Number(metric.value)) : 0
  return <div className="metric-value">
    <span className={direction > 0 ? 'up' : direction < 0 ? 'down' : available ? '' : 'unavailable'} title={metric?.reason}>
      {direction > 0 && <ArrowUpRight size={14} aria-hidden="true" />}
      {direction < 0 && <ArrowDownRight size={14} aria-hidden="true" />}
      {metricValue(metric, format)}
    </span>
    <Evidence ids={metric?.source_ids} open={open} />
  </div>
}

export type Bar = { period: Period; metric: Metric }

// Bars draws one metric across periods, with an accessible data table underneath.
export function Bars({ title, subtitle, bars, format, open, empty }: {
  title: string; subtitle: string; bars: Bar[]; format: ValueFormat; open: OpenSource; empty: string
}) {
  const values = bars.map(({ metric }) => metric.status === 'available' && metric.value !== null ? Number(metric.value) : null)
  const available = values.filter((value): value is number => value !== null)
  const max = available.length ? Math.max(...available, 0) : 0
  const min = available.length ? Math.min(...available, 0) : 0
  const range = max - min || 1
  const scale = (value: number) => format === 'npr' ? shortNpr(value) : metricValue({ value, unit: '', status: 'available', source_ids: [] }, format)
  return <section className="panel trend-panel">
    <div className="panel-heading"><h2>{title}</h2><p>{subtitle}</p></div>
    {!available.length ? <State type="empty">{empty}</State> :
      <div className="trend-chart" aria-label={title + ' chart'}>
        <div className="trend-scale" aria-hidden="true"><span>{scale(max)}</span><span>{scale(min)}</span></div>
        <div className="trend-columns">
          {bars.map(({ period, metric }, index) => {
            const value = values[index]
            const magnitude = value === null ? 0 : Math.abs(value) / range * 100
            const bottom = value === null || value >= 0 ? -min / range * 100 : (value - min) / range * 100
            return <div className="trend-column" key={period.id}>
              <div className="trend-track" aria-hidden="true" title={periodLabel(period) + ' · ' + metricValue(metric, format)}>
                {value !== null && <span className={'trend-bar' + (value < 0 ? ' negative' : '')} style={{ height: magnitude + '%', bottom: bottom + '%', minHeight: value === 0 ? 2 : undefined, animationDelay: index * 45 + 'ms' }} />}
              </div>
              <span title={periodLabel(period)}>{periodShort(period)}</span>
            </div>
          })}
        </div>
      </div>}
    {!!bars.length && <details className="trend-data"><summary>View period data</summary><div className="table-scroll">
      <table><thead><tr><th scope="col">Period</th><th scope="col">{title}</th></tr></thead>
        <tbody>{bars.map(bar => <tr key={bar.period.id}><th scope="row">{periodLabel(bar.period)}</th>
          <td><Value metric={bar.metric} format={format} open={open} /></td></tr>)}</tbody>
      </table>
    </div></details>}
  </section>
}

export function Trend({ points, open }: { points: TrendPoint[]; open: OpenSource }) {
  return <Bars title="Monthly premium" subtitle="Reported monthly gross premium · NPR" format="npr" open={open}
    bars={points.map(point => ({ period: point.period, metric: point.premium }))} empty="Monthly premiums are unavailable for this scope." />
}

export function InsurerLink({ id, name }: { id: string; name: string }) {
  return <a className="insurer-link" href={'#insurer/' + encodeURIComponent(id)}>{name}</a>
}

export function SourceLink({ source }: { source: Source }) {
  const valid = /^https?:\/\//i.test(source.source_url)
  return valid ? <a href={source.source_url} target="_blank" rel="noreferrer">Open original report <ExternalLink size={14} /></a> : null
}

export function SourceDialog({ id, close }: { id: string; close: () => void }) {
  const [response, retry] = useResource<{ source: Source; facts: Fact[]; warnings: string[] }>('/sources/' + encodeURIComponent(id))
  const ref = useRef<HTMLDialogElement>(null)
  useEffect(() => {
    const dialog = ref.current
    dialog?.showModal()
    return () => dialog?.close()
  }, [])
  return <dialog className="source-dialog" ref={ref} aria-labelledby="source-heading" onCancel={event => { event.preventDefault(); close() }}>
    <div className="dialog-heading"><h2 id="source-heading">Source evidence</h2><button autoFocus className="icon-button" onClick={close} aria-label="Close source evidence"><X size={22} /></button></div>
    {response.status === 'loading' && <State type="loading">Loading source evidence…</State>}
    {response.status === 'error' && <State type="error" retry={retry}>{response.message}</State>}
    {response.status === 'ready' && <>
      <h3>{response.data.source.report_title}</h3>
      <SourceLink source={response.data.source} />
      <dl className="source-meta">
        <div><dt>Filename</dt><dd>{response.data.source.filename}</dd></div>
        <div><dt>Retrieved</dt><dd><time dateTime={response.data.source.retrieved_at}>{response.data.source.retrieved_at.slice(0, 10)} UTC</time></dd></div>
        <div><dt>Report version</dt><dd>{response.data.source.version}</dd></div>
        <div><dt>Parser version</dt><dd>{response.data.source.parser_version}</dd></div>
        <div className="hash"><dt>SHA-256</dt><dd><code>{response.data.source.sha256}</code></dd></div>
      </dl>
      <Warnings warnings={[...(response.data.source.warnings ?? []), ...(response.data.warnings ?? [])]} />
      <h3>Source cells</h3>
      {!response.data.facts?.length ? <State type="empty">No facts were extracted from this report.</State> : <div className="table-scroll"><table>
        <thead><tr>{['Insurer', 'Period', 'Metric', 'Sheet', 'Cell', 'Reported value', 'Normalized value', 'Quality'].map(label => <th key={label} scope="col">{label}</th>)}</tr></thead>
        <tbody>{response.data.facts.map((fact, index) => <tr key={index}>
          <td>{fact.insurer_id ?? 'Industry total'}</td><td>{fact.period_id}</td><td>{humanize(fact.metric_key)}</td>
          <td>{fact.sheet_or_page}</td><td><code>{fact.cell_or_row}</code></td><td>{fact.raw_value} {fact.raw_unit}</td>
          <td>{fact.value === null ? 'Unavailable' : fact.unit === 'NPR' ? npr(fact.value) : fact.value}</td><td>{fact.quality_status}</td>
        </tr>)}</tbody>
      </table></div>}
    </>}
  </dialog>
}
