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

import type { LEADERBOARD_SORTS } from '@/features/pricing/constants'
import { api } from '@/lib/api'

export type ModelLeaderboardKind =
  (typeof LEADERBOARD_SORTS)[keyof typeof LEADERBOARD_SORTS]

interface ModelLeaderboardEntry {
  model_name: string
  rank: number
  score: number
  release_date?: string
  model_ids?: string[]
}

export interface ModelLeaderboards {
  recommended_models: string[]
  updated_at?: string
  boards: Record<ModelLeaderboardKind, ModelLeaderboardEntry[]>
}

export const MODEL_LEADERBOARDS_QUERY_KEY = ['model-leaderboards'] as const

export function useModelLeaderboards(enabled = true) {
  return useQuery({
    queryKey: MODEL_LEADERBOARDS_QUERY_KEY,
    enabled,
    queryFn: async () => {
      const response = await api.get<{
        success: boolean
        data: ModelLeaderboards
      }>('/api/model_leaderboards', { skipErrorHandler: true })
      return response.data.data
    },
    staleTime: 60 * 1000,
  })
}
