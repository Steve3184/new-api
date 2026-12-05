/*
Copyright (C) 2023-2026 QuantumNous

This program is free software: you can redistribute it and/or modify
it under the terms of the GNU Affero General Public License as published by
the Free Software Foundation, either version 3 of the License, or
(at your option) any later version.
*/
import {
  getSuccessRateLevelDotClass,
  type SuccessRateLevel,
} from '@/features/performance-metrics/lib/format'
import type { StatusDegradationCheckStatus } from '@/features/performance-metrics/types'

type StatusMark = {
  labelKey: string
  colorClassName: string
  /** Shape of the timeline mark: the worse the status, the taller the mark. */
  markClassName: string
}

/**
 * How each availability level is named and drawn. Healthy spans stay a low,
 * quiet line so that failures stand out by height as well as by color.
 */
export const AVAILABILITY_STATUS: Record<SuccessRateLevel, StatusMark> = {
  excellent: {
    labelKey: 'Operational',
    colorClassName: getSuccessRateLevelDotClass('excellent'),
    markClassName: 'h-2 self-center rounded-full',
  },
  good: {
    labelKey: 'Operational',
    colorClassName: getSuccessRateLevelDotClass('good'),
    markClassName: 'h-2 self-center rounded-full',
  },
  warning: {
    labelKey: 'Degraded',
    colorClassName: getSuccessRateLevelDotClass('warning'),
    markClassName: 'h-4 self-center rounded-full',
  },
  critical: {
    labelKey: 'Down',
    colorClassName: getSuccessRateLevelDotClass('critical'),
    markClassName: 'rounded-full',
  },
  unknown: {
    labelKey: 'No requests',
    colorClassName: 'bg-muted-foreground/30',
    markClassName: 'h-0.5 self-center rounded-full',
  },
}

/** One level per distinct availability status, in legend order. */
export const AVAILABILITY_LEGEND_LEVELS: SuccessRateLevel[] = [
  'excellent',
  'warning',
  'critical',
  'unknown',
]

/** Degradation check results, mildest first; marks sit on a 12px line. */
export const DEGRADATION_STATUS: Record<
  StatusDegradationCheckStatus,
  StatusMark
> = {
  passed: {
    labelKey: 'Not degraded',
    colorClassName: 'bg-emerald-500',
    markClassName: 'h-1 self-center rounded-full',
  },
  error: {
    labelKey: 'Check failed',
    colorClassName: 'bg-amber-500',
    markClassName: 'h-2 self-center rounded-full',
  },
  degraded: {
    labelKey: 'Model degraded',
    colorClassName: 'bg-red-500',
    markClassName: 'rounded-full',
  },
}

/** Check results, worst first; a timeline slot shows its worst check. */
export const DEGRADATION_SEVERITY: StatusDegradationCheckStatus[] = [
  'degraded',
  'error',
  'passed',
]

/** A timeline slot that holds no degradation check. */
export const NO_CHECK_MARK: StatusMark = {
  labelKey: 'No data',
  colorClassName: 'bg-muted-foreground/20',
  markClassName: 'h-0.5 self-center rounded-full',
}
