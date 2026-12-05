/*
Copyright (C) 2023-2026 QuantumNous

This program is free software: you can redistribute it and/or modify
it under the terms of the GNU Affero General Public License as published by
the Free Software Foundation, either version 3 of the License, or
(at your option) any later version.
*/
import dayjs from 'dayjs'
import type { TFunction } from 'i18next'
import { describe, expect, it } from 'vitest'

import {
  buildStatusSlots,
  formatStatusBucketLength,
  getCurrentStatusLevel,
  getStatusAxisTicks,
  getStatusLevel,
  getStatusSlotSeconds,
} from '../lib/status-buckets'
import { buildHistory, HOUR, LAST_HOUR } from './status-fixtures'

const t = ((key: string, options?: { count?: number }) =>
  key.replace('{{count}}', String(options?.count))) as unknown as TFunction

describe('getStatusLevel', () => {
  it('caps a low-availability span with a successful request at warning', () => {
    expect(getStatusLevel({ requestCount: 10, availability: 10 })).toBe(
      'warning'
    )
  })

  it('shows a span without any successful request as critical', () => {
    expect(getStatusLevel({ requestCount: 10, availability: 0 })).toBe(
      'critical'
    )
  })

  it('keeps healthy spans at their own level', () => {
    expect(getStatusLevel({ requestCount: 3, availability: 100 })).toBe(
      'excellent'
    )
    expect(getStatusLevel({ requestCount: 20, availability: 95 })).toBe('good')
  })

  it('reports a span without requests as unknown', () => {
    expect(getStatusLevel({ requestCount: 0, availability: 0 })).toBe('unknown')
  })
})

describe('getStatusSlotSeconds', () => {
  it.each([
    [300, 288, 300],
    [300, 150, 600],
    [300, 100, 900],
    [300, 50, 1800],
    [60, 150, 600],
    [3600, 150, 3600],
    [3600, 10, 10800],
  ])(
    'fits %i-second buckets into at most %i slots with %i-second slots',
    (bucketSeconds, maxSlots, expected) => {
      expect(getStatusSlotSeconds(bucketSeconds, maxSlots)).toBe(expected)
    }
  )

  it('falls back to the longest slot when even that does not fit', () => {
    expect(getStatusSlotSeconds(300, 2)).toBe(21600)
  })
})

describe('buildStatusSlots', () => {
  it('covers exactly 24 hours ending with the slot of the newest bucket', () => {
    const newestTs = LAST_HOUR + 300
    const slots = buildStatusSlots(buildHistory(288, 300, {}, newestTs), 600)

    expect(slots).toHaveLength(144)
    expect(slots.at(-1)?.ts).toBe(LAST_HOUR)
    expect(slots[0].ts).toBe(LAST_HOUR - 143 * 600)
    expect(slots.every((slot) => slot.requestCount === 0)).toBe(true)
  })

  it('weights the buckets of a slot by their request count', () => {
    const slots = buildStatusSlots(
      buildHistory(
        288,
        300,
        {
          286: {
            request_count: 10,
            availability: 100,
            avg_ttft_ms: 400,
            ttft_sample_count: 10,
          },
          287: { request_count: 30, availability: 0 },
        },
        LAST_HOUR + 300
      ),
      600
    )

    expect(slots.at(-1)).toEqual({
      ts: LAST_HOUR,
      requestCount: 40,
      availability: 25,
      avgTtftMs: 400,
      probeFilled: false,
    })
  })

  it('marks a slot as probe-filled only when no bucket had real requests', () => {
    const slots = buildStatusSlots(
      buildHistory(
        288,
        300,
        {
          284: { request_count: 1, availability: 100, probe_filled: true },
          286: { request_count: 1, availability: 100, probe_filled: true },
          287: { request_count: 5, availability: 100 },
        },
        LAST_HOUR + 300
      ),
      600
    )

    expect(slots.at(-2)?.probeFilled).toBe(true)
    expect(slots.at(-1)?.probeFilled).toBe(false)
  })

  it('returns no slots without history', () => {
    expect(buildStatusSlots([], 600)).toEqual([])
  })
})

describe('getCurrentStatusLevel', () => {
  it('ignores failures older than the newest 30 minutes of 5-minute buckets', () => {
    const history = buildHistory(288, 300, {
      281: { request_count: 50, availability: 0 },
      287: { request_count: 5, availability: 100 },
    })

    expect(getCurrentStatusLevel(history, 300)).toBe('excellent')
  })

  it('weights the recent buckets by their request count', () => {
    const history = buildHistory(288, 300, {
      285: { request_count: 30, availability: 0 },
      287: { request_count: 10, availability: 100 },
    })

    expect(getCurrentStatusLevel(history, 300)).toBe('warning')
  })

  it('uses the newest two buckets when buckets are hourly', () => {
    const history = buildHistory(24, HOUR, {
      21: { request_count: 10, availability: 100 },
      22: { request_count: 10, availability: 0 },
    })

    expect(getCurrentStatusLevel(history, HOUR)).toBe('critical')
  })

  it('is unknown when the recent buckets had no requests', () => {
    const history = buildHistory(24, HOUR, {
      10: { request_count: 10, availability: 100 },
    })

    expect(getCurrentStatusLevel(history, HOUR)).toBe('unknown')
  })
})

describe('getStatusAxisTicks', () => {
  it('returns the local clock hours divisible by the step with their offsets', () => {
    const startTs = dayjs('2026-01-15T10:20:00').unix()

    const ticks = getStatusAxisTicks(startTs, 6)

    expect(ticks.map((tick) => dayjs.unix(tick.ts).format('HH:mm'))).toEqual([
      '12:00',
      '18:00',
      '00:00',
      '06:00',
    ])
    expect(ticks[0].offset).toBeCloseTo(100 / 1440)
    expect(ticks[3].offset).toBeCloseTo((100 + 18 * 60) / 1440)
  })

  it('leaves out a tick on the very start of the window', () => {
    const startTs = dayjs('2026-01-15T12:00:00').unix()

    const ticks = getStatusAxisTicks(startTs, 6)

    expect(ticks.map((tick) => dayjs.unix(tick.ts).format('HH:mm'))).toEqual([
      '18:00',
      '00:00',
      '06:00',
    ])
  })
})

describe('formatStatusBucketLength', () => {
  it.each([
    [60, '1 min'],
    [300, '5 min'],
    [3600, '1 h'],
  ])('formats %i seconds as %s', (seconds, expected) => {
    expect(formatStatusBucketLength(seconds, t)).toBe(expected)
  })
})
