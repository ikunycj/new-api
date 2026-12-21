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
import { InformationCircleIcon } from '@hugeicons/core-free-icons'
import { HugeiconsIcon } from '@hugeicons/react'
import { useQuery } from '@tanstack/react-query'
import { useMemo } from 'react'
import { useTranslation } from 'react-i18next'

import { StaggerContainer, StaggerItem } from '@/components/page-transition'
import { Badge } from '@/components/ui/badge'
import {
  Popover,
  PopoverContent,
  PopoverDescription,
  PopoverTrigger,
} from '@/components/ui/popover'
import {
  getUserInFlight,
  getUserQuotaDates,
  getUserQuotaSummary,
} from '@/features/dashboard/api'
import { useSummaryCardsConfig } from '@/features/dashboard/hooks/use-dashboard-config'
import { getDashboardPresetRange } from '@/features/dashboard/lib'
import { formatBalanceUsage } from '@/features/dashboard/lib/stats'
import type { QuotaDataItem } from '@/features/dashboard/types'
import { getApiKeys } from '@/features/keys/api'
import { API_KEY_STATUS } from '@/features/keys/constants'
import { useDisplayCurrency } from '@/lib/currency'
import { formatNumber, formatQuota } from '@/lib/format'
import { dateToUnixTimestamp } from '@/lib/time'
import { useAuthStore } from '@/stores/auth-store'

import { StatCard } from '../ui/stat-card'

const SUMMARY_SPARKLINE_BUCKETS = 12

type SummarySparklineKey = 'balance' | 'usage' | 'requests'

function formatTokenAmount(value: number): string {
  const safeValue = Number.isFinite(value) ? value : 0
  return `${Number((safeValue / 1_000_000).toFixed(2))}M`
}

function getBucketIndex(
  timestamp: number,
  start: number,
  end: number,
  bucketCount: number
): number {
  if (end <= start) return 0
  const ratio = (timestamp - start) / (end - start)
  return Math.min(bucketCount - 1, Math.max(0, Math.floor(ratio * bucketCount)))
}

function buildSummarySparklines(
  data: QuotaDataItem[],
  currentBalance: number,
  start: number,
  end: number
): Record<SummarySparklineKey, number[]> {
  const usage = Array.from({ length: SUMMARY_SPARKLINE_BUCKETS }, () => 0)
  const requests = Array.from({ length: SUMMARY_SPARKLINE_BUCKETS }, () => 0)

  for (const item of data) {
    const timestamp = Number(item.created_at) || start
    const index = getBucketIndex(
      timestamp,
      start,
      end,
      SUMMARY_SPARKLINE_BUCKETS
    )
    usage[index] += Number(item.quota) || 0
    requests[index] += Number(item.count) || 0
  }

  let balance = currentBalance
  const balanceTrend = Array.from(
    { length: SUMMARY_SPARKLINE_BUCKETS },
    () => 0
  )

  for (let index = SUMMARY_SPARKLINE_BUCKETS - 1; index >= 0; index--) {
    balanceTrend[index] = Math.max(0, balance)
    balance += usage[index]
  }

  return {
    balance: balanceTrend,
    usage,
    requests,
  }
}

function getSummarySparkline(
  key: string,
  sparklineData: Record<SummarySparklineKey, number[]>
): number[] | undefined {
  if (key === 'usage') return sparklineData.usage
  if (key === 'requests') return sparklineData.requests
  return undefined
}

export function SummaryCards() {
  const { t } = useTranslation()
  const user = useAuthStore((state) => state.auth.user)

  useDisplayCurrency()
  const summaryTimeRange = useMemo(() => {
    const { start, end } = getDashboardPresetRange('today')
    return {
      start_timestamp: dateToUnixTimestamp(start),
      end_timestamp: dateToUnixTimestamp(end),
    }
  }, [])
  const remainQuota = Number(user?.quota ?? 0)

  const usageTrendQuery = useQuery({
    queryKey: [
      'dashboard',
      'overview',
      'summary-sparklines',
      user?.id,
      summaryTimeRange.start_timestamp,
      summaryTimeRange.end_timestamp,
    ],
    queryFn: async () =>
      getUserQuotaDates({
        start_timestamp: summaryTimeRange.start_timestamp,
        end_timestamp: summaryTimeRange.end_timestamp,
        default_time: 'hour',
        include_balance_usage: true,
      }),
    staleTime: Infinity,
    gcTime: 0,
    refetchOnMount: 'always',
    refetchOnWindowFocus: false,
    refetchOnReconnect: false,
    refetchInterval: false,
    refetchIntervalInBackground: false,
  })

  const historicalSummaryQuery = useQuery({
    queryKey: ['dashboard', 'overview', 'summary'],
    queryFn: getUserQuotaSummary,
    enabled: Boolean(user?.id),
    staleTime: Infinity,
    gcTime: 0,
    refetchOnMount: 'always',
    refetchOnWindowFocus: false,
    refetchOnReconnect: false,
    refetchInterval: false,
    refetchIntervalInBackground: false,
  })

  const apiKeysQuery = useQuery({
    queryKey: ['dashboard', 'overview', 'api-keys-summary', user?.id],
    queryFn: async () => {
      const firstPage = await getApiKeys({ p: 1, size: 100 })
      const data = firstPage.data
      if (!data) return { total: 0, enabled: 0 }
      let items = data.items
      const pageCount = Math.ceil(data.total / data.page_size)
      if (pageCount > 1) {
        const pages = await Promise.all(
          Array.from({ length: pageCount - 1 }, (_, index) =>
            getApiKeys({ p: index + 2, size: 100 })
          )
        )
        items = [...items, ...pages.flatMap((page) => page.data?.items ?? [])]
      }
      return {
        total: data.total,
        enabled: items.filter((item) => item.status === API_KEY_STATUS.ENABLED)
          .length,
      }
    },
    enabled: Boolean(user?.id),
    staleTime: Infinity,
    gcTime: 0,
    refetchOnMount: 'always',
    refetchOnWindowFocus: false,
    refetchOnReconnect: false,
    refetchInterval: false,
    refetchIntervalInBackground: false,
  })

  const inFlightQuery = useQuery({
    queryKey: ['dashboard', 'overview', 'user-in-flight', user?.id],
    queryFn: getUserInFlight,
    enabled: Boolean(user?.id),
    staleTime: Infinity,
    gcTime: 0,
    refetchOnMount: 'always',
    refetchOnWindowFocus: false,
    refetchOnReconnect: false,
    refetchInterval: false,
    refetchIntervalInBackground: false,
  })

  const loading =
    usageTrendQuery.isLoading ||
    historicalSummaryQuery.isLoading ||
    apiKeysQuery.isLoading ||
    inFlightQuery.isLoading

  const sparklineData = useMemo(
    () =>
      buildSummarySparklines(
        usageTrendQuery.data?.data ?? [],
        remainQuota,
        summaryTimeRange.start_timestamp,
        summaryTimeRange.end_timestamp
      ),
    [
      remainQuota,
      summaryTimeRange.end_timestamp,
      summaryTimeRange.start_timestamp,
      usageTrendQuery.data?.data,
    ]
  )

  const balanceUsage = usageTrendQuery.data?.balance_usage
  const balance = formatBalanceUsage(balanceUsage)
  // Hourly totals include subscription charges and omit wallet refunds.
  const walletTrend =
    sparklineData.usage.reduce((sum, quota) => sum + quota, 0) ===
    balanceUsage?.wallet_quota
      ? sparklineData.usage
      : undefined

  const recentTokens = useMemo(
    () =>
      (usageTrendQuery.data?.data ?? []).reduce(
        (total, item) => total + (Number(item.token_used) || 0),
        0
      ),
    [usageTrendQuery.data?.data]
  )

  const recentRequests = useMemo(
    () =>
      (usageTrendQuery.data?.data ?? []).reduce(
        (total, item) => total + (Number(item.count) || 0),
        0
      ),
    [usageTrendQuery.data?.data]
  )

  const summaryValues = useMemo(() => {
    const totalTokens = Number(
      historicalSummaryQuery.data?.data?.total_tokens ?? 0
    )
    const totalRequests = Number(
      historicalSummaryQuery.data?.data?.total_requests ??
        user?.request_count ??
        0
    )
    const enabledKeys = apiKeysQuery.data?.enabled ?? 0
    const totalKeys = apiKeysQuery.data?.total ?? 0
    const inFlight = Number(inFlightQuery.data?.data?.in_flight ?? 0)
    const concurrencyAvailable =
      inFlightQuery.data?.success === true &&
      !inFlightQuery.isError &&
      !inFlightQuery.data?.data?.degraded &&
      Number.isFinite(inFlight)
    return {
      tokenDisplay: formatTokenAmount(recentTokens),
      tokenDescription: `${t('Total')}: ${formatTokenAmount(totalTokens)}`,
      requestDisplay: `${t('Today')} ${formatNumber(recentRequests)}`,
      requestDescription: `${t('Total')}: ${formatNumber(totalRequests)}`,
      apiKeysDisplay: `${enabledKeys} ${t('enabled')} / ${totalKeys} ${t('total')}`,
      apiKeysDescription: `${t('Current concurrency')}: ${concurrencyAvailable ? formatNumber(inFlight) : '-'}`,
    }
  }, [
    apiKeysQuery.data,
    historicalSummaryQuery.data,
    inFlightQuery.data,
    inFlightQuery.isError,
    recentRequests,
    recentTokens,
    t,
    user?.request_count,
  ])

  const items = useSummaryCardsConfig({
    ...summaryValues,
    usageDisplay: balance.spent,
    usageDescription: `${t('Current balance')}: ${formatQuota(remainQuota)} · ${t('Historical total consumed')}: ${formatQuota(Number(user?.used_quota ?? 0))}`,
  }).map((config, index) => {
    const tones = ['accent-1', 'accent-2', 'accent-3', 'accent-1'] as const
    const savings = config.key === 'todayUsage' && !loading && balance.savings

    return {
      key: config.key,
      title: config.title,
      value: config.value,
      action: savings && (
        <Badge
          variant='secondary'
          className='bg-success/10 text-success rounded-md px-1 text-[10px] tabular-nums sm:px-1.5 sm:text-xs'
        >
          {t('Saved about {{percent}}', { percent: savings.percent })}
        </Badge>
      ),
      valueSuffix: savings && (
        <Popover>
          <PopoverTrigger
            openOnHover
            className='text-muted-foreground hover:text-foreground focus-visible:ring-ring inline-flex min-h-6 max-w-full basis-full items-center gap-1 rounded-sm text-left text-[11px] leading-snug focus-visible:ring-2 sm:basis-auto sm:text-xs [&>svg]:size-3 [&>svg]:shrink-0'
          >
            <span className='wrap-anywhere'>
              {t('At official rates ≈ {{price}}', { price: savings.official })}
            </span>
            <HugeiconsIcon icon={InformationCircleIcon} aria-hidden='true' />
          </PopoverTrigger>
          <PopoverContent
            side='top'
            aria-label={t('Official price')}
            className='max-w-[calc(100vw-2rem)] text-xs leading-relaxed'
          >
            <PopoverDescription>
              {t(
                "At the official rates on file, today's balance-funded usage would cost about {{official}}. You paid {{spent}}, saving about {{saved}}.",
                {
                  official: savings.official,
                  spent: balance.spent,
                  saved: savings.amount,
                }
              )}
            </PopoverDescription>
          </PopoverContent>
        </Popover>
      ),
      desc: config.description,
      icon: config.icon,
      tone: tones[index] ?? 'accent-3',
      sparkline:
        config.key === 'todayUsage'
          ? walletTrend
          : getSummarySparkline(config.key, sparklineData),
      sparklineVariant: 'line' as const,
    }
  })

  return (
    <div
      data-tour='usage'
      className='bg-card overflow-hidden rounded-2xl border shadow-xs'
    >
      <div className='flex flex-col gap-2.5 p-3 sm:gap-3 sm:p-5'>
        <div className='flex flex-wrap items-start justify-between gap-3'>
          <div className='flex flex-col gap-1'>
            <h3 className='text-sm font-semibold sm:text-base'>
              {t('Usage at a glance')}
            </h3>
            <p className='text-muted-foreground text-xs sm:text-sm'>
              {t('Monitor balance, usage, and request volume')}
            </p>
          </div>
        </div>
        <StaggerContainer className='grid grid-cols-2 gap-1.5 sm:grid-cols-4 sm:gap-3'>
          {items.map((it) => (
            <StaggerItem
              key={it.key}
              className='bg-background/60 rounded-lg border px-2 py-1.5 sm:rounded-xl sm:p-3'
            >
              <StatCard
                title={it.title}
                value={it.value}
                action={it.action}
                valueSuffix={it.valueSuffix}
                description={it.desc}
                icon={it.icon}
                tone={it.tone}
                sparkline={it.sparkline}
                sparklineVariant={it.sparklineVariant}
                loading={loading}
                compactMobile
              />
            </StaggerItem>
          ))}
        </StaggerContainer>
      </div>
    </div>
  )
}
