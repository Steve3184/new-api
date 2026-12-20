import i18next from 'i18next'
import { useCallback, useState } from 'react'
import { toast } from 'sonner'

import { getServerMessage } from '@/lib/server-error-message'

import { isApiSuccess, requestNowPaymentsPayment } from '../api'
import type { NowPaymentsInvoice } from '../types'

export function useNowPaymentsPayment() {
  const [processing, setProcessing] = useState(false)

  const createInvoice = useCallback(
    async (amount: number, payCurrency: string, promoCode?: string) => {
      try {
        setProcessing(true)
        const response = await requestNowPaymentsPayment(
          Math.floor(amount),
          payCurrency,
          promoCode
        )
        if (!isApiSuccess(response) || !response.data) {
          toast.error(
            getServerMessage(response) || i18next.t('Payment request failed')
          )
          return null
        }
        return response.data as NowPaymentsInvoice
      } catch {
        toast.error(i18next.t('Payment request failed'))
        return null
      } finally {
        setProcessing(false)
      }
    },
    []
  )

  return { processing, createInvoice }
}
