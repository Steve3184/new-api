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

import { getPricing } from '@/features/pricing/api'
import { useStatus } from '@/hooks/use-status'
import { resolveModelProvider } from '@/lib/model-provider'
import { getModuleAccessFromStatus } from '@/lib/nav-modules'
import { requireServerSuccess } from '@/lib/server-error-message'
import { useAuthStore } from '@/stores/auth-store'

import { getPlatformTraffic } from '../api'

export type CatalogVendor = {
  name: string
  /** Lobe icon name, when the vendor has one. */
  icon?: string
  /** Set up on this deployment, so the pricing page can filter by its name. */
  configured: boolean
  /** Model names in the pricing page's recommended order. */
  models: string[]
}

export type PlatformStats = {
  /** Models the visitor can see on the pricing page, when there are any. */
  models?: number
  /**
   * Distinct vendors behind those models, when any can be told. A model
   * without a configured vendor is attributed by its name.
   */
  vendors?: number
  /** Those vendors with their models, the largest first. */
  catalog: CatalogVendor[]
  /** Requests and tokens served in the last minute, across all users. */
  traffic?: { rpm: number; tpm: number }
  /** False while a first answer is still on its way. */
  settled: boolean
}

const TRAFFIC_REFRESH_MS = 15 * 1000
// A homepage figure that fails to load is simply left out.
const QUIET = { retry: false, meta: { errorToast: false } } as const

/**
 * Live figures about this deployment for the homepage.
 *
 * The catalog counts come from the pricing page's data and the traffic rates
 * from the rankings module, so nothing is requested that the visitor could
 * not open themselves. A figure without data stays undefined.
 */
export function usePlatformStats(enabled: boolean): PlatformStats {
  const { status } = useStatus()
  const signedIn = useAuthStore((state) => Boolean(state.auth.user))
  const snapshot = status as Record<string, unknown> | null
  const pricingAccess = getModuleAccessFromStatus(snapshot, 'pricing')
  const rankingsAccess = getModuleAccessFromStatus(snapshot, 'rankings')

  const pricing = useQuery({
    queryKey: ['pricing'],
    queryFn: async () => requireServerSuccess(await getPricing()),
    staleTime: 5 * 60 * 1000,
    enabled:
      enabled &&
      pricingAccess.enabled &&
      (!pricingAccess.requireAuth || signedIn),
    ...QUIET,
  })
  const traffic = useQuery({
    queryKey: ['platform-traffic'],
    queryFn: async () => requireServerSuccess(await getPlatformTraffic()),
    refetchInterval: TRAFFIC_REFRESH_MS,
    enabled:
      enabled &&
      rankingsAccess.enabled &&
      (!rankingsAccess.requireAuth || signedIn),
    ...QUIET,
  })

  const pricingData = pricing.data
  const catalog = useMemo(() => {
    const configuredVendors = new Map(
      (pricingData?.vendors ?? []).map((vendor) => [vendor.id, vendor])
    )
    const byName = new Map<string, CatalogVendor>()
    for (const model of pricingData?.data ?? []) {
      const configured = model.vendor_id
        ? configuredVendors.get(model.vendor_id)
        : undefined
      const vendor = configured ?? resolveModelProvider(model.model_name)
      if (!vendor) continue
      const key = vendor.name.toLowerCase()
      let entry = byName.get(key)
      if (!entry) {
        entry = { name: vendor.name, configured: false, models: [] }
        byName.set(key, entry)
      }
      entry.icon ??= vendor.icon
      // The pricing page filters by the name the deployment gave the vendor.
      if (configured && !entry.configured) {
        entry.name = configured.name
        entry.configured = true
      }
      entry.models.push(model.model_name)
    }

    // Models missing from the recommended order follow it by name, as on the
    // pricing page.
    const recommended = pricingData?.model_order?.recommended ?? []
    const rank = new Map(recommended.map((name, index) => [name, index]))
    const vendors = [...byName.values()]
    for (const vendor of vendors) {
      vendor.models.sort(
        (a, b) =>
          (rank.get(a) ?? recommended.length) -
            (rank.get(b) ?? recommended.length) || a.localeCompare(b)
      )
    }
    return vendors.sort(
      (a, b) =>
        b.models.length - a.models.length || a.name.localeCompare(b.name)
    )
  }, [pricingData])

  return {
    models: (pricingData?.data ?? []).length || undefined,
    vendors: catalog.length || undefined,
    catalog,
    traffic: traffic.data?.data,
    settled: enabled && !pricing.isLoading && !traffic.isLoading,
  }
}
