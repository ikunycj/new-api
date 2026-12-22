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
import { useTranslation } from 'react-i18next'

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
  const { t } = useTranslation()

  const columns: ColumnDef<PricingGroupTag>[] = [
    {
      accessorKey: 'name',
      header: t('Tag Name'),
      enableHiding: false,
      meta: { mobileTitle: true },
      cell: ({ row }) => <GroupTag tag={row.original} />,
    },
    {
      accessorKey: 'color',
      header: t('Color'),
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
      header: t('Linked groups'),
      accessorFn: (tag) => props.groupNames.get(tag.id)?.length ?? 0,
      cell: ({ row }) => (
        <GroupNamesCell
          groups={props.groupNames.get(row.original.id) ?? []}
          emptyLabel={t('Unassigned')}
        />
      ),
    },
    {
      id: 'actions',
      header: t('Actions'),
      meta: { pinned: 'right' },
      cell: ({ row: { original: tag } }) => (
        <Button
          type='button'
          variant='ghost'
          size='sm'
          className='text-muted-foreground -mr-2 px-2'
          aria-haspopup='dialog'
          aria-label={t('Edit {{name}}', { name: tag.name })}
          disabled={props.pending}
          onClick={() => props.onEdit(tag)}
        >
          <Pencil aria-hidden='true' />
          <span className='hidden sm:inline'>{t('Edit')}</span>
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
      emptyTitle={props.tags.length ? t('No matching tags') : t('No tags yet')}
      emptyDescription={
        props.tags.length
          ? t('Try another tag name.')
          : t('Select Add tag to create your first tag.')
      }
      getColumnClassName={(id) =>
        id === 'actions' ? 'text-right pr-4' : undefined
      }
      toolbarProps={{
        searchKey: 'name',
        searchPlaceholder: t('Search tags by name'),
        preActions: (
          <Button
            type='button'
            disabled={props.pending}
            aria-haspopup='dialog'
            onClick={props.onCreate}
          >
            <Plus aria-hidden='true' />
            {t('Add tag')}
          </Button>
        ),
      }}
    />
  )
}
