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
import { Loader2, TicketPercent, X } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { formatQuota } from '@/lib/format'

import type { PromoCodeState } from '../hooks/use-promo-code'
import { formatPromoTerms } from '../lib/promo'

interface PromoCodeFieldProps {
  id: string
  promo: PromoCodeState
  disabled?: boolean
}

/**
 * The promo code input of a checkout. Applying a code shows what it gives
 * this order; the price itself is shown by the checkout's payable summary.
 */
export function PromoCodeField(props: PromoCodeFieldProps) {
  const { t } = useTranslation()
  const promo = props.promo
  const quote = promo.quote
  const errorId = `${props.id}-error`

  let effect = ''
  if (quote?.applied && quote.method_supported) {
    effect =
      quote.mode === 'discount'
        ? t('Saves {{amount}} on this order', {
            amount: formatQuota(quote.discount_quota),
          })
        : t('Adds {{amount}} to your balance', {
            amount: formatQuota(quote.estimated_bonus_quota),
          })
  }

  return (
    <div className='space-y-2'>
      <Label
        htmlFor={props.id}
        className='text-muted-foreground flex items-center gap-1.5 text-xs font-medium tracking-wider uppercase'
      >
        <TicketPercent className='h-3.5 w-3.5' aria-hidden='true' />
        {t('Promo code')}
      </Label>
      {promo.appliedCode ? (
        <div
          className='bg-muted/30 flex items-center justify-between gap-2 rounded-md border px-3 py-2'
          data-testid='promo-code-applied'
        >
          <div className='min-w-0 space-y-0.5'>
            <div className='flex min-w-0 flex-wrap items-center gap-x-2 gap-y-0.5 text-sm'>
              <span className='font-mono font-semibold'>
                {promo.appliedCode}
              </span>
              {quote && (
                <span className='text-muted-foreground text-xs'>
                  {formatPromoTerms(quote, t)}
                </span>
              )}
              {promo.quoting && (
                <Loader2
                  className='text-muted-foreground h-3.5 w-3.5 animate-spin'
                  aria-label={t('Checking promo code')}
                />
              )}
            </div>
            {effect && (
              <p className='text-xs text-emerald-600 dark:text-emerald-400'>
                {effect}
              </p>
            )}
            {quote && !quote.applied && quote.reason && (
              <p className='text-muted-foreground text-xs'>
                {t(quote.reason.key, quote.reason.params)}
              </p>
            )}
            {quote?.applied && !quote.method_supported && (
              <p className='text-muted-foreground text-xs'>
                {t('Not available with the selected payment method')}
              </p>
            )}
          </div>
          <Button
            type='button'
            variant='ghost'
            size='icon'
            className='h-7 w-7 shrink-0'
            onClick={promo.remove}
            disabled={props.disabled}
            aria-label={t('Remove promo code')}
          >
            <X className='h-4 w-4' />
          </Button>
        </div>
      ) : (
        <div className='grid grid-cols-[minmax(0,1fr)_auto] gap-2'>
          <Input
            id={props.id}
            value={promo.input}
            onChange={(event) => promo.setInput(event.target.value)}
            onKeyDown={(event) => {
              if (event.key === 'Enter') {
                event.preventDefault()
                void promo.apply()
              }
            }}
            placeholder={t('Enter a promo code')}
            autoComplete='off'
            spellCheck={false}
            disabled={props.disabled}
            aria-invalid={!!promo.error}
            aria-describedby={promo.error ? errorId : undefined}
            className='h-9 min-w-0 uppercase placeholder:normal-case'
          />
          <Button
            type='button'
            variant='outline'
            className='h-9 px-4'
            onClick={() => void promo.apply()}
            disabled={props.disabled || promo.quoting || !promo.input.trim()}
          >
            {promo.quoting && <Loader2 className='mr-2 h-4 w-4 animate-spin' />}
            {t('Apply')}
          </Button>
        </div>
      )}
      {promo.error && (
        <p id={errorId} role='alert' className='text-destructive text-xs'>
          {promo.error}
        </p>
      )}
    </div>
  )
}
