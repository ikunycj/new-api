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
import type { TFunction } from 'i18next'
import { z } from 'zod'

import { parseQuotaFromDollars, quotaUnitsToDollars } from '@/lib/format'

import type { ApiKey, ApiKeyFormData } from '../types'

export const MAX_GROUP_CANDIDATES = 16

// ============================================================================
// Form Schema
// ============================================================================

export function getApiKeyFormSchema(
  t: TFunction,
  options?: {
    allowMixedGroups: boolean
    groups: Record<string, { group_type: 'normal' | 'subscription' }>
  }
) {
  return z
    .object({
      name: z.string().min(1, t('Please enter a name')),
      remain_quota_dollars: z.number().optional(),
      expired_time: z.date().optional(),
      unlimited_quota: z.boolean(),
      model_limits: z
        .array(z.string())
        .min(1, t('Please select at least one model'))
        .nullable(),
      allow_ips: z.string().optional(),
      group_candidates: z
        .array(z.string())
        .min(1, t('Please select at least one model billing group'))
        .max(
          MAX_GROUP_CANDIDATES,
          t('Select no more than {{count}} groups', {
            count: MAX_GROUP_CANDIDATES,
          })
        )
        .refine(
          (groups) => new Set(groups).size === groups.length,
          t('The same group cannot be selected more than once')
        )
        .refine(
          (groups) => !groups.includes('auto'),
          t('Auto group cannot be selected directly')
        )
        .refine(
          (groups) =>
            !options ||
            options.allowMixedGroups ||
            new Set(
              groups
                .map((name) => options.groups[name]?.group_type)
                .filter(Boolean)
            ).size <= 1,
          t(
            'Subscription and regular groups cannot be combined on one API key.'
          )
        ),
      cross_group_retry: z.boolean().optional(),
    })
    .superRefine((data, ctx) => {
      if (data.unlimited_quota) {
        return
      }

      if (
        data.remain_quota_dollars === undefined ||
        data.remain_quota_dollars < 0
      ) {
        ctx.addIssue({
          code: 'custom',
          path: ['remain_quota_dollars'],
          message: t('Quota must be zero or greater'),
        })
      }
    })
}

export type ApiKeyFormValues = z.infer<ReturnType<typeof getApiKeyFormSchema>>

// ============================================================================
// Form Defaults
// ============================================================================

export const API_KEY_FORM_DEFAULT_VALUES: ApiKeyFormValues = {
  name: '',
  remain_quota_dollars: 10,
  expired_time: undefined,
  unlimited_quota: true,
  model_limits: null,
  allow_ips: '',
  group_candidates: [],
  cross_group_retry: false,
}

export function getApiKeyFormDefaultValues(): ApiKeyFormValues {
  return {
    ...API_KEY_FORM_DEFAULT_VALUES,
    group_candidates: [],
  }
}

// ============================================================================
// Form Data Transformation
// ============================================================================

/**
 * Transform form data to API payload
 */
export function transformFormDataToPayload(
  data: ApiKeyFormValues
): ApiKeyFormData {
  const groups = data.group_candidates
  const usesOrderedGroups = groups.length > 1
  let group = groups[0] || ''
  if (usesOrderedGroups) {
    group = 'auto'
  }

  return {
    name: data.name,
    remain_quota: data.unlimited_quota
      ? 0
      : parseQuotaFromDollars(data.remain_quota_dollars || 0),
    expired_time: data.expired_time
      ? Math.floor(data.expired_time.getTime() / 1000)
      : -1,
    unlimited_quota: data.unlimited_quota,
    model_limits_enabled: data.model_limits !== null,
    model_limits: data.model_limits?.join(',') ?? '',
    allow_ips: data.allow_ips || '',
    group,
    group_candidates: groups,
    cross_group_retry: usesOrderedGroups,
  }
}

/**
 * Transform API key data to form defaults
 */
export function transformApiKeyToFormDefaults(
  apiKey: ApiKey,
  defaultGroup = ''
): ApiKeyFormValues {
  let groups = apiKey.group_candidates
  if (groups.length === 0) {
    if (apiKey.group && apiKey.group !== 'auto') {
      groups = [apiKey.group]
    } else if (defaultGroup) {
      groups = [defaultGroup]
    }
  }

  return {
    name: apiKey.name,
    remain_quota_dollars: apiKey.unlimited_quota
      ? 0
      : quotaUnitsToDollars(apiKey.remain_quota),
    expired_time:
      apiKey.expired_time > 0
        ? new Date(apiKey.expired_time * 1000)
        : undefined,
    unlimited_quota: apiKey.unlimited_quota,
    model_limits: apiKey.model_limits_enabled
      ? (apiKey.model_limits ?? '').split(',').filter(Boolean)
      : null,
    allow_ips: apiKey.allow_ips || '',
    group_candidates: groups,
    cross_group_retry: groups.length > 1,
  }
}
