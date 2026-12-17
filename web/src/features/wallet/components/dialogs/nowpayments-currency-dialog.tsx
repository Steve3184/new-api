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
*/
import { useQuery } from '@tanstack/react-query'
import { Check, Loader2 } from 'lucide-react'
import type { ReactNode } from 'react'
import { useTranslation } from 'react-i18next'

import { Dialog } from '@/components/dialog'
import { Button } from '@/components/ui/button'
import { Skeleton } from '@/components/ui/skeleton'
import { cn } from '@/lib/utils'

import { estimateNowPaymentsPayAmount, isApiSuccess } from '../../api'
import { getCryptoCurrencyInfo, getCryptoCurrencyLabel } from '../../lib/crypto'
import { formatCurrency } from '../../lib/format'
import { CryptoCurrencyIcon } from '../crypto-currency-icon'

interface NowPaymentsCurrencyDialogProps {
  open: boolean
  onOpenChange: (open: boolean) => void
  currencies: string[]
  selectedCurrency: string
  onSelectedCurrencyChange: (currency: string) => void
  onConfirm: () => void | Promise<void>
  loading?: boolean
  /** USD price of the checkout; when set, the footer quotes it in the chosen
   * coin. */
  priceAmount?: string
  /** The USD price is still being calculated. */
  priceLoading?: boolean
}

export function NowPaymentsCurrencyDialog(
  props: NowPaymentsCurrencyDialogProps
) {
  const { t } = useTranslation()
  const estimate = useQuery({
    queryKey: [
      'nowpayments-estimate',
      props.priceAmount,
      props.selectedCurrency,
    ],
    queryFn: async () => {
      const response = await estimateNowPaymentsPayAmount(
        props.priceAmount ?? '',
        props.selectedCurrency
      )
      if (!isApiSuccess(response) || !response.data) {
        throw new Error(response.message || 'NOWPayments estimate failed')
      }
      return response.data
    },
    enabled:
      props.open &&
      Boolean(props.priceAmount) &&
      Boolean(props.selectedCurrency),
    staleTime: 30_000,
    retry: false,
    meta: { errorToast: false },
  })

  if (props.currencies.length === 0) return null

  const showQuote = Boolean(props.priceAmount) || props.priceLoading
  let estimateText: ReactNode = null
  if (estimate.isPending && estimate.fetchStatus !== 'idle') {
    estimateText = <Skeleton className='h-5 w-28' />
  } else if (estimate.data) {
    estimateText = `≈ ${estimate.data.pay_amount} ${
      getCryptoCurrencyInfo(estimate.data.pay_currency).symbol
    }`
  } else if (estimate.isError) {
    estimateText = (
      <span className='text-muted-foreground text-xs font-normal'>
        {t('Estimate unavailable')}
      </span>
    )
  }

  return (
    <Dialog
      open={props.open}
      onOpenChange={props.onOpenChange}
      title={t('Please select a cryptocurrency')}
      contentClassName='max-sm:w-[calc(100vw-1.5rem)] sm:max-w-lg'
      contentHeight='auto'
      bodyClassName='space-y-4'
      footer={
        <>
          {showQuote && (
            <div
              className='flex min-w-0 flex-col gap-0.5 text-xs max-sm:order-last sm:mr-auto sm:self-center'
              aria-live='polite'
            >
              <span className='text-muted-foreground'>{t('Amount due')}</span>
              {props.priceLoading ? (
                <Skeleton className='h-5 w-28' />
              ) : (
                <>
                  <span className='font-mono text-sm font-semibold tabular-nums'>
                    {estimateText}
                  </span>
                  <span className='text-muted-foreground tabular-nums'>
                    {formatCurrency(props.priceAmount ?? '')} USD
                  </span>
                </>
              )}
            </div>
          )}
          <Button
            type='button'
            variant='outline'
            onClick={() => props.onOpenChange(false)}
            disabled={props.loading}
          >
            {t('Cancel')}
          </Button>
          <Button
            type='button'
            onClick={() => void props.onConfirm()}
            disabled={!props.selectedCurrency || props.loading}
          >
            {props.loading && <Loader2 className='animate-spin' />}
            {t('Pay')}
          </Button>
        </>
      }
    >
      <div className='grid grid-cols-1 gap-2 sm:grid-cols-2'>
        {props.currencies.map((currency) => {
          const info = getCryptoCurrencyInfo(currency)
          const selected = props.selectedCurrency === currency
          return (
            <Button
              key={currency}
              type='button'
              variant='outline'
              aria-pressed={selected}
              aria-label={getCryptoCurrencyLabel(currency)}
              onClick={() => props.onSelectedCurrencyChange(currency)}
              disabled={props.loading}
              className={cn(
                'h-auto min-h-16 justify-start gap-3 px-3 py-3 text-left',
                selected && 'border-primary bg-primary/5'
              )}
            >
              <CryptoCurrencyIcon currency={currency} className='h-6 w-6' />
              <span className='flex min-w-0 flex-1 flex-col items-start gap-0.5'>
                <span className='font-semibold'>{info.symbol}</span>
                <span className='text-muted-foreground max-w-full truncate text-xs'>
                  {info.network || currency.toUpperCase()}
                </span>
              </span>
              {selected && <Check className='text-primary h-4 w-4' />}
            </Button>
          )
        })}
      </div>
    </Dialog>
  )
}
