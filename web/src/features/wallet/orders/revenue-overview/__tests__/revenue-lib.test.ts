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
import { describe, expect, test } from 'vitest'

import { getRevenueChange, getUnconvertedSources } from '../lib'

describe('getRevenueChange', () => {
  test.each([
    { current: 150, previous: 100, expected: 50 },
    { current: 50, previous: 100, expected: -50 },
    { current: 100, previous: 100, expected: 0 },
    { current: 0, previous: 80, expected: -100 },
  ])(
    'returns $expected% when $current follows $previous',
    ({ current, previous, expected }) => {
      expect(getRevenueChange(current, previous)).toBe(expected)
    }
  )

  test('returns null when the previous period had no revenue', () => {
    expect(getRevenueChange(120, 0)).toBeNull()
  })
})

test('getUnconvertedSources keeps only orders left out of the totals', () => {
  expect(
    getUnconvertedSources([
      { currency: 'CNY', amount: 10, count: 1, converted: true },
      { currency: 'EUR', amount: 9, count: 2, converted: false },
      { currency: '', amount: 3, count: 1, converted: false },
    ])
  ).toEqual([
    { currency: 'EUR', amount: 9, count: 2, converted: false },
    { currency: '', amount: 3, count: 1, converted: false },
  ])
  expect(getUnconvertedSources(undefined)).toEqual([])
})
