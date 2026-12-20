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
import { ChartNoAxesCombined, ChevronDown } from 'lucide-react'
import { lazy, Suspense, useState } from 'react'
import { useTranslation } from 'react-i18next'

import {
  Collapsible,
  CollapsibleContent,
  CollapsibleTrigger,
} from '@/components/ui/collapsible'
import { Skeleton } from '@/components/ui/skeleton'
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { requireServerSuccess } from '@/lib/server-error-message'
import { cn } from '@/lib/utils'

import { getRevenueOverview } from './api'
import { RevenueMonthlyTab } from './revenue-monthly-tab'
import { RevenuePayersTab } from './revenue-payers-tab'
import { RevenueChange } from './revenue-shared'
import { RevenueTopUsersTab } from './revenue-top-users-tab'
import type { RevenueOverview, RevenuePeriod, RevenueRangeKey } from './types'
import { useRevenueMoney } from './use-revenue-money'

// VChart is large; load it only when an admin opens the trend.
const RevenueTrendTab = lazy(() =>
  import('./revenue-trend-tab').then((module) => ({
    default: module.RevenueTrendTab,
  }))
)

type RevenueTab = 'trend' | 'payers' | 'monthly' | 'top-users'

type RevenueOverviewPanelProps = {
  open: boolean
  onOpenChange: (open: boolean) => void
  /** Shows the selected user's orders in the table below. */
  onSelectUser: (userId: number) => void
}

export function RevenueOverviewPanel(props: RevenueOverviewPanelProps) {
  const { t } = useTranslation()
  const [tab, setTab] = useState<RevenueTab>('trend')
  const [range, setRange] = useState<RevenueRangeKey>('30d')

  return (
    <Collapsible
      open={props.open}
      onOpenChange={props.onOpenChange}
      className='bg-card rounded-lg border'
    >
      <div className='flex flex-wrap items-center gap-x-8 gap-y-3 px-3 py-3 sm:px-4'>
        <CollapsibleTrigger className='hover:text-foreground/80 flex items-center gap-2 text-sm font-semibold'>
          <ChartNoAxesCombined className='size-4' aria-hidden='true' />
          {t('Revenue overview')}
          <ChevronDown
            className={cn(
              'text-muted-foreground size-4 transition-transform',
              props.open && 'rotate-180'
            )}
            aria-hidden='true'
          />
        </CollapsibleTrigger>
        <RevenuePeriodSummary />
      </div>
      <CollapsibleContent className='border-t p-3 sm:p-4'>
        <Tabs
          value={tab}
          onValueChange={(value) => setTab(value as RevenueTab)}
          className='gap-3'
        >
          <TabsList className='max-w-full overflow-x-auto'>
            <TabsTrigger value='trend'>{t('Trend')}</TabsTrigger>
            <TabsTrigger value='payers'>{t('Paying users')}</TabsTrigger>
            <TabsTrigger value='monthly'>{t('Monthly summary')}</TabsTrigger>
            <TabsTrigger value='top-users'>{t('Top payers')}</TabsTrigger>
          </TabsList>
          <TabsContent value='trend'>
            <Suspense fallback={<Skeleton className='h-80 w-full' />}>
              <RevenueTrendTab range={range} onRangeChange={setRange} />
            </Suspense>
          </TabsContent>
          <TabsContent value='payers'>
            <RevenuePayersTab range={range} onRangeChange={setRange} />
          </TabsContent>
          <TabsContent value='monthly'>
            <RevenueMonthlyTab />
          </TabsContent>
          <TabsContent value='top-users'>
            <RevenueTopUsersTab
              range={range}
              onRangeChange={setRange}
              onSelectUser={props.onSelectUser}
            />
          </TabsContent>
        </Tabs>
      </CollapsibleContent>
    </Collapsible>
  )
}

/** Today, this week and this month, shown even while the panel is closed. */
function RevenuePeriodSummary() {
  const { t } = useTranslation()
  const money = useRevenueMoney()
  const { data, isLoading, isError } = useQuery({
    queryKey: ['wallet-orders', 'revenue', 'overview'],
    queryFn: async () => requireServerSuccess(await getRevenueOverview()),
    select: (response): RevenueOverview | undefined => response.data,
    staleTime: 60_000,
  })

  const periods: {
    key: string
    label: string
    previousLabel: string
    period?: RevenuePeriod
  }[] = [
    {
      key: 'today',
      label: t('Revenue today'),
      previousLabel: t('Yesterday'),
      period: data?.today,
    },
    {
      key: 'week',
      label: t('Revenue this week'),
      previousLabel: t('Last week'),
      period: data?.week,
    },
    {
      key: 'month',
      label: t('Revenue this month'),
      previousLabel: t('Last month'),
      period: data?.month,
    },
  ]

  return (
    <dl className='grid flex-1 grid-cols-1 gap-x-8 gap-y-2 sm:grid-cols-3 lg:flex lg:flex-none lg:flex-wrap'>
      {periods.map((item) => (
        <div key={item.key} className='min-w-0'>
          <dt className='text-muted-foreground text-xs'>{item.label}</dt>
          <dd className='flex items-baseline gap-2'>
            {isLoading && <Skeleton className='h-5 w-24' />}
            {isError && <span className='font-mono font-semibold'>--</span>}
            {item.period && (
              <>
                <span className='font-mono text-base font-semibold tabular-nums'>
                  {money(item.period.current.amount)}
                </span>
                <RevenueChange
                  current={item.period.current.amount}
                  previous={item.period.previous.amount}
                />
              </>
            )}
          </dd>
          {item.period && (
            <dd className='text-muted-foreground text-xs tabular-nums'>
              {t('{{count}} orders', {
                count: item.period.current.count,
              })}
              {' · '}
              {item.previousLabel} {money(item.period.previous_full.amount)}
            </dd>
          )}
        </div>
      ))}
    </dl>
  )
}
