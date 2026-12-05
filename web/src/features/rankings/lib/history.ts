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
import type { ModelHistoryPoint, ModelHistorySeries } from '../types'

/** Name of the series that sums every model without a series of its own. */
export const OTHERS_SERIES = 'Others'

/**
 * Keeps the `keep` largest models of a usage history as their own series and
 * sums every other model, the backend's own "Others" included, into one.
 * Points come back oldest first and, within a bucket, largest model first
 * with the summed series last, which is the order the chart stacks them in.
 */
export function foldModelHistory(
  history: ModelHistorySeries,
  keep: number
): { points: ModelHistoryPoint[]; series: string[] } {
  const kept = history.models
    .map((model) => model.name)
    .filter((name) => name !== OTHERS_SERIES)
    .slice(0, keep)
  const order = new Map(kept.map((name, index) => [name, index] as const))
  const others = new Map<string, ModelHistoryPoint>()
  const points: ModelHistoryPoint[] = []
  for (const point of history.points) {
    if (order.has(point.model)) {
      points.push(point)
      continue
    }
    const sum = others.get(point.ts)
    if (sum) {
      sum.tokens += point.tokens
    } else {
      others.set(point.ts, {
        ...point,
        model: OTHERS_SERIES,
        vendor: OTHERS_SERIES,
      })
    }
  }
  points.push(...others.values())
  points.sort(
    (a, b) =>
      a.ts.localeCompare(b.ts) ||
      (order.get(a.model) ?? keep) - (order.get(b.model) ?? keep)
  )
  return {
    points,
    series: others.size > 0 ? [...kept, OTHERS_SERIES] : kept,
  }
}
