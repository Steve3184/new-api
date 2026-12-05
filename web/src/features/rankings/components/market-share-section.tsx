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
import { VChart } from '@visactor/react-vchart'
import { PieChart } from 'lucide-react'
import { useMemo } from 'react'
import { useTranslation } from 'react-i18next'

import { toIntlLocale } from '@/i18n/languages'
import { useChartTheme } from '@/lib/use-chart-theme'
import { cn } from '@/lib/utils'
import { VCHART_OPTION } from '@/lib/vchart'

import { RANKED_GRID_CLASS, RANKED_ROW_CLASS } from '../constants'
import { formatBucketLabel, formatShare, formatTokens } from '../lib/format'
import { OTHERS_SERIES } from '../lib/history'
import { buildVendorColourMap } from '../lib/vendor-colours'
import type { RankingPeriod, VendorRanking, VendorShareSeries } from '../types'
import { ChartLegend } from './chart-legend'
import { VendorLink } from './entity-links'
import { GrowthText } from './growth-text'
import { ShareBar } from './share-bar'

const PERIOD_DESCRIPTIONS: Record<RankingPeriod, string> = {
  today: 'Token share by model author across the last 24 hours',
  week: 'Token share by model author across the last 7 days',
  month: 'Token share by model author across the past month',
  year: 'Token share by model author across the past year',
}

const MAX_VENDORS_IN_LIST = 12

type MarketShareSectionProps = {
  history: VendorShareSeries
  rows: VendorRanking[]
  period: RankingPeriod
}

/**
 * Combined "Market Share" card: a 100%-stacked bar chart showing each
 * vendor's slice of total token volume, above the ranked vendor table. A
 * vendor the chart sums into "Others" keeps a neutral bar in the table.
 */
export function MarketShareSection(props: MarketShareSectionProps) {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  const { resolvedTheme, themeReady } = useChartTheme()
  const chartTextColor =
    resolvedTheme === 'dark'
      ? 'rgba(255, 255, 255, 0.68)'
      : 'rgba(15, 23, 42, 0.58)'
  const chartGridColor =
    resolvedTheme === 'dark'
      ? 'rgba(255, 255, 255, 0.12)'
      : 'rgba(15, 23, 42, 0.12)'

  const colourMap = useMemo(
    () =>
      buildVendorColourMap(
        props.history.vendors.map((v) => v.name),
        resolvedTheme === 'dark' ? 'dark' : 'light'
      ),
    [props.history, resolvedTheme]
  )
  const othersLabel = t('Other')

  const orderedPoints = useMemo(() => {
    const order = new Map(
      props.history.vendors.map((v, idx) => [v.name, idx] as const)
    )
    return [...props.history.points].sort((a, b) => {
      const tsCmp = a.ts.localeCompare(b.ts)
      if (tsCmp !== 0) return tsCmp
      return (order.get(a.vendor) ?? 999) - (order.get(b.vendor) ?? 999)
    })
  }, [props.history])

  const spec = useMemo(() => {
    if (orderedPoints.length === 0) return null
    const seriesName = (name: string) =>
      name === OTHERS_SERIES ? othersLabel : name
    return {
      type: 'bar' as const,
      data: [
        {
          id: 'vendor-share',
          values: orderedPoints.map((point) => ({
            ...point,
            vendor: seriesName(point.vendor),
          })),
        },
      ],
      xField: 'ts',
      yField: 'share',
      seriesField: 'vendor',
      stack: true,
      paddingInner: 0.12,
      legends: { visible: false },
      color: {
        specified: Object.fromEntries(
          Object.entries(colourMap).map(([name, colour]) => [
            seriesName(name),
            colour,
          ])
        ),
      },
      axes: [
        {
          orient: 'bottom',
          label: {
            formatMethod: (val: number | string) =>
              formatBucketLabel(String(val), props.period, locale, String(val)),
            style: { fill: chartTextColor, fontSize: 10 },
            autoHide: true,
            autoLimit: true,
          },
          tick: { visible: false },
        },
        {
          orient: 'left',
          min: 0,
          max: 1,
          label: {
            formatMethod: (val: number | string) =>
              `${Math.round(Number(val) * 100)}%`,
            style: { fill: chartTextColor, fontSize: 10 },
          },
          grid: {
            visible: true,
            style: { lineDash: [3, 3], stroke: chartGridColor },
          },
        },
      ],
      tooltip: {
        mark: {
          content: [
            {
              key: (datum: Record<string, unknown>) =>
                String(datum?.vendor ?? ''),
              value: (datum: Record<string, unknown>) =>
                `${(Number(datum?.share) * 100).toFixed(1)}% · ${formatTokens(Number(datum?.tokens) || 0)}`,
            },
          ],
        },
        dimension: {
          title: {
            value: (datum: Record<string, unknown>) =>
              formatBucketLabel(
                String(datum?.ts ?? ''),
                props.period,
                locale,
                String(datum?.label ?? '')
              ),
          },
          content: [
            {
              key: (datum: Record<string, unknown>) =>
                String(datum?.vendor ?? ''),
              value: (datum: Record<string, unknown>) =>
                Number(datum?.share) || 0,
            },
          ],
          updateContent: (
            array: Array<{ key: string; value: string | number }>
          ) => {
            return array
              .filter((item) => Number(item.value) > 0.001)
              .sort((a, b) => Number(b.value) - Number(a.value))
              .map((item) => ({
                key: item.key,
                value: `${(Number(item.value) * 100).toFixed(1)}%`,
              }))
          },
        },
      },
      animationAppear: { duration: 500 },
    }
  }, [
    chartGridColor,
    chartTextColor,
    colourMap,
    locale,
    orderedPoints,
    othersLabel,
    props.period,
  ])

  const visible = props.rows.slice(0, MAX_VENDORS_IN_LIST)

  return (
    <section className='bg-card overflow-hidden rounded-lg border'>
      {/* Chart block ----------------------------------------------------- */}
      <header className='px-5 py-4'>
        <h2 className='text-foreground inline-flex items-center gap-2 text-base font-semibold'>
          <PieChart className='text-primary size-4' />
          {t('Market Share')}
        </h2>
        <p className='text-muted-foreground mt-1 text-sm'>
          {t(PERIOD_DESCRIPTIONS[props.period])}
        </p>
      </header>

      <div className='px-5 pb-5'>
        <div className='h-60 sm:h-72'>
          {themeReady && spec ? (
            <VChart
              key={`vendor-share-${resolvedTheme}-${props.period}`}
              spec={{
                ...spec,
                theme: resolvedTheme === 'dark' ? 'dark' : 'light',
                background: 'transparent',
              }}
              option={VCHART_OPTION}
            />
          ) : (
            <div className='text-muted-foreground/80 flex h-full items-center justify-center text-xs'>
              {t('No history data available')}
            </div>
          )}
        </div>
        <ChartLegend
          items={props.history.vendors.map((vendor) => ({
            name: vendor.name === OTHERS_SERIES ? othersLabel : vendor.name,
            colour: colourMap[vendor.name],
          }))}
        />
      </div>

      {/* Vendor list block ----------------------------------------------- */}
      <div className='border-t'>
        <header className='px-5 pt-4 pb-2'>
          <h3 className='text-foreground text-sm font-semibold'>
            {t('By model author')}
          </h3>
          <p className='text-muted-foreground/80 mt-0.5 text-xs'>
            {t('Vendors ranked by aggregated token volume')}
          </p>
        </header>
        {visible.length === 0 ? (
          <div className='text-muted-foreground/80 px-5 py-8 text-center text-sm'>
            {t('No vendor data available')}
          </div>
        ) : (
          <div className='px-5 pt-1 pb-4'>
            <VendorList rows={visible} colourMap={colourMap} />
          </div>
        )}
      </div>
    </section>
  )
}

function VendorList(props: {
  rows: VendorRanking[]
  colourMap: Record<string, string>
}) {
  const { t } = useTranslation()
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
        <span>{t('Vendor')}</span>
        <span>{t('Share')}</span>
        <span className='text-right'>{t('Tokens')}</span>
        <span className='text-right'>{t('vs previous period')}</span>
      </div>
      <ol className='col-span-full grid grid-cols-subgrid'>
        {props.rows.map((vendor) => (
          <li
            key={vendor.vendor}
            className={cn(RANKED_ROW_CLASS, 'border-b py-2.5 last:border-b-0')}
          >
            <span
              className={cn(
                'row-span-2 w-6 text-right font-mono tabular-nums sm:row-span-1',
                vendor.rank <= 3
                  ? 'text-foreground text-base font-semibold'
                  : 'text-muted-foreground text-xs'
              )}
            >
              {vendor.rank}
            </span>
            <div className='row-span-2 min-w-0 sm:row-span-1'>
              <VendorLink
                vendor={vendor.vendor}
                className='text-foreground block truncate text-sm font-medium'
              />
              <p className='text-muted-foreground truncate text-xs'>
                {t('{{count}} models', { count: vendor.models_count })}
              </p>
              <ShareBar
                value={vendor.share}
                max={leaderShare}
                colour={props.colourMap[vendor.vendor]}
                className='mt-1.5 sm:hidden'
              />
            </div>
            <div className='hidden items-center gap-2.5 sm:flex'>
              <ShareBar
                value={vendor.share}
                max={leaderShare}
                colour={props.colourMap[vendor.vendor]}
                className='flex-1'
              />
              <span className='text-muted-foreground w-11 shrink-0 text-right font-mono text-xs tabular-nums'>
                <span className='sr-only'>{t('Share')} </span>
                {formatShare(vendor.share)}
              </span>
            </div>
            <div className='text-foreground text-right font-mono text-sm font-semibold tabular-nums'>
              <span className='sr-only'>{t('Tokens')} </span>
              {formatTokens(vendor.total_tokens)}
            </div>
            <div className='col-start-3 text-right sm:col-start-5 sm:w-16'>
              <span className='sr-only'>{t('vs previous period')} </span>
              <GrowthText value={vendor.growth_pct} className='text-[11px]' />
            </div>
          </li>
        ))}
      </ol>
    </div>
  )
}
