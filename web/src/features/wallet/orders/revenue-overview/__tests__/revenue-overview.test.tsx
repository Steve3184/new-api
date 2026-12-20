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
import { render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, beforeEach, expect, test, vi } from 'vitest'
import { z } from 'zod'

import { api } from '@/lib/api'
import { ROLE } from '@/lib/roles'
import { useAuthStore } from '@/stores/auth-store'

import { WalletOrders } from '../..'
import { REVENUE_OVERVIEW_OPEN_STORAGE_KEY } from '../lib'

// The chart canvas and VChart's theme manager do not run in jsdom.
vi.mock('@visactor/react-vchart', () => ({
  VChart: () => <div data-testid='revenue-chart' />,
}))
vi.mock('@/lib/use-chart-theme', () => ({
  useChartTheme: () => ({ resolvedTheme: 'light', themeReady: true }),
}))

const currency = { code: 'CNY', symbol: '¥', usd_rate: 7, usd_cny_rate: 7 }
const amount = (value: number, count: number) => ({ amount: value, count })
const period = (current: number) => ({
  start: 1765814400,
  current: amount(current, 2),
  previous: amount(current / 2, 1),
  previous_full: amount(current, 3),
})

const statsResponses: Record<string, unknown> = {
  overview: {
    currency,
    timezone: 'UTC',
    now: 1765850400,
    today: period(120),
    week: period(500),
    month: period(2000),
    sources: [],
  },
  trend: {
    currency,
    timezone: 'UTC',
    granularity: 'day',
    start: 1765814400,
    end: 1765850400,
    total: amount(120, 2),
    buckets: [{ start: 1765814400, ...amount(120, 2) }],
    by_method: [{ key: 'alipay', ...amount(120, 2) }],
    by_order_type: [{ key: 'quota', ...amount(120, 2) }],
    sources: [],
  },
  payers: {
    currency,
    timezone: 'UTC',
    start: 1765814400,
    end: 1765850400,
    revenue: 120,
    orders: 2,
    payers: 1,
    first_time_payers: 1,
    arppu: 120,
    orders_per_payer: 2,
    repeat_payers: 1,
    repeat_rate: 1,
    repeat_revenue_share: 1,
    avg_days_to_first_payment: 3,
    top5_revenue_share: 1,
    sources: [],
  },
  'top-users': {
    currency,
    timezone: 'UTC',
    start: 1765814400,
    end: 1765850400,
    total: amount(120, 2),
    users: [
      {
        user_id: 42,
        username: 'bob',
        display_name: '',
        last_paid_at: 1765850000,
        ...amount(120, 2),
      },
    ],
    sources: [],
  },
}

let clients: QueryClient[] = []

function mockApi() {
  return vi.spyOn(api, 'get').mockImplementation(async (url: string) => {
    const stats = url.match(/^\/api\/user\/topup\/stats\/([a-z-]+)$/)
    if (stats) {
      return { data: { success: true, data: statsResponses[stats[1]] } }
    }
    return { data: { success: true, data: { items: [], total: 0 } } }
  })
}

function statsRequests(get: ReturnType<typeof mockApi>, kind: string) {
  return get.mock.calls.filter(
    ([url]) => url === `/api/user/topup/stats/${kind}`
  )
}

async function renderOrdersPage(role: number) {
  useAuthStore.setState((state) => ({
    auth: { ...state.auth, user: { id: 1, username: 'admin', role } },
  }))
  const root = createRootRoute()
  const auth = createRoute({ getParentRoute: () => root, id: '_authenticated' })
  const orders = createRoute({
    getParentRoute: () => auth,
    path: 'wallet/orders',
    validateSearch: z.object({
      page: z.number().optional().catch(1),
      pageSize: z.number().optional().catch(10),
      filter: z.string().optional().catch(''),
    }),
    component: WalletOrders,
  })
  const router = createRouter({
    routeTree: root.addChildren([auth.addChildren([orders])]),
    history: createMemoryHistory({ initialEntries: ['/wallet/orders'] }),
  })
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  })
  clients.push(client)
  await router.load()
  const view = render(
    <QueryClientProvider client={client}>
      <RouterProvider router={router} />
    </QueryClientProvider>
  )
  await screen.findByText('No billing records found')
  return { router, view }
}

beforeEach(() => {
  window.localStorage.clear()
})

afterEach(() => {
  vi.restoreAllMocks()
  clients.forEach((client) => client.clear())
  clients = []
  window.localStorage.clear()
})

test('regular users see the order table without the revenue overview', async () => {
  const get = mockApi()
  await renderOrdersPage(ROLE.USER)

  expect(
    screen.queryByRole('button', { name: /Revenue overview/ })
  ).not.toBeInTheDocument()
  expect(
    get.mock.calls.some(([url]) => url.startsWith('/api/user/topup/stats/'))
  ).toBe(false)
})

test('admins see this period summary while the overview stays collapsed', async () => {
  const get = mockApi()
  await renderOrdersPage(ROLE.ADMIN)

  const trigger = screen.getByRole('button', { name: /Revenue overview/ })
  expect(trigger).toHaveAttribute('aria-expanded', 'false')
  expect(await screen.findByText('Revenue this month')).toBeInTheDocument()
  expect(screen.queryByRole('tablist')).not.toBeInTheDocument()
  expect(statsRequests(get, 'overview')).toHaveLength(1)
  expect(statsRequests(get, 'trend')).toHaveLength(0)
})

test('opening the overview is remembered for the next visit', async () => {
  mockApi()
  const user = userEvent.setup()
  const first = await renderOrdersPage(ROLE.ADMIN)

  await user.click(screen.getByRole('button', { name: /Revenue overview/ }))
  expect(await screen.findByRole('tablist')).toBeInTheDocument()
  expect(window.localStorage.getItem(REVENUE_OVERVIEW_OPEN_STORAGE_KEY)).toBe(
    'true'
  )
  first.view.unmount()

  await renderOrdersPage(ROLE.ADMIN)
  expect(
    screen.getByRole('button', { name: /Revenue overview/ })
  ).toHaveAttribute('aria-expanded', 'true')
  expect(screen.getByRole('tablist')).toBeInTheDocument()
})

test('each statistics tab loads its data only once it is opened', async () => {
  window.localStorage.setItem(REVENUE_OVERVIEW_OPEN_STORAGE_KEY, 'true')
  const get = mockApi()
  const user = userEvent.setup()
  await renderOrdersPage(ROLE.ADMIN)

  expect(await screen.findByTestId('revenue-chart')).toBeInTheDocument()
  expect(statsRequests(get, 'trend')).toHaveLength(1)
  expect(statsRequests(get, 'payers')).toHaveLength(0)

  await user.click(screen.getByRole('tab', { name: 'Paying users' }))
  expect(await screen.findByText('Days to first payment')).toBeInTheDocument()
  expect(statsRequests(get, 'payers')).toHaveLength(1)
  expect(statsRequests(get, 'payers')[0][1]).toMatchObject({
    params: expect.objectContaining({ range: '30d' }),
  })
  expect(statsRequests(get, 'top-users')).toHaveLength(0)
})

test('choosing a top payer filters the order table by that user id', async () => {
  window.localStorage.setItem(REVENUE_OVERVIEW_OPEN_STORAGE_KEY, 'true')
  const get = mockApi()
  const user = userEvent.setup()
  const { router } = await renderOrdersPage(ROLE.ADMIN)

  await user.click(screen.getByRole('tab', { name: 'Top payers' }))
  await user.click(
    await screen.findByRole('button', { name: 'Show orders of bob' })
  )

  await waitFor(() =>
    expect(router.state.location.search).toMatchObject({ filter: '42' })
  )
  await waitFor(() =>
    expect(
      get.mock.calls.some(([url]) =>
        url.startsWith('/api/user/topup?p=1&page_size=10&keyword=42')
      )
    ).toBe(true)
  )
})
