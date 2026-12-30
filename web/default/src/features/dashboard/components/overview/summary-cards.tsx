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
import { getUserInFlight, getUserQuotaDates } from '@/features/dashboard/api'
import { useSummaryCardsConfig } from '@/features/dashboard/hooks/use-dashboard-config'
import { getDashboardPresetRange } from '@/features/dashboard/lib'
import { formatBalanceUsage } from '@/features/dashboard/lib/stats'
import type { QuotaDataItem } from '@/features/dashboard/types'
import { useDisplayCurrency } from '@/lib/currency'
import {
  formatNumber,
  formatPercent,
  formatQuota,
  formatTokens,
} from '@/lib/format'
import { dateToUnixTimestamp } from '@/lib/time'
import { useAuthStore } from '@/stores/auth-store'

import { StatCard } from '../ui/stat-card'

const SUMMARY_SPARKLINE_BUCKETS = 12

function formatTokenAmount(value: number): string {
  return value === 0 ? '0' : formatTokens(value)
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

function summarizeUsage(data: QuotaDataItem[], start: number, end: number) {
  const usage = Array.from({ length: SUMMARY_SPARKLINE_BUCKETS }, () => 0)
  const requests = Array.from({ length: SUMMARY_SPARKLINE_BUCKETS }, () => 0)
  const tokens = Array.from({ length: SUMMARY_SPARKLINE_BUCKETS }, () => 0)
  let input = 0
  let output = 0
  let cache: number | undefined
  let success = 0
  let failed = 0

  for (const item of data) {
    const index = getBucketIndex(
      item.created_at,
      start,
      end,
      SUMMARY_SPARKLINE_BUCKETS
    )
    usage[index] += item.quota ?? 0
    requests[index] += (item.count ?? 0) + (item.failed ?? 0)
    tokens[index] += item.token_used ?? 0
    input += item.input_tokens ?? 0
    output += item.output_tokens ?? 0
    if (item.cache_read_tokens != null) {
      cache = (cache ?? 0) + item.cache_read_tokens
    }
    success += item.count ?? 0
    failed += item.failed ?? 0
  }

  return { usage, requests, tokens, input, output, cache, success, failed }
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

  const inFlightQuery = useQuery({
    queryKey: ['dashboard', 'overview', 'user-in-flight', user?.id],
    queryFn: getUserInFlight,
    enabled: Boolean(user?.id),
    gcTime: 0,
    refetchInterval: 5_000,
    refetchIntervalInBackground: false,
  })

  const loading = usageTrendQuery.isLoading
  const today = useMemo(
    () =>
      summarizeUsage(
        usageTrendQuery.data?.data ?? [],
        summaryTimeRange.start_timestamp,
        summaryTimeRange.end_timestamp
      ),
    [summaryTimeRange, usageTrendQuery.data?.data]
  )

  const balanceUsage = usageTrendQuery.data?.balance_usage
  const balance = formatBalanceUsage(balanceUsage)
  // Hourly totals include subscription charges and omit wallet refunds.
  const walletTrend =
    today.usage.reduce((sum, quota) => sum + quota, 0) ===
    balanceUsage?.wallet_quota
      ? today.usage
      : undefined

  const live =
    inFlightQuery.data?.success && !inFlightQuery.isError
      ? inFlightQuery.data.data
      : undefined
  const total = today.success + today.failed
  const successRate =
    total > 0 ? formatPercent((today.success / total) * 100) : '--'
  const items = useSummaryCardsConfig({
    tokenDisplay: formatTokenAmount(today.input + today.output),
    tokenDescription: (
      <>
        <span>
          {t('Cache')}{' '}
          {today.cache == null ? '--' : formatTokenAmount(today.cache)}
        </span>
        <span>
          {t('Input')} {formatTokenAmount(today.input)}
        </span>
        <span>
          {t('Output')} {formatTokenAmount(today.output)}
        </span>
      </>
    ),
    requestDisplay: `${t('Today')} ${formatNumber(total)}`,
    requestDescription: (
      <>
        <span>
          {t('Success')} {formatNumber(today.success)} ({successRate})
        </span>
        <span>
          {t('Failed')} {formatNumber(today.failed)}
        </span>
      </>
    ),
    realtimeDisplay: formatNumber(live?.degraded ? undefined : live?.in_flight),
    realtimeDescription: (
      <>
        <span>
          {t('TPM')} {formatNumber(live?.tpm)}
        </span>
        <span>
          {t('RPM')} {formatNumber(live?.rpm)}
        </span>
      </>
    ),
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
      valueSuffix:
        config.key === 'realtime' ? (
          <span className='text-muted-foreground text-xs'>
            {t('Concurrency')}
          </span>
        ) : (
          savings && (
            <Popover>
              <PopoverTrigger
                openOnHover
                className='text-muted-foreground hover:text-foreground focus-visible:ring-ring inline-flex min-h-6 max-w-full basis-full items-center gap-1 rounded-sm text-left text-[11px] leading-snug focus-visible:ring-2 sm:basis-auto sm:text-xs [&>svg]:size-3 [&>svg]:shrink-0'
              >
                <span className='wrap-anywhere'>
                  {t('At official rates ≈ {{price}}', {
                    price: savings.official,
                  })}
                </span>
                <HugeiconsIcon
                  icon={InformationCircleIcon}
                  aria-hidden='true'
                />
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
          )
        ),
      desc:
        config.key === 'realtime' || usageTrendQuery.data?.success
          ? config.description
          : undefined,
      icon: config.icon,
      tone: tones[index] ?? 'accent-3',
      sparkline: {
        todayUsage: walletTrend,
        tokens: today.tokens,
        requests: today.requests,
      }[config.key],
      loading: config.key === 'realtime' ? inFlightQuery.isLoading : loading,
      error: config.key !== 'realtime' && !usageTrendQuery.data?.success,
      sparklineVariant: 'line' as const,
    }
  })

  return (
    <div
      data-tour='usage'
      className='bg-card @container/usage overflow-hidden rounded-2xl border shadow-xs'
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
        <StaggerContainer className='grid grid-cols-2 gap-1.5 sm:gap-3 @[1000px]/usage:grid-cols-4'>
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
                sparkline={it.error ? undefined : it.sparkline}
                sparklineVariant={it.sparklineVariant}
                loading={it.loading}
                error={it.error}
                compactMobile
              />
            </StaggerItem>
          ))}
        </StaggerContainer>
      </div>
    </div>
  )
}
