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
interface PriceValueComparisonProps {
  label: string
  current?: string
  official?: string
}

export function PriceValueComparison({
  label,
  current,
  official,
}: PriceValueComparisonProps) {
  return (
    <span className='text-muted-foreground block text-xs! leading-5 whitespace-nowrap'>
      {label}
      <span className='text-primary ms-0.5 font-mono text-sm font-semibold tabular-nums'>
        {current ?? '–'}
      </span>
      <span className='mx-1'>/</span>
      <del className='text-muted-foreground font-mono text-xs! tabular-nums line-through'>
        {official ?? '–'}
      </del>
    </span>
  )
}
