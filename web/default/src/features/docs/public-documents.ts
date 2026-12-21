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
import { queryOptions } from '@tanstack/react-query'
import { isAxiosError } from 'axios'
import { useTranslation } from 'react-i18next'

import { toIntlLocale } from '@/i18n/languages'
import { api } from '@/lib/api'

export type PublicDocument = {
  id: number
  name: string
  path: string
  category: string
  priority: number
}

type PublicDocumentPage = PublicDocument & {
  html: string
  standalone?: boolean
}

type PublicDocumentsResponse<Data> = {
  data: Data
  success: boolean
}

const publicRequestOptions = {
  skipBusinessError: true,
  skipErrorHandler: true,
}

export function useDocumentDirectoryLocale(): string {
  const { i18n } = useTranslation()
  return toIntlLocale(i18n.resolvedLanguage) ?? 'en'
}

export function publicDocumentsQuery(locale: string) {
  return queryOptions({
    queryKey: ['site-documents', 'list', locale],
    queryFn: async (): Promise<PublicDocument[]> => {
      const response = await api.get<PublicDocumentsResponse<PublicDocument[]>>(
        '/api/site-documents',
        { ...publicRequestOptions, params: { locale } }
      )
      if (!response.data.success) {
        throw new Error('Could not load the document list')
      }
      return response.data.data
    },
    retry: false,
    staleTime: 0,
  })
}

export function publicDocumentQuery(path: string) {
  return queryOptions({
    queryKey: ['site-documents', 'page', path],
    queryFn: async (): Promise<PublicDocumentPage | null> => {
      try {
        const response = await api.get<
          PublicDocumentsResponse<PublicDocumentPage>
        >('/api/site-documents/page', {
          ...publicRequestOptions,
          params: { path },
        })
        if (!response.data.success) {
          throw new Error('Could not load the document')
        }
        return response.data.data
      } catch (error) {
        if (isAxiosError(error) && error.response?.status === 404) return null
        throw error
      }
    },
    retry: false,
    staleTime: 0,
  })
}
