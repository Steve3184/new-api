/*
Copyright (C) 2023-2026 QuantumNous

This program is free software: you can redistribute it and/or modify
it under the terms of the GNU Affero General Public License as published by
the Free Software Foundation, either version 3 of the License, or
(at your option) any later version.
*/
import { useTranslation } from 'react-i18next'

import type { StatusGroup } from '@/features/performance-metrics/types'
import { cn } from '@/lib/utils'

import {
  AVAILABILITY_LEGEND_LEVELS,
  AVAILABILITY_STATUS,
  DEGRADATION_STATUS,
} from './constants'
import {
  formatStatusBucketLength,
  getCurrentStatusBucketCount,
  getCurrentStatusLevel,
} from './lib/status-buckets'

/** How many groups are in each current status; statuses without a group are left out. */
export function StatusSummary(props: {
  groups: StatusGroup[]
  bucketSeconds: number
}) {
  const { t } = useTranslation()
  const labelKeys = props.groups.map(
    (group) =>
      AVAILABILITY_STATUS[
        getCurrentStatusLevel(group.history_24h, props.bucketSeconds)
      ].labelKey
  )

  return (
    <ul className='flex flex-wrap items-baseline gap-x-6 gap-y-1'>
      {AVAILABILITY_LEGEND_LEVELS.map((level) => {
        const status = AVAILABILITY_STATUS[level]
        const count = labelKeys.filter((key) => key === status.labelKey).length
        if (count === 0) return null
        return (
          <li key={level} className='flex items-baseline gap-2'>
            <span
              aria-hidden='true'
              className={cn(
                'size-2 self-center rounded-full',
                status.colorClassName
              )}
            />
            <span className='text-xl font-semibold'>{count}</span>
            <span className='text-muted-foreground text-sm'>
              {t(status.labelKey)}
            </span>
          </li>
        )
      })}
    </ul>
  )
}

/** Explains the timeline marks, the slot length and the current status. */
export function StatusLegend(props: {
  bucketSeconds: number
  slotSeconds: number
  hasDegradation: boolean
}) {
  const { t } = useTranslation()
  const rowClassName =
    'text-muted-foreground flex flex-wrap items-center gap-x-5 gap-y-1 text-xs'

  return (
    <div className='space-y-1.5'>
      <div className={rowClassName}>
        {AVAILABILITY_LEGEND_LEVELS.map((level) => {
          const status = AVAILABILITY_STATUS[level]
          return (
            <span key={level} className='flex items-center gap-1.5'>
              <span aria-hidden='true' className='flex h-6 w-1.5'>
                <span
                  className={cn(
                    'w-full',
                    status.colorClassName,
                    status.markClassName
                  )}
                />
              </span>
              {t(status.labelKey)}
            </span>
          )
        })}
        <span>
          {t('One bar per {{interval}}', {
            interval: formatStatusBucketLength(props.slotSeconds, t),
          })}
        </span>
        <span>
          {t('Current status covers the last {{interval}}', {
            interval: formatStatusBucketLength(
              getCurrentStatusBucketCount(props.bucketSeconds) *
                props.bucketSeconds,
              t
            ),
          })}
        </span>
      </div>
      {props.hasDegradation && (
        <div className={rowClassName}>
          <span>{t('Model degradation check: expected answer 21')}</span>
          {Object.values(DEGRADATION_STATUS).map((status) => (
            <span key={status.labelKey} className='flex items-center gap-1.5'>
              <span aria-hidden='true' className='flex h-3 w-1.5'>
                <span
                  className={cn(
                    'w-full',
                    status.colorClassName,
                    status.markClassName
                  )}
                />
              </span>
              {t(status.labelKey)}
            </span>
          ))}
        </div>
      )}
    </div>
  )
}
