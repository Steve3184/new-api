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
import { Users } from 'lucide-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'

import { ToggleGroup, ToggleGroupItem } from '@/components/ui/toggle-group'
import { formatQuota } from '@/lib/format'
import { cn } from '@/lib/utils'

import { RANKED_GRID_CLASS, RANKED_ROW_CLASS } from '../constants'
import { formatTokens } from '../lib/format'
import type { RankingPeriod, UserRanking } from '../types'
import { ShareBar } from './share-bar'

type UserLeaderboardProps = {
  byQuota: UserRanking[]
  byTokens: UserRanking[]
  period: RankingPeriod
}

type UserMetric = 'tokens' | 'quota'

const PERIOD_LABEL_KEYS: Record<RankingPeriod, string> = {
  today: 'Today',
  week: 'Week',
  month: 'Month',
  year: 'Year',
}

/**
 * One ranked user table with both figures per row. The two rankings share
 * most of their users, so a switch picks the figure that orders the table
 * and draws the bars instead of showing two near-identical lists.
 */
export function UserLeaderboard(props: UserLeaderboardProps) {
  const { t } = useTranslation()
  const [metric, setMetric] = useState<UserMetric>('tokens')
  const rows = metric === 'tokens' ? props.byTokens : props.byQuota
  const metricValue = (row: UserRanking) =>
    metric === 'tokens' ? row.total_tokens : row.total_quota
  const leaderValue = rows.length > 0 ? metricValue(rows[0]) : 0

  return (
    <section className='bg-card overflow-hidden rounded-lg border'>
      <header className='flex flex-wrap items-start justify-between gap-3 border-b px-5 py-4'>
        <div className='min-w-0'>
          <h2 className='text-foreground inline-flex items-center gap-2 text-base font-semibold'>
            <Users className='text-primary size-4' />
            {t('User Leaderboard')}
          </h2>
          <p className='text-muted-foreground mt-1 text-sm'>
            {t(
              'Top users by usage and quota for the selected period: {{period}}',
              {
                period: t(PERIOD_LABEL_KEYS[props.period]),
              }
            )}
          </p>
        </div>
        <ToggleGroup
          value={[metric]}
          onValueChange={(values) => {
            const next = values[0]
            if (next === 'tokens' || next === 'quota') {
              setMetric(next)
            }
          }}
          variant='outline'
          size='sm'
          spacing={1}
          aria-label={t('Rank users by')}
        >
          <ToggleGroupItem value='tokens'>{t('Token Usage')}</ToggleGroupItem>
          <ToggleGroupItem value='quota'>{t('Quota Usage')}</ToggleGroupItem>
        </ToggleGroup>
      </header>

      {rows.length === 0 ? (
        <p className='text-muted-foreground/80 px-5 py-8 text-center text-sm'>
          {t('No user usage data available')}
        </p>
      ) : (
        <div className={cn(RANKED_GRID_CLASS, 'px-5 pt-3 pb-4')}>
          <div
            aria-hidden='true'
            className={cn(
              RANKED_ROW_CLASS,
              'text-muted-foreground hidden border-b pb-2 text-xs sm:grid'
            )}
          >
            <span>#</span>
            <span>{t('User')}</span>
            <span />
            <span className='text-right'>{t('Token Usage')}</span>
            <span className='text-right'>{t('Quota Usage')}</span>
          </div>
          <ol className='col-span-full grid grid-cols-subgrid'>
            {rows.map((row) => {
              const secondary = [
                row.display_name ? row.username : '',
                row.top_group ? `${t('Top group')}: ${row.top_group}` : '',
              ]
                .filter(Boolean)
                .join(' · ')
              return (
                <li
                  key={`${row.rank}-${row.username}`}
                  className={cn(
                    RANKED_ROW_CLASS,
                    'border-b py-2.5 last:border-b-0'
                  )}
                >
                  <span
                    className={cn(
                      'w-6 text-right font-mono tabular-nums',
                      row.rank <= 3
                        ? 'text-foreground text-base font-semibold'
                        : 'text-muted-foreground text-xs'
                    )}
                  >
                    {row.rank}
                  </span>
                  <div className='min-w-0'>
                    <p className='text-foreground truncate text-sm font-medium'>
                      {row.display_name || row.username || t('Unknown user')}
                    </p>
                    {secondary && (
                      <p className='text-muted-foreground truncate text-xs'>
                        {secondary}
                      </p>
                    )}
                    <ShareBar
                      value={metricValue(row)}
                      max={leaderValue}
                      className='mt-1.5 sm:hidden'
                    />
                  </div>
                  <ShareBar
                    value={metricValue(row)}
                    max={leaderValue}
                    className='hidden sm:block'
                  />
                  <div
                    className={cn(
                      'text-right font-mono text-sm tabular-nums',
                      metric === 'tokens'
                        ? 'text-foreground font-semibold'
                        : 'text-muted-foreground hidden sm:block'
                    )}
                  >
                    <span className='sr-only'>{t('Token Usage')} </span>
                    {formatTokens(row.total_tokens)}
                  </div>
                  <div
                    className={cn(
                      'text-right font-mono text-sm tabular-nums',
                      metric === 'quota'
                        ? 'text-foreground font-semibold'
                        : 'text-muted-foreground hidden sm:block'
                    )}
                  >
                    <span className='sr-only'>{t('Quota Usage')} </span>
                    {formatQuota(row.total_quota)}
                  </div>
                </li>
              )
            })}
          </ol>
        </div>
      )}
    </section>
  )
}
