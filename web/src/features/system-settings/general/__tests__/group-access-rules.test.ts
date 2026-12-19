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
import { assert, describe, expect, test } from 'vitest'

import {
  groupAccessIssues,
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
