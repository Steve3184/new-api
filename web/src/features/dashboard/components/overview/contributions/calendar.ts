/* Copyright (C) 2023-2026 QuantumNous */
import type { QuotaDataItem } from '@/features/dashboard/types'

const WEEK_MS = 7 * 24 * 60 * 60 * 1000

export interface ContributionDay {
  date: string
  timestamp: number
  tokens: number
  requests: number
  week: number
  weekday: number
  level: number
  available: boolean
}

export function localDateKey(date: Date): string {
  return `${date.getFullYear()}-${String(date.getMonth() + 1).padStart(2, '0')}-${String(date.getDate()).padStart(2, '0')}`
}

/**
 * The days a calendar shows and the window to query for them. Without `weeks`
 * it is the rolling year ending today; with `weeks` it is that many whole
 * weeks ending with the current one, so a grid gets exactly that many columns.
 * Either way coverage never reaches past the site's query limit.
 */
export function contributionRange(now: Date, maxDays = 365, weeks?: number) {
  const today = new Date(now.getFullYear(), now.getMonth(), now.getDate())
  const start = new Date(today)
  if (weeks === undefined) {
    start.setDate(start.getDate() - 364)
  } else {
    start.setDate(
      start.getDate() - start.getDay() - (Math.max(1, weeks) - 1) * 7
    )
  }
  const end = new Date(today)
  end.setDate(end.getDate() + 1)
  const earliest = new Date(now.getTime() - Math.max(1, maxDays) * 86400000)
  const coverageStart = new Date(Math.max(start.getTime(), earliest.getTime()))
  // Query only complete local days when the site's range is shorter than a year.
  if (
    coverageStart.getHours() ||
    coverageStart.getMinutes() ||
    coverageStart.getSeconds() ||
    coverageStart.getMilliseconds()
  ) {
    coverageStart.setHours(0, 0, 0, 0)
    coverageStart.setDate(coverageStart.getDate() + 1)
  }
  return {
    start,
    today,
    coverageStart,
    start_timestamp: Math.floor(coverageStart.getTime() / 1000),
    end_timestamp: Math.floor(end.getTime() / 1000) - 1,
  }
}

/**
 * Week columns from the week of the first day the site lets a user query up to
 * the current week. A wider 2D grid would only put weeks without statistics in
 * front of the data.
 */
export function coveredWeeks(now: Date, maxDays = 365): number {
  // A grid reaching back further than the limit starts its coverage exactly
  // at the limit, rounded to a local midnight as every query is.
  const range = contributionRange(now, maxDays, Math.ceil(maxDays / 7) + 2)
  const firstWeek = new Date(range.coverageStart)
  firstWeek.setDate(firstWeek.getDate() - firstWeek.getDay())
  const lastWeek = new Date(range.today)
  lastWeek.setDate(lastWeek.getDate() - lastWeek.getDay())
  // Rounding keeps a daylight saving change from losing a week.
  return Math.round((lastWeek.getTime() - firstWeek.getTime()) / WEEK_MS) + 1
}

export function buildContributionCalendar(
  rows: QuotaDataItem[],
  range: ReturnType<typeof contributionRange>
): ContributionDay[] {
  const totals = new Map<string, { tokens: number; requests: number }>()
  for (const row of rows) {
    const timestamp = Number(row.created_at)
    if (
      !Number.isFinite(timestamp) ||
      timestamp < range.start_timestamp ||
      timestamp > range.end_timestamp
    ) {
      continue
    }
    const key = localDateKey(new Date(timestamp * 1000))
    const total = totals.get(key) ?? { tokens: 0, requests: 0 }
    // Match dashboard token_used. Cache counters overlap differently by provider;
    // adding them to this aggregate would double-count some providers' inputs.
    const tokens = Number(row.token_used)
    const requests = Number(row.count)
    total.tokens += Number.isFinite(tokens) ? Math.max(0, tokens) : 0
    total.requests += Number.isFinite(requests) ? Math.max(0, requests) : 0
    totals.set(key, total)
  }
  // Rank each active day against the others so all four intensity steps are
  // actually used. A ratio against the single busiest day would push almost
  // every day into the same step whenever one outlier exists.
  const activeTotals = Array.from(totals.values(), (total) => total.tokens)
    .filter((tokens) => tokens > 0)
    .sort((a, b) => a - b)
  const levelFor = (tokens: number) => {
    if (tokens <= 0) return 0
    if (activeTotals.length <= 1) return 4
    let low = 0
    let high = activeTotals.length - 1
    while (low < high) {
      const middle = (low + high) >> 1
      if (activeTotals[middle] < tokens) low = middle + 1
      else high = middle
    }
    return Math.min(4, 1 + Math.floor((low / (activeTotals.length - 1)) * 4))
  }
  const cursor = new Date(range.start)
  cursor.setDate(cursor.getDate() - cursor.getDay())
  const gridEnd = new Date(range.today)
  gridEnd.setDate(gridEnd.getDate() + (6 - gridEnd.getDay()))
  const days: ContributionDay[] = []
  while (cursor <= gridEnd) {
    const date = localDateKey(cursor)
    const total = totals.get(date) ?? { tokens: 0, requests: 0 }
    days.push({
      date,
      timestamp: cursor.getTime(),
      ...total,
      week: Math.floor(days.length / 7),
      weekday: cursor.getDay(),
      level: levelFor(total.tokens),
      available: cursor >= range.coverageStart && cursor <= range.today,
    })
    cursor.setDate(cursor.getDate() + 1)
  }
  return days
}

export interface ContributionSummary {
  /** Days with statistics, the period the other figures cover. */
  days: number
  tokens: number
  requests: number
  activeDays: number
  /** Most consecutive days with usage. */
  longestStreak: number
  /** The day with the most tokens; absent when nothing was used. */
  busiestDay?: ContributionDay
}

/** Totals of the days with statistics, in calendar order. */
export function summarizeContributions(
  days: ContributionDay[]
): ContributionSummary {
  const summary: ContributionSummary = {
    days: 0,
    tokens: 0,
    requests: 0,
    activeDays: 0,
    longestStreak: 0,
  }
  let streak = 0
  for (const day of days) {
    if (!day.available) continue
    summary.days += 1
    summary.tokens += day.tokens
    summary.requests += day.requests
    if (day.tokens <= 0 && day.requests <= 0) {
      streak = 0
      continue
    }
    summary.activeDays += 1
    streak += 1
    summary.longestStreak = Math.max(summary.longestStreak, streak)
    if (day.tokens > (summary.busiestDay?.tokens ?? 0)) {
      summary.busiestDay = day
    }
  }
  return summary
}

/**
 * Opacity of the primary colour per intensity step. Tinting with real alpha over
 * the card keeps the full lightness range of the theme: mixing with the muted
 * grey instead made neighbouring steps nearly identical.
 */
export const CONTRIBUTION_LEVEL_ALPHA = [0, 0.3, 0.5, 0.75, 1]

export const contributionColors = [
  'color-mix(in oklch, var(--muted) 60%, transparent)',
  'color-mix(in oklch, var(--primary) 30%, transparent)',
  'color-mix(in oklch, var(--primary) 50%, transparent)',
  'color-mix(in oklch, var(--primary) 75%, transparent)',
  'var(--primary)',
]
