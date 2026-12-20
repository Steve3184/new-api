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
import { Loader2 } from 'lucide-react'
import type { ReactNode } from 'react'
import { useTranslation } from 'react-i18next'

import {
  AlertDialog,
  AlertDialogAction,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
} from '@/components/ui/alert-dialog'
import { Skeleton } from '@/components/ui/skeleton'
import { formatLocalCurrencyAmount } from '@/lib/currency'
import { formatQuota } from '@/lib/format'

import { DEFAULT_DISCOUNT_RATE } from '../../constants'
import { formatCurrency, getPaymentIcon } from '../../lib'
import { formatPromoTerms, isPromoEffective } from '../../lib/promo'
import type { PaymentMethod, PromoQuote } from '../../types'

interface PaymentConfirmDialogProps {
  open: boolean
  onOpenChange: (open: boolean) => void
  onConfirm: () => void
  topupAmount: number
  paymentAmount: number
  paymentMethod: PaymentMethod | undefined
  calculating: boolean
  processing: boolean
  discountRate?: number
  usdExchangeRate?: number
  amountLabel?: ReactNode
  amountDisplay?: ReactNode
  /** The server's quote of the applied promo code for this method. */
  promoQuote?: PromoQuote | null
}

export function PaymentConfirmDialog({
  open,
  onOpenChange,
  onConfirm,
  topupAmount,
  paymentAmount: quotedAmount,
  paymentMethod,
  calculating,
  processing,
  discountRate = DEFAULT_DISCOUNT_RATE,
  usdExchangeRate = 1,
  amountLabel,
  amountDisplay,
  promoQuote,
}: PaymentConfirmDialogProps) {
  const { t } = useTranslation()
  const promo = isPromoEffective(promoQuote) ? promoQuote : null
  const paymentAmount = promo?.payable_amount
    ? Number(promo.payable_amount)
    : quotedAmount
  const fixedFee = Number(paymentMethod?.fee) || 0
  const feeRate = Number(paymentMethod?.fee_rate) || 0
  const hasFee = fixedFee > 0 || feeRate > 0
  const baseBeforeFee = hasFee
    ? (paymentAmount - fixedFee) / (1 + feeRate / 100)
    : paymentAmount
  const feeAmount = hasFee ? paymentAmount - baseBeforeFee : 0
  // A promo code quote carries its own breakdown, so the tier discount is
  // not worked back out of the price.
  const hasDiscount =
    !promo && discountRate > 0 && discountRate < 1 && baseBeforeFee > 0
  const promoOriginal = promo ? Number(promo.original_amount) : 0
  const promoSaving =
    promo?.mode === 'discount' ? Math.max(0, promoOriginal - paymentAmount) : 0
  const originalBaseAmount = hasDiscount
    ? baseBeforeFee / discountRate
    : baseBeforeFee
  const originalAmount = hasFee
    ? originalBaseAmount * (1 + feeRate / 100) + fixedFee
    : originalBaseAmount
  const discountAmount = hasDiscount ? originalAmount - paymentAmount : 0

  return (
    <AlertDialog open={open} onOpenChange={onOpenChange}>
      <AlertDialogContent className='max-sm:w-[calc(100vw-1.5rem)] sm:max-w-md'>
        <AlertDialogHeader>
          <AlertDialogTitle className='text-xl font-semibold'>
            {t('Confirm Payment')}
          </AlertDialogTitle>
          <AlertDialogDescription>
            {t('Review your payment details')}
          </AlertDialogDescription>
        </AlertDialogHeader>

        <div className='space-y-3 py-3 sm:space-y-4 sm:py-4'>
          <div className='flex items-center justify-between'>
            <span className='text-muted-foreground text-sm'>
              {amountLabel ?? t('Topup Amount')}
            </span>
            <span className='text-lg font-semibold'>
              {amountDisplay ??
                formatLocalCurrencyAmount(topupAmount * usdExchangeRate, {
                  digitsLarge: 2,
                  digitsSmall: 2,
                  abbreviate: false,
                })}
            </span>
          </div>

          <div className='flex items-center justify-between'>
            <span className='text-muted-foreground text-sm'>
              {t('You Pay')}
            </span>
            {calculating ? (
              <Skeleton className='h-6 w-24' />
            ) : (
              <div className='flex items-baseline gap-2'>
                <span className='text-2xl font-semibold'>
                  {formatCurrency(paymentAmount)}
                </span>
                {hasDiscount && (
                  <span className='text-muted-foreground text-sm line-through'>
                    {formatCurrency(originalAmount)}
                  </span>
                )}
                {promoSaving > 0 && (
                  <span className='text-muted-foreground text-sm line-through'>
                    {formatCurrency(promoOriginal)}
                  </span>
                )}
              </div>
            )}
          </div>

          {promo && !calculating && (
            <div
              className='bg-muted/50 space-y-1.5 rounded-lg p-3'
              data-testid='promo-breakdown'
            >
              <div className='flex items-center justify-between gap-2 text-sm'>
                <span className='text-muted-foreground'>{t('Promo code')}</span>
                <span className='font-mono font-semibold'>{promo.code}</span>
              </div>
              <p className='text-muted-foreground text-right text-xs'>
                {formatPromoTerms(promo, t)}
              </p>
              {promo.mode === 'discount' ? (
                <div className='flex items-center justify-between text-sm'>
                  <span className='text-muted-foreground'>
                    {t('Promo discount')}
                  </span>
                  <span className='font-semibold text-green-600'>
                    -{formatCurrency(promoSaving)}
                  </span>
                </div>
              ) : (
                <div className='flex items-center justify-between text-sm'>
                  <span className='text-muted-foreground'>
                    {t('Promo bonus')}
                  </span>
                  <span className='font-semibold text-green-600'>
                    +{formatQuota(promo.estimated_bonus_quota)}
                  </span>
                </div>
              )}
              {promo.amount_discount_dropped && (
                <p className='text-muted-foreground text-xs'>
                  {t('The promo code replaces the amount discount')}
                </p>
              )}
            </div>
          )}

          {paymentMethod?.price_excludes_tax === 'true' && (
            <p className='text-muted-foreground -mt-2 text-right text-xs'>
              {t('Price excludes tax. Tax is calculated at checkout.')}
            </p>
          )}

          {hasDiscount && !calculating && (
            <div className='bg-muted/50 rounded-lg p-3'>
              <div className='flex items-center justify-between text-sm'>
                <span className='text-muted-foreground'>{t('You save')}</span>
                <span className='font-semibold text-green-600'>
                  {formatCurrency(discountAmount)}
                </span>
              </div>
            </div>
          )}

          {hasFee && !calculating && (
            <div className='bg-muted/50 rounded-lg p-3'>
              <div className='flex items-center justify-between text-sm'>
                <span className='text-muted-foreground'>
                  {t('Payment fee')}
                </span>
                <span className='font-semibold'>
                  {formatCurrency(feeAmount)}
                </span>
              </div>
              <p className='text-muted-foreground mt-1 text-xs'>
                {t('The payment fee is included in the total shown above.')}
              </p>
            </div>
          )}

          <div className='border-t pt-4'>
            <div className='flex items-center justify-between'>
              <span className='text-muted-foreground text-sm'>
                {t('Payment Method')}
              </span>
              <div className='flex items-center gap-2'>
                {getPaymentIcon(
                  paymentMethod?.type,
                  'h-4 w-4',
                  paymentMethod?.icon,
                  paymentMethod?.name
                )}
                <span className='font-medium'>{paymentMethod?.name}</span>
              </div>
            </div>
          </div>
        </div>

        <AlertDialogFooter className='grid grid-cols-2 gap-2 sm:flex'>
          <AlertDialogCancel disabled={processing}>
            {t('Cancel')}
          </AlertDialogCancel>
          <AlertDialogAction onClick={onConfirm} disabled={processing}>
            {processing && <Loader2 className='mr-2 h-4 w-4 animate-spin' />}
            {t('Confirm Payment')}
          </AlertDialogAction>
        </AlertDialogFooter>
      </AlertDialogContent>
    </AlertDialog>
  )
}
