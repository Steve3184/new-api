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
import { cleanup, render, screen } from '@testing-library/react'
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
    },
  })
  vi.spyOn(api, 'get').mockResolvedValue({ data: { success: true, data: [] } })
})

afterEach(() => {
  cleanup()
  useAuthStore.setState({ auth: originalAuth })
  vi.restoreAllMocks()
})

function renderChannel(type: number, models: string) {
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
}

test('only OpenAI channels offer degradation detection', async () => {
  renderChannel(3, 'gpt-5')
  await userEvent.click(screen.getByRole('button', { name: 'Open menu' }))
  expect(
    await screen.findByRole('menuitem', { name: 'Test Connection' })
  ).toBeVisible()
  expect(
    screen.queryByRole('menuitem', { name: 'Degradation detection' })
  ).toBeNull()
})

test('a channel without models cannot run a probe', async () => {
  renderChannel(1, '')
  await userEvent.click(screen.getByRole('button', { name: 'Open menu' }))
  await userEvent.click(
    await screen.findByRole('menuitem', { name: 'Degradation detection' })
  )
  expect(
    await screen.findByRole('button', { name: 'Run check' })
  ).toBeDisabled()
  expect(screen.getByPlaceholderText('No models available')).toBeDisabled()
})

test('the selected channel model determines the method, effort and result', async () => {
  const user = userEvent.setup()
  const post = vi
    .spyOn(api, 'post')
    .mockResolvedValueOnce({
      data: { success: true, data: { status: 'degraded', answer: 'disabled' } },
    })
    .mockResolvedValueOnce({
      data: {
        success: true,
        data: { status: 'passed', answer: 'gpt-5.5', confidence: 0.93 },
      },
    })
    .mockResolvedValueOnce({
      data: {
        success: true,
        data: { status: 'error', reason: 'sampling_failed' },
      },
    })
  renderChannel(1, 'gpt-5.5,proxy/gpt-6.3-astra-fast')
  await user.click(screen.getByRole('button', { name: 'Open menu' }))
  await user.click(
    await screen.findByRole('menuitem', { name: 'Degradation detection' })
  )
  expect(
    await screen.findByRole('combobox', { name: /Detection method for proxy/ })
  ).toHaveTextContent('6.3 Astra test')
  expect(
    screen.queryByRole('combobox', { name: /Reasoning effort/ })
  ).toBeNull()
  const run = screen.getByRole('button', { name: 'Run check' })
  await user.click(run)
  expect(await screen.findByText('Model degraded')).toBeVisible()
  expect(post).toHaveBeenCalledWith(
    '/api/channel/12/degradation',
    { model: 'proxy/gpt-6.3-astra-fast', method: 'astra', effort: '' },
    expect.objectContaining({ signal: expect.anything() })
  )

  await user.click(screen.getByRole('combobox', { name: 'Model' }))
  await user.click(await screen.findByRole('option', { name: 'gpt-5.5' }))
  expect(screen.queryByText('Model degraded')).toBeNull()
  const method = screen.getByRole('combobox', {
    name: 'Detection method for gpt-5.5',
  })
  expect(method).toHaveTextContent('Candy test')
  expect(
    screen.getByRole('combobox', { name: 'Reasoning effort for gpt-5.5' })
  ).toBeEnabled()
  await user.click(method)
  expect(screen.queryByRole('option', { name: '6.3 Astra test' })).toBeNull()
  await user.click(
    await screen.findByRole('option', { name: 'Model fingerprint detection' })
  )
  await user.click(run)
  expect(await screen.findByText('Not degraded')).toBeVisible()
  expect(screen.getByText(/Closest match: gpt-5.5/)).toBeVisible()
  expect(screen.getByText(/Confidence: 93%/)).toBeVisible()
  expect(post).toHaveBeenLastCalledWith(
    '/api/channel/12/degradation',
    { model: 'gpt-5.5', method: 'fingerprint', effort: '' },
    expect.anything()
  )
  await user.click(run)
  expect(
    await screen.findByText('Fingerprint sampling failed after retry.')
  ).toBeVisible()
  expect(screen.queryByText('Model degraded')).toBeNull()
})

test('cancelling an active check aborts the request and prevents duplicate submissions', async () => {
  const user = userEvent.setup()
  const post = vi.spyOn(api, 'post').mockImplementation(
    (_url, _data, config) =>
      new Promise((resolve) => {
        config?.signal?.addEventListener?.('abort', () =>
          resolve({ data: { success: true, data: { status: 'error' } } })
        )
      })
  )
  renderChannel(1, 'gpt-5.5')
  await user.click(screen.getByRole('button', { name: 'Open menu' }))
  await user.click(
    await screen.findByRole('menuitem', { name: 'Degradation detection' })
  )
  await user.click(await screen.findByRole('button', { name: 'Run check' }))
  expect(
    await screen.findByRole('button', { name: 'Testing...' })
  ).toBeDisabled()
  expect(screen.getByRole('combobox', { name: 'Model' })).toBeDisabled()
  expect(post).toHaveBeenCalledTimes(1)
  const signal = post.mock.calls[0][2]?.signal
  expect(signal?.aborted).toBe(false)
  await user.click(screen.getByRole('button', { name: 'Cancel' }))
  expect(signal?.aborted).toBe(true)
})
