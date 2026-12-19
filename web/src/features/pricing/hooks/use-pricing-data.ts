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
import { useQuery } from '@tanstack/react-query'
import { useMemo } from 'react'

import { useStatus } from '@/hooks/use-status'
import { requireServerSuccess } from '@/lib/server-error-message'

import { getPricing } from '../api'
import { getEffectiveGroupRatios } from '../lib/model-helpers'
import type { SubscriptionGroupPlan } from '../types'

const EMPTY_GROUPS: string[] = []
const EMPTY_PLANS: Record<string, SubscriptionGroupPlan[]> = {}

export function usePricingData(enabled = true) {
  const { status } = useStatus()

  const { data, isLoading, error, refetch } = useQuery({
    queryKey: ['pricing'],
    queryFn: async () => requireServerSuccess(await getPricing()),
    staleTime: 5 * 60 * 1000,
    enabled,
  })

  // Ensure rates never reach zero to prevent division errors
  const priceRate = useMemo(
    () => Math.max((status?.price as number) ?? 1, 0.001),
    [status?.price]
  )
  const usdExchangeRate = useMemo(
    () => Math.max((status?.usd_exchange_rate as number) ?? priceRate, 0.001),
    [status?.usd_exchange_rate, priceRate]
  )

  const models = useMemo(() => {
    if (!data?.data || !data?.vendors) return []

    const vendorMap = new Map(data.vendors.map((v) => [v.id, v]))
    const subscriptionGroups = data.subscription_groups ?? []

    return data.data.map((model) => {
      const vendor = model.vendor_id
        ? vendorMap.get(model.vendor_id)
        : undefined
      return {
        ...model,
        key: model.model_name,
        vendor_name: vendor?.name,
        vendor_icon: vendor?.icon,
        vendor_description: vendor?.description,
        // Per-model effective ratios, so every price of the model includes
        // its group model ratio rule.
        group_ratio: getEffectiveGroupRatios(model, data.group_ratio ?? {}),
        subscription_groups: subscriptionGroups,
      }
    })
  }, [data])

  return {
    models,
    vendors: data?.vendors ?? [],
    groupRatio: data?.group_ratio ?? {},
    subscriptionGroups: data?.subscription_groups ?? EMPTY_GROUPS,
    subscriptionGroupPlans: data?.subscription_group_plans ?? EMPTY_PLANS,
    modelSquareGroupDescriptions: data?.model_square_group_descriptions ?? {},
    usableGroup: Object.fromEntries(
      Object.entries(data?.usable_group ?? {}).map(([group, value]) => [
        group,
        typeof value === 'string'
          ? { desc: value, ratio: data?.group_ratio?.[group] ?? 1 }
          : value,
      ])
    ),
    endpointMap: data?.supported_endpoint ?? {},
    autoGroups: data?.auto_groups ?? [],
    modelSquareGroups: data?.model_square_groups ?? [],
    modelSquareGroupCategories: data?.model_square_group_categories ?? {},
    modelSquareGroupCategoryIcons:
      data?.model_square_group_category_icons ?? {},
    modelSquareGroupCategoryOrder:
      data?.model_square_group_category_order ?? EMPTY_GROUPS,
    modelOrder: data?.model_order,
    isLoading,
    error,
    refetch,
    priceRate,
    usdExchangeRate,
  }
}
