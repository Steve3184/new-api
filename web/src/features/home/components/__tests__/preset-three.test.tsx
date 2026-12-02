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
import { act, fireEvent, render, screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import type { ReactNode } from 'react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

import { PresetThree } from '../preset-three'

const state = vi.hoisted(() => ({
  user: null as { id: number } | null,
  slaEnabled: false,
  headerNavModules: undefined as string | undefined,
  reducedMotion: true,
}))

// The network is the boundary: what the pricing and platform traffic
// endpoints answer is set per test.
const api = vi.hoisted(() => ({
  getPricing: vi.fn(),
  getPlatformTraffic: vi.fn(),
}))

vi.mock('@/features/pricing/api', () => ({ getPricing: api.getPricing }))

vi.mock('@/features/home/api', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@/features/home/api')>()),
  getPlatformTraffic: api.getPlatformTraffic,
}))

vi.mock('@/components/layout', () => ({
  PublicLayout: (props: { children?: ReactNode }) => (
    <div>{props.children}</div>
  ),
}))

vi.mock('@/components/layout/components/footer', () => ({
  Footer: () => null,
}))

vi.mock('@tanstack/react-router', () => ({
  Link: (props: {
    children?: ReactNode
    to: string
    search?: Record<string, string>
    className?: string
  }) => {
    const query = props.search
      ? `?${new URLSearchParams(props.search).toString()}`
      : ''
    return (
      <a href={`${props.to}${query}`} className={props.className}>
        {props.children}
      </a>
    )
  },
}))

vi.mock('@/lib/lobe-icon', () => ({
  getLobeIcon: () => null,
}))

vi.mock('@/hooks/use-status', () => ({
  useStatus: () => ({
    status: {
      docs_link: 'https://docs.example.com',
      server_address: 'https://api.example.com/',
      HeaderNavModules: state.headerNavModules,
    },
  }),
}))

vi.mock('@/hooks/use-system-config', () => ({
  useSystemConfig: () => ({
    systemName: 'Acme Gateway',
    homepage: {
      presetTitleMode: 'i18n',
      presetSlaEnabled: state.slaEnabled,
      presetSlaText: '99.9% uptime commitment',
    },
  }),
}))

vi.mock('@/stores/auth-store', () => ({
  useAuthStore: (selector: (store: unknown) => unknown) =>
    selector({ auth: { user: state.user } }),
}))

// jsdom has no IntersectionObserver; every part of the page counts as in view.
vi.mock('motion/react', () => ({
  useInView: () => true,
  useReducedMotion: () => state.reducedMotion,
}))

function renderHome() {
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  })
  return render(
    <QueryClientProvider client={client}>
      <PresetThree />
    </QueryClientProvider>
  )
}

/** The panel that shows the integration snippet. */
function integrationPanel() {
  return screen
    .getByRole('tablist', { name: 'Drop-in integration' })
    .closest('.bg-card') as HTMLElement
}

/** The row of the line diagram that belongs to a vendor. */
function lineOf(vendor: string) {
  return screen
    .getByRole('heading', { level: 3, name: vendor })
    .closest('li') as HTMLElement
}

/** Seven vendors, each with one model more than the next. */
function sevenVendorCatalog() {
  const vendors = ['Zeta', 'Eta', 'Theta', 'Iota', 'Kappa', 'Lambda', 'Mu']
  return {
    success: true,
    vendors: vendors.map((name, index) => ({ id: index + 1, name })),
    data: vendors.flatMap((name, index) =>
      Array.from({ length: vendors.length - index }, (_, model) => ({
        model_name: `${name.toLowerCase()}-${model + 1}`,
        vendor_id: index + 1,
      }))
    ),
  }
}

beforeEach(() => {
  api.getPricing.mockReset().mockResolvedValue({ success: true, data: [] })
  api.getPlatformTraffic
    .mockReset()
    .mockResolvedValue({ success: true, data: { rpm: 0, tpm: 0 } })
})

afterEach(() => {
  vi.useRealTimers()
  state.user = null
  state.slaEnabled = false
  state.headerNavModules = undefined
  state.reducedMotion = true
})

describe('homepage preset three', () => {
  it('offers sign-up entry points to anonymous visitors', () => {
    renderHome()

    expect(screen.getAllByRole('link', { name: 'Get Started' })).toHaveLength(2)
    expect(
      screen.queryByRole('link', { name: 'Go to Dashboard' })
    ).not.toBeInTheDocument()
  })

  it('offers the dashboard to signed-in visitors', () => {
    state.user = { id: 1 }
    renderHome()

    expect(
      screen.getAllByRole('link', { name: 'Go to Dashboard' })
    ).toHaveLength(2)
    expect(
      screen.queryByRole('link', { name: 'Get Started' })
    ).not.toBeInTheDocument()
  })

  it('shows the SLA commitment only when it is enabled', () => {
    const { unmount } = renderHome()
    expect(
      screen.queryByText('99.9% uptime commitment')
    ).not.toBeInTheDocument()
    unmount()

    state.slaEnabled = true
    renderHome()
    expect(screen.getByText('99.9% uptime commitment')).toBeInTheDocument()
  })

  it('presents the configured server address as the base URL', () => {
    renderHome()

    expect(
      screen.getByText('Base URL', { selector: 'p' }).parentElement
        ?.parentElement
    ).toHaveTextContent('https://api.example.com/v1')
  })

  it('shows the integration as a change from the OpenAI address to the gateway', () => {
    renderHome()

    const snippet = within(integrationPanel()).getByText(
      (_content, element) => element?.tagName === 'PRE'
    )
    expect(snippet).toHaveTextContent(
      'curl https://api.openai.com/v1/chat/completions'
    )
    expect(snippet).toHaveTextContent(
      'curl https://api.example.com/v1/chat/completions'
    )
  })

  it('copies the snippet without the line the gateway address replaces', async () => {
    // user-event installs a clipboard the test can read back.
    const user = userEvent.setup()
    renderHome()

    const panel = integrationPanel()
    await user.click(
      within(panel).getByRole('button', { name: 'Copy to clipboard' })
    )

    const copied = await navigator.clipboard.readText()
    expect(copied).toContain('curl https://api.example.com/v1/chat/completions')
    expect(copied).not.toContain('api.openai.com')
  })

  it('switches the snippet to the language picked in the tabs', async () => {
    const user = userEvent.setup()
    renderHome()

    await user.click(screen.getByRole('tab', { name: 'Python' }))

    expect(
      within(integrationPanel()).getByText(
        (_content, element) => element?.tagName === 'PRE'
      )
    ).toHaveTextContent('base_url="https://api.example.com/v1"')
  })

  it('draws a line for each vendor with the models it serves, largest first', async () => {
    api.getPricing.mockResolvedValue({
      success: true,
      vendors: [
        { id: 1, name: 'Acme' },
        { id: 2, name: 'Globex' },
      ],
      data: [
        { model_name: 'acme-small', vendor_id: 1 },
        { model_name: 'globex-b', vendor_id: 2 },
        { model_name: 'globex-a', vendor_id: 2 },
        // No vendor configured: attributed by its name.
        { model_name: 'claude-opus-4-8' },
      ],
      // The pricing page's recommended order decides which models lead.
      model_order: { recommended: ['globex-b'], requests: [], tokens: [] },
    })

    renderHome()

    const globex = await screen.findByRole('heading', {
      level: 3,
      name: 'Globex',
    })
    const vendors = screen
      .getAllByRole('heading', { level: 3 })
      .map((heading) => heading.textContent)
    expect(vendors.slice(0, 3)).toEqual(['Globex', 'Acme', 'Anthropic'])
    expect(globex).toBeInTheDocument()
    expect(
      within(lineOf('Globex'))
        .getAllByText(/^globex-/)
        .map((model) => model.textContent)
    ).toEqual(['globex-b', 'globex-a'])
    expect(
      within(lineOf('Anthropic')).getByText('claude-opus-4-8')
    ).toBeVisible()
  })

  it('links a configured vendor to its models on the pricing page', async () => {
    api.getPricing.mockResolvedValue({
      success: true,
      vendors: [{ id: 1, name: 'Acme' }],
      data: [
        { model_name: 'acme-small', vendor_id: 1 },
        { model_name: 'grok-5' },
      ],
    })

    renderHome()

    await screen.findByRole('heading', { level: 3, name: 'Acme' })
    expect(within(lineOf('Acme')).getByRole('link')).toHaveAttribute(
      'href',
      '/pricing?vendor=Acme'
    )
    // The pricing page cannot filter by a vendor it only knows by model name.
    expect(within(lineOf('xAI')).queryByRole('link')).not.toBeInTheDocument()
  })

  it('opens a row only once its own line has turned into it when motion is allowed', async () => {
    state.reducedMotion = false
    vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] })
    api.getPricing.mockResolvedValue(sevenVendorCatalog())

    renderHome()
    // The lines set off once the request has reached the endpoint.
    await act(async () => {
      await vi.advanceTimersByTimeAsync(1000)
    })

    const first = lineOf('Zeta')
    const second = lineOf('Eta')
    expect(first).toHaveAttribute('data-shown', 'false')

    // jsdom runs no CSS animations, so the turn the stylesheet draws last is
    // told it has finished. Without an AnimationEvent in the environment
    // React listens for the prefixed event instead.
    const turn = first.querySelector('.p3-bend')
    if (!turn) throw new Error('the row has no turn')
    const arrival =
      'AnimationEvent' in window ? 'animationend' : 'webkitAnimationEnd'
    fireEvent(turn, new Event(arrival, { bubbles: true }))

    expect(first).toHaveAttribute('data-shown', 'true')
    expect(second).toHaveAttribute('data-shown', 'false')
  })

  it('draws at most six lines and sums up the vendors left over', async () => {
    api.getPricing.mockResolvedValue(sevenVendorCatalog())

    renderHome()

    await screen.findByRole('heading', { level: 3, name: 'Zeta' })
    expect(
      screen.getAllByRole('heading', { level: 3, name: /^[A-Z][a-z]+$/ })
    ).toHaveLength(6)
    expect(
      screen.queryByRole('heading', { level: 3, name: 'Mu' })
    ).not.toBeInTheDocument()
    expect(screen.getByText('+1 more')).toBeInTheDocument()
  })

  it('shows the catalog size and leaves out traffic while none is flowing', async () => {
    api.getPricing.mockResolvedValue(sevenVendorCatalog())

    renderHome()

    expect(await screen.findByText('models available')).toBeInTheDocument()
    expect(
      screen.getByText('models available').nextElementSibling
    ).toHaveTextContent('28')
    expect(
      screen.getByText('providers connected').nextElementSibling
    ).toHaveTextContent('7')
    expect(
      screen.queryByText('requests per minute, live')
    ).not.toBeInTheDocument()
    expect(
      screen.queryByText('tokens per minute, live')
    ).not.toBeInTheDocument()
  })

  it('shows live traffic once requests are flowing', async () => {
    api.getPlatformTraffic.mockResolvedValue({
      success: true,
      data: { rpm: 1234, tpm: 2_500_000 },
    })

    renderHome()

    expect(
      await screen.findByText('requests per minute, live')
    ).toBeInTheDocument()
    expect(
      screen.getByText('requests per minute, live').nextElementSibling
    ).toHaveTextContent('1.2K')
    expect(
      screen.getByText('tokens per minute, live').nextElementSibling
    ).toHaveTextContent('2.5M')
  })

  it('falls back to well-known providers when the visitor cannot open the catalog', async () => {
    state.headerNavModules = JSON.stringify({
      pricing: { enabled: true, requireAuth: true },
      rankings: { enabled: false, requireAuth: false },
    })

    renderHome()

    expect(
      await screen.findByRole('heading', { level: 3, name: 'OpenAI' })
    ).toBeInTheDocument()
    expect(api.getPricing).not.toHaveBeenCalled()
    expect(api.getPlatformTraffic).not.toHaveBeenCalled()
    expect(screen.queryByText('models available')).not.toBeInTheDocument()
    expect(
      screen.queryByRole('link', {
        name: 'Browse available models and pricing',
      })
    ).not.toBeInTheDocument()
  })
})
