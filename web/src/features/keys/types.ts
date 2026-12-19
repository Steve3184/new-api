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
import { z } from 'zod'

// ============================================================================
// API Key Schema & Types
// ============================================================================

export const apiKeySchema = z.object({
  id: z.number(),
  name: z.string(),
  key: z.string(),
  status: z.number(), // 1: enabled, 2: disabled, 3: expired, 4: exhausted
  remain_quota: z.number(),
  used_quota: z.number(),
  unlimited_quota: z.boolean(),
  expired_time: z.number(), // -1 for never expires
  created_time: z.number(),
  accessed_time: z.number(),
  group: z.string().nullish().default(''),
  auto_groups: z.array(z.string()).nullish().default(null),
  auto_routes: z.record(z.string(), z.array(z.string())).nullish(),
  total_quota: z.number().optional(),
  rpm: z.number().optional(),
  /** Requests in progress with the key, on every node. */
  in_flight: z.number().optional(),
  cross_group_retry: z
    .preprocess((v) => {
      if (v === 1) return true
      if (v === 0) return false
      return v
    }, z.boolean())
    .optional()
    .default(false),
  model_limits_enabled: z.boolean(),
  model_limits: z.string().nullish().default(''),
  allow_ips: z.string().nullish().default(''),
  allow_user_quota_query: z.boolean().optional().default(false),
})

export type ApiKey = z.infer<typeof apiKeySchema>

export type ApiKeyAutoRoutes = Record<string, string[]>

export interface TokenAutoRoutesResponse {
  auto_routes: ApiKeyAutoRoutes
}

// ============================================================================
// API Request/Response Types
// ============================================================================

export interface ApiResponse<T = unknown> {
  success: boolean
  message?: string
  data?: T
}

export interface GetApiKeysParams {
  p?: number
  size?: number
}

export interface GetApiKeysResponse {
  success: boolean
  message?: string
  data?: {
    items: ApiKey[]
    total: number
    page: number
    page_size: number
  }
}

export interface SearchApiKeysParams {
  keyword?: string
  token?: string
  p?: number
  size?: number
}

export interface ApiKeyFormData {
  name: string
  remain_quota: number
  expired_time: number
  unlimited_quota: boolean
  model_limits_enabled: boolean
  model_limits: string
  allow_ips: string
  allow_user_quota_query: boolean
  group: string
  auto_groups: string[]
  auto_routes: ApiKeyAutoRoutes
  cross_group_retry: boolean
}

/**
 * Settings of an API key that is created later, such as the key a chat preset
 * creates for each user on first use. An empty name means the default name.
 */
export type ApiKeyTemplate = Omit<ApiKeyFormData, 'expired_time'>

export interface TokenAutoGroupsConfig {
  groups: string[]
  max_count: number
}

export interface TokenAutoRouteModelStatus {
  model: string
  total_channels: number
  enabled_channels: number
  auto_disabled: number
  manual_disabled: number
  state:
    | 'available'
    | 'degraded'
    | 'auto_disabled'
    | 'disabled'
    | 'unavailable'
    | string
  last_reason?: string
  last_changed_at?: number
  groups: Array<{
    group: string
    total_channels: number
    enabled_channels: number
    auto_disabled: number
    manual_disabled: number
    state: string
  }>
}

export interface TokenAutoRouteStatus {
  virtual_model: string
  chain: string[]
  models: TokenAutoRouteModelStatus[]
}

export interface TokenAutoRouteStatusResponse {
  routes: TokenAutoRouteStatus[]
  auto_groups: string[]
  updated_at: number
}

export interface TokenGroupNames {
  source_groups: string[]
  target_groups: string[]
}

export interface TokenGroupMigrationResult {
  source_group: string
  target_group: string
  migrated: number
}

// ============================================================================
// Dialog Types
// ============================================================================

export type ApiKeysDialogType =
  | 'create'
  | 'update'
  | 'delete'
  | 'batch-delete'
  | 'cc-switch'
  | 'use-key'
  | 'auto-route-status'
  | 'reset-used-quota'
  | 'migrate-group'
