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
import type { CSSProperties } from 'react'

export const GROUP_TAG_COLORS = ['violet', 'blue', 'ochre', 'slate'] as const
export type GroupTagPreset = (typeof GROUP_TAG_COLORS)[number]

export type PricingGroupTag = {
  id: number
  name: string
  color: GroupTagPreset | `#${string}`
}

type GroupTagColorStyle = {
  dot: string
  className: string
  style?: CSSProperties & { '--tag-color': string }
}

const presetStyles: Record<GroupTagPreset, GroupTagColorStyle> = {
  violet: {
    dot: '#7c61d4',
    className:
      'bg-[#efebff] text-[#5a42b4] dark:bg-violet-950 dark:text-violet-200',
  },
  blue: {
    dot: '#387dc7',
    className:
      'bg-[#e4f2ff] text-[#185a9a] dark:bg-blue-950 dark:text-blue-200',
  },
  ochre: {
    dot: '#c68123',
    className:
      'bg-[#fff0d4] text-[#89500f] dark:bg-amber-950 dark:text-amber-200',
  },
  slate: {
    dot: '#66748d',
    className:
      'bg-[#edf0f5] text-[#4b546b] dark:bg-slate-800 dark:text-slate-200',
  },
}

export function isGroupTagPreset(color: string): color is GroupTagPreset {
  return Object.hasOwn(presetStyles, color)
}

export function getGroupTagColor(
  color: PricingGroupTag['color']
): GroupTagColorStyle {
  if (isGroupTagPreset(color)) return presetStyles[color]
  return {
    dot: color,
    className:
      'bg-[color-mix(in_srgb,var(--tag-color)_14%,white)] text-[color:color-mix(in_srgb,var(--tag-color)_45%,black)] dark:bg-[color-mix(in_srgb,var(--tag-color)_22%,#161616)] dark:text-[color:color-mix(in_srgb,var(--tag-color)_30%,white)]',
    style: { '--tag-color': color },
  }
}
