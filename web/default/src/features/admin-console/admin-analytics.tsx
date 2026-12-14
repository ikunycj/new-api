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
import { useMemo, useState } from 'react'

import { DimensionUsageChart } from '@/features/admin-console/components/dimension-usage-chart'
import type { AdminConsoleDataState } from '@/features/admin-console/types'
import { getUserQuotaDates } from '@/features/dashboard/api'
import { FlowCharts } from '@/features/dashboard/components/flow/flow-charts'
import { ConsumptionDistributionChart } from '@/features/dashboard/components/models/consumption-distribution-chart'
import { LogStatCards } from '@/features/dashboard/components/models/log-stat-cards'
import { ModelCharts } from '@/features/dashboard/components/models/model-charts'
import { UserCharts } from '@/features/dashboard/components/users/user-charts'
import { DEFAULT_TIME_GRANULARITY } from '@/features/dashboard/constants'
import { usageChartData } from '@/features/dashboard/lib/usage-chart'
import type {
  ConsoleChartRange,
  DashboardFilters,
} from '@/features/dashboard/types'
import dayjs from '@/lib/dayjs'

export type AdminAnalyticsSection = 'overview' | 'flow'

interface AdminAnalyticsProps {
  section: AdminAnalyticsSection
  filters: DashboardFilters
  flowSensitiveVisible: boolean
  adminData: AdminConsoleDataState
}

export function AdminAnalytics(props: AdminAnalyticsProps) {
  if (props.section === 'flow') {
    return (
      <FlowCharts
        filters={props.filters}
        sensitiveVisible={props.flowSensitiveVisible}
        includeAdminData
      />
    )
  }

  const coverage = props.adminData.stats?.coverage
  const start = Math.ceil((coverage?.start ?? 0) / 3600) * 3600
  const end = Math.floor((coverage?.end ?? 0) / 3600) * 3600
  return (
    <div className='space-y-3 sm:space-y-4'>
      <LogStatCards includeAdminData adminData={props.adminData} />
      {coverage &&
        (start < end ? (
          <HourlyCharts
            revision={coverage.revision}
            filters={props.filters}
            start={start}
            end={end}
          />
        ) : (
          <p className='text-muted-foreground text-xs'>
            所选时段没有完整的小时明细。
          </p>
        ))}
    </div>
  )
}

function HourlyCharts(props: {
  revision: number
  filters: DashboardFilters
  start: number
  end: number
}) {
  const [topUserLimit, setTopUserLimit] = useState(10)
  const timeGranularity =
    props.filters.time_granularity ?? DEFAULT_TIME_GRANULARITY
  const range = useMemo<ConsoleChartRange>(
    () => ({
      revision: props.revision,
      start_timestamp: props.start,
      end_timestamp: props.end - 1,
    }),
    [props.start, props.end, props.revision]
  )
  const usage = useQuery({
    queryKey: ['admin-console-usage', range],
    queryFn: async ({ client }) => {
      const response = await getUserQuotaDates(range, true)
      return usageChartData(client, response, '用量统计加载失败')
    },
    staleTime: 60_000,
    refetchOnWindowFocus: false,
    refetchOnReconnect: false,
    retry: false,
  })

  return (
    <div className='grid gap-3 md:grid-cols-2'>
      <p className='text-muted-foreground col-span-full text-xs tabular-nums'>
        图表按完整小时统计，{dayjs.unix(props.start).format('YYYY-MM-DD HH:mm')}{' '}
        至 {dayjs.unix(props.end).format('YYYY-MM-DD HH:mm')}
      </p>
      {usage.isError ? (
        <p role='alert' className='text-destructive col-span-full text-sm'>
          用量统计加载失败
        </p>
      ) : (
        <>
          <ConsumptionDistributionChart
            consoleRange={range}
            data={usage.data ?? []}
            loading={usage.isLoading}
            timeGranularity={timeGranularity}
            metric={props.filters.metric}
            compact
          />
          <ModelCharts
            consoleRange={range}
            data={usage.data ?? []}
            loading={usage.isLoading}
            timeGranularity={timeGranularity}
            compact
          />
          {(['group', 'channel'] as const).map((dimension) => (
            <DimensionUsageChart
              key={dimension}
              title={dimension === 'group' ? '分组用量' : '渠道用量'}
              dimension={dimension}
              data={usage.data ?? []}
              loading={usage.isLoading}
              timeGranularity={timeGranularity}
              metric={props.filters.metric}
              consoleRange={range}
            />
          ))}
        </>
      )}
      <UserCharts
        filters={props.filters}
        consoleRange={range}
        topUserLimit={topUserLimit}
        onTopUserLimitChange={setTopUserLimit}
        compact
      />
    </div>
  )
}
