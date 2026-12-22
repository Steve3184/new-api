/* Copyright (C) 2023-2026 QuantumNous */
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import {
  cleanup,
  render,
  screen,
  waitFor,
  within,
} from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

import { api } from '@/lib/api'
import { useAuthStore } from '@/stores/auth-store'
import { useContributionsStore } from '@/stores/contributions-store'

import { ContributionsCard } from '../contributions-card'

const DAY_MS = 24 * 60 * 60 * 1000
let client: QueryClient
let usageHandler: () => Promise<unknown>

function selfResponse(rows: unknown[]) {
  return { data: { success: true, data: rows } }
}

function renderCard() {
  return render(
    <QueryClientProvider client={client}>
      <ContributionsCard />
    </QueryClientProvider>
  )
}

/** A timestamp inside the current local day, so the grid shows real usage. */
function hoursAgo(hours: number) {
  return Math.floor((Date.now() - hours * 60 * 60 * 1000) / 1000)
}

beforeEach(() => {
  window.localStorage.clear()
  useContributionsStore.setState({ view: '2d' })
  useAuthStore
    .getState()
    .auth.setUser({ id: 7, username: 'calendar-user', role: 1 })
  client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  })
  usageHandler = async () => selfResponse([])
  vi.spyOn(api, 'get').mockImplementation(async (url) => {
    if (url === '/api/status') {
      return { data: { success: true, data: { log_max_range_days: 365 } } }
    }
    if (url === '/api/data/self') return usageHandler()
    throw new Error(`Unexpected contributions request: ${url}`)
  })
})

afterEach(() => {
  cleanup()
  client.clear()
  useAuthStore.setState(useAuthStore.getInitialState(), true)
  useContributionsStore.setState({ view: '2d' })
  window.localStorage.clear()
})

describe('contributions card', () => {
  it('shows a labelled calendar from the current user usage', async () => {
    usageHandler = async () =>
      selfResponse([{ created_at: hoursAgo(2), token_used: 1234, count: 2 }])

    renderCard()

    expect(
      await screen.findByRole('heading', { name: 'Usage calendar' })
    ).toBeVisible()
    // Every day carries its own accessible description, so the usage is
    // reachable without relying on hover.
    expect(
      await screen.findByRole('button', { name: /: 1,234 tokens$/ })
    ).toBeInTheDocument()
    const cells = screen.getAllByRole('button', {
      name: /tokens$|No statistics available$/,
    })
    expect(cells.length).toBeGreaterThan(360)
  })

  it('still loads when the status request fails', async () => {
    vi.spyOn(api, 'get').mockImplementation(async (url) => {
      if (url === '/api/status') throw new Error('status unavailable')
      if (url === '/api/data/self') return selfResponse([])
      throw new Error(`Unexpected contributions request: ${url}`)
    })

    renderCard()

    // The card must not stay on the loading skeleton: the site default range is
    // used and unavailable days simply render dimmed.
    expect(
      await screen.findByText('No usage recorded in this period.')
    ).toBeVisible()
    expect(screen.queryByLabelText('Loading usage data')).toBeNull()
  })

  it('offers a retry when the usage request fails', async () => {
    const user = userEvent.setup()
    usageHandler = async () => {
      throw new Error('usage unavailable')
    }

    renderCard()

    expect(await screen.findByText('Failed to load usage data')).toBeVisible()

    usageHandler = async () =>
      selfResponse([{ created_at: hoursAgo(1), token_used: 8, count: 1 }])
    await user.click(screen.getByRole('button', { name: 'Retry' }))

    await waitFor(() =>
      expect(screen.queryByText('Failed to load usage data')).toBeNull()
    )
    expect(
      await screen.findByRole('button', { name: /: 8 tokens$/ })
    ).toBeInTheDocument()
  })

  it('reports an empty period without claiming the calendar is broken', async () => {
    renderCard()

    expect(
      await screen.findByText('No usage recorded in this period.')
    ).toBeVisible()
    expect(screen.queryByText('Failed to load usage data')).toBeNull()
  })

  it('switches to 3D, remembers the choice and keeps the calendar reachable', async () => {
    const user = userEvent.setup()
    usageHandler = async () =>
      selfResponse([{ created_at: hoursAgo(3), token_used: 10, count: 1 }])

    renderCard()
    await screen.findByRole('button', { name: /: 10 tokens$/ })
    // Toggle items are pressed buttons rather than radios.
    await user.click(screen.getByRole('button', { name: '3D' }))

    await waitFor(() =>
      expect(useContributionsStore.getState().view).toBe('3d')
    )
    expect(
      JSON.parse(window.localStorage.getItem('contributions-view') ?? '{}')
    ).toEqual({ state: { view: '3d' }, version: 0 })
    // The 2D grid stays mounted as the keyboard-accessible view in 3D mode.
    expect(
      screen.getByRole('group', { name: 'Usage by day' })
    ).toBeInTheDocument()
  })
})

describe('contributions request range', () => {
  it('asks for a rolling year ending today', async () => {
    renderCard()
    await screen.findByText('No usage recorded in this period.')

    const call = vi
      .mocked(api.get)
      .mock.calls.find(([url]) => url === '/api/data/self')
    const params = call?.[1]?.params as {
      start_timestamp: number
      end_timestamp: number
    }
    expect(params.end_timestamp * 1000).toBeGreaterThanOrEqual(
      Date.now() - DAY_MS
    )
    expect(params.end_timestamp - params.start_timestamp).toBeLessThanOrEqual(
      365 * 24 * 60 * 60
    )
  })
})

/** Reports `width` as the card's content width as soon as it is observed. */
function reportCardWidth(width: number) {
  vi.stubGlobal(
    'ResizeObserver',
    class {
      private callback: ResizeObserverCallback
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

function dayCells() {
  return screen.getAllByRole('button', {
    name: /tokens$|No statistics available$/,
  })
}

/** Cells in a grid of `weeks` columns that stops at today. */
function cellsUpToToday(weeks: number) {
  return weeks * 7 - (6 - new Date().getDay())
}

describe('contributions grid width', () => {
  afterEach(() => {
    vi.unstubAllGlobals()
    vi.restoreAllMocks()
  })

  it('shows as many whole weeks as fit the card, ending today, instead of scrolling', async () => {
    // 40px of weekday labels plus 20 columns of 12px cells and 3px gaps.
    reportCardWidth(40 + 20 * 12 + 19 * 3)
    usageHandler = async () =>
      selfResponse([{ created_at: hoursAgo(1), token_used: 42, count: 1 }])

    renderCard()

    expect(
      await screen.findByRole('button', { name: /: 42 tokens$/ })
    ).toBeInTheDocument()
    expect(dayCells()).toHaveLength(cellsUpToToday(20))
  })

  it('leaves no cells for the days after today', async () => {
    reportCardWidth(40 + 10 * 12 + 9 * 3)
    const today = new Date()
    const todayKey = `${today.getFullYear()}-${String(today.getMonth() + 1).padStart(2, '0')}-${String(today.getDate()).padStart(2, '0')}`

    renderCard()

    await screen.findByText('No usage recorded in this period.')
    const dates = dayCells().map((cell) => cell.getAttribute('data-date'))
    expect(dates.at(-1)).toBe(todayKey)
  })

  it('fits more weeks when a compact density scale shrinks the cells', async () => {
    // A compact scale makes cells 10.8px and the weekday labels 36px.
    vi.spyOn(HTMLElement.prototype, 'getBoundingClientRect').mockImplementation(
      function (this: HTMLElement) {
        const size = this.classList.contains('size-3') ? 10.8 : 0
        return new DOMRect(0, 0, size, size)
      }
    )
    reportCardWidth(36 + 40 * 10.8 + 39 * 3)

    renderCard()

    await screen.findByText('No usage recorded in this period.')
    expect(dayCells()).toHaveLength(cellsUpToToday(40))
  })

  it('shows more than a year when the card is wide enough and asks for those weeks', async () => {
    reportCardWidth(40 + 80 * 12 + 79 * 3)
    vi.mocked(api.get).mockImplementation(async (url) => {
      if (url === '/api/status') {
        return { data: { success: true, data: { log_max_range_days: 1000 } } }
      }
      if (url === '/api/data/self') return usageHandler()
      throw new Error(`Unexpected contributions request: ${url}`)
    })

    renderCard()

    await waitFor(() => expect(dayCells()).toHaveLength(cellsUpToToday(80)))
    const requests = vi
      .mocked(api.get)
      .mock.calls.filter(([url]) => url === '/api/data/self')
    const params = requests.at(-1)?.[1]?.params as {
      start_timestamp: number
      end_timestamp: number
    }
    expect(params.end_timestamp - params.start_timestamp).toBeGreaterThan(
      79 * 7 * 24 * 60 * 60
    )
  })
})

describe('contributions summary', () => {
  afterEach(() => {
    vi.unstubAllGlobals()
    vi.restoreAllMocks()
  })

  /** 40px of weekday labels, then `weeks` columns of 12px cells and 3px gaps. */
  const gridWidth = (weeks: number) => 40 + weeks * 12 + (weeks - 1) * 3

  it('stops the grid at the weeks the query limit covers and puts the summary in the width left over', async () => {
    reportCardWidth(gridWidth(80))

    renderCard()

    const summary = await screen.findByRole('region', {
      name: 'Last 365 days',
    })
    // A one-year limit covers 53 week columns; older weeks would be empty.
    expect(dayCells()).toHaveLength(cellsUpToToday(53))
    expect(summary).toHaveAttribute('data-placement', 'beside')
  })

  it('puts the summary below a grid that does not reach the limit', async () => {
    reportCardWidth(gridWidth(20))

    renderCard()

    const summary = await screen.findByRole('region', {
      name: 'Last 365 days',
    })
    expect(dayCells()).toHaveLength(cellsUpToToday(20))
    expect(summary).toHaveAttribute('data-placement', 'below')
  })

  it('keeps the summary below when the width past the limit is too narrow for it', async () => {
    reportCardWidth(gridWidth(53) + 120)

    renderCard()

    const summary = await screen.findByRole('region', {
      name: 'Last 365 days',
    })
    expect(dayCells()).toHaveLength(cellsUpToToday(53))
    expect(summary).toHaveAttribute('data-placement', 'below')
  })

  it('sums the usage of the period it names', async () => {
    usageHandler = async () =>
      selfResponse([{ created_at: hoursAgo(1), token_used: 42, count: 3 }])

    renderCard()

    const summary = within(
      await screen.findByRole('region', { name: 'Last 365 days' })
    )
    await waitFor(() =>
      expect(summary.getByText('Total tokens').nextSibling).toHaveTextContent(
        '42'
      )
    )
    expect(summary.getByText('Requests').nextSibling).toHaveTextContent('3')
    expect(summary.getByText('Active days').nextSibling).toHaveTextContent(
      '1 / 365'
    )
    expect(summary.getByText('Longest streak').nextSibling).toHaveTextContent(
      '1 days'
    )
    expect(summary.getByText('Busiest day').nextSibling).toHaveTextContent(
      /· 42$/
    )
  })
})
