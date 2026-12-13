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
import { create } from 'zustand'
import { persist } from 'zustand/middleware'

import type { AnnouncementIndexEntry } from '@/features/dashboard/types'

export function getAnnouncementKey(item: AnnouncementIndexEntry): string {
  if (item.id !== undefined && item.id !== null) {
    return `id:${item.id}`
  }

  // Older announcements have no ID. Keep their existing acknowledgment keys.
  const content = JSON.stringify([
    item.publishDate,
    item.content,
    item.extra,
    item.type,
  ])
  let hash = 0
  for (let i = 0; i < content.length; i++) {
    hash = ((hash << 5) - hash + content.charCodeAt(i)) | 0
  }
  return `hash:${hash.toString(36)}`
}

interface NotificationState {
  acknowledged: Record<string, string[]>
  acknowledge: (reader: string, keys: string[]) => void
}

export function mergeAnnouncementAcknowledgments(
  persistedState: unknown
): Pick<NotificationState, 'acknowledged'> {
  const state =
    typeof persistedState === 'object' && persistedState !== null
      ? (persistedState as Record<string, unknown>)
      : {}
  const acknowledged: Record<string, string[]> = {}

  for (const records of [state.acknowledged, state.dismissedPopups]) {
    if (
      typeof records !== 'object' ||
      records === null ||
      Array.isArray(records)
    ) {
      continue
    }
    for (const [reader, keys] of Object.entries(records)) {
      if (!Array.isArray(keys)) continue
      acknowledged[reader] = [
        ...new Set([
          ...(acknowledged[reader] ?? []),
          ...keys.filter((key): key is string => typeof key === 'string'),
        ]),
      ]
    }
  }

  return { acknowledged }
}

export const useNotificationStore = create<NotificationState>()(
  persist(
    (set) => ({
      acknowledged: {},
      acknowledge: (reader, keys) => {
        set((state) => ({
          acknowledged: {
            ...state.acknowledged,
            [reader]: [
              ...new Set([...(state.acknowledged[reader] ?? []), ...keys]),
            ],
          },
        }))
      },
    }),
    {
      name: 'announcement-acknowledgments',
      version: 1,
      partialize: (state) => ({ acknowledged: state.acknowledged }),
      migrate: mergeAnnouncementAcknowledgments,
    }
  )
)
