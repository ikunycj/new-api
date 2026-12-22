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
  TriangleAlert,
} from 'lucide-react'
import { useCallback, useEffect, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { GroupTags } from '@/components/group-tags'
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
import type { PricingGroupTag } from '@/lib/group-tags'
import { getLobeIcon } from '@/lib/lobe-icon'
import { cn } from '@/lib/utils'
import { useAuthStore } from '@/stores/auth-store'

type PerformanceHealthGroupsProps = {
  monitors: GroupStatusMonitor[]
  groupLabels: Record<string, { desc: string; tags?: PricingGroupTag[] }>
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
              : 'grid gap-3.5 @[696px]/health:grid-cols-2 @[1021px]/health:grid-cols-3'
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
              tags={props.groupLabels[monitor.pricing_group]?.tags}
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
            <i
              className={cn(
                'rounded-[2px]',
                list
                  ? 'h-[11px] w-[7px] bg-[#4bb689]'
                  : 'h-1.5 w-2.5 bg-[#54ad93]'
              )}
            />
            {t('Success')}
          </span>
          <span className='inline-flex items-center gap-1.5'>
            <i
              className={cn(
                'rounded-[2px]',
                list ? 'size-[7px] bg-[#e36a63]' : 'h-3.5 w-2 bg-[#dc594e]'
              )}
            />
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
  tags?: PricingGroupTag[]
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
        list ? 'text-right text-sm' : 'text-base @max-[348px]/card:text-sm',
        list && failed && 'text-red-700 dark:text-red-400'
      )}
    >
      {monitor.latest_latency_ms == null ||
      (failed && monitor.latest_latency_ms === 0)
        ? '—'
        : `${monitor.latest_latency_ms} ms`}
    </strong>
  )
  const countdown = (
    <span
      className='inline-flex items-center gap-1 tabular-nums'
      title={`${t('Test interval')} ${monitor.interval_seconds} ${t('seconds')}`}
    >
      <Clock3 aria-hidden='true' className='size-[13px] shrink-0' />
      {seconds == null && '--'}
      {seconds != null &&
        seconds > 0 &&
        t('Next check in {{seconds}}s', { seconds })}
      {seconds != null && seconds <= 0 && t('Waiting')}
    </span>
  )
  const testButton = list
    ? 'h-[35px] min-w-0 gap-1 rounded-[7px] bg-card px-1 text-xs shadow-xs pointer-coarse:h-11'
    : 'h-auto min-h-11 min-w-0 gap-1.5 rounded-none border-0 bg-transparent px-1 text-[13px] leading-4 whitespace-normal text-foreground/80 focus-visible:ring-inset dark:bg-transparent'
  return (
    <article
      aria-label={props.groupName}
      className={cn(
        'bg-card min-w-0',
        list
          ? cn(rowGrid, 'py-2.5')
          : '@container/card flex flex-col overflow-hidden rounded-[8px] border pt-3.5',
        !list && failed && 'border-red-300 dark:border-red-800'
      )}
    >
      <div
        className={cn(
          'flex min-w-0 items-center',
          list ? 'gap-2' : 'gap-2.5 px-4 @max-[348px]/card:px-3'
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
            list ? 25 : 31
          )}
        </span>
        <div className='min-w-0 flex-1'>
          <div
            className={cn(
              'flex items-center gap-2',
              !list && 'justify-between'
            )}
          >
            <h4
              className={cn(
                'truncate font-semibold',
                list ? 'text-sm' : 'text-base leading-5'
              )}
              title={props.groupName}
            >
              {props.groupName}
            </h4>
            {!list && <GroupTags tags={props.tags} className='flex-1' />}
            <span
              className={cn(
                'text-muted-foreground inline-flex shrink-0 items-center gap-1.5 text-xs font-medium',
                monitor.status === 'success' &&
                  'text-emerald-700 dark:text-emerald-400',
                failed && 'text-red-700 dark:text-red-400'
              )}
            >
              {failed && !list ? (
                <TriangleAlert aria-hidden='true' className='size-3.5' />
              ) : (
                <i
                  className={cn(
                    'size-1.5 rounded-full bg-current',
                    failed && 'bg-[#e15c5a]',
                    monitor.status === 'success' && 'bg-[#24a168]',
                    !list &&
                      monitor.status === 'success' &&
                      'size-[7px] bg-[#40ac8b]'
                  )}
                />
              )}
              {status}
            </span>
          </div>
          <span
            className='text-muted-foreground mt-0.5 block truncate text-[12.5px] leading-[18px]'
            title={monitor.test_model}
          >
            {monitor.test_model}
          </span>
          {list && <GroupTags tags={props.tags} className='mt-1 flex' />}
        </div>
      </div>
      {list ? (
        <>
          <div className='col-start-2 row-start-1 min-w-0'>
            <MonitorHistoryBars results={monitor.recent_results} size='row' />
            <div className='text-muted-foreground mt-1 flex text-xs leading-[18px]'>
              {countdown}
            </div>
          </div>
          <strong className='ms-1.5 text-right text-base font-semibold tabular-nums'>
            {availability == null ? (
              '--'
            ) : (
              <>
                {availability.toFixed(2)}
                <small className='ms-px text-[13px]'>%</small>
              </>
            )}
          </strong>
          {latency}
        </>
      ) : (
        <div className='mt-1.5 px-4 @max-[348px]/card:px-3'>
          <div className='text-muted-foreground mb-1 flex flex-wrap items-center justify-between gap-x-2 gap-y-1 text-xs'>
            <span className='inline-flex items-baseline gap-2 @max-[380px]/card:gap-1'>
              <strong
                className={cn(
                  'text-foreground text-[23px] leading-7 font-semibold tabular-nums @max-[356px]/card:text-xl',
                  failed && 'text-red-700 dark:text-red-400'
                )}
              >
                {availability == null ? '--' : `${availability.toFixed(2)}%`}
              </strong>
              {t('Availability rate')}
            </span>
            <span className='inline-flex items-baseline gap-2 @max-[380px]/card:gap-1'>
              {latency}
              {t('Latency')}
            </span>
            {countdown}
          </div>
          <MonitorHistoryBars results={monitor.recent_results} size='health' />
        </div>
      )}
      <LatestIQResult
        monitor={monitor}
        groupName={props.groupName}
        list={list}
      />
      <div
        className={cn(
          'grid min-w-0 grid-cols-2',
          list
            ? 'gap-2'
            : 'relative mt-auto border-t before:pointer-events-none before:absolute before:inset-y-[11px] before:start-1/2 before:z-10 before:w-px before:bg-border'
        )}
      >
        <GroupTestButton
          monitor={monitor}
          label={t('Availability test')}
          className={testButton}
          size='sm'
        />
        <GroupIQTestButton
          monitor={monitor}
          className={cn(
            testButton,
            list
              ? 'border-[#f3dace] bg-[#fff5ef] text-[#aa3e1d] hover:border-[#e6b7a2] hover:bg-[#ffeade] hover:text-[#aa3e1d] aria-expanded:bg-[#ffeade] dark:border-orange-800 dark:bg-orange-950/50 dark:text-orange-300 dark:hover:bg-orange-900/60'
              : 'text-orange-700 hover:bg-orange-50 hover:text-orange-800 aria-expanded:bg-orange-50 aria-expanded:text-orange-800 dark:text-orange-300 dark:hover:bg-orange-950/50 dark:hover:text-orange-200 dark:aria-expanded:bg-orange-950/50 dark:aria-expanded:text-orange-200'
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
    list ? 'min-h-[46px]' : 'mx-4 min-h-[47px] flex-1 @max-[348px]/card:mx-3'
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
  const percentage =
    probability != null ? `${(probability * 100).toFixed(1)}%` : null
  const confidence = percentage && `${t('Confidence')} ${percentage}`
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
            : 'justify-between gap-2',
          list &&
            showThumbnail &&
            'grid grid-cols-[auto_minmax(0,1fr)] content-center gap-x-2'
        )}
      >
        <span
          className={cn(
            'inline-flex min-w-0 items-center gap-1.5',
            !list && showThumbnail && 'me-auto'
          )}
        >
          {!list && !showThumbnail && (
            <EngineIcon
              aria-hidden='true'
              className={cn(
                'size-[18px] shrink-0',
                fingerprint &&
                  latest.status === 'success' &&
                  'text-blue-700 dark:text-blue-400'
              )}
            />
          )}
          <span className='text-foreground/80 group-hover/result:text-primary truncate font-medium'>
            {engine}
          </span>
          <span className='truncate'>
            {list && '· '}
            {latest.model === props.monitor.test_model ? age : latest.model}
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
                : 'order-first w-14'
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
              latest.status === 'error' && 'text-destructive',
              !list &&
                latest.status === 'inconclusive' &&
                'text-amber-700 dark:text-amber-400'
            )}
          >
            {summary}
          </span>
          {confidence && (
            <span
              className={cn(
                'shrink-0 tabular-nums',
                !list && 'font-medium text-blue-700 dark:text-blue-400'
              )}
            >
              {list ? confidence : percentage}
            </span>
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
