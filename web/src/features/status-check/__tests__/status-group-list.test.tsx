/*
Copyright (C) 2023-2026 QuantumNous

This program is free software: you can redistribute it and/or modify
it under the terms of the GNU Affero General Public License as published by
the Free Software Foundation, either version 3 of the License, or
(at your option) any later version.
*/
import { cleanup, render, screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import dayjs from 'dayjs'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

import { StatusGroupList } from '../status-group-list'
import { buildGroup, buildHistory, HOUR, LAST_HOUR } from './status-fixtures'

const getAnimationsDescriptor = Object.getOwnPropertyDescriptor(
  Element.prototype,
  'getAnimations'
)

beforeEach(() => {
  Object.defineProperty(Element.prototype, 'getAnimations', {
    configurable: true,
    value: () => [],
  })
})

afterEach(() => {
  cleanup()
  vi.unstubAllGlobals()
  if (getAnimationsDescriptor) {
    Object.defineProperty(
      Element.prototype,
      'getAnimations',
      getAnimationsDescriptor
    )
  } else {
    Reflect.deleteProperty(Element.prototype, 'getAnimations')
  }
})

/** Makes every observed element report the given content width. */
function mockObservedWidth(width: number) {
  vi.stubGlobal(
    'ResizeObserver',
    class {
      callback: ResizeObserverCallback
      constructor(callback: ResizeObserverCallback) {
        this.callback = callback
      }
      observe(target: Element) {
        this.callback(
          [{ target, contentRect: { width } } as ResizeObserverEntry],
          this as unknown as ResizeObserver
        )
      }
      unobserve() {}
      disconnect() {}
    }
  )
}

function getGroupRow(group: string): HTMLElement {
  const row = screen
    .getByRole('button', { name: `View ${group} status history` })
    .closest('li')
  if (!row) throw new Error(`no row for ${group}`)
  return row
}

describe('StatusGroupList', () => {
  it('draws one mark per hour across the whole 24 hours when buckets are hourly', () => {
    render(
      <StatusGroupList
        groups={[
          buildGroup({
            history_24h: buildHistory(24, HOUR, {
              0: { request_count: 4, availability: 50 },
              23: { request_count: 10, availability: 99.5 },
            }),
          }),
        ]}
        bucketSeconds={HOUR}
        onSelectGroup={vi.fn()}
      />
    )

    const timeline = screen.getByRole('img', { name: 'Availability' })
    expect(within(timeline).getAllByLabelText(/: /)).toHaveLength(24)
    expect(within(timeline).getAllByLabelText(/: No requests$/)).toHaveLength(
      22
    )
    expect(within(timeline).getByLabelText(/: 50\.00%$/)).toBeInTheDocument()
    expect(within(timeline).getByLabelText(/: 99\.50%$/)).toBeInTheDocument()
  })

  it('merges 5-minute buckets into half-hour marks when the timeline is narrow', () => {
    // 300px fit 50 marks of 6px, and 48 half hours are the first that fit.
    mockObservedWidth(300)
    render(
      <StatusGroupList
        groups={[
          buildGroup({
            history_24h: buildHistory(288, 300, {
              285: { request_count: 10, availability: 100 },
              286: { request_count: 30, availability: 0 },
            }),
          }),
        ]}
        bucketSeconds={300}
        onSelectGroup={vi.fn()}
      />
    )

    const timeline = screen.getByRole('img', { name: 'Availability' })
    expect(within(timeline).getAllByLabelText(/: /)).toHaveLength(48)
    expect(within(timeline).getByLabelText(/: 25\.00%$/)).toBeInTheDocument()
    expect(screen.getByText('One bar per 30 min')).toBeInTheDocument()
  })

  it('labels each mark with its own time range when every 5-minute bucket fits', () => {
    mockObservedWidth(1800)
    render(
      <StatusGroupList
        groups={[
          buildGroup({
            history_24h: buildHistory(288, 300, {
              287: { request_count: 4, availability: 100 },
            }),
          }),
        ]}
        bucketSeconds={300}
        onSelectGroup={vi.fn()}
      />
    )

    const timeline = screen.getByRole('img', { name: 'Availability' })
    const start = dayjs.unix(LAST_HOUR).format('YYYY-MM-DD HH:mm')
    const end = dayjs.unix(LAST_HOUR + 300).format('HH:mm')
    expect(within(timeline).getAllByLabelText(/: /)).toHaveLength(288)
    expect(
      within(timeline).getByLabelText(`${start}–${end}: 100.00%`)
    ).toBeInTheDocument()
  })

  it('labels the shared axis with clock hours and its newest end', () => {
    render(
      <StatusGroupList
        groups={[buildGroup({})]}
        bucketSeconds={HOUR}
        onSelectGroup={vi.fn()}
      />
    )

    const hourLabels = screen.getAllByText(/^\d\d:\d\d$/)
    expect(hourLabels.length).toBeGreaterThan(0)
    for (const label of hourLabels) {
      expect(Number(label.textContent?.slice(0, 2)) % 3).toBe(0)
    }
    expect(screen.getByText('Now')).toBeInTheDocument()
  })

  it('names the current status beside the group only when it is not operational', () => {
    render(
      <StatusGroupList
        groups={[
          buildGroup({ group: 'healthy' }),
          buildGroup({
            group: 'broken',
            history_24h: buildHistory(24, HOUR, {
              10: { request_count: 10, availability: 100 },
              23: { request_count: 10, availability: 0 },
            }),
          }),
          buildGroup({
            group: 'quiet',
            history_24h: buildHistory(24, HOUR, {
              10: { request_count: 10, availability: 100 },
            }),
          }),
        ]}
        bucketSeconds={HOUR}
        onSelectGroup={vi.fn()}
      />
    )

    expect(within(getGroupRow('healthy')).getByText('Operational')).toHaveClass(
      'sr-only'
    )
    expect(within(getGroupRow('broken')).getByText('Down')).not.toHaveClass(
      'sr-only'
    )
    expect(
      within(getGroupRow('quiet')).getByText('No requests')
    ).not.toHaveClass('sr-only')
  })

  it('shows availability, first token and cache per group and opens history on click', async () => {
    const onSelectGroup = vi.fn()
    const group = buildGroup({ group: 'default' })
    render(
      <StatusGroupList
        groups={[group]}
        bucketSeconds={HOUR}
        onSelectGroup={onSelectGroup}
      />
    )

    const row = getGroupRow('default')
    expect(within(row).getByText('99.5%')).toBeVisible()
    expect(within(row).getByText('First token')).toBeInTheDocument()
    expect(within(row).getByText('640ms')).toBeVisible()
    expect(within(row).getByText('Cache')).toBeInTheDocument()
    expect(within(row).getByText('37.5%')).toBeVisible()
    await userEvent.click(
      screen.getByRole('button', { name: 'View default status history' })
    )

    expect(onSelectGroup).toHaveBeenCalledWith(group)
  })

  it('keeps the row-wide click target in place while the row button is pressed', () => {
    render(
      <StatusGroupList
        groups={[buildGroup({ group: 'default' })]}
        bucketSeconds={HOUR}
        onSelectGroup={vi.fn()}
      />
    )

    // The app shrinks every pressed button with a transform. A transformed
    // button would pull its row-wide pseudo-element back to its own box, and
    // releasing the mouse anywhere else in the row would miss the button.
    expect(
      screen.getByRole('button', { name: 'View default status history' })
    ).toHaveClass('after:absolute', 'after:inset-0', 'active:transform-none!')
  })

  it('shows dashes instead of figures for a group without requests', () => {
    render(
      <StatusGroupList
        groups={[
          buildGroup({
            request_count: 0,
            availability: 0,
            avg_ttft_ms: 0,
            cache_input_tokens: 0,
            history_24h: buildHistory(24, HOUR, {}),
          }),
        ]}
        bucketSeconds={HOUR}
        onSelectGroup={vi.fn()}
      />
    )

    expect(within(getGroupRow('default')).getAllByText('—')).toHaveLength(3)
  })

  it('renders configured models as lines inside their group without detail buttons', () => {
    render(
      <StatusGroupList
        groups={[
          buildGroup({
            group: 'vip',
            degradation: [
              {
                model: 'gpt-5.5',
                method: 'fingerprint',
                effort: 'high',
                pass_rate: 50,
                judged_count: 2,
                checks: [
                  {
                    ts: LAST_HOUR - 2 * HOUR + 60,
                    status: 'passed',
                    answer: 'gpt-5.5',
                    latency_ms: 900,
                  },
                  {
                    ts: LAST_HOUR + 60,
                    status: 'degraded',
                    answer: 'gpt-5.4',
                    latency_ms: 400,
                  },
                ],
              },
              {
                model: 'gpt-6.3-astra',
                method: 'astra',
                effort: '',
                pass_rate: 0,
                judged_count: 0,
                checks: [],
              },
            ],
          }),
          buildGroup({ group: 'default' }),
        ]}
        bucketSeconds={HOUR}
        onSelectGroup={vi.fn()}
      />
    )

    const modelList = screen.getByRole('list', {
      name: 'Model degradation for vip',
    })
    const lines = within(modelList).getAllByRole('listitem')
    expect(lines).toHaveLength(2)
    expect(within(lines[0]).getByText('gpt-5.5')).toBeVisible()
    expect(within(lines[0]).getByText('(high)')).toBeVisible()
    expect(within(lines[0]).getByText('50.0%')).toBeVisible()
    expect(within(lines[0]).getByText('Not degraded')).toBeInTheDocument()
    expect(
      within(lines[0]).getByLabelText(/^Model degraded: /)
    ).toBeInTheDocument()
    expect(
      within(lines[0]).getByLabelText(/^Not degraded: /)
    ).toBeInTheDocument()
    expect(
      within(lines[0]).getByText('Model fingerprint detection')
    ).toBeVisible()
    expect(within(lines[1]).getByText('6.3 Astra test')).toBeVisible()
    expect(within(lines[1]).queryByText('(Model default)')).toBeNull()
    expect(within(lines[1]).getByText('—')).toBeVisible()
    expect(within(modelList).queryByRole('button')).toBeNull()
    expect(
      screen.getAllByRole('list', { name: /Model degradation/ })
    ).toHaveLength(1)
  })

  it('labels an auto row and shows only the answers a fingerprint decided', async () => {
    const user = userEvent.setup()
    render(
      <StatusGroupList
        groups={[
          buildGroup({
            degradation: [
              {
                model: 'gpt-6.3-astra',
                method: 'auto',
                effort: '',
                pass_rate: 50,
                judged_count: 2,
                checks: [
                  {
                    ts: LAST_HOUR - HOUR + 60,
                    status: 'degraded',
                    answer: 'disabled',
                    latency_ms: 900,
                  },
                  {
                    ts: LAST_HOUR + 60,
                    status: 'passed',
                    answer: 'gpt-6.3-astra',
                    latency_ms: 400,
                  },
                ],
              },
            ],
          }),
        ]}
        bucketSeconds={HOUR}
        onSelectGroup={vi.fn()}
      />
    )

    const checks = screen.getByRole('img', {
      name: 'Degradation checks for gpt-6.3-astra',
    })
    expect(screen.getByText('Auto')).toBeVisible()
    await user.hover(within(checks).getByLabelText(/^Model degraded: /))
    expect(await screen.findByText('Model degraded')).toBeVisible()
    expect(screen.queryByText(/disabled/)).toBeNull()
    await user.unhover(within(checks).getByLabelText(/^Model degraded: /))
    await user.hover(within(checks).getByLabelText(/^Not degraded: /))
    expect(
      await screen.findByText('Closest match: gpt-6.3-astra')
    ).toBeVisible()
  })

  it('places checks on the group timeline, drops older ones and shows the worst check of an hour', () => {
    render(
      <StatusGroupList
        groups={[
          buildGroup({
            degradation: [
              {
                model: 'gpt-5',
                effort: 'high',
                pass_rate: 50,
                judged_count: 2,
                checks: [
                  {
                    ts: LAST_HOUR - 30 * HOUR,
                    status: 'error',
                    answer: '',
                    latency_ms: 0,
                  },
                  {
                    ts: LAST_HOUR + 60,
                    status: 'passed',
                    answer: '21',
                    latency_ms: 900,
                  },
                  {
                    ts: LAST_HOUR + 1800,
                    status: 'degraded',
                    answer: '29',
                    latency_ms: 400,
                  },
                ],
              },
            ],
          }),
        ]}
        bucketSeconds={HOUR}
        onSelectGroup={vi.fn()}
      />
    )

    const checks = screen.getByRole('img', {
      name: 'Degradation checks for gpt-5',
    })
    expect(within(checks).getAllByLabelText(/: /)).toHaveLength(24)
    expect(within(checks).getAllByLabelText(/: No data$/)).toHaveLength(23)
    expect(within(checks).getAllByLabelText(/^Model degraded: /)).toHaveLength(
      1
    )
    expect(within(checks).queryByLabelText(/^Check failed: /)).toBeNull()
    expect(within(checks).queryByLabelText(/^Not degraded: /)).toBeNull()
  })
})
