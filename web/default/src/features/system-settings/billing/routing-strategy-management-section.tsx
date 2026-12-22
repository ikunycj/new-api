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
import { Add01Icon, Delete02Icon } from '@hugeicons/core-free-icons'
import { HugeiconsIcon } from '@hugeicons/react'
import type { ColumnDef, ColumnFiltersState } from '@tanstack/react-table'
import { useMemo, useState } from 'react'

import { ConfirmDialog } from '@/components/confirm-dialog'
import { DataTablePage, useDataTable } from '@/components/data-table'
import { Button } from '@/components/ui/button'
import {
  Tooltip,
  TooltipContent,
  TooltipTrigger,
} from '@/components/ui/tooltip'

import {
  usePricingGroupCatalog,
  usePricingGroupChange,
} from '../hooks/use-pricing-group-catalog'
import {
  STRATEGY_LIMIT_FIELDS,
  serializeStrategy,
  strategyDraftsFromConfiguration,
  type StrategyDraft,
} from '../models/routing-strategy-utils'
import {
  STRATEGY_WEIGHT_FIELDS,
  strategyWeightPercentages,
} from '../models/routing-strategy-weights'
import { GroupNamesCell } from './group-names-cell'
import { RoutingStrategySheet } from './routing-strategy-sheet'

function createStrategyDraft(strategies: StrategyDraft[]): StrategyDraft {
  const existingNames = new Set(strategies.map((strategy) => strategy.name))
  let name = '新策略'
  let index = 2
  while (existingNames.has(name)) {
    name = `新策略 ${index}`
    index += 1
  }
  return {
    id: '',
    name,
    minMultiplier: '',
    maxMultiplier: '',
    minDailyCacheHitRate: '',
    maxRecentTestTTFTMs: '',
    priceWeight: '40',
    availabilityWeight: '40',
    loadWeight: '20',
    ttftWeight: '0',
    recentTestTTFTWeight: '0',
    iqTestConfidenceWeight: '0',
    dailyCacheHitRateWeight: '0',
  }
}

function formatLimits(strategy: StrategyDraft): string[] {
  return STRATEGY_LIMIT_FIELDS.flatMap(([label, field, unit]) =>
    strategy[field] ? [`${label} ${strategy[field]}${unit}`] : []
  )
}

export function RoutingStrategyManagementSection() {
  const catalogQuery = usePricingGroupCatalog()
  const [columnFilters, setColumnFilters] = useState<ColumnFiltersState>([])
  const [strategyDraft, setStrategyDraft] = useState<StrategyDraft | null>(null)
  const [deletion, setDeletion] = useState<{ id: string; name: string } | null>(
    null
  )
  const strategies = useMemo(
    () =>
      catalogQuery.data
        ? strategyDraftsFromConfiguration(catalogQuery.data)
        : [],
    [catalogQuery.data]
  )
  const rows = useMemo(() => {
    const result = new Map<string, string[]>()
    for (const group of catalogQuery.data?.groups ?? []) {
      const names = result.get(group.strategy_id) ?? []
      names.push(group.name || String(group.id))
      result.set(group.strategy_id, names)
    }
    return strategies.map((strategy) => ({
      strategy,
      groups: result.get(strategy.id) ?? [],
      percentages: strategyWeightPercentages(strategy),
    }))
  }, [strategies, catalogQuery.data?.groups])
  const save = usePricingGroupChange({
    onSuccess: () => {
      setColumnFilters([])
      setStrategyDraft(null)
      setDeletion(null)
    },
  })
  const saveError = save.error?.message

  type StrategyRow = (typeof rows)[number]
  const columns: ColumnDef<StrategyRow>[] = [
    {
      id: 'name',
      header: '策略名称',
      accessorFn: (row) => row.strategy.name,
      size: 125,
      enableHiding: false,
      meta: { mobileTitle: true },
      cell: ({ getValue }) => (
        <div className='font-medium'>{getValue<string>()}</div>
      ),
    },
    {
      id: 'groups',
      header: '引用分组',
      size: 168,
      accessorFn: (row) => row.groups.length,
      cell: ({ row }) => (
        <GroupNamesCell groups={row.original.groups} emptyLabel='未引用' />
      ),
    },
    ...STRATEGY_WEIGHT_FIELDS.map(
      ([label, field], index): ColumnDef<StrategyRow> => ({
        id: field,
        header: label,
        size: label.length > 4 ? 118 : 68,
        accessorFn: (row) => row.percentages?.[index],
        cell: ({ row }) => {
          const value = row.original.percentages?.[index]
          return value === undefined ? '—' : `${Number(value.toFixed(2))}%`
        },
      })
    ),
    {
      id: 'limits',
      header: '限制条件',
      size: 128,
      enableSorting: false,
      accessorFn: (row) => formatLimits(row.strategy),
      cell: ({ getValue }) => {
        const limits = getValue<string[]>()
        if (!limits.length) return '未设置限制'

        return (
          <Tooltip
            onOpenChange={(open, details) => {
              if (!open || limits.length > 1) return
              const { trigger } = details
              if (trigger && trigger.scrollWidth <= trigger.clientWidth) {
                details.cancel()
              }
            }}
          >
            <TooltipTrigger
              type='button'
              delay={100}
              className='block max-w-28 cursor-default truncate text-left'
            >
              {limits[0]}
              {limits.length > 1 && ' ...'}
            </TooltipTrigger>
            <TooltipContent className='leading-5 break-all whitespace-pre-wrap'>
              {limits.join('\n')}
            </TooltipContent>
          </Tooltip>
        )
      },
    },
    {
      id: 'actions',
      header: '操作',
      meta: { pinned: 'right' },
      cell: ({ row }) => {
        const { strategy, groups } = row.original
        const canDelete = groups.length === 0 && strategies.length > 1
        let deleteTitle = '删除策略'
        if (groups.length > 0) {
          deleteTitle = '请先修改引用此策略的分组'
        } else if (strategies.length === 1) {
          deleteTitle = '至少保留一个策略'
        }
        return (
          <div className='flex justify-end gap-1'>
            <Button
              variant='ghost'
              size='sm'
              disabled={save.isPending}
              onClick={() => {
                save.reset()
                setStrategyDraft({ ...strategy })
              }}
            >
              编辑
            </Button>
            <Button
              variant='ghost'
              size='icon-sm'
              aria-label='删除策略'
              title={deleteTitle}
              disabled={save.isPending || !canDelete}
              onClick={() =>
                setDeletion({
                  id: strategy.id,
                  name: strategy.name,
                })
              }
            >
              <HugeiconsIcon icon={Delete02Icon} />
            </Button>
          </div>
        )
      },
    },
  ]
  const { table } = useDataTable({
    data: rows,
    columns,
    getRowId: (row) => row.strategy.id,
    enableRowSelection: false,
    columnFilters,
    onColumnFiltersChange: setColumnFilters,
  })

  if (catalogQuery.isPending) return <p>正在加载调度策略…</p>
  if (catalogQuery.isError) {
    return (
      <div className='flex min-h-40 flex-col items-center justify-center gap-3 text-center'>
        <p role='alert' className='text-destructive text-sm'>
          调度策略加载失败：{catalogQuery.error.message}
        </p>
        <Button
          variant='outline'
          size='sm'
          onClick={() => void catalogQuery.refetch()}
        >
          重试
        </Button>
      </div>
    )
  }

  return (
    <>
      <DataTablePage
        table={table}
        columns={columns}
        emptyTitle={strategies.length ? '没有匹配的策略' : '暂无策略'}
        emptyDescription={
          strategies.length
            ? '试试其他策略名称。'
            : '点击「添加策略」创建第一个策略。'
        }
        tableHeaderClassName='[&_button]:pe-0 [&_svg]:ms-0'
        getColumnClassName={(id) => {
          if (id === 'actions') return 'text-right pr-4'
          if (id === 'groups') return 'max-w-56'
        }}
        toolbarProps={{
          searchKey: 'name',
          searchPlaceholder: '搜索策略名称',
          preActions: (
            <Button
              type='button'
              aria-haspopup='dialog'
              disabled={save.isPending}
              onClick={() => {
                save.reset()
                setStrategyDraft(createStrategyDraft(strategies))
              }}
            >
              <HugeiconsIcon icon={Add01Icon} data-icon='inline-start' />
              添加策略
            </Button>
          ),
        }}
      />
      {strategyDraft && (
        <RoutingStrategySheet
          strategy={strategyDraft}
          duplicate={strategies.some(
            (item) =>
              item.id !== strategyDraft.id &&
              item.name === strategyDraft.name.trim()
          )}
          isSaving={save.isPending}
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
          if (!open && !save.isPending) setDeletion(null)
        }}
        title='确认删除策略？'
        desc={`确认后立即删除策略“${deletion?.name ?? ''}”。`}
        destructive
        isLoading={save.isPending}
        confirmText='删除'
        handleConfirm={() => {
          if (deletion) save.mutate({ kind: 'deleteStrategy', id: deletion.id })
        }}
      >
        {saveError && <p className='text-destructive text-sm'>{saveError}</p>}
      </ConfirmDialog>
    </>
  )
}
