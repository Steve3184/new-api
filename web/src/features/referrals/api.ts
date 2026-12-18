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
import { requireServerSuccess } from '@/lib/server-error-message'

export interface ReferralRules {
  enabled: boolean
  percent: number
  min_paid_cny: number
  max_orders: number
  delay_hours: number
  currency_rates: string
}

export interface ReferralReward {
  id: number
  inviter_id: number
  invitee_id: number
  trade_no: string
  paid_cny: number
  percent: number
  quota: number
  status: 'pending' | 'credited' | 'reversed'
  created_at: number
  available_at: number
  credited_at: number
  reason: string
}

export interface ReferralData {
  invited_users: number
  items: ReferralReward[]
  total: number
  summary: { status: ReferralReward['status']; quota: number; count: number }[]
  rules: ReferralRules
  held_inviter_ids?: number[]
}

export async function getReferralRewards(
  admin: boolean,
  params: Record<string, string | number>
) {
  const response = await api.get<{
    success: boolean
    message: string
    data: ReferralData
  }>(admin ? '/api/user/referral-rewards' : '/api/user/self/referral-rewards', {
    params,
  })
  return requireServerSuccess(response.data).data
}

export async function reverseReferralReward(id: number, reason: string) {
  const response = await api.post(`/api/user/referral-rewards/${id}/reverse`, {
    reason,
  })
  return requireServerSuccess(response.data)
}

export interface InviteReward {
  id: number
  inviter_id: number
  invitee_id: number
  beneficiary_id: number
  kind: 'invitee' | 'inviter'
  quota: number
  status: ReferralReward['status']
  created_at: number
  available_at: number
  credited_at: number
  reversed_at: number
  reason: string
  operator_id: number
}

export interface InviteRewardData {
  items: InviteReward[]
  total: number
  summary: { status: InviteReward['status']; quota: number; count: number }[]
  held_inviter_ids: number[]
}

export async function getInviteRewards(
  admin: boolean,
  params: Record<string, string | number>
) {
  const response = await api.get<{
    success: boolean
    message: string
    data: InviteRewardData
  }>(admin ? '/api/user/invite-rewards' : '/api/user/self/invite-rewards', {
    params,
  })
  return requireServerSuccess(response.data).data
}

export async function reverseInviteReward(id: number, reason: string) {
  const response = await api.post(`/api/user/invite-rewards/${id}/reverse`, {
    reason,
  })
  return requireServerSuccess(response.data)
}

export interface ReferralHold {
  id: number
  inviter_id: number
  username: string
  status: 'held' | 'released'
  risky_invitees: number
  reason: string
  created_at: number
  updated_at: number
  reviewed_at: number
  operator_id: number
  pending_quota: number
  pending_rewards: number
}

export async function getReferralHolds(
  params: Record<string, string | number>
) {
  const response = await api.get<{
    success: boolean
    message: string
    data: { items: ReferralHold[]; total: number }
  }>('/api/user/referral-holds', { params })
  return requireServerSuccess(response.data).data
}

export async function holdInviter(inviterId: number, reason: string) {
  const response = await api.post('/api/user/referral-holds', {
    inviter_id: inviterId,
    reason,
  })
  return requireServerSuccess(response.data)
}

export async function releaseInviter(inviterId: number) {
  const response = await api.post(
    `/api/user/referral-holds/${inviterId}/release`
  )
  return requireServerSuccess(response.data)
}

export async function rejectInviterRewards(inviterId: number, reason: string) {
  const response = await api.post<{
    success: boolean
    message: string
    data: { reversed: number }
  }>(`/api/user/referral-holds/${inviterId}/reject`, { reason })
  return requireServerSuccess(response.data).data
}
