import { useEffect, useState } from 'react'

export type Scope = 'life' | 'micro_life'
export type Period = {
  id: string
  fiscal_year_bs: string
  month_bs: number
  original_label: string
  granularity: string
}
export type Metric = {
  value: string | number | null
  unit: string
  status: 'available' | 'unavailable'
  reason?: string
  source_ids: string[]
}
export type Source = {
  id: string
  source_url: string
  report_title: string
  retrieved_at: string
  sha256: string
  filename: string
  scope: Scope
  version: number
  parser_version: string
  warnings: string[]
}
export type Fact = {
  insurer_id: string | null
  period_id: string
  metric_key: string
  value: string | number | null
  unit: string
  measurement_kind: string
  sheet_or_page: string
  cell_or_row: string
  raw_value: string
  raw_unit: string
  quality_status: string
}
export type Overview = {
  period: Period | null
  premium: Metric
  growth: Metric
  policies_issued: Metric
  active_policies: Metric
  insurers_count: number
  sources_count: number
  comparison_period: Period | null
  brief: string
  warnings: string[]
}
export type Insurer = {
  id: string
  name: string
  premium: Metric
  market_share: Metric
  growth: Metric
  share_change: Metric
}
export type TrendPoint = { period: Period; premium: Metric }
export type Change = {
  id: string
  name: string
  previous: Metric
  current: Metric
  growth: Metric
  share_change: Metric
  flagged: boolean
}
export type Status = {
  mode: 'real'
  sources: Source[]
  periods_count: number
  facts_count: number
  latest_period: Period | null
  agent_enabled: boolean
  warnings: string[]
}
export type StructurePoint = { period: Period; hhi: Metric; top_three_share: Metric; renewal_share: Metric; leaders: string[] }
export type Structure = { points: StructurePoint[]; warnings: string[] }
export type ProfilePoint = {
  period: Period
  rank: number | null
  premium: Metric
  first_year_premium: Metric
  renewal_premium: Metric
  renewal_share: Metric
  policies_issued: Metric
  market_share: Metric
  growth: Metric
  share_change: Metric
}
export type Profile = { id: string; name: string; insurer_count: number; points: ProfilePoint[]; warnings: string[] }
export type Answer = { mode: 'deterministic' | 'ai'; answer: string; source_ids: string[]; warnings: string[]; tools_used?: string[] }

export async function request<T>(path: string, init?: RequestInit): Promise<T> {
  const response = await fetch('/api/v1' + path, init)
  if (!response.ok) {
    const body = await response.json().catch(() => undefined)
    throw new Error(body?.error?.message || 'The data service could not complete this request.')
  }
  return response.json()
}

type Resource<T> = { status: 'loading' } | { status: 'error'; message: string } | { status: 'ready'; data: T }

export function useResource<T>(path: string): [Resource<T>, () => void] {
  const [attempt, setAttempt] = useState(0)
  const [response, setResponse] = useState<{ path: string; attempt: number; result: Resource<T> }>()
  useEffect(() => {
    const controller = new AbortController()
    request<T>(path, { signal: controller.signal }).then(
      data => setResponse({ path, attempt, result: { status: 'ready', data } }),
      error => {
        if (!controller.signal.aborted) {
          setResponse({ path, attempt, result: { status: 'error', message: error.message } })
        }
      },
    )
    return () => controller.abort()
  }, [path, attempt])
  const result = response?.path === path && response.attempt === attempt ? response.result : {status: 'loading'} as const
  return [result, () => setAttempt(value => value + 1)]
}
