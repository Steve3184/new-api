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
export {
  addPlanDuration,
  formatBillingPeriod,
  formatDuration,
  formatResetPeriod,
  formatTimestamp,
} from './format'
export {
  describePlan,
  type PlanBenefit,
  type PlanDescription,
} from './plan-benefits'
export {
  applyUsageTier,
  formatMultiplier,
  getUpgradeOptions,
  getUpgradePlanIds,
  getUsageTierOptions,
  isActiveSubscription,
  MAX_USAGE_MULTIPLIER,
  parseUsageTiers,
  type UpgradeOption,
} from './usage-tiers'
export {
  getPlanFormSchema,
  PLAN_FORM_DEFAULTS,
  planToFormValues,
  formValuesToPlanPayload,
  type PlanFormValues,
} from './plan-form'
export {
  canBuyExtraCredits,
  convertExtraCreditsAmount,
  EXTRA_CREDITS_RATE_DECIMALS,
  extraCreditsFromWalletQuota,
  hasExtraCredits,
  isValidExtraCreditsRate,
  isValidExtraCreditsRateText,
  MAX_EXTRA_CREDITS_RATE,
  MAX_EXTRA_CREDITS_WALLET_QUOTA,
  MIN_EXTRA_CREDITS_RATE,
  parseExtraCreditsRateText,
  parseExtraCreditsWalletQuota,
  planAllowsExtraCredits,
  remainingExtraCredits,
  type ExtraCreditsConversion,
} from './extra-credits'
