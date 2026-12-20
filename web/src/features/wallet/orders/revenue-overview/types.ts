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
// Responses of the admin revenue statistics endpoints
// (/api/user/topup/stats/*). Amounts are in the report currency, which
// follows the site's display currency; timestamps are Unix seconds.

export type RevenueRangeKey = '7d' | '30d' | '90d' | '12m'
export type RevenueGranularity = 'day' | 'week' | 'month'

export interface RevenueCurrency {
  code: string
  symbol: string
  /** Report-currency units one USD converts to. */
  usd_rate: number
  usd_cny_rate: number
}

/** Orders totaled in their original currency. */
export interface RevenueSourceTotal {
  currency: string
  amount: number
  count: number
  converted: boolean
}

export interface RevenueAmount {
  amount: number
  count: number
}

export interface RevenuePeriod {
  start: number
  current: RevenueAmount
  /** The previous period up to the same elapsed time. */
  previous: RevenueAmount
  previous_full: RevenueAmount
}

export interface RevenueOverview {
  currency: RevenueCurrency
  timezone: string
  now: number
  today: RevenuePeriod
  week: RevenuePeriod
  month: RevenuePeriod
  sources: RevenueSourceTotal[]
}

export interface RevenueBucket extends RevenueAmount {
  start: number
}

export interface RevenueBreakdown extends RevenueAmount {
  key: string
}

export interface RevenueTrend {
  currency: RevenueCurrency
  timezone: string
  granularity: RevenueGranularity
  start: number
  end: number
  total: RevenueAmount
  buckets: RevenueBucket[]
  by_method: RevenueBreakdown[]
  by_order_type: RevenueBreakdown[]
  sources: RevenueSourceTotal[]
}

export interface RevenuePayers {
  currency: RevenueCurrency
  timezone: string
  start: number
  end: number
  revenue: number
  orders: number
  payers: number
  first_time_payers: number
  arppu: number
  orders_per_payer: number
  repeat_payers: number
  /** Fraction between 0 and 1. */
  repeat_rate: number
  repeat_revenue_share: number
  avg_days_to_first_payment: number | null
  top5_revenue_share: number
  sources: RevenueSourceTotal[]
}

export interface RevenueMonth extends RevenueAmount {
  start: number
  avg_order_value: number
  previous_amount: number
}

export interface RevenueMonthly {
  currency: RevenueCurrency
  timezone: string
  /** Newest month first. */
  months: RevenueMonth[]
  sources: RevenueSourceTotal[]
}

export interface RevenueTopUser extends RevenueAmount {
  user_id: number
  username: string
  display_name: string
  last_paid_at: number
}

export interface RevenueTopUsers {
  currency: RevenueCurrency
  timezone: string
  start: number
  end: number
  total: RevenueAmount
  users: RevenueTopUser[]
  sources: RevenueSourceTotal[]
}
