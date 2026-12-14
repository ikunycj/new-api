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

function formatCompactNumber(value: number): string {
  if (!Number.isFinite(value)) return '0'
  return new Intl.NumberFormat('zh-CN', {
    notation: Math.abs(value) >= 10_000 ? 'compact' : 'standard',
    maximumFractionDigits: 2,
  }).format(value)
}

function formatTokenAmount(value: number): string {
  if (!Number.isFinite(value)) return '0.00M'
  const absolute = Math.abs(value)
  const divisor = absolute >= 1_000_000_000 ? 1_000_000_000 : 1_000_000
  const suffix = divisor === 1_000_000_000 ? 'B' : 'M'
  return `${(value / divisor).toFixed(2)}${suffix}`
}

function formatDuration(seconds: number): string {
  if (!Number.isFinite(seconds) || seconds <= 0) return '0 秒'
  if (seconds < 1) return `${Math.round(seconds * 1000)} 毫秒`
  return `${seconds.toFixed(seconds >= 10 ? 0 : 2)} 秒`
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
  const { coverage } = props
  const formatTime = (timestamp: number) =>
    dayjs.unix(timestamp).format('YYYY-MM-DD HH:mm')
  const labels = {
    partial: '部分覆盖',
    pending: '用量待更新',
    missing: '用量未覆盖',
    unavailable: '用量暂不可用',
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
          {formatTime(coverage.start)} 起，统计截至 {formatTime(coverage.end)}
        </span>
      )}
      {incidents.slice(0, 3).map((gap) => (
        <span
          className='text-warning'
          key={`${gap.channel_id}-${gap.start_at}-${gap.end_at}-${gap.reason}`}
        >
          {gap.channel_id ? `渠道 #${gap.channel_id}` : '全部渠道'} ·{' '}
          {dayjs.unix(gap.start_at).format('YYYY-MM-DD HH:mm:ss')} 至{' '}
          {dayjs.unix(gap.end_at).format('YYYY-MM-DD HH:mm:ss')}{' '}
          {gap.reason === 'capture_disabled' ? '停采' : '采集异常'}
        </span>
      ))}
      {incidents.length > 3 && <span>共 {incidents.length} 处采集异常</span>}
      {hasWalletRange && !sharedRange && (
        <span>
          钱包与新增用户 {formatTime(coverage.wallet_start)} 至{' '}
          {formatTime(coverage.wallet_end)}
        </span>
      )}
      {sharedRange &&
        coverage.logs_complete_before !== coverage.wallet_complete_before && (
          <span>
            日志{' '}
            {coverage.logs_complete_before
              ? formatTime(coverage.logs_complete_before)
              : '待更新'}
            {' · '}钱包{' '}
            {coverage.wallet_complete_before
              ? formatTime(coverage.wallet_complete_before)
              : '待更新'}
          </span>
        )}
      {coverage.accounts_at > 0 && (
        <span>账户快照 {formatTime(coverage.accounts_at)}</span>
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
  const stats = props.data.stats
  const coverage = props.snapshot?.coverage
  const accounts =
    coverage && coverage.accounts_at > 0 ? props.snapshot : undefined
  const wallet =
    coverage && coverage.wallet_end > coverage.wallet_start
      ? props.snapshot
      : undefined
  const pending = props.snapshot ? '待更新' : props.data.statsUnavailable
  const logStatus = props.data.statsUnavailable
  const profit = stats?.estimated_net_profit_cny
  const items: ConsoleStatItem[] = [
    {
      title: 'API 密钥',
      unavailable: accounts ? undefined : pending,
      value: accounts && formatCompactNumber(accounts.api_keys.total),
      detail: (
        <>
          <span className='text-success'>
            已用 {stats ? formatCompactNumber(stats.api_keys.active) : '--'}
          </span>
          {' / '}启用{' '}
          {accounts && formatCompactNumber(accounts.api_keys.enabled)}
        </>
      ),
      icon: Key01Icon,
      tone: 'chart-1',
    },
    {
      title: '渠道',
      unavailable: accounts ? undefined : pending,
      value: formatCompactNumber(accounts?.channels.total ?? 0),
      detail: (
        <>
          <span className='text-success'>
            启用 {formatCompactNumber(accounts?.channels.enabled ?? 0)}
          </span>
          {' / '}
          <span className='text-warning'>
            自动禁用{' '}
            {formatCompactNumber(accounts?.channels.auto_disabled ?? 0)}
          </span>
          {' / '}
          <span className='text-destructive'>
            禁用 {formatCompactNumber(accounts?.channels.disabled ?? 0)}
          </span>
        </>
      ),
      icon: ServerStack01Icon,
      tone: 'chart-2',
    },
    {
      title: '平均响应',
      unavailable:
        stats?.performance.average_response_seconds != null
          ? undefined
          : (logStatus ?? '无耗时样本'),
      value: formatDuration(stats?.performance.average_response_seconds ?? 0),
      detail: `P50 ${formatDuration(stats?.performance.response_p50_seconds ?? 0)} / P90 ${formatDuration(stats?.performance.response_p90_seconds ?? 0)} / P99 ${formatDuration(stats?.performance.response_p99_seconds ?? 0)}`,
      icon: Clock01Icon,
      tone: 'chart-4',
    },
    {
      title: '新增用户',
      unavailable: accounts ? undefined : pending,
      value: wallet ? `+${formatCompactNumber(wallet.users.new)}` : '--',
      detail: (
        <>
          活跃 {stats ? formatCompactNumber(stats.users.active) : '--'}
          {' / '}总共 {accounts && formatCompactNumber(accounts.users.total)}
        </>
      ),
      icon: UserAdd01Icon,
      tone: 'chart-4',
    },
    {
      title: '请求',
      unavailable: logStatus,
      value: stats
        ? formatCompactNumber(stats.requests.success + stats.requests.failed)
        : '--',
      detail: stats ? (
        <>
          <span className='text-success'>
            成功 {formatCompactNumber(stats.requests.success)}
          </span>
          {' / '}
          <span className='text-destructive'>
            失败 {stats ? formatCompactNumber(stats.requests.failed) : '--'}
          </span>
        </>
      ) : (
        '成功 -- / 失败 --'
      ),
      icon: ChartUpIcon,
      tone: 'chart-3',
    },
    {
      title: '钱包收入',
      unavailable: wallet ? undefined : pending,
      value: wallet && formatLocalCurrencyAmount(wallet.revenue.amount),
      detail:
        wallet &&
        `订单数 ${wallet.revenue.order_count.toLocaleString('zh-CN')}`,
      icon: MoneyReceive01Icon,
      tone: 'chart-3',
    },
    {
      title: '用户净扣费',
      unavailable: logStatus,
      value: stats ? formatQuota(stats.net_quota) : '--',
      detail: (
        <Tooltip>
          <TooltipTrigger className='cursor-help underline decoration-dotted underline-offset-4'>
            预估净利润{' '}
            {profit == null
              ? '--'
              : profit.toLocaleString('zh-CN', {
                  style: 'currency',
                  currency: 'CNY',
                })}
          </TooltipTrigger>
          <TooltipContent className='max-w-xs'>
            {stats?.profit_unavailable_reason && (
              <p>{stats.profit_unavailable_reason}</p>
            )}
            用户净扣费不含测试和探测，已扣除退款。利润按净扣费折合人民币减去上游成本（含测试和探测）估算。
          </TooltipContent>
        </Tooltip>
      ),
      icon: Coins01Icon,
      tone: 'chart-2',
    },
    {
      title: 'Token 数',
      unavailable: logStatus,
      value: formatTokenAmount(stats?.tokens.total ?? 0),
      detail: (
        <strong className='text-foreground/85 font-semibold'>
          缓存命中{' '}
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
    statsUnavailable = coverage?.status === 'missing' ? '未覆盖' : '待更新'
    if (coverage?.status === 'unavailable') statsUnavailable = '暂不可用'
    if (statsQuery.isError) statsUnavailable = '统计数据加载失败'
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
      <SectionPageLayout.Title>管理控制台</SectionPageLayout.Title>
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
                <TabsTrigger value='overview'>总览</TabsTrigger>
                <TabsTrigger value='flow'>流量</TabsTrigger>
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
                  <AlertTitle>统计数据加载失败</AlertTitle>
                  <AlertDescription>
                    {statsQuery.error instanceof AdminConsoleContractError
                      ? statsQuery.error.message
                      : '请稍后重试。'}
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
