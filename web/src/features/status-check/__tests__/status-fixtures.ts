/*
Copyright (C) 2023-2026 QuantumNous

This program is free software: you can redistribute it and/or modify
it under the terms of the GNU Affero General Public License as published by
the Free Software Foundation, either version 3 of the License, or
(at your option) any later version.
*/
import type {
  StatusGroup,
  StatusHistoryPoint,
} from '@/features/performance-metrics/types'

export const HOUR = 3600
/** A bucket start that is on the hour, so every slot length aligns with it. */
export const LAST_HOUR = 1_760_000_400

/**
 * `count` consecutive buckets ending with the one that starts at `lastTs`.
 * Buckets are empty unless `filled` gives their index a sample.
 */
export function buildHistory(
  count: number,
  bucketSeconds: number,
  filled: Record<number, Partial<StatusHistoryPoint>>,
  lastTs = LAST_HOUR
): StatusHistoryPoint[] {
  return Array.from({ length: count }, (_, index) => ({
    ts: lastTs - (count - 1 - index) * bucketSeconds,
    request_count: 0,
    availability: 0,
    probe_filled: false,
    avg_latency_ms: 0,
    avg_ttft_ms: 0,
    ttft_sample_count: 0,
    avg_tps: 0,
    cache_hit_rate: 0,
    cache_sample_count: 0,
    cache_input_tokens: 0,
    ...filled[index],
  }))
}

/** A healthy group with hourly buckets and traffic in the newest hour. */
export function buildGroup(overrides: Partial<StatusGroup>): StatusGroup {
  return {
    group: 'default',
    availability: 99.5,
    avg_latency_ms: 820,
    avg_ttft_ms: 640,
    cache_hit_rate: 37.5,
    cache_sample_count: 10,
    cache_input_tokens: 1000,
    request_count: 10,
    availability_24h: [99.5],
    history_24h: buildHistory(24, HOUR, {
      23: { request_count: 10, availability: 99.5 },
    }),
    beats: [],
    ...overrides,
  }
}
