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
import { useQuery } from '@tanstack/react-query'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'

import {
  Select,
  SelectContent,
  SelectGroup,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select'
import { Skeleton } from '@/components/ui/skeleton'
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from '@/components/ui/table'
import { toIntlLocale } from '@/i18n/languages'
import { formatNumber } from '@/lib/format'
import { requireServerSuccess } from '@/lib/server-error-message'

import { getRevenueMonthly } from './api'
import { formatRevenueBucketLabel } from './lib'
import { RevenueChange, RevenueSourcesNote } from './revenue-shared'
import type { RevenueMonthly } from './types'
import { useRevenueMoney } from './use-revenue-money'

export function RevenueMonthlyTab() {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  const money = useRevenueMoney()
  const [months, setMonths] = useState(12)
  const { data, isLoading } = useQuery({
    queryKey: ['wallet-orders', 'revenue', 'monthly', months],
    queryFn: async () => requireServerSuccess(await getRevenueMonthly(months)),
    select: (response): RevenueMonthly | undefined => response.data,
    staleTime: 60_000,
  })
  const monthOptions = [
    { value: '6', label: t('Last 6 months') },
    { value: '12', label: t('Last 12 months') },
    { value: '24', label: t('Last 24 months') },
  ]

  return (
    <div className='space-y-3'>
      <div className='flex justify-end'>
        <Select
          items={monthOptions}
          value={String(months)}
          onValueChange={(value) => {
            if (value) setMonths(Number(value))
          }}
        >
          <SelectTrigger className='w-36' aria-label={t('Time range')}>
            <SelectValue />
          </SelectTrigger>
          <SelectContent>
            <SelectGroup>
              {monthOptions.map((option) => (
                <SelectItem key={option.value} value={option.value}>
                  {option.label}
                </SelectItem>
              ))}
            </SelectGroup>
          </SelectContent>
        </Select>
      </div>
      <div className='max-h-96 overflow-auto rounded-lg border'>
        <Table>
          <TableHeader>
            <TableRow>
              <TableHead>{t('Billing month')}</TableHead>
              <TableHead className='text-right'>{t('Revenue')}</TableHead>
              <TableHead className='text-right'>{t('Orders')}</TableHead>
              <TableHead className='text-right'>
                {t('Average order value')}
              </TableHead>
              <TableHead className='text-right'>
                {t('Month-over-month')}
              </TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            {isLoading && (
              <TableRow>
                <TableCell colSpan={5}>
                  <Skeleton className='h-24 w-full' />
                </TableCell>
              </TableRow>
            )}
            {data?.months.map((month) => (
              <TableRow key={month.start}>
                <TableCell className='font-mono tabular-nums'>
                  {formatRevenueBucketLabel(month.start, 'month', locale)}
                </TableCell>
                <TableCell className='text-right font-mono tabular-nums'>
                  {money(month.amount)}
                </TableCell>
                <TableCell className='text-right tabular-nums'>
                  {formatNumber(month.count, locale)}
                </TableCell>
                <TableCell className='text-right font-mono tabular-nums'>
                  {money(month.avg_order_value)}
                </TableCell>
                <TableCell className='text-right'>
                  <RevenueChange
                    current={month.amount}
                    previous={month.previous_amount}
                  />
                </TableCell>
              </TableRow>
            ))}
          </TableBody>
        </Table>
      </div>
      <RevenueSourcesNote currency={data?.currency} sources={data?.sources} />
    </div>
  )
}
