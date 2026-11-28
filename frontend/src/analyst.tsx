import { Fragment, useEffect, useLayoutEffect, useRef, useState } from 'react'
import type { FormEvent, KeyboardEvent, ReactNode } from 'react'
import { AlertCircle, ArrowUp, Building2, ChartNoAxesColumn, Check, Copy, Database, FileText, PieChart, Plus, RotateCcw, ShieldCheck, TrendingUp, Wrench } from 'lucide-react'
import { request, useResource } from './api'
import type { Answer, Overview as OverviewData, Scope, Source, Status } from './api'
import { Evidence, PageHeading, State, Warnings } from './components'
import type { OpenSource } from './components'
import { periodLabel, scopeName } from './format'

type Turn = { id: number; question: string; context: string; state: 'pending' | 'done' | 'error'; answer?: Answer; error?: string; busy?: boolean }

const suggestions = [
  { text: 'What changed in total premiums?', hint: 'Market size and monthly growth', icon: TrendingUp },
  { text: 'Which insurer gained the most market share?', hint: 'Share movement between months', icon: Building2 },
  { text: 'How concentrated is the market?', hint: 'HHI and top-three share', icon: PieChart },
  { text: 'Which changes met the rule threshold?', hint: 'Large monthly premium moves', icon: AlertCircle },
  { text: 'Who are the largest insurers by premium?', hint: 'Ranking for the period', icon: ChartNoAxesColumn },
  { text: 'How much premium comes from renewals?', hint: 'Renewal share of premium', icon: RotateCcw },
]

// Plain-language names for the read-only data tools the model may call.
const toolNames: Record<string, [string, string]> = {
  get_market_overview: ['Market overview', 'Total premium and monthly growth'],
  get_market_trends: ['Market trends', 'Monthly premium history'],
  compare_insurers: ['Insurer comparison', 'Premium, share and growth by insurer'],
  get_market_changes: ['Market changes', 'Share moves and threshold flags'],
  get_market_structure: ['Market structure', 'HHI, top-three and renewal share'],
  get_insurer_profile: ['Insurer profile', 'One insurer across periods'],
  get_source: ['Source lookup', 'Report provenance'],
}

const maxLength = 500

/** Emphasises reported figures (NPR amounts, percentages, index values) inside a claim. */
function Figures({ text }: { text: string }) {
  const parts = text.split(/(NPR [\d,]+|-?\d+(?:\.\d+)?%|-?\d+(?:\.\d+)? percentage points|\b\d{1,3}(?:,\d{2,3})+\b|(?<=was )\d+(?=\.))/g)
  return <>{parts.map((part, index) => index % 2 ? <strong key={index} className="figure">{part}</strong> : <Fragment key={index}>{part}</Fragment>)}</>
}

export function Analyst({ open, period, scope, status }: { open: OpenSource; period: string; scope: Scope; status?: Status }) {
  const query = new URLSearchParams({ scope, ...(period ? { period } : {}) }).toString()
  const [overview, retry] = useResource<OverviewData>('/market/overview?' + query)
  const context = (overview.status === 'ready' && overview.data.period ? periodLabel(overview.data.period) + ' · ' : '') + scopeName[scope]

  if (!status?.agent_enabled) return <>
    <PageHeading title="Market analyst">Review an evidence-linked brief for the selected reporting period.</PageHeading>
    <section className="panel analyst">
      <span className="mode"><ChartNoAxesColumn size={15} /> Deterministic brief</span>
      <h2>Period summary</h2>
      <p>Conversational analysis is disabled. This brief uses the dashboard’s calculated metrics.</p>
      {overview.status === 'loading' && <State type="loading">Loading the period summary…</State>}
      {overview.status === 'error' && <State type="error" retry={retry}>{overview.message}</State>}
      {overview.status === 'ready' && (overview.data.period ? <div className="analyst-answer">
        <h3>{periodLabel(overview.data.period)}</h3><p>{overview.data.brief}</p>
        <Evidence ids={[...(overview.data.premium.source_ids ?? []), ...(overview.data.growth.source_ids ?? [])]} open={open} />
        <Warnings warnings={overview.data.warnings} /></div> : <State type="empty">Import an official report to generate a period summary.</State>)}
    </section>
  </>
  return <Chat open={open} period={period} scope={scope} context={context} sources={status.sources ?? []} />
}

function Chat({ open, period, scope, context, sources }: { open: OpenSource; period: string; scope: Scope; context: string; sources: Source[] }) {
  const [turns, setTurns] = useState<Turn[]>([])
  const [active, setActive] = useState<number>()
  const [draft, setDraft] = useState('')
  const input = useRef<HTMLTextAreaElement>(null)
  const end = useRef<HTMLDivElement>(null)
  const nextId = useRef(1)
  const pending = turns.some(turn => turn.state === 'pending')

  // Grow the composer with its text, up to a limit.
  useLayoutEffect(() => {
    const box = input.current
    if (!box) return
    box.style.height = 'auto'
    box.style.height = Math.min(box.scrollHeight, 180) + 'px'
  }, [draft])

  useEffect(() => {
    const smooth = !window.matchMedia('(prefers-reduced-motion: reduce)').matches
    end.current?.scrollIntoView({ behavior: smooth ? 'smooth' : 'auto', block: 'end' })
  }, [turns.length, turns.at(-1)?.state])

  async function send(text: string, replace?: number) {
    const question = text.trim()
    if (!question || pending) return
    const id = replace ?? nextId.current++
    const turn: Turn = { id, question, context, state: 'pending' }
    setTurns(current => replace ? current.map(item => item.id === id ? turn : item) : [...current, turn])
    setActive(id)
    setDraft('')
    try {
      const answer = await request<Answer>('/agent/ask', { method: 'POST', headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ question, period, scope }) })
      setTurns(current => current.map(item => item.id === id ? { ...item, state: 'done', answer } : item))
    } catch (failure) {
      const message = failure instanceof Error ? failure.message : 'The analyst request failed.'
      setTurns(current => current.map(item => item.id === id ? { ...item, state: 'error', error: message, busy: /limit|busy/i.test(message) } : item))
    }
    input.current?.focus()
  }

  function submit(event: FormEvent) {
    event.preventDefault()
    send(draft)
  }

  function keys(event: KeyboardEvent<HTMLTextAreaElement>) {
    if (event.key === 'Enter' && !event.shiftKey && !event.nativeEvent.isComposing) {
      event.preventDefault()
      send(draft)
    }
  }

  const asked = new Set(turns.map(turn => turn.question))
  const followUps = suggestions.filter(item => !asked.has(item.text)).slice(0, 3)
  const selected = turns.find(turn => turn.id === active) ?? turns.at(-1)
  const title = (id: string) => sources.find(source => source.id === id)

  return <div className="chat">
    <header className="chat-head">
      <div>
        <h1>Market analyst</h1>
        <p>Ask about Nepal’s life-insurance market. Every figure is taken from official NIA reports; the AI only chooses which verified facts answer your question.</p>
      </div>
      <div className="chat-head-actions">
        <span className="context-pill" title="Questions are answered for this period and market. Change it in the filters above.">
          <Database size={14} /> {context}</span>
        {turns.length > 0 && <button className="button" onClick={() => { setTurns([]); setActive(undefined); input.current?.focus() }} disabled={pending}>
          <Plus size={15} /> New chat</button>}
      </div>
    </header>

    <div className="chat-body">
      <div className="chat-main">
      <section className="chat-thread" aria-label="Conversation">
        {turns.length === 0 && <div className="chat-empty">
          <span className="chat-empty-icon"><ShieldCheck size={22} /></span>
          <h2>Ask a question about this period</h2>
          <p>Answers are built only from verified claims, each linked to the report cell it came from. The analyst covers reported history. It does not forecast or give investment advice.</p>
          <div className="suggestion-grid">
            {suggestions.map(({ text, hint, icon: Icon }) => <button key={text} className="suggestion" onClick={() => send(text)}>
              <Icon size={17} /><span><strong>{text}</strong><small>{hint}</small></span>
            </button>)}
          </div>
        </div>}

        <ol className="turns" aria-live="polite">
          {turns.map(turn => <li key={turn.id} className={'turn' + (selected?.id === turn.id ? ' selected' : '')}>
            <div className="bubble-user"><p>{turn.question}</p><small>{turn.context}</small></div>
            <Reply turn={turn} open={open} select={() => setActive(turn.id)} retry={() => send(turn.question, turn.id)} sourceTitle={title} />
          </li>)}
        </ol>

        {turns.length > 0 && !pending && followUps.length > 0 && <div className="follow-ups" aria-label="Suggested questions">
          <span>Try next</span>
          {followUps.map(item => <button key={item.text} className="chip" onClick={() => send(item.text)}>{item.text}</button>)}
        </div>}
        <div ref={end} className="thread-end" />
      </section>
        <form className="composer" onSubmit={submit}>
          <label htmlFor="question" className="sr-only">Question for the market analyst</label>
          <textarea id="question" ref={input} rows={1} maxLength={maxLength} value={draft} placeholder="Ask about premiums, market share, concentration or an insurer…"
            onChange={event => setDraft(event.target.value)} onKeyDown={keys} />
          <div className="composer-row">
            <small>Enter to send · Shift + Enter for a new line{draft.length > maxLength - 100 ? ` · ${maxLength - draft.length} characters left` : ''}</small>
            <button className="send" aria-label="Send question" disabled={pending || !draft.trim()}>
              {pending ? <span className="spinner" /> : <ArrowUp size={18} />}</button>
          </div>
        </form>
      </div>

      <Details turn={selected} open={open} sourceTitle={title} />
    </div>

  </div>
}

function Reply({ turn, open, select, retry, sourceTitle }: { turn: Turn; open: OpenSource; select: () => void; retry: () => void; sourceTitle: (id: string) => Source | undefined }) {
  const [copied, setCopied] = useState(false)
  if (turn.state === 'pending') return <div className="bubble-ai pending" role="status" aria-busy="true">
    <Header>Checking the NIA data…</Header>
    <div className="skeleton"><span /><span /><span /></div>
  </div>
  if (turn.state === 'error') return <div className={'bubble-ai failed' + (turn.busy ? ' busy' : '')} role="alert">
    <Header>{turn.busy ? 'The analyst is busy' : 'No verified answer'}</Header>
    <p>{turn.error}</p>
    <button className="button" onClick={retry}><RotateCcw size={14} /> Try again</button>
  </div>
  const answer = turn.answer!
  const claims = answer.answer.split(/\n\n+/).filter(Boolean)
  async function copy() {
    await navigator.clipboard?.writeText(answer.answer)
    setCopied(true)
    setTimeout(() => setCopied(false), 1600)
  }
  return <article className="bubble-ai" onClick={select}>
    <Header>{answer.mode === 'ai' ? `${claims.length} verified ${claims.length === 1 ? 'fact' : 'facts'}` : 'Deterministic brief'}</Header>
    {claims.length > 1 ? <ol className="claims">{claims.map((claim, index) => <li key={index}><Figures text={claim} /></li>)}</ol>
      : <p className="claim-single"><Figures text={claims[0] ?? ''} /></p>}
    <footer className="reply-foot">
      <span className="reply-sources">
        {[...new Set(answer.source_ids)].map((id, index) => {
          const source = sourceTitle(id)
          return <button key={id} className="source-chip" onClick={event => { event.stopPropagation(); open(id) }} title={source?.report_title}>
            <FileText size={13} /> {source ? shortTitle(source.report_title) : 'Source ' + (index + 1)}</button>
        })}
      </span>
      <button className="icon-button" onClick={event => { event.stopPropagation(); copy() }} aria-label="Copy answer">
        {copied ? <Check size={15} /> : <Copy size={15} />}</button>
    </footer>
    {!!answer.warnings?.length && <p className="reply-note"><AlertCircle size={14} /> {answer.warnings.length === 1 ? '1 data note' : answer.warnings.length + ' data notes'}. See answer details.</p>}
  </article>
}

function Header({ children }: { children: ReactNode }) {
  return <div className="bubble-head"><span className="avatar"><ShieldCheck size={14} /></span><strong>BimaLens analyst</strong><span>{children}</span></div>
}

function Details({ turn, open, sourceTitle }: { turn?: Turn; open: OpenSource; sourceTitle: (id: string) => Source | undefined }) {
  const answer = turn?.state === 'done' ? turn.answer : undefined
  return <aside className="chat-details" aria-label="Answer details">
    <h2>Answer details</h2>
    {!answer ? <p className="details-empty">{turn?.state === 'pending' ? 'Gathering evidence for your question…'
      : turn?.state === 'error' ? 'This question has no verified answer yet. Try again, or select an earlier answer to see its evidence.'
      : 'Ask a question to see which reports, data tools and notes support the answer.'}</p> : <>
      <section>
        <h3>Question</h3>
        <p>{turn!.question}</p>
        <small>{turn!.context}</small>
      </section>
      <section>
        <h3>How it was answered</h3>
        <ul className="detail-list">
          <li><ShieldCheck size={15} /><span><strong>{answer.mode === 'ai' ? 'AI-selected, server-written' : 'Rule-based brief'}</strong>
            <small>{answer.mode === 'ai' ? 'The model picked claim IDs; BimaLens wrote every number from the database.' : 'Built from the dashboard’s calculated metrics.'}</small></span></li>
          {(answer.tools_used ?? []).map((tool, index) => <li key={index}><Wrench size={15} /><span>
            <strong>{toolNames[tool]?.[0] ?? tool}</strong><small>{toolNames[tool]?.[1] ?? 'Read-only data tool'}</small></span></li>)}
        </ul>
      </section>
      <section>
        <h3>Sources ({new Set(answer.source_ids).size})</h3>
        <ul className="detail-list">
          {[...new Set(answer.source_ids)].map(id => {
            const source = sourceTitle(id)
            return <li key={id}><FileText size={15} /><span>
              <button className="link-button" onClick={() => open(id)}>{source?.report_title ?? 'Imported report'}</button>
              <small>{source ? `${source.filename} · version ${source.version} · retrieved ${new Date(source.retrieved_at).toLocaleDateString('en-GB', { day: 'numeric', month: 'short', year: 'numeric' })}` : id.slice(0, 12)}</small>
            </span></li>
          })}
        </ul>
      </section>
      {!!answer.warnings?.length && <section><h3>Data notes</h3><Warnings warnings={answer.warnings} /></section>}
    </>}
  </aside>
}

function shortTitle(title: string): string {
  const match = title.match(/:\s*(.+)$/)
  return (match ? match[1] : title).trim()
}
