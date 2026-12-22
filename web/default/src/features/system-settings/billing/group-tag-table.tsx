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
import type {
  ColumnDef,
  ColumnFiltersState,
  OnChangeFn,
} from '@tanstack/react-table'
import { Pencil, Plus } from 'lucide-react'

import { DataTablePage, useDataTable } from '@/components/data-table'
import { GroupTag } from '@/components/group-tags'
import { Button } from '@/components/ui/button'
import {
  getGroupTagColor,
  isGroupTagPreset,
  type PricingGroupTag,
} from '@/lib/group-tags'

import { groupTagColorNames } from '../lib/pricing-group-tag'
import { GroupNamesCell } from './group-names-cell'

type GroupTagTableProps = {
  tags: PricingGroupTag[]
  groupNames: Map<number, string[]>
  columnFilters: ColumnFiltersState
  onColumnFiltersChange: OnChangeFn<ColumnFiltersState>
  onCreate: () => void
  onEdit: (tag: PricingGroupTag) => void
  pending: boolean
}

export function GroupTagTable(props: GroupTagTableProps) {
  const columns: ColumnDef<PricingGroupTag>[] = [
    {
      accessorKey: 'name',
      header: '标签名称',
      enableHiding: false,
      meta: { mobileTitle: true },
      cell: ({ row }) => <GroupTag tag={row.original} />,
    },
    {
      accessorKey: 'color',
      header: '颜色',
      enableSorting: false,
      cell: ({ row: { original: tag } }) => (
        <span className='flex items-center gap-1.5'>
          <span
            className='size-2.5 rounded-full ring-1 ring-current/15 ring-inset'
            style={{
              backgroundColor: getGroupTagColor(tag.color).dot,
            }}
          />
          {isGroupTagPreset(tag.color)
            ? groupTagColorNames[tag.color]
            : tag.color}
        </span>
      ),
    },
    {
      id: 'groups',
      header: '关联分组',
      accessorFn: (tag) => props.groupNames.get(tag.id)?.length ?? 0,
      cell: ({ row }) => (
        <GroupNamesCell
          groups={props.groupNames.get(row.original.id) ?? []}
          emptyLabel='未关联'
        />
      ),
    },
    {
      id: 'actions',
      header: '操作',
      meta: { pinned: 'right' },
      cell: ({ row: { original: tag } }) => (
        <Button
          type='button'
          variant='ghost'
          size='sm'
          className='text-muted-foreground -mr-2 px-2'
          aria-haspopup='dialog'
          aria-label={`编辑 ${tag.name}`}
          disabled={props.pending}
          onClick={() => props.onEdit(tag)}
        >
          <Pencil aria-hidden='true' />
          <span className='hidden sm:inline'>编辑</span>
        </Button>
      ),
    },
  ]
  const { table } = useDataTable({
    data: props.tags,
    columns,
    getRowId: (tag) => String(tag.id),
    enableRowSelection: false,
    columnFilters: props.columnFilters,
    onColumnFiltersChange: props.onColumnFiltersChange,
  })
  return (
    <DataTablePage
      table={table}
      columns={columns}
      emptyTitle={props.tags.length ? '没有匹配的标签' : '暂无标签'}
      emptyDescription={
        props.tags.length
          ? '试试其他标签名称。'
          : '点击「添加标签」创建第一个标签。'
      }
      getColumnClassName={(id) =>
        id === 'actions' ? 'text-right pr-4' : undefined
      }
      toolbarProps={{
        searchKey: 'name',
        searchPlaceholder: '搜索标签名称',
        preActions: (
          <Button
            type='button'
            disabled={props.pending}
            aria-haspopup='dialog'
            onClick={props.onCreate}
          >
            <Plus aria-hidden='true' />
            添加标签
          </Button>
        ),
      }}
    />
  )
}
