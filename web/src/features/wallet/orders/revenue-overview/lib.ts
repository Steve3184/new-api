/*
Copyright (C) 2023-2026 QuantumNous

This program is free software: you can redistribute it and/or modify
it under the terms of the GNU Affero General Public License as
published by the Free Software Foundation, either version 3 of the
License, or (at your option) any later version.

This program is distributed in the hope that it will be useful,
but WITHOUT ANY WARRANTY; without even the implied warranty of
MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the
GNU Affero General Public License for more details.

You should have received a copy of the GNU Affero General Public License
along with this program. If not, see <https://www.gnu.org/licenses/>.

For commercial licensing, please contact support@quantumnous.com
*/
import type { RevenueGranularity, RevenueSourceTotal } from './types'

export const REVENUE_OVERVIEW_OPEN_STORAGE_KEY =
  'wallet-orders-revenue-overview-open'

/**
 * The browser's time zone, so days, weeks and months match the admin's
 * calendar. The offset (minutes east of UTC) is the fallback when the server
 * cannot load the IANA zone.
 */
export function getRevenueTimezoneParams(): { tz?: string; tz_offset: number } {
  const tz = Intl.DateTimeFormat().resolvedOptions().timeZone
  const offset = -new Date().getTimezoneOffset()
  return tz ? { tz, tz_offset: offset } : { tz_offset: offset }
}

/**
 * Percent change from previous to current, or null when there is nothing to
 * compare with.
 */
export function getRevenueChange(
  current: number,
  previous: number
): number | null {
  if (!(previous > 0)) return null
  return ((current - previous) / previous) * 100
}

export function readRevenueOverviewOpen(): boolean {
  try {
    return localStorage.getItem(REVENUE_OVERVIEW_OPEN_STORAGE_KEY) === 'true'
  } catch {
    return false
  }
}

export function writeRevenueOverviewOpen(open: boolean) {
  try {
    localStorage.setItem(REVENUE_OVERVIEW_OPEN_STORAGE_KEY, String(open))
  } catch {
    /* storage unavailable: keep the state for this page only */
  }
}

/** Labels a trend bucket by its start: day and week as MM-DD, month as YYYY-MM. */
export function formatRevenueBucketLabel(
  start: number,
  granularity: RevenueGranularity,
  locale?: string
): string {
  const options: Intl.DateTimeFormatOptions =
    granularity === 'month'
      ? { year: 'numeric', month: '2-digit' }
      : { month: '2-digit', day: '2-digit' }
  return new Intl.DateTimeFormat(locale, options).format(new Date(start * 1000))
}

/** Orders left out of the totals because their currency cannot be converted. */
export function getUnconvertedSources(
  sources: RevenueSourceTotal[] | undefined
): RevenueSourceTotal[] {
  return (sources ?? []).filter((source) => !source.converted)
}
