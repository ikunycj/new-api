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
import { useMutationState } from '@tanstack/react-query'

import type { GroupStatusTestResponse } from '../types'

export const getGroupTestKey = (id: number | undefined) =>
  ['group-status', 'test', id] as const

export const getGroupIQTestKey = (id: number | undefined) =>
  ['group-status', 'test', id, 'iq'] as const

export function useGroupTestResult(id: number) {
  const results = useMutationState({
    filters: {
      mutationKey: getGroupTestKey(id),
      exact: true,
      status: 'success',
    },
    select: (mutation) =>
      (mutation.state.data as GroupStatusTestResponse).result,
  })
  return results.at(-1)
}
