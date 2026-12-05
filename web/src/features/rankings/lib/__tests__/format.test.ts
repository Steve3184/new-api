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

import { toIntlLocale } from '@/i18n/languages'

import { formatBucketLabel, formatTokenAxisTick } from '../format'

describe('formatTokenAxisTick', () => {
  it.each([
    [0, '0'],
    [512, '512'],
    [7_000, '7K'],
    [700_000_000, '700M'],
    [3_500_000_000, '3.5B'],
    [7_000_000_000, '7B'],
    [14_000_000_000, '14B'],
    [1_250_000_000_000, '1.25T'],
  ])('formats %d as %s without trailing zeros', (value, expected) => {
    expect(formatTokenAxisTick(value)).toBe(expected)
  })

  it('formats a tick that is not a positive number as 0', () => {
    expect(formatTokenAxisTick(Number.NaN)).toBe('0')
    expect(formatTokenAxisTick(-5)).toBe('0')
  })
})

describe('formatBucketLabel', () => {
  // Midday UTC is the same calendar day in every common time zone.
  const ts = '2026-11-29T12:00:00Z'

  it.each([
    ['zhCN', '11月29日'],
    ['zhTW', '11月29日'],
    ['ja', '11月29日'],
    ['en', 'Nov 29'],
  ])(
    'labels a day in the %s interface language as %s',
    (language, expected) => {
      expect(formatBucketLabel(ts, 'week', toIntlLocale(language), 'x')).toBe(
        expected
      )
    }
  )

  it.each(['fr', 'ru', 'vi'])(
    'labels a day in the %s interface language with its own month name',
    (language) => {
      const label = formatBucketLabel(ts, 'month', toIntlLocale(language), 'x')

      expect(label).toContain('29')
      expect(label).not.toBe('Nov 29')
    }
  )

  it('falls back to the default language when the interface language is invalid', () => {
    const label = formatBucketLabel(
      ts,
      'year',
      toIntlLocale('not a language'),
      'x'
    )

    expect(label).toContain('29')
  })

  it('labels the 24-hour view with the hour and minute', () => {
    expect(formatBucketLabel(ts, 'today', 'en', 'x')).toMatch(/^\d{2}:00$/)
  })

  it('returns the fallback when the bucket time is not a date', () => {
    expect(formatBucketLabel('garbage', 'week', 'en', 'Dec 5')).toBe('Dec 5')
  })
})
