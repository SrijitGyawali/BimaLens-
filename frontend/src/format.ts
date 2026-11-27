import type { Metric, Period, Scope } from './api'

const monthNames = ['Shrawan', 'Bhadra', 'Ashwin', 'Kartik', 'Mangsir', 'Poush', 'Magh', 'Falgun', 'Chaitra', 'Baisakh', 'Jestha', 'Ashadh']
// Distinct short labels: Ashwin and Ashadh would both shorten to "Ash".
const shortMonthNames = ['Shr', 'Bhd', 'Asw', 'Kar', 'Man', 'Pou', 'Mag', 'Fal', 'Cha', 'Bai', 'Jes', 'Asd']
const exactNumber = new Intl.NumberFormat('en-IN')
const ratioNumber = new Intl.NumberFormat('en', { maximumFractionDigits: 2 })

export const scopeName: Record<Scope, string> = { life: 'Life insurance', micro_life: 'Micro-life insurance' }

export function periodName(period: Period): string {
  return monthNames[period.month_bs - 1] || period.original_label
}

export function periodShort(period: Period): string {
  return shortMonthNames[period.month_bs - 1] || period.original_label
}

export function periodLabel(period: Period): string {
  return periodName(period) + ' · FY ' + period.fiscal_year_bs + ' BS'
}

export function npr(value: string | number): string {
  try { return 'NPR ' + exactNumber.format(BigInt(value)) }
  catch { return 'NPR ' + value }
}

export type ValueFormat = 'npr' | 'pct' | 'pp' | 'index'

export function metricValue(metric: Metric | undefined, format: ValueFormat): string {
  if (!metric || metric.status !== 'available' || metric.value === null) return 'Unavailable'
  if (format === 'npr') return npr(metric.value)
  const value = Number(metric.value)
  if (format === 'index') return exactNumber.format(Math.round(value))
  const prefix = format === 'pp' && value > 0 ? '+' : ''
  return prefix + ratioNumber.format(value) + (format === 'pp' ? ' pp' : '%')
}

export function metricSort(first: Metric, second: Metric, monetary: boolean): number {
  if (first.status !== 'available' || first.value === null) return second.status === 'available' ? 1 : 0
  if (second.status !== 'available' || second.value === null) return -1
  if (monetary) {
    const a = BigInt(first.value)
    const b = BigInt(second.value)
    return a > b ? -1 : a < b ? 1 : 0
  }
  return Number(second.value) - Number(first.value)
}

export function shortNpr(value: number): string {
  for (const [limit, suffix] of [[1e9, 'B'], [1e6, 'M'], [1e3, 'K']] as const) {
    if (Math.abs(value) >= limit) return ratioNumber.format(value / limit) + suffix
  }
  return ratioNumber.format(value)
}

export const humanize = (value: string) => value.replaceAll('_', ' ')
