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
import { useQueries, useQuery } from '@tanstack/react-query'
import {
  ChevronDown,
  KeyRound,
  ListChecks,
  Route,
  Settings2,
  WalletCards,
} from 'lucide-react'
import { useEffect, useMemo, useState } from 'react'
import { useForm, type SubmitErrorHandler } from 'react-hook-form'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { DateTimePicker } from '@/components/datetime-picker'
import {
  SideDrawerSection,
  SideDrawerSectionHeader,
  sideDrawerContentClassName,
  sideDrawerFooterClassName,
  sideDrawerFormClassName,
  sideDrawerHeaderClassName,
  sideDrawerSwitchItemClassName,
} from '@/components/drawer-layout'
import { Button } from '@/components/ui/button'
import { Checkbox } from '@/components/ui/checkbox'
import {
  Collapsible,
  CollapsibleContent,
  CollapsibleTrigger,
} from '@/components/ui/collapsible'
import {
  Form,
  FormControl,
  FormDescription,
  FormField,
  FormItem,
  FormLabel,
  FormMessage,
} from '@/components/ui/form'
import { Input } from '@/components/ui/input'
import {
  Sheet,
  SheetClose,
  SheetContent,
  SheetDescription,
  SheetFooter,
  SheetHeader,
  SheetTitle,
} from '@/components/ui/sheet'
import { Switch } from '@/components/ui/switch'
import { Textarea } from '@/components/ui/textarea'
import { getGroupStatus } from '@/features/channel-monitors/api'
import {
  getSubscriptionSettings,
  subscriptionSettingsKey,
} from '@/features/subscriptions/api'
import { useModelLeaderboards } from '@/hooks/use-model-leaderboards'
import { toContentLocale } from '@/i18n/languages'
import { getUserModels, getUserGroups } from '@/lib/api'
import { getCurrencyDisplay, getCurrencyLabel } from '@/lib/currency'
import { sortModelsByRank } from '@/lib/model-sort'
import { cn } from '@/lib/utils'
import { useAuthStore } from '@/stores/auth-store'

import { createApiKey, updateApiKey, getApiKey } from '../api'
import { ERROR_MESSAGES, SUCCESS_MESSAGES } from '../constants'
import {
  getApiKeyFormSchema,
  type ApiKeyFormValues,
  getApiKeyFormDefaultValues,
  transformFormDataToPayload,
  transformApiKeyToFormDefaults,
} from '../lib'
import type { ApiKey } from '../types'
import { ApiKeyModelPicker } from './api-key-model-picker'
import {
  ApiKeyRoutingGroupsField,
  type ApiKeyRoutingGroupOption,
} from './api-key-routing-groups-field'
import { useApiKeys } from './api-keys-provider'

type ApiKeyMutateDrawerProps = {
  open: boolean
  onOpenChange: (open: boolean) => void
  currentRow?: ApiKey
}

export function ApiKeysMutateDrawer({
  open,
  onOpenChange,
  currentRow,
}: ApiKeyMutateDrawerProps) {
  const { t, i18n } = useTranslation()
  const isUpdate = !!currentRow
  const { triggerRefresh } = useApiKeys()
  const userId = useAuthStore((state) => state.auth.user?.id)
  const accountGroup = useAuthStore((state) => state.auth.user?.group ?? '')
  const contentLocale = toContentLocale(i18n.resolvedLanguage || i18n.language)
  const [isSubmitting, setIsSubmitting] = useState(false)
  const [advancedOpen, setAdvancedOpen] = useState(false)

  // Fetch groups
  const { data: groupsData } = useQuery({
    queryKey: ['user-groups', userId, contentLocale],
    queryFn: () => getUserGroups(contentLocale),
    enabled: open,
    staleTime: 0,
  })

  const settings = useQuery({
    queryKey: subscriptionSettingsKey,
    queryFn: getSubscriptionSettings,
    enabled: open,
    staleTime: 0,
  })
  const allowMixedGroups = settings.data?.allow_mixed_groups === true
  const groupsRaw = groupsData?.data
  const status = useQuery({
    queryKey: ['group-status', userId],
    queryFn: getGroupStatus,
    enabled: open,
    refetchOnWindowFocus: false,
  })
  const groups = useMemo<ApiKeyRoutingGroupOption[]>(() => {
    const monitors = new Map(
      status.data
        ?.filter((monitor) => monitor.can_test)
        .map((monitor) => [monitor.pricing_group, monitor])
    )
    return Object.entries(groupsRaw ?? {})
      .filter(([key]) => key !== 'auto')
      .sort(
        ([, left], [, right]) =>
          (left.order ?? Number.MAX_SAFE_INTEGER) -
          (right.order ?? Number.MAX_SAFE_INTEGER)
      )
      .map(([key, info]) => ({
        value: key,
        label: info.desc || key,
        tags: info.tags,
        groupType: info.group_type,
        remark: info.remark || undefined,
        ratio: info.ratio,
        monitor: monitors.get(key),
        recentResults: monitors.get(key)?.recent_results,
      }))
  }, [groupsRaw, status.data])
  const defaultGroup = useMemo(
    () =>
      groups.find((group) => group.value === accountGroup)?.value ??
      groups[0]?.value ??
      '',
    [accountGroup, groups]
  )
  const schema = getApiKeyFormSchema(t, {
    groups: groupsRaw ?? {},
    allowMixedGroups,
  })

  const form = useForm<ApiKeyFormValues>({
    resolver: zodResolver(schema),
    defaultValues: getApiKeyFormDefaultValues(),
  })

  // Load existing data when updating
  useEffect(() => {
    if (open && isUpdate && currentRow) {
      void getApiKey(currentRow.id).then((result) => {
        if (result.success && result.data) {
          form.reset(transformApiKeyToFormDefaults(result.data, defaultGroup))
        }
      })
    } else if (open && !isUpdate) {
      form.reset(getApiKeyFormDefaultValues())
    }
  }, [open, isUpdate, currentRow, form, defaultGroup])

  const onSubmit = async (data: ApiKeyFormValues) => {
    setIsSubmitting(true)
    try {
      const basePayload = transformFormDataToPayload(data)

      const result = currentRow
        ? await updateApiKey({ ...basePayload, id: currentRow.id })
        : await createApiKey(basePayload)
      if (!result.success) {
        const error = isUpdate
          ? ERROR_MESSAGES.UPDATE_FAILED
          : ERROR_MESSAGES.CREATE_FAILED
        toast.error(result.message || t(error))
        return
      }
      toast.success(
        t(
          isUpdate
            ? SUCCESS_MESSAGES.API_KEY_UPDATED
            : SUCCESS_MESSAGES.API_KEY_CREATED
        )
      )
      onOpenChange(false)
      triggerRefresh()
    } catch {
      toast.error(t(ERROR_MESSAGES.UNEXPECTED))
    } finally {
      setIsSubmitting(false)
    }
  }

  const onInvalid: SubmitErrorHandler<ApiKeyFormValues> = (errors) => {
    const groupErrorMessage = errors.group_candidates?.message
    if (groupErrorMessage) {
      toast.error(t(String(groupErrorMessage)))
      return
    }

    toast.error(t('Please fix the highlighted fields before saving'))
  }

  const handleSetExpiry = (months: number, days: number, hours: number) => {
    if (months === 0 && days === 0 && hours === 0) {
      form.setValue('expired_time', undefined)
      return
    }

    const now = new Date()
    now.setMonth(now.getMonth() + months)
    now.setDate(now.getDate() + days)
    now.setHours(now.getHours() + hours)

    form.setValue('expired_time', now)
  }

  const { meta: currencyMeta } = getCurrencyDisplay()
  const currencyLabel = getCurrencyLabel()
  const tokensOnly = currencyMeta.kind === 'tokens'
  const quotaLabel = t('Quota ({{currency}})', { currency: currencyLabel })
  const quotaPlaceholder = tokensOnly
    ? t('Enter quota in tokens')
    : t('Enter quota in {{currency}}', { currency: currencyLabel })
  const selectedGroups = form.watch('group_candidates')
  const selectedModelLimits = form.watch('model_limits')
  const { data: leaderboards } = useModelLeaderboards(open)
  const recommendedModels = leaderboards?.recommended_models
  const recommendedModelSet = useMemo(
    () => new Set(recommendedModels),
    [recommendedModels]
  )
  const { modelsByGroup, models, isLoadingModels, modelCatalogFailed } =
    useQueries({
      queries: selectedGroups.map((group) => ({
        queryKey: ['user-models', userId, group],
        queryFn: () => getUserModels(group),
        enabled: open,
        staleTime: 0,
      })),
      combine: (queries) => {
        const modelsByGroup: Record<string, string[]> = {}
        const union = new Set<string>()
        for (const [index, query] of queries.entries()) {
          const groupModels = query.data?.data ?? []
          modelsByGroup[selectedGroups[index]] = groupModels
          for (const model of groupModels) union.add(model)
        }
        return {
          modelsByGroup,
          models: [...union],
          isLoadingModels: queries.some((query) => query.isPending),
          modelCatalogFailed: queries.some(
            (query) => query.isError || query.data?.success === false
          ),
        }
      },
    })
  const rankedModels = useMemo(
    () => sortModelsByRank(models, recommendedModels ?? [], (model) => model),
    [models, recommendedModels]
  )
  useEffect(() => {
    if (
      !open ||
      selectedModelLimits === null ||
      isLoadingModels ||
      modelCatalogFailed
    ) {
      return
    }
    const available = new Set(models)
    const retained = selectedModelLimits.filter((model) => available.has(model))
    if (retained.length !== selectedModelLimits.length) {
      form.setValue('model_limits', retained, { shouldValidate: true })
    }
  }, [
    form,
    open,
    models,
    selectedModelLimits,
    isLoadingModels,
    modelCatalogFailed,
  ])
  const unlimitedQuota = form.watch('unlimited_quota')

  const handleGroupSelectionChange = (value: string[]) => {
    form.setValue('cross_group_retry', value.length > 1, {
      shouldDirty: true,
    })
  }

  return (
    <Sheet
      open={open}
      onOpenChange={(v) => {
        onOpenChange(v)
        if (!v) {
          form.reset()
        }
      }}
    >
      <SheetContent
        className={sideDrawerContentClassName('max-w-none sm:!max-w-[620px]')}
      >
        <SheetHeader className={sideDrawerHeaderClassName()}>
          <SheetTitle>
            {isUpdate ? t('Update API Key') : t('Create API Key')}
          </SheetTitle>
          <SheetDescription>
            {isUpdate
              ? t('Update the API key by providing necessary info.')
              : t('Add a new API key by providing necessary info.')}
          </SheetDescription>
        </SheetHeader>
        <Form {...form}>
          <form
            id='api-key-form'
            onSubmit={form.handleSubmit(onSubmit, onInvalid)}
            className={sideDrawerFormClassName('gap-5')}
          >
            <SideDrawerSection>
              <SideDrawerSectionHeader
                title={t('Basic Information')}
                description={t('Set API key basic information')}
                icon={<KeyRound className='size-4' />}
                iconTone='info'
              />
              <FormField
                control={form.control}
                name='name'
                render={({ field }) => (
                  <FormItem>
                    <FormLabel>{t('Name')}</FormLabel>
                    <FormControl>
                      <Input {...field} placeholder={t('Enter a name')} />
                    </FormControl>
                    <FormMessage />
                  </FormItem>
                )}
              />

              <FormField
                control={form.control}
                name='expired_time'
                render={({ field }) => (
                  <FormItem>
                    <FormLabel>{t('Expiration Time')}</FormLabel>
                    <div className='grid gap-2 sm:grid-cols-[minmax(0,1fr)_auto] sm:items-center'>
                      <FormControl>
                        <DateTimePicker
                          value={field.value}
                          onChange={field.onChange}
                          placeholder={t('Never expires')}
                          className='min-w-0 [&_input[type=time]]:w-24 sm:[&_input[type=time]]:w-32'
                        />
                      </FormControl>
                      <div className='grid grid-cols-4 gap-2 sm:flex'>
                        <Button
                          type='button'
                          variant='outline'
                          size='sm'
                          className='px-2 text-xs sm:px-3 sm:text-sm'
                          onClick={() => handleSetExpiry(0, 0, 0)}
                        >
                          {t('Never')}
                        </Button>
                        <Button
                          type='button'
                          variant='outline'
                          size='sm'
                          className='px-2 text-xs sm:px-3 sm:text-sm'
                          onClick={() => handleSetExpiry(1, 0, 0)}
                        >
                          {t('1 Month')}
                        </Button>
                        <Button
                          type='button'
                          variant='outline'
                          size='sm'
                          className='px-2 text-xs sm:px-3 sm:text-sm'
                          onClick={() => handleSetExpiry(0, 1, 0)}
                        >
                          {t('1 Day')}
                        </Button>
                        <Button
                          type='button'
                          variant='outline'
                          size='sm'
                          className='px-2 text-xs sm:px-3 sm:text-sm'
                          onClick={() => handleSetExpiry(0, 0, 1)}
                        >
                          {t('1 Hour')}
                        </Button>
                      </div>
                    </div>
                    <FormMessage />
                  </FormItem>
                )}
              />
            </SideDrawerSection>

            <SideDrawerSection>
              <SideDrawerSectionHeader
                title={t('Group selection')}
                description={t(
                  'Drag groups to set their priority. Retryable failures move to the next group that supports the model.'
                )}
                icon={<Route className='size-4' />}
                iconTone='info'
              />
              {settings.isError && (
                <p className='text-destructive text-xs' role='alert'>
                  {t('Failed to load subscription settings')}
                </p>
              )}
              {groups.some((group) => group.groupType === 'subscription') &&
                settings.data && (
                  <p className='text-muted-foreground text-xs'>
                    {allowMixedGroups
                      ? t(
                          'Subscription groups use plan quota. Regular groups charge your wallet, including on retries.'
                        )
                      : t(
                          'Subscription and regular groups cannot be combined on one API key.'
                        )}
                  </p>
                )}
              {status.isError && (
                <p className='text-destructive text-xs' role='status'>
                  {t('Failed to load group status')}
                </p>
              )}
              <FormField
                control={form.control}
                name='group_candidates'
                render={({ field }) => (
                  <FormItem>
                    <FormControl>
                      <ApiKeyRoutingGroupsField
                        placeholder={t(
                          'Add one or more groups to retry in order'
                        )}
                        options={groups}
                        allowMixedGroups={allowMixedGroups}
                        disabled={!settings.data}
                        value={field.value}
                        modelsByGroup={modelsByGroup}
                        onValueChange={(value) => {
                          field.onChange(value)
                          handleGroupSelectionChange(value)
                        }}
                      />
                    </FormControl>
                    <FormMessage />
                  </FormItem>
                )}
              />
            </SideDrawerSection>

            <SideDrawerSection>
              <FormField
                control={form.control}
                name='model_limits'
                render={({ field }) => (
                  <FormItem>
                    <div className='flex items-center justify-between gap-3'>
                      <SideDrawerSectionHeader
                        title={t('Model list')}
                        description={t(
                          'Models from all selected groups are included by default. Choose which models this key can use.'
                        )}
                        icon={<ListChecks className='size-4' />}
                        iconTone='info'
                      />
                      <label className='flex shrink-0 items-center gap-2 text-sm'>
                        <Checkbox
                          checked={field.value === null}
                          disabled={selectedGroups.length === 0}
                          indeterminate={Boolean(field.value?.length)}
                          onCheckedChange={(checked) =>
                            field.onChange(checked ? null : [])
                          }
                        />
                        {t('Select all')}
                      </label>
                    </div>
                    <FormControl>
                      <ApiKeyModelPicker
                        models={rankedModels}
                        recommended={recommendedModelSet}
                        selected={field.value ?? models}
                        onChange={(next) =>
                          field.onChange(
                            next.length > 0 && next.length === models.length
                              ? null
                              : next
                          )
                        }
                        disabled={
                          isLoadingModels ||
                          modelCatalogFailed ||
                          !models.length
                        }
                      />
                    </FormControl>
                    {isLoadingModels && (
                      <FormDescription>{t('Loading')}</FormDescription>
                    )}
                    {modelCatalogFailed && (
                      <FormDescription>
                        {t('Failed to fetch models')}
                      </FormDescription>
                    )}
                    {!isLoadingModels &&
                      !modelCatalogFailed &&
                      !models.length && (
                        <FormDescription>
                          {selectedGroups.length
                            ? t('No available models')
                            : t('Select a group')}
                        </FormDescription>
                      )}
                    <FormMessage />
                  </FormItem>
                )}
              />
            </SideDrawerSection>

            <SideDrawerSection>
              <SideDrawerSectionHeader
                title={t('Quota Settings')}
                icon={<WalletCards className='size-4' />}
                iconTone='success'
              />
              {!unlimitedQuota && (
                <FormField
                  control={form.control}
                  name='remain_quota_dollars'
                  render={({ field }) => (
                    <FormItem>
                      <FormLabel>{quotaLabel}</FormLabel>
                      <FormControl>
                        <Input
                          {...field}
                          type='number'
                          step={tokensOnly ? 1 : 0.01}
                          placeholder={quotaPlaceholder}
                          onChange={(e) =>
                            field.onChange(
                              Number.parseFloat(e.target.value) || 0
                            )
                          }
                        />
                      </FormControl>
                      <FormDescription>
                        {tokensOnly
                          ? t('Enter the quota amount in tokens')
                          : t('Enter the quota amount in {{currency}}', {
                              currency: currencyLabel,
                            })}
                      </FormDescription>
                      <FormMessage />
                    </FormItem>
                  )}
                />
              )}

              <FormField
                control={form.control}
                name='unlimited_quota'
                render={({ field }) => (
                  <FormItem className={sideDrawerSwitchItemClassName()}>
                    <div className='flex flex-col gap-0.5'>
                      <FormLabel className='text-sm'>
                        {t('Unlimited Quota')}
                      </FormLabel>
                      <FormDescription className='text-xs'>
                        {t('Enable unlimited quota for this API key')}
                      </FormDescription>
                    </div>
                    <FormControl>
                      <Switch
                        checked={field.value}
                        onCheckedChange={field.onChange}
                      />
                    </FormControl>
                  </FormItem>
                )}
              />
            </SideDrawerSection>

            <Collapsible open={advancedOpen} onOpenChange={setAdvancedOpen}>
              <SideDrawerSection>
                <CollapsibleTrigger
                  render={
                    <button
                      type='button'
                      className='hover:bg-muted/40 flex w-full items-center gap-3 rounded-md py-1.5 text-left transition-colors'
                    />
                  }
                >
                  <SideDrawerSectionHeader
                    className='flex-1'
                    title={t('Advanced Settings')}
                    description={t('Set API key access restrictions')}
                    icon={<Settings2 className='size-4' />}
                  />
                  <ChevronDown
                    className={cn(
                      'text-muted-foreground size-4 shrink-0 transition-transform',
                      advancedOpen && 'rotate-180'
                    )}
                  />
                </CollapsibleTrigger>
                <CollapsibleContent>
                  <div className='flex flex-col gap-4 pt-2'>
                    <FormField
                      control={form.control}
                      name='allow_ips'
                      render={({ field }) => (
                        <FormItem>
                          <FormLabel>
                            {t('IP Whitelist (supports CIDR)')}
                          </FormLabel>
                          <FormControl>
                            <Textarea
                              {...field}
                              className='min-h-20 resize-none'
                              placeholder={t(
                                'One IP per line (empty for no restriction)'
                              )}
                              rows={3}
                            />
                          </FormControl>
                          <FormDescription>
                            {t(
                              'Do not over-trust this feature. IP may be spoofed. Please use with nginx, CDN and other gateways.'
                            )}
                          </FormDescription>
                          <FormMessage />
                        </FormItem>
                      )}
                    />
                  </div>
                </CollapsibleContent>
              </SideDrawerSection>
            </Collapsible>
          </form>
        </Form>
        <SheetFooter className={sideDrawerFooterClassName()}>
          <SheetClose
            render={<Button variant='outline' className='w-full sm:w-auto' />}
          >
            {t('Close')}
          </SheetClose>
          <Button
            type='submit'
            form='api-key-form'
            disabled={
              isSubmitting ||
              !settings.data ||
              (selectedModelLimits !== null &&
                (isLoadingModels || modelCatalogFailed))
            }
            className='w-full sm:w-auto'
          >
            {isSubmitting ? t('Saving...') : t('Save changes')}
          </Button>
        </SheetFooter>
      </SheetContent>
    </Sheet>
  )
}
