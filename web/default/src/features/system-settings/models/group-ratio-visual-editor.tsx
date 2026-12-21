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
import {
  Add01Icon,
  Delete02Icon,
  InformationCircleIcon,
} from '@hugeicons/core-free-icons'
import { HugeiconsIcon } from '@hugeicons/react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Link } from '@tanstack/react-router'
import { GripVertical } from 'lucide-react'
import { useState, useRef, useMemo, memo } from 'react'
import { useForm } from 'react-hook-form'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { ConfirmDialog } from '@/components/confirm-dialog'
import { TruncatedCell } from '@/components/data-table/core/truncated-cell'
import { StaticDataTable } from '@/components/data-table/static/static-data-table'
import {
  sideDrawerContentClassName,
  sideDrawerFooterClassName,
  sideDrawerFormClassName,
  sideDrawerHeaderClassName,
} from '@/components/drawer-layout'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardHeader } from '@/components/ui/card'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import {
  Select,
  SelectContent,
  SelectGroup,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select'
import { Separator } from '@/components/ui/separator'
import {
  Sheet,
  SheetContent,
  SheetDescription,
  SheetFooter,
  SheetHeader,
  SheetTitle,
} from '@/components/ui/sheet'
import { Spinner } from '@/components/ui/spinner'
import { Switch } from '@/components/ui/switch'
import {
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from '@/components/ui/table'
import { Textarea } from '@/components/ui/textarea'
import {
  Tooltip,
  TooltipContent,
  TooltipProvider,
  TooltipTrigger,
} from '@/components/ui/tooltip'
import {
  getChannelMonitors,
  getPricingGroupMetrics,
  runChannelMonitor,
} from '@/features/channel-monitors/api'
import { ChannelMonitorFormCard } from '@/features/channel-monitors/components/monitor-sheet'
import { PricingGroupMonitorStatus } from '@/features/channel-monitors/components/pricing-group-monitor-control'
import {
  channelMonitorFormDefaults,
  channelMonitorFormSchema,
  type ChannelMonitorFormInput,
  type ChannelMonitorFormValues,
} from '@/features/channel-monitors/lib/schema'
import type {
  ChannelMonitor,
  PricingGroupMetrics,
} from '@/features/channel-monitors/types'
import { CHANNEL_TYPE_OPTIONS } from '@/features/channels/constants'
import { CHANNEL_TYPE_ADVANCED_CUSTOM } from '@/features/channels/lib/advanced-custom'
import {
  getChannelTypeIcon,
  getChannelTypeLabel,
} from '@/features/channels/lib/channel-utils'
import { formatQuota } from '@/lib/format'
import { getLobeIcon } from '@/lib/lobe-icon'
import { cn } from '@/lib/utils'

import { applyPricingGroupChange, getPricingGroupAvailableModels } from '../api'
import type { PricingGroupCatalog, PricingGroupRoutingStrategy } from '../types'
import { PricingGroupModelAllowlistField } from './pricing-group-model-allowlist-field'
import {
  STRATEGY_WEIGHT_FIELDS,
  strategyWeightPercentages,
  validMultiplierBounds,
  type StrategyWeightDraft,
} from './routing-strategy-weights'

type GroupPricingRow = {
  id: number
  groupType: PricingGroupType
  logoType: number
  name: string
  description: string
  modelAllowlist: string[] | null
  enabled: boolean
  ratio: string
  retryMode: PricingGroupRetryMode
  retryTimes: string
  strategyId: string
}

type PricingGroupType = 'normal' | 'subscription'

const GROUP_TYPE_ITEMS = [
  { value: 'normal', label: '普通' },
  { value: 'subscription', label: '订阅专属' },
] as const

type PricingGroupRetryMode = 'fixed' | 'follow_channels'

type StrategyDraft = StrategyWeightDraft & {
  minMultiplier: string
  maxMultiplier: string
  id: string
  name: string
}

type GroupPricingEditorState = {
  rows: GroupPricingRow[]
  strategies: StrategyDraft[]
}

const sectionCardClassName =
  'relative shadow-sm ring-0 before:pointer-events-none before:absolute before:inset-0 before:rounded-xl before:border before:border-border/90'
const sectionHeaderClassName = 'border-b bg-muted/20'
const EMPTY_CHANNEL_MONITORS: ChannelMonitor[] = []
const EMPTY_PRICING_GROUP_METRICS: PricingGroupMetrics[] = []
const DEFAULT_GROUP_RETRY_TIMES = 3
const MAX_GROUP_RETRY_TIMES = 100
const RETRY_MODE_ITEMS = [
  { value: 'fixed', label: '固定次数' },
  { value: 'follow_channels', label: '跟随渠道' },
] as const
function strategyDraftsFromConfiguration(
  configuration: PricingGroupCatalog
): StrategyDraft[] {
  return Object.entries(configuration.strategies).map(([id, strategy]) => ({
    id,
    name: strategy.name,
    minMultiplier: String(strategy.min_price_multiplier ?? ''),
    maxMultiplier: String(strategy.max_price_multiplier ?? ''),
    priceWeight: String(strategy.price_weight),
    availabilityWeight: String(strategy.availability_weight),
    loadWeight: String(strategy.load_weight),
    ttftWeight: String(strategy.ttft_weight),
    recentTestTTFTWeight: String(strategy.recent_test_ttft_weight),
    iqTestConfidenceWeight: String(strategy.iq_test_confidence_weight),
  }))
}

function normalizeRetryTimes(value: string): number {
  if (value.trim() === '') return DEFAULT_GROUP_RETRY_TIMES
  const parsed = Number(value)
  if (!Number.isFinite(parsed)) return DEFAULT_GROUP_RETRY_TIMES
  return Math.min(MAX_GROUP_RETRY_TIMES, Math.max(0, Math.trunc(parsed)))
}

function isValidFixedRetryTimes(value: string): boolean {
  if (value.trim() === '') return false
  const retryTimes = Number(value)
  return (
    Number.isInteger(retryTimes) &&
    retryTimes >= 0 &&
    retryTimes <= MAX_GROUP_RETRY_TIMES
  )
}

function isValidGroupRatio(value: string): boolean {
  if (value.trim() === '') return false
  const ratio = Number(value)
  return Number.isFinite(ratio) && ratio >= 0
}

function groupValidationError(
  row: GroupPricingRow,
  strategies: StrategyDraft[]
) {
  if (!row.name.trim()) return '请输入分组名称'
  if (!isValidGroupRatio(row.ratio)) return '倍率必须是大于等于 0 的数值'
  if (!strategies.some((strategy) => strategy.id === row.strategyId)) {
    return '请选择有效的路由策略'
  }
  if (row.modelAllowlist?.length === 0) {
    return '开启模型白名单后必须至少选择一个模型'
  }
  if (row.retryMode === 'fixed' && !isValidFixedRetryTimes(row.retryTimes)) {
    return '固定重试次数必须是 0 到 100 之间的整数'
  }
}

function editorStateFromCatalog(
  catalog: PricingGroupCatalog
): GroupPricingEditorState {
  return {
    rows: catalog.groups.map((group) => ({
      id: group.id,
      name: group.name,
      description: group.description,
      groupType: group.group_type,
      logoType: group.logo_type,
      ratio: String(group.ratio),
      enabled: group.enabled,
      retryMode: group.retry_mode,
      retryTimes: String(group.retry_times),
      strategyId: group.strategy_id,
      modelAllowlist: group.model_allowlist,
    })),
    strategies: strategyDraftsFromConfiguration(catalog),
  }
}

function serializeStrategy(
  strategy: StrategyDraft
): PricingGroupRoutingStrategy {
  return {
    name: strategy.name,
    min_price_multiplier:
      strategy.minMultiplier === '' ? null : Number(strategy.minMultiplier),
    max_price_multiplier:
      strategy.maxMultiplier === '' ? null : Number(strategy.maxMultiplier),
    price_weight: Number(strategy.priceWeight),
    availability_weight: Number(strategy.availabilityWeight),
    load_weight: Number(strategy.loadWeight),
    ttft_weight: Number(strategy.ttftWeight),
    recent_test_ttft_weight: Number(strategy.recentTestTTFTWeight),
    iq_test_confidence_weight: Number(strategy.iqTestConfidenceWeight),
  }
}

function serializeGroup(
  row: GroupPricingRow
): PricingGroupCatalog['groups'][number] {
  return {
    id: row.id,
    name: row.name.trim(),
    description: row.description.trim(),
    group_type: row.groupType,
    logo_type: row.logoType,
    ratio: Number(row.ratio),
    enabled: row.enabled,
    retry_mode: row.retryMode,
    retry_times:
      row.retryMode === 'fixed' ? normalizeRetryTimes(row.retryTimes) : 0,
    strategy_id: row.strategyId,
    model_allowlist: row.modelAllowlist,
  }
}

function findPricingGroupMonitor(
  row: GroupPricingRow,
  monitorByName: ReadonlyMap<string, ChannelMonitor>
): ChannelMonitor | null {
  return monitorByName.get(String(row.id)) ?? null
}

export function GroupRatioVisualEditor({
  catalog,
}: {
  catalog: PricingGroupCatalog
}) {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const { rows, strategies: currentStrategies } = useMemo(
    () => editorStateFromCatalog(catalog),
    [catalog]
  )
  const [pendingRows, setPendingRows] = useState<GroupPricingRow[] | null>(null)
  const currentRows = pendingRows ?? rows
  const gesture = useRef<{
    element: HTMLTableRowElement
    body: HTMLTableSectionElement
    bounds: { top: number; bottom: number }[]
    start: number
    to: number
    offset: number
  } | null>(null)
  const [drag, setDrag] = useState<{
    from: number
    to: number
    height: number
  } | null>(null)
  const [detailRow, setDetailRow] = useState<GroupPricingRow | null>(null)
  const [strategyDraft, setStrategyDraft] = useState<StrategyDraft | null>(null)
  const [deletion, setDeletion] = useState<
    | { kind: 'deleteGroup'; id: number; name: string }
    | { kind: 'deleteStrategy'; id: string; name: string }
    | null
  >(null)
  const save = useMutation({
    mutationFn: applyPricingGroupChange,
    onSuccess: async (result, change) => {
      if (change.kind === 'group' && change.monitor) {
        await queryClient.invalidateQueries({ queryKey: ['channel-monitors'] })
      }
      queryClient.setQueryData(['pricing-group-catalog'], result)
      setDetailRow(null)
      setStrategyDraft(null)
      setDeletion(null)
      void queryClient.invalidateQueries({ queryKey: ['admin', 'user-groups'] })
      for (const key of [
        'system-options',
        ...(change.kind === 'deleteGroup' ? ['channel-monitors'] : []),
        'group-status',
        'pricing',
        'pricing-groups',
        'pricing-group-metrics',
        'user-groups',
        'user-models',
        'api-key-model-catalog',
      ]) {
        void queryClient.invalidateQueries({ queryKey: [key] })
      }
      const messages = {
        group: '分组已保存',
        deleteGroup: '分组已删除',
        order: '分组顺序已保存',
        strategy: '策略已保存',
        deleteStrategy: '策略已删除',
      }
      toast.success(messages[change.kind])
    },
    onError: (error, change) => {
      if (change.kind === 'order') {
        toast.error(`排序保存失败，已恢复原顺序。${error.message}`)
      }
    },
    onSettled: () => setPendingRows(null),
  })
  const isSaving = save.isPending
  const duplicateName =
    detailRow &&
    rows.some(
      (row) => row.id !== detailRow.id && row.name === detailRow.name.trim()
    )
  const groupError = duplicateName
    ? '分组名称重复'
    : detailRow && groupValidationError(detailRow, currentStrategies)
  const saveError = save.error?.message
  const monitorsQuery = useQuery({
    queryKey: ['channel-monitors'],
    queryFn: getChannelMonitors,
    refetchInterval: 10_000,
  })
  const modelsQuery = useQuery({
    queryKey: ['pricing-groups', 'available-models'],
    queryFn: getPricingGroupAvailableModels,
    staleTime: 0,
  })
  const metricsQuery = useQuery({
    queryKey: ['pricing-group-metrics'],
    queryFn: getPricingGroupMetrics,
    refetchInterval: 3_000,
    refetchIntervalInBackground: false,
  })
  const monitors = monitorsQuery.data ?? EMPTY_CHANNEL_MONITORS
  const metrics = metricsQuery.data ?? EMPTY_PRICING_GROUP_METRICS
  const monitorByName = useMemo(
    () => new Map(monitors.map((monitor) => [monitor.pricing_group, monitor])),
    [monitors]
  )
  const metricsByName = useMemo(
    () => new Map(metrics.map((metric) => [metric.pricing_group, metric])),
    [metrics]
  )
  const detailMonitor = detailRow
    ? findPricingGroupMonitor(detailRow, monitorByName)
    : null
  const runMonitorMutation = useMutation({
    mutationFn: runChannelMonitor,
    onSuccess: async (result) => {
      await Promise.all([
        queryClient.invalidateQueries({ queryKey: ['channel-monitors'] }),
        queryClient.invalidateQueries({ queryKey: ['group-status'] }),
      ])
      if (result.result.success) toast.success('可用性测试成功')
      else toast.error('可用性测试失败')
    },
    onError: (error) => toast.error(error.message || '可用性测试失败'),
  })

  function addRow() {
    save.reset()
    const existingNames = new Set(currentRows.map((row) => row.name.trim()))
    let index = 1
    let name = `分组 ${index}`
    while (existingNames.has(name)) {
      index += 1
      name = `分组 ${index}`
    }
    setDetailRow({
      id: 0,
      groupType: 'normal',
      logoType: CHANNEL_TYPE_ADVANCED_CUSTOM,
      name,
      description: '',
      modelAllowlist: null,
      enabled: true,
      ratio: '1',
      retryMode: 'follow_channels',
      retryTimes: '0',
      strategyId: currentStrategies[0]?.id ?? '',
    })
  }

  function addStrategy() {
    save.reset()
    const existingNames = new Set(
      currentStrategies.map((strategy) => strategy.name)
    )
    let name = '新策略'
    let nameIndex = 2
    while (existingNames.has(name)) {
      name = `新策略 ${nameIndex}`
      nameIndex += 1
    }
    setStrategyDraft({
      id: '',
      name,
      minMultiplier: '',
      maxMultiplier: '',
      priceWeight: '40',
      availabilityWeight: '40',
      loadWeight: '20',
      ttftWeight: '0',
      recentTestTTFTWeight: '0',
      iqTestConfidenceWeight: '0',
    })
  }

  function moveRow(sourceIndex: number, targetIndex: number) {
    if (
      isSaving ||
      sourceIndex < 0 ||
      targetIndex < 0 ||
      targetIndex >= currentRows.length ||
      sourceIndex === targetIndex
    ) {
      return
    }
    const nextRows = [...currentRows]
    const [moved] = nextRows.splice(sourceIndex, 1)
    nextRows.splice(targetIndex, 0, moved)
    setPendingRows(nextRows)
    save.mutate({ kind: 'order', ids: nextRows.map((row) => row.id) })
  }

  return (
    <>
      <Card aria-busy={isSaving} className={sectionCardClassName}>
        <CardHeader className={sectionHeaderClassName}>
          <div className='flex items-center justify-end'>
            <Button disabled={isSaving} onClick={addRow} size='sm'>
              <HugeiconsIcon icon={Add01Icon} data-icon='inline-start' />
              {t('Add group')}
            </Button>
          </div>
        </CardHeader>
        <CardContent>
          <div className='space-y-3'>
            <StaticDataTable tableClassName='min-w-[86rem] table-fixed'>
              <TableHeader>
                <TableRow>
                  <TableHead className='w-22 pl-11'>ID</TableHead>
                  <TableHead className='w-36'>分组名称</TableHead>
                  <TableHead className='w-22'>分组类型</TableHead>
                  <TableHead>分组描述</TableHead>
                  <TableHead className='w-44'>模型</TableHead>
                  <TableHead className='w-16'>{t('Ratio')}</TableHead>
                  <TableHead className='w-40'>用量</TableHead>
                  <TableHead className='w-26'>渠道数</TableHead>
                  <TableHead className='w-22'>
                    <TooltipProvider>
                      <Tooltip>
                        <TooltipTrigger
                          render={
                            <span className='inline-flex cursor-default items-center gap-1' />
                          }
                        >
                          活跃
                          <HugeiconsIcon
                            icon={InformationCircleIcon}
                            aria-hidden='true'
                            className='size-3.5'
                          />
                        </TooltipTrigger>
                        <TooltipContent className='max-w-xs whitespace-normal data-open:duration-100'>
                          活跃用户：当前正在处理请求的去重用户数；活跃连接：当前正在处理的请求数。请求完成或超时后会移除。
                        </TooltipContent>
                      </Tooltip>
                    </TooltipProvider>
                  </TableHead>
                  <TableHead className='w-44'>分组监控</TableHead>
                  <TableHead className='bg-card sticky right-0 z-10 w-38 pr-4 text-right shadow-[-6px_0_10px_-8px_var(--foreground)]'>
                    {t('Actions')}
                  </TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {currentRows.length === 0 && (
                  <TableRow>
                    <TableCell
                      colSpan={11}
                      className='text-muted-foreground h-20 text-center'
                    >
                      {t('No groups yet. Add a group to get started.')}
                    </TableCell>
                  </TableRow>
                )}
                {currentRows.map((row, index) => {
                  const monitor = findPricingGroupMonitor(row, monitorByName)
                  const metrics = metricsByName.get(String(row.id))
                  const isRunning =
                    runMonitorMutation.isPending &&
                    runMonitorMutation.variables === monitor?.id
                  const moving = drag?.from === index
                  let shift = 0
                  if (drag && !moving) {
                    if (index > drag.from && index <= drag.to) {
                      shift = -drag.height
                    }
                    if (index < drag.from && index >= drag.to) {
                      shift = drag.height
                    }
                  }
                  return (
                    <TableRow
                      key={row.id}
                      className={cn(
                        moving &&
                          'relative z-20 cursor-grabbing bg-card shadow-xl [&>td]:bg-[color-mix(in_oklch,var(--primary)_12%,var(--card))] [&>td]:shadow-[inset_0_2px_var(--primary),inset_0_-2px_var(--primary)]',
                        drag &&
                          !moving &&
                          'motion-safe:transition-[translate]! motion-safe:duration-200! motion-safe:ease-out!'
                      )}
                      style={{
                        // The table entrance animation owns transform, even after it finishes.
                        translate: moving ? '0 var(--drag-y)' : `0 ${shift}px`,
                      }}
                    >
                      <TableCell className='text-muted-foreground'>
                        <div className='flex items-center gap-1'>
                          <button
                            type='button'
                            disabled={currentRows.length < 2}
                            aria-disabled={isSaving || currentRows.length < 2}
                            className='hover:bg-muted hover:text-foreground focus-visible:ring-ring flex size-8 shrink-0 cursor-grab touch-none items-center justify-center rounded-md select-none focus-visible:ring-2 active:cursor-grabbing disabled:cursor-default disabled:opacity-40'
                            aria-label={`调整 ${row.name} 的顺序`}
                            aria-keyshortcuts='ArrowUp ArrowDown'
                            title='拖拽排序'
                            onPointerDown={(event) => {
                              if (
                                isSaving ||
                                !event.isPrimary ||
                                event.button !== 0 ||
                                currentRows.length < 2
                              ) {
                                return
                              }
                              const element = event.currentTarget.closest('tr')
                              const body = element?.closest('tbody')
                              if (!element || !body) return
                              const top = body.getBoundingClientRect().top
                              const bounds = Array.from(body.rows, (item) => {
                                const rect = item.getBoundingClientRect()
                                return {
                                  top: rect.top - top,
                                  bottom: rect.bottom - top,
                                }
                              })
                              event.currentTarget.setPointerCapture(
                                event.pointerId
                              )
                              gesture.current = {
                                element,
                                body,
                                bounds,
                                start: event.clientY - top,
                                to: index,
                                offset: 0,
                              }
                            }}
                            onPointerMove={(event) => {
                              const current = gesture.current
                              if (
                                !current ||
                                !event.currentTarget.hasPointerCapture(
                                  event.pointerId
                                )
                              ) {
                                return
                              }
                              const { body, bounds, start } = current
                              const rect = body.getBoundingClientRect()
                              const y = event.clientY - rect.top
                              if (!current.offset && Math.abs(y - start) < 4) {
                                return
                              }
                              const source = bounds[index]
                              const height = source.bottom - source.top
                              current.offset = Math.max(
                                -source.top,
                                Math.min(y - start, rect.height - source.bottom)
                              )
                              current.element.style.setProperty(
                                '--drag-y',
                                `${current.offset}px`
                              )
                              // Hit-test the original slots, independent of the animated row positions.
                              const center =
                                source.top + height / 2 + current.offset
                              current.to = bounds.findIndex(
                                (slot) => center < slot.bottom
                              )
                              if (drag?.to !== current.to) {
                                setDrag({ from: index, to: current.to, height })
                              }
                            }}
                            onPointerUp={(event) => {
                              const current = gesture.current
                              if (
                                !current ||
                                !event.currentTarget.hasPointerCapture(
                                  event.pointerId
                                )
                              ) {
                                return
                              }
                              const { bounds, offset } = current
                              const rect = current.body.getBoundingClientRect()
                              const outside =
                                event.clientY < rect.top ||
                                event.clientY > rect.bottom ||
                                event.clientX < rect.left ||
                                event.clientX > rect.right
                              const to = outside ? index : current.to
                              const targetOffset =
                                to > index
                                  ? bounds[to].bottom - bounds[index].bottom
                                  : bounds[to].top - bounds[index].top
                              if (
                                offset &&
                                !window.matchMedia(
                                  '(prefers-reduced-motion: reduce)'
                                ).matches
                              ) {
                                current.element.animate(
                                  [
                                    {
                                      translate: `0 ${offset - targetOffset}px`,
                                      backgroundColor:
                                        'color-mix(in oklch, var(--primary) 24%, var(--card))',
                                    },
                                    {
                                      translate: '0 0',
                                      backgroundColor: 'transparent',
                                    },
                                  ],
                                  { duration: 260, easing: 'ease-out' }
                                )
                              }
                              gesture.current = null
                              current.element.style.removeProperty('--drag-y')
                              setDrag(null)
                              moveRow(index, to)
                            }}
                            onLostPointerCapture={() => {
                              gesture.current?.element.style.removeProperty(
                                '--drag-y'
                              )
                              gesture.current = null
                              setDrag(null)
                            }}
                            onKeyDown={(event) => {
                              if (
                                event.key !== 'ArrowUp' &&
                                event.key !== 'ArrowDown'
                              ) {
                                return
                              }
                              event.preventDefault()
                              moveRow(
                                index,
                                index + (event.key === 'ArrowUp' ? -1 : 1)
                              )
                            }}
                          >
                            <GripVertical
                              className='size-4'
                              aria-hidden='true'
                            />
                          </button>
                          {row.id}
                        </div>
                      </TableCell>
                      <TableCell>
                        <div className='flex items-center gap-2'>
                          <span
                            className='shrink-0'
                            title={t(getChannelTypeLabel(row.logoType))}
                          >
                            {getLobeIcon(
                              `${getChannelTypeIcon(row.logoType)}.Color`,
                              18
                            )}
                          </span>
                          <span
                            className='truncate font-medium'
                            title={row.name}
                          >
                            {row.name || '未命名分组'}
                          </span>
                          {!row.enabled && (
                            <span className='text-muted-foreground shrink-0 text-xs'>
                              已停用
                            </span>
                          )}
                        </div>
                      </TableCell>
                      <TableCell>
                        {row.groupType === 'subscription' ? '订阅专属' : '普通'}
                      </TableCell>
                      <TableCell className='text-muted-foreground'>
                        {row.description ? (
                          <TruncatedCell tooltipClassName='max-w-sm whitespace-pre-wrap break-words'>
                            {row.description}
                          </TruncatedCell>
                        ) : (
                          '—'
                        )}
                      </TableCell>
                      <TableCell>
                        <GroupModelsCell
                          models={
                            row.enabled ? modelsQuery.data?.[row.id] : undefined
                          }
                          isLoading={modelsQuery.isPending}
                          hasError={modelsQuery.isError}
                        />
                      </TableCell>
                      <TableCell>{row.ratio || '—'}</TableCell>
                      <TableCell>
                        <GroupUsageCell
                          metrics={metrics}
                          isLoading={metricsQuery.isLoading}
                        />
                      </TableCell>
                      <TableCell>
                        <GroupChannelCountCell
                          metrics={metrics}
                          isLoading={metricsQuery.isLoading}
                        />
                        {row.id > 0 && (
                          <Link
                            to='/channels'
                            search={{ group: [String(row.id)] }}
                            className='text-muted-foreground hover:text-foreground block w-fit text-xs! leading-5 underline-offset-2 hover:underline'
                          >
                            查看渠道
                          </Link>
                        )}
                      </TableCell>
                      <TableCell>
                        <GroupActivityCell
                          metrics={metrics}
                          isLoading={metricsQuery.isLoading}
                        />
                      </TableCell>
                      <TableCell>
                        <PricingGroupMonitorStatus
                          monitor={monitor}
                          isLoading={monitorsQuery.isLoading}
                          hasError={monitorsQuery.isError}
                        />
                      </TableCell>
                      <TableCell className='bg-card sticky right-0 z-10 cursor-default text-right shadow-[-6px_0_10px_-8px_var(--foreground)]'>
                        <div className='flex justify-end gap-1'>
                          <Button
                            type='button'
                            variant='ghost'
                            size='sm'
                            disabled={!monitor || isRunning}
                            onClick={() => {
                              if (monitor) runMonitorMutation.mutate(monitor.id)
                            }}
                            aria-label='测试'
                          >
                            {isRunning && <Spinner data-icon='inline-start' />}
                            测试
                          </Button>
                          <Button
                            type='button'
                            variant='ghost'
                            size='sm'
                            onClick={() => {
                              save.reset()
                              setDetailRow({ ...row })
                            }}
                            disabled={isSaving}
                            aria-label='编辑'
                          >
                            编辑
                          </Button>
                          <Button
                            type='button'
                            variant='ghost'
                            size='icon-sm'
                            disabled={isSaving}
                            onClick={() => {
                              save.reset()
                              setDeletion({
                                kind: 'deleteGroup',
                                id: row.id,
                                name: row.name,
                              })
                            }}
                            aria-label={t('Delete')}
                          >
                            <HugeiconsIcon icon={Delete02Icon} />
                          </Button>
                        </div>
                      </TableCell>
                    </TableRow>
                  )
                })}
              </TableBody>
            </StaticDataTable>

            <div className='rounded-md border border-dashed'>
              <div className='bg-muted/10 flex items-center justify-between border-b px-4 py-3'>
                <div>
                  <div className='text-sm font-semibold'>策略设置</div>
                  <div className='text-muted-foreground text-xs'>
                    按相对权重计分，权重为 0
                    的项目不参与评分。倍率留空表示无限制，超出范围的渠道得分为
                    0。
                  </div>
                </div>
                <Button
                  type='button'
                  size='sm'
                  variant='outline'
                  disabled={isSaving}
                  onClick={addStrategy}
                >
                  <HugeiconsIcon icon={Add01Icon} data-icon='inline-start' />
                  添加策略
                </Button>
              </div>
              <div className='space-y-3 p-4'>
                {currentStrategies.map((strategy) => {
                  const percentages = strategyWeightPercentages(strategy)
                  const boundCount = currentRows.filter(
                    (row) => row.strategyId === strategy.id
                  ).length
                  let deleteReason: string | undefined
                  if (boundCount > 0) {
                    deleteReason = '请先修改引用此策略的分组'
                  } else if (currentStrategies.length === 1) {
                    deleteReason = '至少保留一个策略'
                  }
                  return (
                    <div
                      key={strategy.id}
                      className='space-y-3 rounded-md border p-3'
                    >
                      <div className='flex items-center gap-2'>
                        <div className='min-w-0 flex-1'>
                          <div className='truncate text-sm font-medium'>
                            {strategy.name}
                          </div>
                          <div className='text-muted-foreground text-xs'>
                            {boundCount} 个分组 · 最低倍率{' '}
                            {strategy.minMultiplier || '不限'} · 最高倍率{' '}
                            {strategy.maxMultiplier || '不限'}
                          </div>
                        </div>
                        <Button
                          type='button'
                          size='sm'
                          variant='ghost'
                          disabled={isSaving}
                          onClick={() => {
                            save.reset()
                            setStrategyDraft({ ...strategy })
                          }}
                        >
                          编辑策略
                        </Button>
                        <Button
                          type='button'
                          size='icon-sm'
                          variant='ghost'
                          aria-label='删除策略'
                          title={deleteReason ?? '删除策略'}
                          disabled={isSaving || !!deleteReason}
                          onClick={() => {
                            save.reset()
                            setDeletion({
                              kind: 'deleteStrategy',
                              id: strategy.id,
                              name: strategy.name,
                            })
                          }}
                        >
                          <HugeiconsIcon icon={Delete02Icon} />
                        </Button>
                      </div>
                      <dl className='grid grid-cols-2 gap-2 text-xs sm:grid-cols-3 lg:grid-cols-6'>
                        {STRATEGY_WEIGHT_FIELDS.map(([label, field], i) => (
                          <div key={field}>
                            <dt className='text-muted-foreground'>{label}</dt>
                            <dd className='mt-1 font-medium tabular-nums'>
                              {percentages
                                ? `${Number(percentages[i].toFixed(2))}%`
                                : '—'}
                            </dd>
                          </div>
                        ))}
                      </dl>
                    </div>
                  )
                })}
              </div>
            </div>
            {monitorsQuery.isError && (
              <p className='text-destructive text-sm'>
                分组监控加载失败：{monitorsQuery.error.message}
                <Button
                  variant='ghost'
                  size='sm'
                  onClick={() => void monitorsQuery.refetch()}
                >
                  重试
                </Button>
              </p>
            )}

            {metricsQuery.isError && (
              <p className='text-destructive text-sm'>
                分组指标加载失败：{metricsQuery.error.message}
              </p>
            )}
          </div>
        </CardContent>
      </Card>

      {detailRow && (
        <GroupDetailSheet
          key={detailMonitor?.id ?? 'unconfigured'}
          monitorLoading={detailRow.id > 0 && monitorsQuery.isPending}
          monitorError={
            detailRow.id > 0 && monitorsQuery.isError && !monitorsQuery.data
          }
          strategies={currentStrategies}
          row={detailRow}
          monitor={detailMonitor}
          isSaving={isSaving}
          isSaveDisabled={isSaving || !!groupError}
          saveError={groupError || saveError}
          onSave={(monitor) => {
            save.mutate({
              kind: 'group',
              group: serializeGroup(detailRow),
              monitor,
            })
          }}
          onOpenChange={(open) => {
            if (!open && !isSaving) setDetailRow(null)
          }}
          onChange={(field, value) => {
            save.reset()
            setDetailRow({ ...detailRow, [field]: value })
          }}
          onModelAllowlistChange={(modelAllowlist) => {
            save.reset()
            setDetailRow({ ...detailRow, modelAllowlist })
          }}
          isPersisted={detailRow.id > 0}
          nameInvalid={!detailRow.name.trim() || !!duplicateName}
        />
      )}
      {strategyDraft && (
        <StrategySheet
          strategy={strategyDraft}
          duplicate={currentStrategies.some(
            (item) =>
              item.id !== strategyDraft.id &&
              item.name === strategyDraft.name.trim()
          )}
          isSaving={isSaving}
          error={saveError}
          onChange={(draft) => {
            save.reset()
            setStrategyDraft(draft)
          }}
          onClose={() => setStrategyDraft(null)}
          onSave={() =>
            save.mutate({
              kind: 'strategy',
              id: strategyDraft.id,
              strategy: serializeStrategy(strategyDraft),
            })
          }
        />
      )}
      <ConfirmDialog
        open={deletion !== null}
        onOpenChange={(open) => {
          if (!open && !isSaving) setDeletion(null)
        }}
        title={
          deletion?.kind === 'deleteStrategy'
            ? '确认删除策略？'
            : '确认删除分组？'
        }
        desc={
          deletion?.kind === 'deleteGroup'
            ? `确认后立即删除“${deletion.name}”，同时移除该分组的监控配置和历史记录。`
            : `确认后立即删除策略“${deletion?.name ?? ''}”。`
        }
        destructive
        isLoading={isSaving}
        confirmText='删除'
        handleConfirm={() => {
          if (deletion) save.mutate(deletion)
        }}
      >
        {saveError && (
          <p className='text-destructive text-sm' role='alert'>
            {saveError}
          </p>
        )}
      </ConfirmDialog>
    </>
  )
}

function StrategySheet({
  strategy,
  duplicate,
  isSaving,
  error,
  onChange,
  onClose,
  onSave,
}: {
  strategy: StrategyDraft
  duplicate: boolean
  isSaving: boolean
  error?: string
  onChange: (draft: StrategyDraft) => void
  onClose: () => void
  onSave: () => void
}) {
  const percentages = strategyWeightPercentages(strategy)
  const validRange = validMultiplierBounds(
    strategy.minMultiplier,
    strategy.maxMultiplier
  )
  const invalidName = !strategy.name.trim() || duplicate
  return (
    <Sheet
      open
      onOpenChange={(open) => {
        if (!open && !isSaving) onClose()
      }}
    >
      <SheetContent
        side='right'
        className={sideDrawerContentClassName('sm:max-w-lg')}
      >
        <SheetHeader className={sideDrawerHeaderClassName()}>
          <SheetTitle>{strategy.id ? '编辑策略' : '添加策略'}</SheetTitle>
          <SheetDescription>
            保存后，所有引用该策略的分组都会使用新的设置。
          </SheetDescription>
        </SheetHeader>
        <div inert={isSaving} className={sideDrawerFormClassName('gap-5')}>
          <div className='space-y-2'>
            <Label htmlFor='strategy-name'>策略名称</Label>
            <Input
              id='strategy-name'
              value={strategy.name}
              aria-invalid={invalidName}
              onChange={(event) =>
                onChange({ ...strategy, name: event.target.value })
              }
            />
            {invalidName && (
              <p className='text-destructive text-xs' role='alert'>
                策略名称不能为空或重复。
              </p>
            )}
          </div>
          <div className='grid grid-cols-2 gap-3'>
            {(
              [
                ['最低倍率', 'minMultiplier'],
                ['最高倍率', 'maxMultiplier'],
              ] as const
            ).map(([label, field]) => (
              <div key={field} className='space-y-2'>
                <Label htmlFor={field}>{label}</Label>
                <Input
                  id={field}
                  type='number'
                  min={0}
                  step='any'
                  placeholder='不限'
                  value={strategy[field]}
                  aria-invalid={!validRange}
                  onChange={(event) =>
                    onChange({ ...strategy, [field]: event.target.value })
                  }
                />
              </div>
            ))}
            {!validRange && (
              <p
                className='text-destructive col-span-full text-xs'
                role='alert'
              >
                倍率必须为非负数，且最低倍率不能超过最高倍率。
              </p>
            )}
          </div>
          <Separator />
          <div className='grid grid-cols-2 gap-4'>
            {STRATEGY_WEIGHT_FIELDS.map(([label, field], index) => (
              <div key={field} className='space-y-2'>
                <Label htmlFor={field}>{label}权重</Label>
                <Input
                  id={field}
                  type='number'
                  min={0}
                  step='any'
                  value={strategy[field]}
                  onChange={(event) =>
                    onChange({ ...strategy, [field]: event.target.value })
                  }
                />
                {percentages && (
                  <p className='text-muted-foreground text-xs'>
                    评分占比 {Number(percentages[index].toFixed(2))}%
                  </p>
                )}
              </div>
            ))}
            {!percentages && (
              <p
                className='text-destructive col-span-full text-xs'
                role='alert'
              >
                每项权重都要填写非负数，且至少一项大于 0。
              </p>
            )}
          </div>
          {error && (
            <p className='text-destructive text-sm' role='alert'>
              {error}
            </p>
          )}
        </div>
        <SheetFooter className={sideDrawerFooterClassName()}>
          <Button
            type='button'
            variant='outline'
            disabled={isSaving}
            onClick={onClose}
          >
            取消
          </Button>
          <Button
            type='button'
            disabled={isSaving || invalidName || !validRange || !percentages}
            onClick={onSave}
          >
            {isSaving ? '保存中…' : '保存策略'}
          </Button>
        </SheetFooter>
      </SheetContent>
    </Sheet>
  )
}

function formatMetricTokens(tokens: number): string {
  if (!Number.isFinite(tokens)) return '-'
  const absolute = Math.abs(tokens)
  let divisor = 1
  let suffix = ''
  if (absolute >= 1_000_000_000) {
    divisor = 1_000_000_000
    suffix = 'B'
  } else if (absolute >= 1_000_000) {
    divisor = 1_000_000
    suffix = 'M'
  } else if (absolute >= 1_000) {
    divisor = 1_000
    suffix = 'K'
  }
  const value = tokens / divisor
  let digits = 2
  if (Math.abs(value) >= 100) {
    digits = 0
  } else if (Math.abs(value) >= 10) {
    digits = 1
  }
  return `${Number(value.toFixed(digits))}${suffix}`
}

type GroupMetricCellProps = {
  metrics?: PricingGroupMetrics
  isLoading: boolean
}

function GroupUsageCell(props: GroupMetricCellProps) {
  if (props.isLoading) {
    return <span className='text-muted-foreground text-xs'>加载中...</span>
  }
  if (!props.metrics) {
    return <span className='text-muted-foreground text-xs'>-</span>
  }
  return (
    <div className='space-y-0.5 text-xs leading-5'>
      <div>
        <span className='text-muted-foreground'>今日：</span>
        <span className='font-medium'>
          {formatMetricTokens(props.metrics.usage.today.tokens)}/
          {formatQuota(props.metrics.usage.today.quota)}
        </span>
      </div>
      <div>
        <span className='text-muted-foreground'>昨日：</span>
        <span className='font-medium'>
          {formatMetricTokens(props.metrics.usage.yesterday.tokens)}/
          {formatQuota(props.metrics.usage.yesterday.quota)}
        </span>
      </div>
      <div>
        <span className='text-muted-foreground'>累计：</span>
        <span className='font-medium'>
          {formatMetricTokens(props.metrics.usage.total.tokens)}/
          {formatQuota(props.metrics.usage.total.quota)}
        </span>
      </div>
    </div>
  )
}

function GroupModelsCell({
  models,
  isLoading,
  hasError,
}: {
  models?: string[]
  isLoading: boolean
  hasError: boolean
}) {
  if (isLoading) return <Spinner className='size-4' />
  if (hasError) return <span className='text-destructive'>加载失败</span>
  if (!models?.length) return <span className='text-muted-foreground'>—</span>

  return (
    <Tooltip>
      <TooltipTrigger
        type='button'
        delay={0}
        className='flex w-full cursor-default items-center gap-1 text-left'
      >
        <span className={models.length > 1 ? 'overflow-hidden' : 'truncate'}>
          {models[0]}
        </span>
        {models.length > 1 && <span className='shrink-0'>...</span>}
      </TooltipTrigger>
      <TooltipContent className='data-open:duration-100'>
        <div className='max-h-[min(40vh,18rem)] min-w-0 overflow-y-auto overscroll-contain leading-5 break-all whitespace-pre-wrap'>
          {models.join('\n')}
        </div>
      </TooltipContent>
    </Tooltip>
  )
}

function GroupChannelCountCell(props: GroupMetricCellProps) {
  if (props.isLoading) {
    return <span className='text-muted-foreground text-xs'>加载中...</span>
  }
  if (!props.metrics) {
    return <span className='text-muted-foreground text-xs'>-</span>
  }
  return (
    <div className='space-y-0.5 text-xs leading-5'>
      <div>
        <span className='text-muted-foreground'>可用：</span>
        <span className='font-semibold'>
          {props.metrics.channels.available}个渠道
        </span>
      </div>
      <div>
        <span className='text-muted-foreground'>总量：</span>
        <span className='font-medium'>
          {props.metrics.channels.total}个渠道
        </span>
      </div>
    </div>
  )
}

function GroupActivityCell(props: GroupMetricCellProps) {
  if (props.isLoading) {
    return <span className='text-muted-foreground text-xs'>加载中...</span>
  }
  if (!props.metrics) {
    return <span className='text-muted-foreground text-xs'>-</span>
  }
  return (
    <div
      className='text-xs leading-5 font-medium'
      title='连接数按当前正在处理的请求统计'
    >
      <div>{`活跃用户${props.metrics.activity.users}`}</div>
      <div>{`活跃连接${props.metrics.activity.connections}`}</div>
    </div>
  )
}

const GroupLogoSelect = memo(function GroupLogoSelect(props: {
  name: string
  value: number
  onChange: (value: number) => void
}) {
  const { t } = useTranslation()
  const label = t(getChannelTypeLabel(props.value))
  return (
    <Select
      items={CHANNEL_TYPE_OPTIONS}
      value={props.value}
      onValueChange={(value) => {
        if (value !== null) props.onChange(value)
      }}
    >
      <SelectTrigger
        id='group-detail-logo'
        className='w-full'
        aria-label={`${props.name || '未命名分组'} 分组图标 ${label}`}
        title={label}
      >
        <SelectValue>
          {getLobeIcon(`${getChannelTypeIcon(props.value)}.Color`, 16)}
          {label}
        </SelectValue>
      </SelectTrigger>
      <SelectContent
        align='start'
        alignItemWithTrigger={false}
        className='max-h-80 min-w-64'
      >
        <SelectGroup>
          {CHANNEL_TYPE_OPTIONS.map((option) => (
            <SelectItem key={option.value} value={option.value}>
              {getLobeIcon(`${getChannelTypeIcon(option.value)}.Color`, 16)}
              {t(option.label)}
            </SelectItem>
          ))}
        </SelectGroup>
      </SelectContent>
    </Select>
  )
})

function GroupTypeSelect(props: {
  name: string
  value: PricingGroupType
  onChange: (value: PricingGroupType) => void
}) {
  return (
    <Select
      items={GROUP_TYPE_ITEMS}
      value={props.value}
      onValueChange={(value) => value && props.onChange(value)}
    >
      <SelectTrigger className='w-full' aria-label={`${props.name} 分组类型`}>
        <SelectValue />
      </SelectTrigger>
      <SelectContent>
        {GROUP_TYPE_ITEMS.map((item) => (
          <SelectItem key={item.value} value={item.value}>
            {item.label}
          </SelectItem>
        ))}
      </SelectContent>
    </Select>
  )
}

type GroupDetailSheetProps = {
  strategies: StrategyDraft[]
  row: GroupPricingRow
  monitor: ChannelMonitor | null
  monitorLoading: boolean
  monitorError: boolean
  onOpenChange: (open: boolean) => void
  onChange: (
    field:
      | 'groupType'
      | 'logoType'
      | 'name'
      | 'description'
      | 'enabled'
      | 'ratio'
      | 'retryMode'
      | 'strategyId'
      | 'retryTimes',
    value: string | boolean | number
  ) => void
  onModelAllowlistChange: (models: string[] | null) => void
  isPersisted: boolean
  nameInvalid: boolean
  isSaving: boolean
  isSaveDisabled: boolean
  saveError?: string
  onSave: (monitor?: ChannelMonitorFormValues) => void
}

function GroupDetailSheet(props: GroupDetailSheetProps) {
  const { t } = useTranslation()
  const displayName = props.row.name.trim()
  const { monitor } = props
  const monitorForm = useForm<
    ChannelMonitorFormInput,
    unknown,
    ChannelMonitorFormValues
  >({
    resolver: zodResolver(channelMonitorFormSchema),
    defaultValues: monitor
      ? {
          test_model: monitor.test_model,
          interval_seconds: monitor.interval_seconds,
          timeout_seconds: monitor.timeout_seconds,
          enabled: monitor.enabled,
          availability_boost_percent: monitor.availability_boost_percent,
        }
      : channelMonitorFormDefaults,
  })
  const { isDirty } = monitorForm.formState
  function submit() {
    if (!isDirty) {
      props.onSave()
      return
    }
    void monitorForm.handleSubmit((values) => props.onSave(values))()
  }

  return (
    <Sheet open onOpenChange={props.onOpenChange}>
      <SheetContent
        side='right'
        className={sideDrawerContentClassName('sm:max-w-lg')}
      >
        <SheetHeader className={sideDrawerHeaderClassName()}>
          <SheetTitle>
            {props.isPersisted ? `编辑分组：${displayName}` : '添加分组'}
          </SheetTitle>
          <SheetDescription className='sr-only'>
            分组信息、路由策略与监控设置
          </SheetDescription>
        </SheetHeader>

        <div
          inert={props.isSaving}
          className={sideDrawerFormClassName('gap-5')}
        >
          <div className='flex items-center justify-between gap-4 rounded-md border px-3 py-3'>
            <div className='min-w-0 space-y-0.5'>
              <Label htmlFor='group-detail-enabled'>启用分组</Label>
              <p className='text-muted-foreground text-xs'>
                关闭后，该分组不会提供给用户，也不会参与 API
                请求调度；现有配置和监控数据会保留。
              </p>
            </div>
            <Switch
              id='group-detail-enabled'
              checked={props.row.enabled}
              onCheckedChange={(checked) => props.onChange('enabled', checked)}
            />
          </div>
          <div className='space-y-2'>
            <Label htmlFor='group-detail-logo'>分组图标</Label>
            <GroupLogoSelect
              name={displayName}
              value={props.row.logoType}
              onChange={(value) => props.onChange('logoType', value)}
            />
            <p className='text-muted-foreground text-xs'>
              仅用于控制台的分组图标，不影响渠道路由和计费。
            </p>
          </div>
          <div className='space-y-2'>
            <Label>分组类型</Label>
            <GroupTypeSelect
              name={displayName}
              value={props.row.groupType}
              onChange={(value) => props.onChange('groupType', value)}
            />
            <p className='text-muted-foreground text-xs'>
              普通分组扣除钱包余额。订阅专属分组仅向持有对应订阅的用户开放，按分组倍率扣除订阅额度。
            </p>
          </div>
          <div className='space-y-2'>
            <Label htmlFor='group-detail-display-name'>分组名称</Label>
            <Input
              id='group-detail-display-name'
              value={props.row.name}
              aria-invalid={props.nameInvalid}
              maxLength={255}
              onChange={(event) => props.onChange('name', event.target.value)}
            />
          </div>
          <div className='space-y-2'>
            <Label htmlFor='group-detail-remark'>分组描述</Label>
            <Textarea
              id='group-detail-remark'
              rows={3}
              maxLength={255}
              value={props.row.description}
              placeholder='在创建 API Key 时展示给用户'
              onChange={(event) =>
                props.onChange('description', event.target.value)
              }
            />
            <p className='text-muted-foreground text-xs'>
              分组描述会显示在用户创建 API Key 时的分组选项中。
            </p>
          </div>
          <div className='space-y-2'>
            <Label>路由策略</Label>
            <Select
              value={props.row.strategyId}
              items={props.strategies.map((s) => ({
                value: s.id,
                label: s.name,
              }))}
              onValueChange={(value) =>
                value && props.onChange('strategyId', value)
              }
            >
              <SelectTrigger>
                <SelectValue />
              </SelectTrigger>
              <SelectContent>
                <SelectGroup>
                  {props.strategies.map((s) => (
                    <SelectItem key={s.id} value={s.id}>
                      {s.name}
                    </SelectItem>
                  ))}
                </SelectGroup>
              </SelectContent>
            </Select>
          </div>
          <div className='space-y-2'>
            <Label>重试次数</Label>
            <RetryPolicyControl
              mode={props.row.retryMode}
              retryTimes={props.row.retryTimes}
              isInvalid={
                props.row.retryMode === 'fixed' &&
                !isValidFixedRetryTimes(props.row.retryTimes)
              }
              onModeChange={(value) => props.onChange('retryMode', value)}
              onRetryTimesChange={(value) =>
                props.onChange('retryTimes', value)
              }
            />
            <p className='text-muted-foreground text-xs'>
              固定模式表示首次请求失败后允许再次尝试的次数；跟随渠道模式按当前可用渠道数与各渠道可重试次数之和计算。API
              Key 不再单独覆盖分组重试预算。
            </p>
          </div>
          <div className='space-y-2'>
            <Label htmlFor='group-detail-ratio'>{t('Ratio')}</Label>
            <Input
              id='group-detail-ratio'
              type='number'
              min={0}
              step={0.1}
              value={props.row.ratio}
              aria-invalid={!isValidGroupRatio(props.row.ratio)}
              onChange={(event) => props.onChange('ratio', event.target.value)}
            />
          </div>
          <PricingGroupModelAllowlistField
            groupName={props.isPersisted ? String(props.row.id) : null}
            value={props.row.modelAllowlist}
            onChange={props.onModelAllowlistChange}
          />
          <Separator />
          {props.monitorLoading && <p role='status'>正在加载监控配置…</p>}
          {props.monitorError && (
            <p className='text-destructive text-sm' role='alert'>
              监控配置加载失败，本次仅保存分组信息。
            </p>
          )}
          {!props.monitorLoading && !props.monitorError && (
            <ChannelMonitorFormCard
              monitor={props.monitor}
              form={monitorForm}
              group={props.isPersisted ? String(props.row.id) : null}
              allowlist={props.row.modelAllowlist}
            />
          )}
        </div>
        {props.saveError && (
          <p
            className='text-destructive px-4 pb-3 text-sm sm:px-6'
            role='alert'
          >
            {props.saveError}
          </p>
        )}
        <SheetFooter className={sideDrawerFooterClassName()}>
          <Button
            type='button'
            variant='outline'
            onClick={() => props.onOpenChange(false)}
            disabled={props.isSaving}
          >
            取消
          </Button>
          <Button
            type='button'
            onClick={submit}
            disabled={props.isSaveDisabled}
          >
            {props.isSaving ? '保存中…' : '保存分组'}
          </Button>
        </SheetFooter>
      </SheetContent>
    </Sheet>
  )
}

type RetryPolicyControlProps = {
  mode: PricingGroupRetryMode
  retryTimes: string
  isInvalid: boolean
  onModeChange: (value: PricingGroupRetryMode) => void
  onRetryTimesChange: (value: string) => void
}

function RetryPolicyControl(props: RetryPolicyControlProps) {
  return (
    <div className='flex min-w-0 items-center gap-2'>
      <Select
        items={RETRY_MODE_ITEMS}
        value={props.mode}
        onValueChange={(value) => {
          if (value === 'fixed' || value === 'follow_channels') {
            props.onModeChange(value)
          }
        }}
      >
        <SelectTrigger className='w-40'>
          <SelectValue />
        </SelectTrigger>
        <SelectContent alignItemWithTrigger={false}>
          <SelectGroup>
            <SelectItem value='fixed'>固定次数</SelectItem>
            <SelectItem value='follow_channels'>跟随渠道</SelectItem>
          </SelectGroup>
        </SelectContent>
      </Select>
      {props.mode === 'fixed' && (
        <Input
          type='number'
          min={0}
          max={MAX_GROUP_RETRY_TIMES}
          step={1}
          value={props.retryTimes}
          aria-invalid={props.isInvalid}
          onChange={(event) => props.onRetryTimesChange(event.target.value)}
          onBlur={() =>
            props.onRetryTimesChange(
              String(normalizeRetryTimes(props.retryTimes))
            )
          }
          aria-label='固定重试次数'
          className='w-20 tabular-nums'
        />
      )}
    </div>
  )
}
