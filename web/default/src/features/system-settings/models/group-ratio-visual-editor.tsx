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
import type { ColumnDef } from '@tanstack/react-table'
import i18next from 'i18next'
import { GripVertical } from 'lucide-react'
import { useState, useRef, useMemo, memo } from 'react'
import { useForm, useWatch } from 'react-hook-form'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { ConfirmDialog } from '@/components/confirm-dialog'
import {
  DataTablePage,
  TruncatedCell,
  useDataTable,
} from '@/components/data-table'
import {
  sideDrawerContentClassName,
  sideDrawerFooterClassName,
  sideDrawerFormClassName,
  sideDrawerHeaderClassName,
} from '@/components/drawer-layout'
import { GroupTags } from '@/components/group-tags'
import { Button } from '@/components/ui/button'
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
import { TableCell, TableRow } from '@/components/ui/table'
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
  GroupIQTestEngine,
  GroupIQTestResult,
  PricingGroupMetrics,
} from '@/features/channel-monitors/types'
import { CHANNEL_TYPE_OPTIONS } from '@/features/channels/constants'
import { CHANNEL_TYPE_ADVANCED_CUSTOM } from '@/features/channels/lib/advanced-custom'
import {
  getChannelTypeIcon,
  getChannelTypeLabel,
} from '@/features/channels/lib/channel-utils'
import { useMediaQuery } from '@/hooks'
import { formatQuota } from '@/lib/format'
import type { PricingGroupTag } from '@/lib/group-tags'
import { getLobeIcon } from '@/lib/lobe-icon'
import { cn } from '@/lib/utils'

import {
  getPricingGroupAvailableModels,
  getPricingGroupIQTest,
  runPricingGroupIQTest,
} from '../api'
import { usePricingGroupChange } from '../hooks/use-pricing-group-catalog'
import type { PricingGroupCatalog } from '../types'
import { DefaultIQTestSection } from './default-iq-test-section'
import { PricingGroupModelAllowlistField } from './pricing-group-model-allowlist-field'
import { PricingGroupTagField } from './pricing-group-tag-field'
import {
  strategyDraftsFromConfiguration,
  type StrategyDraft,
} from './routing-strategy-utils'

type GroupPricingRow = {
  id: number
  groupType: PricingGroupType
  logoType: number
  name: string
  description: string
  tagIds: number[]
  modelAllowlist: string[] | null
  enabled: boolean
  ratio: string
  retryMode: PricingGroupRetryMode
  retryTimes: string
  strategyId: string
  showDefaultIQTest: boolean
  defaultIQTestId: number | null
}

type PricingGroupType = 'normal' | 'subscription'

type PricingGroupRetryMode = 'fixed' | 'follow_channels'

type GroupPricingEditorState = {
  rows: GroupPricingRow[]
  strategies: StrategyDraft[]
}

const EMPTY_CHANNEL_MONITORS: ChannelMonitor[] = []
const EMPTY_PRICING_GROUP_METRICS: PricingGroupMetrics[] = []
const DEFAULT_GROUP_RETRY_TIMES = 3
const MAX_GROUP_RETRY_TIMES = 100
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
  if (!row.name.trim()) return i18next.t('Enter a group name')
  if (!isValidGroupRatio(row.ratio)) {
    return i18next.t('Enter a nonnegative multiplier')
  }
  if (!strategies.some((strategy) => strategy.id === row.strategyId)) {
    return i18next.t('Select a valid routing strategy')
  }
  if (row.modelAllowlist?.length === 0) {
    return i18next.t('Select at least one model when the allowlist is enabled')
  }
  if (row.retryMode === 'fixed' && !isValidFixedRetryTimes(row.retryTimes)) {
    return i18next.t('Fixed retries must be a whole number between 0 and 100')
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
      tagIds: group.tag_ids,
      groupType: group.group_type,
      logoType: group.logo_type,
      ratio: String(group.ratio),
      enabled: group.enabled,
      retryMode: group.retry_mode,
      retryTimes: String(group.retry_times),
      strategyId: group.strategy_id,
      modelAllowlist: group.model_allowlist,
      showDefaultIQTest: group.show_default_iq_test,
      defaultIQTestId: group.default_iq_test_id,
    })),
    strategies: strategyDraftsFromConfiguration(catalog),
  }
}

function serializeGroup(
  row: GroupPricingRow
): PricingGroupCatalog['groups'][number] {
  return {
    id: row.id,
    name: row.name.trim(),
    description: row.description.trim(),
    tag_ids: row.tagIds,
    group_type: row.groupType,
    logo_type: row.logoType,
    ratio: Number(row.ratio),
    enabled: row.enabled,
    retry_mode: row.retryMode,
    retry_times:
      row.retryMode === 'fixed' ? normalizeRetryTimes(row.retryTimes) : 0,
    strategy_id: row.strategyId,
    model_allowlist: row.modelAllowlist,
    show_default_iq_test: row.showDefaultIQTest,
    default_iq_test_id: row.defaultIQTestId,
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
  const compact = useMediaQuery('(max-width: 639px)')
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
  const [deletion, setDeletion] = useState<{ id: number; name: string } | null>(
    null
  )
  const save = usePricingGroupChange({
    onSuccess: () => {
      setDetailRow(null)
      setDeletion(null)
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
    ? t('Duplicate group name')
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
      if (result.result.success) toast.success(t('Availability test succeeded'))
      else toast.error(t('Availability test failed'))
    },
    onError: (error) =>
      toast.error(error.message || t('Availability test failed')),
  })

  function addRow() {
    save.reset()
    const existingNames = new Set(currentRows.map((row) => row.name.trim()))
    let index = 1
    let name = t('Group {{name}}', { name: index })
    while (existingNames.has(name)) {
      index += 1
      name = t('Group {{name}}', { name: index })
    }
    setDetailRow({
      id: 0,
      groupType: 'normal',
      logoType: CHANNEL_TYPE_ADVANCED_CUSTOM,
      name,
      description: '',
      tagIds: [],
      modelAllowlist: null,
      enabled: true,
      ratio: '1',
      retryMode: 'follow_channels',
      retryTimes: '0',
      strategyId: currentStrategies[0]?.id ?? '',
      showDefaultIQTest: false,
      defaultIQTestId: null,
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

  const columns: ColumnDef<GroupPricingRow>[] = [
    { id: 'id', header: 'ID', size: compact ? 64 : 88 },
    {
      id: 'name',
      header: compact ? t('Groups / tags') : t('Group Name'),
      size: 160,
    },
    ...(compact ? [] : [{ id: 'tags', header: t('Tags'), size: 192 }]),
    { id: 'groupType', header: t('Group type'), size: 88 },
    { id: 'description', header: t('Group description'), size: 196 },
    { id: 'models', header: t('Model'), size: 176 },
    { id: 'ratio', header: t('Ratio'), size: 64 },
    { id: 'usage', header: t('Usage'), size: 160 },
    { id: 'channels', header: t('Channel count'), size: 104 },
    {
      id: 'activity',
      size: 88,
      header: () => (
        <TooltipProvider>
          <Tooltip>
            <TooltipTrigger
              render={
                <span className='inline-flex cursor-default items-center gap-1' />
              }
            >
              {t('Active users')}
              <HugeiconsIcon
                icon={InformationCircleIcon}
                aria-hidden='true'
                className='size-3.5'
              />
            </TooltipTrigger>
            <TooltipContent className='max-w-xs whitespace-normal data-open:duration-100'>
              {t(
                'Active users counts distinct users with ongoing requests. Active connections counts those requests. Both exclude completed or timed-out requests.'
              )}
            </TooltipContent>
          </Tooltip>
        </TooltipProvider>
      ),
    },
    { id: 'monitor', header: t('Group monitoring'), size: 176 },
    { id: 'actions', header: t('Actions'), meta: { pinned: 'right' } },
  ]
  // Drag targets and keyboard moves use positions in the full saved group order.
  const { table } = useDataTable({
    data: currentRows,
    columns,
    getRowId: (row) => String(row.id),
    enableRowSelection: false,
    withPaginationRowModel: false,
    withSortedRowModel: false,
    withFilteredRowModel: false,
  })

  return (
    <>
      <DataTablePage
        table={table}
        columns={columns}
        hideMobile
        showPagination={false}
        emptyTitle={t('No groups yet. Add a group to get started.')}
        emptyDescription=''
        toolbar={
          <div
            className='flex items-center justify-between gap-2'
            aria-busy={isSaving}
          >
            <span className='text-muted-foreground text-sm'>
              {t('Groups ({{amount}})', { amount: currentRows.length })}
            </span>
            <Button disabled={isSaving} onClick={addRow}>
              <HugeiconsIcon icon={Add01Icon} data-icon='inline-start' />
              {t('Add group')}
            </Button>
          </div>
        }
        getColumnClassName={(id) => {
          if (id === 'id') return 'pl-11'
          if (id === 'actions') return 'text-right pr-4'
        }}
        afterTable={
          <>
            {monitorsQuery.isError && (
              <p className='text-destructive text-sm'>
                {t('Failed to load group monitoring')}{' '}
                {monitorsQuery.error.message}
                <Button
                  variant='ghost'
                  size='sm'
                  onClick={() => void monitorsQuery.refetch()}
                >
                  {t('Retry')}
                </Button>
              </p>
            )}

            {metricsQuery.isError && (
              <p className='text-destructive text-sm'>
                {t('Failed to load group metrics')} {metricsQuery.error.message}
              </p>
            )}
          </>
        }
        renderRow={({ original: row, index }, { getCellClassName }) => {
          const tags = row.tagIds.length > 0 && (
            <GroupTags
              className='w-full align-middle'
              tags={catalog.tags.filter((tag) => row.tagIds.includes(tag.id))}
            />
          )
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
                    aria-label={t('Reorder {{name}}', { name: row.name })}
                    aria-keyshortcuts='ArrowUp ArrowDown'
                    title={t('Drag to reorder')}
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
                      event.currentTarget.setPointerCapture(event.pointerId)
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
                        !event.currentTarget.hasPointerCapture(event.pointerId)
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
                      const center = source.top + height / 2 + current.offset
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
                        !event.currentTarget.hasPointerCapture(event.pointerId)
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
                        !window.matchMedia('(prefers-reduced-motion: reduce)')
                          .matches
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
                      gesture.current?.element.style.removeProperty('--drag-y')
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
                      moveRow(index, index + (event.key === 'ArrowUp' ? -1 : 1))
                    }}
                  >
                    <GripVertical className='size-4' aria-hidden='true' />
                  </button>
                  {row.id}
                </div>
              </TableCell>
              <TableCell className='max-w-40'>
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
                  <span className='truncate font-medium' title={row.name}>
                    {row.name || t('Unnamed group')}
                  </span>
                  {!row.enabled && (
                    <span className='text-muted-foreground shrink-0 text-xs'>
                      {t('Disabled')}
                    </span>
                  )}
                </div>
                {compact && tags && <div className='mt-1'>{tags}</div>}
              </TableCell>
              {!compact && (
                <TableCell className='text-muted-foreground max-w-48'>
                  {tags || '—'}
                </TableCell>
              )}
              <TableCell>
                {row.groupType === 'subscription'
                  ? t('Subscription only')
                  : t('Regular')}
              </TableCell>
              <TableCell className='text-muted-foreground max-w-56'>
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
                  models={row.enabled ? modelsQuery.data?.[row.id] : undefined}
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
                    {t('View channels')}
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
              <TableCell className={getCellClassName('actions')}>
                <div className='flex justify-end gap-1 max-sm:[&>button]:px-1'>
                  <Button
                    type='button'
                    variant='ghost'
                    size='sm'
                    disabled={!monitor || isRunning}
                    onClick={() => {
                      if (monitor) runMonitorMutation.mutate(monitor.id)
                    }}
                    aria-label={t('Test')}
                  >
                    {isRunning && <Spinner data-icon='inline-start' />}
                    {t('Test')}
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
                    aria-label={t('Edit')}
                  >
                    {t('Edit')}
                  </Button>
                  <Button
                    type='button'
                    variant='ghost'
                    size='icon-sm'
                    disabled={isSaving}
                    onClick={() => {
                      save.reset()
                      setDeletion({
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
        }}
      />

      {detailRow && (
        <GroupDetailSheet
          key={detailMonitor?.id ?? 'unconfigured'}
          monitorLoading={detailRow.id > 0 && monitorsQuery.isPending}
          monitorError={
            detailRow.id > 0 && monitorsQuery.isError && !monitorsQuery.data
          }
          strategies={currentStrategies}
          tags={catalog.tags}
          row={detailRow}
          monitor={detailMonitor}
          isSaving={isSaving}
          isSaveDisabled={isSaving || !!groupError}
          saveError={groupError || saveError}
          onSave={(defaultIQTestId, monitor) => {
            save.mutate({
              kind: 'group',
              group: serializeGroup({ ...detailRow, defaultIQTestId }),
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
          onTagsChange={(tagIds) => {
            save.reset()
            setDetailRow({ ...detailRow, tagIds })
          }}
          isPersisted={detailRow.id > 0}
          nameInvalid={!detailRow.name.trim() || !!duplicateName}
        />
      )}
      <ConfirmDialog
        open={deletion !== null}
        onOpenChange={(open) => {
          if (!open && !isSaving) setDeletion(null)
        }}
        title={t('Delete group?')}
        desc={t(
          'This will immediately delete the group, its monitoring settings and its monitoring history.'
        )}
        destructive
        isLoading={isSaving}
        confirmText={t('Delete')}
        handleConfirm={() => {
          if (deletion) save.mutate({ kind: 'deleteGroup', id: deletion.id })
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
  const { t } = useTranslation()

  if (props.isLoading) {
    return (
      <span className='text-muted-foreground text-xs'>{t('Loading...')}</span>
    )
  }
  if (!props.metrics) {
    return <span className='text-muted-foreground text-xs'>-</span>
  }
  return (
    <div className='space-y-0.5 text-xs leading-5'>
      <div>
        <span className='text-muted-foreground'>{t('Today:')}</span>
        <span className='font-medium'>
          {formatMetricTokens(props.metrics.usage.today.tokens)}/
          {formatQuota(props.metrics.usage.today.quota)}
        </span>
      </div>
      <div>
        <span className='text-muted-foreground'>{t('Yesterday:')}</span>
        <span className='font-medium'>
          {formatMetricTokens(props.metrics.usage.yesterday.tokens)}/
          {formatQuota(props.metrics.usage.yesterday.quota)}
        </span>
      </div>
      <div>
        <span className='text-muted-foreground'>{t('Cumulative:')}</span>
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
  const { t } = useTranslation()

  if (isLoading) return <Spinner className='size-4' />
  if (hasError) {
    return <span className='text-destructive'>{t('Loading failed')}</span>
  }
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
  const { t } = useTranslation()

  if (props.isLoading) {
    return (
      <span className='text-muted-foreground text-xs'>{t('Loading...')}</span>
    )
  }
  if (!props.metrics) {
    return <span className='text-muted-foreground text-xs'>-</span>
  }
  return (
    <div className='space-y-0.5 text-xs leading-5'>
      <div>
        <span className='text-muted-foreground'>{t('Available:')}</span>
        <span className='font-semibold'>
          {t('Channels ({{amount}})', {
            amount: props.metrics.channels.available,
          })}
        </span>
      </div>
      <div>
        <span className='text-muted-foreground'>{t('Total:')}</span>
        <span className='font-medium'>
          {t('Channels ({{amount}})', { amount: props.metrics.channels.total })}
        </span>
      </div>
    </div>
  )
}

function GroupActivityCell(props: GroupMetricCellProps) {
  const { t } = useTranslation()

  if (props.isLoading) {
    return (
      <span className='text-muted-foreground text-xs'>{t('Loading...')}</span>
    )
  }
  if (!props.metrics) {
    return <span className='text-muted-foreground text-xs'>-</span>
  }
  return (
    <div
      className='text-xs leading-5 font-medium'
      title={t('Connections count requests currently being processed')}
    >
      <div>
        {t('Active users {{value}}', { value: props.metrics.activity.users })}
      </div>
      <div>
        {t('Active connections {{value}}', {
          value: props.metrics.activity.connections,
        })}
      </div>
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
        aria-label={t('{{name}} group icon {{icon}}', {
          name: props.name || t('Unnamed group'),
          icon: label,
        })}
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
  const { t } = useTranslation()

  const groupTypeItems = [
    { value: 'normal', label: t('Regular') },
    { value: 'subscription', label: t('Subscription only') },
  ] as const

  return (
    <Select
      items={groupTypeItems}
      value={props.value}
      onValueChange={(value) => value && props.onChange(value)}
    >
      <SelectTrigger
        className='w-full'
        aria-label={t('Group type for {{name}}', { name: props.name })}
      >
        <SelectValue />
      </SelectTrigger>
      <SelectContent>
        {groupTypeItems.map((item) => (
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
  tags: PricingGroupTag[]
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
      | 'retryTimes'
      | 'showDefaultIQTest',
    value: string | boolean | number
  ) => void
  onModelAllowlistChange: (models: string[] | null) => void
  onTagsChange: (tagIds: number[]) => void
  isPersisted: boolean
  nameInvalid: boolean
  isSaving: boolean
  isSaveDisabled: boolean
  saveError?: string
  onSave: (
    defaultIQTestId: number | null,
    monitor?: ChannelMonitorFormValues
  ) => void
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
  const scheduled = useWatch({ control: monitorForm.control, name: 'enabled' })
  const [draft, setDraft] = useState<GroupIQTestResult | null>(null)
  const savedIQ = useQuery({
    queryKey: [
      'pricing-group-iq-test',
      props.row.id,
      props.row.defaultIQTestId,
    ],
    queryFn: () => getPricingGroupIQTest(props.row.id),
    enabled: props.isPersisted,
    retry: false,
  })
  const iqTest = useMutation({
    mutationFn: (input: { engine: GroupIQTestEngine; model: string }) =>
      runPricingGroupIQTest(props.row.id, input.engine, input.model),
    onSuccess: setDraft,
    onError: (error) =>
      toast.error(error.message || t('Could not run the default IQ test')),
  })
  function submit() {
    const resultId = draft?.id ?? props.row.defaultIQTestId
    if (!isDirty) {
      props.onSave(resultId)
      return
    }
    void monitorForm.handleSubmit((values) => props.onSave(resultId, values))()
  }

  return (
    <Sheet open onOpenChange={props.onOpenChange}>
      <SheetContent
        side='right'
        className={sideDrawerContentClassName('sm:max-w-lg')}
      >
        <SheetHeader className={sideDrawerHeaderClassName()}>
          <SheetTitle>
            {props.isPersisted
              ? t('Edit group {{name}}', { name: displayName })
              : t('Add Group')}
          </SheetTitle>
          <SheetDescription className='sr-only'>
            {t('Group information, routing strategy and monitoring')}
          </SheetDescription>
        </SheetHeader>

        <div
          inert={props.isSaving}
          className={sideDrawerFormClassName('gap-5')}
        >
          <div className='flex items-center justify-between gap-4 rounded-md border px-3 py-3'>
            <div className='min-w-0 space-y-0.5'>
              <Label htmlFor='group-detail-enabled'>{t('Enable group')}</Label>
              <p className='text-muted-foreground text-xs'>
                {t(
                  'Disabled groups are unavailable to users and excluded from API routing. Their settings and monitoring data are retained.'
                )}
              </p>
            </div>
            <Switch
              id='group-detail-enabled'
              checked={props.row.enabled}
              onCheckedChange={(checked) => props.onChange('enabled', checked)}
            />
          </div>
          <div className='space-y-2'>
            <Label htmlFor='group-detail-logo'>{t('Group icon')}</Label>
            <GroupLogoSelect
              name={displayName}
              value={props.row.logoType}
              onChange={(value) => props.onChange('logoType', value)}
            />
            <p className='text-muted-foreground text-xs'>
              {t(
                'The icon appears in the dashboard and model catalog. It has no effect on routing or billing.'
              )}
            </p>
          </div>
          <div className='space-y-2'>
            <Label>{t('Group type')}</Label>
            <GroupTypeSelect
              name={displayName}
              value={props.row.groupType}
              onChange={(value) => props.onChange('groupType', value)}
            />
            <p className='text-muted-foreground text-xs'>
              {t(
                'Regular groups charge the wallet. Subscription groups require a matching subscription and deduct its quota using the group multiplier.'
              )}
            </p>
          </div>
          <div className='space-y-2'>
            <Label htmlFor='group-detail-display-name'>{t('Group Name')}</Label>
            <Input
              id='group-detail-display-name'
              value={props.row.name}
              aria-invalid={props.nameInvalid}
              maxLength={255}
              onChange={(event) => props.onChange('name', event.target.value)}
            />
          </div>
          <div className='space-y-2'>
            <Label htmlFor='group-detail-remark'>
              {t('Group description')}
            </Label>
            <Textarea
              id='group-detail-remark'
              rows={3}
              maxLength={255}
              value={props.row.description}
              placeholder={t('Shown when users create an API key')}
              onChange={(event) =>
                props.onChange('description', event.target.value)
              }
            />
            <p className='text-muted-foreground text-xs'>
              {t(
                'Users see this description when choosing groups for a new API key.'
              )}
            </p>
          </div>
          <PricingGroupTagField
            tags={props.tags}
            value={props.row.tagIds}
            onChange={props.onTagsChange}
          />
          <div className='space-y-2'>
            <Label>{t('Routing Strategy')}</Label>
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
            <Label>{t('Retry Times')}</Label>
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
              {t(
                'Fixed retries set the number of attempts after the first failure. Follow channels adds the available channel count to the sum of their retries. API keys no longer override the group retry budget.'
              )}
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
          {props.monitorLoading && (
            <p role='status'>{t('Loading monitoring settings…')}</p>
          )}
          {props.monitorError && (
            <p className='text-destructive text-sm' role='alert'>
              {t(
                'Could not load monitoring settings. Only group information will be saved.'
              )}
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
          <Separator />
          <DefaultIQTestSection
            groupId={props.row.id}
            groupName={displayName}
            enabled={props.row.showDefaultIQTest}
            onEnabledChange={(enabled) =>
              props.onChange('showDefaultIQTest', enabled)
            }
            saved={savedIQ.data?.result}
            scheduled={scheduled}
            defaultModel={monitor?.test_model}
            models={(savedIQ.data?.test_models ?? []).filter(
              (name) =>
                !props.row.modelAllowlist ||
                props.row.modelAllowlist.includes(name)
            )}
            modelsStatus={savedIQ.status}
            draft={draft}
            running={iqTest.isPending ? iqTest.variables.engine : null}
            onRun={iqTest.mutate}
          />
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
            {t('Cancel')}
          </Button>
          <Button
            type='button'
            onClick={submit}
            disabled={props.isSaveDisabled || iqTest.isPending}
          >
            {props.isSaving ? t('Saving…') : t('Save group')}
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
  const { t } = useTranslation()

  const retryModeItems = [
    { value: 'fixed', label: t('Fixed retries') },
    { value: 'follow_channels', label: t('Follow channels') },
  ] as const

  return (
    <div className='flex min-w-0 items-center gap-2'>
      <Select
        items={retryModeItems}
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
            <SelectItem value='fixed'>{t('Fixed retries')}</SelectItem>
            <SelectItem value='follow_channels'>
              {t('Follow channels')}
            </SelectItem>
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
          aria-label={t('Fixed retry count')}
          className='w-20 tabular-nums'
        />
      )}
    </div>
  )
}
