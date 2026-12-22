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
  createRouter,
  RouterProvider,
} from '@tanstack/react-router'
import { cleanup, render, screen } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

import { api } from '@/lib/api'
import { useAuthStore } from '@/stores/auth-store'
import { useSystemConfigStore } from '@/stores/system-config-store'

import { OverviewDashboard } from '../overview-dashboard'

const getAnimationsDescriptor = Object.getOwnPropertyDescriptor(
  Element.prototype,
  'getAnimations'
)
let client: QueryClient
let panels: Record<string, boolean>

beforeEach(() => {
  // The scroll areas ask for running animations, which jsdom lacks.
  Object.defineProperty(Element.prototype, 'getAnimations', {
    configurable: true,
    value: () => [],
  })
  window.localStorage.clear()
  useSystemConfigStore.setState(useSystemConfigStore.getInitialState(), true)
  useAuthStore.getState().auth.setUser({
    id: 1,
    username: 'dashboard-user',
    role: 1,
    quota: 1000000,
    used_quota: 1000,
    request_count: 1,
  })
  client = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  panels = {
    api_info_enabled: true,
    announcements_enabled: true,
    faq_enabled: true,
    uptime_kuma_enabled: true,
  }
  vi.spyOn(api, 'get').mockImplementation(async (url) => {
    switch (url) {
      case '/api/status':
        return { data: { data: panels } }
      case '/api/token/?p=1&size=10':
        return {
          data: {
            success: true,
            data: { items: [{ id: 1, name: 'App key', status: 1 }] },
          },
        }
      case '/api/user/models':
        return { data: { success: true, data: ['gpt-4o-mini'] } }
      case '/api/data/self':
      case '/api/uptime/status':
        return { data: { success: true, data: [] } }
      case '/api/data/perf-metrics/summary':
        return { data: { success: true, data: { summary: null, models: [] } } }
      default:
        if (/^\/api\/log\/(self\/)?stat\?/.test(url)) {
          return { data: { success: true, data: { quota: 0, rpm: 0 } } }
        }
        throw new Error(`Unexpected dashboard request: ${url}`)
    }
  })
})

afterEach(() => {
  cleanup()
  vi.restoreAllMocks()
  client.clear()
  useAuthStore.setState(useAuthStore.getInitialState(), true)
  useSystemConfigStore.setState(useSystemConfigStore.getInitialState(), true)
  window.localStorage.clear()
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

async function renderOverview() {
  const router = createRouter({
    routeTree: createRootRoute({ component: OverviewDashboard }),
    history: createMemoryHistory({ initialEntries: ['/'] }),
  })
  await router.load()
  render(
    <QueryClientProvider client={client}>
      <RouterProvider router={router} />
    </QueryClientProvider>
  )
}

function setRole(role: number) {
  const user = useAuthStore.getState().auth.user
  if (!user) throw new Error('The test user is not signed in')
  useAuthStore.getState().auth.setUser({ ...user, role })
}

/** The two columns of the overview content grid, and the grid itself. */
function contentColumns() {
  const main = screen.getByTestId('overview-main-column')
  return {
    grid: main.parentElement as HTMLElement,
    main,
    side: screen.queryByTestId('overview-side-column'),
  }
}

/** The direct child of `column` that holds `element`. */
function columnItemOf(column: Element | null, element: Element) {
  return [...(column?.children ?? [])].find((item) => item.contains(element))
}

describe('overview content grid', () => {
  it('puts performance health and usage metrics right under the usage summary, above the calendar', async () => {
    setRole(10)
    await renderOverview()

    const { main } = contentColumns()
    const health = await screen.findByText('Performance health')
    const metrics = screen.getByText('Usage metrics')
    const calendar = screen.getByLabelText('Usage calendar')
    const topRow = columnItemOf(main, health)

    expect(topRow).toBe(columnItemOf(main, metrics))
    expect(topRow).toBe(main.firstElementChild)
    expect(columnItemOf(main, calendar)).toBe(topRow?.nextElementSibling)
    // A wide main column puts the two panels side by side, health narrower.
    expect(topRow).toHaveClass('@5xl:grid-cols-[minmax(0,2fr)_minmax(0,3fr)]')
  })

  it('shows usage metrics alone above the calendar for a regular user', async () => {
    await renderOverview()

    const { main } = contentColumns()
    const metrics = await screen.findByText('Usage metrics')

    expect(screen.queryByText('Performance health')).not.toBeInTheDocument()
    const topRow = columnItemOf(main, metrics)
    expect(topRow).toBe(main.firstElementChild)
    expect(topRow).not.toHaveClass(
      '@5xl:grid-cols-[minmax(0,2fr)_minmax(0,3fr)]'
    )
  })

  it('keeps API routes above Uptime Kuma in a side column about 30% wide', async () => {
    await renderOverview()

    const uptimeTitle = await screen.findByText('Uptime')
    const { grid, main, side } = contentColumns()
    const uptime = columnItemOf(side, uptimeTitle)
    const apiInfo = columnItemOf(side, screen.getByText('API Info'))

    expect(grid).toHaveClass('xl:grid-cols-[minmax(0,1fr)_minmax(22rem,30%)]')
    expect(main).toContainElement(screen.getByText('Announcements'))
    expect(main).toContainElement(screen.getByText('FAQ'))
    expect(apiInfo).toBe(side?.firstElementChild)
    // API routes keep their content height; Uptime Kuma takes the rest of
    // the column, so both columns end level.
    expect(apiInfo).toHaveClass('shrink-0')
    expect(uptime).toHaveClass('flex-1')
  })

  it('gives the main column the full width when no side panel is shown', async () => {
    panels = { ...panels, api_info_enabled: false, uptime_kuma_enabled: false }
    await renderOverview()

    expect(await screen.findByText('Announcements')).toBeInTheDocument()
    const { grid, side } = contentColumns()

    expect(grid).not.toHaveClass(
      'xl:grid-cols-[minmax(0,1fr)_minmax(22rem,30%)]'
    )
    expect(side).not.toBeInTheDocument()
    expect(screen.queryByText('API Info')).not.toBeInTheDocument()
    expect(screen.queryByText('Uptime')).not.toBeInTheDocument()
  })
})
