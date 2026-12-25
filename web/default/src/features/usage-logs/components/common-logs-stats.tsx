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
import { useQuery } from '@tanstack/react-query'
import { getRouteApi } from '@tanstack/react-router'
import { useTranslation } from 'react-i18next'

import { Skeleton } from '@/components/ui/skeleton'
import { formatLogQuota } from '@/lib/format'
import { cn } from '@/lib/utils'

import { getLogStats, getUserLogStats } from '../api'
import { buildApiParams } from '../lib/utils'
import type { GetLogStatsResponse } from '../types'
import { useLogsViewScope, useUsageLogsContext } from './usage-logs-provider'

const route = getRouteApi('/_authenticated/usage-logs/$section')

function StatBadge(props: {
  label: string
  value: string | number
  accent: string
}) {
  return (
    <span className='border-border/60 bg-muted/25 inline-flex h-7 items-center gap-2 rounded-md border px-2.5 text-xs shadow-xs'>
      <span className={cn('h-3.5 w-0.5 rounded-full', props.accent)} />
      <span className='text-muted-foreground'>{props.label}</span>
      <span className='text-foreground/85 font-mono font-semibold tabular-nums'>
        {props.value}
      </span>
    </span>
  )
}

export function CommonLogsStats() {
  const { isAdminView: isAdmin } = useLogsViewScope()
  const searchParams = route.useSearch()
  const { sensitiveVisible } = useUsageLogsContext()

  const { data, isLoading, isError } = useQuery({
    queryKey: ['usage-logs-stats', isAdmin, searchParams],
    queryFn: () => {
      const params = buildApiParams({
        page: 1,
        pageSize: 1,
        searchParams,
        columnFilters: [],
        isAdmin,
      })

      return isAdmin ? getLogStats(params) : getUserLogStats(params)
    },
    placeholderData: (previousData, previousQuery) =>
      previousQuery?.queryKey[1] === isAdmin ? previousData : undefined,
    staleTime: Infinity,
    gcTime: 0,
    refetchOnMount: 'always',
    refetchOnWindowFocus: false,
    refetchOnReconnect: false,
    refetchInterval: false,
    refetchIntervalInBackground: false,
  })

  if (isLoading) {
    return (
      <div className='flex items-center gap-2'>
        <Skeleton className='h-7 w-[150px] rounded-md' />
        <Skeleton className='h-7 w-[100px] rounded-md' />
        <Skeleton className='h-7 w-[120px] rounded-md' />
        <Skeleton className='h-7 w-[135px] rounded-md' />
      </div>
    )
  }

  return (
    <LogStatsBadges
      result={isError ? undefined : data}
      sensitiveVisible={sensitiveVisible}
    />
  )
}

export function LogStatsBadges(props: {
  result?: GetLogStatsResponse
  sensitiveVisible: boolean
}) {
  const { t } = useTranslation()
  const stats = props.result?.data
  if (!props.result?.success || !stats?.coverage) {
    return (
      <span className='text-muted-foreground text-xs'>
        {t('Usage unavailable')}
      </span>
    )
  }

  const cacheHitRate =
    stats.cache_input_tokens > 0 ? `${stats.cache_hit_rate.toFixed(1)}%` : '-'

  return (
    <div className='flex flex-wrap items-center gap-2'>
      <StatBadge
        label={t('Usage')}
        value={props.sensitiveVisible ? formatLogQuota(stats.quota) : '••••'}
        accent='bg-sky-500/70'
      />
      <StatBadge label={t('RPM')} value={stats.rpm} accent='bg-rose-500/65' />
      <StatBadge label={t('TPM')} value={stats.tpm} accent='bg-slate-400/70' />
      <StatBadge
        label={t('Cache hit rate')}
        value={cacheHitRate}
        accent='bg-emerald-500/70'
      />
      {(stats.coverage.truncated || stats.coverage.has_incidents) && (
        <span className='text-warning text-xs'>{t('Partial coverage')}</span>
      )}
    </div>
  )
}
