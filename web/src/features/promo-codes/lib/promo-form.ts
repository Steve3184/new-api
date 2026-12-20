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
import { z } from 'zod'

import { parseQuotaFromDollars, quotaUnitsToEditableAmount } from '@/lib/format'

import type { PromoCode, PromoCodePayload, PromoDisplayStatus } from '../types'

export const PROMO_STATUS = { ENABLED: 1, DISABLED: 2 } as const

/** Letters and digits that cannot be mistaken for one another. */
const CODE_ALPHABET = 'ABCDEFGHJKLMNPQRSTUVWXYZ23456789'

/** A random code of length characters, for codes the admin does not name. */
export function generatePromoCode(length = 8): string {
  const values = new Uint32Array(length)
  crypto.getRandomValues(values)
  return Array.from(
    values,
    (value) => CODE_ALPHABET[value % CODE_ALPHABET.length]
  ).join('')
}

export function getPromoDisplayStatus(
  promo: PromoCode,
  now = Date.now() / 1000
): PromoDisplayStatus {
  if (promo.status !== PROMO_STATUS.ENABLED) return 'disabled'
  if (promo.starts_at > 0 && promo.starts_at > now) return 'not_started'
  if (promo.ends_at > 0 && promo.ends_at <= now) return 'expired'
  if (promo.total_limit > 0 && promo.used_count >= promo.total_limit) {
    return 'exhausted'
  }
  return 'enabled'
}

export function getPromoFormSchema(t: TFunction) {
  return z
    .object({
      code: z
        .string()
        .trim()
        .regex(/^[A-Za-z0-9_-]{4,32}$/, t('Use 4-32 letters, digits, _ or -')),
      name: z.string().max(64, t('Name cannot exceed 64 characters')),
      enabled: z.boolean(),
      mode: z.enum(['discount', 'bonus']),
      value_type: z.enum(['percent', 'fixed']),
      percent: z.number(),
      fixed_amount: z.number(),
      max_amount: z.number().min(0),
      min_order_amount: z.number().min(0),
      scope_topup: z.boolean(),
      scope_subscription: z.boolean(),
      plan_ids: z.array(z.number().int().positive()),
      allowed_groups: z.string(),
      new_payer_only: z.boolean(),
      stack_with_amount_discount: z.boolean(),
      total_limit: z.number().int().min(0),
      per_user_limit: z.number().int().min(0),
      starts_at: z.date().nullable(),
      ends_at: z.date().nullable(),
    })
    .superRefine((values, ctx) => {
      if (values.value_type === 'percent') {
        const max = values.mode === 'discount' ? 100 : 1000
        const valid =
          values.percent > 0 &&
          values.percent <= max &&
          !(values.mode === 'discount' && values.percent >= 100)
        if (!valid) {
          ctx.addIssue({
            code: 'custom',
            path: ['percent'],
            message:
              values.mode === 'discount'
                ? t('Enter a percentage between 0 and 100')
                : t('Enter a percentage between 0 and 1000'),
          })
        }
      } else if (!(values.fixed_amount > 0)) {
        ctx.addIssue({
          code: 'custom',
          path: ['fixed_amount'],
          message: t('Enter an amount greater than 0'),
        })
      } else if (
        values.mode === 'discount' &&
        values.min_order_amount <= values.fixed_amount
      ) {
        ctx.addIssue({
          code: 'custom',
          path: ['min_order_amount'],
          message: t(
            'The minimum order of a fixed discount must be greater than the discount'
          ),
        })
      }
      if (!values.scope_topup && !values.scope_subscription) {
        ctx.addIssue({
          code: 'custom',
          path: ['scope_topup'],
          message: t('Choose at least one order type for the promo code'),
        })
      }
      if (
        values.starts_at &&
        values.ends_at &&
        values.ends_at.getTime() <= values.starts_at.getTime()
      ) {
        ctx.addIssue({
          code: 'custom',
          path: ['ends_at'],
          message: t('The end time must be later than the start time'),
        })
      }
    })
}

export type PromoFormValues = z.infer<ReturnType<typeof getPromoFormSchema>>

export const PROMO_FORM_DEFAULT_VALUES: PromoFormValues = {
  code: '',
  name: '',
  enabled: true,
  mode: 'discount',
  value_type: 'percent',
  percent: 10,
  fixed_amount: 0,
  max_amount: 0,
  min_order_amount: 0,
  scope_topup: true,
  scope_subscription: false,
  plan_ids: [],
  allowed_groups: '',
  new_payer_only: false,
  stack_with_amount_discount: false,
  total_limit: 0,
  per_user_limit: 1,
  starts_at: null,
  ends_at: null,
}

function toUnix(date: Date | null): number {
  return date ? Math.floor(date.getTime() / 1000) : 0
}

function fromUnix(seconds: number): Date | null {
  return seconds > 0 ? new Date(seconds * 1000) : null
}

/** Convert the form, which edits amounts in display currency, to the API. */
export function promoFormToPayload(values: PromoFormValues): PromoCodePayload {
  const scopes = [
    values.scope_topup ? 'topup' : '',
    values.scope_subscription ? 'subscription' : '',
  ].filter(Boolean)
  const percent = values.value_type === 'percent'
  return {
    code: values.code.trim().toUpperCase(),
    name: values.name.trim(),
    status: values.enabled ? PROMO_STATUS.ENABLED : PROMO_STATUS.DISABLED,
    mode: values.mode,
    value_type: values.value_type,
    percent: percent ? values.percent : 0,
    fixed_quota: percent ? 0 : parseQuotaFromDollars(values.fixed_amount),
    max_quota: percent ? parseQuotaFromDollars(values.max_amount) : 0,
    min_order_quota: parseQuotaFromDollars(values.min_order_amount),
    scopes: scopes.join(','),
    plan_ids: values.scope_subscription ? values.plan_ids.join(',') : '',
    allowed_groups: values.allowed_groups,
    new_payer_only: values.new_payer_only,
    stack_with_amount_discount: values.stack_with_amount_discount,
    total_limit: values.total_limit,
    per_user_limit: values.per_user_limit,
    starts_at: toUnix(values.starts_at),
    ends_at: toUnix(values.ends_at),
  }
}

export function promoToFormValues(promo: PromoCode): PromoFormValues {
  const scopes = promo.scopes.split(',')
  return {
    code: promo.code,
    name: promo.name,
    enabled: promo.status === PROMO_STATUS.ENABLED,
    mode: promo.mode,
    value_type: promo.value_type,
    percent: promo.percent,
    fixed_amount: quotaUnitsToEditableAmount(promo.fixed_quota),
    max_amount: quotaUnitsToEditableAmount(promo.max_quota),
    min_order_amount: quotaUnitsToEditableAmount(promo.min_order_quota),
    scope_topup: scopes.includes('topup'),
    scope_subscription: scopes.includes('subscription'),
    plan_ids: promo.plan_ids
      .split(',')
      .map(Number)
      .filter((id) => Number.isInteger(id) && id > 0),
    allowed_groups: promo.allowed_groups,
    new_payer_only: promo.new_payer_only,
    stack_with_amount_discount: promo.stack_with_amount_discount,
    total_limit: promo.total_limit,
    per_user_limit: promo.per_user_limit,
    starts_at: fromUnix(promo.starts_at),
    ends_at: fromUnix(promo.ends_at),
  }
}
