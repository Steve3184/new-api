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
import { describe, expect, it } from 'vitest'

import type { ModelHistoryPoint, ModelHistorySeries } from '../../types'
import { foldModelHistory } from '../history'

function point(ts: string, model: string, tokens: number): ModelHistoryPoint {
  return { ts, label: ts, model, vendor: 'v', tokens }
}

const history: ModelHistorySeries = {
  buckets: 2,
  models: [
    { name: 'a', vendor: 'v', total: 90 },
    { name: 'b', vendor: 'v', total: 50 },
    { name: 'c', vendor: 'v', total: 30 },
    { name: 'Others', vendor: 'Others', total: 12 },
  ],
  points: [
    point('t2', 'c', 20),
    point('t1', 'Others', 5),
    point('t1', 'b', 30),
    point('t1', 'a', 40),
    point('t1', 'c', 10),
    point('t2', 'Others', 7),
    point('t2', 'a', 50),
    point('t2', 'b', 20),
  ],
}

describe('foldModelHistory', () => {
  it('keeps the largest models and sums the rest into one series per bucket', () => {
    const folded = foldModelHistory(history, 2)

    expect(folded.series).toEqual(['a', 'b', 'Others'])
    expect(
      folded.points.map((item) => [item.ts, item.model, item.tokens])
    ).toEqual([
      ['t1', 'a', 40],
      ['t1', 'b', 30],
      ['t1', 'Others', 15],
      ['t2', 'a', 50],
      ['t2', 'b', 20],
      ['t2', 'Others', 27],
    ])
  })

  it('adds no summed series when every model keeps its own', () => {
    const folded = foldModelHistory(
      {
        buckets: 1,
        models: [{ name: 'a', vendor: 'v', total: 1 }],
        points: [point('t1', 'a', 1)],
      },
      6
    )

    expect(folded.series).toEqual(['a'])
    expect(folded.points).toHaveLength(1)
  })

  it('leaves the source history untouched', () => {
    foldModelHistory(history, 1)

    expect(history.points.find((item) => item.model === 'Others')?.tokens).toBe(
      5
    )
  })
})
