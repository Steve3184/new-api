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
import type { SubscriptionGroupPlan } from '../types'

// ----------------------------------------------------------------------------
// Effective cost of subscription credits
// ----------------------------------------------------------------------------
//
// In a subscription group the effective model ratio is how fast plan credits
// are consumed ("credit usage"). What the viewer really pays per credit
// depends on the plan tier: a $30 plan with $60 of credits costs $0.50 per $1
// of credits, so a credit usage of 0.6x costs about 0.30x. The figures assume
// the credits are fully used.

/** One purchasable plan tier whose cost per credit can be computed. */
export type SubscriptionTierCost = {
  planId: number
  planTitle: string
  multiplier: number
  /** Tier price in the plan currency (USD). */
  priceAmount: number
  /** Tier credits in quota units. */
  credits: number
  /** Credit usage × price per $1 of credits. */
  effectiveRatio: number
}

/** The viewer's own subscription in the group. */
export type OwnSubscriptionCost = {
  planId: number
  planTitle: string
  multiplier: number
  effectiveRatio: number
}

export type SubscriptionGroupCost = {
  creditUsage: number
  tiers: SubscriptionTierCost[]
  /** Range across the computable tiers; null when none is computable. */
  range: { min: number; max: number } | null
  own: OwnSubscriptionCost | null
}

/** The fields of a user subscription the own figure is computed from. */
export type OwnSubscriptionInput = {
  plan_id: number
  multiplier?: number
  /** Price actually paid; null, absent or 0 when unknown or granted. */
  price_amount?: number | null
  /** Credits of the subscription in quota units. */
  amount_total: number
}

/**
 * Whether credits of a plan have a fixed real-money price: priced in USD and
 * granted once, not refilled by a reset period.
 */
function hasFixedCreditPrice(plan: SubscriptionGroupPlan): boolean {
  const period = plan.quota_reset_period ?? ''
  return (
    (plan.currency || 'USD').toUpperCase() === 'USD' &&
    (period === '' || period === 'never')
  )
}

function getEffectiveRatio(
  creditUsage: number,
  priceAmount: number,
  credits: number,
  quotaPerUnit: number
): number {
  const creditsUsd = credits / quotaPerUnit
  return creditUsage * (priceAmount / creditsUsd)
}

function getPlanTiers(plan: SubscriptionGroupPlan) {
  if (plan.tiers?.length) return plan.tiers
  return [{ multiplier: 1, price_amount: plan.price_amount }]
}

/**
 * Effective cost of a model's credit usage in one subscription group, per plan
 * tier on sale and for the viewer's own subscription.
 */
export function getSubscriptionGroupCost(params: {
  creditUsage: number
  plans: readonly SubscriptionGroupPlan[]
  /** Quota units per USD. */
  quotaPerUnit: number
  /** The viewer's active subscriptions, if logged in. */
  ownSubscriptions?: readonly OwnSubscriptionInput[]
}): SubscriptionGroupCost {
  const quotaPerUnit = params.quotaPerUnit > 0 ? params.quotaPerUnit : 1
  const tiers: SubscriptionTierCost[] = []
  for (const plan of params.plans) {
    if (!hasFixedCreditPrice(plan) || !(plan.total_amount > 0)) continue
    for (const tier of getPlanTiers(plan)) {
      const multiplier = Math.max(1, Number(tier.multiplier) || 1)
      const priceAmount = Number(tier.price_amount)
      if (!Number.isFinite(priceAmount) || priceAmount < 0) continue
      const credits = plan.total_amount * multiplier
      tiers.push({
        planId: plan.id,
        planTitle: plan.title,
        multiplier,
        priceAmount,
        credits,
        effectiveRatio: getEffectiveRatio(
          params.creditUsage,
          priceAmount,
          credits,
          quotaPerUnit
        ),
      })
    }
  }

  const ratios = tiers.map((tier) => tier.effectiveRatio)
  const range =
    ratios.length > 0
      ? { min: Math.min(...ratios), max: Math.max(...ratios) }
      : null

  let own: OwnSubscriptionCost | null = null
  for (const subscription of params.ownSubscriptions ?? []) {
    const plan = params.plans.find((item) => item.id === subscription.plan_id)
    if (!plan || !hasFixedCreditPrice(plan)) continue
    const multiplier = Math.max(1, Number(subscription.multiplier) || 1)
    const credits =
      subscription.amount_total > 0
        ? subscription.amount_total
        : plan.total_amount * multiplier
    // Admin, redemption and support grants record a paid price of 0, so a
    // missing or zero price falls back to the list price of the tier.
    const priceAmount =
      typeof subscription.price_amount === 'number' &&
      Number.isFinite(subscription.price_amount) &&
      subscription.price_amount > 0
        ? subscription.price_amount
        : getPlanTiers(plan).find((tier) => tier.multiplier === multiplier)
            ?.price_amount
    if (priceAmount == null || !(credits > 0)) continue
    own = {
      planId: plan.id,
      planTitle: plan.title,
      multiplier,
      effectiveRatio: getEffectiveRatio(
        params.creditUsage,
        priceAmount,
        credits,
        quotaPerUnit
      ),
    }
    break
  }

  return { creditUsage: params.creditUsage, tiers, range, own }
}
