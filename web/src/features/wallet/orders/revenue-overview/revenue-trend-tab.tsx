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
import { VChart } from '@visactor/react-vchart'
import { ChartArea, ChartColumn } from 'lucide-react'
import { useMemo, useState } from 'react'
import { useTranslation } from 'react-i18next'

import { Progress } from '@/components/ui/progress'
import { Skeleton } from '@/components/ui/skeleton'
import { ToggleGroup, ToggleGroupItem } from '@/components/ui/toggle-group'
import { toIntlLocale } from '@/i18n/languages'
import { requireServerSuccess } from '@/lib/server-error-message'
import { useChartTheme } from '@/lib/use-chart-theme'
import { VCHART_OPTION } from '@/lib/vchart'

import { getPaymentMethodName } from '../../lib/billing'
import { getRevenueTrend } from './api'
import { formatRevenueBucketLabel } from './lib'
import { RevenueRangeSelect, RevenueSourcesNote } from './revenue-shared'
import type {
  RevenueBreakdown,
  RevenueGranularity,
  RevenueRangeKey,
  RevenueTrend,
} from './types'
import { useRevenueMoney } from './use-revenue-money'

type ChartKind = 'bar' | 'area'

export function RevenueTrendTab(props: {
  range: RevenueRangeKey
  onRangeChange: (range: RevenueRangeKey) => void
}) {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  const money = useRevenueMoney()
  const { resolvedTheme, themeReady } = useChartTheme()
  const [granularity, setGranularity] = useState<RevenueGranularity>('day')
  const [chartKind, setChartKind] = useState<ChartKind>('area')

  const { data, isLoading } = useQuery({
    queryKey: ['wallet-orders', 'revenue', 'trend', granularity, props.range],
    queryFn: async () =>
      requireServerSuccess(await getRevenueTrend(granularity, props.range)),
    select: (response): RevenueTrend | undefined => response.data,
    staleTime: 60_000,
  })

  const spec = useMemo(() => {
    if (!data) return null
    const values = data.buckets.map((bucket) => ({
      label: formatRevenueBucketLabel(bucket.start, granularity, locale),
      amount: bucket.amount,
      count: bucket.count,
    }))
    return {
      type: chartKind,
      data: [{ id: 'revenue', values }],
      xField: 'label',
      yField: 'amount',
      axes: [
        { orient: 'bottom', type: 'band' },
        {
          orient: 'left',
          type: 'linear',
          label: { formatMethod: (value: number) => money(value, true) },
        },
      ],
      tooltip: {
        mark: {
          content: [
            {
              key: t('Revenue'),
              value: (datum: Record<string, unknown>) =>
                money(Number(datum?.amount) || 0),
            },
            {
              key: t('Orders'),
              value: (datum: Record<string, unknown>) =>
                String(Number(datum?.count) || 0),
            },
          ],
        },
        dimension: { visible: false },
      },
      area: { style: { fillOpacity: 0.15, curveType: 'monotone' } },
      line: { style: { lineWidth: 2, curveType: 'monotone' } },
      point: { visible: chartKind === 'area' && values.length <= 31 },
      bar: { style: { cornerRadius: [3, 3, 0, 0] } },
      background: { fill: 'transparent' },
      animation: false,
    }
  }, [data, granularity, locale, chartKind, money, t])

  return (
    <div className='space-y-3'>
      <div className='flex flex-wrap items-center justify-between gap-2'>
        <div className='flex flex-wrap items-baseline gap-x-2'>
          <span className='text-muted-foreground text-xs'>
            {t('Range total')}
          </span>
          {data ? (
            <span className='font-mono text-lg font-semibold tabular-nums'>
              {money(data.total.amount)}
            </span>
          ) : (
            <Skeleton className='h-6 w-28' />
          )}
          {data && (
            <span className='text-muted-foreground text-xs'>
              {t('{{count}} orders', { count: data.total.count })}
            </span>
          )}
        </div>
        <div className='flex flex-wrap items-center gap-2'>
          <ToggleGroup
            value={[granularity]}
            onValueChange={(values) => {
              if (values[0]) setGranularity(values[0] as RevenueGranularity)
            }}
            variant='outline'
            size='sm'
            aria-label={t('Granularity')}
          >
            <ToggleGroupItem value='day'>{t('By day')}</ToggleGroupItem>
            <ToggleGroupItem value='week'>{t('By week')}</ToggleGroupItem>
            <ToggleGroupItem value='month'>{t('By month')}</ToggleGroupItem>
          </ToggleGroup>
          <RevenueRangeSelect
            value={props.range}
            onValueChange={props.onRangeChange}
          />
          <ToggleGroup
            value={[chartKind]}
            onValueChange={(values) => {
              if (values[0]) setChartKind(values[0] as ChartKind)
            }}
            variant='outline'
            size='sm'
            aria-label={t('Chart type')}
          >
            <ToggleGroupItem value='area' aria-label={t('Area chart')}>
              <ChartArea aria-hidden='true' />
            </ToggleGroupItem>
            <ToggleGroupItem value='bar' aria-label={t('Bar chart')}>
              <ChartColumn aria-hidden='true' />
            </ToggleGroupItem>
          </ToggleGroup>
        </div>
      </div>

      <div className='grid gap-4 lg:grid-cols-[minmax(0,1fr)_16rem]'>
        <div className='h-72 min-w-0 sm:h-80'>
          {isLoading || !themeReady || !spec ? (
            <Skeleton className='h-full w-full' />
          ) : (
            <VChart
              key={`revenue-trend-${chartKind}-${resolvedTheme}`}
              spec={{
                ...spec,
                theme: resolvedTheme === 'dark' ? 'dark' : 'light',
              }}
              option={VCHART_OPTION}
            />
          )}
        </div>
        <div className='space-y-4'>
          <RevenueBreakdownList
            title={t('By payment method')}
            items={data?.by_method}
            total={data?.total.amount ?? 0}
            label={(key) => getPaymentMethodName(key, t)}
          />
          <RevenueBreakdownList
            title={t('By order type')}
            items={data?.by_order_type}
            total={data?.total.amount ?? 0}
            label={(key) => {
              if (key === 'subscription') return t('Subscription')
              if (key === 'redemption') return t('Redemption code purchase')
              return t('Top-up')
            }}
          />
        </div>
      </div>
      <RevenueSourcesNote currency={data?.currency} sources={data?.sources} />
    </div>
  )
}

function RevenueBreakdownList(props: {
  title: string
  items?: RevenueBreakdown[]
  total: number
  label: (key: string) => string
}) {
  const money = useRevenueMoney()
  return (
    <section className='space-y-2'>
      <h4 className='text-muted-foreground text-xs font-medium'>
        {props.title}
      </h4>
      {props.items === undefined && <Skeleton className='h-16 w-full' />}
      <ul className='space-y-2'>
        {props.items?.map((item) => {
          const share = props.total > 0 ? (item.amount / props.total) * 100 : 0
          const label = props.label(item.key)
          return (
            <li key={item.key} className='space-y-1 text-xs'>
              <div className='flex items-center justify-between gap-2'>
                <span className='truncate'>{label}</span>
                <span className='font-mono tabular-nums'>
                  {money(item.amount)}
                </span>
              </div>
              <Progress value={share} aria-label={label} />
            </li>
          )
        })}
      </ul>
    </section>
  )
}
