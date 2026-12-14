/*
Copyright (C) 2023-2026 QuantumNous

This program is free software: you can redistribute it and/or modify
it under the terms of the GNU Affero General Public License as published by
the Free Software Foundation, either version 3 of the License, or
(at your option) any later version.
*/
import { useTranslation } from 'react-i18next'

import { HeartbeatBar, type HeartbeatBeat } from '@/components/heartbeat-bar'
import { formatLatency } from '@/features/performance-metrics/lib/format'
import type {
  StatusDegradationCheck,
  StatusDegradationModel,
} from '@/features/performance-metrics/types'
import { formatTimestampToDate } from '@/lib/format'

import {
  DEGRADATION_SEVERITY,
  DEGRADATION_STATUS,
  NO_CHECK_MARK,
} from './constants'
import { degradationLabel, isAstraModel } from './lib/degradation'
import { formatStatusBucketRange } from './lib/status-buckets'

/**
 * One configured model of a group: its checks on the group's timeline slots,
 * then the share of judged checks that passed.
 */
export function StatusDegradationLine(props: {
  item: StatusDegradationModel
  /** Start of the group's oldest timeline slot. */
  startTs: number
  slotSeconds: number
  slotCount: number
}) {
  const { t } = useTranslation()
  const method = props.item.method ?? 'candy'
  const showEffort = method !== 'astra' && !isAstraModel(props.item.model)
  const slots = Array.from(
    { length: props.slotCount },
    (): StatusDegradationCheck[] => []
  )
  for (const check of props.item.checks) {
    slots[Math.floor((check.ts - props.startTs) / props.slotSeconds)]?.push(
      check
    )
  }
  const beats: HeartbeatBeat[] = slots.map((checks, index) => {
    const ts = props.startTs + index * props.slotSeconds
    const time = formatStatusBucketRange(ts, props.slotSeconds)
    const worst = DEGRADATION_SEVERITY.find((status) =>
      checks.some((check) => check.status === status)
    )
    if (checks.length === 0) {
      return {
        key: `${ts}`,
        colorClassName: NO_CHECK_MARK.colorClassName,
        className: NO_CHECK_MARK.markClassName,
        label: `${time}: ${t(NO_CHECK_MARK.labelKey)}`,
      }
    }
    const mark = DEGRADATION_STATUS[worst ?? 'error']
    return {
      key: `${ts}`,
      colorClassName: mark.colorClassName,
      className: mark.markClassName,
      label: `${t(mark.labelKey)}: ${time}`,
      detail: (
        <span className='flex flex-col gap-1'>
          {checks.map((check) => (
            <span key={check.ts} className='flex items-center gap-1.5'>
              <span className='font-medium'>
                {t((DEGRADATION_STATUS[check.status] ?? mark).labelKey)}
              </span>
              <span className='opacity-70'>
                {formatTimestampToDate(check.ts)}
              </span>
              {/* An auto check decided by the Astra test stores "disabled",
                  which the Astra test never shows; else a fingerprint
                  decided it. */}
              {method !== 'astra' &&
                check.answer &&
                !(method === 'auto' && check.answer === 'disabled') && (
                  <span className='opacity-70'>
                    {method === 'candy' ? t('Answer') : t('Closest match')}:{' '}
                    {check.answer}
                  </span>
                )}
              {check.latency_ms > 0 && (
                <span className='opacity-70'>
                  {formatLatency(check.latency_ms)}
                </span>
              )}
            </span>
          ))}
        </span>
      ),
    }
  })

  return (
    <li className='col-span-full grid grid-cols-subgrid items-center gap-y-1 text-xs'>
      <span className='col-start-1 row-start-1 min-w-0 truncate pl-4.5'>
        <span className='font-mono'>{props.item.model}</span>{' '}
        <span
          className='text-muted-foreground block truncate'
          title={degradationLabel(method, t)}
        >
          {degradationLabel(method, t)}{' '}
          {showEffort && (
            <span>({props.item.effort || t('Model default')})</span>
          )}
        </span>
      </span>
      <div className='relative z-10 col-span-full row-start-2 md:col-span-1 md:col-start-2 md:row-start-1'>
        <HeartbeatBar
          beats={beats}
          label={t('Degradation checks for {{model}}', {
            model: props.item.model,
          })}
        />
      </div>
      <span className='text-muted-foreground col-start-2 row-start-1 text-right font-mono tabular-nums md:col-start-3'>
        {props.item.judged_count > 0
          ? `${props.item.pass_rate.toFixed(1)}%`
          : '—'}
      </span>
      <span className='text-muted-foreground sr-only md:not-sr-only md:col-span-2 md:col-start-4 md:row-start-1'>
        {t('Not degraded')}
      </span>
    </li>
  )
}
