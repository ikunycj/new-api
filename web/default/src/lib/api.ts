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
import axios, { type AxiosRequestConfig } from 'axios'
import i18next, { t } from 'i18next'

import { toContentLocale } from '@/i18n/languages'
import type { PricingGroupTag } from '@/lib/group-tags'
import { useAuthStore } from '@/stores/auth-store'

import { showErrorToast } from './toast'

declare module 'axios' {
  export interface AxiosRequestConfig {
    skipBusinessError?: boolean
    skipErrorHandler?: boolean
    disableDuplicate?: boolean
  }
}

export type ApiRequestConfig = AxiosRequestConfig

// ============================================================================
// Axios Instance Configuration
// ============================================================================

// Base URL: empty string for same-origin API requests
const baseURL = ''

// Create axios instance with default config
export const api = axios.create({
  baseURL,
  withCredentials: true, // Include cookies in cross-origin requests
  headers: {
    'Cache-Control': 'no-store', // Prevent caching
  },
})

// ============================================================================
// Request Deduplication
// ============================================================================

// Deduplicate concurrent GET requests to the same URL
// Prevents multiple identical requests from being sent simultaneously
const inFlightGet = new Map<string, Promise<unknown>>()
const originalGet = api.get.bind(api)

api.get = ((url: string, config: ApiRequestConfig = {}) => {
  const disableDuplicate = config.disableDuplicate
  if (disableDuplicate) return originalGet(url, config)

  const params = config.params ? JSON.stringify(config.params) : '{}'
  // Include the dashboard user in the deduplication key. User-scoped
  // endpoints must not share a response when two accounts are open in the
  // same browser at the same time.
  const key = `${getUserId() ?? ''}:${url}?${params}`

  // Return existing in-flight request if available
  const inFlightRequest = inFlightGet.get(key)
  if (inFlightRequest) return inFlightRequest

  // Create new request and clean up after completion
  const req = originalGet(url, config).finally(() => inFlightGet.delete(key))
  inFlightGet.set(key, req)
  return req
}) as typeof api.get

// ============================================================================
// Response Interceptor
// ============================================================================

// Handle business logic errors and HTTP errors globally
api.interceptors.response.use(
  (response) => {
    const skipBusiness = response.config.skipBusinessError

    // Unified business response format: { success, message, data }
    if (
      !skipBusiness &&
      response &&
      response.data &&
      typeof response.data.success === 'boolean'
    ) {
      if (!response.data.success) {
        // Show error toast for business failures
        const msg = response.data.message || t('Request failed')
        showErrorToast(msg)
      }
    }
    return response
  },
  (error) => {
    if (axios.isCancel(error)) {
      return Promise.reject(error)
    }

    const skip = error?.config?.skipErrorHandler
    const status = error?.response?.status

    if (status === 401) {
      try {
        useAuthStore.getState().auth.reset()
      } catch {
        /* empty */
      }

      if (!skip) {
        showErrorToast(t('Session expired!'))
      }
    } else if (!skip) {
      // Other errors: show error message from response or default
      const msg =
        error?.response?.data?.message || error?.message || t('Request failed')
      showErrorToast(msg)
    }
    return Promise.reject(error)
  }
)

// ============================================================================
// Common Headers Utility
// ============================================================================

/**
 * Get user ID from localStorage
 */
function getUserId(): string | null {
  try {
    if (typeof window !== 'undefined') {
      return window.localStorage.getItem('uid')
    }
  } catch {
    /* empty */
  }
  return null
}

/**
 * Get common request headers (for both axios and SSE requests)
 */
export function getCommonHeaders(): Record<string, string> {
  const headers: Record<string, string> = {
    'Content-Type': 'application/json',
  }

  const uid = getUserId()
  if (uid) {
    headers['New-Api-User'] = uid
  }

  return headers
}

// ============================================================================
// Request Interceptor
// ============================================================================

// Attach user ID header for all requests
api.interceptors.request.use((config) => {
  const uid = getUserId()
  if (uid) {
    // Custom header for user identification
    ;(config.headers as Record<string, string>)['New-Api-User'] = uid
  }
  return config
})

// ============================================================================
// Common API Functions
// ============================================================================

// ----------------------------------------------------------------------------
// User APIs
// ----------------------------------------------------------------------------

// Get current user info
export async function getSelf() {
  const res = await api.get('/api/user/self', {
    // Avoid global 401 toast during guards/preloads
    skipErrorHandler: true,
  })
  return res.data
}

/**
 * Reflect a completed playground request immediately in the local snapshot.
 * The dashboard reconciles the count when batched accounting catches up.
 */
export function markUserRequestCompleted(): void {
  const currentUser = useAuthStore.getState().auth.user
  if (!currentUser) return

  const requestCount = Number(currentUser.request_count ?? 0)
  useAuthStore.getState().auth.setUser({
    ...currentUser,
    request_count:
      Number.isFinite(requestCount) && requestCount >= 0 ? requestCount + 1 : 1,
  })
}

export async function completeOnboarding(): Promise<{
  success: boolean
  message?: string
  data?: {
    onboarding_required: boolean
    onboarding_version: number | null
  }
}> {
  const res = await api.put('/api/user/self/onboarding', undefined, {
    skipBusinessError: true,
    skipErrorHandler: true,
  })
  return res.data
}

// Get user available models
export async function getUserModels(group?: string): Promise<{
  success: boolean
  message?: string
  data?: string[]
}> {
  const params = group ? { group } : undefined
  const res = await api.get('/api/user/models', { params })
  return res.data
}

// Get user groups with remarks and ratios
export async function getUserGroups(locale?: string): Promise<{
  success: boolean
  message?: string
  data?: Record<
    string,
    {
      desc: string
      group_type: 'normal' | 'subscription'
      tags: PricingGroupTag[]
      remark?: string
      ratio: number | string
      order?: number
    }
  >
}> {
  const contentLocale =
    locale || toContentLocale(i18next.resolvedLanguage || i18next.language)
  const res = await api.get('/api/user/self/groups', {
    params: { locale: contentLocale },
  })
  return res.data
}

// ----------------------------------------------------------------------------
// System APIs
// ----------------------------------------------------------------------------

// Get system status
export async function getStatus() {
  const res = await api.get('/api/status', {
    params: {
      announcement_view: 'header',
      locale: toContentLocale(i18next.resolvedLanguage || i18next.language),
    },
  })
  return res.data?.data as Record<string, unknown>
}

// ----------------------------------------------------------------------------
// 2FA Management APIs
// ----------------------------------------------------------------------------

// Get 2FA status
export async function get2FAStatus() {
  const res = await api.get('/api/user/2fa/status')
  return res.data
}

// Setup 2FA
export async function setup2FA() {
  const res = await api.post('/api/user/2fa/setup')
  return res.data
}

// Enable 2FA with verification code
export async function enable2FA(code: string) {
  const res = await api.post('/api/user/2fa/enable', { code })
  return res.data
}

// Disable 2FA with verification code
export async function disable2FA(code: string) {
  const res = await api.post('/api/user/2fa/disable', { code })
  return res.data
}

// Regenerate 2FA backup codes
export async function regenerate2FABackupCodes(code: string) {
  const res = await api.post('/api/user/2fa/backup_codes', { code })
  return res.data
}
