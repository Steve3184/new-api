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
// ============================================================================
// Wallet Type Definitions
// ============================================================================

/**
 * Generic API response
 */
export interface ApiResponse<T = unknown> {
  success?: boolean
  message?: string
  data?: T
}

/**
 * Standard API response types
 */
export type TopupInfoResponse = ApiResponse<TopupInfo>
export type RedemptionResponse = ApiResponse<
  | number
  | {
      subscription_plan_id: number
      subscription_plan_title: string
      subscription_renewed?: boolean
      subscription_end_time?: number
    }
>
export type AmountResponse = ApiResponse<string>
export type PaymentResponse = ApiResponse<Record<string, unknown>> & {
  url?: string
}
export type StripePaymentResponse = ApiResponse<{ pay_link: string }>
export type AffiliateCodeResponse = ApiResponse<string>
export type AffiliateTransferResponse = ApiResponse
export type CreemPaymentResponse = ApiResponse<{ checkout_url: string }>
export type WaffoPaymentResponse = ApiResponse<
  { payment_url?: string } | string
>
export type WaffoPancakePaymentResponse = ApiResponse<
  | {
      checkout_url?: string
      session_id?: string
      expires_at?: number | string
      order_id?: string
      // Self-service session token + expiry — surfaced by the backend so
      // future flows (refund / cancel from new-api's own UI) can use them
      // without re-issuing checkout. Not consumed by the current handler.
      token?: string
      token_expires_at?: number | string
    }
  | string
>
export type MoneroPaymentResponse = ApiResponse<MoneroInvoice>
export type MoneroPaymentStatusResponse = ApiResponse<MoneroPaymentStatus>
export type NowPaymentsPaymentResponse = ApiResponse<NowPaymentsInvoice>
/** NOWPayments' current estimate of a USD price in the chosen coin. */
export interface NowPaymentsEstimate {
  pay_amount: string
  pay_currency: string
}
export type NowPaymentsEstimateResponse = ApiResponse<NowPaymentsEstimate>
export type NowPaymentsPaymentStatusResponse =
  ApiResponse<NowPaymentsPaymentStatus>

export type RedemptionPurchaseAmountResponse = ApiResponse<string>
export type RedemptionPurchaseResponse = ApiResponse<unknown> & {
  url?: string
}

export interface RedemptionPurchaseRequest {
  unit_amount: number
  quantity: number
  payment_method: string
  pay_method_index?: number
  pay_currency?: string
  epay_gateway?: string
}

export interface UserRedemption {
  id: number
  user_id: number
  owner_id: number
  name: string
  key: string
  status: number
  quota: number
  purchase_amount: number
  purchase_trade_no: string
  created_time: number
  redeemed_time: number
  expired_time: number
  refunded_time: number
  used_user_id: number
}

export interface UserRedemptionPage {
  items: UserRedemption[]
  total: number
  page: number
  page_size: number
}

export type UserRedemptionsResponse = ApiResponse<UserRedemptionPage>

export interface MoneroInvoice {
  address: string
  quota_amount: number
  amount_xmr: string
  amount_atomic: string
  quote_usd: string
  usd_per_xmr: string
  network: 'mainnet' | 'testnet' | 'stagenet'
  confirmations: number
  expires_at: number
}

export interface MoneroPaymentStatus {
  status: 'pending' | 'success' | 'expired'
  transaction_detected: boolean
  confirmations: number
  required_confirmations: number
}

export interface NowPaymentsInvoice {
  payment_id: string
  order_id: string
  pay_address: string
  payin_extra_id?: string
  pay_amount: string
  pay_currency: string
  price_amount: string
  price_currency: string
  status: string
  expires_at: number
}

export interface NowPaymentsPaymentStatus {
  payment_id: string
  order_id: string
  status: 'pending' | 'success' | 'expired' | 'failed'
  pay_currency: string
  pay_amount: string
  pay_address: string
  payin_extra_id?: string
  expires_at: number
}

/**
 * Creem product configuration
 */
export interface CreemProduct {
  /** Product display name */
  name: string
  /** Creem product ID */
  productId: string
  /** Product price */
  price: number
  /** Quota amount to credit */
  quota: number
  /** Currency (USD or EUR) */
  currency: 'USD' | 'EUR'
}

/**
 * Creem payment request
 */
export interface CreemPaymentRequest {
  /** Creem product ID */
  product_id: string
  /** Payment method identifier */
  payment_method: 'creem'
  /** Bonus promo code applied at checkout */
  promo_code?: string
}

/**
 * Payment method configuration
 */
export interface PaymentMethod {
  /** Display name of payment method */
  name: string
  /** Payment method type identifier */
  type: string
  /** Legacy optional color for UI display */
  color?: string
  /** Minimum topup amount for this payment method */
  min_topup?: number
  /** Optional react-icons component name or safe icon URL */
  icon?: string
  /** Epay gateway identifier for this method */
  gateway?: string
  /** Fixed fee charged to the payer in the configured payment currency */
  fee?: number
  /** Percentage fee charged to the payer */
  fee_rate?: number
  /** "true" when tax is added on top of the price at checkout */
  price_excludes_tax?: string
}

/**
 * Waffo payment method configuration
 */
export interface WaffoPayMethod {
  /** Display name of payment method */
  name: string
  /** Optional icon path */
  icon?: string
  /** Waffo pay method type */
  payMethodType?: string
  /** Waffo pay method name */
  payMethodName?: string
}

/**
 * Topup configuration information
 */
export interface TopupInfo {
  /** Whether online topup is enabled */
  enable_online_topup: boolean
  /** Whether Stripe topup is enabled */
  enable_stripe_topup: boolean
  /** Available payment methods */
  pay_methods: PaymentMethod[]
  /** Minimum topup amount for online topup */
  min_topup: number
  /** Minimum topup amount for Stripe */
  stripe_min_topup: number
  /** Preset amount options */
  amount_options: number[]
  /** Discount rates by amount */
  discount: Record<number, number>
  /** Optional topup link for purchasing codes */
  topup_link?: string
  /** Whether Creem topup is enabled */
  enable_creem_topup?: boolean
  /** Available Creem products */
  creem_products?: CreemProduct[]
  /** Whether Waffo topup is enabled */
  enable_waffo_topup?: boolean
  /** Available Waffo payment methods */
  waffo_pay_methods?: WaffoPayMethod[]
  /** Minimum topup amount for Waffo */
  waffo_min_topup?: number
  /** Whether Waffo Pancake topup is enabled */
  enable_waffo_pancake_topup?: boolean
  /** Whether Monero wallet-RPC topups are available */
  enable_monero_topup?: boolean
  /** Whether NOWPayments cryptocurrency topups are available */
  enable_nowpayments_topup?: boolean
  /** Administrator-enabled NOWPayments currency codes */
  nowpayments_pay_currencies?: string[]
  /** Minimum top-up amount for NOWPayments */
  nowpayments_min_topup?: number
  /** Minimum topup amount for Waffo Pancake */
  waffo_pancake_min_topup?: number
  /** Whether redemption code usage is enabled */
  enable_redemption?: boolean
  /** Whether users may purchase redemption codes */
  enable_redemption_purchase?: boolean
  /** Payment method types allowed for redemption purchases */
  redemption_purchase_methods?: string[]
  /** Whether compliance confirmation has been completed */
  payment_compliance_confirmed?: boolean
  /** Current compliance terms version */
  payment_compliance_terms_version?: string
  /** Optional markdown announcement shown on the topup page */
  payment_announcement?: string
}

/**
 * Preset amount option with optional discount
 */
export interface PresetAmount {
  /** Preset amount value */
  value: number
  /** Optional discount rate (0-1) */
  discount?: number
}

/**
 * Redemption code request
 */
export interface RedemptionRequest {
  /** Redemption code key */
  key: string
}

/**
 * Payment request parameters
 */
export interface PaymentRequest {
  /** Topup amount */
  amount: number
  /** Payment method identifier */
  payment_method: string
  /** Epay gateway identifier for methods shared by multiple providers */
  epay_gateway?: string
  /** Promo code applied at checkout */
  promo_code?: string
}

/**
 * Waffo payment request parameters
 */
export interface WaffoPaymentRequest {
  /** Topup amount */
  amount: number
  /** Optional server-side Waffo payment method index */
  pay_method_index?: number
  /** Promo code applied at checkout */
  promo_code?: string
}

/**
 * Waffo Pancake payment request parameters
 */
export interface WaffoPancakePaymentRequest {
  /** Topup amount */
  amount: number
  /** Promo code applied at checkout */
  promo_code?: string
}

export type PromoMode = 'discount' | 'bonus'
export type PromoValueType = 'percent' | 'fixed'
export type PromoScope = 'topup' | 'subscription'

/** A web console message the backend sends as an English locale key. */
export interface ServerMessage {
  key: string
  params?: Record<string, unknown>
}

/** The order a promo code is checked against, without the code itself. */
export interface PromoCheckoutContext {
  scope: PromoScope
  amount?: number
  payment_method?: string
  epay_gateway?: string
  product_id?: string
  plan_id?: number
  multiplier?: number
  renew_subscription_id?: number
}

export interface PromoQuoteRequest extends PromoCheckoutContext {
  code: string
}

/** What a promo code does to one checkout; quota fields are quota units. */
export interface PromoQuote {
  code: string
  name: string
  mode: PromoMode
  value_type: PromoValueType
  percent: number
  fixed_quota: number
  max_quota: number
  min_order_quota: number
  stack_with_amount_discount: boolean
  /** False when the amount discount is the better deal. */
  applied: boolean
  reason?: ServerMessage
  /** The code replaces the amount discount of the order. */
  amount_discount_dropped: boolean
  order_value_quota: number
  discount_quota: number
  estimated_bonus_quota: number
  /** Whether the quoted payment method takes the code. */
  method_supported: boolean
  /** Payment method types that cannot take the code. */
  unsupported_methods: string[]
  original_amount?: string
  payable_amount?: string
  currency?: string
}

export type PromoQuoteResponse = ApiResponse<PromoQuote>

/**
 * Amount calculation request
 */
export interface AmountRequest {
  /** Topup amount to calculate */
  amount: number
  /** Epay method used to include its configured fee */
  payment_method?: string
  epay_gateway?: string
}

/**
 * Affiliate quota transfer request
 */
export interface AffiliateTransferRequest {
  /** Quota amount to transfer */
  quota: number
}

/**
 * User wallet data
 */
export interface UserWalletData {
  /** User ID */
  id: number
  /** Username */
  username: string
  /** Current quota balance */
  quota: number
  /** Total used quota */
  used_quota: number
  /** Total request count */
  request_count: number
  /** Affiliate quota (pending rewards) */
  aff_quota: number
  /** Total affiliate quota earned (historical) */
  aff_history_quota: number
  /** Number of successful affiliate invites */
  aff_count: number
  /** User group */
  group: string
}

/**
 * Topup record status
 */
export type TopupStatus = 'success' | 'pending' | 'expired' | 'failed'

/**
 * Topup billing record
 */
export interface TopupRecord {
  /** Record ID */
  id: number
  /** User ID */
  user_id: number
  /** Topup amount (quota) */
  amount: number
  /** Payment amount (actual money paid) */
  money: number
  /** ISO currency code of the payment, when known */
  payment_currency?: string
  /** Trade/order number */
  trade_no: string
  /** Payment method type */
  payment_method: string
  /** Creation timestamp */
  create_time: number
  /** Completion timestamp */
  complete_time?: number
  /** Payment status */
  status: TopupStatus
  /** Payment provider (epay, stripe, nowpayments, monero, ...) */
  payment_provider?: string
  /** Order type: quota top-up or redemption purchase */
  order_type?: string
  /** Whether the owner can still resume paying this order */
  can_continue_payment?: boolean
  /** Quoted and received crypto amounts for NOWPayments / Monero orders */
  crypto_payment?: TopupCryptoPayment
  /** Promo code the order was placed with */
  promo?: TopupPromo
}

export interface TopupPromo {
  code: string
  mode: PromoMode
  status: 'reserved' | 'used' | 'released'
  discount_quota: number
  original_money: number
  estimated_bonus_quota: number
  credited_bonus_quota: number
}

export interface TopupCryptoPayment {
  pay_currency: string
  pay_amount: string
  actually_paid: string
  gateway_status?: string
  expires_at: number
}

/**
 * Billing history response
 */
export interface BillingHistoryResponse {
  items: TopupRecord[]
  total: number
}

/**
 * Complete order request (admin only)
 */
export interface CompleteOrderRequest {
  trade_no: string
  /** Crypto amount actually received, used only when the gateway has no result */
  received_amount?: string
}

/**
 * What the server returns for resuming a pending order, keyed by how the
 * gateway collects payment.
 */
export type ResumePayment =
  | { type: 'form'; url: string; params: Record<string, unknown> }
  | { type: 'redirect'; url: string }
  | { type: 'nowpayments'; invoice: NowPaymentsInvoice }
  | { type: 'monero'; invoice: MoneroInvoice }
