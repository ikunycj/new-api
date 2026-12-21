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
import { Trash2 } from 'lucide-react'

import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { TableCell, TableRow } from '@/components/ui/table'
import {
  Tooltip,
  TooltipContent,
  TooltipTrigger,
} from '@/components/ui/tooltip'
import { formatTimestampToDate } from '@/lib/format'

import type { UserGroupSummary } from './user-groups-api'

type UserGroupTableRowProps = {
  group: UserGroupSummary
  pricingGroupLabels: Record<string, string>
  normalPricingGroups: { label: string }[]
  disabled: boolean
  onEdit: () => void
  onDelete: () => void
}

export function UserGroupTableRow(props: UserGroupTableRowProps) {
  const isDefault = props.group.name === 'default'
  const groups = props.group.pricing_groups ?? []
  const allGroups =
    props.group.pricing_groups_all ||
    groups.includes('*') ||
    groups.length === 0
  const labels = allGroups
    ? props.normalPricingGroups.map((option) => option.label)
    : groups.map((id) => props.pricingGroupLabels[id] || `ID ${id}`)

  return (
    <TableRow>
      <TableCell
        className='max-w-56 min-w-36 truncate font-medium'
        title={props.group.name}
      >
        {props.group.name}
      </TableCell>
      <TableCell className='w-32 min-w-32'>
        <dl className='flex flex-col text-xs leading-4 tabular-nums'>
          <div className='flex items-baseline gap-1.5 whitespace-nowrap'>
            <dt className='text-muted-foreground'>日活</dt>
            <dd className='font-medium'>
              {props.group.active_today.toLocaleString()}/
              {props.group.user_count.toLocaleString()}
            </dd>
          </div>
          <div className='flex items-baseline gap-1.5 whitespace-nowrap'>
            <dt className='text-muted-foreground'>月活</dt>
            <dd className='font-medium'>
              {props.group.active_month.toLocaleString()}/
              {props.group.user_count.toLocaleString()}
            </dd>
          </div>
        </dl>
      </TableCell>
      <TableCell>{props.group.topup_ratio ?? 1}</TableCell>
      <TableCell className='max-w-72 min-w-48'>
        <Tooltip>
          <TooltipTrigger
            type='button'
            delay={0}
            className='flex max-w-full cursor-default items-center gap-1 text-left'
          >
            <span className='truncate'>{allGroups ? '全部' : labels[0]}</span>
            {labels.length > 1 && <span className='shrink-0'>...</span>}
          </TooltipTrigger>
          <TooltipContent className='data-open:duration-100'>
            <div className='max-h-[min(40vh,18rem)] min-w-0 overflow-y-auto overscroll-contain leading-5 break-all whitespace-pre-wrap'>
              {labels.join('\n') || '全部'}
            </div>
          </TooltipContent>
        </Tooltip>
      </TableCell>
      <TableCell className='text-muted-foreground'>
        {formatTimestampToDate(props.group.created_at)}
      </TableCell>
      <TableCell className='text-muted-foreground'>
        {formatTimestampToDate(props.group.updated_at)}
      </TableCell>
      <TableCell className='bg-card sticky right-0 z-10 text-right shadow-[-6px_0_10px_-8px_var(--foreground)]'>
        <div className='flex items-center justify-end gap-1'>
          <Button
            variant='ghost'
            size='sm'
            aria-label={`编辑用户分组 ${props.group.name}`}
            disabled={props.disabled}
            onClick={props.onEdit}
          >
            编辑
          </Button>
          {!isDefault && (
            <Button
              variant='ghost'
              size='icon-sm'
              aria-label={`删除用户分组 ${props.group.name}`}
              title={`删除用户分组 ${props.group.name}`}
              disabled={props.disabled}
              onClick={props.onDelete}
            >
              <Trash2 />
            </Button>
          )}
          {isDefault && <Badge variant='outline'>默认</Badge>}
        </div>
      </TableCell>
    </TableRow>
  )
}
