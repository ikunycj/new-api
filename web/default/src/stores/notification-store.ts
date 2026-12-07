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

interface NotificationState {
  acknowledged: Record<string, string[]>
  dismissedPopups: Record<string, string[]>
  acknowledge: (reader: string, keys: string[], popupKeys: string[]) => void
}

export const useNotificationStore = create<NotificationState>()(
  persist(
    (set) => ({
      acknowledged: {},
      dismissedPopups: {},
      acknowledge: (reader, keys, popupKeys) => {
        set((state) => ({
          dismissedPopups: {
            ...state.dismissedPopups,
            [reader]: [
              ...new Set([
                ...(state.dismissedPopups[reader] ?? []),
                ...popupKeys,
              ]),
            ],
          },
          acknowledged: {
            ...state.acknowledged,
            [reader]: [
              ...new Set([...(state.acknowledged[reader] ?? []), ...keys]),
            ],
          },
        }))
      },
    }),
    { name: 'announcement-acknowledgments' }
  )
)
