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
import { SettingsPage } from '../components/settings-page'
import type { AuthSettings } from '../types'
import {
  AUTH_DEFAULT_SECTION,
  getAuthSectionContent,
  getAuthSectionMeta,
} from './section-registry.tsx'

const defaultAuthSettings: AuthSettings = {
  PasswordLoginEnabled: true,
  UserBannedMessage: '',
  PasswordRegisterEnabled: true,
  EmailVerificationEnabled: false,
  RegisterEnabled: true,
  EmailDomainRestrictionEnabled: false,
  EmailDomainRewardRestrictionEnabled: false,
  'oauth_bind_reward.rewards': '{}',
  EmailAliasRestrictionEnabled: false,
  EmailDomainWhitelist: '',
  ServerAddress: '',
  GitHubOAuthEnabled: false,
  GitHubClientId: '',
  GitHubClientSecret: '',
  GitHubAPIToken: '',
  'discord.enabled': false,
  'discord.client_id': '',
  'discord.client_secret': '',
  'oidc.enabled': false,
  'oidc.display_name': '',
  'oidc.client_id': '',
  'oidc.client_secret': '',
  'oidc.well_known': '',
  'oidc.authorization_endpoint': '',
  'oidc.token_endpoint': '',
  'oidc.user_info_endpoint': '',
  TelegramOAuthEnabled: false,
  'telegram.client_id': '',
  'telegram.client_secret': '',
  TelegramBotToken: '',
  TelegramBotName: '',
  LinuxDOOAuthEnabled: false,
  LinuxDOClientId: '',
  LinuxDOClientSecret: '',
  LinuxDOMinimumTrustLevel: '0',
  WeChatAuthEnabled: false,
  WeChatServerAddress: '',
  WeChatServerToken: '',
  WeChatAccountQRCodeImageURL: '',
  TurnstileCheckEnabled: false,
  TurnstileSiteKey: '',
  TurnstileSecretKey: '',
  CaptchaType: 'turnstile',
  LoginCaptchaType: '',
  RegisterCaptchaType: '',
  ResetPasswordCaptchaType: '',
  CheckinCaptchaType: '',
  RedemptionCaptchaType: '',
  HCaptchaEnabled: false,
  HCaptchaSiteKey: '',
  HCaptchaSecretKey: '',
  CapEnabled: false,
  CapServerURL: '',
  CapAdminAPIKey: '',
  CapSiteKey: '',
  CapSecretKey: '',
  CapCheckinSiteKey: '',
  CapCheckinSecretKey: '',
  LoginCaptchaDifficulty: 4,
  CheckinCaptchaDifficulty: 4,
  ForceCheckinCaptcha: false,
  ForceRedemptionCaptcha: false,
  'passkey.enabled': false,
  'passkey.rp_display_name': '',
  'passkey.rp_id': '',
  'passkey.legacy_rp_ids': '',
  'passkey.origins': '',
  'passkey.allow_insecure_origin': false,
  'passkey.user_verification': 'preferred',
  'passkey.attachment_preference': '',
  'registration_risk.mode': 'off',
  'registration_risk.reward_threshold': 50,
  'registration_risk.block_threshold': 0,
  'registration_risk.abuseipdb_api_key': '',
  'registration_risk.asn_mmdb_path': '',
  'registration_risk.ip2location_download_secret': '',
  'registration_risk.ip2location_update_days': 7,
  'registration_risk.hosting_asns': '',
  'registration_risk.weights': '',
  'registration_risk.ip_window_hours': 168,
  'registration_risk.subnet_max': 3,
  'registration_risk.global_hourly_max': 0,
  'registration_risk.inviter_window_hours': 168,
  'registration_risk.inviter_risky_invitees': 3,
}

export function AuthSettings() {
  return (
    <SettingsPage
      routePath='/_authenticated/system-settings/auth/$section'
      defaultSettings={defaultAuthSettings}
      defaultSection={AUTH_DEFAULT_SECTION}
      getSectionContent={getAuthSectionContent}
      getSectionMeta={getAuthSectionMeta}
    />
  )
}
