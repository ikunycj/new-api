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
import { z } from 'zod'

import {
  isGroupTagPreset,
  type GroupTagPreset,
  type PricingGroupTag,
} from '@/lib/group-tags'

export const groupTagColorNames = {
  violet: '紫色',
  blue: '蓝色',
  ochre: '琥珀',
  slate: '灰色',
} satisfies Record<GroupTagPreset, string>

export const customTagColorPattern = /^#[0-9a-f]{6}$/i

export function pricingGroupTagSchema(
  tags: PricingGroupTag[],
  editingId?: number
) {
  return z.object({
    name: z
      .string()
      .trim()
      .min(1, '请输入标签名称。')
      .refine((value) => [...value].length <= 6, '标签名称不能超过 6 个字符。')
      .refine(
        (value) =>
          !tags.some((tag) => tag.id !== editingId && tag.name === value),
        '标签名称已存在，请使用其他名称。'
      ),
    color: z.custom<PricingGroupTag['color']>(
      (value) =>
        typeof value === 'string' &&
        (isGroupTagPreset(value) || customTagColorPattern.test(value)),
      '请输入 6 位十六进制色值，例如 #0D9488。'
    ),
  })
}

export type PricingGroupTagValues = z.infer<
  ReturnType<typeof pricingGroupTagSchema>
>
