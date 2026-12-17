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
import { useQuery, useQueryClient } from '@tanstack/react-query'
import {
  Bird,
  ChevronDown,
  ChevronRight,
  CircleDashed,
  Clock3,
  Fingerprint,
  Play,
} from 'lucide-react'
import { useCallback, useEffect, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { Button } from '@/components/ui/button'
import { Spinner } from '@/components/ui/spinner'
import { getLatestGroupIQTest } from '@/features/channel-monitors/api'
import { GroupIQTestButton } from '@/features/channel-monitors/components/group-iq-test-button'
import { GroupTestButton } from '@/features/channel-monitors/components/group-test-button'
import { MonitorHistoryBars } from '@/features/channel-monitors/components/monitor-status'
import type {
  GroupStatusMonitor,
  GroupIQTestResult,
} from '@/features/channel-monitors/types'
import {
  ChannelIQTestPreview,
  PelicanFrame,
} from '@/features/channels/components/dialogs/channel-iq-test-preview'
import { getChannelTypeIcon } from '@/features/channels/lib/channel-utils'
import { useMediaQuery } from '@/hooks/use-media-query'
import { toIntlLocale } from '@/i18n/languages'
import { formatTimestampRelative } from '@/lib/format'
import { getLobeIcon } from '@/lib/lobe-icon'
import { cn } from '@/lib/utils'
import { useAuthStore } from '@/stores/auth-store'

type PerformanceHealthGroupsProps = {
  monitors: GroupStatusMonitor[]
  groupLabels: Record<string, { desc: string }>
  layout: 'cards' | 'list'
  periodHours: number
}

const rowGrid =
  'grid grid-cols-[minmax(10rem,1.2fr)_minmax(7rem,1fr)_5rem_4.5rem_minmax(11.5rem,1.15fr)_14rem] items-center gap-3 px-4'
const cardLimit = 6

export function PerformanceHealthGroups(props: PerformanceHealthGroupsProps) {
  const { t } = useTranslation()
  const [showAll, setShowAll] = useState(false)
  const [now, setNow] = useState(() => Math.floor(Date.now() / 1000))
  useEffect(() => {
    const timer = window.setInterval(
      () => setNow(Math.floor(Date.now() / 1000)),
      1000
    )
    return () => window.clearInterval(timer)
  }, [])
  const list = props.layout === 'list'
  const visible =
    list || showAll ? props.monitors : props.monitors.slice(0, cardLimit)
  const remaining = props.monitors.length - cardLimit
  return (
    <div className='space-y-3'>
      <div className={cn(list && 'bg-card overflow-x-auto rounded-xl border')}>
        <div
          className={cn(
            list
              ? 'min-w-[960px] divide-y'
              : 'grid gap-3 @[696px]/health:grid-cols-2 @[696px]/health:gap-4 @[1021px]/health:grid-cols-3'
          )}
        >
          {list && (
            <div
              className={cn(
                rowGrid,
                'text-muted-foreground py-3 text-xs font-medium'
              )}
            >
              <span>
                {t('Group')} / {t('Model')}
              </span>
              <span>{t('Latest 30 test results')}</span>
              <span className='text-right'>{t('Availability rate')}</span>
              <span className='text-right'>{t('Latency')}</span>
              <span>{t('IQ test result')}</span>
              <span className='text-center'>{t('Actions')}</span>
            </div>
          )}
          {visible.map((monitor) => (
            <PerformanceHealthRow
              key={monitor.id}
              monitor={monitor}
              groupName={
                props.groupLabels[monitor.pricing_group]?.desc ||
                monitor.pricing_group
              }
              now={now}
              periodHours={props.periodHours}
              list={list}
            />
          ))}
        </div>
      </div>
      <div className='text-muted-foreground flex flex-wrap items-center justify-between gap-2 px-0.5 text-xs @[696px]/health:grid @[696px]/health:grid-cols-[1fr_auto_1fr]'>
        <div className='flex flex-wrap items-center gap-x-3 gap-y-1'>
          <span className='hidden @[400px]/health:inline'>
            {t('Last 30 checks')}
          </span>
          <span className='inline-flex items-center gap-1.5'>
            <i className='h-[11px] w-[7px] rounded-[2px] bg-[#4bb689]' />
            {t('Success')}
          </span>
          <span className='inline-flex items-center gap-1.5'>
            <i className='h-[7px] w-[7px] rounded-[2px] bg-[#e36a63]' />
            {t('Failed')}
          </span>
          <span>{t('Latest on the right')}</span>
        </div>
        {!list && remaining > 0 && (
          <Button
            type='button'
            variant='ghost'
            size='sm'
            aria-expanded={showAll}
            className='text-foreground h-8 px-1 pointer-coarse:h-11'
            onClick={() => setShowAll(!showAll)}
          >
            {showAll
              ? t('Collapse')
              : t('Show {{total}} more groups', { total: remaining })}
            <ChevronDown
              aria-hidden='true'
              className={cn(showAll && 'rotate-180')}
            />
          </Button>
        )}
      </div>
    </div>
  )
}

function PerformanceHealthRow(props: {
  monitor: GroupStatusMonitor
  groupName: string
  periodHours: number
  now: number
  list: boolean
}) {
  const { t } = useTranslation()
  const { monitor, list } = props
  let availability = monitor.availability_30d
  if (props.periodHours === 168) availability = monitor.availability_7d
  if (props.periodHours === 24) availability = monitor.availability_24h
  const failed = monitor.status === 'failed'
  let status = t('Not tested')
  if (failed) status = t('Unhealthy')
  if (monitor.status === 'success') status = t('Operational')
  const seconds =
    monitor.next_check_at == null ? null : monitor.next_check_at - props.now
  const latency = (
    <strong
      className={cn(
        'text-foreground shrink-0 font-semibold tabular-nums',
        list ? 'text-right text-sm' : 'text-[13px]',
        failed && 'text-red-700 dark:text-red-400'
      )}
    >
      {monitor.latest_latency_ms == null
        ? '--'
        : `${monitor.latest_latency_ms} ms`}
    </strong>
  )
  const testButton = cn(
    'h-[35px] min-w-0 gap-1.5 rounded-[7px] bg-card px-1 text-[13px] shadow-xs pointer-coarse:h-11',
    list && 'gap-1 text-xs',
    !list &&
      '@max-[696px]/health:h-[42px] @max-[696px]/health:pointer-coarse:h-11'
  )
  return (
    <article
      aria-label={props.groupName}
      className={cn(
        'bg-card min-w-0',
        list
          ? cn(rowGrid, 'py-2.5')
          : '@container/card grid grid-cols-[minmax(0,1fr)_auto] items-center rounded-[8px] border p-4 shadow-[0_1px_2px_#28200f06] @[696px]/health:px-[18px] @[696px]/health:pt-[17px] @max-[340px]/health:p-3'
      )}
    >
      <div
        className={cn(
          'flex min-w-0 items-center',
          list ? 'gap-2' : 'gap-3 @max-[300px]/card:gap-1.5'
        )}
      >
        <span
          aria-hidden='true'
          className={cn(
            'grid shrink-0 place-items-center',
            !list &&
              'w-8 @max-[300px]/card:w-6 @max-[300px]/card:[&_svg]:size-6'
          )}
        >
          {getLobeIcon(
            `${getChannelTypeIcon(monitor.logo_type)}.Color`,
            list ? 25 : 29
          )}
        </span>
        <div className='min-w-0'>
          <div className='flex items-center gap-2'>
            <h4
              className={cn(
                'truncate font-semibold',
                list ? 'text-sm' : 'text-[15px] leading-[22px]'
              )}
              title={props.groupName}
            >
              {props.groupName}
            </h4>
            <span
              className={cn(
                'text-muted-foreground inline-flex shrink-0 items-center gap-1.5 text-xs font-medium',
                monitor.status === 'success' &&
                  'text-emerald-700 dark:text-emerald-400',
                failed && 'text-red-700 dark:text-red-400'
              )}
            >
              <i
                className={cn(
                  'size-1.5 rounded-full bg-current',
                  failed && 'bg-[#e15c5a]',
                  monitor.status === 'success' && 'bg-[#24a168]'
                )}
              />
              {status}
            </span>
          </div>
          <span
            className='text-muted-foreground mt-0.5 block truncate text-[12.5px] leading-[18px]'
            title={monitor.test_model}
          >
            {monitor.test_model}
          </span>
        </div>
      </div>
      <div
        className={cn('ms-1.5 text-right', list && 'col-start-3 row-start-1')}
      >
        <strong
          className={cn(
            'block font-semibold tabular-nums',
            list
              ? 'text-base'
              : 'text-[22px] leading-[25px] @max-[300px]/card:text-[19px]'
          )}
        >
          {availability == null ? (
            '--'
          ) : (
            <>
              {availability.toFixed(2)}
              <small
                className={cn('ms-px', list ? 'text-[13px]' : 'text-[15px]')}
              >
                %
              </small>
            </>
          )}
        </strong>
        {!list && (
          <span className='text-muted-foreground mt-0.5 block text-xs leading-[18px]'>
            {t('Availability rate')}
          </span>
        )}
      </div>
      <div
        className={cn(
          'min-w-0',
          list
            ? 'col-start-2 row-start-1'
            : 'col-span-full mt-4 border-b border-border/70 pb-3'
        )}
      >
        <MonitorHistoryBars
          results={monitor.recent_results}
          size={list ? 'row' : 'health'}
        />
        <div
          className={cn(
            'text-muted-foreground flex flex-wrap items-center justify-between gap-x-1.5 text-xs leading-[18px]',
            list ? 'mt-1' : 'mt-[7px]'
          )}
        >
          {!list && (
            <>
              <span className='@max-[265px]/card:hidden'>
                {t('Last 30 checks')}
              </span>
              <span className='inline-flex items-center gap-1.5'>
                {t('Latency')} {latency}
              </span>
            </>
          )}
          <span
            className='inline-flex items-center gap-1 tabular-nums'
            title={`${t('Test interval')} ${monitor.interval_seconds} ${t('seconds')}`}
          >
            <Clock3 aria-hidden='true' className='size-[13px]' />
            {seconds == null && '--'}
            {seconds != null &&
              seconds > 0 &&
              t('Next check in {{seconds}}s', { seconds })}
            {seconds != null && seconds <= 0 && t('Waiting')}
          </span>
        </div>
      </div>
      {list && latency}
      <LatestIQResult
        monitor={monitor}
        groupName={props.groupName}
        list={list}
      />
      <div
        className={cn(
          'grid min-w-0 grid-cols-2',
          list ? 'gap-2' : 'col-span-full gap-2.5'
        )}
      >
        <GroupTestButton
          groupName={props.groupName}
          monitor={monitor}
          label={t('Availability test')}
          className={testButton}
          size='sm'
        />
        <GroupIQTestButton
          groupName={props.groupName}
          monitor={monitor}
          className={cn(
            testButton,
            'border-[#f3dace] bg-[#fff5ef] text-[#aa3e1d] hover:border-[#e6b7a2] hover:bg-[#ffeade] hover:text-[#aa3e1d] aria-expanded:bg-[#ffeade] dark:border-orange-800 dark:bg-orange-950/50 dark:text-orange-300 dark:hover:bg-orange-900/60'
          )}
          size='sm'
        />
      </div>
    </article>
  )
}

function LatestIQResult(props: {
  monitor: GroupStatusMonitor
  groupName: string
  list: boolean
}) {
  const { t, i18n } = useTranslation()
  const userId = useAuthStore((state) => state.auth.user?.id)
  const [preview, setPreview] = useState<GroupIQTestResult | null>(null)
  const queryClient = useQueryClient()
  const [hasBeenVisible, setHasBeenVisible] = useState(false)
  const observeThumbnail = useCallback((target: HTMLSpanElement | null) => {
    if (!target) return
    // Keep the same animation running when the layout moves the result.
    const observer = new IntersectionObserver(([entry]) => {
      if (!entry.isIntersecting) return
      observer.disconnect()
      setHasBeenVisible(true)
    })
    observer.observe(target)
    return () => observer.disconnect()
  }, [])
  const reducedMotion = useMediaQuery('(prefers-reduced-motion: reduce)')
  const latest = props.monitor.latest_iq_test
  const showThumbnail =
    latest?.engine === 'pelican' &&
    latest.status === 'success' &&
    !reducedMotion

  const playInline = showThumbnail && hasBeenVisible
  const detailQuery = useQuery({
    queryKey: ['group-iq-result', userId, props.monitor.id, latest?.id],
    queryFn: async () => {
      const run = await getLatestGroupIQTest(props.monitor.id)
      // Another test may have finished between the summary and detail requests.
      if (run?.id !== latest?.id) {
        void queryClient.invalidateQueries({
          queryKey: ['group-status', userId],
          exact: true,
        })
        return null
      }
      return run
    },
    enabled: playInline,
    staleTime: Infinity,
    retry: false,
  })
  const detail = detailQuery.data
  const { list } = props
  const baseClass = cn(
    'text-muted-foreground flex min-w-0 items-center gap-1.5 text-xs',
    list ? 'min-h-[46px]' : 'col-span-full min-h-[51px]'
  )
  if (!latest) {
    return (
      <span className={baseClass}>
        <CircleDashed aria-hidden='true' className='size-4' />
        {t('No IQ tests yet')}
      </span>
    )
  }
  const fingerprint = latest.engine === 'fingerprint'
  const EngineIcon = fingerprint ? Fingerprint : Bird
  const engine = fingerprint ? t('Fingerprint test') : t('Pelican test')
  const age = formatTimestampRelative(
    latest.completed_at,
    'seconds',
    toIntlLocale(i18n.resolvedLanguage || i18n.language)
  )
  const prediction =
    latest.analysis?.prediction_name || latest.analysis?.prediction
  let summary = prediction || t('View result')
  if (latest.status === 'error') summary = t('Failed')
  else if (latest.status === 'inconclusive') summary = t('Not scored')
  else if (!fingerprint) summary = t('View animation')
  const probability =
    fingerprint && latest.status === 'success'
      ? latest.analysis?.probability
      : undefined
  const confidence =
    probability != null
      ? `${t('Confidence')} ${(probability * 100).toFixed(1)}%`
      : null
  const label = [engine, latest.model, age, summary, confidence]
    .filter(Boolean)
    .join(' · ')
  const openResult = async () => {
    if (detail) {
      setPreview(detail)
      return
    }
    const result = await detailQuery.refetch()
    if (result.isError) {
      toast.error(result.error.message || t('Operation failed'))
      return
    }
    if (!result.data) {
      toast.error(t('No result available'))
      return
    }
    setPreview(result.data)
  }

  return (
    <>
      <div
        className={cn(
          baseClass,
          'group/result hover:bg-primary/5 relative rounded-md',
          list
            ? 'flex-col items-start justify-center gap-0.5'
            : 'justify-between',
          list &&
            showThumbnail &&
            'grid grid-cols-[auto_minmax(0,1fr)] content-center gap-x-2'
        )}
      >
        <span className='inline-flex min-w-0 items-center gap-1.5'>
          {!list && (
            <EngineIcon
              aria-hidden='true'
              className='size-4 shrink-0 @max-[338px]/card:hidden'
            />
          )}
          <span className='text-foreground/80 group-hover/result:text-primary shrink-0 font-medium'>
            {engine}
          </span>
          <span className='truncate'>
            · {latest.model === props.monitor.test_model ? age : latest.model}
          </span>
        </span>
        {showThumbnail && (
          <span
            ref={hasBeenVisible ? undefined : observeThumbnail}
            aria-hidden='true'
            className={cn(
              'relative grid h-8 shrink-0 place-items-center overflow-hidden rounded-[5px] border bg-white text-neutral-600',
              list
                ? 'col-start-1 row-span-2 row-start-1 w-[46px] self-center'
                : 'ms-auto w-[54px]'
            )}
          >
            {playInline && detail?.html ? (
              <PelicanFrame html={detail.html} size='compact' />
            ) : (
              <Play className='size-4' />
            )}
          </span>
        )}
        <span className='inline-flex max-w-full min-w-0 items-center gap-1.5'>
          {!showThumbnail && !fingerprint && latest.status === 'success' && (
            <Play className='size-4 shrink-0' aria-hidden='true' />
          )}
          <span
            className={cn(
              'text-foreground group-hover/result:text-primary truncate text-[13px] font-semibold',
              latest.status === 'error' && 'text-destructive'
            )}
          >
            {summary}
          </span>
          {confidence && (
            <span className='shrink-0 tabular-nums'>{confidence}</span>
          )}
          {detailQuery.isFetching ? (
            <Spinner />
          ) : (
            <ChevronRight
              aria-hidden='true'
              className='size-3.5 shrink-0 @max-[338px]/card:hidden'
            />
          )}
        </span>
        <button
          type='button'
          onClick={() => void openResult()}
          disabled={detailQuery.isFetching}
          aria-label={label}
          title={label}
          className='focus-visible:ring-ring absolute inset-0 rounded-md focus-visible:ring-2 focus-visible:outline-none'
        />
      </div>
      {preview && (
        <ChannelIQTestPreview
          channelName={props.groupName}
          run={preview}
          onClose={() => setPreview(null)}
        />
      )}
    </>
  )
}
