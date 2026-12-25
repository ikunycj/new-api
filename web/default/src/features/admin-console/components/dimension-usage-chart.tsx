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
*/
import { useQuery } from '@tanstack/react-query'
import { VChart } from '@visactor/react-vchart'
import { Layers3, RadioTower } from 'lucide-react'
import { useCallback, useEffect, useMemo, useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'

import {
  Empty,
  EmptyDescription,
  EmptyHeader,
  EmptyMedia,
  EmptyTitle,
} from '@/components/ui/empty'
import { IconBadge } from '@/components/ui/icon-badge'
import { Skeleton } from '@/components/ui/skeleton'
import { useThemeCustomization } from '@/context/theme-customization-provider'
import { useTheme } from '@/context/theme-provider'
import { getAdminConsoleCacheTrend } from '@/features/admin-console/api'
import {
  buildCacheTrendChartValues,
  summarizeCacheTrend,
} from '@/features/admin-console/cache-trend'
import { formatChannelDisplayName } from '@/features/admin-console/channel-display'
import { getPricingGroups } from '@/features/channels/api'
import { toContentLocale } from '@/i18n/languages'
import { processChartData } from '@/features/dashboard/lib'
import type {
  ConsoleChartRange,
  DashboardMetric,
  QuotaDataItem,
} from '@/features/dashboard/types'
import { formatCompactNumber, formatNumber, formatQuota } from '@/lib/format'
import { useThemeRadiusPx } from '@/lib/theme-radius'
import { formatChartTime, type TimeGranularity } from '@/lib/time'
import { VCHART_OPTION } from '@/lib/vchart'

let themeManagerPromise: Promise<
  (typeof import('@visactor/vchart'))['ThemeManager']
> | null = null

interface DimensionUsageChartProps {
  title: string
  dimension: 'group' | 'channel'
  data: QuotaDataItem[]
  loading?: boolean
  timeGranularity: TimeGranularity
  metric?: DashboardMetric
  consoleRange: ConsoleChartRange
}

interface UsageTooltipItem {
  value: string | number
  datum?: Record<string, unknown>
}

export function DimensionUsageChart(props: DimensionUsageChartProps) {
  const { t, i18n } = useTranslation()
  const contentLocale = toContentLocale(i18n.resolvedLanguage || i18n.language)
  const { resolvedTheme } = useTheme()
  const { customization } = useThemeCustomization()
  const chartRadius = useThemeRadiusPx(
    '--radius-md',
    `${customization.preset}:${customization.radius}`
  )
  const [themeReady, setThemeReady] = useState(false)
  const [selectedModels, setSelectedModels] = useState<string[] | undefined>()
  const themeManagerRef = useRef<
    (typeof import('@visactor/vchart'))['ThemeManager'] | null
  >(null)
  const pricingGroupsQuery = useQuery({
    queryKey: ['pricing-groups', contentLocale],
    queryFn: () => getPricingGroups(contentLocale),
    enabled: props.dimension === 'group',
    staleTime: Infinity,
    gcTime: 0,
    refetchOnMount: 'always',
    refetchOnWindowFocus: false,
    refetchOnReconnect: false,
    refetchInterval: false,
    refetchIntervalInBackground: false,
  })
  const { start_timestamp, end_timestamp, revision } = props.consoleRange
  const timezoneOffset = new Date().getTimezoneOffset()
  const cacheTrendQuery = useQuery({
    queryKey: [
      'admin-console-cache-trend',
      revision,
      props.dimension,
      start_timestamp,
      end_timestamp,
      props.timeGranularity,
      timezoneOffset,
    ],
    queryFn: ({ client }) =>
      getAdminConsoleCacheTrend(client, {
        revision,
        dimension: props.dimension,
        start_timestamp,
        end_timestamp,
        granularity: props.timeGranularity,
        timezone_offset: timezoneOffset,
      }),
    enabled: !props.loading,
    retry: false,
    staleTime: Infinity,
    gcTime: 0,
    refetchOnMount: 'always',
    refetchOnWindowFocus: false,
    refetchOnReconnect: false,
    refetchInterval: false,
    refetchIntervalInBackground: false,
  })

  useEffect(() => {
    const updateTheme = async () => {
      setThemeReady(false)
      if (!themeManagerPromise) {
        themeManagerPromise = import('@visactor/vchart').then(
          (module) => module.ThemeManager
        )
      }
      const ThemeManager = await themeManagerPromise
      themeManagerRef.current = ThemeManager
      ThemeManager.setCurrentTheme(resolvedTheme === 'dark' ? 'dark' : 'light')
      setThemeReady(true)
    }

    void updateTheme()
  }, [resolvedTheme])

  const pricingGroupLabels = useMemo(() => {
    if (!pricingGroupsQuery.data?.success) return new Map<string, string>()
    return new Map(
      (pricingGroupsQuery.data.data ?? []).map((group) => [
        group,
        pricingGroupsQuery.data?.display_names?.[group] || group,
      ])
    )
  }, [pricingGroupsQuery.data])
  const pricingGroupNames = useMemo(
    () => [...pricingGroupLabels.keys()],
    [pricingGroupLabels]
  )
  const dimensionData = useMemo(() => {
    if (props.dimension === 'group') {
      const pricingGroupSet = new Set(pricingGroupNames)
      return props.data.flatMap((item) => {
        const pricingGroup = item.use_group?.trim()
        if (!pricingGroup || !pricingGroupSet.has(pricingGroup)) return []
        return [
          {
            ...item,
            model_name: pricingGroupLabels.get(pricingGroup) || pricingGroup,
          },
        ]
      })
    }

    return props.data.map((item) => ({
      ...item,
      model_name: formatChannelDisplayName(item.channel_name, item.channel_id),
    }))
  }, [pricingGroupLabels, pricingGroupNames, props.data, props.dimension])
  const pricingGroupsFailed =
    props.dimension === 'group' &&
    (pricingGroupsQuery.isError || pricingGroupsQuery.data?.success === false)
  const dimensionLoading =
    props.loading ||
    (props.dimension === 'group' && pricingGroupsQuery.isLoading)

  const chartData = useMemo(
    () =>
      processChartData(
        dimensionLoading ? [] : dimensionData,
        props.timeGranularity,
        t,
        chartRadius,
        props.metric,
        props.consoleRange
      ),
    [
      chartRadius,
      dimensionData,
      dimensionLoading,
      props.consoleRange,
      props.metric,
      props.timeGranularity,
      t,
    ]
  )
  const Icon = props.dimension === 'group' ? Layers3 : RadioTower
  const cacheTrendPoints = useMemo(() => {
    const points = cacheTrendQuery.data ?? []
    if (props.dimension !== 'group') return points
    if (!pricingGroupsQuery.data?.success) return []
    const pricingGroupSet = new Set(pricingGroupNames)
    return points.flatMap((point) => {
      const groupName = point.name.trim()
      if (!pricingGroupSet.has(groupName)) return []
      return [
        {
          ...point,
          name: pricingGroupLabels.get(groupName) || groupName,
        },
      ]
    })
  }, [
    cacheTrendQuery.data,
    pricingGroupLabels,
    pricingGroupNames,
    pricingGroupsQuery.data?.success,
    props.dimension,
  ])
  const cacheTrendValues = useMemo(() => {
    if (!cacheTrendQuery.isSuccess || dimensionData.length === 0) return []
    const areaValues = (chartData.spec_area.data?.[0]?.values ?? []) as {
      Time?: unknown
      Model?: unknown
    }[]
    return buildCacheTrendChartValues(
      dimensionData,
      areaValues,
      cacheTrendPoints,
      props.timeGranularity
    )
  }, [
    cacheTrendPoints,
    cacheTrendQuery.isSuccess,
    chartData.spec_area.data,
    dimensionData,
    props.timeGranularity,
  ])
  const cacheTrendHasSeries = cacheTrendValues.length > 0
  const availableModels = useMemo(
    () => new Set(cacheTrendValues.map((value) => value.Model)),
    [cacheTrendValues]
  )
  const effectiveSelectedModels = useMemo(() => {
    if (!selectedModels) return undefined
    const selected = selectedModels.filter((model) =>
      availableModels.has(model)
    )
    return selected.length > 0 ? selected : undefined
  }, [availableModels, selectedModels])
  const cacheTrendSummary = useMemo(
    () => summarizeCacheTrend(cacheTrendValues, effectiveSelectedModels),
    [cacheTrendValues, effectiveSelectedModels]
  )
  const handleLegendItemClick = useCallback((event: { value?: unknown }) => {
    if (!Array.isArray(event.value)) return
    const models = event.value.filter(
      (value): value is string => typeof value === 'string'
    )
    setSelectedModels(models.length > 0 ? models : undefined)
  }, [])
  const spec = useMemo(() => {
    const areaTooltip = chartData.spec_area.tooltip
    if (!areaTooltip) return chartData.spec_area

    const areaData = chartData.spec_area.data[0]
    const areaModels = new Set(
      areaData.values.map((datum: { Model: string }) => datum.Model)
    )
    const otherLabel = t('Other')
    const usageByTime = new Map<
      string,
      Map<
        string,
        { tokens: number; quota: number; cacheInput: number; cacheRead: number }
      >
    >()
    const getUsage = (time: string, model: string) => {
      const bucket = usageByTime.get(time) ?? new Map()
      const usage = bucket.get(model) ?? {
        tokens: 0,
        quota: 0,
        cacheInput: 0,
        cacheRead: 0,
      }
      bucket.set(model, usage)
      usageByTime.set(time, bucket)
      return usage
    }
    for (const item of dimensionData) {
      const time = formatChartTime(item.created_at, props.timeGranularity)
      const model = item.model_name || otherLabel
      const tokens = Number(item.token_used) || 0
      const quota = Number(item.quota) || 0
      const usage = getUsage(time, model)
      usage.tokens += tokens
      usage.quota += quota
      if (!areaModels.has(model)) {
        const other = getUsage(time, otherLabel)
        other.tokens += tokens
        other.quota += quota
      }
    }
    for (const point of cacheTrendValues) {
      const model = areaModels.has(point.Model) ? point.Model : otherLabel
      const usage = getUsage(point.Time, model)
      usage.cacheInput += point.CacheInputTokens
      usage.cacheRead += point.CacheReadTokens
    }
    const readUsage = (datum: Record<string, unknown>) =>
      usageByTime.get(String(datum.Time))?.get(String(datum.Model))
    const formatUsageTokens = (datum: Record<string, unknown>) =>
      formatNumber(readUsage(datum)?.tokens ?? 0)
    const formatUsageQuota = (datum: Record<string, unknown>) =>
      formatQuota(readUsage(datum)?.quota ?? 0)
    const formatCacheHit = (datum: Record<string, unknown>) => {
      const usage = readUsage(datum)
      if (!usage || usage.cacheInput === 0) return '-'
      const rate = (usage.cacheRead / usage.cacheInput) * 100
      return `${formatNumber(usage.cacheRead)} Token (${rate.toFixed(2)}%)`
    }
    const usageTooltipContent = [
      { key: t('Token usage'), value: formatUsageTokens, hasShape: false },
      { key: t('Cost'), value: formatUsageQuota, hasShape: false },
    ]
    const markTitle = {
      value: (datum: Record<string, unknown>) =>
        `${datum.Model} · ${datum.Time}`,
    }
    const tooltip = {
      ...areaTooltip,
      mark: {
        ...areaTooltip.mark,
        title: markTitle,
        content: [
          ...usageTooltipContent,
          { key: t('Cache hits'), value: formatCacheHit, hasShape: false },
        ],
      },
      dimension: {
        ...areaTooltip.dimension,
        updateContent: (items: UsageTooltipItem[]) =>
          areaTooltip.dimension
            .updateContent(items)
            .map((item: UsageTooltipItem) => {
              if (!item.datum) return item
              const tokens = formatUsageTokens(item.datum)
              const quota = formatUsageQuota(item.datum)
              return {
                ...item,
                value: t(
                  '{{tokens}} tokens · Cost {{cost}} · Cache hits {{hits}}',
                  { tokens, cost: quota, hits: formatCacheHit(item.datum) }
                ),
              }
            }),
      },
    }
    if (cacheTrendValues.length === 0) {
      return { ...chartData.spec_area, tooltip }
    }

    const usageSeriesId = 'dimension-usage-series'
    const cacheSeriesId = 'cache-rate-series'
    const areaAxes =
      Array.isArray(chartData.spec_area.axes) &&
      chartData.spec_area.axes.length > 0
        ? chartData.spec_area.axes
        : [
            { orient: 'bottom', type: 'band' },
            {
              orient: 'left',
              type: 'linear',
              seriesId: usageSeriesId,
            },
          ]
    return {
      ...chartData.spec_area,
      type: 'common',
      data: [areaData, { id: 'cacheTrendData', values: cacheTrendValues }],
      series: [
        {
          id: usageSeriesId,
          type: 'area',
          dataId: areaData.id,
          xField: 'Time',
          yField: 'Usage',
          seriesField: 'Model',
          stack: false,
          area: chartData.spec_area.area,
          line: chartData.spec_area.line,
          point: chartData.spec_area.point,
        },
        {
          id: cacheSeriesId,
          type: 'line',
          dataId: 'cacheTrendData',
          xField: 'Time',
          yField: 'CacheRate',
          seriesField: 'Model',
          zIndex: 10,
          line: {
            style: {
              lineWidth: 2,
              lineDash: [4, 3],
              curveType: 'monotone',
            },
          },
          point: chartData.spec_area.point,
          tooltip: {
            dimension: { visible: false },
            mark: {
              title: markTitle,
              content: [
                ...usageTooltipContent,
                {
                  key: t('Token hit rate'),
                  value: (datum: Record<string, unknown>) => {
                    const inputTokens = Number(datum?.CacheInputTokens)
                    const rate = Number(datum?.CacheRate)
                    return inputTokens > 0 && Number.isFinite(rate)
                      ? `${rate.toFixed(2)}%`
                      : '-'
                  },
                },
                {
                  key: t('Cached input tokens'),
                  value: (datum: Record<string, unknown>) =>
                    formatNumber(Number(datum?.CacheReadTokens) || 0),
                },
                {
                  key: t('Cache write tokens'),
                  value: (datum: Record<string, unknown>) =>
                    formatNumber(Number(datum?.CacheWriteTokens) || 0),
                },
                {
                  key: t('Requests with cache hits'),
                  value: (datum: Record<string, unknown>) => {
                    const hitRequests = Number(datum?.CacheHitRequests) || 0
                    const eligibleRequests =
                      Number(datum?.CacheEligibleRequests) || 0
                    const rate =
                      eligibleRequests > 0
                        ? ` (${((hitRequests / eligibleRequests) * 100).toFixed(1)}%)`
                        : ''
                    return `${formatNumber(hitRequests)} / ${formatNumber(eligibleRequests)}${rate}`
                  },
                },
              ],
            },
          },
        },
      ],
      axes: [
        ...areaAxes,
        {
          id: 'cache-rate-axis',
          orient: 'right',
          type: 'linear',
          seriesId: cacheSeriesId,
          min: 0,
          max: 100,
          visible: true,
          label: {
            formatMethod: (value: number | string) => `${value}%`,
          },
        },
      ],
      color: chartData.spec_area.color,
      legends: effectiveSelectedModels
        ? {
            ...chartData.spec_area.legends,
            defaultSelected: effectiveSelectedModels,
          }
        : chartData.spec_area.legends,
      tooltip,
    }
  }, [
    cacheTrendValues,
    chartData.spec_area,
    dimensionData,
    effectiveSelectedModels,
    props.timeGranularity,
    t,
  ])
  let chartContent = themeReady ? (
    <VChart
      key={`${props.dimension}-${props.metric}-${props.timeGranularity}-${start_timestamp}-${end_timestamp}-${resolvedTheme}`}
      spec={{
        ...spec,
        title: { visible: false },
        theme: resolvedTheme === 'dark' ? 'dark' : 'light',
        background: 'transparent',
      }}
      option={VCHART_OPTION}
      onLegendItemClick={handleLegendItemClick}
    />
  ) : null

  if (dimensionData.length === 0) {
    const emptyTitle =
      props.dimension === 'group'
        ? t('No usage attributed to pricing groups')
        : t('No channel usage')
    const emptyDescription =
      props.dimension === 'group'
        ? t('Only existing pricing groups are included.')
        : t('No channel requests during the selected period.')
    chartContent = (
      <Empty className='h-full border-0 py-8'>
        <EmptyHeader>
          <EmptyMedia variant='icon'>
            <Icon />
          </EmptyMedia>
          <EmptyTitle>{emptyTitle}</EmptyTitle>
          <EmptyDescription>{emptyDescription}</EmptyDescription>
        </EmptyHeader>
      </Empty>
    )
  }
  if (pricingGroupsFailed) {
    chartContent = (
      <Empty className='h-full border-0 py-8'>
        <EmptyHeader>
          <EmptyMedia variant='icon'>
            <Layers3 />
          </EmptyMedia>
          <EmptyTitle>
            {t('Failed to load the pricing group catalog')}
          </EmptyTitle>
          <EmptyDescription>
            {t('Could not retrieve pricing groups. Please try again later.')}
          </EmptyDescription>
        </EmptyHeader>
      </Empty>
    )
  }
  if (dimensionLoading) {
    chartContent = <Skeleton className='h-full w-full' />
  }

  return (
    <div className='overflow-hidden rounded-lg border'>
      <div className='space-y-1.5 border-b px-3 py-2 sm:px-5 sm:py-3'>
        <div className='flex w-full items-center gap-2'>
          <IconBadge
            tone={props.dimension === 'group' ? 'chart-2' : 'chart-3'}
            size='sm'
          >
            <Icon />
          </IconBadge>
          <div className='text-sm font-semibold'>{props.title}</div>
          <span className='text-muted-foreground text-xs'>
            {t('Total')} {chartData.totalCountDisplay}
          </span>
        </div>
        {cacheTrendQuery.isError && (
          <p role='alert' className='text-destructive pl-8 text-xs'>
            {t('Failed to load cache trends')}
          </p>
        )}
        {cacheTrendHasSeries && (
          <div className='text-muted-foreground flex flex-wrap items-center gap-x-3 gap-y-1 pl-8 text-xs tabular-nums'>
            <span>
              {t('Cache hits')}{' '}
              <strong className='text-foreground/85 font-medium'>
                {formatCompactNumber(cacheTrendSummary.cacheReadTokens)}
              </strong>{' '}
              Token
            </span>
            <span>
              {t('Token hit rate')}{' '}
              <strong className='text-foreground/85 font-medium'>
                {cacheTrendSummary.cacheInputTokens > 0
                  ? `${cacheTrendSummary.tokenHitRate.toFixed(1)}%`
                  : '-'}
              </strong>
            </span>
            <span>
              {t('Request hits')}{' '}
              <strong className='text-foreground/85 font-medium'>
                {formatCompactNumber(cacheTrendSummary.cacheHitRequests)} /{' '}
                {formatCompactNumber(cacheTrendSummary.cacheEligibleRequests)}
                {cacheTrendSummary.cacheEligibleRequests > 0
                  ? ` (${cacheTrendSummary.requestHitRate.toFixed(1)}%)`
                  : ''}
              </strong>
            </span>
            {cacheTrendSummary.cacheWriteTokens > 0 && (
              <span>
                {t('Cache Write')}{' '}
                <strong className='text-foreground/85 font-medium'>
                  {formatCompactNumber(cacheTrendSummary.cacheWriteTokens)}
                </strong>{' '}
                Token
              </span>
            )}
          </div>
        )}
      </div>

      <div className='h-64 p-1.5 sm:p-2'>{chartContent}</div>
    </div>
  )
}
