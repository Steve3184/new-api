/*
Copyright (C) 2023-2026 QuantumNous

This program is free software: you can redistribute it and/or modify
it under the terms of the GNU Affero General Public License as
published by the Free Software Foundation, either version 3 of the
License, or (at your option) any later version.

This program is distributed in the hope that it will be useful,
but WITHOUT ANY WARRANTY; without even the implied warranty of
MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the
GNU Affero General Public License for more details.

You should have received a copy of the GNU Affero General Public License
along with this program. If not, see <https://www.gnu.org/licenses/>.

For commercial licensing, please contact support@quantumnous.com
*/
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { cleanup, render, screen, within } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

import { api } from '@/lib/api'
import { useAuthStore } from '@/stores/auth-store'

import { UsageMetricsPanel } from '../usage-metrics-panel'

let client: QueryClient
let getSpy: ReturnType<typeof vi.spyOn>

function mockStats(data: Record<string, number>) {
  getSpy = vi
    .spyOn(api, 'get')
    .mockResolvedValue({ data: { success: true, data } })
}

function renderPanel(role: number) {
  useAuthStore.getState().auth.setUser({ id: 1, username: 'metrics', role })
  render(
    <QueryClientProvider client={client}>
      <UsageMetricsPanel />
    </QueryClientProvider>
  )
}

async function metricValue(label: string) {
  const cell = await screen.findByRole('group', { name: label })
  await vi.waitFor(() => expect(cell).toHaveAttribute('aria-busy', 'false'))
  return within(cell)
}

beforeEach(() => {
  vi.useFakeTimers({ toFake: ['Date'] })
  vi.setSystemTime(new Date('2026-12-22T12:00:00Z'))
  client = new QueryClient({ defaultOptions: { queries: { retry: false } } })
})

afterEach(() => {
  cleanup()
  vi.useRealTimers()
  vi.restoreAllMocks()
  client.clear()
  useAuthStore.setState(useAuthStore.getInitialState(), true)
})

describe('usage metrics panel', () => {
  it('reads the site-wide stat of the last 24 hours for an administrator', async () => {
    mockStats({ quota: 0, rpm: 0, tpm: 0, total_tokens: 0 })
    renderPanel(10)

    expect(
      await screen.findByText('Site-wide usage in the last 24 hours')
    ).toBeInTheDocument()
    const end = Math.floor(Date.parse('2026-12-22T12:00:00Z') / 1000)
    expect(getSpy).toHaveBeenCalledWith(
      `/api/log/stat?start_timestamp=${end - 86400}&end_timestamp=${end}`
    )
  })

  it('reads only their own stat for a regular user', async () => {
    mockStats({ quota: 0, rpm: 0, tpm: 0, total_tokens: 0 })
    renderPanel(1)

    expect(
      await screen.findByText('Your usage in the last 24 hours')
    ).toBeInTheDocument()
    expect(getSpy.mock.calls[0]?.[0]).toMatch(/^\/api\/log\/self\/stat\?/)
  })

  it('shows requests, the token split and the cache hit rate of cached input', async () => {
    mockStats({
      quota: 0,
      rpm: 12,
      tpm: 3400,
      total_tokens: 1_000_000,
      request_count: 2_000,
      input_tokens: 800_000,
      cache_read_tokens: 200_000,
    })
    renderPanel(1)

    const requests = await metricValue('Requests')
    expect(requests.getByText('2,000')).toBeInTheDocument()
    expect(requests.getByText('Avg 500 tokens per request')).toBeInTheDocument()

    const tokens = await metricValue('Tokens')
    expect(tokens.getByText('1.00M')).toHaveAttribute('title', '1,000,000')

    const cache = await metricValue('Cache hit rate')
    expect(cache.getByText('25%')).toBeInTheDocument()
    expect(cache.getByRole('progressbar')).toHaveAttribute(
      'aria-valuenow',
      '25'
    )

    expect((await metricValue('RPM')).getByText('12')).toBeInTheDocument()
    expect((await metricValue('TPM')).getByText('3.40K')).toBeInTheDocument()
  })

  it('shows no cache hit rate when the server reports no input tokens', async () => {
    // Older servers omit the request, input and cache fields.
    mockStats({ quota: 0, rpm: 0, tpm: 0, total_tokens: 500 })
    renderPanel(1)

    const cache = await metricValue('Cache hit rate')
    expect(cache.getByText('—')).toBeInTheDocument()
    expect((await metricValue('Requests')).getByText('0')).toBeInTheDocument()
  })

  it('caps the cache hit rate at 100% when cache reads exceed input', async () => {
    mockStats({
      quota: 0,
      rpm: 0,
      tpm: 0,
      total_tokens: 150,
      request_count: 1,
      input_tokens: 100,
      cache_read_tokens: 120,
    })
    renderPanel(1)

    const cache = await metricValue('Cache hit rate')
    expect(cache.getByText('100%')).toBeInTheDocument()
  })
})
