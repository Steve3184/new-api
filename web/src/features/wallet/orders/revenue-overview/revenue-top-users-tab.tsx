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

import { Progress } from '@/components/ui/progress'
import {
  Select,
  SelectContent,
  SelectGroup,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select'
import { Skeleton } from '@/components/ui/skeleton'
import { formatTimestampToDate } from '@/lib/format'
import { requireServerSuccess } from '@/lib/server-error-message'

import { getRevenueTopUsers } from './api'
import { RevenueRangeSelect, RevenueSourcesNote } from './revenue-shared'
import type { RevenueRangeKey, RevenueTopUsers } from './types'
import { useRevenueMoney } from './use-revenue-money'

const LIMIT_OPTIONS = ['10', '20', '50']

export function RevenueTopUsersTab(props: {
  range: RevenueRangeKey
  onRangeChange: (range: RevenueRangeKey) => void
  onSelectUser: (userId: number) => void
}) {
  const { t } = useTranslation()
  const money = useRevenueMoney()
  const [limit, setLimit] = useState(10)
  const { data, isLoading } = useQuery({
    queryKey: ['wallet-orders', 'revenue', 'top-users', props.range, limit],
    queryFn: async () =>
      requireServerSuccess(await getRevenueTopUsers(props.range, limit)),
    select: (response): RevenueTopUsers | undefined => response.data,
    staleTime: 60_000,
  })
  const limitItems = LIMIT_OPTIONS.map((value) => ({
    value,
    label: t('Top {{count}}', { count: Number(value) }),
  }))
  const topAmount = data?.users[0]?.amount ?? 0

  return (
    <div className='space-y-3'>
      <div className='flex flex-wrap justify-end gap-2'>
        <Select
          items={limitItems}
          value={String(limit)}
          onValueChange={(value) => {
            if (value) setLimit(Number(value))
          }}
        >
          <SelectTrigger className='w-28' aria-label={t('Number of users')}>
            <SelectValue />
          </SelectTrigger>
          <SelectContent>
            <SelectGroup>
              {limitItems.map((item) => (
                <SelectItem key={item.value} value={item.value}>
                  {item.label}
                </SelectItem>
              ))}
            </SelectGroup>
          </SelectContent>
        </Select>
        <RevenueRangeSelect
          value={props.range}
          onValueChange={props.onRangeChange}
        />
      </div>
      {isLoading && <Skeleton className='h-48 w-full' />}
      {data && data.users.length === 0 && (
        <p className='text-muted-foreground py-8 text-center text-sm'>
          {t('No data available')}
        </p>
      )}
      <ol className='max-h-96 space-y-1 overflow-y-auto'>
        {data?.users.map((user, index) => {
          const name = user.display_name || user.username || `#${user.user_id}`
          return (
            <li key={user.user_id}>
              <button
                type='button'
                className='hover:bg-muted/60 focus-visible:ring-ring/50 grid w-full grid-cols-[1.75rem_minmax(0,1fr)_auto] items-center gap-x-3 rounded-md px-2 py-2 text-left outline-none focus-visible:ring-[3px]'
                aria-label={t('Show orders of {{name}}', { name })}
                onClick={() => props.onSelectUser(user.user_id)}
              >
                <span className='text-muted-foreground text-center font-mono text-xs tabular-nums'>
                  {index + 1}
                </span>
                <span className='min-w-0'>
                  <span className='block truncate text-sm font-medium'>
                    {name}
                  </span>
                  <span className='text-muted-foreground block truncate text-xs'>
                    {`ID ${user.user_id} · `}
                    {t('{{count}} orders', { count: user.count })}
                    {' · '}
                    {t('Last paid')} {formatTimestampToDate(user.last_paid_at)}
                  </span>
                </span>
                <span className='font-mono text-sm font-semibold tabular-nums'>
                  {money(user.amount)}
                </span>
              </button>
              <Progress
                value={topAmount > 0 ? (user.amount / topAmount) * 100 : 0}
                aria-hidden='true'
                className='pr-2 pb-1 pl-12'
              />
            </li>
          )
        })}
      </ol>
      <RevenueSourcesNote currency={data?.currency} sources={data?.sources} />
    </div>
  )
}
