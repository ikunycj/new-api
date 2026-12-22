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
import {
  skipToken,
  useQuery,
  useQueryClient,
  type QueryClient,
} from '@tanstack/react-query'
import { useEffect } from 'react'
import { z } from 'zod'

import type { GroupIQTestResult } from '../types'

const lifetime = 30 * 24 * 60 * 60

const storedResult = z
  .object({
    id: z.literal(0),
    engine: z.enum(['fingerprint', 'pelican']),
    model: z.string().min(1),
    completed_at: z.int().positive(),
    duration_ms: z.int().nonnegative().optional(),
    status: z.enum(['success', 'error', 'inconclusive']),
    error_message: z.string().optional(),
    html: z.string().optional(),
    analysis: z
      .looseObject({
        decision: z.string(),
        prediction: z.string().optional(),
        prediction_name: z.string().optional(),
        family_prediction: z.string().optional(),
        family_prediction_name: z.string().optional(),
        probability: z.number().min(0).max(1).nullish(),
        probability_status: z.string().optional(),
        used_outputs: z.int().nonnegative().optional(),
        evidence: z.looseObject({ label: z.string().optional() }).optional(),
      })
      .optional(),
  })
  .refine((result) => {
    if (result.status !== 'success') return true
    return result.engine === 'pelican'
      ? !!result.html
      : result.analysis?.probability != null
  })

function resultKey(userId: number, monitorId: number) {
  return `group-iq-result:${userId}:${monitorId}`
}

function readResult(key: string, now: number): GroupIQTestResult | null {
  try {
    const raw = localStorage.getItem(key)
    if (raw === null) return null
    const result = storedResult.safeParse(JSON.parse(raw)).data
    if (
      result &&
      result.completed_at <= now &&
      now - result.completed_at < lifetime
    ) {
      return result
    }
    localStorage.removeItem(key)
  } catch {
    // The browser may block storage or contain an invalid JSON record.
  }
  return null
}

export function savePersonalGroupIQResult(
  client: QueryClient,
  userId: number,
  monitorId: number,
  result: GroupIQTestResult
) {
  const key = resultKey(userId, monitorId)
  // Keep this test available in the current tab even if persistence fails.
  client.setQueryData([key], result)
  localStorage.setItem(key, JSON.stringify(result))
}

export function usePersonalGroupIQResult(
  userId: number | undefined,
  monitorId: number,
  now: number
) {
  const client = useQueryClient()
  const key = userId == null ? null : resultKey(userId, monitorId)
  const { data } = useQuery<GroupIQTestResult | null>({
    queryKey: [key],
    queryFn: skipToken,
    initialData: () => (key ? readResult(key, now) : null),
  })
  // Reuse the dashboard's clock. A single 30-day timeout exceeds the browser limit.
  const expired = data != null && now - data.completed_at >= lifetime
  useEffect(() => {
    if (!key || !expired) return
    client.setQueryData([key], readResult(key, now))
  }, [client, expired, key, now])
  return expired ? null : data
}
