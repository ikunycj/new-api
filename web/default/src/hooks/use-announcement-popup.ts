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
import { useEffect, useState } from 'react'

import { useHeaderAnnouncements } from '@/features/dashboard/hooks/use-status-data'
import { useAuthStore } from '@/stores/auth-store'
import {
  getAnnouncementKey,
  useNotificationStore,
} from '@/stores/notification-store'

export function useAnnouncementPopup() {
  const { items, fetched } = useHeaderAnnouncements()
  const reader = useAuthStore((state) => String(state.auth.user?.id ?? 'guest'))
  const acknowledged = useNotificationStore(
    (state) => state.acknowledged[reader]
  )
  const [active, setActive] = useState<{ reader: string; key: string } | null>(
    null
  )
  const announcement =
    active?.reader === reader
      ? items.find(
          (item) => item.pinned && getAnnouncementKey(item) === active.key
        )
      : undefined
  useEffect(() => {
    if (!fetched || announcement) return
    const next = items.find(
      (item) => item.pinned && !acknowledged?.includes(getAnnouncementKey(item))
    )
    // Ending a tour can leave the key editor or CC Switch dialog open.
    // Defer the popup until the existing modal has closed.
    if (next && document.querySelector('[role="dialog"]')) {
      const observer = new MutationObserver(() => {
        if (document.querySelector('[role="dialog"]')) return
        observer.disconnect()
        setActive({ reader, key: getAnnouncementKey(next) })
      })
      observer.observe(document.body, { childList: true, subtree: true })
      return () => observer.disconnect()
    }
    setActive(next ? { reader, key: getAnnouncementKey(next) } : null)
  }, [acknowledged, announcement, fetched, items, reader])

  return {
    announcement,
    open: Boolean(announcement),
    setOpen: (open: boolean) => {
      if (!open) setActive(null)
    },
  }
}
