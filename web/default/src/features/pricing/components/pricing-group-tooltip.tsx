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
import type { ReactElement, ReactNode } from 'react'

import {
  Tooltip,
  TooltipContent,
  TooltipTrigger,
} from '@/components/ui/tooltip'

import type { PricingDisplayModel } from '../types'

export function GroupTooltip({
  groups,
  render = <span tabIndex={0} />,
  children,
}: {
  groups: PricingDisplayModel['display_groups']
  render?: ReactElement
  children: ReactNode
}) {
  return (
    <Tooltip>
      <TooltipTrigger
        render={render}
        className='inline-flex max-w-full items-center gap-1'
      >
        {children}
      </TooltipTrigger>
      <TooltipContent>
        <ul className='grid max-h-64 min-w-32 gap-1 overflow-y-auto'>
          {groups.map(({ group, label, ratio }) => (
            <li
              key={group}
              className='flex items-baseline justify-between gap-4'
            >
              <span className='min-w-0 wrap-anywhere'>{label}</span>
              <span className='font-mono tabular-nums'>{ratio}x</span>
            </li>
          ))}
        </ul>
      </TooltipContent>
    </Tooltip>
  )
}
