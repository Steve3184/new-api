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
import type { TFunction } from 'i18next'
import { describe, expect, it } from 'vitest'

import type { PromoCode } from '../../types'
import {
  PROMO_FORM_DEFAULT_VALUES,
  generatePromoCode,
  getPromoDisplayStatus,
  getPromoFormSchema,
  promoFormToPayload,
  promoToFormValues,
  type PromoFormValues,
} from '../promo-form'

const t = ((key: string) => key) as unknown as TFunction
const schema = getPromoFormSchema(t)

function issues(values: Partial<PromoFormValues>): Record<string, string> {
  const result = schema.safeParse({
    ...PROMO_FORM_DEFAULT_VALUES,
    code: 'SPRING10',
    ...values,
  })
  if (result.success) return {}
  return Object.fromEntries(
    result.error.issues.map((issue) => [issue.path.join('.'), issue.message])
  )
}

describe('promo code form validation', () => {
  it('accepts a percent discount for top-ups', () => {
    expect(issues({})).toEqual({})
  })

  it('rejects codes outside 4-32 letters, digits, _ or -', () => {
    expect(issues({ code: 'AB' }).code).toBe('Use 4-32 letters, digits, _ or -')
    expect(issues({ code: 'SPRING 10' }).code).toBeDefined()
  })

  it('caps a discount below 100 percent but lets a bonus go to 1000', () => {
    expect(issues({ percent: 100 }).percent).toBe(
      'Enter a percentage between 0 and 100'
    )
    expect(issues({ mode: 'bonus', percent: 300 })).toEqual({})
    expect(issues({ mode: 'bonus', percent: 1001 }).percent).toBe(
      'Enter a percentage between 0 and 1000'
    )
  })

  it('requires a fixed discount to sit below its minimum order', () => {
    expect(
      issues({ value_type: 'fixed', fixed_amount: 5, min_order_amount: 5 })
        .min_order_amount
    ).toBe(
      'The minimum order of a fixed discount must be greater than the discount'
    )
    expect(
      issues({ value_type: 'fixed', fixed_amount: 5, min_order_amount: 20 })
    ).toEqual({})
    expect(
      issues({ mode: 'bonus', value_type: 'fixed', fixed_amount: 5 })
    ).toEqual({})
  })

  it('requires an order type and an end after the start', () => {
    expect(
      issues({ scope_topup: false, scope_subscription: false }).scope_topup
    ).toBe('Choose at least one order type for the promo code')
    expect(
      issues({
        starts_at: new Date('2027-01-02T00:00:00Z'),
        ends_at: new Date('2027-01-01T00:00:00Z'),
      }).ends_at
    ).toBe('The end time must be later than the start time')
  })
})

describe('promo code payload', () => {
  it('sends upper-case codes and drops plan limits without subscriptions', () => {
    const payload = promoFormToPayload({
      ...PROMO_FORM_DEFAULT_VALUES,
      code: ' spring10 ',
      plan_ids: [3],
      scope_subscription: false,
    })
    expect(payload.code).toBe('SPRING10')
    expect(payload.scopes).toBe('topup')
    expect(payload.plan_ids).toBe('')
    expect(payload.fixed_quota).toBe(0)
  })

  it('round-trips a stored code through the form', () => {
    const stored: PromoCode = {
      id: 1,
      code: 'GIFT',
      name: 'Gift',
      status: 2,
      mode: 'bonus',
      value_type: 'percent',
      percent: 20,
      fixed_quota: 0,
      max_quota: 0,
      min_order_quota: 0,
      scopes: 'subscription,topup',
      plan_ids: '3,4',
      allowed_groups: 'vip',
      new_payer_only: true,
      stack_with_amount_discount: true,
      total_limit: 50,
      per_user_limit: 0,
      used_count: 7,
      starts_at: 0,
      ends_at: 1_900_000_000,
      created_at: 0,
      updated_at: 0,
    }
    const values = promoToFormValues(stored)
    expect(values).toMatchObject({
      enabled: false,
      scope_topup: true,
      scope_subscription: true,
      plan_ids: [3, 4],
    })
    expect(promoFormToPayload(values)).toMatchObject({
      code: 'GIFT',
      status: 2,
      scopes: 'topup,subscription',
      plan_ids: '3,4',
      ends_at: 1_900_000_000,
    })
  })
})

describe('promo code status and codes', () => {
  const base = {
    status: 1,
    starts_at: 0,
    ends_at: 0,
    total_limit: 0,
    used_count: 0,
  } as PromoCode

  it('derives the state an admin sees', () => {
    expect(getPromoDisplayStatus(base, 100)).toBe('enabled')
    expect(getPromoDisplayStatus({ ...base, status: 2 }, 100)).toBe('disabled')
    expect(getPromoDisplayStatus({ ...base, starts_at: 200 }, 100)).toBe(
      'not_started'
    )
    expect(getPromoDisplayStatus({ ...base, ends_at: 50 }, 100)).toBe('expired')
    expect(
      getPromoDisplayStatus({ ...base, total_limit: 3, used_count: 3 }, 100)
    ).toBe('exhausted')
  })

  it('generates codes the backend accepts', () => {
    expect(generatePromoCode()).toMatch(/^[A-Z0-9]{8}$/)
  })
})
