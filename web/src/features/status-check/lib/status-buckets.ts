/*
Copyright (C) 2023-2026 QuantumNous

This program is free software: you can redistribute it and/or modify
it under the terms of the GNU Affero General Public License as published by
the Free Software Foundation, either version 3 of the License, or
(at your option) any later version.
*/
import dayjs from 'dayjs'
import type { TFunction } from 'i18next'

import {
  getSuccessRateLevel,
  type SuccessRateLevel,
} from '@/features/performance-metrics/lib/format'
import type { StatusHistoryPoint } from '@/features/performance-metrics/types'

const HOUR_SECONDS = 3600
const DAY_SECONDS = 24 * HOUR_SECONDS

/** Lengths one timeline slot may cover, shortest first; each divides a day. */
const SLOT_SECONDS_STEPS = [
  60, 120, 300, 600, 900, 1800, 3600, 7200, 10800, 21600,
]

/** A group's current status covers at least this many seconds of buckets. */
const CURRENT_STATUS_SECONDS = 1800

/** The metrics buckets of one timeline slot, merged by request count. */
export type StatusSlot = {
  ts: number
  requestCount: number
  availability: number
  avgTtftMs: number
  /** Every bucket with data in the slot came from degradation checks. */
  probeFilled: boolean
}

/**
 * Shortest slot length that is a whole number of buckets and fits a day into
 * at most `maxSlots` slots.
 */
export function getStatusSlotSeconds(
  bucketSeconds: number,
  maxSlots: number
): number {
  const steps = SLOT_SECONDS_STEPS.filter(
    (step) => step >= bucketSeconds && step % bucketSeconds === 0
  )
  return (
    steps.find((step) => DAY_SECONDS / step <= maxSlots) ??
    steps.at(-1) ??
    bucketSeconds
  )
}

/**
 * Merges the history buckets into clock-aligned slots that cover the 24 hours
 * ending with the newest bucket, oldest first. Empty slots are kept.
 */
export function buildStatusSlots(
  points: StatusHistoryPoint[],
  slotSeconds: number
): StatusSlot[] {
  const newest = points.at(-1)
  if (!newest) return []
  const slotCount = Math.ceil(DAY_SECONDS / slotSeconds)
  const startTs =
    newest.ts - (newest.ts % slotSeconds) - (slotCount - 1) * slotSeconds
  const slots = Array.from({ length: slotCount }, (_, index) => ({
    ts: startTs + index * slotSeconds,
    requestCount: 0,
    successWeight: 0,
    ttftWeight: 0,
    ttftCount: 0,
    realRequestCount: 0,
  }))
  for (const point of points) {
    const slot = slots[Math.floor((point.ts - startTs) / slotSeconds)]
    if (!slot || point.request_count === 0) continue
    slot.requestCount += point.request_count
    slot.successWeight += point.availability * point.request_count
    slot.ttftWeight += point.avg_ttft_ms * point.ttft_sample_count
    slot.ttftCount += point.ttft_sample_count
    if (!point.probe_filled) slot.realRequestCount += point.request_count
  }
  return slots.map((slot) => ({
    ts: slot.ts,
    requestCount: slot.requestCount,
    availability:
      slot.requestCount > 0 ? slot.successWeight / slot.requestCount : 0,
    avgTtftMs: slot.ttftCount > 0 ? slot.ttftWeight / slot.ttftCount : 0,
    probeFilled: slot.requestCount > 0 && slot.realRequestCount === 0,
  }))
}

/**
 * Health level of a span of requests. A span without requests is unknown, and
 * one with at least one successful final request is degraded at worst, never
 * down.
 */
export function getStatusLevel(
  span: Pick<StatusSlot, 'requestCount' | 'availability'>
): SuccessRateLevel {
  if (span.requestCount === 0) return 'unknown'
  const level = getSuccessRateLevel(span.availability)
  if (level === 'critical' && span.availability > 0) return 'warning'
  return level
}

/** How many of the newest buckets make up a group's current status. */
export function getCurrentStatusBucketCount(bucketSeconds: number): number {
  return Math.max(2, Math.ceil(CURRENT_STATUS_SECONDS / bucketSeconds))
}

/** Health level of a group's newest buckets, weighted by request count. */
export function getCurrentStatusLevel(
  points: StatusHistoryPoint[],
  bucketSeconds: number
): SuccessRateLevel {
  let requestCount = 0
  let successWeight = 0
  for (const point of points.slice(
    -getCurrentStatusBucketCount(bucketSeconds)
  )) {
    requestCount += point.request_count
    successWeight += point.availability * point.request_count
  }
  return getStatusLevel({
    requestCount,
    availability: requestCount > 0 ? successWeight / requestCount : 0,
  })
}

/**
 * Local clock hours divisible by `stepHours` inside the 24 hours starting at
 * `startTs`; `offset` is each tick's share of the way through that window.
 */
export function getStatusAxisTicks(
  startTs: number,
  stepHours: number
): { ts: number; offset: number }[] {
  const ticks: { ts: number; offset: number }[] = []
  const firstHourTs = startTs - (startTs % HOUR_SECONDS) + HOUR_SECONDS
  for (let ts = firstHourTs; ts < startTs + DAY_SECONDS; ts += HOUR_SECONDS) {
    if (dayjs.unix(ts).hour() % stepHours !== 0) continue
    ticks.push({ ts, offset: (ts - startTs) / DAY_SECONDS })
  }
  return ticks
}

/** Time range covered by the bucket starting at `ts`, e.g. `10-23 10:05–10:10`. */
export function formatStatusBucketRange(
  ts: number,
  bucketSeconds: number
): string {
  const start = dayjs.unix(ts)
  const end = dayjs.unix(ts + bucketSeconds)
  return `${start.format('YYYY-MM-DD HH:mm')}–${end.format('HH:mm')}`
}

/** Bucket length as a short duration, e.g. `5 min` or `1 h`. */
export function formatStatusBucketLength(
  bucketSeconds: number,
  t: TFunction
): string {
  if (bucketSeconds % HOUR_SECONDS === 0) {
    return t('{{count}} h', { count: bucketSeconds / HOUR_SECONDS })
  }
  return t('{{count}} min', { count: Math.max(1, bucketSeconds / 60) })
}
