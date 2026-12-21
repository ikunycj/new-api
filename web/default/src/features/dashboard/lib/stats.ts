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
import type { BalanceUsage, QuotaDataItem } from '@/features/dashboard/types'
import {
  formatCurrencyFromUSD,
  formatQuotaWithCurrency,
  getCurrencyDisplay,
} from '@/lib/currency'
import { formatPercent } from '@/lib/format'

export function formatBalanceUsage(usage?: BalanceUsage): {
  spent: string
  savings?: { official: string; amount: string; percent: string }
} {
  const { config, meta } = getCurrencyDisplay()
  const options = { minimumFractionDigits: 2, digitsSmall: 6 }
  const spent = formatQuotaWithCurrency(usage?.wallet_quota, options)
  if (
    !usage?.official_usd ||
    usage.wallet_quota <= 0 ||
    meta.kind === 'tokens'
  ) {
    return { spent }
  }

  const savedUSD = usage.official_usd - usage.wallet_quota / config.quotaPerUnit
  const official = formatCurrencyFromUSD(usage.official_usd, options)
  if (savedUSD <= 0 || spent === official) return { spent }

  const percent = Math.round((savedUSD / usage.official_usd) * 100)
  // Rounding should never imply that a paid request was free.
  let percentDisplay = formatPercent(percent)
  if (percent === 100) percentDisplay = '>99%'
  if (percent === 0) percentDisplay = '<1%'
  return {
    spent,
    savings: {
      official,
      amount: formatCurrencyFromUSD(savedUSD, options),
      percent: percentDisplay,
    },
  }
}

/**
 * Safe division: handles NaN and Infinity cases
 */
export function safeDivide(
  value: number,
  divisor: number,
  precision: number = 3
): number {
  const result = value / divisor
  if (Number.isNaN(result) || !Number.isFinite(result)) return 0
  const factor = Math.pow(10, precision)
  return Math.round(result * factor) / factor
}

/**
 * Calculate aggregated statistics from quota data
 */
export function calculateDashboardStats(data: QuotaDataItem[]) {
  return data.reduce(
    (acc, item) => ({
      totalQuota: acc.totalQuota + (Number(item.quota) || 0),
      totalCount: acc.totalCount + (Number(item.count) || 0),
      totalTokens: acc.totalTokens + (Number(item.token_used) || 0),
    }),
    { totalQuota: 0, totalCount: 0, totalTokens: 0 }
  )
}
