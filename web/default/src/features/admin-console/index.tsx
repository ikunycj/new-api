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
  Alert02Icon,
  ChartUpIcon,
  Clock01Icon,
  Coins01Icon,
  Key01Icon,
  Layers01Icon,
  MoneyReceive01Icon,
  ServerStack01Icon,
  UserAdd01Icon,
} from '@hugeicons/core-free-icons'
import { HugeiconsIcon } from '@hugeicons/react'
import { useQuery } from '@tanstack/react-query'
import { Eye, EyeOff } from 'lucide-react'
import { lazy, Suspense, useMemo, useState, type ReactNode } from 'react'
import { useTranslation } from 'react-i18next'

import { SectionPageLayout } from '@/components/layout'
import { Alert, AlertDescription, AlertTitle } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { Skeleton } from '@/components/ui/skeleton'
import { Tabs, TabsList, TabsTrigger } from '@/components/ui/tabs'
import {
  Tooltip,
  TooltipContent,
  TooltipTrigger,
} from '@/components/ui/tooltip'
import { DashboardChartControls } from '@/features/dashboard/components/dashboard-chart-controls'
import {
  buildDefaultDashboardFilters,
  getDashboardPresetRange,
} from '@/features/dashboard/lib'
import type { DashboardFilters } from '@/features/dashboard/types'
import { toIntlLocale } from '@/i18n/languages'
import { formatLocalCurrencyAmount } from '@/lib/currency'
import dayjs from '@/lib/dayjs'
import { formatQuota } from '@/lib/format'
import { dateToUnixTimestamp } from '@/lib/time'

import type { AdminAnalyticsSection } from './admin-analytics'
import {
  AdminConsoleContractError,
  getAdminConsoleRealtimeStats,
  getAdminConsoleStats,
  getAdminConsoleSystemLoad,
} from './api'
import {
  AdminConsoleStatCard,
  type AdminConsoleStatTone,
} from './components/admin-console-stat-card'
import type {
  AdminConsoleCoverage,
  AdminConsoleDataState,
  AdminConsoleStats,
} from './types'

const LazyAdminAnalytics = lazy(() =>
  import('./admin-analytics').then((module) => ({
    default: module.AdminAnalytics,
  }))
)

function formatTokenAmount(value: number): string {
  if (!Number.isFinite(value)) return '0.00M'
  const absolute = Math.abs(value)
  const divisor = absolute >= 1_000_000_000 ? 1_000_000_000 : 1_000_000
  const suffix = divisor === 1_000_000_000 ? 'B' : 'M'
  return `${(value / divisor).toFixed(2)}${suffix}`
}

interface ConsoleStatItem {
  title: string
  value: ReactNode
  detail?: ReactNode
  unavailable?: string
  icon: Parameters<typeof AdminConsoleStatCard>[0]['icon']
  tone: AdminConsoleStatTone
}

function CoverageStatus(props: { coverage: AdminConsoleCoverage }) {
  const { t } = useTranslation()

  const { coverage } = props
  const formatTime = (timestamp: number) =>
    dayjs.unix(timestamp).format('YYYY-MM-DD HH:mm')
  const labels = {
    partial: t('Partial coverage'),
    pending: t('Usage update pending'),
    missing: t('No usage coverage'),
    unavailable: t('Usage unavailable'),
  }
  const incidents = coverage.incidents ?? []
  const hasWalletRange = coverage.wallet_end > coverage.wallet_start
  const sharedRange =
    coverage.start === coverage.wallet_start &&
    coverage.end === coverage.wallet_end
  return (
    <div
      role='status'
      className='text-muted-foreground flex flex-wrap gap-x-4 gap-y-1 text-xs tabular-nums'
    >
      {coverage.end > coverage.start && (
        <span>
          {t('{{start}} through {{end}}', {
            start: formatTime(coverage.start),
            end: formatTime(coverage.end),
          })}
        </span>
      )}
      {incidents.slice(0, 3).map((gap) => (
        <span
          className='text-warning'
          key={`${gap.channel_id}-${gap.start_at}-${gap.end_at}-${gap.reason}`}
        >
          {gap.channel_id
            ? t('Channel #{{id}}', { id: gap.channel_id })
            : t('All channels')}{' '}
          · {dayjs.unix(gap.start_at).format('YYYY-MM-DD HH:mm:ss')} {t('to')}{' '}
          {dayjs.unix(gap.end_at).format('YYYY-MM-DD HH:mm:ss')}{' '}
          {gap.reason === 'capture_disabled'
            ? t('Collection paused')
            : t('Collection error')}
        </span>
      ))}
      {incidents.length > 3 && (
        <span>
          {t('Collection issues ({{amount}})', { amount: incidents.length })}
        </span>
      )}
      {hasWalletRange && !sharedRange && (
        <span>
          {t('Wallet and new users')} {formatTime(coverage.wallet_start)}{' '}
          {t('to')} {formatTime(coverage.wallet_end)}
        </span>
      )}
      {sharedRange &&
        coverage.logs_complete_before !== coverage.wallet_complete_before && (
          <span>
            {t('Logs')}{' '}
            {coverage.logs_complete_before
              ? formatTime(coverage.logs_complete_before)
              : t('Update pending')}
            {' · '}
            {t('Wallet')}{' '}
            {coverage.wallet_complete_before
              ? formatTime(coverage.wallet_complete_before)
              : t('Update pending')}
          </span>
        )}
      {coverage.accounts_at > 0 && (
        <span>
          {t('Account snapshot')} {formatTime(coverage.accounts_at)}
        </span>
      )}
      {coverage.status !== 'ready' && (
        <span
          className={
            coverage.status === 'unavailable'
              ? 'text-destructive'
              : 'text-warning'
          }
        >
          {labels[coverage.status]}
        </span>
      )}
      {coverage.reason && (
        <span className='text-warning'>{coverage.reason}</span>
      )}
    </div>
  )
}

function ConsoleCardGrid(props: {
  data: AdminConsoleDataState
  snapshot?: AdminConsoleStats
}) {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage) ?? 'en'

  function formatCompactNumber(value: number): string {
    if (!Number.isFinite(value)) return '0'
    return new Intl.NumberFormat(locale, {
      notation: Math.abs(value) >= 10_000 ? 'compact' : 'standard',
      maximumFractionDigits: 2,
    }).format(value)
  }

  function formatDuration(seconds: number): string {
    if (!Number.isFinite(seconds) || seconds <= 0) return t('0 s')
    if (seconds < 1) {
      return t('{{time}} ms', { time: Math.round(seconds * 1000) })
    }
    return t('{{time}} s', {
      time: seconds.toFixed(seconds >= 10 ? 0 : 2),
    })
  }

  const stats = props.data.stats
  const coverage = props.snapshot?.coverage
  const accounts =
    coverage && coverage.accounts_at > 0 ? props.snapshot : undefined
  const wallet =
    coverage && coverage.wallet_end > coverage.wallet_start
      ? props.snapshot
      : undefined
  const pending = props.snapshot
    ? t('Update pending')
    : props.data.statsUnavailable
  const logStatus = props.data.statsUnavailable
  const profit = stats?.estimated_net_profit_quota
  const items: ConsoleStatItem[] = [
    {
      title: t('API Keys'),
      unavailable: accounts ? undefined : pending,
      value: accounts && formatCompactNumber(accounts.api_keys.total),
      detail: (
        <>
          <span className='text-success'>
            {t('In use')}{' '}
            {stats ? formatCompactNumber(stats.api_keys.active) : '--'}
          </span>
          {' / '}
          {t('enabled')}{' '}
          {accounts && formatCompactNumber(accounts.api_keys.enabled)}
        </>
      ),
      icon: Key01Icon,
      tone: 'chart-1',
    },
    {
      title: t('Channels'),
      unavailable: accounts ? undefined : pending,
      value: formatCompactNumber(accounts?.channels.total ?? 0),
      detail: (
        <>
          <span className='text-success'>
            {t('enabled')}{' '}
            {formatCompactNumber(accounts?.channels.enabled ?? 0)}
          </span>
          {' / '}
          <span className='text-warning'>
            {t('Auto Disabled')}{' '}
            {formatCompactNumber(accounts?.channels.auto_disabled ?? 0)}
          </span>
          {' / '}
          <span className='text-destructive'>
            {t('Disabled')}{' '}
            {formatCompactNumber(accounts?.channels.disabled ?? 0)}
          </span>
        </>
      ),
      icon: ServerStack01Icon,
      tone: 'chart-2',
    },
    {
      title: t('Average response time'),
      unavailable:
        stats?.performance.average_response_seconds != null
          ? undefined
          : (logStatus ?? t('No timing samples')),
      value: formatDuration(stats?.performance.average_response_seconds ?? 0),
      detail: stats?.coverage.performance_available
        ? `P50 ${formatDuration(stats.performance.response_p50_seconds)} / P90 ${formatDuration(stats.performance.response_p90_seconds)} / P99 ${formatDuration(stats.performance.response_p99_seconds)}`
        : t('Historical percentile --'),
      icon: Clock01Icon,
      tone: 'chart-4',
    },
    {
      title: t('New users'),
      unavailable: accounts ? undefined : pending,
      value: wallet ? `+${formatCompactNumber(wallet.users.new)}` : '--',
      detail: (
        <>
          {t('Active users')}{' '}
          {stats ? formatCompactNumber(stats.users.active) : '--'}
          {' / '}
          {t('Total users')}{' '}
          {accounts && formatCompactNumber(accounts.users.total)}
        </>
      ),
      icon: UserAdd01Icon,
      tone: 'chart-4',
    },
    {
      title: t('Request'),
      unavailable: logStatus,
      value: stats
        ? formatCompactNumber(stats.requests.success + stats.requests.failed)
        : '--',
      detail: stats ? (
        <>
          <span className='text-success'>
            {t('Success')} {formatCompactNumber(stats.requests.success)}
          </span>
          {' / '}
          <span className='text-destructive'>
            {t('Failed')}{' '}
            {stats ? formatCompactNumber(stats.requests.failed) : '--'}
          </span>
        </>
      ) : (
        t('Successful -- / Failed --')
      ),
      icon: ChartUpIcon,
      tone: 'chart-3',
    },
    {
      title: t('Wallet revenue'),
      unavailable: wallet ? undefined : pending,
      value: wallet && formatLocalCurrencyAmount(wallet.revenue.amount),
      detail:
        wallet &&
        t('Orders {{orders}}', {
          orders: wallet.revenue.order_count.toLocaleString(locale),
        }),
      icon: MoneyReceive01Icon,
      tone: 'chart-3',
    },
    {
      title: t('Net user charges'),
      unavailable: logStatus,
      value: stats ? formatQuota(stats.net_quota) : '--',
      detail: (
        <Tooltip>
          <TooltipTrigger className='cursor-help underline decoration-dotted underline-offset-4'>
            {t('Estimated net profit')}{' '}
            {profit == null ? '--' : formatQuota(profit)}
            {stats?.cost_backfilled && (
              <span> · {t('Historical estimate')}</span>
            )}
          </TooltipTrigger>
          <TooltipContent className='max-w-xs'>
            {stats?.profit_unavailable_reason && (
              <p>{stats.profit_unavailable_reason}</p>
            )}
            {t(
              'Net charges exclude tests and probes and account for refunds. Estimated profit equals net charges minus upstream costs, including tests and probes.'
            )}
          </TooltipContent>
        </Tooltip>
      ),
      icon: Coins01Icon,
      tone: 'chart-2',
    },
    {
      title: t('Tokens'),
      unavailable: logStatus,
      value: formatTokenAmount(stats?.tokens.total ?? 0),
      detail: (
        <strong className='text-foreground/85 font-semibold'>
          {t('Cache hits')}{' '}
          {stats?.tokens.cache_hit_rate != null
            ? `${stats.tokens.cache_hit_rate.toFixed(1)}%`
            : '--'}
        </strong>
      ),
      icon: Layers01Icon,
      tone: 'chart-4',
    },
  ]

  return (
    <div className='grid gap-3 sm:grid-cols-2 xl:grid-cols-4'>
      {items.map((item) => (
        <AdminConsoleStatCard
          key={item.title}
          title={item.title}
          value={item.unavailable ? '--' : item.value}
          detail={item.unavailable ?? item.detail}
          icon={item.icon}
          tone={item.tone}
          loading={props.data.statsLoading}
        />
      ))}
    </div>
  )
}

export function AdminConsole() {
  const { t } = useTranslation()
  const [activeView, setActiveView] =
    useState<AdminAnalyticsSection>('overview')
  const [modelFilters, setModelFilters] = useState<DashboardFilters>(() =>
    buildDefaultDashboardFilters()
  )
  const [flowSensitiveVisible, setFlowSensitiveVisible] = useState(true)
  const adminConsoleTimeRange = useMemo(() => {
    const today = getDashboardPresetRange('today')
    return {
      start_timestamp: dateToUnixTimestamp(
        modelFilters.start_timestamp ?? today.start
      ),
      end_timestamp: dateToUnixTimestamp(
        modelFilters.end_timestamp ?? today.end
      ),
    }
  }, [modelFilters.end_timestamp, modelFilters.start_timestamp])
  const statsQuery = useQuery({
    queryKey: [
      'admin-console-stats',
      adminConsoleTimeRange.start_timestamp,
      adminConsoleTimeRange.end_timestamp,
    ],
    queryFn: () => getAdminConsoleStats(adminConsoleTimeRange),
    enabled: activeView === 'overview',
    staleTime: 60_000,
    gcTime: 5 * 60_000,
    refetchOnMount: true,
    refetchOnWindowFocus: true,
    refetchOnReconnect: true,
    refetchInterval: (query) =>
      query.state.data?.coverage.status === 'pending' ? 60_000 : 15 * 60_000,
    refetchIntervalInBackground: false,
  })
  const systemLoadQuery = useQuery({
    queryKey: ['admin-console-system-load'],
    queryFn: getAdminConsoleSystemLoad,
    enabled: activeView === 'overview',
    staleTime: Infinity,
    gcTime: 0,
    refetchOnMount: 'always',
    refetchOnWindowFocus: false,
    refetchOnReconnect: false,
    refetchInterval: false,
    refetchIntervalInBackground: false,
    placeholderData: (previous) => previous,
  })
  const realtimeStatsQuery = useQuery({
    queryKey: ['admin-console-realtime'],
    queryFn: () => getAdminConsoleRealtimeStats(),
    enabled: activeView === 'overview',
    staleTime: Infinity,
    gcTime: 0,
    refetchOnMount: 'always',
    refetchOnWindowFocus: false,
    refetchOnReconnect: false,
    refetchInterval: false,
    refetchIntervalInBackground: false,
    placeholderData: (previous) => previous,
  })
  const coverage = statsQuery.data?.coverage
  const hasStats =
    coverage &&
    (coverage.status === 'ready' || coverage.status === 'partial') &&
    coverage.end > coverage.start
  let statsUnavailable: string | undefined
  if (!hasStats) {
    statsUnavailable =
      coverage?.status === 'missing' ? t('No coverage') : t('Update pending')
    if (coverage?.status === 'unavailable') {
      statsUnavailable = t('Temporarily unavailable')
    }
    if (statsQuery.isError) statsUnavailable = t('Failed to load statistics')
  }
  const consoleData: AdminConsoleDataState = {
    stats: hasStats ? statsQuery.data : undefined,
    statsUnavailable,
    realtimeStats: realtimeStatsQuery.data,
    systemLoad: systemLoadQuery.data,
    statsLoading: statsQuery.isLoading && !statsQuery.data,
    realtimeStatsLoading:
      realtimeStatsQuery.isLoading && !realtimeStatsQuery.data,
    systemLoadLoading: systemLoadQuery.isLoading && !systemLoadQuery.data,
    realtimeStatsError: realtimeStatsQuery.isError,
    systemLoadError: systemLoadQuery.isError,
  }

  return (
    <SectionPageLayout>
      <SectionPageLayout.Title>{t('Admin console')}</SectionPageLayout.Title>
      <SectionPageLayout.Content>
        <div className='flex flex-col gap-4'>
          <div className='flex flex-wrap items-center justify-between gap-1.5 sm:gap-2'>
            <Tabs
              value={activeView}
              onValueChange={(value) =>
                setActiveView(value as AdminAnalyticsSection)
              }
            >
              <TabsList>
                <TabsTrigger value='overview'>{t('Summary')}</TabsTrigger>
                <TabsTrigger value='flow'>{t('Traffic')}</TabsTrigger>
              </TabsList>
            </Tabs>

            <div className='flex shrink-0 flex-wrap items-center gap-1.5 sm:gap-2'>
              {activeView === 'flow' && (
                <Tooltip>
                  <TooltipTrigger
                    render={
                      <Button
                        variant='ghost'
                        size='icon'
                        onClick={() =>
                          setFlowSensitiveVisible((visible) => !visible)
                        }
                        aria-label={
                          flowSensitiveVisible
                            ? t('Hide sensitive data')
                            : t('Show sensitive data')
                        }
                        className='text-muted-foreground hover:text-foreground size-8'
                      />
                    }
                  >
                    {flowSensitiveVisible ? <Eye /> : <EyeOff />}
                  </TooltipTrigger>
                  <TooltipContent>
                    {flowSensitiveVisible
                      ? t('Hide sensitive data')
                      : t('Show sensitive data')}
                  </TooltipContent>
                </Tooltip>
              )}
              <DashboardChartControls
                filters={modelFilters}
                onChange={setModelFilters}
              />
            </div>
          </div>

          {activeView === 'overview' ? (
            <div className='flex flex-col gap-4'>
              {statsQuery.isError && (
                <Alert variant='destructive'>
                  <HugeiconsIcon icon={Alert02Icon} aria-hidden='true' />
                  <AlertTitle>{t('Failed to load statistics')}</AlertTitle>
                  <AlertDescription>
                    {statsQuery.error instanceof AdminConsoleContractError
                      ? statsQuery.error.message
                      : t('Please try again later.')}
                  </AlertDescription>
                </Alert>
              )}
              {coverage && <CoverageStatus coverage={coverage} />}
              <ConsoleCardGrid data={consoleData} snapshot={statsQuery.data} />
              <Suspense fallback={<Skeleton className='h-96 w-full' />}>
                <LazyAdminAnalytics
                  section='overview'
                  filters={modelFilters}
                  flowSensitiveVisible={flowSensitiveVisible}
                  adminData={consoleData}
                />
              </Suspense>
            </div>
          ) : (
            <Suspense fallback={<Skeleton className='h-96 w-full' />}>
              <LazyAdminAnalytics
                section={activeView}
                filters={modelFilters}
                flowSensitiveVisible={flowSensitiveVisible}
                adminData={consoleData}
              />
            </Suspense>
          )}
        </div>
      </SectionPageLayout.Content>
    </SectionPageLayout>
  )
}
