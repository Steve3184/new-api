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
import { render, screen, within } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

import { api } from '@/lib/api'
import { useAuthStore } from '@/stores/auth-store'
import {
  DEFAULT_CURRENCY_CONFIG,
  useSystemConfigStore,
} from '@/stores/system-config-store'

import { ModelCard } from '../components/model-card'
import { ModelDetailsContent } from '../components/model-details'
import { PricingSidebar } from '../components/pricing-sidebar'
import type { PricingModel, SubscriptionGroupPlan } from '../types'

vi.mock('@visactor/react-vchart', () => ({ VChart: () => null }))

const QUOTA_PER_UNIT = DEFAULT_CURRENCY_CONFIG.quotaPerUnit

// $30 for $60 of credits at 1x and $75 for $180 at 3x.
const goPlan: SubscriptionGroupPlan = {
  id: 7,
  title: 'Go Plan',
  price_amount: 30,
  currency: 'USD',
  total_amount: 60 * QUOTA_PER_UNIT,
  quota_reset_period: 'never',
  tiers: [
    { multiplier: 1, price_amount: 30 },
    { multiplier: 3, price_amount: 75 },
  ],
}

// Ratios as usePricingData hands them over: default 1, go-plan rule 0.6.
function pricingModel(overrides: Partial<PricingModel> = {}): PricingModel {
  return {
    id: 1,
    model_name: 'claude-sonnet',
    quota_type: 0,
    model_ratio: 1,
    completion_ratio: 5,
    enable_groups: ['default', 'go-plan'],
    group_ratio: { default: 1, 'go-plan': 0.6 },
    group_model_ratio: { 'go-plan': 0.6 },
    subscription_groups: ['go-plan'],
    ...overrides,
  }
}

let client: QueryClient
let selfSubscriptions: unknown[] = []

beforeEach(() => {
  useSystemConfigStore.getState().setConfig({
    currency: { ...DEFAULT_CURRENCY_CONFIG, quotaDisplayType: 'USD' },
  })
  client = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  selfSubscriptions = []
  vi.spyOn(api, 'get').mockImplementation(async (url: string) => {
    if (url === '/api/subscription/self') {
      return {
        data: {
          success: true,
          data: { subscriptions: selfSubscriptions, all_subscriptions: [] },
        },
      }
    }
    return { data: { success: true, data: { groups: [] } } }
  })
})

afterEach(() => {
  client.clear()
  vi.restoreAllMocks()
  useAuthStore.getState().auth.reset()
  useSystemConfigStore
    .getState()
    .setConfig({ currency: { ...DEFAULT_CURRENCY_CONFIG } })
})

function renderDetails(plans: SubscriptionGroupPlan[] = [goPlan]) {
  return render(
    <QueryClientProvider client={client}>
      <ModelDetailsContent
        model={pricingModel()}
        groupRatio={{ default: 1, 'go-plan': 1 }}
        subscriptionGroups={['go-plan']}
        subscriptionGroupPlans={{ 'go-plan': plans }}
        usableGroup={{
          default: { desc: '', ratio: 1 },
          'go-plan': { desc: '', ratio: 1 },
        }}
        modelSquareGroups={[]}
        endpointMap={{}}
        autoGroups={[]}
        priceRate={1}
        usdExchangeRate={1}
        tokenUnit='M'
      />
    </QueryClientProvider>
  )
}

describe('subscription groups in the model square', () => {
  it('tags subscription groups in the sidebar instead of a ratio', () => {
    render(
      <PricingSidebar
        quotaTypeFilter='all'
        endpointTypeFilter='all'
        vendorFilter='all'
        groupFilter='all'
        tagFilter='all'
        onQuotaTypeChange={vi.fn()}
        onEndpointTypeChange={vi.fn()}
        onVendorChange={vi.fn()}
        onGroupChange={vi.fn()}
        onTagChange={vi.fn()}
        vendors={[]}
        groups={['default', 'go-plan']}
        groupRatios={{ default: 1, 'go-plan': 1 }}
        subscriptionGroups={['go-plan']}
        tags={[]}
        models={[]}
        hasActiveFilters={false}
        onClearFilters={vi.fn()}
      />
    )

    expect(
      screen.getByRole('button', { name: /^go-plan\s*Subscription$/ })
    ).toBeVisible()
    expect(screen.getByRole('button', { name: /^default\s*x1$/ })).toBeVisible()
  })

  it('keeps the card summary on ordinary groups when the model has one', () => {
    render(
      <ModelCard
        model={pricingModel({ group_ratio: { default: 1, 'go-plan': 0.2 } })}
        onClick={vi.fn()}
        tokenUnit='M'
      />
    )

    expect(screen.getByText('$2')).toBeVisible()
    expect(screen.queryByText('Subscription credits')).not.toBeInTheDocument()
  })

  it('marks the card summary as credits when only subscription groups offer the model', () => {
    render(
      <ModelCard
        model={pricingModel({ enable_groups: ['go-plan'] })}
        onClick={vi.fn()}
        tokenUnit='M'
      />
    )

    expect(screen.getByText('$1.2')).toBeVisible()
    expect(screen.getByText('Subscription credits')).toBeVisible()
  })

  it('lists subscription groups in their own block with credit usage and the tier range', () => {
    renderDetails()

    const block = screen.getByRole('region', {
      name: 'Subscription plan groups',
    })
    expect(within(block).queryByText('Ratio')).not.toBeInTheDocument()
    expect(within(block).getByText('Credit usage')).toBeVisible()
    expect(within(block).getByText('0.6x')).toBeVisible()
    expect(within(block).getByText('≈0.25–0.3x')).toBeVisible()
    expect(within(block).queryByText('default')).not.toBeInTheDocument()
  })

  it('shows the signed-in viewer their own plan figure', async () => {
    useAuthStore.getState().auth.setUser({ id: 1, username: 'u', role: 1 })
    selfSubscriptions = [
      {
        subscription: {
          plan_id: 7,
          multiplier: 1,
          price_amount: 27,
          amount_total: 60 * QUOTA_PER_UNIT,
        },
      },
    ]
    renderDetails()

    const block = screen.getByRole('region', {
      name: 'Subscription plan groups',
    })
    expect(await within(block).findByText('Your plan ≈0.27x')).toBeVisible()
  })

  it('values a granted plan without a paid price at its tier list price', async () => {
    useAuthStore.getState().auth.setUser({ id: 1, username: 'u', role: 1 })
    // Admin, redemption and support grants record a paid price of 0.
    selfSubscriptions = [
      {
        subscription: {
          plan_id: 7,
          multiplier: 3,
          price_amount: 0,
          amount_total: 180 * QUOTA_PER_UNIT,
        },
      },
    ]
    renderDetails()

    const block = screen.getByRole('region', {
      name: 'Subscription plan groups',
    })
    expect(await within(block).findByText('Your plan ≈0.25x')).toBeVisible()
  })

  it('shows credit usage only when no plan tier is computable', () => {
    renderDetails([{ ...goPlan, quota_reset_period: 'monthly' }])

    const block = screen.getByRole('region', {
      name: 'Subscription plan groups',
    })
    expect(within(block).getByText('0.6x')).toBeVisible()
    expect(within(block).queryByText('Effective cost')).not.toBeInTheDocument()
  })
})
