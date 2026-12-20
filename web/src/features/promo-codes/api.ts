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
  ApiResponse,
  PromoCode,
  PromoCodePage,
  PromoCodePayload,
  PromoCodeUsagePage,
} from './types'

export async function getPromoCodes(params: {
  p: number
  page_size: number
  keyword?: string
  status?: string
}): Promise<ApiResponse<PromoCodePage>> {
  const search = new URLSearchParams({
    p: String(params.p),
    page_size: String(params.page_size),
  })
  if (params.keyword) search.set('keyword', params.keyword)
  if (params.status) search.set('status', params.status)
  const res = await api.get(`/api/promo/?${search.toString()}`)
  return res.data
}

export async function getPromoCode(
  id: number
): Promise<ApiResponse<PromoCode>> {
  const res = await api.get(`/api/promo/${id}`)
  return res.data
}

export async function createPromoCode(
  payload: PromoCodePayload
): Promise<ApiResponse<PromoCode>> {
  const res = await api.post('/api/promo/', payload)
  return res.data
}

export async function updatePromoCode(
  payload: PromoCodePayload & { id: number }
): Promise<ApiResponse> {
  const res = await api.put('/api/promo/', payload)
  return res.data
}

export async function updatePromoCodeStatus(
  id: number,
  status: number
): Promise<ApiResponse> {
  const res = await api.put('/api/promo/?status_only=true', { id, status })
  return res.data
}

export async function deletePromoCode(id: number): Promise<ApiResponse> {
  const res = await api.delete(`/api/promo/${id}`)
  return res.data
}

export async function getPromoCodeUsages(
  id: number,
  page: number,
  pageSize: number
): Promise<ApiResponse<PromoCodeUsagePage>> {
  const res = await api.get(
    `/api/promo/${id}/usages?p=${page}&page_size=${pageSize}`
  )
  return res.data
}
