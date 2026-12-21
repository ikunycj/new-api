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
import {
  AlertCircleIcon,
  ArrowDown01Icon,
  ArrowUpRight01Icon,
  InformationCircleIcon,
  ReloadIcon,
} from '@hugeicons/core-free-icons'
import { HugeiconsIcon } from '@hugeicons/react'
import { skipToken, useQuery } from '@tanstack/react-query'
import type { TFunction } from 'i18next'
import { KeyRound, Layers } from 'lucide-react'
import { useEffect, useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'

import ccSwitchLogo from '@/assets/home/cc-switch-logo.png'
import { Dialog } from '@/components/dialog'
import {
  Alert,
  AlertAction,
  AlertDescription,
  AlertTitle,
} from '@/components/ui/alert'
import {
  AlertDialog,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
} from '@/components/ui/alert-dialog'
import { Button, buttonVariants } from '@/components/ui/button'
import {
  Collapsible,
  CollapsibleContent,
  CollapsibleTrigger,
} from '@/components/ui/collapsible'
import {
  Field,
  FieldError,
  FieldGroup,
  FieldLabel,
} from '@/components/ui/field'
import { Input } from '@/components/ui/input'
import { Skeleton } from '@/components/ui/skeleton'
import { Spinner } from '@/components/ui/spinner'
import { TourComplete } from '@/features/onboarding/tour-tip'
import { useStatus } from '@/hooks/use-status'
import { useSystemConfigStore } from '@/stores/system-config-store'

import { authorizeCCSwitchUsage, type ApiKeyModelsResult } from '../../api'
import { useApiKeyModelCatalog } from '../../hooks/use-api-key-model-catalog'
import { useAvailableApiKeys } from '../../hooks/use-available-api-keys'
import {
  buildCCSwitchImportUrl,
  getCCSwitchUsageBaseUrl,
  resolveCCSwitchDefaultName,
} from '../../lib/cc-switch-import'
import { selectSuggestedModel } from '../../lib/cc-switch-model-selection'
import {
  CC_SWITCH_APPS,
  type CCSwitchApp,
  type CCSwitchModelField,
} from '../../lib/model-catalog'
import type { ApiKey } from '../../types'
import { ApiKeyCombobox } from '../api-key-combobox'
import {
  ApiKeyModelCombobox,
  type ApiKeyModelSelectionSource,
} from '../api-key-model-combobox'
import { useApiKeys } from '../api-keys-provider'
import { QuickConnectActions } from '../quick-connect-actions'
import { QuickConnectClients } from '../quick-connect-clients'

const CCSWITCH_WEBSITE = 'https://ccswitch.io/'

type ModelSelection = {
  source: ApiKeyModelSelectionSource
  value: string
}

type AppDraft = {
  models: Partial<Record<CCSwitchModelField, ModelSelection>>
  name: string
}

type CCSwitchDialogProps = {
  tour?: { finish: () => void; busy: boolean } | null
  apiBaseUrl: string
  apiKey: ApiKey | null
  onOpenChange: (open: boolean) => void
  open: boolean
  serverAddress: string
}

function getModelFieldLabel(t: TFunction, field: CCSwitchModelField): string {
  switch (field) {
    case 'model':
      return t('Default model')
    case 'haikuModel':
      return t('Haiku Model')
    case 'sonnetModel':
      return t('Sonnet Model')
    case 'opusModel':
      return t('Opus Model')
  }
}

export function CCSwitchDialog(props: CCSwitchDialogProps) {
  const resetKey = `${props.apiKey?.id ?? 'none'}:${props.apiKey?.name ?? 'unnamed'}:${props.open ? 'open' : 'closed'}`
  return <CCSwitchDialogContent key={resetKey} {...props} />
}

function CCSwitchDialogContent(props: CCSwitchDialogProps) {
  const { t } = useTranslation()
  const { status } = useStatus()
  const defaultModelOrder = useSystemConfigStore(
    (state) => state.config.defaultModelOrder
  )
  const isSystemConfigLoading = useSystemConfigStore((state) => state.loading)
  const [app, setApp] = useState<CCSwitchApp>('claude')
  const [drafts, setDrafts] = useState<Partial<Record<CCSwitchApp, AppDraft>>>(
    {}
  )
  const [launchState, setLaunchState] = useState<'idle' | 'opening' | 'help'>(
    'idle'
  )
  const [primaryModelError, setPrimaryModelError] = useState(false)
  const primaryModelRef = useRef<HTMLInputElement>(null)
  const launchCleanupRef = useRef<() => void>(() => {})
  const normalizedServerAddress = props.serverAddress.trim().replace(/\/+$/, '')
  const { resolvedKeys, loadingKeys, resolveRealKey } = useApiKeys()
  const [apiKey, setApiKey] = useState(props.apiKey)
  const { availableApiKeys, apiKeysQuery } = useAvailableApiKeys(
    props.open,
    apiKey
  )
  const tokenId = apiKey?.id
  const tokenKey = tokenId ? (resolvedKeys[tokenId] ?? '') : ''
  const loadingKey = Boolean(tokenId && loadingKeys[tokenId])
  const isConfigurationReady = Boolean(tokenKey && normalizedServerAddress)
  const supportsUsageQuery = Boolean(
    getCCSwitchUsageBaseUrl(normalizedServerAddress)
  )
  const usageTokenId =
    props.open && isConfigurationReady && supportsUsageQuery
      ? tokenId
      : undefined
  const usageAuthorization = useQuery({
    queryKey: ['cc-switch-usage-authorization', usageTokenId],
    queryFn: usageTokenId
      ? ({ signal }) => authorizeCCSwitchUsage(usageTokenId, signal)
      : skipToken,
    enabled: false,
    // Keep the credential in memory for this open dialog only.
    gcTime: 0,
    staleTime: Infinity,
    retry: false,
  })
  const launching = launchState === 'opening' || usageAuthorization.isFetching
  const modelsQuery = useApiKeyModelCatalog({
    apiBaseUrl: props.apiBaseUrl,
    apiKey,
    enabled: props.open && isConfigurationReady,
    tokenKey,
  })
  const currentConfig = CC_SWITCH_APPS[app]
  const [primaryField, ...optionalFields] = currentConfig.modelFields
  const defaultNames: Partial<Record<CCSwitchApp, string>> = {
    claude: t('My Claude'),
    codex: t('My Codex'),
    gemini: t('My Gemini'),
  }
  const currentDefaultName = resolveCCSwitchDefaultName(
    apiKey?.name,
    defaultNames[app] ?? currentConfig.label
  )
  const currentDraft = drafts[app] ?? { name: currentDefaultName, models: {} }
  const primarySelection = currentDraft.models.model
  const primaryModelValue = primarySelection?.value.trim() ?? ''
  const modelsCount = modelsQuery.data?.success
    ? modelsQuery.data.models.length
    : null
  const modelsFailure: Extract<ApiKeyModelsResult, { success: false }> | null =
    modelsQuery.data?.success === false ? modelsQuery.data : null

  useEffect(() => {
    if (!props.open || isSystemConfigLoading || !modelsQuery.data?.success) {
      return
    }
    if (primaryModelValue) return

    const suggestedModel = selectSuggestedModel(
      modelsQuery.data,
      app,
      defaultModelOrder
    )
    if (!suggestedModel) return

    setDrafts((current) => ({
      ...current,
      [app]: {
        name: current[app]?.name ?? currentDefaultName,
        models: {
          ...current[app]?.models,
          model: { source: 'catalog', value: suggestedModel },
        },
      },
    }))
  }, [
    app,
    currentDefaultName,
    defaultModelOrder,
    isSystemConfigLoading,
    modelsQuery.data,
    primaryModelValue,
    props.open,
  ])

  useEffect(() => {
    return () => launchCleanupRef.current()
  }, [])

  const updateName = (name: string) => {
    setDrafts((current) => ({
      ...current,
      [app]: { models: current[app]?.models ?? {}, name },
    }))
  }

  const updateModel = (
    field: CCSwitchModelField,
    value: string,
    source: ApiKeyModelSelectionSource
  ) => {
    setDrafts((current) => ({
      ...current,
      [app]: {
        name: current[app]?.name ?? currentDefaultName,
        models: {
          ...current[app]?.models,
          [field]: { source, value },
        },
      },
    }))
    if (field === 'model' && value.trim()) setPrimaryModelError(false)
  }

  const handleAppChange = (nextApp: CCSwitchApp) => {
    setPrimaryModelError(false)
    setApp(nextApp)
  }

  const models = Object.fromEntries(
    Object.entries(currentDraft.models)
      .map(([field, selection]) => [field, selection?.value.trim() ?? ''])
      .filter(([, value]) => value)
  )

  const validateModel = () => {
    if (primaryModelValue) return true
    setPrimaryModelError(true)
    requestAnimationFrame(() => primaryModelRef.current?.focus())
    return false
  }

  const handleSubmit = async () => {
    if (!isConfigurationReady || launching || !validateModel()) return
    let authorization = usageAuthorization.data
    if (supportsUsageQuery && !authorization) {
      const result = await usageAuthorization.refetch()
      if (!result.isSuccess) return
      authorization = result.data
    }
    const url = buildCCSwitchImportUrl({
      app,
      apiKey: tokenKey,
      models,
      name: currentDraft.name.trim() || currentDefaultName,
      serverAddress: normalizedServerAddress,
      logoUrl: status?.logo,
      usageAuthorization: authorization,
    })

    setLaunchState('opening')

    const cleanup = () => {
      window.clearTimeout(timerId)
      window.removeEventListener('blur', finishLaunch)
      window.removeEventListener('pagehide', finishLaunch)
      document.removeEventListener('visibilitychange', handleVisibilityChange)
      launchCleanupRef.current = () => {}
    }
    const finishLaunch = () => {
      cleanup()
      setLaunchState('idle')
    }
    const handleVisibilityChange = () => {
      if (document.hidden) finishLaunch()
    }
    // Browsers expose focus changes, but no confirmation from the protocol handler.
    const timerId = window.setTimeout(() => {
      cleanup()
      setLaunchState('help')
    }, 2000)
    launchCleanupRef.current = cleanup
    window.addEventListener('blur', finishLaunch)
    window.addEventListener('pagehide', finishLaunch)
    document.addEventListener('visibilitychange', handleVisibilityChange)

    const link = document.createElement('a')
    link.href = url
    link.rel = 'noreferrer'
    link.style.display = 'none'
    document.body.appendChild(link)
    try {
      link.click()
    } catch {
      cleanup()
      setLaunchState('help')
    } finally {
      link.remove()
    }
  }

  const renderModelField = (field: {
    key: CCSwitchModelField
    required: boolean
  }) => {
    const selection = currentDraft.models[field.key]
    const isPrimaryInvalid = field.key === 'model' && primaryModelError
    const fieldId = `cc-switch-${app}-${field.key}`
    const errorId = `${fieldId}-error`

    return (
      <Field key={`${app}-${field.key}`} data-invalid={isPrimaryInvalid}>
        <FieldLabel htmlFor={fieldId}>
          {getModelFieldLabel(t, field.key)}
        </FieldLabel>
        <ApiKeyModelCombobox
          app={app}
          describedBy={isPrimaryInvalid ? errorId : undefined}
          disabled={launching || !normalizedServerAddress}
          field={field.key}
          id={fieldId}
          inputRef={field.key === 'model' ? primaryModelRef : undefined}
          invalid={isPrimaryInvalid}
          isFetching={modelsQuery.isFetching}
          isPending={modelsQuery.isPending}
          modelsResult={modelsQuery.data}
          source={selection?.source ?? 'custom'}
          value={selection?.value ?? ''}
          onRetry={() => void modelsQuery.refetch()}
          required={field.required}
          onValueChange={(value, source) =>
            updateModel(field.key, value, source)
          }
        />
        {isPrimaryInvalid ? (
          <FieldError id={errorId}>
            {t('Please select a primary model')}
          </FieldError>
        ) : null}
      </Field>
    )
  }

  return (
    <Dialog
      open={props.open}
      onOpenChange={props.onOpenChange}
      title={t('Quick connect')}
      titleClassName='text-xl font-semibold'
      contentClassName='sm:max-w-[38.5rem] sm:px-7 [&>div.overflow-y-auto]:max-h-none [&>[data-slot=dialog-close]]:top-4 [&>[data-slot=dialog-close]]:end-4'
      bodyClassName='space-y-5'
    >
      {props.tour && <TourComplete {...props.tour} />}
      <ApiKeyCombobox
        id='quick-connect-key'
        apiKeys={availableApiKeys}
        value={apiKey ?? undefined}
        disabled={launching}
        onValueChange={(nextKey) => {
          if (nextKey.id === tokenId) return
          setApiKey(nextKey)
          setDrafts({})
          setPrimaryModelError(false)
          void resolveRealKey(nextKey.id)
        }}
      >
        <span className='sr-only'>{t('Select API Key')}</span>
        <KeyRound aria-hidden className='size-4 shrink-0' />
        <span className='flex min-w-0 flex-col text-start min-[380px]:flex-row min-[380px]:items-center min-[380px]:gap-2'>
          <span className='truncate font-medium'>
            {apiKey?.name || t('API Key')}
          </span>
          {apiKey?.key && (
            <span className='text-muted-foreground shrink-0 text-xs sm:text-sm'>
              sk-••••{apiKey.key.slice(-4)}
            </span>
          )}
        </span>
        <span
          className='text-muted-foreground ms-auto flex shrink-0 items-center gap-1.5 text-xs sm:text-sm'
          aria-live='polite'
        >
          {loadingKey || (modelsQuery.isPending && isConfigurationReady) ? (
            <Skeleton className='h-5 w-20' />
          ) : null}
          {modelsCount !== null && (
            <>
              <Layers aria-hidden className='size-4' />
              {t('{{count}} available models', { count: modelsCount })}
            </>
          )}
          {modelsQuery.isFetching && !modelsQuery.isPending ? (
            <Spinner aria-label={t('Loading')} />
          ) : null}
        </span>
      </ApiKeyCombobox>
      {(apiKeysQuery.isError || apiKeysQuery.data?.success === false) && (
        <Alert variant='destructive'>
          <HugeiconsIcon icon={AlertCircleIcon} aria-hidden='true' />
          <AlertTitle>{t('Failed to load API keys')}</AlertTitle>
          <AlertAction>
            <Button
              variant='ghost'
              size='sm'
              disabled={apiKeysQuery.isFetching}
              onClick={() => void apiKeysQuery.refetch()}
            >
              {t('Retry')}
            </Button>
          </AlertAction>
        </Alert>
      )}

      {!isConfigurationReady && !loadingKey ? (
        <Alert variant='destructive'>
          <HugeiconsIcon icon={AlertCircleIcon} aria-hidden='true' />
          <AlertTitle>{t('CC Switch import unavailable')}</AlertTitle>
          <AlertDescription>
            {t('The API key or server address is missing.')}
          </AlertDescription>
          {tokenId && !tokenKey && (
            <AlertAction>
              <Button
                size='sm'
                variant='ghost'
                onClick={() => void resolveRealKey(tokenId)}
              >
                {t('Retry')}
              </Button>
            </AlertAction>
          )}
        </Alert>
      ) : null}

      {modelsFailure ? (
        <Alert variant='destructive'>
          <HugeiconsIcon icon={AlertCircleIcon} aria-hidden='true' />
          <AlertTitle>{t('Failed to fetch models')}</AlertTitle>
          <AlertDescription>
            {modelsFailure.message || t('Please retry the model request.')}
          </AlertDescription>
          <AlertAction>
            <Button
              variant='ghost'
              size='icon-sm'
              aria-label={t('Retry')}
              disabled={modelsQuery.isFetching}
              onClick={() => void modelsQuery.refetch()}
            >
              {modelsQuery.isFetching ? (
                <Spinner aria-label={t('Loading')} />
              ) : (
                <HugeiconsIcon icon={ReloadIcon} aria-hidden='true' />
              )}
            </Button>
          </AlertAction>
        </Alert>
      ) : null}

      {modelsCount === 0 ? (
        <Alert>
          <HugeiconsIcon icon={InformationCircleIcon} aria-hidden='true' />
          <AlertTitle>{t('No available models')}</AlertTitle>
          <AlertDescription>
            {t('No available models were returned for this API key.')}
          </AlertDescription>
        </Alert>
      ) : null}

      <FieldGroup className='gap-4 [&_[data-slot=input-group]]:h-10'>
        <QuickConnectClients
          app={app}
          onChange={handleAppChange}
          disabled={launching}
        />

        <Field data-disabled={launching}>
          <FieldLabel htmlFor={`cc-switch-${app}-name`}>
            {t('Configuration name')}
          </FieldLabel>
          <Input
            className='h-10'
            id={`cc-switch-${app}-name`}
            disabled={launching}
            placeholder={currentDefaultName}
            value={currentDraft.name}
            onChange={(event) => updateName(event.target.value)}
          />
        </Field>

        {renderModelField(primaryField)}

        {optionalFields.length > 0 ? (
          <Collapsible className='border-border border-t pt-2'>
            <CollapsibleTrigger
              disabled={launching}
              render={
                <Button variant='ghost' size='sm' className='group -ml-2' />
              }
            >
              <HugeiconsIcon
                icon={ArrowDown01Icon}
                data-icon='inline-start'
                className='group-data-[panel-open]:rotate-180'
                aria-hidden='true'
              />
              {t('Claude model mapping')}
              <span className='text-muted-foreground font-normal'>
                ({t('Optional')})
              </span>
            </CollapsibleTrigger>
            <CollapsibleContent className='pt-3'>
              <FieldGroup>{optionalFields.map(renderModelField)}</FieldGroup>
            </CollapsibleContent>
          </Collapsible>
        ) : null}
      </FieldGroup>

      <div className='space-y-2'>
        {usageAuthorization.isError && (
          <Alert variant='destructive'>
            <HugeiconsIcon icon={AlertCircleIcon} aria-hidden='true' />
            <AlertTitle>
              {t('Failed to prepare the CC Switch usage query')}
            </AlertTitle>
          </Alert>
        )}
        {isConfigurationReady && !supportsUsageQuery && (
          <Alert>
            <HugeiconsIcon icon={InformationCircleIcon} aria-hidden='true' />
            <AlertTitle>
              {t('CC Switch usage queries require an HTTPS server address')}
            </AlertTitle>
          </Alert>
        )}
        <Button
          className='hover:bg-primary/90 h-auto min-h-11 w-full gap-2 py-2 text-[0.9375rem] font-semibold whitespace-normal'
          onClick={() => void handleSubmit()}
          disabled={launching || !isConfigurationReady}
        >
          {launching ? (
            <Spinner aria-label={t('Loading')} />
          ) : (
            <img
              src={ccSwitchLogo}
              alt=''
              className='size-5 rounded bg-white p-px'
            />
          )}
          {t('One-click import with CC Switch')}
        </Button>
        <a
          href={CCSWITCH_WEBSITE}
          target='_blank'
          rel='noopener noreferrer'
          className='text-muted-foreground hover:text-primary focus-visible:ring-ring mx-auto flex min-h-6 w-fit items-center gap-1 rounded-sm text-xs underline-offset-4 transition-colors hover:underline focus-visible:ring-2 focus-visible:outline-none'
        >
          {t('Visit the CC Switch website')}
          <HugeiconsIcon
            icon={ArrowUpRight01Icon}
            className='size-3.5'
            aria-hidden='true'
          />
        </a>
      </div>
      <QuickConnectActions
        app={app}
        serverAddress={normalizedServerAddress}
        models={models}
        validateModel={validateModel}
      />

      <AlertDialog
        open={launchState === 'help'}
        onOpenChange={(open) => !open && setLaunchState('idle')}
      >
        <AlertDialogContent>
          <AlertDialogHeader>
            <AlertDialogTitle>{t('CC Switch did not open')}</AlertDialogTitle>
            <AlertDialogDescription>
              {t(
                'CC Switch may not be installed. Download it and try importing again.'
              )}
            </AlertDialogDescription>
          </AlertDialogHeader>
          <AlertDialogFooter>
            <AlertDialogCancel>{t('Close')}</AlertDialogCancel>
            <a
              className={buttonVariants()}
              href={CCSWITCH_WEBSITE}
              target='_blank'
              rel='noopener noreferrer'
            >
              {t('Download from the CC Switch website')}
              <HugeiconsIcon
                icon={ArrowUpRight01Icon}
                data-icon='inline-end'
                aria-hidden='true'
              />
            </a>
          </AlertDialogFooter>
        </AlertDialogContent>
      </AlertDialog>
    </Dialog>
  )
}
