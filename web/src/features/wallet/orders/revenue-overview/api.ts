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
import { api } from '@/lib/api'

import type { ApiResponse } from '../../types'
import { getRevenueTimezoneParams } from './lib'
import type {
  RevenueGranularity,
  RevenueMonthly,
  RevenueOverview,
  RevenuePayers,
  RevenueRangeKey,
  RevenueTopUsers,
  RevenueTrend,
} from './types'

const STATS_ENDPOINT = '/api/user/topup/stats'

async function getRevenueStats<T>(
  path: string,
  params: Record<string, string | number> = {}
): Promise<ApiResponse<T>> {
  const res = await api.get<ApiResponse<T>>(`${STATS_ENDPOINT}/${path}`, {
    params: { ...params, ...getRevenueTimezoneParams() },
  })
  return res.data
}

export function getRevenueOverview() {
  return getRevenueStats<RevenueOverview>('overview')
}

export function getRevenueTrend(
  granularity: RevenueGranularity,
  range: RevenueRangeKey
) {
  return getRevenueStats<RevenueTrend>('trend', { granularity, range })
}

export function getRevenuePayers(range: RevenueRangeKey) {
  return getRevenueStats<RevenuePayers>('payers', { range })
}

export function getRevenueMonthly(months: number) {
  return getRevenueStats<RevenueMonthly>('monthly', { months })
}

export function getRevenueTopUsers(range: RevenueRangeKey, limit: number) {
  return getRevenueStats<RevenueTopUsers>('top-users', { range, limit })
}
