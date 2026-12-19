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
import { parseCurrencyDisplayType } from '@/lib/currency'

import { CheckinSettingsSection } from '../general/checkin-settings-section'
import { GroupAccessRulesSection } from '../general/group-access-rules-section'
import { PricingSection } from '../general/pricing-section'
import { QuotaSettingsSection } from '../general/quota-settings-section'
import { PaymentSettingsSection } from '../integrations/payment-settings-section'
import { RatioSettingsCard } from '../models/ratio-settings-card'
import type { BillingSettings } from '../types'
import { createSectionRegistry } from '../utils/section-registry'

const getModelDefaults = (settings: BillingSettings) => ({
  ModelPrice: settings.ModelPrice,
  ModelRatio: settings.ModelRatio,
  CacheRatio: settings.CacheRatio,
  CreateCacheRatio: settings.CreateCacheRatio,
  CompletionRatio: settings.CompletionRatio,
  ImageRatio: settings.ImageRatio,
  AudioRatio: settings.AudioRatio,
  AudioCompletionRatio: settings.AudioCompletionRatio,
  ExposeRatioEnabled: settings.ExposeRatioEnabled,
  BillingMode: settings['billing_setting.billing_mode'],
  BillingExpr: settings['billing_setting.billing_expr'],
  PluginBillingExpr: settings['billing_setting.plugin_billing_expr'],
})

const getGroupDefaults = (settings: BillingSettings) => ({
  TopupGroupRatio: settings.TopupGroupRatio,
  GroupRatio: settings.GroupRatio,
  UserUsableGroups: settings.UserUsableGroups,
  GroupGroupRatio: settings.GroupGroupRatio,
  GroupModelRatio: settings['group_ratio_setting.group_model_ratio'],
  AutoGroups: settings.AutoGroups,
  AutoGroupDescription: settings.AutoGroupDescription,
  MaxTokenAutoGroups: settings.MaxTokenAutoGroups,
  DefaultUseAutoGroup: settings.DefaultUseAutoGroup,
  GroupSpecialUsableGroup:
    settings['group_ratio_setting.group_special_usable_group'],
  GroupDefaultModel: settings.GroupDefaultModel,
  GroupRetryTimes: settings.GroupRetryTimes,
  ModelSquareVisibleGroups:
    settings['console_setting.model_square_visible_groups'],
  ModelSquareGroupCategories:
    settings['console_setting.model_square_group_categories'],
  ModelSquareGroupCategoryIcons:
    settings['console_setting.model_square_group_category_icons'],
  ModelSquareGroupCategoryOrder:
    settings['console_setting.model_square_group_category_order'],
})

const BILLING_SECTIONS = [
  {
    id: 'quota',
    titleKey: 'Quota Settings',
    build: (settings: BillingSettings) => (
      <QuotaSettingsSection
        defaultValues={{
          QuotaForNewUser: settings.QuotaForNewUser,
          QuotaForInviter: settings.QuotaForInviter,
          QuotaForInvitee: settings.QuotaForInvitee,
          TopUpLink: settings.TopUpLink,
          quota_setting: {
            zero_output_token_insurance:
              settings['quota_setting.zero_output_token_insurance'],
            trust_quota_usd: settings['quota_setting.trust_quota_usd'],
            pre_consume_multiplier:
              settings['quota_setting.pre_consume_multiplier'],
            enable_free_model_pre_consume:
              settings['quota_setting.enable_free_model_pre_consume'],
          },
        }}
        complianceConfirmed={
          (settings['payment_setting.compliance_confirmed'] ?? false) &&
          settings['payment_setting.compliance_terms_version'] === 'v1'
        }
      />
    ),
  },
  {
    id: 'currency',
    titleKey: 'Currency & Display',
    build: (settings: BillingSettings) => (
      <PricingSection
        defaultValues={{
          QuotaPerUnit: settings.QuotaPerUnit,
          USDExchangeRate: settings.USDExchangeRate,
          DisplayInCurrencyEnabled: settings.DisplayInCurrencyEnabled,
          DisplayTokenStatEnabled: settings.DisplayTokenStatEnabled,
          general_setting: {
            quota_display_type: parseCurrencyDisplayType(
              settings['general_setting.quota_display_type']
            ),
            custom_currency_symbol:
              settings['general_setting.custom_currency_symbol'] ?? '¤',
            custom_currency_exchange_rate:
              settings['general_setting.custom_currency_exchange_rate'] ?? 1,
          },
        }}
      />
    ),
  },
  {
    id: 'model-pricing',
    titleKey: 'Model Pricing',
    build: (settings: BillingSettings) => (
      <RatioSettingsCard
        titleKey='Model Pricing'
        modelDefaults={getModelDefaults(settings)}
        groupDefaults={getGroupDefaults(settings)}
        toolPricesDefault={settings['tool_price_setting.prices']}
        visibleTabs={['models', 'unset-models', 'tool-prices', 'upstream-sync']}
      />
    ),
  },
  {
    id: 'group-pricing',
    titleKey: 'Group Pricing',
    build: (settings: BillingSettings) => (
      <RatioSettingsCard
        titleKey='Group Pricing'
        modelDefaults={getModelDefaults(settings)}
        groupDefaults={getGroupDefaults(settings)}
        toolPricesDefault={settings['tool_price_setting.prices']}
        visibleTabs={['groups']}
      />
    ),
  },
  {
    id: 'group-access',
    titleKey: 'Group Access Thresholds',
    build: (settings: BillingSettings) => (
      <GroupAccessRulesSection
        defaultValue={settings['console_setting.group_access_rules']}
      />
    ),
  },
  {
    id: 'payment',
    titleKey: 'Payment Gateway',
    build: (settings: BillingSettings) => (
      <PaymentSettingsSection
        defaultValues={{
          PayAddress: settings.PayAddress,
          EpayId: settings.EpayId,
          EpayKey: settings.EpayKey,
          EpayGateways: settings.EpayGateways ?? '[]',
          EpaySignType: settings['payment_setting.epay_sign_type'] ?? 'MD5',
          EpayMerchantPrivateKey:
            settings['payment_setting.epay_merchant_private_key'] ?? '',
          EpayPlatformPublicKey:
            settings['payment_setting.epay_platform_public_key'] ?? '',
          Price: settings.Price,
          MinTopUp: settings.MinTopUp,
          CustomCallbackAddress: settings.CustomCallbackAddress,
          PayMethods: settings.PayMethods,
          AmountOptions: settings['payment_setting.amount_options'],
          AmountDiscount: settings['payment_setting.amount_discount'],
          RedemptionPurchaseEnabled:
            settings['payment_setting.redemption_purchase_enabled'] ?? false,
          StripeApiSecret: settings.StripeApiSecret,
          StripeWebhookSecret: settings.StripeWebhookSecret,
          StripePriceId: settings.StripePriceId,
          StripeUnitPrice: settings.StripeUnitPrice,
          StripeMinTopUp: settings.StripeMinTopUp,
          StripePromotionCodesEnabled: settings.StripePromotionCodesEnabled,
          CreemApiKey: settings.CreemApiKey,
          CreemWebhookSecret: settings.CreemWebhookSecret,
          CreemTestMode: settings.CreemTestMode,
          CreemProducts: settings.CreemProducts,
          MoneroEnabled: settings.MoneroEnabled ?? false,
          MoneroWalletRPCURL: settings.MoneroWalletRPCURL ?? '',
          MoneroWalletRPCUsername: settings.MoneroWalletRPCUsername ?? '',
          MoneroWalletRPCPassword:
            settings.MoneroWalletRPCPassword === '***'
              ? ''
              : (settings.MoneroWalletRPCPassword ?? ''),
          MoneroNetwork: settings.MoneroNetwork ?? 'mainnet',
          MoneroConfirmations: settings.MoneroConfirmations ?? 1,
          MoneroMaxSubaddresses: settings.MoneroMaxSubaddresses ?? 10000,
          MoneroUSDToCurrencyRate: settings.MoneroUSDToCurrencyRate ?? 0,
          NowPaymentsEnabled: settings.NowPaymentsEnabled ?? false,
          NowPaymentsAPIKey:
            settings.NowPaymentsAPIKey === '***'
              ? ''
              : (settings.NowPaymentsAPIKey ?? ''),
          NowPaymentsIPNSecret:
            settings.NowPaymentsIPNSecret === '***'
              ? ''
              : (settings.NowPaymentsIPNSecret ?? ''),
          NowPaymentsAPIBaseURL:
            settings.NowPaymentsAPIBaseURL ?? 'https://api.nowpayments.io',
          NowPaymentsPayCurrencies:
            settings.NowPaymentsPayCurrencies ?? 'btc,usdtbsc',
          NowPaymentsMinTopUp: settings.NowPaymentsMinTopUp ?? 1,
          NowPaymentsUSDToCurrencyRate:
            settings.NowPaymentsUSDToCurrencyRate ?? 0,
          NowPaymentsPaymentExpirationMins:
            settings.NowPaymentsPaymentExpirationMins ?? 60,
          PaymentAnnouncement: settings.PaymentAnnouncement ?? '',
        }}
        waffoDefaultValues={{
          WaffoEnabled: settings.WaffoEnabled ?? false,
          WaffoApiKey: settings.WaffoApiKey ?? '',
          WaffoPrivateKey: settings.WaffoPrivateKey ?? '',
          WaffoPublicCert: settings.WaffoPublicCert ?? '',
          WaffoSandboxPublicCert: settings.WaffoSandboxPublicCert ?? '',
          WaffoSandboxApiKey: settings.WaffoSandboxApiKey ?? '',
          WaffoSandboxPrivateKey: settings.WaffoSandboxPrivateKey ?? '',
          WaffoSandbox: settings.WaffoSandbox ?? false,
          WaffoMerchantId: settings.WaffoMerchantId ?? '',
          WaffoCurrency: settings.WaffoCurrency ?? 'USD',
          WaffoUnitPrice: settings.WaffoUnitPrice ?? 1,
          WaffoMinTopUp: settings.WaffoMinTopUp ?? 1,
          WaffoNotifyUrl: settings.WaffoNotifyUrl ?? '',
          WaffoReturnUrl: settings.WaffoReturnUrl ?? '',
          WaffoPayMethods: settings.WaffoPayMethods ?? '[]',
        }}
        waffoPancakeDefaultValues={{
          WaffoPancakeMerchantID: settings.WaffoPancakeMerchantID ?? '',
          WaffoPancakePrivateKey:
            settings.WaffoPancakePrivateKey === '***'
              ? ''
              : (settings.WaffoPancakePrivateKey ?? ''),
          WaffoPancakeReturnURL: settings.WaffoPancakeReturnURL ?? '',
          WaffoPancakeUseConfiguredProductPrice:
            settings.WaffoPancakeUseConfiguredProductPrice ?? false,
          WaffoPancakePriceExcludesTax:
            settings.WaffoPancakePriceExcludesTax ?? true,
          WaffoPancakeUSDToCurrencyRate:
            settings.WaffoPancakeUSDToCurrencyRate ?? 0,
        }}
        waffoPancakeProvisionedStoreID={settings.WaffoPancakeStoreID ?? ''}
        waffoPancakeProvisionedProductID={settings.WaffoPancakeProductID ?? ''}
        complianceDefaults={{
          confirmed: settings['payment_setting.compliance_confirmed'] ?? false,
          termsVersion:
            settings['payment_setting.compliance_terms_version'] ?? '',
          confirmedAt: settings['payment_setting.compliance_confirmed_at'] ?? 0,
          confirmedBy: settings['payment_setting.compliance_confirmed_by'] ?? 0,
        }}
      />
    ),
  },
  {
    id: 'checkin',
    titleKey: 'Check-in Rewards',
    build: (settings: BillingSettings) => (
      <CheckinSettingsSection
        defaultValues={{
          enabled: settings['checkin_setting.enabled'],
          minQuota: settings['checkin_setting.min_quota'],
          maxQuota: settings['checkin_setting.max_quota'],
          minUserQuota: settings['checkin_setting.min_user_quota'],
          minUsedQuota: settings['checkin_setting.min_used_quota'],
          dailyUserLimit: settings['checkin_setting.daily_user_limit'],
          dailyQuotaLimit: settings['checkin_setting.daily_quota_limit'],
          deductibleGroups: settings['checkin_setting.deductible_groups'],
        }}
      />
    ),
  },
] as const

export type BillingSectionId = (typeof BILLING_SECTIONS)[number]['id']

const billingRegistry = createSectionRegistry<
  BillingSectionId,
  BillingSettings
>({
  sections: BILLING_SECTIONS,
  defaultSection: 'quota',
  basePath: '/system-settings/billing',
  urlStyle: 'path',
})

export const BILLING_SECTION_IDS = billingRegistry.sectionIds
export const BILLING_DEFAULT_SECTION = billingRegistry.defaultSection
export const getBillingSectionNavItems = billingRegistry.getSectionNavItems
export const getBillingSectionContent = billingRegistry.getSectionContent
export const getBillingSectionMeta = billingRegistry.getSectionMeta
