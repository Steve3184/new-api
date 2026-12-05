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

import { cn } from '@/lib/utils'

/**
 * How a row moved against the previous period: places climbed or lost, a
 * badge for a first appearance, a dash when it held its rank.
 */
export function RankMovement(props: {
  rank: number
  /** Rank in the previous period; undefined for a first appearance. */
  previousRank?: number
  className?: string
}) {
  const { t } = useTranslation()
  if (props.previousRank === undefined) {
    return (
      <span
        className={cn(
          'rounded-sm bg-sky-500/15 px-1 py-0.5 text-[10px] leading-none font-medium whitespace-nowrap text-sky-700 dark:text-sky-300',
          props.className
        )}
      >
        {t('New entry')}
      </span>
    )
  }
  const climbed = props.previousRank - props.rank
  if (climbed === 0) {
    return (
      <span className={cn('text-muted-foreground/60 text-xs', props.className)}>
        <span aria-hidden='true'>–</span>
        <span className='sr-only'>{t('Rank unchanged')}</span>
      </span>
    )
  }
  return (
    <span
      className={cn(
        'font-mono text-[11px] tabular-nums',
        climbed > 0
          ? 'text-emerald-600 dark:text-emerald-400'
          : 'text-rose-600 dark:text-rose-400',
        props.className
      )}
    >
      <span aria-hidden='true'>
        {climbed > 0 ? '▲' : '▼'}
        {Math.abs(climbed)}
      </span>
      <span className='sr-only'>
        {climbed > 0
          ? t('Rank up {{count}}', { count: climbed })
          : t('Rank down {{count}}', { count: -climbed })}
      </span>
    </span>
  )
}
