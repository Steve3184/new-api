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
import type { RegistrationRisk, RiskSignal } from '@/features/users/types'

export type SystemOption = {
  key: string
  value: string
}

export type SystemOptionKey = string

export type SystemOptionsResponse = {
  success: boolean
  message: string
  data: SystemOption[]
}

export type UpdateOptionRequest = {
  key: string
  value: string | boolean | number
}

export type UpdateOptionResponse = {
  success: boolean
  message: string
}

export type ClearSupportDataResponse = {
  success: boolean
  message: string
  data?: {
    conversations: number
    messages: number
  }
}

export type SMTPTestEmailResponse = {
  success: boolean
  message: string
}

export type SMTPTestEmailType =
  | 'smtp'
  | 'verification'
  | 'password_reset'
  | 'email_binding'
  | 'email_change'
  | 'security'
  | 'notification'
  | 'low_balance'
  | 'subscription_low_balance'
  | 'channel_disabled'
  | 'channel_enabled'
  | 'channel_test'
  | 'upstream_update'

export type SMTPTestEmailRequest = {
  email: string
  type: SMTPTestEmailType
  security_event?: string
}

export interface PasskeyDomainChange {
  rp_id: string
  legacy_rp_ids: string
  origins: string
  previous_rp_id: string
  effective_rp_id: string
  removed_rp_ids: string[]
  affected_credentials: number
  unknown_credentials: number
  confirmation_required: boolean
  removal_confirmation: string
}

export interface UpdatePasskeyDomainsRequest {
  rp_id: string
  legacy_rp_ids: string
  origins: string
  preview: boolean
  removal_confirmation?: string
}

export interface UpdatePasskeyDomainsResponse extends UpdateOptionResponse {
  code?: string
  data: PasskeyDomainChange
}

export type ConfirmPaymentComplianceResponse = {
  success: boolean
  message: string
  data?: {
    confirmed: boolean
    terms_version: string
    confirmed_at: number
    confirmed_by: number
  }
}

export type SystemTaskStatus = 'pending' | 'running' | 'succeeded' | 'failed'

export type SystemTask<
  TPayload = Record<string, unknown>,
  TState = Record<string, unknown>,
  TResult = Record<string, unknown>,
> = {
  id: number
  task_id: string
  type: string
  status: SystemTaskStatus
  active_key?: string
  payload?: TPayload
  state?: TState
  result?: TResult
  error?: string
  locked_by?: string
  locked_until?: number
  created_at: number
  updated_at: number
}

export type LogCleanupTaskPayload = {
  target_timestamp: number
  batch_size: number
}

export type LogCleanupTaskState = {
  total: number
  processed: number
  progress: number
  remaining: number
}

export type LogCleanupTaskResult = {
  deleted_count: number
}

export type LogCleanupTask = SystemTask<
  LogCleanupTaskPayload,
  LogCleanupTaskState,
  LogCleanupTaskResult
>

export type SystemTaskResponse<TTask = SystemTask | null> = {
  success: boolean
  message: string
  data?: TTask
}

export type SystemTaskListResponse = {
  success: boolean
  message: string
  data?: SystemTask[]
  total: number
}

export type SystemTaskFilters = {
  type?: string
  status?: SystemTaskStatus | ''
  scope?: 'active' | 'history'
  offset?: number
}

export type SiteAndAppearanceSettings = {
  Notice: string
  NoticePopupEnabled: boolean
  NoticePopupMode: 'home' | 'dashboard' | 'both'
  NoticePopupOnDashboardEnabled: boolean
  NoticeHeaderButtonMode: 'popover' | 'dialog'
  SystemName: string
  Logo: string
  Footer: string
  About: string
  HomePageContent: string
  ServerAddress: string
  TaskPublicAddress: string
  'general_setting.docs_link': string
  'legal.user_agreement': string
  'legal.privacy_policy': string
  HeaderNavModules: string
  SidebarModulesAdmin: string
  'console_setting.background_image': string
  'console_setting.background_blur_opacity': number
  'console_setting.legal_background_enabled': boolean
  'console_setting.auth_background_enabled': boolean
  'console_setting.auth_page_style': 'centered' | 'split'
  'console_setting.auth_split_image': string
  'console_setting.default_theme': 'system' | 'light' | 'dark'
  'console_setting.default_theme_override': 'none' | 'light' | 'dark'
  'console_setting.default_theme_preset':
    | 'default'
    | 'anthropic'
    | 'simple-large'
    | 'underground'
    | 'rose-garden'
    | 'lake-view'
    | 'sunset-glow'
    | 'forest-whisper'
    | 'ocean-breeze'
    | 'lavender-dream'
  'console_setting.default_theme_font': 'default' | 'sans' | 'serif'
  'console_setting.default_theme_radius':
    | 'default'
    | 'none'
    | 'sm'
    | 'md'
    | 'lg'
    | 'xl'
  'console_setting.default_theme_scale': 'default' | 'sm' | 'lg' | 'xl'
  'console_setting.default_sidebar_variant': 'inset' | 'floating' | 'sidebar'
  'console_setting.default_sidebar_layout': 'expanded' | 'icon' | 'offcanvas'
  'console_setting.default_content_layout': 'full' | 'centered'
  'console_setting.default_direction': 'ltr' | 'rtl'
  'console_setting.model_square_default_view': 'card' | 'table'
  'console_setting.model_square_card_page_size': number
  'console_setting.model_square_table_page_size': number
  'console_setting.spa_meta_description': string
  'console_setting.spa_meta_og_type': string
  'console_setting.spa_meta_og_description': string
  'console_setting.homepage_style':
    | 'default'
    | 'custom'
    | 'preset-1'
    | 'preset-2'
    | 'preset-3'
  'console_setting.homepage_preset_title_mode': 'i18n' | 'english'
  'console_setting.homepage_preset_sla_enabled': boolean
  'console_setting.homepage_preset_sla_text': string
}

export type AppearanceSettingKey =
  | 'HomePageContent'
  | 'console_setting.background_image'
  | 'console_setting.background_blur_opacity'
  | 'console_setting.legal_background_enabled'
  | 'console_setting.auth_background_enabled'
  | 'console_setting.auth_page_style'
  | 'console_setting.auth_split_image'
  | 'console_setting.default_theme'
  | 'console_setting.default_theme_override'
  | 'console_setting.default_theme_preset'
  | 'console_setting.default_theme_font'
  | 'console_setting.default_theme_radius'
  | 'console_setting.default_theme_scale'
  | 'console_setting.default_sidebar_variant'
  | 'console_setting.default_sidebar_layout'
  | 'console_setting.default_content_layout'
  | 'console_setting.default_direction'
  | 'console_setting.model_square_default_view'
  | 'console_setting.model_square_card_page_size'
  | 'console_setting.model_square_table_page_size'
  | 'console_setting.homepage_style'
  | 'console_setting.homepage_preset_title_mode'
  | 'console_setting.homepage_preset_sla_enabled'
  | 'console_setting.homepage_preset_sla_text'

/** Options edited under Appearance Settings. */
export type AppearanceSettings = Pick<
  SiteAndAppearanceSettings,
  AppearanceSettingKey
>

/** Options edited under Site & Branding. */
export type SiteSettings = Omit<SiteAndAppearanceSettings, AppearanceSettingKey>

export type AuthSettings = {
  PasswordLoginEnabled: boolean
  UserBannedMessage: string
  PasswordRegisterEnabled: boolean
  EmailVerificationEnabled: boolean
  RegisterEnabled: boolean
  EmailDomainRestrictionEnabled: boolean
  EmailDomainRewardRestrictionEnabled: boolean
  'oauth_bind_reward.rewards': string
  EmailAliasRestrictionEnabled: boolean
  EmailDomainWhitelist: string
  ServerAddress: string
  GitHubOAuthEnabled: boolean
  GitHubClientId: string
  GitHubClientSecret: string
  GitHubAPIToken: string
  'discord.enabled': boolean
  'discord.client_id': string
  'discord.client_secret': string
  'oidc.enabled': boolean
  'oidc.display_name': string
  'oidc.client_id': string
  'oidc.client_secret': string
  'oidc.well_known': string
  'oidc.authorization_endpoint': string
  'oidc.token_endpoint': string
  'oidc.user_info_endpoint': string
  TelegramOAuthEnabled: boolean
  'telegram.client_id': string
  'telegram.client_secret': string
  TelegramBotToken: string
  TelegramBotName: string
  LinuxDOOAuthEnabled: boolean
  LinuxDOClientId: string
  LinuxDOClientSecret: string
  LinuxDOMinimumTrustLevel: string
  WeChatAuthEnabled: boolean
  WeChatServerAddress: string
  WeChatServerToken: string
  WeChatAccountQRCodeImageURL: string
  TurnstileCheckEnabled: boolean
  TurnstileSiteKey: string
  TurnstileSecretKey: string
  CaptchaType: 'none' | 'turnstile' | 'hcaptcha' | 'cap'
  LoginCaptchaType: '' | 'none' | 'turnstile' | 'hcaptcha' | 'cap'
  RegisterCaptchaType: '' | 'none' | 'turnstile' | 'hcaptcha' | 'cap'
  ResetPasswordCaptchaType: '' | 'none' | 'turnstile' | 'hcaptcha' | 'cap'
  CheckinCaptchaType: '' | 'none' | 'turnstile' | 'hcaptcha' | 'cap'
  RedemptionCaptchaType: '' | 'none' | 'turnstile' | 'hcaptcha' | 'cap'
  HCaptchaEnabled: boolean
  HCaptchaSiteKey: string
  HCaptchaSecretKey: string
  CapEnabled: boolean
  CapServerURL: string
  CapAdminAPIKey: string
  CapSiteKey: string
  CapSecretKey: string
  CapCheckinSiteKey: string
  CapCheckinSecretKey: string
  LoginCaptchaDifficulty: number
  CheckinCaptchaDifficulty: number
  ForceCheckinCaptcha: boolean
  ForceRedemptionCaptcha: boolean
  'passkey.enabled': boolean
  'passkey.rp_display_name': string
  'passkey.rp_id': string
  'passkey.legacy_rp_ids': string
  'passkey.origins': string
  'passkey.allow_insecure_origin': boolean
  'passkey.user_verification': 'required' | 'preferred' | 'discouraged'
  'passkey.attachment_preference': '' | 'platform' | 'cross-platform'
  'registration_risk.mode': 'off' | 'observe' | 'enforce'
  'registration_risk.reward_threshold': number
  'registration_risk.block_threshold': number
  'registration_risk.abuseipdb_api_key': string
  'registration_risk.asn_mmdb_path': string
  'registration_risk.ip2location_download_secret': string
  'registration_risk.ip2location_update_days': number
  'registration_risk.hosting_asns': string
  'registration_risk.weights': string
  'registration_risk.ip_window_hours': number
  'registration_risk.subnet_max': number
  'registration_risk.global_hourly_max': number
  'registration_risk.inviter_window_hours': number
  'registration_risk.inviter_risky_invitees': number
}

export type RegistrationRiskStatus = {
  asn_database: {
    path: string
    loaded: boolean
    database_type: string
    build_time: number
    error: string
  }
  ip2location: {
    configured: boolean
    path: string
    file_time: number
    last_attempt: number
    last_success: number
    last_error: string
    updating: boolean
  }
  abuseipdb: {
    configured: boolean
    remaining: number
    blocked_until: number
    last_error: string
  }
  default_weights: Record<string, number>
}

export type RegistrationRiskTestResult = {
  risk: RegistrationRisk
  signals: RiskSignal[] | null
}

export type ContentSettings = {
  PlaygroundSettings: string
  StatusCheckGroups: string
  StatusCheckCacheExcludedModels: string
  StatusCheckAnnouncement: string
  StatusCheckFlexibleMode: string
  StatusCheckDegradationMode: string
  GroupRatio: string
  ModelRatio: string
  'console_setting.api_info': string
  'console_setting.announcements': string
  'console_setting.faq': string
  'console_setting.uptime_kuma_groups': string
  'console_setting.api_info_enabled': boolean
  'console_setting.announcements_enabled': boolean
  'console_setting.faq_enabled': boolean
  'console_setting.uptime_kuma_enabled': boolean
  DataExportEnabled: boolean
  DataExportDefaultTime: string
  DataExportInterval: number
  Chats: string
  ChatPresetSettings: string
  DrawingEnabled: boolean
  MjNotifyEnabled: boolean
  MjAccountFilterEnabled: boolean
  MjForwardUrlEnabled: boolean
  MjModeClearEnabled: boolean
  MjActionCheckSuccessEnabled: boolean
  CustomTabs: string
}

export type ModelSettings = {
  'global.pass_through_request_enabled': boolean
  'global.thinking_model_blacklist': string
  'global.chat_completions_to_responses_policy': string
  'global.responses_to_chat_completions_policy': string
  'global.effort_model_routes': string
  'general_setting.ping_interval_enabled': boolean
  'general_setting.ping_interval_seconds': number
  'gemini.safety_settings': string
  'gemini.version_settings': string
  'gemini.supported_imagine_models': string
  'gemini.thinking_adapter_enabled': boolean
  'gemini.thinking_adapter_budget_tokens_percentage': number
  'gemini.function_call_thought_signature_enabled': boolean
  'gemini.remove_function_response_id_enabled': boolean
  'claude.model_headers_settings': string
  'claude.default_max_tokens': string
  'claude.thinking_adapter_enabled': boolean
  'claude.thinking_adapter_budget_tokens_percentage': number
  'grok.violation_deduction_enabled': boolean
  'grok.violation_deduction_amount': number
  ModelPrice: string
  ModelRatio: string
  CacheRatio: string
  CreateCacheRatio: string
  CompletionRatio: string
  ImageRatio: string
  AudioRatio: string
  AudioCompletionRatio: string
  ExposeRatioEnabled: boolean
  'billing_setting.billing_mode': string
  'billing_setting.billing_expr': string
  'billing_setting.plugin_billing_expr': string
  'tool_price_setting.prices': string
  TopupGroupRatio: string
  GroupRatio: string
  UserUsableGroups: string
  GroupGroupRatio: string
  AutoGroups: string
  AutoGroupDescription: string
  MaxTokenAutoGroups: number
  DefaultUseAutoGroup: boolean
  'group_ratio_setting.group_special_usable_group': string
  'model_deployment.ionet.api_key': string
  'model_deployment.ionet.enabled': boolean
}

export type BillingSettings = {
  QuotaForNewUser: number
  QuotaForInviter: number
  QuotaForInvitee: number
  TopUpLink: string
  'quota_setting.enable_free_model_pre_consume': boolean
  'quota_setting.zero_output_token_insurance': boolean
  'quota_setting.trust_quota_usd': number
  'quota_setting.pre_consume_multiplier': number
  QuotaPerUnit: number
  USDExchangeRate: number
  'general_setting.quota_display_type': string
  'general_setting.custom_currency_symbol': string
  'general_setting.custom_currency_exchange_rate': number
  DisplayInCurrencyEnabled: boolean
  DisplayTokenStatEnabled: boolean
  ModelPrice: string
  ModelRatio: string
  CacheRatio: string
  CreateCacheRatio: string
  CompletionRatio: string
  ImageRatio: string
  AudioRatio: string
  AudioCompletionRatio: string
  ExposeRatioEnabled: boolean
  'billing_setting.billing_mode': string
  'billing_setting.billing_expr': string
  'billing_setting.plugin_billing_expr': string
  'tool_price_setting.prices': string
  TopupGroupRatio: string
  GroupRatio: string
  UserUsableGroups: string
  GroupGroupRatio: string
  AutoGroups: string
  AutoGroupDescription: string
  MaxTokenAutoGroups: number
  DefaultUseAutoGroup: boolean
  'group_ratio_setting.group_special_usable_group': string
  'group_ratio_setting.group_model_ratio': string
  GroupDefaultModel: string
  GroupRetryTimes: string
  'console_setting.model_square_visible_groups': string
  'console_setting.model_square_group_categories': string
  'console_setting.model_square_group_category_icons': string
  'console_setting.model_square_group_category_order': string
  'console_setting.group_access_rules': string
  PayAddress: string
  EpayId: string
  EpayKey: string
  EpayGateways: string
  Price: number
  MinTopUp: number
  CustomCallbackAddress: string
  PayMethods: string
  'payment_setting.amount_options': string
  'payment_setting.amount_discount': string
  'payment_setting.redemption_purchase_enabled': boolean
  'payment_setting.epay_sign_type': 'MD5' | 'RSA'
  'payment_setting.epay_merchant_private_key': string
  'payment_setting.epay_platform_public_key': string
  'payment_setting.compliance_confirmed': boolean
  'payment_setting.compliance_terms_version': string
  'payment_setting.compliance_confirmed_at': number
  'payment_setting.compliance_confirmed_by': number
  'payment_setting.compliance_confirmed_ip': string
  StripeApiSecret: string
  StripeWebhookSecret: string
  StripePriceId: string
  StripeUnitPrice: number
  StripeMinTopUp: number
  StripePromotionCodesEnabled: boolean
  CreemApiKey: string
  CreemWebhookSecret: string
  CreemTestMode: boolean
  CreemProducts: string
  WaffoEnabled: boolean
  WaffoApiKey: string
  WaffoPrivateKey: string
  WaffoPublicCert: string
  WaffoSandboxPublicCert: string
  WaffoSandboxApiKey: string
  WaffoSandboxPrivateKey: string
  WaffoSandbox: boolean
  WaffoMerchantId: string
  WaffoCurrency: string
  WaffoUnitPrice: number
  WaffoMinTopUp: number
  WaffoNotifyUrl: string
  WaffoReturnUrl: string
  WaffoPayMethods: string
  WaffoPancakeMerchantID: string
  WaffoPancakePrivateKey: string
  WaffoPancakeReturnURL: string
  WaffoPancakeUseConfiguredProductPrice: boolean
  WaffoPancakePriceExcludesTax: boolean
  WaffoPancakeUSDToCurrencyRate: number
  // Bound by the operator through the catalog flow in the admin Pancake
  // section (saved via /api/option/waffo-pancake/save).
  WaffoPancakeStoreID: string
  WaffoPancakeProductID: string
  MoneroEnabled: boolean
  MoneroWalletRPCURL: string
  MoneroWalletRPCUsername: string
  MoneroWalletRPCPassword: string
  MoneroNetwork: 'mainnet' | 'testnet' | 'stagenet'
  MoneroConfirmations: number
  MoneroMaxSubaddresses: number
  MoneroUSDToCurrencyRate: number
  NowPaymentsEnabled: boolean
  NowPaymentsAPIKey: string
  NowPaymentsIPNSecret: string
  NowPaymentsAPIBaseURL: string
  NowPaymentsPayCurrencies: string
  NowPaymentsMinTopUp: number
  NowPaymentsUSDToCurrencyRate: number
  NowPaymentsPaymentExpirationMins: number
  'checkin_setting.enabled': boolean
  'checkin_setting.min_quota': number
  'checkin_setting.max_quota': number
  'checkin_setting.min_user_quota': number
  'checkin_setting.min_used_quota': number
  'checkin_setting.daily_user_limit': number
  'checkin_setting.daily_quota_limit': number
  'checkin_setting.deductible_groups': string
  PaymentAnnouncement: string
}

export type OperationsSettings = {
  DefaultCollapseSidebar: boolean
  DemoSiteEnabled: boolean
  SelfUseModeEnabled: boolean
  'console_setting.hide_upstream_request_id': boolean
  'error_rewrite.enabled': boolean
  'error_rewrite.affect_usage_logs': boolean
  'error_rewrite.body_keyword_trigger_enabled': boolean
  'error_rewrite.body_keyword_triggers': string
  'error_rewrite.rules': string
  QuotaRemindEnabled: boolean
  QuotaRemindThreshold: string
  SupportEnabled: boolean
  SupportMessageLimit: number
  EmailProvider: 'smtp' | 'resend'
  ResendApiKey: string
  ResendKeyConfigured: boolean
  ResendFrom: string
  SMTPServer: string
  SMTPPort: string
  SMTPAccount: string
  SMTPFrom: string
  SMTPToken: string
  SMTPSSLEnabled: boolean
  SMTPStartTLSEnabled: boolean
  SMTPInsecureSkipVerify: boolean
  SMTPForceAuthLogin: boolean
  EmailVerificationTemplate: string
  EmailPasswordResetTemplate: string
  EmailBindingTemplate: string
  EmailSecurityNotificationTemplate: string
  EmailNotificationTemplate: string
  WorkerUrl: string
  WorkerValidKey: string
  WorkerAllowHttpImageRequestEnabled: boolean
  WorkerMeshyImageProxyEnabled: boolean
  WorkerMeshyImageProxyBaseURL: string
  WorkerMeshyImageProxyAPIKey: string
  LogConsumeEnabled: boolean
  'log_setting.user_export_enabled': boolean
  'log_setting.max_range_days': number
  'system_task_setting.retention_days': number
  'performance_setting.disk_cache_enabled': boolean
  'performance_setting.disk_cache_threshold_mb': number
  'performance_setting.disk_cache_max_size_mb': number
  'performance_setting.disk_cache_path': string
  'performance_setting.monitor_enabled': boolean
  'performance_setting.monitor_cpu_threshold': number
  'performance_setting.monitor_memory_threshold': number
  'performance_setting.monitor_disk_threshold': number
  'perf_metrics_setting.enabled': boolean
  'perf_metrics_setting.exclude_upstream_400_errors': boolean
  'perf_metrics_setting.flush_interval': number
  'perf_metrics_setting.bucket_time': 'hour' | 'minute' | '5min'
  'perf_metrics_setting.retention_days': number
}

export type SecuritySettings = {
  ModelRequestRateLimitEnabled: boolean
  ModelRequestRateLimitCount: number
  ModelRequestRateLimitSuccessCount: number
  ModelRequestRateLimitDurationMinutes: number
  ModelRequestRateLimitGroup: string
  'fetch_setting.enable_ssrf_protection': boolean
  'fetch_setting.allow_private_ip': boolean
  'fetch_setting.domain_filter_mode': boolean
  'fetch_setting.ip_filter_mode': boolean
  'fetch_setting.domain_list': string[]
  'fetch_setting.ip_list': string[]
  'fetch_setting.allowed_ports': number[]
  'fetch_setting.apply_ip_filter_for_domain': boolean
  'token_setting.max_user_tokens': number
}

export type UpstreamChannel = {
  id: number
  name: string
  base_url: string
  status: number
  type?: number
}

export type RatioType =
  | 'model_ratio'
  | 'completion_ratio'
  | 'cache_ratio'
  | 'create_cache_ratio'
  | 'image_ratio'
  | 'audio_ratio'
  | 'audio_completion_ratio'
  | 'model_price'
  | 'billing_mode'
  | 'billing_expr'

export type RatioDifference = {
  current: number | string | null
  upstreams: Record<string, number | string | 'same'>
  confidence: Record<string, boolean>
}

export type DifferencesMap = Record<
  string,
  Partial<Record<RatioType, RatioDifference>>
>

export type PricingSyncValues = Partial<Record<RatioType, number | string>>
export type PricingSyncModels = Record<
  string,
  { current: PricingSyncValues; upstreams: Record<string, PricingSyncValues> }
>

export type UpstreamChannelsResponse = {
  success: boolean
  message: string
  data: UpstreamChannel[]
}

export type UpstreamConfig = {
  id: number
  name: string
  base_url: string
  endpoint: string
}

export type FetchUpstreamRatiosRequest = {
  include_unchanged?: boolean
  upstreams: UpstreamConfig[]
  timeout: number
}

export type TestResult = {
  name: string
  status: 'success' | 'error'
  error?: string
}

export type UpstreamRatiosResponse = {
  success: boolean
  message: string
  data: {
    differences: DifferencesMap
    prices: PricingSyncModels
    test_results: TestResult[]
  }
}
