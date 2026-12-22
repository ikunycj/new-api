/*
Copyright (C) 2023-2026 QuantumNous

This program is free software: you can redistribute it and/or modify
it under the terms of the GNU Affero General Public License as published by
the Free Software Foundation, either version 3 of the License, or
(at your option) any later version.

This program is distributed in the hope that it will be useful,
but WITHOUT ANY WARRANTY; without even the implied warranty of
MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the
GNU Affero General Public License for more details.

You should have received a copy of the GNU Affero General Public License
along with this program. If not, see <https://www.gnu.org/licenses/>.

For commercial licensing, please contact support@quantumnous.com
*/
import type { ColumnDef } from '@tanstack/react-table'
import i18next from 'i18next'
import { Trash2 } from 'lucide-react'

import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import {
  Tooltip,
  TooltipContent,
  TooltipTrigger,
} from '@/components/ui/tooltip'
import { formatTimestampToDate } from '@/lib/format'

import type { UserGroupSummary } from './user-groups-api'

type UserGroupColumnOptions = {
  pricingGroupLabels: Record<string, string>
  normalPricingGroups: { label: string }[]
  disabled: boolean
  onEdit: (group: UserGroupSummary) => void
  onDelete: (group: UserGroupSummary) => void
}

export function getUserGroupColumns(
  props: UserGroupColumnOptions
): ColumnDef<UserGroupSummary>[] {
  return [
    {
      accessorKey: 'name',
      header: i18next.t('Name'),
      size: 152,
      enableHiding: false,
      meta: { mobileTitle: true },
      cell: ({ row }) => (
        <div
          className='max-w-56 truncate font-medium'
          title={row.original.name}
        >
          {row.original.name}
        </div>
      ),
    },
    {
      accessorKey: 'user_count',
      header: i18next.t('Users'),
      size: 128,
      cell: ({ row: { original: group } }) => (
        <dl className='flex flex-col text-xs leading-4 tabular-nums'>
          <div className='flex items-baseline gap-1.5 whitespace-nowrap'>
            <dt className='text-muted-foreground'>
              {i18next.t('Daily active users')}
            </dt>
            <dd className='font-medium'>
              {group.active_today.toLocaleString()}/
              {group.user_count.toLocaleString()}
            </dd>
          </div>
          <div className='flex items-baseline gap-1.5 whitespace-nowrap'>
            <dt className='text-muted-foreground'>
              {i18next.t('Monthly active users')}
            </dt>
            <dd className='font-medium'>
              {group.active_month.toLocaleString()}/
              {group.user_count.toLocaleString()}
            </dd>
          </div>
        </dl>
      ),
    },
    {
      accessorKey: 'topup_ratio',
      header: i18next.t('Top-up ratio'),
      size: 116,
      cell: ({ row }) => row.original.topup_ratio ?? 1,
    },
    {
      accessorKey: 'pricing_groups',
      header: i18next.t('Regular pricing groups'),
      size: 208,
      enableSorting: false,
      cell: ({ row: { original: group } }) => {
        const groups = group.pricing_groups ?? []
        const allGroups =
          group.pricing_groups_all ||
          groups.includes('*') ||
          groups.length === 0
        const labels = allGroups
          ? props.normalPricingGroups.map((option) => option.label)
          : groups.map((id) => props.pricingGroupLabels[id] || `ID ${id}`)

        return (
          <Tooltip>
            <TooltipTrigger
              type='button'
              delay={0}
              className='flex max-w-52 cursor-default items-center gap-1 text-left'
            >
              <span className='truncate'>
                {allGroups ? i18next.t('All') : labels[0]}
              </span>
              {labels.length > 1 && <span className='shrink-0'>...</span>}
            </TooltipTrigger>
            <TooltipContent className='data-open:duration-100'>
              <div className='max-h-[min(40vh,18rem)] min-w-0 overflow-y-auto overscroll-contain leading-5 break-all whitespace-pre-wrap'>
                {labels.join('\n') || i18next.t('All')}
              </div>
            </TooltipContent>
          </Tooltip>
        )
      },
    },
    {
      accessorKey: 'created_at',
      header: i18next.t('Created At'),
      size: 176,
      cell: ({ row }) => formatTimestampToDate(row.original.created_at),
    },
    {
      accessorKey: 'updated_at',
      header: i18next.t('Updated at'),
      size: 176,
      cell: ({ row }) => formatTimestampToDate(row.original.updated_at),
    },
    {
      id: 'actions',
      header: i18next.t('Actions'),
      meta: { pinned: 'right' },
      cell: ({ row: { original: group } }) => {
        const isDefault = group.name === 'default'
        return (
          <div className='flex items-center justify-end gap-1'>
            <Button
              variant='ghost'
              size='sm'
              aria-label={i18next.t('Edit user group {{name}}', {
                name: group.name,
              })}
              disabled={props.disabled}
              onClick={() => props.onEdit(group)}
            >
              {i18next.t('Edit')}
            </Button>
            {!isDefault && (
              <Button
                variant='ghost'
                size='icon-sm'
                aria-label={i18next.t('Delete user group {{name}}', {
                  name: group.name,
                })}
                title={i18next.t('Delete user group {{name}}', {
                  name: group.name,
                })}
                disabled={props.disabled}
                onClick={() => props.onDelete(group)}
              >
                <Trash2 />
              </Button>
            )}
            {isDefault && (
              <Badge variant='outline'>{i18next.t('Default')}</Badge>
            )}
          </div>
        )
      },
    },
  ]
}
