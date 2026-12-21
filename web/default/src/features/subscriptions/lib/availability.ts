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
import type { UserSubscription } from '../types'

export function remainingPercent(quota: number, used: number): number | null {
  if (!quota) return null
  return Math.max(0, (100 * (quota - used)) / quota)
}

export function subscriptionAvailability(sub: UserSubscription, now: number) {
  const reset5 = sub.reset_5h_at > 0 && sub.reset_5h_at <= now
  const reset7 = sub.reset_7d_at > 0 && sub.reset_7d_at <= now
  const windows = (
    row: Pick<UserSubscription, 'quota_5h' | 'used_5h' | 'quota_7d' | 'used_7d'>
  ) => ({
    short: remainingPercent(row.quota_5h, reset5 ? 0 : row.used_5h),
    week: remainingPercent(row.quota_7d, reset7 ? 0 : row.used_7d),
  })
  const overall = windows(sub)
  const limits = (sub.quota_limits ?? []).map((limit) => ({
    ...limit,
    ...windows(limit),
  }))
  const exhausted = limits.filter(
    (limit) => limit.short === 0 || limit.week === 0
  )
  const blocked = {
    vendor: new Set<string>(),
    model: new Set<string>(),
  }
  for (const limit of exhausted) blocked[limit.scope].add(limit.target)
  const totalUsed =
    sub.next_reset_time && sub.next_reset_time <= now ? 0 : sub.amount_used
  const total = remainingPercent(sub.amount_total, totalUsed)
  const planBlocked = overall.short === 0 || overall.week === 0 || total === 0
  const planResetAt =
    total === 0 && !sub.next_reset_time
      ? 0
      : Math.max(
          overall.short === 0 ? sub.reset_5h_at : 0,
          overall.week === 0 ? sub.reset_7d_at : 0,
          total === 0 ? (sub.next_reset_time ?? 0) : 0
        )
  const models = (sub.available_models ?? []).map((model) => ({
    name: model.name,
    available:
      !planBlocked &&
      !blocked.model.has(model.name) &&
      !blocked.vendor.has(String(model.vendor_id)),
  }))
  return {
    overall,
    limits,
    exhausted,
    total,
    totalUsed,
    planBlocked,
    planResetAt,
    models,
  }
}
