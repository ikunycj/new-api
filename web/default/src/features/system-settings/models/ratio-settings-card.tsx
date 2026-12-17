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
import { zodResolver } from '@hookform/resolvers/zod'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { isAxiosError } from 'axios'
import { useCallback, useEffect, useMemo, useRef, useState } from 'react'
import { useForm } from 'react-hook-form'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import * as z from 'zod'

import { ConfirmDialog } from '@/components/confirm-dialog'
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs'

import { resetModelRatios, updatePricingGroupConfiguration } from '../api'
import { SettingsPageTitleStatusPortal } from '../components/settings-page-context'
import { SettingsSection } from '../components/settings-section'
import { useUpdateOption } from '../hooks/use-update-option'
import type { UpdateOptionResponse } from '../types'
import { canonicalizeJson } from './global-settings-form'
import { GroupRatioForm } from './group-ratio-form'
import { ModelRatioForm } from './model-ratio-form'
import { ToolPriceSettings } from './tool-price-settings'
import { UpstreamRatioSync } from './upstream-ratio-sync'
import {
  formatJsonForTextarea,
  type JsonValidationError,
  normalizeJsonString,
  validateJsonString,
} from './utils'

type Translate = (key: string, options?: Record<string, unknown>) => string

function formatJsonValidationError(
  t: Translate,
  error?: JsonValidationError,
  fallback = 'Invalid JSON'
) {
  if (!error) return t(fallback)

  if (error.type === 'required') return t('Value is required')
  if (error.type === 'structure') {
    return t(
      fallback === 'Invalid JSON' ? 'JSON structure is invalid' : fallback
    )
  }

  let locationMessage: string
  if (error.line && error.column) {
    locationMessage = t(
      'JSON is invalid at line {{line}}, column {{column}}.',
      {
        line: error.line,
        column: error.column,
      }
    )
  } else if (error.position !== undefined) {
    locationMessage = t('JSON is invalid at position {{position}}.', {
      position: error.position,
    })
  } else {
    locationMessage = t('JSON is invalid. Please check the syntax.')
  }

  const parts = [locationMessage]

  if (error.missingCommaLine) {
    parts.push(
      t('Check line {{line}} for a missing comma.', {
        line: error.missingCommaLine,
      })
    )
  }

  return parts.join(' ')
}

function createJsonStringField(
  t: Translate,
  options?: Parameters<typeof validateJsonString>[1]
) {
  return z.string().superRefine((value, ctx) => {
    const result = validateJsonString(value, options)
    if (!result.valid) {
      ctx.addIssue({
        code: z.ZodIssueCode.custom,
        message: formatJsonValidationError(t, result.error, result.message),
      })
    }
  })
}

const createModelSchema = (t: Translate) =>
  z.object({
    ModelPrice: createJsonStringField(t),
    ModelRatio: createJsonStringField(t),
    CacheRatio: createJsonStringField(t),
    CreateCacheRatio: createJsonStringField(t),
    CompletionRatio: createJsonStringField(t),
    ImageRatio: createJsonStringField(t),
    AudioRatio: createJsonStringField(t),
    AudioCompletionRatio: createJsonStringField(t),
    ExposeRatioEnabled: z.boolean(),
    BillingMode: createJsonStringField(t),
    BillingExpr: createJsonStringField(t),
  })

const createGroupSchema = (t: Translate) =>
  z.object({
    GroupRatio: createJsonStringField(t),
    PricingGroupType: createJsonStringField(t),
    PricingGroupLogoType: createJsonStringField(t, {
      predicate: (value) =>
        typeof value === 'object' &&
        value !== null &&
        !Array.isArray(value) &&
        Object.values(value).every(
          (logoType) =>
            typeof logoType === 'number' &&
            Number.isInteger(logoType) &&
            logoType > 0
        ),
    }),
    PricingGroupEnabled: createJsonStringField(t, {
      predicate: (value) =>
        typeof value === 'object' &&
        value !== null &&
        !Array.isArray(value) &&
        Object.values(value).every((enabled) => typeof enabled === 'boolean'),
    }),
    PricingGroupDisplayName: createJsonStringField(t, {
      predicate: (value) =>
        typeof value === 'object' &&
        value !== null &&
        !Array.isArray(value) &&
        Object.values(value).every(
          (displayName) => typeof displayName === 'string'
        ),
    }),
    PricingGroupRemark: createJsonStringField(t, {
      predicate: (value) =>
        typeof value === 'object' &&
        value !== null &&
        !Array.isArray(value) &&
        Object.values(value).every((remark) => typeof remark === 'string'),
    }),
    PricingGroupModelAllowlist: createJsonStringField(t, {
      predicate: (value) =>
        typeof value === 'object' &&
        value !== null &&
        !Array.isArray(value) &&
        Object.values(value).every(
          (models) =>
            Array.isArray(models) &&
            models.length > 0 &&
            models.every(
              (model) => typeof model === 'string' && model.trim() !== ''
            )
        ),
    }),
    PricingGroupOrder: createJsonStringField(t, {
      predicate: (value) =>
        Array.isArray(value) && value.every((item) => typeof item === 'string'),
    }),
    PricingGroupRetryPolicy: createJsonStringField(t, {
      predicate: (value) =>
        typeof value === 'object' && value !== null && !Array.isArray(value),
    }),
    PricingGroupRoutingStrategy: createJsonStringField(t, {
      predicate: (value) =>
        typeof value === 'object' && value !== null && !Array.isArray(value),
    }),
  })

type ModelFormValues = z.infer<ReturnType<typeof createModelSchema>>
type GroupFormValues = z.infer<ReturnType<typeof createGroupSchema>>
type RatioTabId =
  | 'models'
  | 'unset-models'
  | 'groups'
  | 'tool-prices'
  | 'upstream-sync'

type RatioSettingsCardProps = {
  modelDefaults: ModelFormValues
  groupDefaults: GroupFormValues
  toolPricesDefault: string
  titleKey?: string
  visibleTabs?: RatioTabId[]
}

export function RatioSettingsCard({
  modelDefaults,
  groupDefaults,
  toolPricesDefault,
  titleKey = 'Pricing Ratios',
  visibleTabs = ['models', 'groups', 'tool-prices', 'upstream-sync'],
}: RatioSettingsCardProps) {
  const { t } = useTranslation()
  const updateOption = useUpdateOption()
  const queryClient = useQueryClient()
  const [confirmOpen, setConfirmOpen] = useState(false)

  const resetMutation = useMutation({
    mutationFn: resetModelRatios,
    onSuccess: (data) => {
      if (data.success) {
        toast.success(t('Model prices reset successfully'))
        queryClient.invalidateQueries({ queryKey: ['system-options'] })
        setConfirmOpen(false)
      } else {
        toast.error(data.message || t('Failed to reset model ratios'))
      }
    },
    onError: (error: Error) => {
      toast.error(error.message || t('Failed to reset model ratios'))
    },
  })
  const { mutateAsync: savePricingGroupConfiguration } = useMutation({
    mutationFn: updatePricingGroupConfiguration,
  })

  const initialModelValues = {
    ModelPrice: normalizeJsonString(modelDefaults.ModelPrice),
    ModelRatio: normalizeJsonString(modelDefaults.ModelRatio),
    CacheRatio: normalizeJsonString(modelDefaults.CacheRatio),
    CreateCacheRatio: normalizeJsonString(modelDefaults.CreateCacheRatio),
    CompletionRatio: normalizeJsonString(modelDefaults.CompletionRatio),
    ImageRatio: normalizeJsonString(modelDefaults.ImageRatio),
    AudioRatio: normalizeJsonString(modelDefaults.AudioRatio),
    AudioCompletionRatio: normalizeJsonString(
      modelDefaults.AudioCompletionRatio
    ),
    ExposeRatioEnabled: modelDefaults.ExposeRatioEnabled,
    BillingMode: normalizeJsonString(modelDefaults.BillingMode),
    BillingExpr: normalizeJsonString(modelDefaults.BillingExpr),
  }
  const modelNormalizedDefaults = useRef(initialModelValues)
  const [savedModelValues, setSavedModelValues] = useState(initialModelValues)

  const initialGroupValues = {
    GroupRatio: normalizeJsonString(groupDefaults.GroupRatio),
    PricingGroupType: normalizeJsonString(groupDefaults.PricingGroupType),
    PricingGroupLogoType: normalizeJsonString(
      groupDefaults.PricingGroupLogoType
    ),
    PricingGroupEnabled: normalizeJsonString(groupDefaults.PricingGroupEnabled),
    PricingGroupDisplayName: normalizeJsonString(
      groupDefaults.PricingGroupDisplayName
    ),
    PricingGroupRemark: normalizeJsonString(groupDefaults.PricingGroupRemark),
    PricingGroupModelAllowlist: canonicalizeJson(
      groupDefaults.PricingGroupModelAllowlist
    ),
    PricingGroupOrder: normalizeJsonString(groupDefaults.PricingGroupOrder),
    PricingGroupRetryPolicy: normalizeJsonString(
      groupDefaults.PricingGroupRetryPolicy
    ),
    PricingGroupRoutingStrategy: normalizeJsonString(
      groupDefaults.PricingGroupRoutingStrategy
    ),
  }
  const groupNormalizedDefaults = useRef(initialGroupValues)
  const [savedGroupValues, setSavedGroupValues] = useState(initialGroupValues)
  const modelSchema = useMemo(() => createModelSchema(t), [t])
  const groupSchema = useMemo(() => createGroupSchema(t), [t])

  const modelForm = useForm<ModelFormValues>({
    resolver: zodResolver(modelSchema),
    mode: 'onChange',
    defaultValues: {
      ...modelDefaults,
      ModelPrice: formatJsonForTextarea(modelDefaults.ModelPrice),
      ModelRatio: formatJsonForTextarea(modelDefaults.ModelRatio),
      CacheRatio: formatJsonForTextarea(modelDefaults.CacheRatio),
      CreateCacheRatio: formatJsonForTextarea(modelDefaults.CreateCacheRatio),
      CompletionRatio: formatJsonForTextarea(modelDefaults.CompletionRatio),
      ImageRatio: formatJsonForTextarea(modelDefaults.ImageRatio),
      AudioRatio: formatJsonForTextarea(modelDefaults.AudioRatio),
      AudioCompletionRatio: formatJsonForTextarea(
        modelDefaults.AudioCompletionRatio
      ),
      BillingMode: formatJsonForTextarea(modelDefaults.BillingMode),
      BillingExpr: formatJsonForTextarea(modelDefaults.BillingExpr),
    },
  })

  const groupForm = useForm<GroupFormValues>({
    resolver: zodResolver(groupSchema),
    mode: 'onChange',
    defaultValues: {
      GroupRatio: formatJsonForTextarea(groupDefaults.GroupRatio),
      PricingGroupType: formatJsonForTextarea(groupDefaults.PricingGroupType),
      PricingGroupLogoType: formatJsonForTextarea(
        groupDefaults.PricingGroupLogoType
      ),
      PricingGroupEnabled: formatJsonForTextarea(
        groupDefaults.PricingGroupEnabled
      ),
      PricingGroupDisplayName: formatJsonForTextarea(
        groupDefaults.PricingGroupDisplayName
      ),
      PricingGroupRemark: formatJsonForTextarea(
        groupDefaults.PricingGroupRemark
      ),
      PricingGroupModelAllowlist: formatJsonForTextarea(
        groupDefaults.PricingGroupModelAllowlist
      ),
      PricingGroupOrder: formatJsonForTextarea(groupDefaults.PricingGroupOrder),
      PricingGroupRetryPolicy: formatJsonForTextarea(
        groupDefaults.PricingGroupRetryPolicy
      ),
      PricingGroupRoutingStrategy: formatJsonForTextarea(
        groupDefaults.PricingGroupRoutingStrategy
      ),
    },
  })

  useEffect(() => {
    modelNormalizedDefaults.current = {
      ModelPrice: normalizeJsonString(modelDefaults.ModelPrice),
      ModelRatio: normalizeJsonString(modelDefaults.ModelRatio),
      CacheRatio: normalizeJsonString(modelDefaults.CacheRatio),
      CreateCacheRatio: normalizeJsonString(modelDefaults.CreateCacheRatio),
      CompletionRatio: normalizeJsonString(modelDefaults.CompletionRatio),
      ImageRatio: normalizeJsonString(modelDefaults.ImageRatio),
      AudioRatio: normalizeJsonString(modelDefaults.AudioRatio),
      AudioCompletionRatio: normalizeJsonString(
        modelDefaults.AudioCompletionRatio
      ),
      ExposeRatioEnabled: modelDefaults.ExposeRatioEnabled,
      BillingMode: normalizeJsonString(modelDefaults.BillingMode),
      BillingExpr: normalizeJsonString(modelDefaults.BillingExpr),
    }
    setSavedModelValues(modelNormalizedDefaults.current)

    modelForm.reset({
      ...modelDefaults,
      ModelPrice: formatJsonForTextarea(modelDefaults.ModelPrice),
      ModelRatio: formatJsonForTextarea(modelDefaults.ModelRatio),
      CacheRatio: formatJsonForTextarea(modelDefaults.CacheRatio),
      CreateCacheRatio: formatJsonForTextarea(modelDefaults.CreateCacheRatio),
      CompletionRatio: formatJsonForTextarea(modelDefaults.CompletionRatio),
      ImageRatio: formatJsonForTextarea(modelDefaults.ImageRatio),
      AudioRatio: formatJsonForTextarea(modelDefaults.AudioRatio),
      AudioCompletionRatio: formatJsonForTextarea(
        modelDefaults.AudioCompletionRatio
      ),
      BillingMode: formatJsonForTextarea(modelDefaults.BillingMode),
      BillingExpr: formatJsonForTextarea(modelDefaults.BillingExpr),
    })
  }, [modelDefaults, modelForm])

  useEffect(() => {
    groupNormalizedDefaults.current = {
      GroupRatio: normalizeJsonString(groupDefaults.GroupRatio),
      PricingGroupType: normalizeJsonString(groupDefaults.PricingGroupType),
      PricingGroupLogoType: normalizeJsonString(
        groupDefaults.PricingGroupLogoType
      ),
      PricingGroupEnabled: normalizeJsonString(
        groupDefaults.PricingGroupEnabled
      ),
      PricingGroupDisplayName: normalizeJsonString(
        groupDefaults.PricingGroupDisplayName
      ),
      PricingGroupRemark: normalizeJsonString(groupDefaults.PricingGroupRemark),
      PricingGroupModelAllowlist: canonicalizeJson(
        groupDefaults.PricingGroupModelAllowlist
      ),
      PricingGroupOrder: normalizeJsonString(groupDefaults.PricingGroupOrder),
      PricingGroupRetryPolicy: normalizeJsonString(
        groupDefaults.PricingGroupRetryPolicy
      ),
      PricingGroupRoutingStrategy: normalizeJsonString(
        groupDefaults.PricingGroupRoutingStrategy
      ),
    }
    setSavedGroupValues(groupNormalizedDefaults.current)

    groupForm.reset({
      GroupRatio: formatJsonForTextarea(groupDefaults.GroupRatio),
      PricingGroupType: formatJsonForTextarea(groupDefaults.PricingGroupType),
      PricingGroupLogoType: formatJsonForTextarea(
        groupDefaults.PricingGroupLogoType
      ),
      PricingGroupEnabled: formatJsonForTextarea(
        groupDefaults.PricingGroupEnabled
      ),
      PricingGroupDisplayName: formatJsonForTextarea(
        groupDefaults.PricingGroupDisplayName
      ),
      PricingGroupRemark: formatJsonForTextarea(
        groupDefaults.PricingGroupRemark
      ),
      PricingGroupModelAllowlist: formatJsonForTextarea(
        groupDefaults.PricingGroupModelAllowlist
      ),
      PricingGroupOrder: formatJsonForTextarea(groupDefaults.PricingGroupOrder),
      PricingGroupRetryPolicy: formatJsonForTextarea(
        groupDefaults.PricingGroupRetryPolicy
      ),
      PricingGroupRoutingStrategy: formatJsonForTextarea(
        groupDefaults.PricingGroupRoutingStrategy
      ),
    })
  }, [groupDefaults, groupForm])

  const saveModelRatios = useCallback(
    async (values: ModelFormValues) => {
      const normalized = {
        ModelPrice: normalizeJsonString(values.ModelPrice),
        ModelRatio: normalizeJsonString(values.ModelRatio),
        CacheRatio: normalizeJsonString(values.CacheRatio),
        CreateCacheRatio: normalizeJsonString(values.CreateCacheRatio),
        CompletionRatio: normalizeJsonString(values.CompletionRatio),
        ImageRatio: normalizeJsonString(values.ImageRatio),
        AudioRatio: normalizeJsonString(values.AudioRatio),
        AudioCompletionRatio: normalizeJsonString(values.AudioCompletionRatio),
        ExposeRatioEnabled: values.ExposeRatioEnabled,
        BillingMode: normalizeJsonString(values.BillingMode),
        BillingExpr: normalizeJsonString(values.BillingExpr),
      }

      const apiKeyMap: Record<string, string> = {
        BillingMode: 'billing_setting.billing_mode',
        BillingExpr: 'billing_setting.billing_expr',
      }

      const updates = (
        Object.keys(normalized) as Array<keyof ModelFormValues>
      ).filter(
        (key) => normalized[key] !== modelNormalizedDefaults.current[key]
      )

      if (updates.length === 0) {
        toast.info(t('No model price changes to save'))
        return
      }

      for (const key of updates) {
        const apiKey = apiKeyMap[key as string] || (key as string)
        await updateOption.mutateAsync({ key: apiKey, value: normalized[key] })
      }

      modelNormalizedDefaults.current = normalized
      setSavedModelValues(normalized)
    },
    [t, updateOption]
  )

  const saveGroupRatios = useCallback(
    async (values: GroupFormValues) => {
      const normalized = {
        GroupRatio: normalizeJsonString(values.GroupRatio),
        PricingGroupType: normalizeJsonString(values.PricingGroupType),
        PricingGroupLogoType: normalizeJsonString(values.PricingGroupLogoType),
        PricingGroupEnabled: normalizeJsonString(values.PricingGroupEnabled),
        PricingGroupDisplayName: normalizeJsonString(
          values.PricingGroupDisplayName
        ),
        PricingGroupRemark: normalizeJsonString(values.PricingGroupRemark),
        PricingGroupModelAllowlist: canonicalizeJson(
          values.PricingGroupModelAllowlist
        ),
        PricingGroupOrder: normalizeJsonString(values.PricingGroupOrder),
        PricingGroupRetryPolicy: normalizeJsonString(
          values.PricingGroupRetryPolicy
        ),
        PricingGroupRoutingStrategy: normalizeJsonString(
          values.PricingGroupRoutingStrategy
        ),
      }

      const updates = (
        Object.keys(normalized) as Array<keyof typeof normalized>
      ).filter(
        (key) => normalized[key] !== groupNormalizedDefaults.current[key]
      )

      if (updates.length === 0) return

      try {
        const result = await savePricingGroupConfiguration({
          group_ratio: normalized.GroupRatio,
          pricing_group_type: normalized.PricingGroupType,
          pricing_group_logo_type: normalized.PricingGroupLogoType,
          pricing_group_enabled: normalized.PricingGroupEnabled,
          pricing_group_display_name: normalized.PricingGroupDisplayName,
          pricing_group_remark: normalized.PricingGroupRemark,
          pricing_group_model_allowlist: updates.includes(
            'PricingGroupModelAllowlist'
          )
            ? normalized.PricingGroupModelAllowlist
            : undefined,
          pricing_group_order: normalized.PricingGroupOrder,
          pricing_group_retry_policy: normalized.PricingGroupRetryPolicy,
          pricing_group_routing_strategy:
            normalized.PricingGroupRoutingStrategy,
        })
        if (!result.success) {
          return result.message || '保存定价分组失败，请重试。'
        }
      } catch (error) {
        return (
          (isAxiosError<UpdateOptionResponse>(error) &&
            error.response?.data?.message) ||
          '保存定价分组失败，请重试。'
        )
      }

      groupNormalizedDefaults.current = normalized
      setSavedGroupValues(normalized)

      await Promise.all([
        queryClient.invalidateQueries({ queryKey: ['system-options'] }),
        queryClient.invalidateQueries({ queryKey: ['channel-monitors'] }),
        queryClient.invalidateQueries({ queryKey: ['group-status'] }),
        queryClient.invalidateQueries({ queryKey: ['pricing'] }),
        queryClient.invalidateQueries({ queryKey: ['pricing-groups'] }),
        queryClient.invalidateQueries({ queryKey: ['pricing-group-metrics'] }),
        queryClient.invalidateQueries({ queryKey: ['user-groups'] }),
        queryClient.invalidateQueries({ queryKey: ['user-models'] }),
        queryClient.invalidateQueries({ queryKey: ['api-key-model-catalog'] }),
      ])

      toast.success('定价分组设置已保存')
    },
    [queryClient, savePricingGroupConfiguration]
  )

  const handleResetRatios = useCallback(() => {
    setConfirmOpen(true)
  }, [])

  const { mutate: resetMutate } = resetMutation
  const handleConfirmReset = useCallback(() => {
    resetMutate()
  }, [resetMutate])

  const tabLabels: Record<RatioTabId, string> = {
    models: 'Model prices',
    'unset-models': 'Unset price models',
    groups: 'Group ratios',
    'tool-prices': 'Tool prices',
    'upstream-sync': 'Upstream price sync',
  }
  const tabsGridClass =
    {
      1: 'grid-cols-1',
      2: 'grid-cols-2',
      3: 'grid-cols-3',
      4: 'grid-cols-4',
      5: 'grid-cols-5',
    }[visibleTabs.length] ?? 'grid-cols-4'
  const defaultTab = visibleTabs[0] ?? 'models'

  const renderTabContent = (tab: RatioTabId) => {
    if (tab === 'models' || tab === 'unset-models') {
      return (
        <ModelRatioForm
          form={modelForm}
          savedValues={savedModelValues}
          onSave={saveModelRatios}
          onReset={handleResetRatios}
          isSaving={updateOption.isPending}
          isResetting={resetMutation.isPending}
          variant={tab === 'unset-models' ? 'unset' : 'default'}
        />
      )
    }
    if (tab === 'groups') {
      return (
        <GroupRatioForm
          form={groupForm}
          savedGroupRatio={savedGroupValues.GroupRatio}
          onSave={saveGroupRatios}
        />
      )
    }
    if (tab === 'tool-prices') {
      return <ToolPriceSettings defaultValue={toolPricesDefault} />
    }
    return (
      <UpstreamRatioSync
        modelRatios={{
          ModelPrice: modelDefaults.ModelPrice,
          ModelRatio: modelDefaults.ModelRatio,
          CompletionRatio: modelDefaults.CompletionRatio,
          CacheRatio: modelDefaults.CacheRatio,
          CreateCacheRatio: modelDefaults.CreateCacheRatio,
          ImageRatio: modelDefaults.ImageRatio,
          AudioRatio: modelDefaults.AudioRatio,
          AudioCompletionRatio: modelDefaults.AudioCompletionRatio,
          'billing_setting.billing_mode': modelDefaults.BillingMode,
          'billing_setting.billing_expr': modelDefaults.BillingExpr,
        }}
      />
    )
  }

  const renderTabSwitcher = () => (
    <TabsList className={`grid w-fit max-w-full ${tabsGridClass}`}>
      {visibleTabs.map((tab) => (
        <TabsTrigger key={tab} value={tab}>
          {t(tabLabels[tab])}
        </TabsTrigger>
      ))}
    </TabsList>
  )

  return (
    <>
      {visibleTabs.length === 1 ? (
        <SettingsSection title={t(titleKey)}>
          {renderTabContent(defaultTab)}
        </SettingsSection>
      ) : (
        <Tabs defaultValue={defaultTab} className='h-full min-h-0 gap-6'>
          <SettingsPageTitleStatusPortal>
            {renderTabSwitcher()}
          </SettingsPageTitleStatusPortal>

          <SettingsSection title={t(titleKey)} className='min-h-0 flex-1'>
            {visibleTabs.map((tab) => (
              <TabsContent key={tab} value={tab} className='min-h-0'>
                {renderTabContent(tab)}
              </TabsContent>
            ))}
          </SettingsSection>
        </Tabs>
      )}

      <ConfirmDialog
        open={confirmOpen}
        onOpenChange={setConfirmOpen}
        title={t('Reset all model prices?')}
        desc={t(
          'This will clear custom pricing ratios and revert to upstream defaults.'
        )}
        destructive
        isLoading={resetMutation.isPending}
        handleConfirm={handleConfirmReset}
        confirmText={t('Reset')}
      />
    </>
  )
}
