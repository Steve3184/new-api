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
import { afterEach, beforeEach, expect, test } from 'vitest'

import { TooltipProvider } from '@/components/ui/tooltip'
import { ROLE } from '@/lib/roles'
import { useAuthStore } from '@/stores/auth-store'

import { CHANNEL_TYPE_GROUP_REFERENCE } from '../../constants'
import { channelSchema, type Channel } from '../../types'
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
})

afterEach(() => {
  cleanup()
  useAuthStore.setState({ auth: originalAuth })
})

function renderRowActions(type: number) {
  const channel: Channel = channelSchema.parse({
    id: 9,
    name: 'Channel',
    type,
    key: '',
    status: 1,
    created_time: 1,
    test_time: 0,
    response_time: 0,
    balance_updated_time: 0,
    group: 'subscription',
    settings: JSON.stringify({ reference_groups: ['default'] }),
  })
  render(
    <QueryClientProvider client={new QueryClient()}>
      <ChannelsProvider>
        <TooltipProvider>
          <DataTableRowActions row={{ original: channel } as Row<Channel>} />
        </TooltipProvider>
      </ChannelsProvider>
    </QueryClientProvider>
  )
}

test('a group reference channel offers no test, balance or model fetch actions', async () => {
  const user = userEvent.setup()
  renderRowActions(CHANNEL_TYPE_GROUP_REFERENCE)

  expect(
    screen.queryByRole('button', { name: 'Test Connection' })
  ).not.toBeInTheDocument()
  await user.click(screen.getByRole('button', { name: 'Open menu' }))
  expect(
    await screen.findByRole('menuitem', { name: 'Copy Channel' })
  ).toBeVisible()
  for (const name of ['Test Connection', 'Query Balance', 'Fetch Models']) {
    expect(screen.queryByRole('menuitem', { name })).not.toBeInTheDocument()
  }
})

test('an ordinary channel keeps its test and model fetch actions', async () => {
  const user = userEvent.setup()
  renderRowActions(1)

  expect(
    screen.getByRole('button', { name: 'Test Connection' })
  ).toBeInTheDocument()
  await user.click(screen.getByRole('button', { name: 'Open menu' }))
  expect(
    await screen.findByRole('menuitem', { name: 'Test Connection' })
  ).toBeVisible()
  expect(screen.getByRole('menuitem', { name: 'Fetch Models' })).toBeVisible()
})
