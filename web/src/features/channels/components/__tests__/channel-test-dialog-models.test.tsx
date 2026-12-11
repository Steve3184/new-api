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
import { cleanup, render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { useEffect } from 'react'
import { afterEach, beforeEach, expect, test, vi } from 'vitest'

import { api } from '@/lib/api'
import { ROLE } from '@/lib/roles'
import { useAuthStore } from '@/stores/auth-store'

import { CHANNEL_TYPE_GROUP_REFERENCE } from '../../constants'
import { channelSchema, type Channel } from '../../types'
import { ChannelsProvider, useChannels } from '../channels-provider'
import { ChannelTestDialog } from '../dialogs/channel-test-dialog'

const originalAuth = useAuthStore.getState().auth
const groupModels: Record<string, string[]> = {
  default: ['model-a', 'model-b'],
  vip: ['model-b', 'model-c'],
}

function OpenDialog(props: { channel: Channel }) {
  const { setCurrentRow } = useChannels()
  useEffect(() => {
    setCurrentRow(props.channel)
  }, [props.channel, setCurrentRow])
  return <ChannelTestDialog open onOpenChange={() => {}} />
}

function renderDialog(type: number, models: string) {
  const channel = channelSchema.parse({
    id: 9,
    name: 'Test channel',
    type,
    key: '',
    status: 1,
    created_time: 1,
    test_time: 0,
    response_time: 0,
    balance_updated_time: 0,
    group: 'subscription',
    models,
    settings: JSON.stringify({ reference_groups: ['vip', 'default'] }),
  })
  render(
    <QueryClientProvider client={new QueryClient()}>
      <ChannelsProvider>
        <OpenDialog channel={channel} />
      </ChannelsProvider>
    </QueryClientProvider>
  )
}

beforeEach(() => {
  useAuthStore.setState({
    auth: {
      ...originalAuth,
      user: { id: 1, username: 'root', role: ROLE.SUPER_ADMIN },
    },
  })
  vi.spyOn(api, 'get').mockImplementation(async (url, config) => {
    if (url === '/api/channel/models_enabled') {
      const params = config?.params as { group: string } | undefined
      const group = params?.group ?? ''
      return { data: { success: true, data: groupModels[group] } }
    }
    if (url === '/api/channel/test/9') {
      return { data: { success: false, message: 'upstream failed', time: 0 } }
    }
    throw new Error(`Unexpected GET ${url}`)
  })
})

afterEach(() => {
  cleanup()
  useAuthStore.setState({ auth: originalAuth })
  vi.restoreAllMocks()
})

test('a group reference with no model list offers the models of its referenced groups', async () => {
  renderDialog(CHANNEL_TYPE_GROUP_REFERENCE, '')

  expect(
    await screen.findByRole('button', { name: 'Test all 3 models' })
  ).toBeEnabled()
  for (const model of ['model-a', 'model-b', 'model-c']) {
    expect(screen.getByText(model)).toBeInTheDocument()
  }
})

test('failed referenced-group models of a group reference cannot be deleted', async () => {
  const user = userEvent.setup()
  renderDialog(CHANNEL_TYPE_GROUP_REFERENCE, '')

  await user.click(
    await screen.findByRole('button', { name: 'Test all 3 models' })
  )

  await vi.waitFor(() =>
    expect(
      vi
        .mocked(api.get)
        .mock.calls.filter(([url]) => url === '/api/channel/test/9')
    ).toHaveLength(3)
  )
  expect(
    await screen.findByRole('button', { name: 'Test all 3 models' })
  ).toBeEnabled()
  expect(
    screen.queryByRole('button', { name: /Delete failed models/ })
  ).not.toBeInTheDocument()
})

test('a group reference with a model list tests and may delete its own models', async () => {
  const user = userEvent.setup()
  renderDialog(CHANNEL_TYPE_GROUP_REFERENCE, 'model-a')

  await user.click(
    await screen.findByRole('button', { name: 'Test all 1 models' })
  )

  expect(
    await screen.findByRole('button', { name: 'Delete failed models (1)' })
  ).toBeVisible()
  expect(api.get).not.toHaveBeenCalledWith(
    '/api/channel/models_enabled',
    expect.anything()
  )
})
