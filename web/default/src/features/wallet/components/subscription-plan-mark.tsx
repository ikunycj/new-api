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
import { useId } from 'react'

import { cn } from '@/lib/utils'

const accents = ['text-warning', 'text-ring', 'text-muted-foreground']

export function SubscriptionPlanMark(props: {
  index: number
  className?: string
}) {
  const id = useId()
  const variant = props.index % accents.length
  return (
    <svg
      viewBox='0 0 40 40'
      aria-hidden='true'
      className={cn('size-7 shrink-0', accents[variant], props.className)}
    >
      <defs>
        <linearGradient id={id} x1='0' x2='1' y1='0' y2='0.7'>
          <stop stopColor='color-mix(in oklch, currentColor 55%, white)' />
          <stop offset='1' stopColor='currentColor' />
        </linearGradient>
      </defs>
      {Array.from({ length: variant + 1 }, (_, i) => (
        <g key={i} transform={`translate(0 ${(variant - i * 2) * 3.8})`}>
          <path
            fill='color-mix(in oklch, currentColor 76%, black)'
            d='M3 18v3.5q0 1.5 2 2.5l12.5 6q2.5 1.3 5 0L35 24q2-1 2-2.5V18z'
          />
          <path
            fill={`url(#${id})`}
            className='stroke-card/65'
            strokeWidth='.6'
            d='M17.5 9.5q2.5-1.3 5 0L35 15.6q4 2.2 0 4.3L22.5 26q-2.5 1.3-5 0L5 20q-4-2.2 0-4.3z'
          />
        </g>
      ))}
    </svg>
  )
}
