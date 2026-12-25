/*
Copyright (C) 2023-2026 QuantumNous

This program is free software: you can redistribute it and/or modify
it under the terms of the GNU Affero General Public License as published by
the Free Software Foundation, either version 3 of the License, or
(at your option) any later version.

This program is distributed in the hope that it will be useful,
but WITHOUT ANY WARRANTY; without even the implied warranty of
MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the
GNU Affero General Public License for more details.

You should have received a copy of the GNU Affero General Public License
along with this program. If not, see <https://www.gnu.org/licenses/>.

For commercial licensing, please contact support@quantumnous.com
*/

export interface AdminConsoleKeyStats {
  total: number
  active: number
  enabled: number
}

export interface AdminConsoleChannelStats {
  total: number
  enabled: number
  auto_disabled: number
  disabled: number
}

export interface AdminConsoleTokenStats {
  total: number
  cache_hit_rate: number | null
}

export interface AdminConsoleRequestStats {
  success: number
  failed: number
}

export interface AdminConsoleUserStats {
  new: number
  total: number
  active: number
}

export interface AdminConsoleRevenueStats {
  amount: number
  order_count: number
}

export interface AdminConsolePerformanceStats {
  load_seconds: number
  average_response_seconds: number | null
  response_p50_seconds: number
  response_p90_seconds: number
  response_p99_seconds: number
  rpm_p50: number
  rpm_p90: number
  rpm_p99: number
  tpm_p50: number
  tpm_p90: number
  tpm_p99: number
  concurrency_p50: number
  concurrency_p90: number
  concurrency_p99: number
}

export interface AdminConsoleRealtimeStats {
  current_concurrency: number
  response_seconds: number
  rpm: number
  tpm: number
}

export interface AdminConsoleSystemLoad {
  cpu_usage_percent: number
  memory_usage_percent: number
  storage_usage_percent: number
}

export interface AdminConsoleCoverage {
  status: 'ready' | 'partial' | 'pending' | 'missing' | 'unavailable'
  performance_available: boolean
  start: number
  end: number
  revision: number
  incidents?: {
    channel_id: number
    start_at: number
    end_at: number
    reason: string
  }[]
  logs_complete_before: number
  wallet_complete_before: number
  wallet_start: number
  wallet_end: number
  accounts_at: number
  published_at: number
  reason: string
}

export interface AdminConsoleStats {
  coverage: AdminConsoleCoverage
  api_keys: AdminConsoleKeyStats
  channels: AdminConsoleChannelStats
  requests: AdminConsoleRequestStats
  users: AdminConsoleUserStats
  tokens: AdminConsoleTokenStats
  net_quota: number
  cost_backfilled?: boolean
  estimated_net_profit_quota: number | null
  profit_unavailable_reason?: string
  revenue: AdminConsoleRevenueStats
  performance: AdminConsolePerformanceStats
}

export interface AdminConsoleDataState {
  stats?: AdminConsoleStats
  statsUnavailable?: string
  realtimeStats?: AdminConsoleRealtimeStats
  systemLoad?: AdminConsoleSystemLoad
  statsLoading: boolean
  realtimeStatsLoading: boolean
  systemLoadLoading: boolean
  realtimeStatsError: boolean
  systemLoadError: boolean
}

export interface AdminConsoleResponse {
  success: boolean
  message?: string
  data?: AdminConsoleStats
}

export interface AdminConsoleSystemLoadResponse {
  success: boolean
  message?: string
  data?: AdminConsoleSystemLoad
}

export interface AdminConsoleRealtimeResponse {
  success: boolean
  message?: string
  data?: AdminConsoleRealtimeStats
}

export type AdminConsoleCacheTrendDimension = 'group' | 'channel'

export interface AdminConsoleCacheTrendPoint {
  timestamp: number
  name: string
  channel_id?: number
  cache_input_tokens: number
  cache_read_tokens: number
  cache_write_tokens: number
  cache_hit_requests: number
  cache_eligible_requests: number
  cache_hit_rate: number
}

export interface AdminConsoleCacheTrendResponse {
  code?: string
  success: boolean
  message?: string
  data?: AdminConsoleCacheTrendPoint[]
}
