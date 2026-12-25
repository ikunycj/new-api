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
// Channel Schema & Types
// ============================================================================

export const channelInfoSchema = z.object({
  is_multi_key: z.boolean().default(false),
  multi_key_size: z.number().default(0),
  multi_key_status_list: z.record(z.string(), z.number()).optional(),
  multi_key_disabled_reason: z.record(z.string(), z.string()).optional(),
  multi_key_disabled_time: z.record(z.string(), z.number()).optional(),
  multi_key_polling_index: z.number().default(0),
  multi_key_mode: z.enum(['random', 'polling']).default('random'),
})

export type ChannelInfo = z.infer<typeof channelInfoSchema>

export const channelSchema = z.object({
  id: z.number(),
  type: z.number(),
  key: z.string().optional(),
  openai_organization: z.string().nullish(),
  test_model: z.string().nullish(),
  status: z.number(), // 1: enabled, 2: manual disabled, 3: auto disabled
  name: z.string(),
  created_time: z.number(),
  test_time: z.number(),
  last_test_time: z.number().default(0),
  last_test_is_auto: z.boolean().default(false),
  last_test_ttft_ms: z.number().default(0),
  last_test_ttft_at_ms: z.number().default(0),
  response_time: z.number(), // in milliseconds
  base_url: z.string().nullish(),
  other: z.string().default(''),
  balance: z.number().default(0), // in USD
  balance_updated_time: z.number(),
  models: z.string().default(''),
  group: z.string().default(''),
  used_quota: z.number().default(0),
  model_mapping: z.string().nullish(),
  status_code_mapping: z.string().nullish(),
  auto_ban: z.number().nullish(),
  notify_on_status_change: z.boolean().nullish(),
  auto_probe_enabled: z.boolean().nullish(),
  probe_period_minutes: z.number().default(5),
  probe_random_delay_enabled: z.boolean().default(true),
  probe_stream_enabled: z.boolean().default(false),
  iq_probe_enabled: z.boolean().default(true),
  iq_auto_disable_degraded: z.boolean().default(false),
  iq_probe_period_minutes: z.number().default(180),
  iq_probe_sample_count: z.number().default(3),
  iq_probe_degraded: z.boolean().optional(),
  iq_test_confidence: z.number().min(0).max(1).default(1),
  iq_probe_prediction: z.string().nullish(),
  iq_probe_confidence: z.number().min(0).max(1).nullish(),
  iq_probe_model_confidences: z.record(z.string(), z.number()).default({}),
  iq_probe_at: z.number().default(0),
  upstream_max_retries: z.number().nullish(),
  max_concurrency: z.number().nullish(),
  current_concurrency: z.number().default(0),
  price_multiplier: z.number().default(1),
  price_per_request_cny: z.number().nullish(),
  price_multiplier_auto_sync: z.boolean().default(false),
  price_multiplier_checked_at: z.number().default(0),
  price_multiplier_sync_error: z.string().default(''),
  price_multiplier_mode: z
    .enum(['usd', 'cny', 'count'])
    .or(z.literal(''))
    .default('usd'),
  usage_coverage: z
    .object({
      daily_from: z.number(),
      until: z.number(),
      daily_partial: z.boolean(),
      cost_backfilled: z.boolean().optional(),
    })
    .optional(),
  daily_tokens: z.number().nullable().default(null),
  daily_cache_input_tokens: z.number().nullable().default(null),
  daily_cache_read_tokens: z.number().nullable().default(null),
  daily_cost_quota: z.number().nullable().default(null),
  priority_score: z.number().nullish(),
  force_priority: z.boolean().nullish(),
  force_priority_scope: z
    .enum(['group', 'cross_group'])
    .or(z.literal(''))
    .default('group'),
  last_24h_probe_success_rate: z.number().default(0),
  last_24h_probe_sample_count: z.number().default(0),
  last_24h_average_ttft_ms: z.number().default(0),
  last_24h_ttft_sample_count: z.number().default(0),
  other_info: z.string().default(''),
  tag: z.string().nullish(),
  tag_inherited: z.boolean().optional(),
  remark_inherited: z.boolean().optional(),
  setting: z.string().nullish(),
  param_override: z.string().nullish(),
  header_override: z.string().nullish(),
  remark: z.string().default(''),
  max_input_tokens: z.number().default(0),
  channel_info: channelInfoSchema.default({
    is_multi_key: false,
    multi_key_size: 0,
    multi_key_polling_index: 0,
    multi_key_mode: 'random',
  }),
  settings: z.string().default('{}'), // other_settings JSON
})

export type Channel = z.infer<typeof channelSchema> & {
  runtimeMetricsState?: 'loading' | 'error'
}

export type ChannelPageMetrics = Pick<
  Channel,
  | 'last_test_time'
  | 'last_test_is_auto'
  | 'last_test_ttft_ms'
  | 'last_test_ttft_at_ms'
  | 'last_24h_probe_success_rate'
  | 'last_24h_probe_sample_count'
  | 'last_24h_average_ttft_ms'
  | 'last_24h_ttft_sample_count'
  | 'usage_coverage'
  | 'daily_tokens'
  | 'daily_cache_input_tokens'
  | 'daily_cache_read_tokens'
  | 'daily_cost_quota'
  | 'priority_score'
>

// ============================================================================
// Channel Settings Types
// ============================================================================

export interface ChannelSettings {
  force_format?: boolean
  thinking_to_content?: boolean
  proxy?: string
  pass_through_body_enabled?: boolean
  system_prompt?: string
  system_prompt_override?: boolean
}

export interface ChannelOtherSettings {
  azure_responses_version?: string
  vertex_key_type?: 'json' | 'api_key'
  openrouter_enterprise?: boolean
  aws_key_type?: 'ak_sk' | 'api_key'
  allow_service_tier?: boolean
  disable_store?: boolean
  allow_safety_identifier?: boolean
  allow_include_obfuscation?: boolean
  allow_inference_geo?: boolean
  allow_speed?: boolean
  claude_beta_query?: boolean
  disable_task_polling_sleep?: boolean
  upstream_model_update_check_enabled?: boolean
  upstream_model_update_auto_sync_enabled?: boolean
  upstream_model_update_ignored_models?: string[]
  upstream_model_update_last_check_time?: number
  upstream_model_update_last_detected_models?: string[]
  advanced_custom?: AdvancedCustomConfig
}

export interface AdvancedCustomConfig {
  advanced_routes?: AdvancedCustomRoute[]
}

export interface AdvancedCustomRoute {
  incoming_path?: string
  upstream_path?: string
  converter?: AdvancedCustomConverter
  models?: string[]
  auth?: AdvancedCustomRouteAuth
}

export interface AdvancedCustomRouteAuth {
  type?: AdvancedCustomAuthType
  name?: string
  value?: string
}

export type AdvancedCustomConverter =
  | 'none'
  | 'anthropic_messages_to_openai_chat_completions'
  | 'openai_chat_completions_to_anthropic_messages'
  | 'openai_chat_completions_to_openai_responses'
  | 'openai_responses_to_openai_chat_completions'
  | 'openai_responses_to_claude_messages'
  | 'openai_responses_to_gemini_generate_content'
  | 'gemini_generate_content_to_openai_chat_completions'
  | 'openai_chat_completions_to_gemini_generate_content'

export type AdvancedCustomAuthType = 'none' | 'header' | 'query'

// ============================================================================
// API Response Types
// ============================================================================

export interface GetChannelsResponse {
  success: boolean
  message?: string
  data?: {
    items: Channel[]
    total: number
    page: number
    page_size: number
    type_counts?: Record<string, number>
  }
}

export interface SearchChannelsResponse {
  success: boolean
  message?: string
  data?: {
    items: Channel[]
    total: number
    type_counts?: Record<string, number>
  }
}

export interface GetChannelResponse {
  success: boolean
  message?: string
  data?: Channel
}

export type ChannelIQTestEngine = 'pelican' | 'fingerprint'

export interface ChannelIQTestRun {
  id: number
  channel_id: number
  model: string
  engine: ChannelIQTestEngine
  source: 'manual' | 'automatic' | 'snapshot' | 'group_status' | 'group_default'
  completed_at: number
  duration_ms?: number
  status: 'success' | 'error' | 'inconclusive'
  error_message?: string
  analysis?: ChannelIQTestAnalysis
  html?: string
}

export interface ChannelIQTestHistory {
  page: number
  page_size: number
  total: number
  items: ChannelIQTestRun[]
}

export interface ChannelTestResponse {
  success: boolean
  message?: string
  error_code?: string
  time?: number
  data?: {
    response_time?: number
    ttft_ms?: number
    error?: string
    response?: string
    response_bytes?: number
    finish_reason?: string
    engine?: ChannelIQTestEngine
    analysis?: ChannelIQTestAnalysis
  }
}

export interface ChannelIQTestAnalysis {
  decision: string
  prediction?: string
  prediction_name?: string
  family_prediction?: string
  family_prediction_name?: string
  probability?: number | null
  probability_status?: string
  used_outputs?: number
  evidence?: {
    label?: string
  }
}

export interface ChannelBalanceResponse {
  success: boolean
  message?: string
  balance?: number
  currency?: string
}

export interface ChannelReconciliationBucket {
  name: string
  requests: number
  prompt_tokens: number
  completion_tokens: number
  cache_read_tokens: number
  cache_write_tokens: number
  user_charge_quota: number
  estimated_cost_quota: number | null
  actual_cost_quota: number
}

export interface ChannelCostEntry {
  id: number
  channel_id: number
  start_at: number
  end_at: number
  amount_quota: number
  currency: string
  source: string
  note: string
  created_by: number
  created_at: number
  updated_at: number
}

export interface ChannelReconciliationResponse {
  success: boolean
  message?: string
  data?: {
    channel: { id: number; name: string }
    range: { start_timestamp: number; end_timestamp: number }
    summary: {
      requests: number
      prompt_tokens: number
      completion_tokens: number
      cache_read_tokens: number
      cache_write_tokens: number
      user_charge_quota: number
      estimated_cost_quota: number | null
      actual_cost_quota: number
      cost_backfilled?: boolean
      gross_margin_quota: number
      estimate_variance_quota: number | null
      average_latency_ms: number | null
      active_days: number
      cost_source: string
    }
    daily: ChannelReconciliationBucket[]
    models: ChannelReconciliationBucket[]
    inbound_endpoints: ChannelReconciliationBucket[]
    upstream_endpoints: ChannelReconciliationBucket[]
    cost_entries: ChannelCostEntry[]
  }
}

export interface FetchModelsResponse {
  success: boolean
  message?: string
  data?: string[]
}

export interface CopyChannelResponse {
  success: boolean
  message?: string
  data?: {
    id: number
  }
}

// ============================================================================
// Multi-Key Management Types
// ============================================================================

export interface KeyStatus {
  index: number
  status: number // 1: enabled, 2: manual disabled, 3: auto disabled
  disabled_time?: number
  reason?: string
  key_preview?: string
}

export type MultiKeyConfirmAction = {
  type:
    | 'enable'
    | 'disable'
    | 'delete'
    | 'enable-all'
    | 'disable-all'
    | 'delete-disabled'
  keyIndex?: number
}

export interface MultiKeyStatusResponse {
  success: boolean
  message?: string
  data?: {
    keys: KeyStatus[]
    total: number
    page: number
    page_size: number
    total_pages: number
    enabled_count: number
    manual_disabled_count: number
    auto_disabled_count: number
  }
}

// ============================================================================
// API Request Parameters
// ============================================================================

export type ChannelSortBy =
  | 'id'
  | 'name'
  | 'balance'
  | 'response_time'
  | 'test_time'
  | 'priority'

export type ChannelSortOrder = 'asc' | 'desc'

export interface GetChannelsParams {
  p?: number
  page_size?: number
  status?: string // 'enabled', 'disabled', or empty for all
  type?: number
  group?: string
  id_sort?: boolean
  tag_mode?: boolean
  sort_by?: ChannelSortBy
  sort_order?: ChannelSortOrder
}

export interface SearchChannelsParams {
  keyword?: string
  group?: string
  model?: string
  status?: string
  type?: number
  id_sort?: boolean
  tag_mode?: boolean
  sort_by?: ChannelSortBy
  sort_order?: ChannelSortOrder
  p?: number
  page_size?: number
}

export interface ChannelTestParams {
  test_model?: string
}

export interface CopyChannelParams {
  suffix?: string
  reset_balance?: boolean
}

export interface MultiKeyManageParams {
  channel_id: number
  action:
    | 'get_key_status'
    | 'disable_key'
    | 'enable_key'
    | 'enable_all_keys'
    | 'disable_all_keys'
    | 'delete_key'
    | 'delete_disabled_keys'
  key_index?: number
  page?: number
  page_size?: number
  status?: number // 1=enabled, 2=manual_disabled, 3=auto_disabled
}

export interface BatchDeleteParams {
  ids: number[]
}

export interface BatchSetTagParams {
  ids: number[]
  tag: string | null
}

export interface TagOperationParams {
  tag: string
  new_tag?: string
  model_mapping?: string
  models?: string
  groups?: string
}

// ============================================================================
// Form Data Types
// ============================================================================

export interface ChannelFormData {
  name: string
  type: number
  base_url: string
  key: string
  openai_organization?: string
  models: string
  group: string
  model_mapping?: string
  test_model?: string
  auto_ban?: number
  auto_probe_enabled?: boolean
  probe_period_minutes?: number
  probe_random_delay_enabled?: boolean
  probe_stream_enabled?: boolean
  iq_probe_enabled?: boolean
  iq_auto_disable_degraded?: boolean
  iq_probe_period_minutes?: number
  iq_probe_sample_count?: number
  iq_probe_degraded?: boolean
  iq_test_confidence?: number
  iq_probe_prediction?: string | null
  iq_probe_confidence?: number | null
  iq_probe_model_confidences?: Record<string, number>
  iq_probe_at?: number
  upstream_max_retries?: number | null
  max_concurrency?: number | null
  price_multiplier?: number
  price_multiplier_auto_sync?: boolean
  price_multiplier_mode?: 'usd' | 'cny' | 'count'
  price_per_request_cny?: number | null
  force_priority?: boolean
  force_priority_scope?: 'group' | 'cross_group'
  status: number
  status_code_mapping?: string
  tag?: string
  remark?: string
  setting?: string
  param_override?: string
  header_override?: string
  settings?: string
  other?: string
  // Multi-key specific
  multi_key_mode?: 'single' | 'batch' | 'multi_to_single'
  multi_key_type?: 'random' | 'polling'
  batch_add_set_key_prefix_2_name?: boolean
}

// ============================================================================
// Add Channel Request (special structure)
// ============================================================================

export interface AddChannelRequest {
  mode: 'single' | 'batch' | 'multi_to_single'
  multi_key_mode?: 'random' | 'polling'
  batch_add_set_key_prefix_2_name?: boolean
  channel: Partial<Channel>
}
