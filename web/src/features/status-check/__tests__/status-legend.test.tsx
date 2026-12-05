/*
Copyright (C) 2023-2026 QuantumNous

This program is free software: you can redistribute it and/or modify
it under the terms of the GNU Affero General Public License as published by
the Free Software Foundation, either version 3 of the License, or
(at your option) any later version.
*/
import { cleanup, render, screen, within } from '@testing-library/react'
import { afterEach, describe, expect, it } from 'vitest'

import { StatusLegend, StatusSummary } from '../status-legend'
import { buildGroup, buildHistory, HOUR } from './status-fixtures'

afterEach(cleanup)

function getCount(statusLabel: string): string | null | undefined {
  const item = screen.getByText(statusLabel).closest('li')
  if (!item) throw new Error(`no summary entry for ${statusLabel}`)
  return within(item).getByText(/^\d+$/).textContent
}

describe('StatusSummary', () => {
  it('counts the groups in each current status and leaves out statuses without groups', () => {
    render(
      <StatusSummary
        groups={[
          buildGroup({ group: 'a' }),
          buildGroup({
            group: 'b',
            history_24h: buildHistory(24, HOUR, {
              23: { request_count: 20, availability: 95 },
            }),
          }),
          buildGroup({
            group: 'c',
            history_24h: buildHistory(24, HOUR, {
              23: { request_count: 10, availability: 0 },
            }),
          }),
          buildGroup({
            group: 'd',
            history_24h: buildHistory(24, HOUR, {
              2: { request_count: 10, availability: 0 },
            }),
          }),
        ]}
        bucketSeconds={HOUR}
      />
    )

    expect(getCount('Operational')).toBe('2')
    expect(getCount('Down')).toBe('1')
    expect(getCount('No requests')).toBe('1')
    expect(screen.queryByText('Degraded')).toBeNull()
  })
})

describe('StatusLegend', () => {
  it('states the mark length and the current status window for 5-minute buckets', () => {
    render(
      <StatusLegend bucketSeconds={300} slotSeconds={600} hasDegradation />
    )

    expect(screen.getByText('One bar per 10 min')).toBeInTheDocument()
    expect(
      screen.getByText('Current status covers the last 30 min')
    ).toBeInTheDocument()
    for (const label of [
      'Operational',
      'Degraded',
      'Down',
      'No requests',
      'Not degraded',
      'Check failed',
      'Model degraded',
    ]) {
      expect(screen.getByText(label)).toBeInTheDocument()
    }
  })

  it('covers two buckets and omits the degradation key when buckets are hourly without checks', () => {
    render(
      <StatusLegend
        bucketSeconds={HOUR}
        slotSeconds={HOUR}
        hasDegradation={false}
      />
    )

    expect(screen.getByText('One bar per 1 h')).toBeInTheDocument()
    expect(
      screen.getByText('Current status covers the last 2 h')
    ).toBeInTheDocument()
    expect(screen.queryByText('Model degraded')).toBeNull()
  })
})
