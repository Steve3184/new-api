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
import i18next from 'i18next'
import { useState, useCallback } from 'react'
import { toast } from 'sonner'

import { formatQuota, formatTimestampToDate } from '@/lib/format'

import { redeemTopupCode } from '../api'

// ============================================================================
// Redemption Hook
// ============================================================================

export function useRedemption() {
  const [redeeming, setRedeeming] = useState(false)

  const redeemCode = useCallback(
    async (
      code: string,
      captchaToken?: string,
      captchaParamName: string = 'turnstile'
    ): Promise<boolean> => {
      if (!code || code.trim() === '') {
        toast.error(i18next.t('Please enter a redemption code'))
        return false
      }

      try {
        setRedeeming(true)
        const response = await redeemTopupCode(
          { key: code },
          captchaToken,
          captchaParamName
        )

        if (response.success && response.data !== undefined) {
          if (typeof response.data === 'number') {
            toast.success(
              i18next.t('Redemption successful! Added: {{quota}}', {
                quota: formatQuota(response.data),
              })
            )
          } else if (response.data.subscription_renewed) {
            toast.success(
              i18next.t('Subscription {{plan}} renewed until {{time}}', {
                plan: response.data.subscription_plan_title,
                time: formatTimestampToDate(
                  response.data.subscription_end_time
                ),
              })
            )
          } else {
            toast.success(
              i18next.t('Subscription redeemed successfully: {{plan}}', {
                plan: response.data.subscription_plan_title,
              })
            )
          }
          return true
        }

        toast.error(response.message || i18next.t('Redemption failed'))
        return false
      } catch {
        toast.error(i18next.t('Redemption failed'))
        return false
      } finally {
        setRedeeming(false)
      }
    },
    []
  )

  return {
    redeeming,
    redeemCode,
  }
}
