import { useInfiniteQuery } from '@tanstack/react-query'

import { api } from '@/lib/api'

import type { AnnouncementItem } from '../types'

interface AnnouncementPage {
  items: AnnouncementItem[]
  page: number
  page_size: number
  total: number
}

export function useAnnouncementPages(enabled: boolean, pageSize = 10) {
  return useInfiniteQuery({
    queryKey: ['announcement-pages', pageSize],
    enabled,
    initialPageParam: 1,
    queryFn: async ({ pageParam, signal }) => {
      const { data } = await api.get<{
        success: boolean
        data: AnnouncementPage
        message?: string
      }>('/api/announcements', {
        params: { p: pageParam, page_size: pageSize },
        signal,
        skipErrorHandler: true,
      })
      if (!data.success) throw new Error(data.message)
      return data.data
    },
    getNextPageParam: (lastPage) =>
      lastPage.page * lastPage.page_size < lastPage.total
        ? lastPage.page + 1
        : undefined,
    staleTime: 60_000,
    refetchInterval: enabled ? 60_000 : false,
  })
}
