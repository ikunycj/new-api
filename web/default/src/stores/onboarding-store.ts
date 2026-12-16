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

import { useAuthStore } from './auth-store'

// Keep each page's place when the user visits Model Square or goes back.
// Only the server acknowledgement survives a reload.
type TourProgress = {
  overview: 'usage' | 'health' | 'pricing' | 'navigate'
  keys: 'create' | 'import'
}

type OnboardingState = {
  progress: TourProgress | null
  start: () => void
  advance: (change: Partial<TourProgress>) => void
  finish: () => void
}

export const useOnboardingStore = create<OnboardingState>((set) => ({
  progress: null,
  start: () =>
    set({
      progress: {
        overview: 'health',
        keys: 'create',
      },
    }),
  advance: (change) =>
    set((state) =>
      state.progress ? { progress: { ...state.progress, ...change } } : state
    ),
  finish: () => set({ progress: null }),
}))

useAuthStore.subscribe((state, previous) => {
  if (state.auth.user?.id !== previous.auth.user?.id) {
    useOnboardingStore.getState().finish()
  }
})
