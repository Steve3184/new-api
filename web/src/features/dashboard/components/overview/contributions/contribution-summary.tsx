/* Copyright (C) 2023-2026 QuantumNous */
import { useMemo } from 'react'
import { useTranslation } from 'react-i18next'

import { toIntlLocale } from '@/i18n/languages'
import { formatNumber, formatTokenCount } from '@/lib/format'
import { cn } from '@/lib/utils'

import type { ContributionSummary as Summary } from './calendar'

export type ContributionSummaryPlacement = 'beside' | 'below'

/**
 * Totals of the calendar's period. Beside the grid it is a column whose rows
 * spread over the grid's height; below it, a row of label and value pairs.
 */
export function ContributionSummary(props: {
  summary: Summary
  placement: ContributionSummaryPlacement
}) {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  const dayFormatter = useMemo(
    () => new Intl.DateTimeFormat(locale, { month: 'short', day: 'numeric' }),
    [locale]
  )
  const summary = props.summary
  const beside = props.placement === 'beside'
  const heading = t('Last {{days}} days', {
    days: formatNumber(summary.days, locale),
  })
  const busiest = summary.busiestDay
  const items = [
    {
      label: t('Total tokens'),
      value: formatTokenCount(summary.tokens, locale),
      title: formatNumber(summary.tokens, locale),
    },
    {
      label: t('Requests'),
      value: formatNumber(summary.requests, locale),
    },
    {
      label: t('Active days'),
      value: `${formatNumber(summary.activeDays, locale)} / ${formatNumber(summary.days, locale)}`,
    },
    {
      label: t('Longest streak'),
      value: t('{{days}} days', {
        days: formatNumber(summary.longestStreak, locale),
      }),
    },
    {
      label: t('Busiest day'),
      value: busiest
        ? `${dayFormatter.format(new Date(busiest.timestamp))} · ${formatTokenCount(busiest.tokens, locale)}`
        : '—',
      title: busiest ? formatNumber(busiest.tokens, locale) : undefined,
    },
  ]

  return (
    <section
      aria-label={heading}
      data-placement={props.placement}
      className={cn(
        'text-xs',
        beside
          ? 'flex min-w-0 flex-1 flex-col gap-2 border-l pb-2 pl-6'
          : 'border-t pt-3'
      )}
    >
      <h3 className='text-muted-foreground font-medium'>{heading}</h3>
      <dl
        className={cn(
          beside
            ? 'flex flex-1 flex-col justify-between gap-1'
            : 'mt-2 grid grid-cols-2 gap-x-6 gap-y-2 sm:grid-cols-5'
        )}
      >
        {items.map((item) => (
          <div
            key={item.label}
            className={cn(
              'min-w-0',
              beside
                ? 'flex items-baseline justify-between gap-3'
                : 'flex flex-col gap-0.5'
            )}
          >
            <dt className='text-muted-foreground truncate'>{item.label}</dt>
            <dd
              className='text-foreground truncate font-mono font-semibold tabular-nums'
              title={item.title}
            >
              {item.value}
            </dd>
          </div>
        ))}
      </dl>
    </section>
  )
}
