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
import { useEffect, useRef, useState } from 'react'

import { useAnnouncements } from '@/features/dashboard/hooks/use-status-data'
import type { AnnouncementItem } from '@/features/dashboard/types'
import { useAuthStore } from '@/stores/auth-store'
import { useNotificationStore } from '@/stores/notification-store'

function hashString(input: string): string {
  let hash = 0
  if (!input) return '0'

  for (let i = 0; i < input.length; i += 1) {
    const chr = input.charCodeAt(i)
    hash = (hash << 5) - hash + chr
    hash |= 0
  }

  return hash.toString(36)
}

/**
 * Generate a unique key for an announcement
 * Prefer backend id, fall back to a content hash so edits register
 */
export function getAnnouncementKey(item: AnnouncementItem): string {
  if (item.id !== undefined && item.id !== null) {
    return `id:${item.id}`
  }

  return `hash:${hashString(
    JSON.stringify([item.publishDate, item.content, item.extra, item.type])
  )}`
}

export function useNotifications() {
  const [open, setOpenState] = useState(false)
  const [activeTab, setActiveTab] = useState<'latest' | 'announcements'>(
    'latest'
  )
  const { items: announcements, loading, fetched } = useAnnouncements()
  const reader = useAuthStore((state) => String(state.auth.user?.id ?? 'guest'))
  const readKeys = useNotificationStore((state) => state.acknowledged[reader])
  const dismissed = useNotificationStore(
    (state) => state.dismissedPopups[reader]
  )
  const acknowledge = useNotificationStore((state) => state.acknowledge)
  const presented = useRef(new Set<string>())
  const unread = announcements.filter(
    (item) => !readKeys?.includes(getAnnouncementKey(item))
  )
  const pending = unread.filter(
    (item) => !item.silent && !dismissed?.includes(getAnnouncementKey(item))
  )
  const featured = announcements.filter(
    (item, index) => index === 0 || item.pinned
  )

  useEffect(() => {
    if (!fetched) return
    const unseen = pending.filter(
      (item) => !presented.current.has(`${reader}:${getAnnouncementKey(item)}`)
    )
    if (!unseen.length) return
    for (const item of unseen) {
      presented.current.add(`${reader}:${getAnnouncementKey(item)}`)
    }
    if (!open) {
      setActiveTab('latest')
      setOpenState(true)
    }
  }, [fetched, reader, pending, open])

  const setOpen = (nextOpen: boolean) => {
    if (nextOpen) setActiveTab('latest')
    setOpenState(nextOpen)
  }

  const acknowledgeAndClose = () => {
    const visible = activeTab === 'latest' ? featured : announcements
    acknowledge(
      reader,
      visible.map(getAnnouncementKey),
      pending.map(getAnnouncementKey)
    )
    setOpenState(false)
  }

  return {
    open,
    setOpen,
    announcements,
    featured,
    announcementsLoading: loading,
    unreadCount: unread.length,
    activeTab,
    setActiveTab,
    acknowledgeAndClose,
  }
}
