import { useRef } from 'react'
import { ArrowRight, ArrowUpRight, Check } from 'lucide-react'
import { useResource } from './api'
import type { Insurer, Overview, Status, Structure, TrendPoint } from './api'
import { metricSort, metricValue, periodLabel, periodName, periodShort, shortNpr } from './format'
import { State } from './components'
import { gsap, revealOnScroll, useMotion } from './motion'

export function Brand() {
  return <a className="brand" href="#home" aria-label="BimaLens home"><span className="lens-mark" aria-hidden="true" /><span>Bima<span className="brand-light">Lens</span><span className="brand-period">.</span></span></a>
}

const num = (value: unknown) => value === null || value === undefined ? NaN : Number(value)

/** Premium history drawn from the imported reports; the latest month is highlighted. */
function Sparkline({ points }: { points: TrendPoint[] }) {
  const values = points.map(point => num(point.premium.value))
  if (values.length < 2 || values.some(Number.isNaN)) return null
  const width = 320, height = 84, pad = 6
  const min = Math.min(...values), max = Math.max(...values)
  const x = (i: number) => pad + i * (width - pad * 2) / (values.length - 1)
  const y = (v: number) => height - pad - (v - min) / (max - min || 1) * (height - pad * 2)
  const line = values.map((v, i) => (i ? 'L' : 'M') + x(i).toFixed(1) + ' ' + y(v).toFixed(1)).join(' ')
  const last = values.length - 1
  return <figure className="spark">
    <svg viewBox={`0 0 ${width} ${height}`} role="img" aria-label={`Monthly gross premium, ${periodName(points[0].period)} to ${periodName(points[last].period)}`}>
      <path d={`${line} L${x(last)} ${height} L${x(0)} ${height} Z`} className="spark-area" />
      <path d={line} className="spark-line" />
      <circle cx={x(last)} cy={y(values[last])} r="4" className="spark-dot" />
    </svg>
    <figcaption><span>{periodShort(points[0].period)} {points[0].period.fiscal_year_bs.slice(0, 4)}</span><span>Premium trend from NIA reports</span><span>{periodShort(points[last].period)} {points[last].period.fiscal_year_bs.slice(0, 4)}</span></figcaption>
  </figure>
}

function hhiBand(value: number) {
  if (value < 1000) return 'Unconcentrated'
  if (value <= 1800) return 'Moderately concentrated'
  return 'Highly concentrated'
}

export function Landing() {
  const [market, retry] = useResource<Overview>('/market/overview?scope=life')
  const [status] = useResource<Status>('/data/status?scope=life')
  const [trends] = useResource<{ points: TrendPoint[] }>('/market/trends?metric=gross_premium&scope=life')
  const [insurers] = useResource<{ insurers: Insurer[] }>('/insurers?scope=life')
  const [structure] = useResource<Structure>('/market/structure?scope=life')

  const data = market.status === 'ready' ? market.data : undefined
  const premium = data?.premium
  const hasPremium = premium?.status === 'available' && premium.value !== null
  const points = trends.status === 'ready' ? trends.data.points ?? [] : []
  const leaders = insurers.status === 'ready' ? [...(insurers.data.insurers ?? [])]
    .filter(row => row.market_share.status === 'available' && row.market_share.value !== null)
    .sort((a, b) => metricSort(a.market_share, b.market_share, false)).slice(0, 5) : []
  const latestStructure = structure.status === 'ready' ? structure.data.points.at(-1) : undefined
  const hhi = latestStructure ? num(latestStructure.hhi.value) : NaN
  const maxPremium = Math.max(...points.map(point => num(point.premium.value)).filter(v => !Number.isNaN(v)), 1)
  const maxShare = Math.max(...leaders.map(row => num(row.market_share.value)), 1)
  const range = points.length ? `${periodName(points[0].period)} ${points[0].period.fiscal_year_bs.slice(0, 4)} – ${periodName(points.at(-1)!.period)} ${points.at(-1)!.period.fiscal_year_bs.slice(0, 4)}` : '…'

  const root = useRef<HTMLDivElement>(null)
  useMotion(root, scope => {
    gsap.timeline({ defaults: { ease: 'power3.out' } })
      .from('.hero-line > span', { yPercent: 110, duration: 0.9, stagger: 0.1 })
      .from('.hero-copy > *', { y: 14, opacity: 0, duration: 0.5, stagger: 0.06 }, '-=0.5')
      .from('.snapshot', { y: 18, opacity: 0, duration: 0.6 }, '<0.1')
    revealOnScroll('.trust-strip, .section-head, .glance-card, .feature-row, .pipeline li, .ask-layout > *, .closing-section > *', scope)
  }, [])

  return <div className="landing" id="home" ref={root}>
    <a href="#intro" className="skip-link">Skip to content</a>
    <header className="site-header"><div className="wrap header-row"><Brand />
      <nav aria-label="Main navigation">
        <a href="#overview">Market overview</a><a href="#insurers">Insurers</a><a href="#method">Methodology</a>
        <a className="btn btn-primary btn-small" href="#overview">Research desk <ArrowUpRight size={15} /></a>
      </nav></div></header>

    <main>
      <section className="hero wrap" id="intro">
        <div className="hero-copy">
          <p className="kicker">Independent research · Nepal life insurance</p>
          <h1><span className="hero-line"><span>Insurance,</span></span><span className="hero-line"><span className="muted-line">in focus<span className="accent-dot">.</span></span></span></h1>
          <p className="hero-lead">Explore premiums, compare insurers and see what changed each month, using official Nepal Insurance Authority reports. Every figure links to the workbook cell it came from.</p>
          <div className="hero-actions"><a className="btn btn-primary" href="#overview">Explore the market <ArrowRight size={17} /></a><a className="text-link" href="#method">Our methodology <ArrowUpRight size={16} /></a></div>
        </div>

        <article className="snapshot" aria-label="Latest market snapshot">
          <div className="snapshot-top"><span className="label">Market snapshot</span><span className="label quiet">Life insurance</span></div>
          {market.status === 'loading' && <State type="loading">Loading the latest report…</State>}
          {market.status === 'error' && <State type="error" retry={retry}>The market snapshot is temporarily unavailable.</State>}
          {data && (!data.period ? <p className="preview-empty">The research desk is ready for official reports.</p> : <>
            <p className="snapshot-period">{periodLabel(data.period)}</p>
            <div className="snapshot-value"><span>NPR</span><strong title={metricValue(premium, 'npr')}>{hasPremium ? shortNpr(Number(premium.value)) : 'Unavailable'}</strong></div>
            <div className="snapshot-caption"><span>Monthly gross premium</span><span className={num(data.growth.value) < 0 ? 'down' : 'up'}>{metricValue(data.growth, 'pct')} MoM</span></div>
            <Sparkline points={points} />
            <dl className="snapshot-facts">
              <div><dt>Coverage</dt><dd>{data.insurers_count}</dd><span>Conventional life insurers</span></div>
              <div><dt>Data source</dt><dd>NIA</dd><span>Official monthly reports</span></div>
            </dl>
            <a className="snapshot-link" href="#overview">View market breakdown <ArrowRight size={16} /></a>
          </>)}
        </article>
      </section>

      <section className="trust-strip" aria-label="Data coverage">
        <div className="wrap trust-row">
          <div><span>Source</span><strong>Nepal Insurance Authority</strong></div>
          <div><span>Reporting periods</span><strong>{range}</strong></div>
          <div><span>Reports</span><strong>{status.status === 'ready' ? status.data.sources.length : '…'}</strong></div>
          <div><span>Facts with cell provenance</span><strong>{status.status === 'ready' ? status.data.facts_count.toLocaleString('en-IN') : '…'}</strong></div>
          <div><span>Integrity</span><strong className="verified"><Check size={15} /> SHA-256 verified</strong></div>
        </div>
      </section>

      <section className="section wrap" id="glance" aria-labelledby="glance-title">
        <div className="section-head"><p className="kicker">Market at a glance</p><h2 id="glance-title">What the latest reports show.</h2><p>Calculated live from the imported reports, the same figures the research desk uses.</p></div>
        <div className="glance-grid">
          <a className="glance-card wide" href="#overview">
            <div className="card-head"><h3>Monthly gross premium</h3><ArrowUpRight size={18} /></div>
            <div className="bars" role="img" aria-label="Monthly gross premium by reporting period">
              {points.map((point, i) => { const v = num(point.premium.value); return <div className={'bar' + (i === points.length - 1 ? ' latest' : '')} key={point.period.id}>
                <span className="bar-value">{Number.isNaN(v) ? '–' : shortNpr(v)}</span>
                <span className="bar-track"><span className="bar-fill" style={{ height: (Number.isNaN(v) ? 0 : Math.max(4, v / maxPremium * 100)) + '%' }} /></span>
                <span className="bar-label">{periodShort(point.period)}</span></div> })}
            </div>
            <p className="card-note">NPR, monthly reported premium. Latest month in blue.</p>
          </a>
          <a className="glance-card" href="#insurers">
            <div className="card-head"><h3>Market share leaders</h3><ArrowUpRight size={18} /></div>
            <ol className="share-list">
              {leaders.map(row => <li key={row.id}><span className="share-name">{row.name.replace(/ Limited$| Ltd\.?$/, '')}</span><span className="share-value">{metricValue(row.market_share, 'pct')}</span>
                <span className="share-track"><span style={{ width: num(row.market_share.value) / maxShare * 100 + '%' }} /></span></li>)}
            </ol>
            <p className="card-note">Share of conventional life premium, latest month.</p>
          </a>
          <a className="glance-card" href="#structure">
            <div className="card-head"><h3>Market structure</h3><ArrowUpRight size={18} /></div>
            <div className="structure-figure"><strong>{Number.isNaN(hhi) ? '–' : Math.round(hhi).toLocaleString('en-IN')}</strong><span>HHI · {Number.isNaN(hhi) ? '' : hhiBand(hhi)}</span></div>
            <dl className="structure-list">
              <div><dt>Top-three share</dt><dd>{metricValue(latestStructure?.top_three_share, 'pct')}</dd></div>
              <div><dt>Renewal share of premium</dt><dd>{metricValue(latestStructure?.renewal_share, 'pct')}</dd></div>
            </dl>
            <p className="card-note">HHI is the sum of squared market shares (0–10,000).</p>
          </a>
        </div>
      </section>

      <section className="section section-alt" id="explore" aria-labelledby="platform-title">
        <div className="wrap">
          <div className="section-head"><p className="kicker">Explore the platform</p><h2 id="platform-title">A research desk, not a dashboard of guesses.</h2></div>
          <div className="feature-list">
            <a href="#overview" className="feature-row"><span className="feature-number">01</span><h3>Market trends</h3><p>Premium, growth and policies issued across every imported reporting period.</p><ArrowUpRight size={22} /></a>
            <a href="#insurers" className="feature-row"><span className="feature-number">02</span><h3>Insurer comparison</h3><p>Rank all 14 insurers by premium, share, growth and share change, then open any profile.</p><ArrowUpRight size={22} /></a>
            <a href="#changes" className="feature-row"><span className="feature-number">03</span><h3>Market changes</h3><p>The largest share gains and losses, with moves of 25% or more flagged for review.</p><ArrowUpRight size={22} /></a>
            <a href="#sources" className="feature-row"><span className="feature-number">04</span><h3>Source transparency</h3><p>Trace any figure to its report, worksheet and cell, with the file’s SHA-256 fingerprint.</p><ArrowUpRight size={22} /></a>
          </div>
        </div>
      </section>

      <section className="section section-dark" id="method" aria-labelledby="method-title">
        <div className="wrap">
          <div className="section-head"><p className="kicker">From reports to intelligence</p><h2 id="method-title">Every number can be checked.</h2><p>Official workbooks go through four steps before a figure reaches the screen. If a check fails, the import stops.</p></div>
          <ol className="pipeline">
            <li><span>01</span><h3>Collect</h3><p>Download the official NIA workbooks and match each file against a pinned SHA-256 hash.</p></li>
            <li><span>02</span><h3>Normalize</h3><p>Read the Nepali layout, convert lakh to whole rupees and record the sheet and cell of each value.</p></li>
            <li><span>03</span><h3>Reconcile</h3><p>Insurer rows must add up to the official subtotal before anything is imported.</p></li>
            <li><span>04</span><h3>Analyse</h3><p>Shares, growth and HHI are calculated with exact maths. Missing values stay unavailable, never zero.</p></li>
          </ol>
        </div>
      </section>

      <section className="section wrap" id="ask" aria-labelledby="ask-title">
        <div className="ask-layout">
          <div className="section-head"><p className="kicker">Ask BimaLens</p><h2 id="ask-title">Questions in plain English. Answers from the reports.</h2>
            <p>The analyst uses seven read-only data tools and replies with numbered facts and their sources. It can only choose from figures the system has calculated, so it cannot invent a number.</p>
            <a className="btn btn-secondary" href="#analyst">Open the analyst <ArrowRight size={17} /></a></div>
          <div className="ask-demo" aria-label="How an answer is built">
            <p className="ask-question">Which insurer gained the most market share?</p>
            <ol className="ask-steps">
              <li><span>1</span>The model picks the relevant data tools, such as market changes.</li>
              <li><span>2</span>The tools return numbered facts calculated by the backend.</li>
              <li><span>3</span>The model returns only fact IDs; the server checks each one.</li>
              <li><span>4</span>The answer is written from verified facts, each with its source report.</li>
            </ol>
          </div>
        </div>
      </section>

      <section className="closing-section wrap">
        <h2>Start with the data.</h2>
        <p>Open the research desk to explore the latest NIA reports, or browse the source library.</p>
        <div className="hero-actions"><a className="btn btn-primary" href="#overview">Open the research desk <ArrowRight size={17} /></a><a className="text-link" href="#sources">Source library <ArrowUpRight size={16} /></a></div>
      </section>
    </main>

    <footer className="site-footer"><div className="wrap">
      <div className="footer-top"><Brand /><nav aria-label="Footer"><a href="#overview">Research desk</a><a href="#insurers">Insurers</a><a href="#analyst">Analyst</a><a href="#sources">Sources</a></nav></div>
      <div className="footer-bottom"><span>An independent research tool, not an official NIA service.</span><span>Covers conventional life insurers. Includes their micro policies; excludes the foreign-employment pool.</span></div>
    </div></footer>
  </div>
}
