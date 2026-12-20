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
import { useTranslation } from 'react-i18next'

import {
  Select,
  SelectContent,
  SelectGroup,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select'
import { GrowthText } from '@/features/rankings/components/growth-text'
import { toIntlLocale } from '@/i18n/languages'
import { formatNumber } from '@/lib/format'

import { getRevenueChange, getUnconvertedSources } from './lib'
import type {
  RevenueCurrency,
  RevenueRangeKey,
  RevenueSourceTotal,
} from './types'

export function RevenueRangeSelect(props: {
  value: RevenueRangeKey
  onValueChange: (value: RevenueRangeKey) => void
}) {
  const { t } = useTranslation()
  const items: { value: RevenueRangeKey; label: string }[] = [
    { value: '7d', label: t('Last 7 days') },
    { value: '30d', label: t('Last 30 days') },
    { value: '90d', label: t('Last 90 days') },
    { value: '12m', label: t('Last 12 months') },
  ]
  return (
    <Select
      items={items}
      value={props.value}
      onValueChange={(value) => {
        if (value) props.onValueChange(value as RevenueRangeKey)
      }}
    >
      <SelectTrigger className='w-36' aria-label={t('Time range')}>
        <SelectValue />
      </SelectTrigger>
      <SelectContent>
        <SelectGroup>
          {items.map((item) => (
            <SelectItem key={item.value} value={item.value}>
              {item.label}
            </SelectItem>
          ))}
        </SelectGroup>
      </SelectContent>
    </Select>
  )
}

/** Change against the previous period; nothing when it had no revenue. */
export function RevenueChange(props: {
  current: number
  previous: number
  className?: string
}) {
  const { t } = useTranslation()
  const change = getRevenueChange(props.current, props.previous)
  if (change === null) return null
  return (
    <span className={props.className}>
      <GrowthText value={change} className='text-xs' />
      <span className='sr-only'>
        {t('Compared with the same point in the previous period')}
      </span>
    </span>
  )
}

/** Explains the conversion and lists the orders it could not include. */
export function RevenueSourcesNote(props: {
  currency?: RevenueCurrency
  sources?: RevenueSourceTotal[]
}) {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  if (!props.currency) return null
  const currency = props.currency
  const converted = (props.sources ?? []).some(
    (source) => source.converted && source.currency !== currency.code
  )
  const unconverted = getUnconvertedSources(props.sources)
  if (!converted && unconverted.length === 0) return null
  // A USD report converts CNY orders; any other report converts from USD.
  const conversion =
    currency.code === 'USD'
      ? { rate: currency.usd_cny_rate, currency: 'CNY' }
      : {
          rate: currency.usd_rate,
          currency:
            currency.code === 'CUSTOM' ? currency.symbol : currency.code,
        }
  return (
    <div className='text-muted-foreground space-y-0.5 text-xs'>
      {converted && (
        <p>
          {t('Converted at 1 USD = {{rate}} {{currency}}', {
            rate: formatNumber(conversion.rate, locale),
            currency: conversion.currency,
          })}
        </p>
      )}
      {unconverted.length > 0 && (
        <p>
          {t(
            '{{count}} orders in {{currencies}} are left out because they cannot be converted',
            {
              count: unconverted.reduce((sum, source) => sum + source.count, 0),
              currencies: unconverted
                .map((source) => source.currency || t('Unknown'))
                .join(', '),
            }
          )}
        </p>
      )}
    </div>
  )
}
