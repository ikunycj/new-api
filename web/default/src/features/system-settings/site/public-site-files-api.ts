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
import { isAxiosError } from 'axios'
import i18next from 'i18next'

import { api } from '@/lib/api'

export type PublicSiteFileFields = {
  name: string
  path: string
  content: string
  show_in_docs: boolean
  category: string
  priority: number
}

export type PublicSiteFile = PublicSiteFileFields & {
  id: number
  hidden: boolean
}

export type PublicSiteFilesPage = {
  page: number
  page_size: number
  total: number
  items: PublicSiteFile[]
}

export type PublicSiteFileImage = {
  id: number
  name: string
  url: string
}

type PublicSiteFilesResponse<T = unknown> = {
  success: boolean
  message?: string
  data: T
}

const endpoint = '/api/option/public-site-files'
const requestConfig = { skipBusinessError: true, skipErrorHandler: true }
const devOrigin = import.meta.env.PUBLIC_SITE_FILES_DEV_ORIGIN
export const maxPublicSiteFilePriority = 2_147_483_647

export function publicSiteFileHref(path: string): string {
  return devOrigin ? new URL(path, devOrigin).href : path
}

const unwrap = <T>(response: PublicSiteFilesResponse<T>): T => {
  if (!response.success) {
    throw new Error(response.message || i18next.t('Operation failed'))
  }
  return response.data
}

export function publicSiteFileErrorMessage(error: Error): string {
  if (isAxiosError<PublicSiteFilesResponse>(error)) {
    return (
      error.response?.data?.message ||
      i18next.t('Request failed. Please try again.')
    )
  }
  return error.message
}

export async function listPublicSiteFiles(params: {
  page: number
  pageSize: number
  keyword: string
  locale: string
}): Promise<PublicSiteFilesPage> {
  const response = await api.get<PublicSiteFilesResponse<PublicSiteFilesPage>>(
    endpoint,
    {
      ...requestConfig,
      params: {
        locale: params.locale,
        p: params.page,
        page_size: params.pageSize,
        keyword: params.keyword,
      },
    }
  )
  return unwrap(response.data)
}

export async function checkPublicSiteFilePath(
  path: string,
  id?: number
): Promise<string> {
  const response = await api.get<PublicSiteFilesResponse<{ message: string }>>(
    `${endpoint}/check-path`,
    { ...requestConfig, params: { path, id } }
  )
  return unwrap(response.data).message
}

export async function savePublicSiteFile(input: {
  file: PublicSiteFileFields
  id?: number
}): Promise<number> {
  if (input.id === undefined) {
    const response = await api.post<PublicSiteFilesResponse<PublicSiteFile>>(
      endpoint,
      { ...input.file, hidden: false },
      requestConfig
    )
    return unwrap(response.data).id
  }

  const response = await api.put<PublicSiteFilesResponse>(
    `${endpoint}/${input.id}`,
    input.file,
    requestConfig
  )
  unwrap(response.data)
  return input.id
}

export async function setPublicSiteFileHidden(input: {
  id: number
  hidden: boolean
}): Promise<void> {
  const response = await api.patch<PublicSiteFilesResponse>(
    `${endpoint}/${input.id}`,
    { hidden: input.hidden },
    requestConfig
  )
  unwrap(response.data)
}

export async function setPublicSiteFileDocsVisibility(input: {
  id: number
  showInDocs: boolean
}): Promise<void> {
  const response = await api.patch<PublicSiteFilesResponse>(
    `${endpoint}/${input.id}/docs-visibility`,
    { show_in_docs: input.showInDocs },
    requestConfig
  )
  unwrap(response.data)
}

export async function setPublicSiteFilePriority(input: {
  id: number
  priority: number
}): Promise<void> {
  const response = await api.patch<PublicSiteFilesResponse>(
    `${endpoint}/${input.id}/priority`,
    { priority: input.priority },
    requestConfig
  )
  unwrap(response.data)
}

export async function deletePublicSiteFile(id: number): Promise<void> {
  const response = await api.delete<PublicSiteFilesResponse>(
    `${endpoint}/${id}`,
    requestConfig
  )
  unwrap(response.data)
}

export async function listPublicSiteFileImages(
  fileId: number
): Promise<PublicSiteFileImage[]> {
  const response = await api.get<
    PublicSiteFilesResponse<PublicSiteFileImage[]>
  >(`${endpoint}/${fileId}/images`, requestConfig)
  return unwrap(response.data)
}

export async function uploadPublicSiteFileImage(
  fileId: number,
  image: File
): Promise<PublicSiteFileImage> {
  const formData = new FormData()
  formData.append('file', image)
  const response = await api.post<PublicSiteFilesResponse<PublicSiteFileImage>>(
    `${endpoint}/${fileId}/images`,
    formData,
    requestConfig
  )
  return unwrap(response.data)
}

export async function deletePublicSiteFileImage(
  fileId: number,
  imageId: number
): Promise<void> {
  const response = await api.delete<PublicSiteFilesResponse>(
    `${endpoint}/${fileId}/images/${imageId}`,
    requestConfig
  )
  unwrap(response.data)
}
