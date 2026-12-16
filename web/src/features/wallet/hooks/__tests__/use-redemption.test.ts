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
import { act, renderHook } from '@testing-library/react'
import { toast } from 'sonner'
import { beforeEach, describe, expect, test, vi } from 'vitest'

import { formatTimestampToDate } from '@/lib/format'

import { redeemTopupCode } from '../../api'
import { useRedemption } from '../use-redemption'

vi.mock('sonner', () => ({
  toast: { success: vi.fn(), error: vi.fn() },
}))

vi.mock('../../api', () => ({
  redeemTopupCode: vi.fn(),
}))

const endTime = 1_798_000_000

describe('subscription code redemption', () => {
  beforeEach(() => {
    vi.mocked(toast.success).mockClear()
    vi.mocked(redeemTopupCode).mockReset()
  })

  test('renewing an active subscription announces the new end time', async () => {
    vi.mocked(redeemTopupCode).mockResolvedValue({
      success: true,
      data: {
        subscription_plan_id: 7,
        subscription_plan_title: 'Pro',
        subscription_renewed: true,
        subscription_end_time: endTime,
      },
    })
    const { result } = renderHook(() => useRedemption())

    let redeemed = false
    await act(async () => {
      redeemed = await result.current.redeemCode('code')
    })

    expect(redeemed).toBe(true)
    expect(toast.success).toHaveBeenCalledWith(
      `Subscription Pro renewed until ${formatTimestampToDate(endTime)}`
    )
  })

  test('a first subscription keeps the redeemed message', async () => {
    vi.mocked(redeemTopupCode).mockResolvedValue({
      success: true,
      data: {
        subscription_plan_id: 7,
        subscription_plan_title: 'Pro',
        subscription_renewed: false,
        subscription_end_time: endTime,
      },
    })
    const { result } = renderHook(() => useRedemption())

    await act(async () => {
      await result.current.redeemCode('code')
    })

    expect(toast.success).toHaveBeenCalledWith(
      'Subscription redeemed successfully: Pro'
    )
  })
})
