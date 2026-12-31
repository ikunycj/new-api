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
import type { SystemInstanceLimits } from './lib/instance-limits'

export type SystemInstanceStatus = 'online' | 'stale'

type DependencyCheck = {
  ok: boolean
  latency_ms: number
  consecutive_failures: number
}

export type InstanceHealth = {
  status: 'healthy' | 'warning' | 'degraded' | 'recovering'
  sampled_at: number
  postgresql: DependencyCheck
  redis?: DependencyCheck
  issues: {
    metric:
      | 'cpu'
      | 'memory'
      | 'upload'
      | 'download'
      | 'postgresql'
      | 'redis'
      | 'service'
      | 'sampling'
    status: 'warning' | 'degraded' | 'recovering'
    since: number
    recovery_seconds: number
    healthy_seconds: number
  }[]
}

export type SystemInstanceInfo = {
  schema_version?: number
  health?: InstanceHealth
  node?: {
    name?: string
    source?: string
    manually_configured?: boolean
    should_configure_manually?: boolean
    [key: string]: unknown
  }
  role?: {
    is_master?: boolean
    [key: string]: unknown
  }
  runtime?: {
    version?: string
    goos?: string
    goarch?: string
    started_at?: number
    [key: string]: unknown
  }
  host?: {
    hostname?: string
    [key: string]: unknown
  }
  resources?: {
    network?: {
      upload_mbps: number
      download_mbps: number
    }
    cpu?: {
      usage_percent?: number
      total_cores?: number
      [key: string]: unknown
    }
    memory?: {
      usage_percent?: number
      used_bytes?: number
      available_bytes?: number
      total_bytes?: number
      [key: string]: unknown
    }
    storage?: {
      total_bytes?: number
      used_bytes?: number
      free_bytes?: number
      used_percent?: number
      [key: string]: unknown
    }
    [key: string]: unknown
  }
  [key: string]: unknown
}

export type SystemInstance = {
  node_name: string
  limits: SystemInstanceLimits
  status: SystemInstanceStatus
  stale_after_seconds: number
  started_at: number
  last_seen_at: number
  info?: SystemInstanceInfo
}

export type SystemInstanceListResponse = {
  success: boolean
  message: string
  data?: SystemInstance[]
}

export type SystemInstanceDeleteResponse = {
  success: boolean
  message: string
  data?: {
    deleted_count: number
  }
}
