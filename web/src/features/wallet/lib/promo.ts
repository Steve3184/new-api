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

import { formatQuota } from '@/lib/format'

import type { PromoMode, PromoQuote, PromoValueType } from '../types'

/** The fields that describe what a promo code gives. */
export interface PromoTerms {
  mode: PromoMode
  value_type: PromoValueType
  percent: number
  fixed_quota: number
  max_quota: number
}

/**
 * The price factor of a percent discount in tenths, as Chinese prices are
 * written: 10% off is 9, 15% off is 8.5.
 */
function discountRate(percent: number): string {
  return String(Number(((100 - percent) / 10).toFixed(2)))
}

/** One line describing what a promo code gives, e.g. "10% off, up to $5". */
export function formatPromoTerms(terms: PromoTerms, t: TFunction): string {
  const percent = Number(terms.percent.toFixed(2))
  const cap = terms.max_quota > 0 ? formatQuota(terms.max_quota) : ''
  if (terms.mode === 'discount') {
    if (terms.value_type === 'fixed') {
      return t('{{amount}} off', { amount: formatQuota(terms.fixed_quota) })
    }
    const rate = discountRate(percent)
    return cap
      ? t('{{percent}}% off, up to {{cap}}', { percent, rate, cap })
      : t('{{percent}}% off', { percent, rate })
  }
  if (terms.value_type === 'fixed') {
    return t('{{amount}} bonus', { amount: formatQuota(terms.fixed_quota) })
  }
  return cap
    ? t('{{percent}}% bonus, up to {{cap}}', { percent, cap })
    : t('{{percent}}% bonus', { percent })
}

/** Whether a payment method takes the applied promo code. */
export function isPromoMethodSupported(
  quote: PromoQuote | null | undefined,
  methodType: string
): boolean {
  if (!quote || quote.mode !== 'discount') return true
  return !quote.unsupported_methods.includes(methodType)
}

/** Whether the quote changes this checkout: applied and allowed for it. */
export function isPromoEffective(
  quote: PromoQuote | null | undefined
): quote is PromoQuote {
  return !!quote && quote.applied && quote.method_supported
}

/** Read a promo code passed in the page address, e.g. ?promo=SPRING10. */
export function readPromoCodeParam(search: string): string {
  const value = new URLSearchParams(search).get('promo') || ''
  return value.trim().toUpperCase()
}
