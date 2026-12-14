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
import type { Row } from '@tanstack/react-table'
import { cleanup, render, screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, beforeEach, expect, test, vi } from 'vitest'

import { TooltipProvider } from '@/components/ui/tooltip'
import { api } from '@/lib/api'
import { ROLE } from '@/lib/roles'
import { useAuthStore } from '@/stores/auth-store'

import { channelSchema, type Channel } from '../../types'
import { ChannelsDialogs } from '../channels-dialogs'
import { ChannelsProvider } from '../channels-provider'
import { DataTableRowActions } from '../data-table-row-actions'

const originalAuth = useAuthStore.getState().auth

beforeEach(() => {
  useAuthStore.setState({
    auth: {
      ...originalAuth,
      user: { id: 1, username: 'root', role: ROLE.SUPER_ADMIN },
      accessToken: 'test-access-token',
      accessExpiresAt: Math.floor(Date.now() / 1000) + 3600,
    },
  })
  vi.spyOn(api, 'get').mockResolvedValue({ data: { success: true, data: [] } })
})

afterEach(() => {
  cleanup()
  useAuthStore.setState({ auth: originalAuth })
  vi.restoreAllMocks()
  vi.unstubAllGlobals()
})

/** A degradation check response whose events the test sends one by one. */
function eventStream() {
  const encoder = new TextEncoder()
  let controller!: ReadableStreamDefaultController<Uint8Array>
  const body = new ReadableStream<Uint8Array>({
    start(value) {
      controller = value
    },
  })
  return {
    response: new Response(body, {
      headers: { 'Content-Type': 'text/event-stream' },
    }),
    send(event: unknown) {
      controller.enqueue(encoder.encode(`data: ${JSON.stringify(event)}\n\n`))
    },
    finish(data: unknown) {
      this.send({ success: true, message: '', data })
      controller.close()
    },
  }
}

function mockFetch(...responses: Response[]) {
  const fetchMock = vi.fn<typeof fetch>()
  for (const response of responses) fetchMock.mockResolvedValueOnce(response)
  vi.stubGlobal('fetch', fetchMock)
  return fetchMock
}

function requestBody(fetchMock: ReturnType<typeof mockFetch>, call = 0) {
  return JSON.parse(String(fetchMock.mock.calls[call][1]?.body))
}

async function openDialog(type: number, models: string) {
  const channel = channelSchema.parse({
    id: 12,
    name: 'Test channel',
    type,
    key: '',
    status: 1,
    created_time: 1,
    test_time: 0,
    response_time: 0,
    balance_updated_time: 0,
    models,
    test_model: 'proxy/gpt-6.3-astra-fast',
  })
  const user = userEvent.setup()
  render(
    <QueryClientProvider client={new QueryClient()}>
      <ChannelsProvider>
        <TooltipProvider>
          <DataTableRowActions row={{ original: channel } as Row<Channel>} />
          <ChannelsDialogs />
        </TooltipProvider>
      </ChannelsProvider>
    </QueryClientProvider>
  )
  await user.click(screen.getByRole('button', { name: 'Open menu' }))
  return user
}

test('channels of any type offer degradation detection for their models', async () => {
  const user = await openDialog(14, 'claude-fixture')
  await user.click(
    await screen.findByRole('menuitem', { name: 'Degradation detection' })
  )
  expect(
    await screen.findByRole('row', { name: /claude-fixture/ })
  ).toBeVisible()
})

test('a channel without models has nothing to check', async () => {
  const user = await openDialog(1, '')
  await user.click(
    await screen.findByRole('menuitem', { name: 'Degradation detection' })
  )
  expect(
    await screen.findByText('This channel has no configured models.')
  ).toBeVisible()
  expect(
    screen.getByRole('button', { name: 'Test all 0 models' })
  ).toBeDisabled()
})

test('a fingerprint check shows each sample as it streams and then the verdict', async () => {
  const stream = eventStream()
  const fetchMock = mockFetch(stream.response)
  const user = await openDialog(1, 'gpt-5.5,proxy/gpt-6.3-astra-fast')
  await user.click(
    await screen.findByRole('menuitem', { name: 'Degradation detection' })
  )
  await user.click(screen.getByRole('combobox', { name: 'Detection method' }))
  await user.click(
    await screen.findByRole('option', { name: 'Model fingerprint detection' })
  )
  await user.click(screen.getByRole('button', { name: 'Run check: gpt-5.5' }))

  const row = screen.getByRole('row', { name: /gpt-5\.5/ })
  stream.send({ stage: 'loading' })
  expect(
    await within(row).findByText('Loading Dubias reference data...')
  ).toBeVisible()
  stream.send({
    stage: 'sampling',
    sample: {
      index: 0,
      state: 'streaming',
      count: 120,
      expected: 300,
      attempt: 1,
    },
  })
  stream.send({
    stage: 'sampling',
    sample: { index: 1, state: 'waiting', count: 0, expected: 240, attempt: 2 },
  })
  expect(await within(row).findByText('120/300')).toBeVisible()
  expect(within(row).getByText('Retrying')).toBeVisible()
  expect(
    within(row).getByRole('progressbar', { name: 'Sample 2 · retry' })
  ).toBeVisible()

  stream.finish({ status: 'passed', answer: 'gpt-5.5', confidence: 0.93 })
  expect(await within(row).findByText('Not degraded')).toBeVisible()
  expect(
    within(row).getByText('Closest match: gpt-5.5 · Confidence: 93%')
  ).toBeVisible()
  expect(fetchMock).toHaveBeenCalledWith(
    '/api/channel/12/degradation',
    expect.objectContaining({
      method: 'POST',
      headers: expect.objectContaining({ Accept: 'text/event-stream' }),
    })
  )
  expect(requestBody(fetchMock)).toEqual({
    model: 'gpt-5.5',
    method: 'fingerprint',
    effort: '',
  })
})

test('auto is the default and falls back to a fingerprint when the Astra test fails', async () => {
  const stream = eventStream()
  const fetchMock = mockFetch(stream.response)
  const user = await openDialog(1, 'gpt-5.5,proxy/gpt-6.3-astra-fast')
  await user.click(
    await screen.findByRole('menuitem', { name: 'Degradation detection' })
  )
  expect(
    screen.getByRole('combobox', { name: 'Detection method' })
  ).toHaveTextContent('Auto')
  await user.click(
    screen.getByRole('button', { name: 'Run check: proxy/gpt-6.3-astra-fast' })
  )

  const row = screen.getByRole('row', { name: /gpt-6\.3-astra-fast/ })
  const note = 'The 6.3 Astra test failed. Switched to fingerprint detection.'
  stream.send({ stage: 'fallback' })
  expect(await within(row).findByText(note)).toBeVisible()
  stream.finish({
    status: 'passed',
    answer: 'gpt-6.3-astra',
    confidence: 0.8,
    method: 'fingerprint',
    fallback: true,
  })
  expect(await within(row).findByText('Not degraded')).toBeVisible()
  expect(within(row).getByText(note)).toBeVisible()
  expect(
    within(row).getByText('Closest match: gpt-6.3-astra · Confidence: 80%')
  ).toBeVisible()
  expect(requestBody(fetchMock)).toEqual({
    model: 'proxy/gpt-6.3-astra-fast',
    method: 'auto',
    effort: '',
  })
})

test('changing the method keeps the results of earlier checks', async () => {
  const stream = eventStream()
  mockFetch(stream.response)
  const user = await openDialog(1, 'gpt-5.5,proxy/gpt-6.3-astra-fast')
  await user.click(
    await screen.findByRole('menuitem', { name: 'Degradation detection' })
  )
  await user.click(screen.getByRole('button', { name: 'Run check: gpt-5.5' }))
  stream.finish({
    status: 'passed',
    answer: 'gpt-5.5',
    confidence: 0.9,
    method: 'fingerprint',
  })
  const row = screen.getByRole('row', { name: /gpt-5\.5/ })
  expect(await within(row).findByText('Not degraded')).toBeVisible()

  await user.click(screen.getByRole('combobox', { name: 'Detection method' }))
  await user.click(await screen.findByRole('option', { name: 'Candy test' }))
  expect(within(row).getByText('Not degraded')).toBeVisible()
  expect(
    within(row).getByText('Closest match: gpt-5.5 · Confidence: 90%')
  ).toBeVisible()
})

test('the Astra test lists only Astra models and checks them without an effort', async () => {
  const stream = eventStream()
  const fetchMock = mockFetch(stream.response)
  const user = await openDialog(1, 'gpt-5.5,proxy/gpt-6.3-astra-fast')
  await user.click(
    await screen.findByRole('menuitem', { name: 'Degradation detection' })
  )
  await user.click(screen.getByRole('combobox', { name: 'Reasoning effort' }))
  await user.click(await screen.findByRole('option', { name: 'high' }))
  await user.click(screen.getByRole('combobox', { name: 'Detection method' }))
  await user.click(
    await screen.findByRole('option', { name: '6.3 Astra test' })
  )

  expect(
    screen.getByRole('combobox', { name: 'Reasoning effort' })
  ).toHaveAttribute('data-disabled')
  expect(screen.queryByRole('row', { name: /gpt-5\.5/ })).toBeNull()
  await user.click(screen.getByRole('button', { name: 'Test all 1 models' }))
  stream.finish({ status: 'degraded', answer: 'disabled' })

  const row = screen.getByRole('row', { name: /gpt-6\.3-astra-fast/ })
  expect(await within(row).findByText('Model degraded')).toBeVisible()
  expect(
    within(row).getByText('The upstream rejected reasoning.effort = disabled.')
  ).toBeVisible()
  expect(requestBody(fetchMock)).toEqual({
    model: 'proxy/gpt-6.3-astra-fast',
    method: 'astra',
    effort: '',
  })
})

test('a rejected check shows the server message in its row', async () => {
  mockFetch(
    new Response(
      JSON.stringify({ success: false, message: 'Invalid parameters' }),
      {
        headers: { 'Content-Type': 'application/json' },
      }
    )
  )
  const user = await openDialog(1, 'gpt-5.5')
  await user.click(
    await screen.findByRole('menuitem', { name: 'Degradation detection' })
  )
  await user.click(screen.getByRole('button', { name: 'Run check: gpt-5.5' }))

  const row = screen.getByRole('row', { name: /gpt-5\.5/ })
  expect(await within(row).findByText('Check failed')).toBeVisible()
  expect(within(row).getByText('Invalid parameters')).toBeVisible()
})

test('stopping a running check aborts its request and leaves the model untested', async () => {
  const fetchMock = vi.fn<typeof fetch>(
    (_url, init) =>
      new Promise((_resolve, reject) => {
        init?.signal?.addEventListener('abort', () =>
          reject(new DOMException('Aborted', 'AbortError'))
        )
      })
  )
  vi.stubGlobal('fetch', fetchMock)
  const user = await openDialog(1, 'gpt-5.5')
  await user.click(
    await screen.findByRole('menuitem', { name: 'Degradation detection' })
  )
  await user.click(screen.getByRole('button', { name: 'Run check: gpt-5.5' }))

  const row = screen.getByRole('row', { name: /gpt-5\.5/ })
  expect(await within(row).findAllByText('Testing...')).not.toHaveLength(0)
  expect(
    screen.getByRole('combobox', { name: 'Detection method' })
  ).toHaveAttribute('data-disabled')
  await user.click(
    within(row).getByRole('button', { name: 'Stop testing: gpt-5.5' })
  )
  expect(fetchMock.mock.calls[0][1]?.signal?.aborted).toBe(true)
  expect(await within(row).findByText('Not tested')).toBeVisible()
})
