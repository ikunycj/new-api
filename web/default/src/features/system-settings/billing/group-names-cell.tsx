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
  Tooltip,
  TooltipContent,
  TooltipTrigger,
} from '@/components/ui/tooltip'

type GroupNamesCellProps = {
  groups: string[]
  emptyLabel: string
}

export function GroupNamesCell({ groups, emptyLabel }: GroupNamesCellProps) {
  if (!groups.length) {
    return <span className='text-muted-foreground text-xs'>{emptyLabel}</span>
  }

  const firstGroup = (
    <span className='bg-muted truncate rounded px-2 py-0.5 text-xs'>
      {groups[0]}
    </span>
  )
  if (groups.length === 1) return firstGroup

  return (
    <Tooltip>
      <TooltipTrigger
        type='button'
        delay={100}
        className='flex max-w-52 cursor-default items-center gap-1 text-left'
      >
        {firstGroup}
        <span className='shrink-0'>...</span>
      </TooltipTrigger>
      <TooltipContent>
        <div className='max-h-[min(40vh,18rem)] min-w-0 overflow-y-auto overscroll-contain leading-5 break-all whitespace-pre-wrap'>
          {groups.join('\n')}
        </div>
      </TooltipContent>
    </Tooltip>
  )
}
