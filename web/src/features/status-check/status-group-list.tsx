/*
Copyright (C) 2023-2026 QuantumNous

This program is free software: you can redistribute it and/or modify
it under the terms of the GNU Affero General Public License as published by
the Free Software Foundation, either version 3 of the License, or
(at your option) any later version.
*/
import dayjs from 'dayjs'
import { ChevronRight } from 'lucide-react'
import { memo, useEffect, useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'

import { HeartbeatBar, type HeartbeatBeat } from '@/components/heartbeat-bar'
import { formatLatency } from '@/features/performance-metrics/lib/format'
import type { StatusGroup } from '@/features/performance-metrics/types'
import { cn } from '@/lib/utils'

import { AVAILABILITY_STATUS } from './constants'
import {
  buildStatusSlots,
  formatStatusBucketRange,
  getCurrentStatusLevel,
  getStatusAxisTicks,
  getStatusLevel,
  getStatusSlotSeconds,
} from './lib/status-buckets'
import { StatusDegradationLine } from './status-degradation-line'
import { StatusLegend } from './status-legend'

/** Narrowest a timeline slot may get, mark and gap together. */
const MIN_SLOT_WIDTH_PX = 6
/** Timeline width assumed until the list has been measured. */
const DEFAULT_TIMELINE_WIDTH_PX = 720
/** From this width on the axis labels every third hour instead of every sixth. */
const DENSE_AXIS_MIN_WIDTH_PX = 560
/** Room an hour label needs on each side of its tick. */
const AXIS_LABEL_HALF_WIDTH_PX = 20
/** Room kept free at the right end of the axis for the "Now" label. */
const NOW_LABEL_WIDTH_PX = 68

// One grid for the header and every row: a stacked card on small screens, a
// table-like line with the timeline in the flexible column from `md` up.
const GRID_CLASS =
  'grid grid-cols-[minmax(0,1fr)_auto] gap-x-4 md:grid-cols-[fit-content(16rem)_minmax(0,1fr)_auto_auto_auto_auto] md:gap-x-5'
const SUBGRID_CLASS = 'col-span-full grid grid-cols-subgrid'
const TIMELINE_CELL_CLASS =
  'col-span-full md:col-span-1 md:col-start-2 md:row-start-1'

/**
 * Every group on one shared 24-hour timeline, so an incident that hits several
 * groups lines up vertically. The timeline covers the same window as the
 * availability figure beside it.
 */
export function StatusGroupList(props: {
  groups: StatusGroup[]
  /** Configured metrics bucket length of the history points. */
  bucketSeconds: number
  onSelectGroup: (group: StatusGroup) => void
}) {
  const { t } = useTranslation()
  const timelineRef = useRef<HTMLDivElement>(null)
  const [timelineWidth, setTimelineWidth] = useState(DEFAULT_TIMELINE_WIDTH_PX)

  useEffect(() => {
    const timeline = timelineRef.current
    if (!timeline) return
    const observer = new ResizeObserver((entries) => {
      const width = Math.round(entries[0]?.contentRect.width ?? 0)
      if (width > 0) setTimelineWidth(width)
    })
    observer.observe(timeline)
    return () => observer.disconnect()
  }, [])

  const slotSeconds = getStatusSlotSeconds(
    props.bucketSeconds,
    Math.floor(timelineWidth / MIN_SLOT_WIDTH_PX)
  )
  // Every group reports the same buckets, so the first one dates the axis.
  const startTs = buildStatusSlots(
    props.groups[0]?.history_24h ?? [],
    slotSeconds
  )[0]?.ts
  const ticks =
    startTs === undefined
      ? []
      : getStatusAxisTicks(
          startTs,
          timelineWidth >= DENSE_AXIS_MIN_WIDTH_PX ? 3 : 6
        )

  return (
    <div className='min-w-0 space-y-3'>
      <div
        className={cn(
          GRID_CLASS,
          'bg-card relative overflow-hidden rounded-lg border'
        )}
      >
        {/* Sits exactly on the timeline column, so it also measures it. The
            hour lines only show where that column holds nothing but marks. */}
        <div
          ref={timelineRef}
          aria-hidden='true'
          className='pointer-events-none absolute inset-x-0 top-9 bottom-0 col-span-full mx-4 md:col-span-1 md:col-start-2 md:mx-0'
        >
          {ticks.map((tick) => (
            <span
              key={tick.ts}
              className='bg-border absolute inset-y-0 hidden w-px md:block'
              style={{ left: `${tick.offset * 100}%` }}
            />
          ))}
        </div>
        <div
          aria-hidden='true'
          className={cn(
            SUBGRID_CLASS,
            'text-muted-foreground h-9 items-center border-b px-4 text-xs'
          )}
        >
          <span className='hidden md:block'>{t('Group')}</span>
          <div className={cn(TIMELINE_CELL_CLASS, 'relative h-full')}>
            {ticks.map((tick) => {
              const left = tick.offset * timelineWidth
              if (
                left < AXIS_LABEL_HALF_WIDTH_PX ||
                timelineWidth - left <
                  NOW_LABEL_WIDTH_PX + AXIS_LABEL_HALF_WIDTH_PX
              ) {
                return null
              }
              return (
                <span
                  key={tick.ts}
                  className='absolute top-1/2 -translate-x-1/2 -translate-y-1/2 font-mono tabular-nums'
                  style={{ left: `${tick.offset * 100}%` }}
                >
                  {dayjs.unix(tick.ts).format('HH:mm')}
                </span>
              )
            })}
            <span className='absolute top-1/2 right-0 -translate-y-1/2'>
              {t('Now')}
            </span>
          </div>
          <span className='hidden text-right md:block'>
            {t('Availability')}
          </span>
          <span className='hidden text-right md:block'>{t('First token')}</span>
          <span className='hidden text-right md:block'>{t('Cache')}</span>
          <span className='hidden size-4 md:block' />
        </div>
        <ul className={SUBGRID_CLASS}>
          {props.groups.map((group) => (
            <StatusGroupRow
              key={group.group}
              group={group}
              bucketSeconds={props.bucketSeconds}
              slotSeconds={slotSeconds}
              onSelectGroup={props.onSelectGroup}
            />
          ))}
        </ul>
      </div>
      <StatusLegend
        bucketSeconds={props.bucketSeconds}
        slotSeconds={slotSeconds}
        hasDegradation={props.groups.some(
          (group) => (group.degradation?.length ?? 0) > 0
        )}
      />
    </div>
  )
}

/**
 * One group: its current status and name, the 24-hour timeline, the summary
 * figures, then one line per configured degradation check model. The whole
 * row opens the group's history; timeline marks keep their own tooltips.
 */
const StatusGroupRow = memo(function StatusGroupRow(props: {
  group: StatusGroup
  bucketSeconds: number
  slotSeconds: number
  onSelectGroup: (group: StatusGroup) => void
}) {
  const { t } = useTranslation()
  const group = props.group
  const currentLevel = getCurrentStatusLevel(
    group.history_24h,
    props.bucketSeconds
  )
  const current = AVAILABILITY_STATUS[currentLevel]
  const isOperational = currentLevel === 'excellent' || currentLevel === 'good'
  const slots = buildStatusSlots(group.history_24h, props.slotSeconds)
  const degradation = group.degradation ?? []
  const beats: HeartbeatBeat[] = slots.map((slot) => {
    const status = AVAILABILITY_STATUS[getStatusLevel(slot)]
    const time = formatStatusBucketRange(slot.ts, props.slotSeconds)
    if (slot.requestCount === 0) {
      return {
        key: `${slot.ts}`,
        colorClassName: status.colorClassName,
        className: status.markClassName,
        label: `${time}: ${t(status.labelKey)}`,
      }
    }
    const rate = `${slot.availability.toFixed(2)}%`
    return {
      key: `${slot.ts}`,
      colorClassName: status.colorClassName,
      className: status.markClassName,
      label: `${time}: ${rate}`,
      detail: (
        <>
          <span className='font-medium'>{rate}</span>
          <span className='opacity-70'>{time}</span>
          {slot.avgTtftMs > 0 && (
            <span className='opacity-70'>
              {t('First token')}: {formatLatency(slot.avgTtftMs)}
            </span>
          )}
          {slot.probeFilled && (
            <span className='opacity-70'>
              {t('From model degradation checks')}
            </span>
          )}
        </>
      ),
    }
  })

  return (
    <li
      className={cn(
        SUBGRID_CLASS,
        'group/row hover:bg-muted/40 has-[button:active]:bg-muted/70 relative items-center gap-y-2 border-t px-4 py-2.5 first:border-t-0'
      )}
    >
      <div className='col-start-1 row-start-1 flex min-w-0 items-center gap-2.5'>
        <span
          aria-hidden='true'
          className={cn('size-2 shrink-0 rounded-full', current.colorClassName)}
        />
        <button
          type='button'
          // The pseudo-element makes the whole row the click target. The
          // app's press effect transforms active buttons, which would shrink
          // that target to the button itself mid-click, so it is switched off
          // here; the row darkens instead.
          className='focus-visible:outline-primary min-w-0 truncate rounded-sm text-left text-sm font-medium after:absolute after:inset-0 focus-visible:outline-2 focus-visible:outline-offset-2 active:transform-none!'
          onClick={() => props.onSelectGroup(group)}
          aria-label={t('View {{group}} status history', {
            group: group.group,
          })}
        >
          {group.group}
        </button>
        <span
          className={cn(
            'shrink-0 text-xs',
            isOperational ? 'sr-only' : 'text-muted-foreground'
          )}
        >
          {t(current.labelKey)}
        </span>
      </div>
      <div className={cn(TIMELINE_CELL_CLASS, 'relative z-10 row-start-2')}>
        <HeartbeatBar beats={beats} label={t('Availability')} className='h-6' />
      </div>
      <span className='col-start-2 row-start-1 text-right font-mono text-sm font-medium tabular-nums md:col-start-3'>
        <span className='sr-only'>{t('Availability')} </span>
        {group.request_count > 0 ? `${group.availability.toFixed(1)}%` : '—'}
      </span>
      <span className='text-muted-foreground col-start-1 row-start-3 font-mono text-xs tabular-nums md:col-start-4 md:row-start-1 md:text-right md:text-sm'>
        <span className='font-sans md:sr-only'>{t('First token')} </span>
        {formatLatency(group.avg_ttft_ms)}
      </span>
      <span className='text-muted-foreground col-start-2 row-start-3 text-right font-mono text-xs tabular-nums md:col-start-5 md:row-start-1 md:text-sm'>
        <span className='font-sans md:sr-only'>{t('Cache')} </span>
        {group.cache_input_tokens > 0
          ? `${group.cache_hit_rate.toFixed(1)}%`
          : '—'}
      </span>
      <ChevronRight
        aria-hidden='true'
        className='text-muted-foreground/60 group-hover/row:text-foreground hidden size-4 transition-colors md:col-start-6 md:row-start-1 md:block'
      />
      {degradation.length > 0 && (
        <ul
          className={cn(SUBGRID_CLASS, 'row-start-4 gap-y-1.5 md:row-start-2')}
          aria-label={t('Model degradation for {{group}}', {
            group: group.group,
          })}
        >
          {degradation.map((item) => (
            <StatusDegradationLine
              key={`${item.model}:${item.method ?? 'candy'}:${item.effort}`}
              item={item}
              startTs={slots[0]?.ts ?? 0}
              slotSeconds={props.slotSeconds}
              slotCount={slots.length}
            />
          ))}
        </ul>
      )}
    </li>
  )
})
