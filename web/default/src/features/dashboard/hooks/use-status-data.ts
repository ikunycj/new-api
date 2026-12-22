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
import { useAnnouncementClock } from '@/hooks/use-announcement-clock'
import { useStatus } from '@/hooks/use-status'

import type {
  AnnouncementIndexEntry,
  AnnouncementItem,
  ApiInfoItem,
} from '../types'

/**
 * Get API info list
 */
export function useApiInfo() {
  const { status, loading } = useStatus()
  const items = (
    status?.api_info_enabled === false ? [] : (status?.api_info ?? [])
  ) as ApiInfoItem[]
  return { items, loading }
}

/**
 * Get announcements list
 */
export function useHeaderAnnouncements() {
  const { status, loading, fetched } = useStatus({
    refreshAfterHydration: true,
    refetchInterval: 60_000,
  })
  const announcements = (status?.announcements ?? []) as AnnouncementItem[]
  const index = (status?.announcement_index ??
    announcements) as AnnouncementIndexEntry[]
  const now = useAnnouncementClock(index)
  const active = (item: { expiresAt?: string }) =>
    !item.expiresAt || Date.parse(item.expiresAt) > now
  return {
    items: status?.announcements_enabled ? announcements.filter(active) : [],
    index: status?.announcements_enabled ? index.filter(active) : [],
    loading,
    fetched,
  }
}

/**
 * Get dashboard content panel visibility
 */
export function useDashboardContentVisibility() {
  const { status } = useStatus()
  const hasStatus = Boolean(status)

  return {
    apiInfo: hasStatus && status?.api_info_enabled !== false,
    announcements: hasStatus && status?.announcements_enabled !== false,
    uptimeKuma: hasStatus && status?.uptime_kuma_enabled !== false,
  }
}
