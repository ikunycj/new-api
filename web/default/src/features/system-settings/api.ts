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

import type { ChannelMonitorFormValues } from '@/features/channel-monitors/lib/schema'
import type { GroupIQTestResult } from '@/features/channel-monitors/types'
import { api, type ApiRequestConfig } from '@/lib/api'
import type { PricingGroupTag } from '@/lib/group-tags'

import type {
  AffiliateAgentUpdate,
  AffiliateAgentsResponse,
  AffiliateSettings,
  AffiliateSettingsResponse,
  AffiliateSubAgentsResponse,
  AffiliateAdminRewardsResponse,
  AffiliateAdjustmentResponse,
  AffiliateUserOverride,
  AffiliateUserOverrideResponse,
  AffiliateUserOverridesResponse,
  ConfirmPaymentComplianceResponse,
  FetchUpstreamRatiosRequest,
  LogCleanupTask,
  PricingGroupCatalog,
  PricingGroupRoutingStrategy,
  SystemOptionsResponse,
  SystemTaskListResponse,
  SystemTaskResponse,
  UpdateOptionRequest,
  UpdateOptionResponse,
  UpstreamChannelsResponse,
  UpstreamRatiosResponse,
} from './types'

export async function getPricingGroupIQTest(id: number) {
  const res = await api.get<{
    success: boolean
    message?: string
    data: { result: GroupIQTestResult | null; test_models: string[] }
  }>(`/api/option/pricing-groups/${id}/iq-test`, {
    skipErrorHandler: true,
    skipBusinessError: true,
  })
  if (!res.data.success) {
    throw new Error(
      res.data.message || i18next.t('Could not load the default IQ test')
    )
  }
  return res.data.data
}

export async function runPricingGroupIQTest(
  id: number,
  engine: GroupIQTestResult['engine'],
  testModel: string
) {
  const res = await api.post<{
    success: boolean
    message?: string
    data: { result: GroupIQTestResult }
  }>(
    `/api/option/pricing-groups/${id}/iq-test`,
    { engine, test_model: testModel },
    { skipErrorHandler: true, skipBusinessError: true }
  )
  if (!res.data.success) {
    throw new Error(
      res.data.message || i18next.t('Could not run the default IQ test')
    )
  }
  return res.data.data.result
}

export async function getAffiliateSettings() {
  const res = await api.get<AffiliateSettingsResponse>(
    '/api/affiliate/admin/settings'
  )
  return res.data
}

export async function updateAffiliateSettings(request: AffiliateSettings) {
  const res = await api.put<AffiliateSettingsResponse>(
    '/api/affiliate/admin/settings',
    request
  )
  return res.data
}

export async function searchAffiliateUserOverrides(params: {
  keyword: string
  page: number
  pageSize: number
}) {
  const res = await api.get<AffiliateUserOverridesResponse>(
    '/api/affiliate/admin/user-overrides',
    {
      params: {
        keyword: params.keyword,
        p: params.page,
        page_size: params.pageSize,
      },
    }
  )
  return res.data
}

export async function updateAffiliateUserOverride(
  userId: number,
  request: AffiliateUserOverride
) {
  const res = await api.put<AffiliateUserOverrideResponse>(
    `/api/affiliate/admin/user-overrides/${userId}`,
    request
  )
  return res.data
}

export async function saveAffiliateAgents(agents: AffiliateAgentUpdate[]) {
  const res = await api.put<AffiliateAgentsResponse>(
    '/api/affiliate/admin/agents',
    { agents }
  )
  return res.data
}

export async function getAffiliateSubAgents(userId: number) {
  const res = await api.get<AffiliateSubAgentsResponse>(
    `/api/affiliate/admin/agents/${userId}/sub-agents`
  )
  if (!res.data.success) {
    throw new Error(res.data.message || i18next.t('Failed to load subagents'))
  }
  return res.data.data ?? []
}

export async function deleteAffiliateUserOverride(userId: number) {
  const res = await api.delete<AffiliateUserOverrideResponse>(
    `/api/affiliate/admin/user-overrides/${userId}`
  )
  return res.data
}

export async function getAffiliateAdminRewards(params: {
  page: number
  pageSize: number
  keyword?: string
  status?: string
}) {
  const res = await api.get<AffiliateAdminRewardsResponse>(
    '/api/affiliate/admin/rewards',
    {
      params: {
        p: params.page,
        page_size: params.pageSize,
        keyword: params.keyword,
        status: params.status,
      },
    }
  )
  return res.data
}

export async function adjustAffiliateReward(
  rewardId: number,
  request: { amount_quota: number; reason: string; request_key: string }
) {
  const res = await api.post<AffiliateAdjustmentResponse>(
    `/api/affiliate/admin/rewards/${rewardId}/adjustments`,
    request
  )
  return res.data
}

export async function getSystemOptions(config?: ApiRequestConfig) {
  const res = await api.get<SystemOptionsResponse>('/api/option/', config)
  return res.data
}

export async function updateSystemOption(request: UpdateOptionRequest) {
  const res = await api.put<UpdateOptionResponse>('/api/option/', request, {
    skipBusinessError: true,
  })
  if (!res.data.success) {
    throw new Error(res.data.message || i18next.t('Failed to save settings'))
  }
  return res.data
}

export async function applyUpstreamPrices(
  updates: Array<{ key: string; value: string }>
) {
  const res = await api.post<UpdateOptionResponse>(
    '/api/ratio_sync/apply',
    {
      updates: Object.fromEntries(
        updates.map((update) => [update.key, update.value])
      ),
    },
    { skipBusinessError: true, skipErrorHandler: true }
  )
  if (!res.data.success) {
    throw new Error(res.data.message || i18next.t('Failed to sync prices'))
  }
  return res.data
}

type PricingGroupResponse = {
  success: boolean
  message: string
  data: PricingGroupCatalog
}

export async function getPricingGroupConfiguration() {
  const res = await api.get<PricingGroupResponse>('/api/option/pricing-groups')
  if (!res.data.success) {
    throw new Error(
      res.data.message || i18next.t('Failed to load pricing groups')
    )
  }
  return res.data.data
}

export type PricingGroupChange =
  | {
      kind: 'group'
      group: PricingGroupCatalog['groups'][number]
      monitor?: ChannelMonitorFormValues
    }
  | { kind: 'deleteGroup'; id: number }
  | { kind: 'tag'; id?: number; tag: Omit<PricingGroupTag, 'id'> }
  | { kind: 'deleteTag'; id: number }
  | { kind: 'order'; ids: number[] }
  | { kind: 'strategy'; id: string; strategy: PricingGroupRoutingStrategy }
  | { kind: 'deleteStrategy'; id: string }

function pricingGroupRequest(change: PricingGroupChange) {
  const base = '/api/option/pricing-groups'
  switch (change.kind) {
    case 'group': {
      const { id, ...fields } = change.group
      const data = { ...fields, monitor: change.monitor }
      return id
        ? { method: 'put', url: `${base}/${id}`, data }
        : { method: 'post', url: base, data }
    }
    case 'deleteGroup':
      return { method: 'delete', url: `${base}/${change.id}` }
    case 'tag':
      return change.id
        ? { method: 'put', url: `${base}/tags/${change.id}`, data: change.tag }
        : { method: 'post', url: `${base}/tags`, data: change.tag }
    case 'deleteTag':
      return { method: 'delete', url: `${base}/tags/${change.id}` }
    case 'order':
      return { method: 'put', url: `${base}/order`, data: { ids: change.ids } }
    case 'strategy':
      return change.id
        ? {
            method: 'put',
            url: `${base}/strategies/${encodeURIComponent(change.id)}`,
            data: change.strategy,
          }
        : { method: 'post', url: `${base}/strategies`, data: change.strategy }
    case 'deleteStrategy':
      return {
        method: 'delete',
        url: `${base}/strategies/${encodeURIComponent(change.id)}`,
      }
  }
}

export async function applyPricingGroupChange(change: PricingGroupChange) {
  try {
    const res = await api.request<PricingGroupResponse>({
      ...pricingGroupRequest(change),
      skipBusinessError: true,
      skipErrorHandler: true,
    })
    if (!res.data.success) {
      throw new Error(res.data.message || i18next.t('Operation failed'))
    }
    return res.data.data
  } catch (error) {
    if (!isAxiosError(error)) throw error
    if (!error.response) {
      throw new Error(
        i18next.t(
          'Cannot connect to the server. Check your connection and try again.'
        ),
        { cause: error }
      )
    }
    throw new Error(
      error.response.data?.message ||
        i18next.t('Request failed (HTTP {{status}})', {
          status: error.response.status,
        }),
      { cause: error }
    )
  }
}

export async function getPricingGroupAvailableModels() {
  const res = await api.get<{
    success: boolean
    message: string
    data: Record<string, string[]>
  }>('/api/option/pricing-groups/available-models')
  if (!res.data.success) {
    throw new Error(
      res.data.message || i18next.t('Failed to load available models')
    )
  }
  return res.data.data
}

export async function getPricingGroupModels(group: string): Promise<string[]> {
  const res = await api.get<{
    success: boolean
    message: string
    data: string[]
  }>('/api/option/pricing-groups/models', {
    params: { group },
    skipBusinessError: true,
    skipErrorHandler: true,
  })
  if (!res.data.success) {
    throw new Error(res.data.message || i18next.t('Failed to load models'))
  }
  return res.data.data
}

export async function confirmPaymentCompliance() {
  const res = await api.post<ConfirmPaymentComplianceResponse>(
    '/api/option/payment_compliance',
    { confirmed: true }
  )
  return res.data
}

export async function startLogCleanupTask(targetTimestamp: number) {
  const res = await api.post<SystemTaskResponse<LogCleanupTask>>(
    '/api/system-task/log-cleanup',
    null,
    {
      params: { target_timestamp: targetTimestamp },
    }
  )
  return res.data
}

export async function getCurrentLogCleanupTask() {
  const res = await api.get<SystemTaskResponse<LogCleanupTask | null>>(
    '/api/system-task/current',
    {
      params: { type: 'log_cleanup' },
    }
  )
  return res.data
}

export async function getSystemTask(taskId: string) {
  const res = await api.get<SystemTaskResponse<LogCleanupTask>>(
    `/api/system-task/${taskId}`
  )
  return res.data
}

export async function listSystemTasks(limit = 20) {
  const res = await api.get<SystemTaskListResponse>('/api/system-task/list', {
    params: { limit },
  })
  return res.data
}

export async function resetModelRatios() {
  const res = await api.post<UpdateOptionResponse>(
    '/api/option/rest_model_ratio'
  )
  return res.data
}

export async function getUpstreamChannels() {
  const res = await api.get<UpstreamChannelsResponse>(
    '/api/ratio_sync/channels'
  )
  return res.data
}

export async function fetchUpstreamRatios(request: FetchUpstreamRatiosRequest) {
  const res = await api.post<UpstreamRatiosResponse>(
    '/api/ratio_sync/fetch',
    request,
    { skipBusinessError: true, skipErrorHandler: true }
  )
  return res.data
}
