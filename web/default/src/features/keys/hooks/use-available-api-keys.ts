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
import { useMemo } from 'react'

import { useAuthStore } from '@/stores/auth-store'

import { getApiKeys } from '../api'
import { useApiKeys } from '../components/api-keys-provider'
import { API_KEY_STATUS } from '../constants'
import type { ApiKey } from '../types'

export function useAvailableApiKeys(open: boolean, currentKey: ApiKey | null) {
  const userId = useAuthStore((state) => state.auth.user?.id)
  const { visibleApiKeys, refreshTrigger } = useApiKeys()
  const apiKeysQuery = useQuery({
    queryKey: ['available-api-keys', userId, refreshTrigger],
    enabled: open,
    queryFn: async () => {
      const pageSize = 100
      const firstPage = await getApiKeys({ p: 1, size: pageSize })
      if (!firstPage.success || !firstPage.data) return firstPage

      const totalPages = Math.ceil(firstPage.data.total / pageSize)
      const items = [...firstPage.data.items]
      for (let page = 2; page <= totalPages; page += 3) {
        const pageBatch = await Promise.all(
          Array.from(
            { length: Math.min(3, totalPages - page + 1) },
            (_, index) => getApiKeys({ p: page + index, size: pageSize })
          )
        )
        for (const nextPage of pageBatch) {
          if (!nextPage.success || !nextPage.data) return nextPage
          items.push(...nextPage.data.items)
        }
      }

      return {
        ...firstPage,
        data: { ...firstPage.data, items },
      }
    },
    retry: false,
    refetchOnWindowFocus: false,
    staleTime: 30_000,
  })

  const availableApiKeys = useMemo(() => {
    const listedKeys = apiKeysQuery.data?.success
      ? apiKeysQuery.data.data?.items
      : undefined
    const keysById = new Map<number, ApiKey>()
    for (const key of listedKeys ?? visibleApiKeys) {
      keysById.set(key.id, key)
    }
    if (currentKey) {
      keysById.set(currentKey.id, currentKey)
    }

    return [...keysById.values()]
      .filter((apiKey) => apiKey.status === API_KEY_STATUS.ENABLED)
      .sort((left, right) => left.name.localeCompare(right.name))
  }, [apiKeysQuery.data, currentKey, visibleApiKeys])

  return { availableApiKeys, apiKeysQuery }
}
