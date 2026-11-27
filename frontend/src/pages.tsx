import { useState } from 'react'
import type { FormEvent } from 'react'
import { ArrowLeft, ArrowRight, ChartNoAxesColumn, FileText, Search } from 'lucide-react'
import { request, useResource } from './api'
import type { Answer, Change, Insurer, Overview as OverviewData, Period, Profile, Scope, Source, Status, Structure as StructureData, TrendPoint } from './api'
import { Bars, Evidence, InsurerLink, PageHeading, SourceLink, State, Trend, Value, Warnings } from './components'
import type { OpenSource } from './components'
import { metricSort, metricValue, periodLabel, scopeName } from './format'

type PageProps = { query: string; open: OpenSource }

export function Overview({ query, scope, open }: PageProps & { scope: Scope }) {
  const [overview, retry] = useResource<OverviewData>('/market/overview?' + query)
  const [trends, retryTrends] = useResource<{ points: TrendPoint[]; warnings: string[] }>('/market/trends?metric=gross_premium&scope=' + scope)
  const [ranking] = useResource<{ insurers: Insurer[] }>('/insurers?' + query)
  const ranked = ranking.status === 'ready' ? [...(ranking.data.insurers ?? [])].filter(row => row.market_share.status === 'available' && row.market_share.value !== null)
    .sort((a, b) => metricSort(a.market_share, b.market_share, false)).slice(0, 5) : []
  return <>
    <PageHeading title="Market overview">Reported premiums and monthly changes in Nepal’s {scopeName[scope].toLowerCase()} market.</PageHeading>
    {overview.status === 'loading' && <State type="loading">Loading market overview…</State>}
    {overview.status === 'error' && <State type="error" retry={retry}>{overview.message}</State>}
    {overview.status === 'ready' && (!overview.data.period ? <State type="empty">Import an official report to view this market.</State> : <>
      <div className="kpis">
        <article className="panel kpi"><h2>Monthly gross premium</h2>
          <Value metric={overview.data.premium} format="npr" open={open} />
          <p>{periodLabel(overview.data.period)}</p></article>
        <article className="panel kpi"><h2>Monthly premium growth</h2>
          <Value metric={overview.data.growth} format="pct" open={open} directional />
          <p>{overview.data.comparison_period ? 'Compared with ' + periodLabel(overview.data.comparison_period) : overview.data.growth.reason || 'No comparable prior month'}</p></article>
        <article className="panel kpi"><h2>Policies issued this month</h2>
          <strong>{overview.data.policies_issued?.status === 'available' && overview.data.policies_issued.value !== null ? BigInt(overview.data.policies_issued.value).toLocaleString('en-IN') : 'Unavailable'}</strong>
          <Evidence ids={overview.data.policies_issued?.source_ids} open={open} /><p>Policy count, not unique insured people</p></article>
      </div>
      <section className="panel policy-strip" aria-label="Reported policy indicators">
        <div><h2>Active policies at month end</h2><strong>{overview.data.active_policies?.value !== null && overview.data.active_policies?.value !== undefined ? BigInt(overview.data.active_policies.value).toLocaleString('en-IN') : 'Unavailable'}</strong><Evidence ids={overview.data.active_policies?.source_ids} open={open} /></div>
        <p>Active policies are shown only where reported. Monthly premiums and month-end policy counts measure different things.</p>
      </section>
      <Warnings warnings={overview.data.warnings} />
      <div className="overview-grid">
        <div>
          {trends.status === 'loading' && <State type="loading">Loading premium history…</State>}
          {trends.status === 'error' && <State type="error" retry={retryTrends}>{trends.message}</State>}
          {trends.status === 'ready' && <><Trend points={trends.data.points ?? []} open={open} /><Warnings warnings={trends.data.warnings} /></>}
        </div>
        <section className="panel brief">
          <div className="panel-heading"><h2>Market brief</h2><p>Calculated from the selected reporting period</p></div>
          <p>{overview.data.brief || 'A market brief is unavailable for this period.'}</p>
          <Evidence ids={[...(overview.data.premium.source_ids ?? []), ...(overview.data.growth.source_ids ?? [])]} open={open} />
          <dl className="brief-counts"><div><dt>Insurers</dt><dd>{overview.data.insurers_count}</dd></div><div><dt>Source reports</dt><dd>{overview.data.sources_count}</dd></div></dl>
        </section>
      </div>
      {!!ranked.length && <section className="panel ranking"><div className="panel-heading"><h2>Leading insurers by market share</h2></div>
        <div className="table-scroll"><table><thead><tr><th scope="col">Insurer</th><th scope="col">Reported premium</th><th scope="col">Market share</th></tr></thead>
          <tbody>{ranked.map(row => <tr key={row.id}><th scope="row"><InsurerLink id={row.id} name={row.name} /></th><td><Value metric={row.premium} format="npr" open={open} /></td>
            <td><Value metric={row.market_share} format="pct" open={open} /></td></tr>)}</tbody></table></div>
      </section>}
    </>)}
  </>
}

const sorts = { premium: 'Reported premium', market_share: 'Market share', growth: 'Monthly growth', share_change: 'Share change' } as const
type InsurerSort = keyof typeof sorts

export function Insurers({ query, open }: PageProps) {
  const [response, retry] = useResource<{ insurers: Insurer[]; warnings: string[] }>('/insurers?' + query)
  const [search, setSearch] = useState('')
  const [sort, setSort] = useState<InsurerSort>('premium')
  const all = response.status === 'ready' ? response.data.insurers ?? [] : []
  const rows = all.filter(row => row.name.toLowerCase().includes(search.trim().toLowerCase()))
    .sort((a, b) => metricSort(a[sort], b[sort], sort === 'premium') || a.name.localeCompare(b.name))
  return <>
    <PageHeading title="Insurers">Compare reported premium, share and monthly growth for the selected scope. Select an insurer to open its profile.</PageHeading>
    {response.status === 'loading' && <State type="loading">Loading insurer data…</State>}
    {response.status === 'error' && <State type="error" retry={retry}>{response.message}</State>}
    {response.status === 'ready' && <><Warnings warnings={response.data.warnings} />
      {!all.length ? <State type="empty">No insurer observations are available for this period.</State> : <section className="panel">
        <div className="table-controls"><label className="search"><Search size={17} /><input type="search" aria-label="Search insurers" placeholder="Search insurers" value={search} onChange={event => setSearch(event.target.value)} /></label>
          <label>Rank by <select value={sort} onChange={event => setSort(event.target.value as InsurerSort)}>
            {Object.entries(sorts).map(([key, label]) => <option key={key} value={key}>{label}</option>)}</select></label>
        </div>
        <p className="result-count" aria-live="polite">{rows.length} of {all.length} insurers</p>
        {!rows.length ? <State type="empty">No insurers match your search.</State> : <div className="table-scroll"><table>
          <thead><tr><th scope="col">Insurer</th>{Object.entries(sorts).map(([key, label]) => <th key={key} scope="col" aria-sort={key === sort ? 'descending' : undefined}>{label}</th>)}</tr></thead>
          <tbody>{rows.map(row => <tr key={row.id}><th scope="row"><InsurerLink id={row.id} name={row.name} /></th>
            <td><Value metric={row.premium} format="npr" open={open} /></td><td><Value metric={row.market_share} format="pct" open={open} /></td>
            <td><Value metric={row.growth} format="pct" open={open} directional /></td><td><Value metric={row.share_change} format="pp" open={open} directional /></td>
          </tr>)}</tbody>
        </table></div>}
      </section>}
    </>}
  </>
}

const shareAvailable = (row: Change) => row.share_change.status === 'available' && row.share_change.value !== null

export function Changes({ query, open }: PageProps) {
  const [response, retry] = useResource<{ period: Period | null; comparison_period: Period | null; changes: Change[]; threshold: number; warnings: string[] }>('/market/changes?' + query)
  const [flaggedOnly, setFlaggedOnly] = useState(false)
  const list = response.status === 'ready' ? response.data.changes ?? [] : []
  const moves = list.filter(shareAvailable).sort((a, b) => metricSort(a.share_change, b.share_change, false))
  const gain = moves.find(row => Number(row.share_change.value) > 0)
  const loss = [...moves].reverse().find(row => Number(row.share_change.value) < 0)
  const rows = list.filter(row => !flaggedOnly || row.flagged).sort((a, b) => {
    const magnitude = (row: Change) => row.growth.status === 'available' && row.growth.value !== null ? Math.abs(Number(row.growth.value)) : -1
    return magnitude(b) - magnitude(a) || a.name.localeCompare(b.name)
  })
  return <>
    <PageHeading title="Market changes">Track premium movement, market-share shifts and rule-based flags.</PageHeading>
    {response.status === 'loading' && <State type="loading">Loading market changes…</State>}
    {response.status === 'error' && <State type="error" retry={retry}>{response.message}</State>}
    {response.status === 'ready' && <><Warnings warnings={response.data.warnings} />
      {(!response.data.comparison_period || !response.data.period || !list.length) ? <State type="empty">No comparable insurer changes are available for this period.</State> : <>
        <div className="comparison">{periodLabel(response.data.comparison_period)} <ArrowRight size={16} aria-hidden="true" /> {periodLabel(response.data.period)}</div>
        <div className="change-summary">
          {([{ label: 'Largest share gain', row: gain }, { label: 'Largest share loss', row: loss }]).map(({ label, row }) =>
            <div className="panel kpi" key={label}><h2>{label}</h2><Value metric={row?.share_change} format="pp" open={open} directional />
              <p>{row?.name ?? 'No comparable movement in this direction'}</p></div>)}
        </div>
        <section className="panel">
          <div className="panel-heading flags-heading"><div><h2>Insurer movements</h2><p>Flags mark monthly premium changes with an absolute growth of at least {response.data.threshold}%.</p></div>
            <label><input type="checkbox" checked={flaggedOnly} onChange={event => setFlaggedOnly(event.target.checked)} /> Flagged only</label></div>
          {!rows.length ? <State type="empty">No insurer met the flag threshold for this period.</State> : <div className="table-scroll"><table>
            <thead><tr>{['Insurer', 'Previous monthly', 'Current monthly', 'Monthly growth', 'Share change', 'Rule flag'].map(label => <th key={label} scope="col">{label}</th>)}</tr></thead>
            <tbody>{rows.map(row => <tr key={row.id}><th scope="row"><InsurerLink id={row.id} name={row.name} /></th>
              <td><Value metric={row.previous} format="npr" open={open} /></td><td><Value metric={row.current} format="npr" open={open} /></td>
              <td><Value metric={row.growth} format="pct" open={open} directional /></td><td><Value metric={row.share_change} format="pp" open={open} directional /></td>
              <td>{row.flagged ? <span className="flag">Flagged</span> : '—'}</td></tr>)}</tbody>
          </table></div>}
        </section>
      </>}
    </>}
  </>
}

const questions = ['What changed in total premiums?', 'Which insurer gained the most market share?', 'Which changes met the rule threshold?']

export function Analyst({ query, open, period, scope, status }: PageProps & { period: string; scope: Scope; status?: Status }) {
  const [overview, retry] = useResource<OverviewData>('/market/overview?' + query)
  const [question, setQuestion] = useState('')
  const [answer, setAnswer] = useState<Answer>()
  const [pending, setPending] = useState(false)
  const [error, setError] = useState('')
  async function ask(event: FormEvent) {
    event.preventDefault()
    if (!question.trim() || pending) return
    setPending(true)
    setError('')
    setAnswer(undefined)
    try {
      setAnswer(await request<Answer>('/agent/ask', { method: 'POST', headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ question: question.trim(), period, scope }) }))
    } catch (failure) {
      setError(failure instanceof Error ? failure.message : 'The analyst request failed.')
    } finally {
      setPending(false)
    }
  }
  return <>
    <PageHeading title="Market analyst">Review an evidence-linked brief for the selected reporting period.</PageHeading>
    {status?.agent_enabled ? <section className="panel analyst">
      <h2>Ask about this period</h2>
      <div className="sample-questions">{questions.map(item => <button key={item} className="button" onClick={() => setQuestion(item)}>{item}</button>)}</div>
      <form onSubmit={ask}><label htmlFor="question">Question</label><textarea id="question" required maxLength={500} rows={3} value={question} onChange={event => setQuestion(event.target.value)} />
        <button className="button primary" disabled={pending || !question.trim()}>Ask analyst <ArrowRight size={16} /></button>
      </form>
      {pending && <State type="loading">Preparing your answer…</State>}
      {error && <State type="error">{error}</State>}
      {answer && <div className="analyst-answer" aria-live="polite"><h3>{answer.mode === 'ai' ? 'AI analyst response' : 'Deterministic brief'}</h3>
        <p>{answer.answer}</p>
        {!!answer.tools_used?.length && <p className="tools-used">Data tools used: {answer.tools_used.map((name, index) => <code key={index}>{name}</code>)}</p>}
        <Evidence ids={answer.source_ids} open={open} /><Warnings warnings={answer.warnings} /></div>}
    </section> : <section className="panel analyst">
      <span className="mode"><ChartNoAxesColumn size={15} /> Deterministic brief</span>
      <h2>Period summary</h2>
      <p>Conversational analysis is disabled. This brief uses the dashboard’s calculated metrics.</p>
      {overview.status === 'loading' && <State type="loading">Loading the period summary…</State>}
      {overview.status === 'error' && <State type="error" retry={retry}>{overview.message}</State>}
      {overview.status === 'ready' && (overview.data.period ? <div className="analyst-answer">
        <h3>{periodLabel(overview.data.period)}</h3><p>{overview.data.brief}</p>
        <Evidence ids={[...(overview.data.premium.source_ids ?? []), ...(overview.data.growth.source_ids ?? [])]} open={open} />
        <Warnings warnings={overview.data.warnings} /></div> : <State type="empty">Import an official report to generate a period summary.</State>)}
    </section>}
  </>
}

// Pick the point for the selected filter period, falling back to the latest report.
function selectedPoint<T extends { period: Period }>(points: T[], period: string): T | undefined {
  return points.find(point => point.period.id === period) ?? points.at(-1)
}

export function Structure({ scope, period, open }: { scope: Scope; period: string; open: OpenSource }) {
  const [response, retry] = useResource<StructureData>('/market/structure?scope=' + scope)
  const points = response.status === 'ready' ? response.data.points ?? [] : []
  const point = selectedPoint(points, period)
  return <>
    <PageHeading title="Market structure">How concentrated premium is among insurers, and how much of it comes from renewals.</PageHeading>
    {response.status === 'loading' && <State type="loading">Loading market structure…</State>}
    {response.status === 'error' && <State type="error" retry={retry}>{response.message}</State>}
    {response.status === 'ready' && (!point ? <State type="empty">Import an official report to view market structure.</State> : <>
      <div className="kpis">
        <article className="panel kpi"><h2>Concentration (HHI)</h2><Value metric={point.hhi} format="index" open={open} />
          <p>{periodLabel(point.period)} · scale 0 to 10,000</p></article>
        <article className="panel kpi"><h2>Top three insurers’ share</h2><Value metric={point.top_three_share} format="pct" open={open} />
          <p>{point.leaders.length ? point.leaders.join(', ') : point.top_three_share.reason}</p></article>
        <article className="panel kpi"><h2>Renewal share of premium</h2><Value metric={point.renewal_share} format="pct" open={open} />
          <p>Renewal premium ÷ total premium</p></article>
      </div>
      <Warnings warnings={response.data.warnings} />
      <div className="structure-grid">
        <Bars title="Concentration (HHI)" subtitle="Sum of squared gross premium shares" format="index" open={open} empty="HHI needs a share for every insurer."
          bars={points.map(item => ({ period: item.period, metric: item.hhi }))} />
        <Bars title="Top three share" subtitle="Gross premium held by the three largest insurers" format="pct" open={open} empty="Top-three share is unavailable."
          bars={points.map(item => ({ period: item.period, metric: item.top_three_share }))} />
        <Bars title="Renewal share" subtitle="Gross premium from renewing policies" format="pct" open={open} empty="Renewal share is unavailable."
          bars={points.map(item => ({ period: item.period, metric: item.renewal_share }))} />
      </div>
      <section className="panel brief method-note">
        <div className="panel-heading"><h2>How to read these measures</h2></div>
        <p><strong>HHI</strong> adds up the square of every insurer’s market share. One insurer with the whole market scores 10,000; fourteen equal insurers would score about 714. Higher means premium is concentrated in fewer companies. For reference, the 2023 US merger guidelines treat markets above 1,800 as highly concentrated.</p>
        <p><strong>Renewal share</strong> shows how much premium comes from existing policies rather than first-year premium. These measures describe the reported data; they do not explain why the market changed.</p>
      </section>
    </>)}
  </>
}

export function InsurerProfile({ id, scope, period, open }: { id: string; scope: Scope; period: string; open: OpenSource }) {
  const [response, retry] = useResource<Profile>('/insurers/' + encodeURIComponent(id) + '?scope=' + scope)
  const profile = response.status === 'ready' ? response.data : undefined
  const point = profile ? selectedPoint(profile.points ?? [], period) : undefined
  return <>
    <a className="back-link" href="#insurers"><ArrowLeft size={15} /> All insurers</a>
    <PageHeading title={profile?.name ?? 'Insurer profile'}>Premium, market share and premium mix across every imported report.</PageHeading>
    {response.status === 'loading' && <State type="loading">Loading insurer profile…</State>}
    {response.status === 'error' && <State type="error" retry={retry}>{response.message}</State>}
    {profile && (!point ? <State type="empty">No reports include this insurer.</State> : <>
      <div className="kpis">
        <article className="panel kpi"><h2>Rank by premium</h2><strong>{point.rank ? `#${point.rank} of ${profile.insurer_count}` : 'Unavailable'}</strong>
          <p>{periodLabel(point.period)}</p></article>
        <article className="panel kpi"><h2>Market share</h2><Value metric={point.market_share} format="pct" open={open} />
          <p>Change from previous month: {metricValue(point.share_change, 'pp')}</p></article>
        <article className="panel kpi"><h2>Monthly gross premium</h2><Value metric={point.premium} format="npr" open={open} />
          <p>Growth from previous month: {metricValue(point.growth, 'pct')}</p></article>
      </div>
      <Warnings warnings={profile.warnings} />
      <div className="structure-grid two">
        <Bars title="Monthly premium" subtitle="Reported monthly gross premium · NPR" format="npr" open={open} empty="Premium is unavailable."
          bars={profile.points.map(item => ({ period: item.period, metric: item.premium }))} />
        <Bars title="Market share" subtitle="Share of the conventional life subtotal" format="pct" open={open} empty="Market share is unavailable."
          bars={profile.points.map(item => ({ period: item.period, metric: item.market_share }))} />
      </div>
      <section className="panel">
        <div className="panel-heading"><h2>Report history</h2><p>Each value links to the workbook it came from.</p></div>
        <div className="table-scroll"><table>
          <thead><tr>{['Period', 'Rank', 'Gross premium', 'Share', 'Share change', 'Growth', 'First-year premium', 'Renewal premium', 'Renewal share', 'Policies issued'].map(label => <th key={label} scope="col">{label}</th>)}</tr></thead>
          <tbody>{[...profile.points].reverse().map(row => <tr key={row.period.id}><th scope="row">{periodLabel(row.period)}</th>
            <td>{row.rank ?? '—'}</td>
            <td><Value metric={row.premium} format="npr" open={open} /></td><td><Value metric={row.market_share} format="pct" open={open} /></td>
            <td><Value metric={row.share_change} format="pp" open={open} directional /></td><td><Value metric={row.growth} format="pct" open={open} directional /></td>
            <td><Value metric={row.first_year_premium} format="npr" open={open} /></td><td><Value metric={row.renewal_premium} format="npr" open={open} /></td>
            <td><Value metric={row.renewal_share} format="pct" open={open} /></td>
            <td>{row.policies_issued.status === 'available' && row.policies_issued.value !== null ? BigInt(row.policies_issued.value).toLocaleString('en-IN') : 'Unavailable'}</td>
          </tr>)}</tbody>
        </table></div>
      </section>
    </>)}
  </>
}

function ReportList({ sources, open }: { sources: Source[]; open: OpenSource }) {
  return <div className="reports">{sources.map(source => <article className="panel report" key={source.id}>
    <div className="report-icon"><FileText size={21} /></div>
    <div className="report-main"><h2>{source.report_title}</h2><p>{source.filename}</p>
      <p>Retrieved {source.retrieved_at.slice(0, 10)} UTC · Version {source.version}</p>
      <Warnings warnings={source.warnings} />
    </div>
    <div className="report-actions"><button className="button" onClick={() => open(source.id)}>Inspect evidence <ArrowRight size={15} /></button><SourceLink source={source} /></div>
  </article>)}</div>
}

export function Sources({ status, open }: { status: Status; open: OpenSource }) {
  return <>
    <PageHeading title="Sources">Inspect Nepal Insurance Authority reports and trace normalized facts to workbook cells.</PageHeading>
    <div className="kpis">
      <article className="panel kpi"><h2>Imported reports</h2><strong>{status.sources?.length ?? 0}</strong></article>
      <article className="panel kpi"><h2>Reporting periods</h2><strong>{status.periods_count}</strong></article>
      <article className="panel kpi"><h2>Extracted facts</h2><strong>{status.facts_count.toLocaleString('en-IN')}</strong></article>
    </div>
    <Warnings warnings={status.warnings} />
    {status.sources?.length ? <ReportList sources={status.sources} open={open} /> :
      <State type="empty">No official reports have been imported for this scope.</State>}
  </>
}
