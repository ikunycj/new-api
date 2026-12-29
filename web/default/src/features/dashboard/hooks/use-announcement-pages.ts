import { useInfiniteQuery } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'

import { toContentLocale } from '@/i18n/languages'
import { api } from '@/lib/api'

import type { AnnouncementItem } from '../types'

interface AnnouncementPage {
  items: AnnouncementItem[]
  page: number
  page_size: number
  total: number
}

export function useAnnouncementPages(enabled: boolean, pageSize = 10) {
  const { i18n } = useTranslation()
  const locale = toContentLocale(i18n.resolvedLanguage || i18n.language)
  return useInfiniteQuery({
    queryKey: ['announcements', 'pages', pageSize, locale],
    enabled,
    initialPageParam: 1,
    queryFn: async ({ pageParam, signal }) => {
      const { data } = await api.get<{
        success: boolean
        data: AnnouncementPage
        message?: string
      }>('/api/announcements', {
        params: { p: pageParam, page_size: pageSize, locale },
        signal,
        skipBusinessError: true,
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
