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
import i18next, { type TOptions } from 'i18next'
import { afterEach, assert, describe, expect, test } from 'vitest'

import { parseQuotaFromDollars } from '@/lib/format'
import {
  DEFAULT_CURRENCY_CONFIG,
  useSystemConfigStore,
  type CurrencyDisplayType,
} from '@/stores/system-config-store'

import {
  describeGroupAccessCondition,
  groupAccessIssues,
  groupAccessQuotaToAmount,
  parseGroupAccessRules,
  serializeGroupAccessRules,
} from '../group-access-rules'

// Shaped exactly as the backend stores it: struct field order, empty values
// omitted, and a third nesting level the old editor could not show.
const STORED_RULES =
  '[{"group":"free","logic":"or","rules":[{"logic":"and","conditions":[{"type":"oauth","providers":["linuxdo"]}]},{"logic":"and","conditions":[{"type":"oauth","providers":["github"]},{"type":"github_registration_days","days":90}]}]},{"group":"vip","logic":"and","conditions":[{"type":"balance","min_quota":500000},{"type":"spend","min_spend":1000000}]},{"group":"pro","logic":"or","conditions":[{"type":"spend","min_spend":5000000}],"rules":[{"logic":"and","conditions":[{"type":"oauth","providers":["github","discord"]},{"type":"github_registration_days","days":365}],"rules":[{"logic":"or","conditions":[{"type":"balance","min_quota":100}]}]}]}]'

function roundTrip(source: string): string {
  const thresholds = parseGroupAccessRules(source)
  assert(thresholds, 'the visual editor should accept this value')
  return JSON.stringify(serializeGroupAccessRules(thresholds))
}

describe('group access rules model', () => {
  test('a stored value with nested rules writes back byte for byte', () => {
    expect(roundTrip(STORED_RULES)).toBe(STORED_RULES)
  })

  test('zero amounts stay omitted the way the backend writes them', () => {
    const source =
      '[{"group":"free","logic":"and","conditions":[{"type":"github_registration_days"},{"type":"spend"}]}]'

    expect(roundTrip(source)).toBe(source)
  })

  test('legacy condition aliases and upper-case logic load as their canonical forms', () => {
    expect(
      roundTrip(
        '[{"group":"a","logic":"OR","conditions":[{"type":"min_quota","min_quota":5},{"type":"user_spend","min_spend":7},{"type":"github_days","days":3}]}]'
      )
    ).toBe(
      '[{"group":"a","logic":"or","conditions":[{"type":"balance","min_quota":5},{"type":"spend","min_spend":7},{"type":"github_registration_days","days":3}]}]'
    )
  })

  test.each([
    [
      'an unknown condition type',
      '[{"group":"a","conditions":[{"type":"email"}]}]',
    ],
    [
      'an unknown rule field',
      '[{"group":"a","note":"x","conditions":[{"type":"spend"}]}]',
    ],
    [
      'a value that belongs to another condition type',
      '[{"group":"a","conditions":[{"type":"oauth","providers":["github"],"days":3}]}]',
    ],
    [
      'a group name on a nested rule',
      '[{"group":"a","rules":[{"group":"b","conditions":[{"type":"spend"}]}]}]',
    ],
    [
      'a fractional amount',
      '[{"group":"a","conditions":[{"type":"spend","min_spend":1.5}]}]',
    ],
    [
      'days above the backend limit',
      '[{"group":"a","conditions":[{"type":"github_registration_days","days":36501}]}]',
    ],
    ['an object instead of a list', '{"group":"a"}'],
    ['malformed JSON', '[{'],
  ])(
    'a value with %s stays out of the visual editor so nothing is dropped',
    (_, source) => {
      expect(parseGroupAccessRules(source)).toBeNull()
    }
  )

  test('a nameless group, an OAuth condition without providers, and an empty nested group are reported', () => {
    const thresholds = parseGroupAccessRules(
      '[{"group":" ","logic":"and","conditions":[{"type":"oauth"}],"rules":[{"logic":"or"}]}]'
    )
    assert(thresholds)
    const [threshold] = thresholds

    expect(groupAccessIssues(thresholds)).toEqual([
      { id: `${threshold.id}:group`, message: 'Enter a group name.' },
      {
        id: threshold.conditions[0].id,
        message: 'Enter at least one OAuth provider.',
      },
      {
        id: threshold.rules[0].id,
        message: 'Add at least one condition to this group.',
      },
    ])
  })

  test('stored rules have no issues', () => {
    const thresholds = parseGroupAccessRules(STORED_RULES)
    assert(thresholds)

    expect(groupAccessIssues(thresholds)).toEqual([])
  })
})

function useCurrency(quotaDisplayType: CurrencyDisplayType, rate = 1) {
  useSystemConfigStore.getState().setConfig({
    currency: {
      ...DEFAULT_CURRENCY_CONFIG,
      quotaDisplayType,
      usdExchangeRate: rate,
    },
  })
}

const t = (key: string, options?: TOptions) => i18next.t(key, options)

describe('balance and spend amounts', () => {
  afterEach(() => {
    useSystemConfigStore
      .getState()
      .setConfig({ currency: DEFAULT_CURRENCY_CONFIG })
  })

  // 500,000 quota units make 1 USD by default.
  test.each([
    ['USD', 1, 5_000_000, '10'],
    ['USD', 1, 250_000, '0.5'],
    ['USD', 1, 10, '0.00002'],
    ['USD', 1, 333, '0.000666'],
    ['USD', 1, 2_147_483_647, '4294.967294'],
    ['CNY', 7, 5_000_000, '70'],
    ['CNY', 7, 1, '0.00001'],
    ['TOKENS', 1, 5_000_000, '5000000'],
  ] as const)(
    'in %s at rate %d, quota %d edits as %s and converts back unchanged',
    (displayType, rate, quota, amount) => {
      useCurrency(displayType, rate)

      expect(groupAccessQuotaToAmount(quota)).toBe(amount)
      expect(parseQuotaFromDollars(Number(amount))).toBe(quota)
    }
  )

  test('a spend threshold reads as money exact to the quota unit', () => {
    const [threshold] = parseGroupAccessRules(
      '[{"group":"vip","logic":"and","conditions":[{"type":"spend","min_spend":5000000},{"type":"spend","min_spend":10}]}]'
    ) ?? [null]
    assert(threshold)

    expect(
      threshold.conditions.map((condition) =>
        describeGroupAccessCondition(condition, t, 'en')
      )
    ).toEqual(['Total spend at least $10', 'Total spend at least $0.00002'])
  })

  test('an amount above the backend quota limit is reported with the largest amount allowed', () => {
    const thresholds = parseGroupAccessRules(
      '[{"group":"vip","logic":"and","conditions":[{"type":"balance","min_quota":1}]}]'
    )
    assert(thresholds)
    const condition = thresholds[0].conditions[0]
    condition.amount = 2_147_483_648

    expect(groupAccessIssues(thresholds, 'en')).toEqual([
      {
        id: condition.id,
        message: 'Enter an amount from 0 to {{max}}.',
        values: { max: '$4,294.96' },
      },
    ])
  })
})
