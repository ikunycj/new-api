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
import { flexRender, type Row } from '@tanstack/react-table'
import { memo, type ReactNode } from 'react'
import { useTranslation } from 'react-i18next'

import { cn } from '@/lib/utils'

import { CHANNEL_STATUS } from '../constants'
import { isTagAggregateRow } from '../lib'
import type { Channel } from '../types'
import { ChannelRowActionsLayoutContext } from './channel-row-actions-context'

function ChannelMetric({
  label,
  children,
  valueClassName,
  showTitle = true,
}: {
  label: string
  children: ReactNode
  valueClassName?: string
  showTitle?: boolean
}) {
  return (
    <div className='flex min-w-0 items-center justify-between gap-2'>
      <span
        className='text-muted-foreground min-w-0 truncate text-[11px] font-medium select-none'
        title={showTitle ? label : undefined}
      >
        {label}
      </span>
      <div
        className={cn(
          'flex min-w-0 flex-1 justify-end overflow-hidden text-right text-sm',
          valueClassName
        )}
      >
        {children ?? <span className='text-muted-foreground'>-</span>}
      </div>
    </div>
  )
}

/**
 * Bespoke channel card for the card view. Reuses every column's existing cell
 * renderer via `flexRender`, so the table's information and interactions are
 * preserved: row selection, provider/multi-key/IO.NET type badge, id,
 * name/remark + warning icons, status (with tooltips), groups
 * and price multiplier spinners, channel cost/usage, response/test
 * times, 24-hour probe rate, tag
 * expand-collapse, and the per-row (or per-tag) actions menu.
 */
function ChannelCardComponent({
  row,
  isSelected,
}: {
  row: Row<Channel>
  isSelected: boolean
}) {
  const { t } = useTranslation()
  const isTagRow = isTagAggregateRow(row.original)
  const cells = row.getAllCells()

  const renderCell = (id: string) => {
    const cell = cells.find((c) => c.column.id === id)
    if (!cell || !cell.column.columnDef.cell) {
      return null
    }
    return flexRender(cell.column.columnDef.cell, cell.getContext())
  }

  const fieldLabels: Record<string, string> = {
    daily_cost_quota: t('Daily cost'),
    daily_tokens: t('Daily Usage'),
    daily_cache_hit_rate: t('Daily cache hits'),
    response_time: t('Response'),
    test_time: t('Last tested'),
    price_multiplier: t('Channel price multiplier'),
    priority_score: t('Priority score'),
    test_model: t('Test Model'),
    upstream_max_retries: t('Retry Times'),
    max_concurrency: t('Concurrency'),
    last_24h_probe_success_rate: t('24h success rate'),
    last_test_ttft_ms: t('TTFT'),
  }

  const selectCell = renderCell('select')
  const nameCell = renderCell('name')
  const statusCell = renderCell('status')
  const actionsCell = renderCell('actions')
  const costCell = renderCell('daily_cost_quota')
  const tokenUsageCell = renderCell('daily_tokens')
  const cacheHitCell = renderCell('daily_cache_hit_rate')
  const responseCell = renderCell('response_time')
  const priceMultiplierCell = renderCell('price_multiplier')
  const priorityScoreCell = renderCell('priority_score')
  const testModelCell = renderCell('test_model')
  const upstreamMaxRetriesCell = renderCell('upstream_max_retries')
  const concurrencyCell = renderCell('max_concurrency')
  const testCell = renderCell('test_time')
  const probeSuccessRateCell = renderCell('last_24h_probe_success_rate')
  const lastTestTTFTCell = renderCell('last_test_ttft_ms')
  const groupCell = renderCell('group')

  // In card view the enable/disable state is already conveyed by the inline
  // power toggle, so the plain "Enabled"/"Disabled" badge is redundant. Keep
  // only the informative states (e.g. auto-disabled, unknown) and tag rows.
  const showStatusBadge =
    isTagRow ||
    (row.original.status !== CHANNEL_STATUS.ENABLED &&
      row.original.status !== CHANNEL_STATUS.MANUAL_DISABLED)

  return (
    <ChannelRowActionsLayoutContext.Provider value='card'>
      <div
        data-state={isSelected ? 'selected' : undefined}
        className='flex flex-col gap-2'
      >
        <div className='flex items-start justify-between gap-2'>
          <div className='flex min-w-0 flex-1 items-center gap-2'>
            {!isTagRow && selectCell && (
              <span className='shrink-0'>{selectCell}</span>
            )}
            <div className='min-w-0 text-sm leading-tight'>{nameCell}</div>
          </div>
          <div className='flex shrink-0 items-center gap-1.5'>
            {showStatusBadge && statusCell}
            {actionsCell}
          </div>
        </div>

        <div className='flex min-w-0 flex-col gap-2 overflow-hidden'>
          <ChannelMetric label={fieldLabels.test_model}>
            {testModelCell}
          </ChannelMetric>

          <div className='grid grid-cols-1 gap-x-4 gap-y-1 sm:grid-cols-2'>
            <ChannelMetric label={fieldLabels.priority_score}>
              {priorityScoreCell}
            </ChannelMetric>
            <ChannelMetric label={fieldLabels.last_test_ttft_ms}>
              {lastTestTTFTCell}
            </ChannelMetric>
            <ChannelMetric label={fieldLabels.test_time}>
              {testCell}
            </ChannelMetric>
            <ChannelMetric
              label={fieldLabels.daily_cost_quota}
              showTitle={false}
            >
              {costCell}
            </ChannelMetric>
            <ChannelMetric label={fieldLabels.daily_tokens} showTitle={false}>
              {tokenUsageCell}
            </ChannelMetric>
            <ChannelMetric
              label={fieldLabels.daily_cache_hit_rate}
              showTitle={false}
            >
              {cacheHitCell}
            </ChannelMetric>
            <ChannelMetric label={fieldLabels.response_time}>
              {responseCell}
            </ChannelMetric>
            <ChannelMetric label={fieldLabels.price_multiplier}>
              {priceMultiplierCell}
            </ChannelMetric>
            <ChannelMetric label={fieldLabels.last_24h_probe_success_rate}>
              {probeSuccessRateCell}
            </ChannelMetric>
            <ChannelMetric label={fieldLabels.upstream_max_retries}>
              {upstreamMaxRetriesCell}
            </ChannelMetric>
            <ChannelMetric label={fieldLabels.max_concurrency}>
              {concurrencyCell}
            </ChannelMetric>
          </div>
        </div>

        <div className='-mt-0.5 min-w-0'>{groupCell}</div>
        {!isTagRow && row.original.tag && (
          <ChannelMetric label={t('Tag')}>{renderCell('tag')}</ChannelMetric>
        )}
      </div>
    </ChannelRowActionsLayoutContext.Provider>
  )
}

/**
 * Memoized so each card only re-renders when its own react-table row reference
 * changes, instead of every card re-rendering whenever the parent table state
 * (filters, pagination, sensitive toggle, etc.) updates.
 */
export const ChannelCard = memo(ChannelCardComponent)
