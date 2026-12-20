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
import { Hourglass, Repeat, UsersRound, WalletMinimal } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { StatCard } from '@/features/dashboard/components/ui/stat-card'
import { toIntlLocale } from '@/i18n/languages'
import { formatNumber } from '@/lib/format'
import { requireServerSuccess } from '@/lib/server-error-message'

import { getRevenuePayers } from './api'
import { RevenueRangeSelect, RevenueSourcesNote } from './revenue-shared'
import type { RevenuePayers, RevenueRangeKey } from './types'
import { useRevenueMoney } from './use-revenue-money'

export function RevenuePayersTab(props: {
  range: RevenueRangeKey
  onRangeChange: (range: RevenueRangeKey) => void
}) {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  const money = useRevenueMoney()
  const { data, isLoading, isError } = useQuery({
    queryKey: ['wallet-orders', 'revenue', 'payers', props.range],
    queryFn: async () =>
      requireServerSuccess(await getRevenuePayers(props.range)),
    select: (response): RevenuePayers | undefined => response.data,
    staleTime: 60_000,
  })

  const percent = (fraction: number) =>
    `${formatNumber(fraction * 100, locale)}%`
  const days = data?.avg_days_to_first_payment

  const cards = [
    {
      key: 'payers',
      title: t('Paying users'),
      icon: UsersRound,
      value: formatNumber(data?.payers ?? 0, locale),
      description: t('Users who paid in this range'),
      details: [
        {
          label: t('First-time payers'),
          value: formatNumber(data?.first_time_payers ?? 0, locale),
        },
        { label: t('Revenue'), value: money(data?.revenue ?? 0) },
      ],
    },
    {
      key: 'arppu',
      title: t('ARPPU'),
      icon: WalletMinimal,
      value: money(data?.arppu ?? 0),
      description: t('Average revenue per paying user'),
      details: [
        {
          label: t('Orders per payer'),
          value: formatNumber(data?.orders_per_payer ?? 0, locale),
        },
        {
          label: t('Orders'),
          value: formatNumber(data?.orders ?? 0, locale),
        },
      ],
    },
    {
      key: 'repeat',
      title: t('Repeat purchase rate'),
      icon: Repeat,
      value: percent(data?.repeat_rate ?? 0),
      description: t('Payers with two or more paid orders in total'),
      details: [
        {
          label: t('Repeat revenue share'),
          value: percent(data?.repeat_revenue_share ?? 0),
        },
        {
          label: t('Top 5 revenue share'),
          value: percent(data?.top5_revenue_share ?? 0),
        },
      ],
    },
    {
      key: 'first-payment',
      title: t('Days to first payment'),
      icon: Hourglass,
      value:
        days == null
          ? '--'
          : t('{{days}} days', { days: formatNumber(days, locale) }),
      description: t('From registration to the first payment'),
      details: [
        {
          label: t('First-time payers'),
          value: formatNumber(data?.first_time_payers ?? 0, locale),
        },
      ],
    },
  ]

  return (
    <div className='space-y-3'>
      <div className='flex justify-end'>
        <RevenueRangeSelect
          value={props.range}
          onValueChange={props.onRangeChange}
        />
      </div>
      <div className='grid grid-cols-1 gap-3 sm:grid-cols-2 xl:grid-cols-4'>
        {cards.map((card) => (
          <div
            key={card.key}
            className='bg-background/60 rounded-lg border p-3'
          >
            <StatCard
              title={card.title}
              value={card.value}
              description={card.description}
              icon={card.icon}
              details={card.details}
              loading={isLoading}
              error={isError}
            />
          </div>
        ))}
      </div>
      <RevenueSourcesNote currency={data?.currency} sources={data?.sources} />
    </div>
  )
}
