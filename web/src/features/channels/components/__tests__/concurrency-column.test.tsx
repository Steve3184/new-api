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
import {
  createMemoryHistory,
  createRootRoute,
  createRoute,
  createRouter,
  RouterProvider,
} from '@tanstack/react-router'
import { cleanup, render, screen, within } from '@testing-library/react'
import { createInstance } from 'i18next'
import { I18nextProvider } from 'react-i18next'
import { afterEach, beforeEach, expect, it, vi } from 'vitest'

import { api } from '@/lib/api'

import type { Channel } from '../../types'
import { ChannelsProvider } from '../channels-provider'
import { ChannelsTable } from '../channels-table'

const i18n = createInstance()
await i18n.init({
  lng: 'en',
  resources: { en: { translation: {} } },
  initAsync: false,
})
const clients: QueryClient[] = []

function channel(id: number, fields: Partial<Channel> = {}): Channel {
  return {
    id,
    type: 1,
    key: '',
    status: 1,
    name: `channel-${id}`,
    created_time: 0,
    test_time: 0,
    response_time: 0,
    other: '',
    balance: 0,
    balance_updated_time: 0,
    models: 'gpt-4o',
    group: 'default',
    used_quota: 0,
    other_info: '',
    remark: '',
    max_input_tokens: 0,
    channel_info: {
      is_multi_key: false,
      multi_key_size: 0,
      multi_key_polling_index: 0,
      multi_key_mode: 'random',
    },
    settings: '{}',
    ...fields,
  }
}

beforeEach(() => {
  vi.spyOn(window, 'scrollTo').mockImplementation(() => {})
  localStorage.clear()
})

afterEach(() => {
  cleanup()
  localStorage.clear()
  clients.splice(0).forEach((client) => client.clear())
  vi.restoreAllMocks()
})

async function renderChannelsPage(items: Channel[]) {
  vi.spyOn(api, 'get').mockImplementation(async (url) => {
    if (url === '/api/channel') {
      return {
        data: {
          success: true,
          data: { items, total: items.length, type_counts: {} },
        },
      }
    }
    return { data: { success: true, data: [] } }
  })
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  })
  clients.push(client)
  const root = createRootRoute()
  const auth = createRoute({ getParentRoute: () => root, id: '_authenticated' })
  const channelsRoute = createRoute({
    getParentRoute: () => auth,
    path: 'channels/',
    component: () => (
      <ChannelsProvider>
        <ChannelsTable />
      </ChannelsProvider>
    ),
  })
  const router = createRouter({
    routeTree: root.addChildren([auth.addChildren([channelsRoute])]),
    history: createMemoryHistory({ initialEntries: ['/channels/'] }),
  })
  await router.load()
  render(
    <I18nextProvider i18n={i18n}>
      <QueryClientProvider client={client}>
        <RouterProvider router={router} />
      </QueryClientProvider>
    </I18nextProvider>
  )
  expect((await screen.findAllByText('Concurrency')).length).toBeGreaterThan(0)
}

function concurrencyOfTableRow(rowText: string) {
  const column = screen
    .getAllByRole('columnheader')
    .findIndex((header) => header.textContent === 'Concurrency')
  const row = screen
    .getAllByRole('row')
    .find((item) => within(item).queryAllByText(rowText).length > 0)
  if (!row) throw new Error(`no row shows ${rowText}`)
  return within(row).getAllByRole('cell')[column]
}

it('shows the requests in progress of each channel in the table view, and 0 when the server sent none', async () => {
  localStorage.setItem('channels:view-mode', 'table')
  await renderChannelsPage([
    channel(1, { name: 'busy', in_flight: 1234 }),
    channel(2, { name: 'legacy' }),
  ])

  await screen.findByText('busy')
  expect(concurrencyOfTableRow('busy')).toHaveTextContent('1,234')
  expect(concurrencyOfTableRow('legacy')).toHaveTextContent('0')
})

it('sums the requests in progress of the channels under a tag in the default card view', async () => {
  localStorage.setItem('enable-tag-mode', 'true')
  await renderChannelsPage([
    channel(1, { tag: 'pool', in_flight: 2 }),
    channel(2, { tag: 'pool', in_flight: 3 }),
    channel(3, { tag: 'pool' }),
  ])

  const label = screen.getByText('Concurrency', { selector: 'dt' })
  expect(label.nextElementSibling).toHaveTextContent(/^5$/)
})
