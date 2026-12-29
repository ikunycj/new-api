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
import { useQuery } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'

import { useAnnouncementClock } from '@/hooks/use-announcement-clock'
import { useStatus } from '@/hooks/use-status'
import { toContentLocale } from '@/i18n/languages'
import { api } from '@/lib/api'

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

export function useHeaderAnnouncements() {
  const { i18n } = useTranslation()
  const locale = toContentLocale(i18n.resolvedLanguage || i18n.language)
  const { status, fetched } = useStatus({
    refreshAfterHydration: true,
    refetchInterval: 60_000,
  })
  const enabled = fetched && status?.announcements_enabled === true
  const { data, isSuccess } = useQuery({
    queryKey: ['announcements', 'header', locale],
    enabled,
    queryFn: async ({ signal }) => {
      const { data } = await api.get<{
        success: boolean
        message?: string
        data: {
          announcements: AnnouncementItem[]
          announcement_index: AnnouncementIndexEntry[]
        }
      }>('/api/announcements', {
        params: { view: 'header', locale },
        signal,
        skipBusinessError: true,
        skipErrorHandler: true,
      })
      if (!data.success) throw new Error(data.message)
      // A node without the header view returns a page of items instead.
      if (
        !Array.isArray(data.data?.announcements) ||
        !Array.isArray(data.data.announcement_index)
      ) {
        throw new Error('Invalid announcement header response')
      }
      return data.data
    },
    staleTime: 60_000,
    refetchInterval: 60_000,
  })
  const header = enabled ? data : undefined
  const now = useAnnouncementClock(header?.announcement_index ?? [])
  const active = (item: { expiresAt?: string }) =>
    !item.expiresAt || Date.parse(item.expiresAt) > now
  return {
    items: header?.announcements.filter(active) ?? [],
    index: header?.announcement_index.filter(active) ?? [],
    enabled,
    fetched: enabled && isSuccess,
  }
}

/**
 * Get dashboard content panel visibility
 */
export function useDashboardContentVisibility() {
  const { status, fetched } = useStatus()
  const hasStatus = Boolean(status)

  return {
    apiInfo: hasStatus && status?.api_info_enabled !== false,
    announcements: fetched && status?.announcements_enabled === true,
    uptimeKuma: hasStatus && status?.uptime_kuma_enabled !== false,
  }
}
