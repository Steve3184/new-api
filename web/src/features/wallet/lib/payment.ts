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
import { getServerMessage } from '@/lib/server-error-message'

import {
  PAYMENT_TYPES,
  DEFAULT_PRESET_MULTIPLIERS,
  DEFAULT_PAYMENT_TYPE,
  DEFAULT_MIN_TOPUP,
} from '../constants'
import type { PaymentMethod, PresetAmount, TopupInfo } from '../types'

// ============================================================================
// Payment Processing Functions
// ============================================================================

/**
 * Payment endpoints answer errors as {"message": "error", "data": text}. When
 * the response also carries a message_key, this is its translation; callers
 * fall back to the text they already read.
 */
export function getPaymentErrorTranslation(
  response: unknown
): string | undefined {
  if (!response || typeof response !== 'object') return undefined
  const body = response as Record<string, unknown>
  if (typeof body.message_key !== 'string' || !body.message_key) {
    return undefined
  }
  return getServerMessage(body)
}

/**
 * Check if browser is Safari
 */
function isSafariBrowser(): boolean {
  return (
    navigator.userAgent.includes('Safari') &&
    !navigator.userAgent.includes('Chrome')
  )
}

/**
 * Submit payment form (for non-Stripe payments)
 */
export function submitPaymentForm(
  url: string,
  params: Record<string, unknown>
): void {
  const form = document.createElement('form')
  form.action = url
  form.method = 'POST'

  // Don't open in new tab for Safari
  if (!isSafariBrowser()) {
    form.target = '_blank'
  }

  // Add form parameters
  Object.entries(params).forEach(([key, value]) => {
    const input = document.createElement('input')
    input.type = 'hidden'
    input.name = key
    input.value = String(value)
    form.appendChild(input)
  })

  document.body.appendChild(form)
  form.submit()
  document.body.removeChild(form)
}

/**
 * Check if payment method is Stripe
 */
export function isStripePayment(paymentType: string): boolean {
  return paymentType === PAYMENT_TYPES.STRIPE
}

/**
 * Check if payment method is Waffo
 */
export function isWaffoPayment(paymentType: string): boolean {
  return paymentType === PAYMENT_TYPES.WAFFO
}

/**
 * Check if payment method is Waffo Pancake
 *
 * Pancake is a metered-style payment that goes through a dedicated checkout
 * URL flow rather than the generic epay form submission, so it must be
 * special-cased in payment dispatch logic.
 */
export function isWaffoPancakePayment(paymentType: string): boolean {
  return paymentType === PAYMENT_TYPES.WAFFO_PANCAKE
}

export function isMoneroPayment(paymentType: string): boolean {
  return paymentType === PAYMENT_TYPES.MONERO
}

export function isNowPaymentsPayment(paymentType: string): boolean {
  return paymentType === PAYMENT_TYPES.NOWPAYMENTS
}

export function getPaymentMethodKey(method: PaymentMethod): string {
  return JSON.stringify([method.gateway ?? 'builtin', method.type])
}

/**
 * Adds the configured NOWPayments gateway to the same payment-method grid as
 * the regular Epay methods. The gateway may also be present in legacy
 * `pay_methods`, so avoid rendering a duplicate button.
 */
export function getTopupPaymentMethods(
  topupInfo: TopupInfo | null,
  enableNowPayments: boolean,
  nowPaymentsCurrencies: string[] = []
): PaymentMethod[] {
  const methods = (
    Array.isArray(topupInfo?.pay_methods) ? topupInfo.pay_methods : []
  ).filter(
    (method) =>
      method.type !== PAYMENT_TYPES.NOWPAYMENTS ||
      (enableNowPayments && nowPaymentsCurrencies.length > 0)
  )
  if (
    enableNowPayments &&
    nowPaymentsCurrencies.length > 0 &&
    !methods.some((method) => method.type === PAYMENT_TYPES.NOWPAYMENTS)
  ) {
    methods.push({ name: 'NOWPayments', type: PAYMENT_TYPES.NOWPAYMENTS })
  }
  return methods
}

export interface PaymentProcessors {
  regular: (
    topupAmount: number,
    paymentType: string,
    epayGateway?: string,
    promoCode?: string
  ) => Promise<boolean>
  waffo: (
    topupAmount: number,
    payMethodIndex: number,
    promoCode?: string
  ) => Promise<boolean>
  waffoPancake: (topupAmount: number, promoCode?: string) => Promise<boolean>
}

/**
 * Start the payment of the selected method. promoCode is sent only when the
 * method takes the applied code; otherwise the order goes ahead without it.
 */
export async function dispatchSelectedPayment(
  paymentMethod: PaymentMethod,
  topupAmount: number,
  waffoMethodIndex: number | null,
  processors: PaymentProcessors,
  promoCode?: string
): Promise<boolean> {
  if (isWaffoPayment(paymentMethod.type)) {
    if (waffoMethodIndex === null) {
      return false
    }
    return processors.waffo(topupAmount, waffoMethodIndex, promoCode)
  }

  if (isWaffoPancakePayment(paymentMethod.type)) {
    return processors.waffoPancake(topupAmount, promoCode)
  }

  return processors.regular(
    topupAmount,
    paymentMethod.type,
    paymentMethod.gateway,
    promoCode
  )
}

/**
 * Get default payment type from topup info
 */
export function getDefaultPaymentType(topupInfo: TopupInfo | null): string {
  if (!topupInfo) {
    return DEFAULT_PAYMENT_TYPE
  }

  // Return first available payment method or default
  if (topupInfo.pay_methods?.length > 0) {
    return topupInfo.pay_methods[0].type
  }

  if (topupInfo.enable_stripe_topup) {
    return PAYMENT_TYPES.STRIPE
  }

  if (topupInfo.enable_waffo_topup) {
    return PAYMENT_TYPES.WAFFO
  }

  if (topupInfo.enable_waffo_pancake_topup) {
    return PAYMENT_TYPES.WAFFO_PANCAKE
  }

  if (topupInfo.enable_nowpayments_topup) {
    return PAYMENT_TYPES.NOWPAYMENTS
  }

  return DEFAULT_PAYMENT_TYPE
}

/**
 * Get minimum topup amount from topup info
 */
export function getMinTopupAmount(topupInfo: TopupInfo | null): number {
  if (!topupInfo) {
    return DEFAULT_MIN_TOPUP
  }

  if (topupInfo.enable_online_topup) {
    return topupInfo.min_topup
  }

  if (topupInfo.enable_stripe_topup) {
    return topupInfo.stripe_min_topup
  }

  if (topupInfo.enable_waffo_topup) {
    return topupInfo.waffo_min_topup || DEFAULT_MIN_TOPUP
  }

  if (topupInfo.enable_waffo_pancake_topup) {
    return topupInfo.waffo_pancake_min_topup || DEFAULT_MIN_TOPUP
  }

  if (topupInfo.enable_monero_topup) {
    return topupInfo.min_topup || DEFAULT_MIN_TOPUP
  }

  if (topupInfo.enable_nowpayments_topup) {
    return (
      topupInfo.nowpayments_min_topup ||
      topupInfo.min_topup ||
      DEFAULT_MIN_TOPUP
    )
  }

  return DEFAULT_MIN_TOPUP
}

/**
 * Get the minimum purchase amount for one payment method. Redemption code
 * purchases use the same method-level limits as wallet top-ups, but apply the
 * limit to the whole order (denomination multiplied by quantity).
 */
export function getPaymentMethodMinTopup(
  method: PaymentMethod,
  topupInfo: TopupInfo | null
): number {
  let fallback = topupInfo?.min_topup || DEFAULT_MIN_TOPUP

  switch (method.type) {
    case PAYMENT_TYPES.STRIPE:
      fallback = topupInfo?.stripe_min_topup || fallback
      break
    case PAYMENT_TYPES.WAFFO:
      fallback = topupInfo?.waffo_min_topup || fallback
      break
    case PAYMENT_TYPES.WAFFO_PANCAKE:
      fallback = topupInfo?.waffo_pancake_min_topup || fallback
      break
    case PAYMENT_TYPES.MONERO:
      fallback = topupInfo?.min_topup || fallback
      break
    case PAYMENT_TYPES.NOWPAYMENTS:
      fallback =
        topupInfo?.nowpayments_min_topup || topupInfo?.min_topup || fallback
      break
    default:
      break
  }

  const configured = Number(method.min_topup)
  if (Number.isFinite(configured) && configured > fallback) {
    fallback = configured
  }

  return Math.max(DEFAULT_MIN_TOPUP, fallback)
}

/**
 * Generate preset amounts based on minimum topup
 */
export function generatePresetAmounts(minAmount: number): PresetAmount[] {
  return DEFAULT_PRESET_MULTIPLIERS.map((multiplier) => ({
    value: minAmount * multiplier,
  }))
}

/**
 * Merge custom preset amounts with discounts
 */
export function mergePresetAmounts(
  amountOptions: number[],
  discounts: Record<number, number>
): PresetAmount[] {
  if (!amountOptions || amountOptions.length === 0) {
    return []
  }

  return amountOptions.map((amount) => ({
    value: amount,
    discount: discounts[amount] || 1.0,
  }))
}
