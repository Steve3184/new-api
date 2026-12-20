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
import { api } from '@/lib/api'

import type {
  RedemptionRequest,
  PaymentRequest,
  AmountRequest,
  AffiliateTransferRequest,
  ApiResponse,
  TopupInfoResponse,
  RedemptionResponse,
  AmountResponse,
  PaymentResponse,
  StripePaymentResponse,
  AffiliateCodeResponse,
  AffiliateTransferResponse,
  BillingHistoryResponse,
  CompleteOrderRequest,
  ResumePayment,
  CreemPaymentRequest,
  CreemPaymentResponse,
  WaffoPaymentRequest,
  WaffoPaymentResponse,
  WaffoPancakePaymentRequest,
  WaffoPancakePaymentResponse,
  MoneroPaymentResponse,
  MoneroPaymentStatusResponse,
  NowPaymentsEstimateResponse,
  NowPaymentsPaymentResponse,
  NowPaymentsPaymentStatusResponse,
  RedemptionPurchaseAmountResponse,
  RedemptionPurchaseRequest,
  RedemptionPurchaseResponse,
  UserRedemptionsResponse,
  PromoQuoteRequest,
  PromoQuoteResponse,
} from './types'

// ============================================================================
// Wallet API Functions
// ============================================================================

/**
 * Check if API response is successful
 */
export function isApiSuccess(response: ApiResponse): boolean {
  return response.success === true || response.message === 'success'
}

/**
 * Get topup configuration info
 */
export async function getTopupInfo(): Promise<TopupInfoResponse> {
  const res = await api.get('/api/user/topup/info')
  return res.data
}

/**
 * Redeem a topup code
 */
export async function redeemTopupCode(
  request: RedemptionRequest,
  captchaToken?: string,
  captchaParamName: string = 'turnstile'
): Promise<RedemptionResponse> {
  const url = captchaToken
    ? `/api/user/topup?${captchaParamName}=${encodeURIComponent(captchaToken)}`
    : '/api/user/topup'
  const res = await api.post(url, request)
  return res.data
}

/**
 * Calculate payment amount for regular payment
 */
export async function calculateAmount(
  request: AmountRequest
): Promise<AmountResponse> {
  const res = await api.post('/api/user/amount', request, {
    skipBusinessError: true,
  } as Record<string, unknown>)
  return res.data
}

/**
 * Calculate payment amount for Stripe payment
 */
export async function calculateStripeAmount(
  request: AmountRequest
): Promise<AmountResponse> {
  const res = await api.post('/api/user/stripe/amount', request, {
    skipBusinessError: true,
  } as Record<string, unknown>)
  return res.data
}

/**
 * Calculate payment amount for Waffo payment
 */
export async function calculateWaffoAmount(
  request: AmountRequest
): Promise<AmountResponse> {
  const res = await api.post('/api/user/waffo/amount', request, {
    skipBusinessError: true,
  } as Record<string, unknown>)
  return res.data
}

/**
 * Request regular payment
 */
export async function requestPayment(
  request: PaymentRequest
): Promise<PaymentResponse> {
  const res = await api.post('/api/user/pay', request, {
    skipBusinessError: true,
  } as Record<string, unknown>)
  return {
    ...res.data,
    url: res.data.url || (res as unknown as { url?: string }).url,
  }
}

/**
 * Request Stripe payment
 */
export async function requestStripePayment(
  request: PaymentRequest
): Promise<StripePaymentResponse> {
  const res = await api.post('/api/user/stripe/pay', request, {
    skipBusinessError: true,
  } as Record<string, unknown>)
  return res.data
}

/**
 * Request Creem payment
 */
export async function requestCreemPayment(
  request: CreemPaymentRequest
): Promise<CreemPaymentResponse> {
  const res = await api.post('/api/user/creem/pay', request, {
    skipBusinessError: true,
  } as Record<string, unknown>)
  return res.data
}

/**
 * Request Waffo payment
 */
export async function requestWaffoPayment(
  request: WaffoPaymentRequest
): Promise<WaffoPaymentResponse> {
  const res = await api.post('/api/user/waffo/pay', request, {
    skipBusinessError: true,
  } as Record<string, unknown>)
  return res.data
}

/**
 * Calculate payment amount for Waffo Pancake payment
 */
export async function calculateWaffoPancakeAmount(
  request: AmountRequest
): Promise<AmountResponse> {
  const res = await api.post('/api/user/waffo-pancake/amount', request, {
    skipBusinessError: true,
  } as Record<string, unknown>)
  return res.data
}

/**
 * Request Waffo Pancake payment
 */
export async function requestWaffoPancakePayment(
  request: WaffoPancakePaymentRequest
): Promise<WaffoPancakePaymentResponse> {
  const res = await api.post('/api/user/waffo-pancake/pay', request, {
    skipBusinessError: true,
  } as Record<string, unknown>)
  return res.data
}

export async function requestMoneroPayment(
  amount: number,
  promoCode?: string
): Promise<MoneroPaymentResponse> {
  const res = await api.post(
    '/api/user/monero/pay',
    { amount, promo_code: promoCode },
    { skipBusinessError: true } as Record<string, unknown>
  )
  return res.data
}

/**
 * Check a promo code against the order about to be placed
 */
export async function quotePromoCode(
  request: PromoQuoteRequest
): Promise<PromoQuoteResponse> {
  const res = await api.post('/api/user/promo/quote', request, {
    skipBusinessError: true,
  } as Record<string, unknown>)
  return res.data
}

export async function calculateMoneroAmount(
  request: AmountRequest
): Promise<AmountResponse> {
  const res = await api.post(
    '/api/user/monero/amount',
    { amount: request.amount },
    { skipBusinessError: true } as Record<string, unknown>
  )
  return res.data
}

export async function calculateNowPaymentsAmount(
  request: AmountRequest
): Promise<AmountResponse> {
  const res = await api.post(
    '/api/user/nowpayments/amount',
    { amount: request.amount },
    { skipBusinessError: true } as Record<string, unknown>
  )
  return res.data
}

export async function estimateNowPaymentsPayAmount(
  priceAmount: string,
  payCurrency: string
): Promise<NowPaymentsEstimateResponse> {
  const res = await api.post(
    '/api/user/nowpayments/estimate',
    { price_amount: priceAmount, pay_currency: payCurrency },
    { skipBusinessError: true } as Record<string, unknown>
  )
  return res.data
}

export async function getMoneroPaymentStatus(
  address: string
): Promise<MoneroPaymentStatusResponse> {
  const res = await api.get(
    `/api/user/monero/payment?address=${encodeURIComponent(address)}`,
    {
      skipBusinessError: true,
    } as Record<string, unknown>
  )
  return res.data
}

export async function requestNowPaymentsPayment(
  amount: number,
  payCurrency: string,
  promoCode?: string
): Promise<NowPaymentsPaymentResponse> {
  const res = await api.post(
    '/api/user/nowpayments/pay',
    { amount, pay_currency: payCurrency, promo_code: promoCode },
    { skipBusinessError: true } as Record<string, unknown>
  )
  return res.data
}

export async function getNowPaymentsPaymentStatus(
  paymentId: string
): Promise<NowPaymentsPaymentStatusResponse> {
  const res = await api.get(
    `/api/user/nowpayments/payment?id=${encodeURIComponent(paymentId)}`,
    { skipBusinessError: true } as Record<string, unknown>
  )
  return res.data
}

export async function calculateRedemptionPurchaseAmount(
  request: RedemptionPurchaseRequest
): Promise<RedemptionPurchaseAmountResponse> {
  const res = await api.post('/api/user/redemption/purchase/amount', request, {
    skipBusinessError: true,
  } as Record<string, unknown>)
  return res.data
}

export async function requestRedemptionPurchase(
  request: RedemptionPurchaseRequest
): Promise<RedemptionPurchaseResponse> {
  const res = await api.post('/api/user/redemption/purchase', request, {
    skipBusinessError: true,
  } as Record<string, unknown>)
  return res.data
}

export async function getUserRedemptions(
  page = 1,
  pageSize = 20
): Promise<UserRedemptionsResponse> {
  const res = await api.get(
    `/api/user/redemption/self?p=${page}&page_size=${pageSize}`
  )
  return res.data
}

export async function refundUserRedemption(
  id: number
): Promise<ApiResponse<{ quota: number }>> {
  const res = await api.post(`/api/user/redemption/${id}/refund`)
  return res.data
}

/**
 * Get affiliate code
 */
export async function getAffiliateCode(): Promise<AffiliateCodeResponse> {
  const res = await api.get('/api/user/aff')
  return res.data
}

/**
 * Transfer affiliate quota to balance
 */
export async function transferAffiliateQuota(
  request: AffiliateTransferRequest
): Promise<AffiliateTransferResponse> {
  const res = await api.post('/api/user/aff_transfer', request)
  return res.data
}

/**
 * Get billing history for current user
 */
export async function getUserBillingHistory(
  page: number,
  pageSize: number,
  keyword?: string
): Promise<ApiResponse<BillingHistoryResponse>> {
  const params = new URLSearchParams({
    p: page.toString(),
    page_size: pageSize.toString(),
  })
  if (keyword) {
    params.append('keyword', keyword)
  }
  const res = await api.get(`/api/user/topup/self?${params.toString()}`)
  return res.data
}

/**
 * Get billing history for all users (admin only)
 */
export async function getAllBillingHistory(
  page: number,
  pageSize: number,
  keyword?: string
): Promise<ApiResponse<BillingHistoryResponse>> {
  const params = new URLSearchParams({
    p: page.toString(),
    page_size: pageSize.toString(),
  })
  if (keyword) {
    params.append('keyword', keyword)
  }
  const res = await api.get(`/api/user/topup?${params.toString()}`)
  return res.data
}

/**
 * Complete a pending order (admin only)
 */
export async function completeOrder(
  request: CompleteOrderRequest
): Promise<ApiResponse> {
  const res = await api.post('/api/user/topup/complete', request)
  return res.data
}

/**
 * Fetch what is needed to continue paying a pending order
 */
export async function resumeTopupPayment(
  tradeNo: string
): Promise<ApiResponse<ResumePayment>> {
  const res = await api.get(
    `/api/user/topup/resume?trade_no=${encodeURIComponent(tradeNo)}`
  )
  return res.data
}
