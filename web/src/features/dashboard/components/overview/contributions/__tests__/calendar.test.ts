/* Copyright (C) 2023-2026 QuantumNous */
import { describe, expect, it } from 'vitest'

import {
  buildContributionCalendar,
  contributionRange,
  coveredWeeks,
  localDateKey,
  summarizeContributions,
} from '../calendar'

const NOW = new Date(2026, 4, 20, 23, 59, 59)
const NOON = (year: number, month: number, day: number) =>
  new Date(year, month, day, 12, 0, 0).getTime() / 1000

function rangeOf(maxDays: number) {
  return contributionRange(NOW, maxDays)
}

describe('contributionRange', () => {
  it('covers the last 365 local days ending today', () => {
    const range = contributionRange(NOW, 365)

    expect(localDateKey(range.start)).toBe('2025-05-21')
    expect(localDateKey(range.today)).toBe('2026-05-20')
    expect(localDateKey(range.coverageStart)).toBe('2025-05-21')
    expect(range.start_timestamp).toBe(
      Math.floor(new Date(2025, 4, 21, 0, 0, 0).getTime() / 1000)
    )
  })

  it('starts coverage at a local midnight when the site range is shorter', () => {
    const range = contributionRange(NOW, 30)

    expect(localDateKey(range.start)).toBe('2025-05-21')
    expect(localDateKey(range.coverageStart)).toBe('2026-04-21')
    expect(range.coverageStart.getHours()).toBe(0)
    expect(range.coverageStart.getMinutes()).toBe(0)
  })

  it('never reaches before the rolling year when the limit exceeds it', () => {
    const range = contributionRange(NOW, 5000)

    expect(localDateKey(range.coverageStart)).toBe('2025-05-21')
  })

  it('spans whole weeks ending with the current one when given a week count', () => {
    const range = contributionRange(NOW, 365, 3)
    const days = buildContributionCalendar([], range)

    expect(localDateKey(range.start)).toBe('2026-05-03')
    expect(days).toHaveLength(21)
    expect(days.at(-1)?.date).toBe('2026-05-23')
  })

  it('lets a grid wider than a year reach back as far as the site limit allows', () => {
    const range = contributionRange(NOW, 1000, 80)

    expect(localDateKey(range.start)).toBe('2024-11-10')
    expect(localDateKey(range.coverageStart)).toBe('2024-11-10')
  })

  it('keeps a grid wider than a year inside a shorter site limit', () => {
    const range = contributionRange(NOW, 365, 80)

    expect(localDateKey(range.start)).toBe('2024-11-10')
    expect(localDateKey(range.coverageStart)).toBe('2025-05-21')
  })
})

describe('buildContributionCalendar', () => {
  it('starts every grid on Sunday and ends on Saturday', () => {
    const days = buildContributionCalendar([], rangeOf(365))

    expect(days[0].weekday).toBe(0)
    expect(days.at(-1)?.weekday).toBe(6)
    expect(days.length % 7).toBe(0)
    expect(days.slice(0, 7).map((day) => day.week)).toEqual([
      0, 0, 0, 0, 0, 0, 0,
    ])
    expect(days.slice(7, 14).map((day) => day.week)).toEqual([
      1, 1, 1, 1, 1, 1, 1,
    ])
  })

  it('sums tokens and requests of one local day', () => {
    const days = buildContributionCalendar(
      [
        { created_at: NOON(2026, 4, 20), token_used: 100, count: 1 },
        { created_at: NOON(2026, 4, 20) + 3600, token_used: 50, count: 2 },
      ],
      rangeOf(365)
    )

    const today = days.find((day) => day.date === '2026-05-20')
    expect(today?.tokens).toBe(150)
    expect(today?.requests).toBe(3)
  })

  it('counts cache tokens once by ignoring them, matching the usage totals', () => {
    const days = buildContributionCalendar(
      [
        {
          created_at: NOON(2026, 4, 19),
          token_used: 40,
          count: 1,
          cache_read_tokens: 900,
          cache_creation_tokens: 300,
        },
      ],
      rangeOf(365)
    )

    const day = days.find((entry) => entry.date === '2026-05-19')
    expect(day?.tokens).toBe(40)
  })

  it('ignores rows outside the query window', () => {
    const days = buildContributionCalendar(
      [
        { created_at: NOON(2024, 0, 1), token_used: 10_000 },
        { created_at: NOON(2026, 4, 18), token_used: 7 },
      ],
      rangeOf(30)
    )

    const total = days.reduce((sum, day) => sum + day.tokens, 0)
    expect(total).toBe(7)
  })

  it('treats unusable usage counters as zero instead of producing NaN', () => {
    const days = buildContributionCalendar(
      [
        { created_at: NOON(2026, 4, 20), token_used: Number.NaN, count: -3 },
        {
          created_at: NOON(2026, 4, 20) + 60,
          token_used: Number.POSITIVE_INFINITY,
        },
      ],
      rangeOf(365)
    )

    const today = days.find((day) => day.date === '2026-05-20')
    expect(today?.tokens).toBe(0)
    expect(today?.requests).toBe(0)
    expect(today?.level).toBe(0)
  })

  it('scales the busiest day to the darkest level', () => {
    const days = buildContributionCalendar(
      [
        { created_at: NOON(2026, 4, 20), token_used: 5_000_000 },
        { created_at: NOON(2026, 4, 19), token_used: 20 },
      ],
      rangeOf(365)
    )

    expect(days.find((day) => day.date === '2026-05-20')?.level).toBe(4)
    expect(days.find((day) => day.date === '2026-05-19')?.level).toBe(1)
    expect(days.find((day) => day.date === '2026-05-18')?.level).toBe(0)
  })

  it('marks days outside the site range and future days as unavailable', () => {
    const days = buildContributionCalendar([], rangeOf(30))
    const available = days.filter((day) => day.available)

    expect(available[0].date).toBe('2026-04-21')
    expect(available.at(-1)?.date).toBe('2026-05-20')
    expect(available).toHaveLength(30)
    expect(days.at(-1)?.weekday).toBe(6)
    expect(days.at(-1)?.available).toBe(false)
  })
})

describe('coveredWeeks', () => {
  it('counts week columns from the first queryable day through the current week', () => {
    // 2025-05-21 starts the year; its week begins 2025-05-18, 52 weeks back.
    expect(coveredWeeks(NOW, 365)).toBe(53)
    // 2026-04-21 is a Tuesday, four weeks before the current one.
    expect(coveredWeeks(NOW, 30)).toBe(5)
  })
})

describe('summarizeContributions', () => {
  it('totals the days with statistics and finds the longest run of active days', () => {
    const days = buildContributionCalendar(
      [
        { created_at: NOON(2026, 4, 20), token_used: 100, count: 1 },
        { created_at: NOON(2026, 4, 19), token_used: 200, count: 1 },
        // 2026-05-18 has no usage and ends the earlier run.
        { created_at: NOON(2026, 4, 17), token_used: 50, count: 1 },
        { created_at: NOON(2026, 4, 16), token_used: 40, count: 1 },
        { created_at: NOON(2026, 4, 15), token_used: 30, count: 1 },
        // Requests without tokens still make an active day.
        { created_at: NOON(2026, 4, 14), token_used: 0, count: 2 },
      ],
      rangeOf(30)
    )

    const summary = summarizeContributions(days)

    expect(summary).toMatchObject({
      days: 30,
      tokens: 420,
      requests: 7,
      activeDays: 6,
      longestStreak: 4,
    })
    expect(summary.busiestDay?.date).toBe('2026-05-19')
  })

  it('reports no busiest day for a period without usage', () => {
    const summary = summarizeContributions(
      buildContributionCalendar([], rangeOf(30))
    )

    expect(summary).toMatchObject({ days: 30, activeDays: 0, longestStreak: 0 })
    expect(summary.busiestDay).toBeUndefined()
  })
})
