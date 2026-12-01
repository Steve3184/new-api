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

import type { SubscriptionGroupPlan } from '../../types'
import { getSubscriptionGroupCost } from '../subscription-cost'

const QUOTA_PER_UNIT = 500000

// $30 for $60 of credits at 1x; 3x costs $75 for $180 of credits.
const goPlan: SubscriptionGroupPlan = {
  id: 1,
  title: 'Go Plan',
  price_amount: 30,
  currency: 'USD',
  total_amount: 60 * QUOTA_PER_UNIT,
  quota_reset_period: 'never',
  tiers: [
    { multiplier: 1, price_amount: 30 },
    { multiplier: 3, price_amount: 75 },
  ],
}

describe('subscription group effective cost', () => {
  test('spans every computable tier when several tiers are on sale', () => {
    const cost = getSubscriptionGroupCost({
      creditUsage: 0.6,
      plans: [goPlan],
      quotaPerUnit: QUOTA_PER_UNIT,
    })

    expect(cost.tiers.map((tier) => tier.effectiveRatio)).toEqual([
      expect.closeTo(0.3),
      expect.closeTo(0.25),
    ])
    expect(cost.range?.min).toBeCloseTo(0.25)
    expect(cost.range?.max).toBeCloseTo(0.3)
    expect(cost.own).toBeNull()
  })

  test('collapses the range to one value when a single tier is on sale', () => {
    const cost = getSubscriptionGroupCost({
      creditUsage: 0.6,
      plans: [{ ...goPlan, tiers: [{ multiplier: 1, price_amount: 30 }] }],
      quotaPerUnit: QUOTA_PER_UNIT,
    })

    expect(cost.range?.min).toBeCloseTo(0.3)
    expect(cost.range?.max).toBe(cost.range?.min)
  })

  test('uses the price the viewer paid for their own subscription', () => {
    const cost = getSubscriptionGroupCost({
      creditUsage: 0.6,
      plans: [goPlan],
      quotaPerUnit: QUOTA_PER_UNIT,
      ownSubscriptions: [
        {
          plan_id: 1,
          multiplier: 1,
          price_amount: 27,
          amount_total: 60 * QUOTA_PER_UNIT,
        },
      ],
    })

    expect(cost.own?.planTitle).toBe('Go Plan')
    expect(cost.own?.effectiveRatio).toBeCloseTo(0.27)
  })

  test('falls back to the tier price when the paid price is unknown', () => {
    const cost = getSubscriptionGroupCost({
      creditUsage: 0.6,
      plans: [goPlan],
      quotaPerUnit: QUOTA_PER_UNIT,
      ownSubscriptions: [
        {
          plan_id: 1,
          multiplier: 3,
          price_amount: null,
          amount_total: 180 * QUOTA_PER_UNIT,
        },
      ],
    })

    expect(cost.own?.multiplier).toBe(3)
    expect(cost.own?.effectiveRatio).toBeCloseTo(0.25)
  })

  test('ignores subscriptions of plans bound to another group', () => {
    const cost = getSubscriptionGroupCost({
      creditUsage: 0.6,
      plans: [goPlan],
      quotaPerUnit: QUOTA_PER_UNIT,
      ownSubscriptions: [
        { plan_id: 99, price_amount: 10, amount_total: QUOTA_PER_UNIT },
      ],
    })

    expect(cost.own).toBeNull()
  })

  test('computes nothing for non-USD, resetting or credit-less plans', () => {
    const cost = getSubscriptionGroupCost({
      creditUsage: 0.6,
      plans: [
        { ...goPlan, id: 2, currency: 'CNY' },
        { ...goPlan, id: 3, quota_reset_period: 'monthly' },
        { ...goPlan, id: 4, total_amount: 0 },
      ],
      quotaPerUnit: QUOTA_PER_UNIT,
      ownSubscriptions: [
        { plan_id: 3, price_amount: 30, amount_total: 60 * QUOTA_PER_UNIT },
      ],
    })

    expect(cost.tiers).toEqual([])
    expect(cost.range).toBeNull()
    expect(cost.own).toBeNull()
  })

  test('accepts an empty reset period as a one-time grant', () => {
    const cost = getSubscriptionGroupCost({
      creditUsage: 0.6,
      plans: [{ ...goPlan, quota_reset_period: '' }],
      quotaPerUnit: QUOTA_PER_UNIT,
    })

    expect(cost.tiers).toHaveLength(2)
  })

  test('reports a zero effective cost for a zero credit usage', () => {
    const cost = getSubscriptionGroupCost({
      creditUsage: 0,
      plans: [goPlan],
      quotaPerUnit: QUOTA_PER_UNIT,
    })

    expect(cost.range).toEqual({ min: 0, max: 0 })
  })
})
