import { useRef } from 'react'
import { ArrowDown, ArrowRight, ArrowUpRight } from 'lucide-react'
import { useResource } from './api'
import type { Overview, Status } from './api'
import { metricValue, periodLabel, shortNpr } from './format'
import { State } from './components'
import { gsap, revealOnScroll, useMotion } from './motion'

export function Brand() {
  return <a className="brand" href="#home" aria-label="BimaLens home"><span className="lens-mark" aria-hidden="true" /><span>Bima<span className="brand-light">Lens</span><span className="brand-period">.</span></span></a>
}

export function Landing() {
  const [market, retry] = useResource<Overview>('/market/overview?scope=life')
  const [status] = useResource<Status>('/data/status?scope=life')
  const data = market.status === 'ready' ? market.data : undefined
  const premium = data?.premium
  const hasPremium = premium?.status === 'available' && premium.value !== null
  const root = useRef<HTMLDivElement>(null)
  useMotion(root, scope => {
    // Headline lines rise out of their masks, then the supporting copy and the market card follow.
    gsap.timeline({ defaults: { ease: 'power3.out' } })
      .from('.hero-line > span', { yPercent: 115, duration: 1, stagger: 0.12 })
      .from('.hero-kicker > span, .hero-copy > *', { y: 18, opacity: 0, duration: 0.6, stagger: 0.07 }, '-=0.55')
      .from('.market-preview', { y: 26, scale: 0.97, opacity: 0, duration: 0.75 }, '<0.1')
      .from('.site-header, .hero-foot', { opacity: 0, duration: 0.6 }, '<')
    revealOnScroll('.section-label, .section-intro, .feature-row, .approach-layout, .method-steps li, .coverage-section > div, .closing-section > *, .site-footer > div', scope)
  }, [])
  return <div className="landing" id="home" ref={root}>
    <a href="#intro" className="skip-link">Skip to content</a>
    <div className="landing-paper">
      <header className="site-header"><Brand /><nav aria-label="Main navigation"><a href="#explore">The platform</a><a href="#method">Our approach</a><a className="nav-cta" href="#overview">Open research desk <ArrowUpRight size={16} /></a></nav></header>
      <main>
        <section className="hero" id="intro">
          <div className="hero-kicker"><span>Insurance intelligence, rooted in Nepal.</span><span>Independent research platform</span></div>
          <h1><span className="hero-line"><span className="hero-accent">INSURANCE,</span></span><span className="hero-line"><span>IN FOCUS<span className="accent-dot">.</span></span></span></h1>
          <div className="hero-bottom">
            <div className="hero-copy"><p>Nepal’s insurance market.<br />A clearer picture.</p><p>BimaLens turns official insurance reports into a place to explore premiums, compare insurers, and understand what changed. Every figure has a source you can inspect.</p><a className="round-link" href="#overview"><span>Explore the data</span><span className="arrow-circle"><ArrowUpRight size={23} /></span></a></div>
            <article className="market-preview" aria-label="Latest imported life insurance snapshot">
              <div className="preview-top"><span className="eyebrow">A look at the market</span><span className="preview-index">01 / LIFE</span></div>
              {market.status === 'loading' && <State type="loading">Loading the latest report…</State>}
              {market.status === 'error' && <State type="error" retry={retry}>The market snapshot is temporarily unavailable.</State>}
              {data && (!data.period ? <p className="preview-empty">The research desk is ready for official reports.</p> : <>
                <p className="preview-period">{periodLabel(data.period)}</p>
                <div className="preview-value"><span>NPR</span><strong title={metricValue(premium, 'npr')}>{hasPremium ? shortNpr(Number(premium.value)) : 'Unavailable'}</strong></div>
                <div className="preview-caption"><span>Monthly gross premium</span><span>{metricValue(data.growth, 'pct')} <span className="muted">MoM</span></span></div>
                <div className="preview-footer"><span>{data.insurers_count} conventional life insurers<br />Latest imported NIA report</span><a href="#sources" aria-label="View snapshot sources"><ArrowUpRight size={22} /></a></div>
              </>)}
            </article>
          </div>
          <div className="hero-foot"><span>For analysts, researchers & curious minds.</span><a href="#explore">Get a closer look <ArrowDown size={15} /></a></div>
        </section>
        <section className="platform-section" id="explore" aria-labelledby="platform-title">
          <div className="section-label"><span>01 / THE PLATFORM</span><span>From reports to perspective</span></div>
          <div className="section-intro"><h2 id="platform-title">A whole market.<br /><span>A clearer view.</span></h2><p>Official spreadsheets hold the story. BimaLens helps you read it, whether you’re following an insurer, researching the sector, or making sense of a monthly shift.</p></div>
          <div className="feature-list">
            <a href="#overview" className="feature-row"><span className="feature-number">01</span><h3>See the bigger picture.</h3><p>Follow premiums and policy counts across reporting periods, with the context behind each number.</p><ArrowUpRight size={28} /></a>
            <a href="#insurers" className="feature-row"><span className="feature-number">02</span><h3>Know who’s moving.</h3><p>Compare insurers by premium, market share, and monthly growth. Find the shifts worth a closer look.</p><ArrowUpRight size={28} /></a>
            <a href="#sources" className="feature-row"><span className="feature-number">03</span><h3>Go straight to the source.</h3><p>Trace a figure back to its report and workbook cell. See what’s reported, calculated, or unavailable.</p><ArrowUpRight size={28} /></a>
          </div>
        </section>
        <section className="approach-section" id="method" aria-labelledby="method-title">
          <div className="section-label"><span>02 / OUR APPROACH</span><span>Clarity starts with evidence</span></div>
          <div className="approach-layout"><h2 id="method-title">Less searching.<br />More understanding.</h2><div><p className="approach-lead">Numbers mean more when you know where they come from.</p><p>We bring Nepal Insurance Authority reports together, align their units and reporting periods, and keep the original evidence alongside the analysis.</p><a className="text-link" href="#sources">Explore the source library <ArrowUpRight size={18} /></a></div></div>
          <ol className="method-steps"><li><span>01 — COLLECT</span><h3>Official reports.</h3><p>Public NIA workbooks, with the original file and retrieval details preserved.</p></li><li><span>02 — MAKE COMPARABLE</span><h3>Consistent measures.</h3><p>Premiums in NPR. Monthly flows kept separate from fiscal totals and policy stocks.</p></li><li><span>03 — KEEP IT OPEN</span><h3>Evidence within reach.</h3><p>Source links beside the figures. Missing data and report discrepancies shown clearly.</p></li></ol>
        </section>
        <section className="coverage-section"><div><span className="eyebrow">What’s inside today</span><h2>A focused start.<br />Room to go deeper.</h2></div><div className="coverage-detail"><p>The current dataset covers conventional life insurers in Nepal. Dedicated micro-life company reports are not yet available in the research desk.</p>{status.status === 'ready' && <dl><div><dt>Reporting periods</dt><dd>{status.data.periods_count}</dd></div><div><dt>Source reports</dt><dd>{status.data.sources.length}</dd></div><div><dt>Extracted facts</dt><dd>{status.data.facts_count.toLocaleString('en-IN')}</dd></div></dl>}<p className="coverage-note">Includes micro policies written by conventional life insurers; excludes the foreign-employment pool. BimaLens is an independent tool, not an official NIA service.</p></div></section>
        <section className="closing-section"><span className="eyebrow">Your next question starts here.</span><a href="#overview"><h2>Take a closer look.</h2><span className="arrow-circle"><ArrowRight size={35} /></span></a></section>
      </main>
      <footer className="site-footer"><div className="footer-top"><Brand /><p>Insurance research. With the evidence in view.</p><a href="#sources">Source library <ArrowUpRight size={16} /></a></div><div className="footer-bottom"><span>Made for Nepal’s insurance market.</span><span>Public reports. Clearer perspective.</span></div></footer>
    </div>
  </div>
}
