import { useEffect, useRef, useState } from 'react'
import { Activity, ArrowUpRight, BarChart3, CalendarDays, ChevronDown, Files, LayoutGrid, PieChart, ScanLine } from 'lucide-react'
import { useResource } from './api'
import type { Period, Scope, Status } from './api'
import { SourceDialog, State } from './components'
import { periodLabel, scopeName } from './format'
import { Changes, InsurerProfile, Insurers, Overview, Sources, Structure } from './pages'
import { Analyst } from './analyst'
import { Brand, Landing } from './Landing'
import { gsap, useMotion } from './motion'

const navigation = [
  { id: 'overview', label: 'Overview', icon: LayoutGrid },
  { id: 'insurers', label: 'Insurers', icon: BarChart3 },
  { id: 'changes', label: 'Market changes', icon: Activity },
  { id: 'structure', label: 'Market structure', icon: PieChart },
  { id: 'analyst', label: 'Analyst', icon: ScanLine },
  { id: 'sources', label: 'Sources', icon: Files },
] as const
type Page = typeof navigation[number]['id']
type Route = Page | 'home' | `insurer/${string}`

function currentPage(): Route {
  const route = window.location.hash.slice(1)
  if (/^insurer\/[a-z0-9-]+$/.test(route)) return route as Route
  return navigation.some(item => item.id === route) ? route as Page : 'home'
}

function saved(key: string) {
  try { return localStorage.getItem('bimalens:' + key) ?? '' }
  catch { return '' }
}

function save(key: string, value: string) {
  try { localStorage.setItem('bimalens:' + key, value) }
  catch { /* Filters still work when browser storage is unavailable. */ }
}

export default function App() {
  const [page, setPage] = useState(currentPage)
  useEffect(() => {
    const onRoute = () => {
      if (window.location.hash === '#content') return
      const next = currentPage()
      // Jump to the top instantly when the page changes; in-page anchors on the landing page scroll smoothly.
      setPage(previous => { if (previous !== next || next !== 'home') window.scrollTo({ top: 0, behavior: 'instant' }); return next })
    }
    window.addEventListener('hashchange', onRoute)
    return () => window.removeEventListener('hashchange', onRoute)
  }, [])
  useEffect(() => {
    document.title = page === 'home' ? 'BimaLens — Nepal’s insurance market, in focus' : `${navigation.find(item => item.id === page)?.label ?? 'Insurer profile'} | BimaLens`
  }, [page])
  const [scope, setScope] = useState<Scope>(saved('scope') === 'micro_life' ? 'micro_life' : 'life')
  const [selected, setSelected] = useState(() => saved('period:' + scope))
  const [source, setSource] = useState<string>()
  const [periodsResult, retryPeriods] = useResource<{ periods: Period[] }>('/periods?scope=' + scope)
  const [statusResult, retryStatus] = useResource<Status>('/data/status?scope=' + scope)
  const periods = periodsResult.status === 'ready' ? periodsResult.data.periods ?? [] : []
  const period = (periods.find(item => item.id === selected) ?? periods.at(-1))?.id ?? ''
  const latest = statusResult.status === 'ready' ? statusResult.data.latest_period : null
  const status = statusResult.status === 'ready' ? statusResult.data : undefined
  const query = new URLSearchParams({ scope, ...(period ? { period } : {}) }).toString()
  const props = { query, open: setSource }
  const content = useRef<HTMLElement>(null)
  // Each workspace page fades and lifts in when you switch to it.
  useMotion(content, root => { gsap.from(root, { opacity: 0, y: 14, duration: 0.45, ease: 'power2.out', clearProps: 'opacity,transform' }) }, [page])
  const insurer = page.startsWith('insurer/') ? page.slice('insurer/'.length) : ''
  const active = insurer ? 'insurers' : page

  if (page === 'home') return <Landing />

  return <div className="shell">
    <a href="#content" className="skip-link" onClick={event => {
      event.preventDefault()
      document.getElementById('content')?.focus()
    }}>Skip to content</a>
    <aside className="sidebar">
      <Brand />
      <span className="workspace-label">The research desk</span>
      <nav aria-label="Workspace">
        {navigation.map(({ id, label, icon: Icon }) =>
          <a href={'#' + id} key={id} className={active === id ? 'nav-link active' : 'nav-link'} aria-current={page === id ? 'page' : undefined}>
            <Icon size={18} /> <span>{label}</span>
          </a>)}
      </nav>
      <div className="sidebar-footer"><span>Built on official NIA reports.<br />Made for a clearer view.</span><a href="#home">About BimaLens <ArrowUpRight size={14} /></a></div>
    </aside>
    <div className="workspace">
      <header className="toolbar">
        <div className="data-indicator">
          <span className={'status-dot' + (latest ? ' live' : '')} />
          <span>{latest ? 'Latest report · ' + periodLabel(latest) : statusResult.status === 'error' ? 'Data service unavailable' : statusResult.status === 'loading' ? 'Checking source coverage' : 'Awaiting official reports'}</span>
        </div>
        <div className="filters">
          <label className="filter"><CalendarDays size={16} /><span className="sr-only">Fiscal period</span>
            <select value={period} disabled={!periods.length} onChange={event => { setSelected(event.target.value); save('period:' + scope, event.target.value) }}>
              {!periods.length && <option value="">{periodsResult.status === 'loading' ? 'Loading periods…' : 'No reporting periods'}</option>}
              {[...periods].reverse().map(item => <option key={item.id} value={item.id}>{periodLabel(item)}</option>)}
            </select><ChevronDown size={14} />
          </label>
          <label className="filter"><span className="sr-only">Insurance scope</span>
            <select value={scope} onChange={event => {
              const value = event.target.value as Scope
              setScope(value)
              setSelected(saved('period:' + value))
              save('scope', value)
            }}>
              {Object.entries(scopeName).map(([value, label]) => <option key={value} value={value}>{label}</option>)}
            </select><ChevronDown size={14} />
          </label>
        </div>
      </header>
      <main id="content" className="content" tabIndex={-1} ref={content}>
        {page !== 'sources' && periodsResult.status === 'error' && <State type="error" retry={retryPeriods}>{periodsResult.message}</State>}
        {page !== 'sources' && periodsResult.status === 'loading' && <State type="loading">Loading reporting periods…</State>}
        {periodsResult.status === 'ready' && <>
          {page === 'overview' && <Overview {...props} scope={scope} />}
          {page === 'insurers' && <Insurers {...props} />}
          {page === 'changes' && <Changes {...props} />}
          {page === 'structure' && <Structure scope={scope} period={period} open={setSource} />}
          {insurer && <InsurerProfile key={insurer + scope} id={insurer} scope={scope} period={period} open={setSource} />}
          {page === 'analyst' && <Analyst open={setSource} period={period} scope={scope} status={status} />}
        </>}
        {page === 'sources' && statusResult.status === 'ready' && <Sources status={statusResult.data} open={setSource} />}
        {page === 'sources' && statusResult.status === 'loading' && <State type="loading">Loading imported reports…</State>}
        {page === 'sources' && statusResult.status === 'error' && <State type="error" retry={retryStatus}>{statusResult.message}</State>}
      </main>
    </div>
    {source && <SourceDialog key={source} id={source} close={() => setSource(undefined)} />}
  </div>
}
