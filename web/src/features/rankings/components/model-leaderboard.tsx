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

import { getLobeIcon } from '@/lib/lobe-icon'
import { cn } from '@/lib/utils'

import { RANKED_GRID_CLASS, RANKED_ROW_CLASS } from '../constants'
import { formatShare, formatTokens } from '../lib/format'
import type { ModelRanking } from '../types'
import { ModelLink, VendorLink } from './entity-links'
import { GrowthText } from './growth-text'
import { RankMovement } from './rank-movement'
import { ShareBar } from './share-bar'

type ModelLeaderboardProps = {
  rows: ModelRanking[]
  /** Series colour of each model the chart above draws on its own. */
  seriesColours?: Record<string, string>
}

/**
 * Ranked model table. Every share bar is drawn against the leader's, so the
 * spread between ranks shows without reading the figures, and a model the
 * chart above draws on its own wears that series colour. Model and vendor
 * names link to `/pricing/{modelName}` and `/pricing?vendor={vendor}`.
 */
export function ModelLeaderboard(props: ModelLeaderboardProps) {
  const { t } = useTranslation()
  if (props.rows.length === 0) {
    return null
  }
  const leaderShare = props.rows[0].share

  return (
    <div className={RANKED_GRID_CLASS}>
      <div
        aria-hidden='true'
        className={cn(
          RANKED_ROW_CLASS,
          'text-muted-foreground hidden border-b pb-2 text-xs sm:grid'
        )}
      >
        <span>#</span>
        <span>{t('Model')}</span>
        <span>{t('Share')}</span>
        <span className='text-right'>{t('Tokens')}</span>
        <span className='text-right'>{t('vs previous period')}</span>
      </div>
      <ol className='col-span-full grid grid-cols-subgrid'>
        {props.rows.map((row) => (
          <li
            key={row.model_name}
            className={cn(RANKED_ROW_CLASS, 'border-b py-2.5 last:border-b-0')}
          >
            <div className='row-span-2 flex items-center gap-1.5 sm:row-span-1'>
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
              <span className='flex min-w-8 justify-center'>
                <RankMovement
                  rank={row.rank}
                  previousRank={row.previous_rank}
                />
              </span>
            </div>
            <div className='row-span-2 flex min-w-0 items-center gap-3 sm:row-span-1'>
              <span className='shrink-0'>
                {getLobeIcon(row.model_icon || row.vendor_icon, 22)}
              </span>
              <div className='min-w-0 flex-1'>
                <ModelLink
                  modelName={row.model_name}
                  className='text-foreground block truncate font-mono text-sm font-medium'
                />
                <VendorLink
                  vendor={row.vendor}
                  className='text-muted-foreground block truncate text-xs'
                />
                <ShareBar
                  value={row.share}
                  max={leaderShare}
                  colour={props.seriesColours?.[row.model_name]}
                  className='mt-1.5 sm:hidden'
                />
              </div>
            </div>
            <div className='hidden items-center gap-2.5 sm:flex'>
              <ShareBar
                value={row.share}
                max={leaderShare}
                colour={props.seriesColours?.[row.model_name]}
                className='flex-1'
              />
              <span className='text-muted-foreground w-11 shrink-0 text-right font-mono text-xs tabular-nums'>
                <span className='sr-only'>{t('Share')} </span>
                {formatShare(row.share)}
              </span>
            </div>
            <div className='text-foreground text-right font-mono text-sm font-semibold tabular-nums'>
              <span className='sr-only'>{t('Tokens')} </span>
              {formatTokens(row.total_tokens)}
            </div>
            <div className='col-start-3 text-right sm:col-start-5 sm:w-16'>
              <span className='sr-only'>{t('vs previous period')} </span>
              <GrowthText value={row.growth_pct} className='text-[11px]' />
            </div>
          </li>
        ))}
      </ol>
    </div>
  )
}
