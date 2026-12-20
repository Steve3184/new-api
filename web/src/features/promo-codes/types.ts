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
import type { PromoMode, PromoValueType } from '@/features/wallet/types'

export interface ApiResponse<T = unknown> {
  success: boolean
  message?: string
  data?: T
}

/** A promo code as the admin API returns it; quota fields are quota units. */
export interface PromoCode {
  id: number
  code: string
  name: string
  /** 1 enabled, 2 disabled. */
  status: number
  mode: PromoMode
  value_type: PromoValueType
  percent: number
  fixed_quota: number
  max_quota: number
  min_order_quota: number
  /** Comma-separated: topup, subscription. */
  scopes: string
  plan_ids: string
  allowed_groups: string
  new_payer_only: boolean
  stack_with_amount_discount: boolean
  total_limit: number
  per_user_limit: number
  used_count: number
  starts_at: number
  ends_at: number
  created_at: number
  updated_at: number
}

export type PromoCodePayload = Omit<
  PromoCode,
  'id' | 'used_count' | 'created_at' | 'updated_at'
> & { id?: number }

export interface PromoCodeUsage {
  id: number
  user_id: number
  trade_no: string
  order_kind: 'topup' | 'subscription'
  mode: PromoMode
  status: 'reserved' | 'used' | 'released'
  order_value_quota: number
  discount_quota: number
  original_money: number
  payable_money: number
  currency: string
  estimated_bonus_quota: number
  credited_bonus_quota: number
  created_at: number
  used_at: number
}

export interface PromoCodeUsageSummary {
  used_count: number
  reserved_count: number
  discount_quota: number
  credited_bonus_quota: number
}

export interface PromoCodePage {
  items: PromoCode[]
  total: number
}

export interface PromoCodeUsagePage {
  items: PromoCodeUsage[]
  total: number
  summary: PromoCodeUsageSummary
}

/** The state an admin sees, worked out from the switch, window and use. */
export type PromoDisplayStatus =
  | 'enabled'
  | 'disabled'
  | 'not_started'
  | 'expired'
  | 'exhausted'
