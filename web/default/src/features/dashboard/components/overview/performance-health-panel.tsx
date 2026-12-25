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
import { HeartPulse, LayoutGrid, RefreshCw, Rows3 } from 'lucide-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'

import { Alert, AlertDescription, AlertTitle } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { Skeleton } from '@/components/ui/skeleton'
import { getGroupStatus } from '@/features/channel-monitors/api'
import { getPricingGroups } from '@/features/channels/api'
import { useIsAdmin } from '@/hooks/use-admin'
import { toContentLocale } from '@/i18n/languages'
import { getUserGroups } from '@/lib/api'
import { cn } from '@/lib/utils'
import { useAuthStore } from '@/stores/auth-store'

import { PerformanceHealthGroups } from './performance-health-groups'

const segmentClass =
  'flex items-center gap-0.5 rounded-[9px] bg-neutral-200/60 p-[3px] dark:bg-muted'
const choiceClass =
  'flex h-[30px] min-w-0 items-center justify-center rounded-md text-[13px] font-medium text-muted-foreground transition-colors hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring aria-pressed:bg-card aria-pressed:shadow-sm pointer-coarse:h-10'

export function PerformanceHealthPanel() {
  const { t, i18n } = useTranslation()
  const periods = [
    { hours: 24, label: t('24 hours') },
    { hours: 168, label: t('7 days') },
    { hours: 720, label: t('30 days') },
  ]
  const [windowHours, setWindowHours] = useState<number>(24)
  const [layout, setLayout] = useState<'cards' | 'list'>('cards')
  const userId = useAuthStore((state) => state.auth.user?.id)
  const contentLocale = toContentLocale(i18n.resolvedLanguage || i18n.language)
  const isAdmin = useIsAdmin()
  const userGroupsQuery = useQuery({
    queryKey: ['user-groups', userId, contentLocale],
    queryFn: () => getUserGroups(contentLocale),
    enabled: !isAdmin,
    staleTime: 0,
  })
  const pricingGroupsQuery = useQuery({
    queryKey: ['pricing-groups', contentLocale],
    queryFn: () => getPricingGroups(contentLocale),
    enabled: isAdmin,
    staleTime: 0,
  })
  const statusQuery = useQuery({
    queryKey: ['group-status', userId],
    queryFn: getGroupStatus,
    staleTime: Infinity,
    gcTime: 0,
    refetchOnMount: 'always',
    refetchOnWindowFocus: false,
    refetchOnReconnect: false,
    refetchInterval: false,
    refetchIntervalInBackground: false,
  })
  const monitors = (statusQuery.data ?? []).filter(
    (monitor) => monitor.can_test
  )
  const groupLabels = isAdmin
    ? Object.fromEntries(
        Object.entries(pricingGroupsQuery.data?.display_names ?? {}).map(
          ([group, desc]) => [
            group,
            {
              desc,
              tags: pricingGroupsQuery.data?.group_tags?.[group],
              remark: pricingGroupsQuery.data?.group_remarks?.[group],
            },
          ]
        )
      )
    : (userGroupsQuery.data?.data ?? {})
  const failedCount = monitors.filter(
    (monitor) => monitor.status === 'failed'
  ).length

  return (
    <section
      data-tour='health'
      className='@container/health min-w-0 space-y-3.5 @[696px]/health:space-y-[18px]'
    >
      <div className='grid grid-cols-[1fr_auto_auto] items-center gap-x-2 gap-y-3 @[696px]/health:flex @[696px]/health:flex-wrap @[696px]/health:gap-3'>
        <div className='me-auto flex min-w-0 flex-wrap items-center gap-x-2.5 gap-y-1'>
          <HeartPulse
            aria-hidden='true'
            className='size-[22px] shrink-0 text-emerald-700 dark:text-emerald-400'
          />
          <h3 className='shrink-0 text-[17px] font-semibold @[696px]/health:text-lg'>
            {t('Performance health')}
          </h3>
          {monitors.length > 0 && (
            <div className='text-muted-foreground flex flex-wrap items-center gap-x-2.5 text-xs @[440px]/health:border-s @[440px]/health:ps-2 @[696px]/health:ms-1.5 @[696px]/health:ps-3.5 @[696px]/health:text-[13px]'>
              <span>{t('{{total}} groups', { total: monitors.length })}</span>
              {failedCount > 0 && (
                <span className='text-destructive'>
                  {t('{{total}} unhealthy', { total: failedCount })}
                </span>
              )}
            </div>
          )}
        </div>
        <div
          className={cn(segmentClass, 'col-span-3 row-start-2')}
          role='group'
          aria-label={t('Availability period')}
        >
          {periods.map((period) => (
            <button
              key={period.hours}
              type='button'
              aria-pressed={windowHours === period.hours}
              onClick={() => setWindowHours(period.hours)}
              className={cn(
                choiceClass,
                'flex-1 whitespace-nowrap px-1 aria-pressed:text-foreground @[696px]/health:flex-none @[696px]/health:px-3'
              )}
            >
              {period.label}
            </button>
          ))}
        </div>
        <div
          role='group'
          aria-label={t('Layout')}
          className={cn(segmentClass, 'col-start-2 row-start-1')}
        >
          {(['cards', 'list'] as const).map((mode) => {
            const Icon = mode === 'cards' ? LayoutGrid : Rows3
            const label = mode === 'cards' ? t('Card view') : t('List view')
            return (
              <button
                key={mode}
                type='button'
                className={cn(
                  choiceClass,
                  'w-[34px] aria-pressed:text-primary pointer-coarse:w-11'
                )}
                aria-label={label}
                title={label}
                aria-pressed={layout === mode}
                onClick={() => setLayout(mode)}
              >
                <Icon className='size-4' aria-hidden='true' />
              </button>
            )
          })}
        </div>
        <Button
          type='button'
          variant='outline'
          size='icon'
          className='bg-card col-start-3 row-start-1 size-9 rounded-lg pointer-coarse:size-11'
          aria-label={t('Refresh')}
          title={t('Refresh')}
          disabled={statusQuery.isFetching}
          onClick={() => void statusQuery.refetch()}
        >
          <RefreshCw
            aria-hidden='true'
            className={cn('size-4', statusQuery.isFetching && 'animate-spin')}
          />
        </Button>
      </div>
      {statusQuery.isError && (
        <Alert variant='destructive'>
          <AlertTitle>{t('Failed to load group status')}</AlertTitle>
          <AlertDescription>{statusQuery.error.message}</AlertDescription>
        </Alert>
      )}
      {statusQuery.isLoading && (
        <div className='grid gap-3.5 @[696px]/health:grid-cols-2 @[1021px]/health:grid-cols-3'>
          {[0, 1, 2].map((index) => (
            <Skeleton key={index} className='h-[260px] w-full rounded-xl' />
          ))}
        </div>
      )}
      {statusQuery.isSuccess && monitors.length === 0 && (
        <div className='text-muted-foreground rounded-lg border px-4 py-8 text-center text-sm'>
          {t('No group status available')}
        </div>
      )}
      {monitors.length > 0 && (
        <PerformanceHealthGroups
          monitors={monitors}
          groupLabels={groupLabels}
          periodHours={windowHours}
          layout={layout}
        />
      )}
    </section>
  )
}
