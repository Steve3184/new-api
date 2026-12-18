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
import { afterEach, beforeEach, expect, it, vi } from 'vitest'

import { TooltipProvider } from '@/components/ui/tooltip'
import { api } from '@/lib/api'
import { Route as UsersRoute } from '@/routes/_authenticated/users/index'
import { useAuthStore } from '@/stores/auth-store'

import type { UserRegistrationRiskData } from '../../types'
import { UserRegistrationRiskSection } from '../registration-risk'
import { UsersProvider } from '../users-provider'
import { UsersTable } from '../users-table'

const clients: QueryClient[] = []

const baseUser = {
  display_name: '',
  role: 1,
  status: 1,
  quota: 0,
  used_quota: 0,
  request_count: 0,
  group: 'default',
  // Invite info then shows a count, so a dash only comes from the risk column.
  aff_count: 1,
}

beforeEach(() => {
  vi.spyOn(window, 'scrollTo').mockImplementation(() => {})
  localStorage.clear()
  useAuthStore.getState().auth.setUser({ id: 1, username: 'admin', role: 100 })
})

afterEach(() => {
  clients.splice(0).forEach((client) => client.clear())
  localStorage.clear()
  useAuthStore.getState().auth.reset()
  vi.restoreAllMocks()
})

function newClient() {
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  })
  clients.push(client)
  return client
}

async function renderUsers() {
  const get = vi.spyOn(api, 'get').mockImplementation(async (url) => {
    if (url === '/api/group/') {
      return { data: { success: true, data: ['default'] } }
    }
    return {
      data: {
        success: true,
        data: {
          items: [
            {
              ...baseUser,
              id: 2,
              username: 'farmed-account',
              registration_risk: {
                score: 72,
                decision: 'withheld',
                mode: 'enforce',
              },
            },
            {
              ...baseUser,
              id: 3,
              username: 'observed-account',
              registration_risk: {
                score: 64,
                decision: 'withheld',
                mode: 'observe',
              },
            },
            { ...baseUser, id: 4, username: 'legacy-account' },
          ],
          total: 3,
        },
      },
    }
  })
  const root = createRootRoute()
  const auth = createRoute({ getParentRoute: () => root, id: '_authenticated' })
  const users = createRoute({
    getParentRoute: () => auth,
    path: 'users/',
    validateSearch: UsersRoute.options.validateSearch,
    component: () => (
      <TooltipProvider>
        <UsersProvider>
          <UsersTable />
        </UsersProvider>
      </TooltipProvider>
    ),
  })
  const router = createRouter({
    routeTree: root.addChildren([auth.addChildren([users])]),
    history: createMemoryHistory({ initialEntries: ['/users/'] }),
  })
  await router.load()
  render(
    <QueryClientProvider client={newClient()}>
      <RouterProvider router={router} />
    </QueryClientProvider>
  )
  await screen.findByText('farmed-account')
  return { get, router }
}

it('shows the registration risk score and decision, marks observe mode, and a dash without an assessment', async () => {
  await renderUsers()

  expect(screen.getByText('72 · Withheld')).toBeVisible()
  expect(screen.getByText('64 · Withheld')).toBeVisible()
  expect(screen.getAllByText('Observe mode')).toHaveLength(1)
  const legacyRow = screen.getByText('legacy-account').closest('tr')
  expect(legacyRow).toHaveTextContent('—')
})

it('searches withheld users when the registration risk filter is set', async () => {
  const user = userEvent.setup()
  const { get, router } = await renderUsers()

  const trigger = screen
    .getAllByRole('button', { name: /^Registration risk/ })
    .find((button) => button.getAttribute('aria-haspopup') === 'dialog')
  expect(trigger).toBeDefined()
  await user.click(trigger as HTMLElement)
  await user.click(await screen.findByRole('option', { name: /^Withheld/ }))

  await waitFor(() =>
    expect(get).toHaveBeenLastCalledWith(
      '/api/user/search?keyword=&group=&risk_decision=withheld&p=1&page_size=20'
    )
  )
  expect(router.state.location.search).toMatchObject({
    risk_decision: ['withheld'],
  })
})

function renderRiskSection(data: UserRegistrationRiskData) {
  const get = vi
    .spyOn(api, 'get')
    .mockResolvedValue({ data: { success: true, data } })
  render(
    <QueryClientProvider client={newClient()}>
      <UserRegistrationRiskSection userId={9} />
    </QueryClientProvider>
  )
  return get
}

it('drawer section lists the stored assessment, its signals and an inviter hold', async () => {
  const get = renderRiskSection({
    inviter_held: true,
    risk: {
      id: 5,
      user_id: 9,
      inviter_id: 42,
      method: 'password',
      ip: '198.51.100.20',
      subnet: '198.51.100.0/24',
      asn: 14061,
      as_name: 'DigitalOcean, LLC',
      usage_type: 'Data Center/Web Hosting/Transit',
      abuse_score: 30,
      user_agent: 'python-requests/2.32',
      score: 80,
      decision: 'withheld',
      mode: 'enforce',
      created_at: 1765000000,
    },
    signals: [
      { code: 'ua_automation', points: 40, detail: 'python-requests' },
      { code: 'inviter_network', points: 30 },
    ],
  })

  expect(await screen.findByText('AS14061 DigitalOcean, LLC')).toBeVisible()
  expect(get).toHaveBeenCalledWith('/api/user/9/registration-risk')
  expect(screen.getByText('python-requests/2.32')).toBeVisible()
  expect(screen.getByText('Automation tool user agent')).toBeVisible()
  expect(screen.getByText('Same network as the inviter')).toBeVisible()
  expect(
    screen.getByText(
      'This user is on hold as an inviter: their pending referral rewards are frozen and affiliate transfers are paused.'
    )
  ).toBeVisible()
})

it('drawer section explains a missing assessment', async () => {
  renderRiskSection({ inviter_held: false, risk: null, signals: [] })

  expect(
    await screen.findByText('No registration risk assessment')
  ).toBeVisible()
  expect(
    screen.queryByText(
      'This user is on hold as an inviter: their pending referral rewards are frozen and affiliate transfers are paused.'
    )
  ).not.toBeInTheDocument()
})
