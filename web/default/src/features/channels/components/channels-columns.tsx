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
/* eslint-disable react-refresh/only-export-components */
import { useMutation, useQueryClient } from '@tanstack/react-query'
import type { ColumnDef } from '@tanstack/react-table'
import dayjs from 'dayjs'
import {
  AlertTriangle,
  ChevronDown,
  ChevronRight,
  ListOrdered,
  Shuffle,
  SlidersHorizontal,
} from 'lucide-react'
import { type ReactNode, useMemo } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { GroupBadge } from '@/components/group-badge'
import { StatusBadge, type StatusBadgeProps } from '@/components/status-badge'
import { TruncatedText } from '@/components/truncated-text'
import { Button } from '@/components/ui/button'
import { Checkbox } from '@/components/ui/checkbox'
import {
  Tooltip,
  TooltipContent,
  TooltipProvider,
  TooltipTrigger,
} from '@/components/ui/tooltip'
import { toIntlLocale } from '@/i18n/languages'
import {
  ADMIN_PERMISSION_ACTIONS,
  ADMIN_PERMISSION_RESOURCES,
  hasPermission,
} from '@/lib/admin-permissions'
import { formatTimestampToDate } from '@/lib/format'
import { getLobeIcon } from '@/lib/lobe-icon'
import { cn } from '@/lib/utils'
import { useAuthStore } from '@/stores/auth-store'

import { updateChannel } from '../api'
import { CHANNEL_STATUS_CONFIG, MODEL_FETCHABLE_TYPES } from '../constants'
import {
  formatRelativeTime,
  updateCachedChannelFields,
  formatResponseTime,
  getChannelTypeIcon,
  getChannelTypeLabel,
  getResponseTimeConfig,
  isMultiKeyChannel,
  parseModelsList,
  parseGroupsList,
  parseChannelSettings,
  handleUpdateChannelField,
  isTagAggregateRow,
  type TagRow,
} from '../lib'
import { formatChannelCostCNY } from '../lib/channel-cost'
import { CHANNEL_FORM_DEFAULT_VALUES } from '../lib/channel-form'
import { parseUpstreamUpdateMeta } from '../lib/upstream-update-utils'
import type { Channel } from '../types'
import { useChannels } from './channels-provider'
import { DataTableRowActions } from './data-table-row-actions'
import { DataTableTagRowActions } from './data-table-tag-row-actions'
import { MultiplierSyncButton } from './multiplier-sync-button'
import { NumericSpinnerInput } from './numeric-spinner-input'
import { TestModelEditor } from './test-model-editor'

function parseIonetMeta(otherInfo: string | null | undefined): null | {
  source?: string
  deployment_id?: string
} {
  if (!otherInfo) {
    return null
  }
  try {
    const parsed = JSON.parse(otherInfo)
    if (parsed && typeof parsed === 'object') {
      return parsed
    }
  } catch {
    return null
  }
  return null
}

function ChannelNameDetails({ channel }: { channel: Channel }) {
  const { t } = useTranslation()
  const typeName = t(getChannelTypeLabel(channel.type))
  const isMultiKey = isMultiKeyChannel(channel)
  const multiKeyMode = channel.channel_info?.multi_key_mode ?? 'random'
  const MultiKeyModeIcon = multiKeyMode === 'random' ? Shuffle : ListOrdered
  const multiKeyTooltip =
    multiKeyMode === 'random'
      ? t('Multi-key: Random rotation')
      : t('Multi-key: Polling rotation')

  const ionetMeta = parseIonetMeta(channel.other_info)
  const isIonet = ionetMeta?.source === 'ionet'
  const deploymentId =
    typeof ionetMeta?.deployment_id === 'string'
      ? ionetMeta?.deployment_id
      : undefined

  return (
    <div className='text-muted-foreground flex max-w-full min-w-0 items-center gap-2 text-xs'>
      <span
        className='flex max-w-full shrink-0 items-center gap-1'
        title={typeName}
      >
        <span className='shrink-0' aria-hidden>
          {getLobeIcon(`${getChannelTypeIcon(channel.type)}.Color`, 14)}
        </span>
        <span className='truncate text-xs!'>{typeName}</span>
      </span>
      {channel.remark && (
        <TruncatedText
          text={channel.remark}
          maxWidth='max-w-full'
          className='text-xs! [&>div]:text-xs!'
        />
      )}
      {isMultiKey && (
        <TooltipProvider delay={100}>
          <Tooltip>
            <TooltipTrigger
              render={
                <span className='border-border bg-muted text-primary inline-flex h-5 w-5 shrink-0 items-center justify-center rounded-md border' />
              }
            >
              <MultiKeyModeIcon className='h-3 w-3' />
            </TooltipTrigger>
            <TooltipContent side='top'>{multiKeyTooltip}</TooltipContent>
          </Tooltip>
        </TooltipProvider>
      )}
      {isIonet && (
        <TooltipProvider delay={100}>
          <Tooltip>
            <TooltipTrigger
              render={
                <span
                  className='flex items-center gap-1.5 text-xs font-medium'
                  onClick={(e) => {
                    e.stopPropagation()
                    if (!deploymentId) {
                      return
                    }
                    const targetUrl = `/models/deployments?dFilter=${encodeURIComponent(String(deploymentId))}`
                    window.open(targetUrl, '_blank', 'noopener')
                  }}
                />
              }
            >
              <StatusBadge
                label='IO.NET'
                variant='purple'
                size='sm'
                copyable={false}
              />
            </TooltipTrigger>
            <TooltipContent side='top'>
              <div className='max-w-xs space-y-1'>
                <div className='text-xs'>{t('From IO.NET deployment')}</div>
                {deploymentId && (
                  <div className='text-muted-foreground font-mono text-xs'>
                    {t('Deployment ID')}: {deploymentId}
                  </div>
                )}
                <div className='text-muted-foreground text-xs'>
                  {t('Click to open deployment')}
                </div>
              </div>
            </TooltipContent>
          </Tooltip>
        </TooltipProvider>
      )}
    </div>
  )
}

function getProbeSuccessRateVariant(rate: number): StatusBadgeProps['variant'] {
  if (rate >= 99) return 'success'
  if (rate >= 90) return 'warning'
  return 'danger'
}

function getDisplayPriceMultiplier(channel: Channel): number {
  const multiplier = channel.price_multiplier
  return Number.isFinite(multiplier) && multiplier > 0 ? multiplier : 1
}

function getDisplayTestTime(channel: Channel): number {
  const enrichedTime = channel.last_test_time
  return enrichedTime > 0 ? enrichedTime : channel.test_time
}

/**
 * Upstream update tags (+N / -N) shown on channel name for model-fetchable channels
 */
function UpstreamUpdateTags({ channel }: { channel: Channel }) {
  const { upstream, setCurrentRow } = useChannels()
  if (!MODEL_FETCHABLE_TYPES.has(channel.type)) {
    return null
  }

  const meta = parseUpstreamUpdateMeta(channel.settings)
  if (!meta.enabled) {
    return null
  }

  const addCount = meta.pendingAddModels.length
  const removeCount = meta.pendingRemoveModels.length
  if (addCount === 0 && removeCount === 0) {
    return null
  }

  return (
    <div className='flex items-center gap-0.5'>
      {addCount > 0 && (
        <StatusBadge
          label={`+${addCount}`}
          variant='success'
          size='sm'
          copyable={false}
          onClick={(e: React.MouseEvent) => {
            e.stopPropagation()
            setCurrentRow(channel)
            upstream.openModal(
              channel,
              meta.pendingAddModels,
              meta.pendingRemoveModels,
              'add'
            )
          }}
        />
      )}
      {removeCount > 0 && (
        <StatusBadge
          label={`-${removeCount}`}
          variant='danger'
          size='sm'
          copyable={false}
          onClick={(e: React.MouseEvent) => {
            e.stopPropagation()
            setCurrentRow(channel)
            upstream.openModal(
              channel,
              meta.pendingAddModels,
              meta.pendingRemoveModels,
              'remove'
            )
          }}
        />
      )}
    </div>
  )
}

function PriceMultiplierCell({
  channel,
  canWrite,
}: {
  channel: Channel
  canWrite: boolean
}) {
  const queryClient = useQueryClient()
  const toggle = useMutation({
    mutationFn: async () => {
      const result = await updateChannel(channel.id, {
        price_multiplier_auto_sync: !channel.price_multiplier_auto_sync,
      })
      if (!result.success || !result.data) {
        throw new Error(result.message || '更新渠道倍率同步设置失败')
      }
      return result.data
    },
    onSuccess: (saved) =>
      updateCachedChannelFields(queryClient, saved.id, {
        price_multiplier_auto_sync: saved.price_multiplier_auto_sync,
        price_multiplier_checked_at: saved.price_multiplier_checked_at,
        price_multiplier_sync_error: saved.price_multiplier_sync_error,
      }),
    onError: (error) => toast.error(error.message),
  })

  if (isTagAggregateRow(channel)) {
    return <span className='text-muted-foreground text-xs'>-</span>
  }

  const syncError = channel.price_multiplier_sync_error
  let syncStatus = '等待首次同步'
  if (syncError) {
    syncStatus = '未取得上游倍率'
  } else if (channel.price_multiplier_checked_at) {
    syncStatus = dayjs
      .unix(channel.price_multiplier_checked_at)
      .format('MM-DD HH:mm:ss')
  }

  return (
    <div className='grid gap-1'>
      <div className='flex w-max items-center gap-1'>
        <span className='text-sm tabular-nums'>
          {getDisplayPriceMultiplier(channel)}×
        </span>
        {canWrite && (
          <MultiplierSyncButton
            enabled={channel.price_multiplier_auto_sync}
            disabled={toggle.isPending}
            onToggle={() => toggle.mutate()}
          />
        )}
      </div>
      {channel.price_multiplier_auto_sync && (
        <TooltipProvider>
          <Tooltip>
            <TooltipTrigger
              render={
                <span
                  tabIndex={0}
                  className='text-muted-foreground min-w-0 truncate text-xs [contain:inline-size]'
                />
              }
            >
              {syncStatus}
            </TooltipTrigger>
            <TooltipContent>
              <p className='[overflow-wrap:anywhere] whitespace-pre-wrap'>
                {syncError || syncStatus}
              </p>
            </TooltipContent>
          </Tooltip>
        </TooltipProvider>
      )}
    </div>
  )
}

function pendingMetric(channel: Channel) {
  return channel.runtimeMetricsState === 'error' ? '读取失败' : '…'
}

/**
 * Inline upstream retry count editor. The effective default is 0 when a
 * channel has no explicit value, matching the backend's retry behavior.
 */
function UpstreamMaxRetriesCell({ channel }: { channel: Channel }) {
  const queryClient = useQueryClient()

  if (isTagAggregateRow(channel)) {
    return <span className='text-muted-foreground text-xs'>-</span>
  }

  return (
    <NumericSpinnerInput
      value={channel.upstream_max_retries ?? 0}
      min={0}
      max={100}
      step={1}
      onChange={(value) => {
        handleUpdateChannelField(
          channel.id,
          'upstream_max_retries',
          value,
          queryClient
        )
      }}
    />
  )
}

function ConcurrencyCell({ channel }: { channel: Channel }) {
  const queryClient = useQueryClient()

  if (isTagAggregateRow(channel)) {
    return <span className='text-muted-foreground text-xs'>-</span>
  }

  const current = channel.current_concurrency ?? 0
  const maximum =
    channel.max_concurrency && channel.max_concurrency > 0
      ? channel.max_concurrency
      : CHANNEL_FORM_DEFAULT_VALUES.max_concurrency
  return (
    <div className='flex items-center gap-1'>
      <NumericSpinnerInput
        value={maximum}
        min={1}
        max={10000}
        step={1}
        onChange={(value) => {
          handleUpdateChannelField(
            channel.id,
            'max_concurrency',
            value,
            queryClient
          )
        }}
      />
      <span className='text-muted-foreground text-xs tabular-nums'>
        {current}/{maximum}
      </span>
    </div>
  )
}

const SENSITIVE_MASK = '••••'

function PeriodMetricCell(props: {
  coverage: Channel['usage_coverage']
  dailyLabel: string
  dailyValue: string
  totalLabel: string
  totalValue: string
}) {
  const { sensitiveVisible } = useChannels()

  return (
    <TooltipProvider>
      <div className='-ml-1.5 flex items-center gap-1'>
        {[
          {
            label: props.dailyLabel,
            value: props.dailyValue,
            from: props.coverage?.daily_from,
            partial: props.coverage?.daily_partial,
          },
          {
            label: props.totalLabel,
            value: props.totalValue,
            from: props.coverage?.from,
            partial: props.coverage?.total_partial,
          },
        ].map((metric) => (
          <Tooltip key={metric.label}>
            <TooltipTrigger
              render={
                <StatusBadge
                  label={sensitiveVisible ? metric.value : SENSITIVE_MASK}
                  variant={metric.partial ? 'warning' : 'neutral'}
                  size='sm'
                  copyable={false}
                  showDot={false}
                />
              }
            />
            <TooltipContent>
              <p>
                {metric.label}:{' '}
                {sensitiveVisible ? metric.value : SENSITIVE_MASK}
              </p>
              {metric.from != null &&
                props.coverage &&
                (metric.from < props.coverage.until ? (
                  <p>
                    {formatTimestampToDate(metric.from)} 至{' '}
                    {formatTimestampToDate(props.coverage.until)}
                  </p>
                ) : (
                  <p>尚无已发布的统计区间</p>
                ))}
              {metric.partial && <p>有采集缺口，仅显示已记录的小计</p>}
            </TooltipContent>
          </Tooltip>
        ))}
      </div>
    </TooltipProvider>
  )
}

function ChannelCostCell({ channel }: { channel: Channel }) {
  const { i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)

  return (
    <PeriodMetricCell
      coverage={channel.usage_coverage}
      dailyLabel='日成本（人民币估算，含探测）'
      dailyValue={formatChannelCostCNY(channel.daily_cost_cny, locale)}
      totalLabel='总成本（人民币估算，含探测）'
      totalValue={formatChannelCostCNY(channel.total_cost_cny, locale)}
    />
  )
}

function formatTokenMillions(tokens: number | null, locale?: string): string {
  if (tokens == null) return '--'
  if (tokens === 0) {
    return '0'
  }
  const value = Number.isFinite(tokens) && tokens > 0 ? tokens / 1_000_000 : 0
  let maximumFractionDigits = 4
  if (value >= 100) {
    maximumFractionDigits = 1
  } else if (value >= 1) {
    maximumFractionDigits = 2
  }
  return `${new Intl.NumberFormat(locale, { maximumFractionDigits }).format(value)} M`
}

function ChannelTokenUsageCell({ channel }: { channel: Channel }) {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)

  return (
    <PeriodMetricCell
      coverage={channel.usage_coverage}
      dailyLabel={t('Daily Usage')}
      dailyValue={formatTokenMillions(channel.daily_tokens, locale)}
      totalLabel={t('Total Usage')}
      totalValue={formatTokenMillions(channel.total_tokens, locale)}
    />
  )
}

function ChannelListTooltip(props: {
  items: string[]
  className: string
  children: ReactNode
}) {
  return (
    <TooltipProvider>
      <Tooltip>
        <TooltipTrigger
          render={
            <div
              tabIndex={0}
              className={cn(
                'flex w-fit max-w-full items-center gap-1',
                props.className
              )}
            />
          }
        >
          {props.children}
        </TooltipTrigger>
        <TooltipContent side='top'>
          <div className='max-h-64 overflow-y-auto font-mono text-sm [overflow-wrap:anywhere] whitespace-pre-line'>
            {props.items.join('\n')}
          </div>
        </TooltipContent>
      </Tooltip>
    </TooltipProvider>
  )
}

/**
 * Generate channels columns configuration
 */
export function useChannelsColumns(
  options: {
    enableSelection?: boolean
    groupLabels?: Record<string, string>
  } = {}
): ColumnDef<Channel>[] {
  const { t, i18n } = useTranslation()
  const { sensitiveVisible } = useChannels()
  const canWrite = useAuthStore((s) =>
    hasPermission(
      s.auth.user,
      ADMIN_PERMISSION_RESOURCES.CHANNEL,
      ADMIN_PERMISSION_ACTIONS.WRITE
    )
  )
  const enableSelection = options.enableSelection ?? true
  const groupLabels = options.groupLabels
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  return useMemo<ColumnDef<Channel>[]>(
    () => [
      // Checkbox column
      ...(enableSelection
        ? [
            {
              id: 'select',
              header: ({ table }) => (
                <Checkbox
                  checked={table.getIsAllPageRowsSelected()}
                  indeterminate={table.getIsSomePageRowsSelected()}
                  onCheckedChange={(value) =>
                    table.toggleAllPageRowsSelected(!!value)
                  }
                  aria-label={t('Select all')}
                />
              ),
              cell: ({ row }) => {
                const isTagRow = isTagAggregateRow(row.original)

                // Don't show checkbox for tag rows
                if (isTagRow) {
                  return null
                }

                return (
                  <Checkbox
                    checked={row.getIsSelected()}
                    onCheckedChange={(value) => row.toggleSelected(!!value)}
                    aria-label={t('Select row')}
                  />
                )
              },
              enableSorting: false,
              enableHiding: false,
              enableResizing: false,
              size: 40,
            } satisfies ColumnDef<Channel>,
          ]
        : []),

      // Name column
      {
        accessorKey: 'name',
        header: t('Name'),
        meta: { mobileTitle: true, pinned: 'left' as const },
        cell: ({ row }) => {
          const isTagRow = isTagAggregateRow(row.original)
          const name = row.getValue('name') as string
          const channel = row.original

          // Tag row with expand/collapse
          if (isTagRow) {
            const tag = (row.original as TagRow).tag || name
            const childrenCount = (row.original as TagRow).children?.length || 0

            return (
              <div className='flex items-center gap-2'>
                <Button
                  variant='ghost'
                  size='sm'
                  className='h-6 w-6 p-0'
                  onClick={row.getToggleExpandedHandler()}
                >
                  {row.getIsExpanded() ? (
                    <ChevronDown className='h-4 w-4' />
                  ) : (
                    <ChevronRight className='h-4 w-4' />
                  )}
                </Button>
                <div className='flex items-center gap-1.5'>
                  <span className='font-semibold'>Tag：{tag}</span>
                  <StatusBadge
                    label={`${childrenCount} channels`}
                    variant='blue'
                    size='sm'
                    copyable={false}
                  />
                </div>
              </div>
            )
          }

          // Regular channel row
          const settings = parseChannelSettings(channel.setting)
          const isPassThrough = settings.pass_through_body_enabled === true
          const hasParamOverride = Boolean(channel.param_override?.trim())

          return (
            <div className='flex max-w-full min-w-0 items-center gap-2'>
              <div className='flex max-w-full min-w-0 flex-col gap-1'>
                <div className='flex max-w-full min-w-0 items-center gap-1.5'>
                  <TruncatedText
                    text={
                      sensitiveVisible
                        ? `${channel.id} ${name}`
                        : SENSITIVE_MASK
                    }
                    className='font-medium'
                    maxWidth='max-w-full'
                  />
                  {isPassThrough && (
                    <TooltipProvider delay={100}>
                      <Tooltip>
                        <TooltipTrigger
                          render={
                            <AlertTriangle className='h-3.5 w-3.5 flex-shrink-0 text-amber-500' />
                          }
                        />
                        <TooltipContent side='top'>
                          {t(
                            'Request body pass-through is enabled. The request body will be sent directly to the upstream without any conversion.'
                          )}
                        </TooltipContent>
                      </Tooltip>
                    </TooltipProvider>
                  )}
                  {hasParamOverride && (
                    <TooltipProvider delay={100}>
                      <Tooltip>
                        <TooltipTrigger
                          render={
                            <SlidersHorizontal className='text-info h-3.5 w-3.5 flex-shrink-0' />
                          }
                        />
                        <TooltipContent side='top'>
                          {t('Override request parameters')}
                        </TooltipContent>
                      </Tooltip>
                    </TooltipProvider>
                  )}
                  <UpstreamUpdateTags channel={channel} />
                </div>
                <ChannelNameDetails channel={channel} />
              </div>
            </div>
          )
        },
        size: 260,
        minSize: 200,
      },

      // Status column
      {
        accessorKey: 'status',
        header: t('Status'),
        meta: { mobileBadge: true },
        cell: ({ row }) => {
          const isTagRow = isTagAggregateRow(row.original)
          const status = row.getValue('status') as number
          const channel = row.original as Channel

          // Tag row: show aggregated status
          if (isTagRow) {
            const childrenCount = (row.original as TagRow).children?.length || 0
            const hasEnabled = status === 1

            if (hasEnabled) {
              return (
                <StatusBadge
                  label={`Active (${childrenCount})`}
                  variant='success'
                  size='sm'
                  copyable={false}
                  className='-ml-1.5'
                />
              )
            } else {
              return (
                <StatusBadge
                  label={`Inactive (${childrenCount})`}
                  variant='neutral'
                  size='sm'
                  copyable={false}
                  className='-ml-1.5'
                />
              )
            }
          }

          // Regular channel row
          const config =
            CHANNEL_STATUS_CONFIG[
              status as keyof typeof CHANNEL_STATUS_CONFIG
            ] || CHANNEL_STATUS_CONFIG[0]

          const isMultiKey = isMultiKeyChannel(channel)
          const keySize = channel.channel_info?.multi_key_size ?? 0
          const disabledCount = channel.channel_info?.multi_key_status_list
            ? Object.keys(channel.channel_info.multi_key_status_list).length
            : 0
          const enabledCount = Math.max(0, keySize - disabledCount)
          const label =
            isMultiKey && keySize > 0
              ? `${t(config.label)} (${enabledCount}/${keySize})`
              : t(config.label)

          // Auto-disabled: show reason and time tooltip
          if (status === 3) {
            let statusReason = ''
            let statusTime = ''
            try {
              const otherInfo = channel.other_info
                ? JSON.parse(channel.other_info)
                : null
              if (otherInfo) {
                statusReason = otherInfo.status_reason || ''
                statusTime = otherInfo.status_time
                  ? formatTimestampToDate(otherInfo.status_time)
                  : ''
              }
            } catch {
              /* empty */
            }

            if (statusReason || statusTime) {
              return (
                <TooltipProvider delay={100}>
                  <Tooltip>
                    <TooltipTrigger render={<span />}>
                      <StatusBadge
                        label={label}
                        variant={config.variant}
                        size='sm'
                        copyable={false}
                      />
                    </TooltipTrigger>
                    <TooltipContent side='top' className='max-w-xs'>
                      <div className='min-w-0 space-y-1 text-xs'>
                        {statusReason && (
                          <div className='max-h-64 overflow-y-auto [overflow-wrap:anywhere] whitespace-pre-wrap'>
                            {t('Reason:')} {statusReason}
                          </div>
                        )}
                        {statusTime && (
                          <div>
                            {t('Time:')} {statusTime}
                          </div>
                        )}
                      </div>
                    </TooltipContent>
                  </Tooltip>
                </TooltipProvider>
              )
            }
          }

          return (
            <StatusBadge
              label={label}
              variant={config.variant}
              size='sm'
              copyable={false}
            />
          )
        },
        filterFn: (row, id, value) => {
          if (!value || value.length === 0 || value.includes('all')) {
            return true
          }
          const status = row.getValue(id) as number
          if (value.includes('enabled')) {
            return status === 1
          }
          if (value.includes('disabled')) {
            return status !== 1
          }
          return false
        },
        size: 120,
        enableSorting: false,
      },

      // Price multiplier column
      {
        accessorKey: 'price_multiplier',
        header: t('Channel price multiplier'),
        meta: { mobileHidden: true },
        cell: ({ row }) => (
          <PriceMultiplierCell channel={row.original} canWrite={canWrite} />
        ),
        enableSorting: false,
      },

      // Group column
      {
        accessorKey: 'group',
        header: t('Groups'),
        meta: { mobileHidden: true },
        cell: ({ row }) => {
          const groups = parseGroupsList(row.original.group)
          if (!groups.length) {
            return <span className='text-muted-foreground text-xs'>-</span>
          }
          const labels = groups.map((group) => {
            if (!sensitiveVisible) return SENSITIVE_MASK
            return (
              groupLabels?.[group] || (group === 'auto' ? t('Auto') : group)
            )
          })
          return (
            <ChannelListTooltip items={labels} className='-ml-1.5'>
              <GroupBadge
                group={groups[0]}
                label={labels[0]}
                size='sm'
                title={undefined}
              />
              {groups.length > 1 && (
                <span className='text-muted-foreground shrink-0'>...</span>
              )}
            </ChannelListTooltip>
          )
        },
        filterFn: (row, id, value) => {
          if (!value || value.length === 0 || value.includes('all')) {
            return true
          }
          const group = row.getValue(id) as string
          const groupArray = parseGroupsList(group)
          return groupArray.some((g) => value.includes(g))
        },
        size: 150,
        enableSorting: false,
      },

      // Test model column
      {
        accessorKey: 'test_model',
        header: t('Test Model'),
        meta: { mobileHidden: true },
        cell: ({ row }) => {
          if (isTagAggregateRow(row.original)) {
            return <span className='text-muted-foreground text-xs'>-</span>
          }
          return (
            <TestModelEditor
              key={row.original.id}
              channel={row.original}
              canWrite={canWrite}
            />
          )
        },
        size: 236,
        minSize: 220,
        enableSorting: false,
      },

      // Test Time column
      {
        accessorKey: 'test_time',
        header: t('Last Tested'),
        meta: { mobileHidden: true },
        cell: ({ row }) => {
          const testTime = getDisplayTestTime(row.original)
          if (row.original.runtimeMetricsState) {
            return pendingMetric(row.original)
          }
          const isAutomaticProbe = row.original.last_test_is_auto === true

          // For invalid timestamps, show "Never" badge
          if (!testTime || testTime === 0) {
            return <span className='text-muted-foreground text-xs'>-</span>
          }

          const timeText = formatRelativeTime(testTime, locale)
          const fullDate = formatTimestampToDate(testTime)

          // For valid timestamps, show tooltip with full date
          return (
            <TooltipProvider>
              <Tooltip>
                <TooltipTrigger
                  render={
                    <div className='flex flex-col items-start gap-0.5'>
                      <StatusBadge
                        label={timeText}
                        variant='neutral'
                        size='sm'
                        copyable={false}
                        className='-ml-1.5 shrink-0'
                      />
                      {isAutomaticProbe && (
                        <span className='text-muted-foreground text-[11px] leading-none'>
                          {t('Automatic probe')}
                        </span>
                      )}
                    </div>
                  }
                />
                <TooltipContent side='top'>
                  <p className='font-mono text-sm'>{fullDate}</p>
                </TooltipContent>
              </Tooltip>
            </TooltipProvider>
          )
        },
        size: 128,
        enableSorting: false,
      },

      // Runtime priority score (calculated only for a selected group)
      {
        accessorKey: 'priority_score',
        header: '优先级得分',
        meta: { mobileHidden: true },
        cell: ({ row }) => {
          const score = row.original.priority_score
          if (score == null && row.original.runtimeMetricsState) {
            return pendingMetric(row.original)
          }
          if (score == null || !Number.isFinite(score)) {
            return <span className='text-muted-foreground text-xs'>-</span>
          }
          return (
            <span className='text-xs tabular-nums'>
              {Math.min(100, Math.max(0, score)).toFixed(1)} / 100
            </span>
          )
        },
        size: 110,
        enableSorting: false,
      },

      // Recent test and previous-day average time to first token
      {
        accessorKey: 'last_test_ttft_ms',
        header: t('TTFT'),
        cell: ({ row }) => {
          if (row.original.runtimeMetricsState) {
            return pendingMetric(row.original)
          }
          const formatTTFT = (value: number) =>
            Number.isFinite(value) && value > 0 ? `${Math.round(value)}ms` : '-'
          const recentTest = formatTTFT(row.original.last_test_ttft_ms)
          const yesterdayAverage = formatTTFT(
            row.original.previous_day_average_ttft_ms
          )
          if (recentTest === '-' && yesterdayAverage === '-') {
            return <span className='text-muted-foreground text-xs'>-</span>
          }
          return (
            <div className='flex flex-col items-start gap-0.5 text-xs leading-tight tabular-nums'>
              <span className='whitespace-nowrap'>
                {t('Last valid test')}: {recentTest}
              </span>
              <span className='text-muted-foreground whitespace-nowrap'>
                {t('Yesterday average')}: {yesterdayAverage}
              </span>
            </div>
          )
        },
        size: 175,
        enableSorting: false,
      },

      // Response Time column
      {
        accessorKey: 'response_time',
        header: t('Response'),
        meta: { mobileHidden: true },
        cell: ({ row }) => {
          const responseTime = row.getValue('response_time') as number
          const config = getResponseTimeConfig(responseTime)

          return (
            <StatusBadge
              label={formatResponseTime(responseTime, t)}
              variant={config.variant}
              size='sm'
              copyable={false}
              className='-ml-1.5 shrink-0'
            />
          )
        },
        size: 100,
        enableSorting: false,
      },

      // Previous-day probe success rate
      {
        accessorKey: 'previous_day_probe_success_rate',
        header: t('Previous-day probe success rate'),
        cell: ({ row }) => {
          if (row.original.runtimeMetricsState) {
            return pendingMetric(row.original)
          }
          if (!row.original.previous_day_probe_sample_count) return '--'
          const rawRate = row.getValue(
            'previous_day_probe_success_rate'
          ) as number
          const rate = Math.min(100, Math.max(0, rawRate))
          return (
            <StatusBadge
              label={`${rate.toFixed(1)}%`}
              variant={getProbeSuccessRateVariant(rate)}
              size='sm'
              copyable={false}
              className='-ml-1.5 shrink-0'
            />
          )
        },
        size: 145,
        enableSorting: false,
      },

      // Upstream retry limit column
      {
        accessorKey: 'upstream_max_retries',
        header: t('Retry Times'),
        meta: { mobileHidden: true },
        cell: ({ row }) => <UpstreamMaxRetriesCell channel={row.original} />,
        size: 92,
        enableSorting: false,
      },

      {
        accessorKey: 'max_concurrency',
        header: '并发',
        meta: { mobileHidden: true },
        cell: ({ row }) => <ConcurrencyCell channel={row.original} />,
        size: 120,
        enableSorting: false,
      },

      // Estimated upstream acquisition cost in CNY, independent of wallet currency.
      {
        accessorKey: 'daily_cost_cny',
        header: '日成本 / 总成本（¥）',
        cell: ({ row }) =>
          row.original.runtimeMetricsState ? (
            pendingMetric(row.original)
          ) : (
            <ChannelCostCell channel={row.original} />
          ),
        size: 180,
        enableSorting: false,
      },

      // Today's and lifetime token volume from consume logs
      {
        accessorKey: 'daily_tokens',
        header: `${t('Daily Usage')} / ${t('Total Usage')}`,
        cell: ({ row }) =>
          row.original.runtimeMetricsState ? (
            pendingMetric(row.original)
          ) : (
            <ChannelTokenUsageCell channel={row.original} />
          ),
        size: 175,
        enableSorting: false,
      },

      {
        accessorKey: 'tag',
        header: t('Tag'),
        meta: { mobileHidden: true },
        cell: ({ row }) => {
          const tag = row.original.tag
          return tag ? (
            <StatusBadge
              label={tag}
              autoColor={tag}
              size='sm'
              className='cursor-default'
            />
          ) : (
            <span className='text-muted-foreground'>-</span>
          )
        },
        size: 150,
        enableSorting: false,
      },

      // Models column
      {
        accessorKey: 'models',
        header: t('Models'),
        meta: { mobileHidden: true },
        cell: ({ row }) => {
          const models = row.getValue('models') as string
          const modelArray = parseModelsList(models)
          const first = modelArray[0]
          if (!first) return <span className='text-muted-foreground'>-</span>
          return (
            <ChannelListTooltip
              items={modelArray}
              className='font-mono text-xs'
            >
              <StatusBadge
                label={first}
                autoColor={first}
                title={undefined}
                className='max-w-[calc(17ch+0.75rem)] cursor-default hover:brightness-100 dark:hover:brightness-100'
              />
              {modelArray.length > 1 && (
                <span className='text-muted-foreground shrink-0'>
                  ... {modelArray.length - 1}
                </span>
              )}
            </ChannelListTooltip>
          )
        },
        size: 232,
        maxSize: 232,
        enableSorting: false,
      },

      // Actions column
      {
        id: 'actions',
        header: () => t('Actions'),
        cell: ({ row }) => {
          // Check if this is a tag row (has children)
          const isTagRow = isTagAggregateRow(row.original)

          if (isTagRow) {
            return (
              <DataTableTagRowActions
                // eslint-disable-next-line @typescript-eslint/no-explicit-any
                row={row as any}
              />
            )
          }

          return <DataTableRowActions row={row} />
        },
        enableSorting: false,
        enableHiding: false,
        meta: { pinned: 'right' as const },
      },
    ],
    [canWrite, enableSelection, groupLabels, t, locale, sensitiveVisible]
  )
}
