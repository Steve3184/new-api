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
import { Info } from 'lucide-react'
import type { ReactNode } from 'react'
import { useTranslation } from 'react-i18next'

import { QuotaDetailsPopover } from '@/components/quota-details-popover'
import { getSelfSubscriptionFull } from '@/features/subscriptions/api'
import { toIntlLocale } from '@/i18n/languages'
import { formatBillingCurrencyFromUSD } from '@/lib/currency'
import { formatNumber, formatQuota } from '@/lib/format'
import { requireServerSuccess } from '@/lib/server-error-message'
import { useAuthStore } from '@/stores/auth-store'
import { useSystemConfigStore } from '@/stores/system-config-store'

import { getSubscriptionGroupCost } from '../lib/subscription-cost'
import type { SubscriptionGroupPlan } from '../types'

/** Active subscriptions of the signed-in viewer; empty for guests. */
function useOwnSubscriptions() {
  const signedIn = useAuthStore((state) => Boolean(state.auth.user))
  const query = useQuery({
    queryKey: ['pricing', 'own-subscriptions'],
    queryFn: async () =>
      requireServerSuccess(await getSelfSubscriptionFull()).data
        ?.subscriptions ?? [],
    enabled: signedIn,
    staleTime: 60 * 1000,
    retry: false,
    meta: { errorToast: false },
  })
  return signedIn ? (query.data ?? []) : []
}

function formatEffectiveRatio(value: number, locale?: string): string {
  // formatNumber keeps two decimals, which would round tiny ratios to zero.
  if (value > 0 && value < 0.01) {
    return new Intl.NumberFormat(locale, {
      maximumSignificantDigits: 2,
    }).format(value)
  }
  return formatNumber(value, locale)
}

/**
 * Effective real-money ratio of a subscription group's credit usage: the
 * viewer's own plan when they subscribe to the group, otherwise the range
 * across plan tiers on sale, with the per-tier breakdown in a popover.
 */
export function SubscriptionEffectiveCost(props: {
  creditUsage: number
  plans: readonly SubscriptionGroupPlan[]
}) {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  const quotaPerUnit = useSystemConfigStore(
    (state) => state.config.currency.quotaPerUnit
  )
  const ownSubscriptions = useOwnSubscriptions()
  const cost = getSubscriptionGroupCost({
    creditUsage: props.creditUsage,
    plans: props.plans,
    quotaPerUnit,
    ownSubscriptions: ownSubscriptions.map((record) => record.subscription),
  })
  if (!cost.range && !cost.own) return null

  let figure: string
  if (cost.own) {
    figure = t('Your plan ≈{{ratio}}x', {
      ratio: formatEffectiveRatio(cost.own.effectiveRatio, locale),
    })
  } else {
    const min = formatEffectiveRatio(cost.range?.min ?? 0, locale)
    const max = formatEffectiveRatio(cost.range?.max ?? 0, locale)
    figure = min === max ? `≈${min}x` : `≈${min}–${max}x`
  }

  const details = cost.tiers.map((tier) => ({
    label: t('{{plan}} · {{tier}}: {{price}} → {{credits}} credits', {
      plan: tier.planTitle,
      tier: `${tier.multiplier}x`,
      price: formatBillingCurrencyFromUSD(tier.priceAmount, {
        digitsLarge: 2,
        digitsSmall: 2,
        abbreviate: false,
      }),
      credits: formatQuota(tier.credits),
    }),
    value: `≈${formatEffectiveRatio(tier.effectiveRatio, locale)}x`,
  }))
  if (cost.own) {
    details.unshift({
      label: t('Your plan ({{plan}} · {{tier}})', {
        plan: cost.own.planTitle,
        tier: `${cost.own.multiplier}x`,
      }),
      value: `≈${formatEffectiveRatio(cost.own.effectiveRatio, locale)}x`,
    })
  }

  return (
    <QuotaDetailsPopover
      title={t('Effective cost')}
      triggerLabel={t('Effective cost details')}
      details={details}
      description={t(
        'Effective cost = credit usage × plan price per $1 of credits. It assumes the plan credits are fully used.'
      )}
      className='w-auto'
      triggerClassName='w-auto gap-1 font-mono text-sm'
    >
      <span>{figure}</span>
      <Info aria-hidden className='text-muted-foreground size-3.5' />
    </QuotaDetailsPopover>
  )
}

/** Separate block for subscription groups in "Pricing by Group". */
export function SubscriptionGroupsBlock(props: { children: ReactNode }) {
  const { t } = useTranslation()
  return (
    <section
      aria-label={t('Subscription plan groups')}
      className='mt-4 space-y-2 border-t pt-4'
    >
      <h3 className='text-foreground text-sm font-semibold'>
        {t('Subscription plan groups')}
      </h3>
      <p className='text-muted-foreground text-xs leading-relaxed'>
        {t(
          'Credit usage is how fast plan credits are consumed, not the price you pay. Prices here are the subscription credits deducted, as shown in usage logs.'
        )}
      </p>
      {props.children}
    </section>
  )
}
