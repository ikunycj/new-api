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
  Box,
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
import { usePersonalGroupIQResult } from '@/features/channel-monitors/hooks/use-personal-group-iq-result'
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
import { formatTimestampRelative, formatTimestampToDate } from '@/lib/format'
import type { PricingGroupTag } from '@/lib/group-tags'
import { getLobeIcon } from '@/lib/lobe-icon'
import { cn } from '@/lib/utils'
import { useAuthStore } from '@/stores/auth-store'

type PerformanceHealthGroupsProps = {
  monitors: GroupStatusMonitor[]
  groupLabels: Record<
    string,
    { desc: string; remark?: string; tags?: PricingGroupTag[] }
  >
  layout: 'cards' | 'list'
  periodHours: number
}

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
      <div
        className={cn(
          list
            ? 'bg-card divide-y rounded-xl border'
            : 'grid gap-3.5 @[696px]/health:grid-cols-2 @[1021px]/health:grid-cols-3'
        )}
      >
        {visible.map((monitor) => {
          const group = props.groupLabels[monitor.pricing_group]
          return (
            <PerformanceHealthRow
              key={monitor.id}
              monitor={monitor}
              tags={group?.tags}
              remark={group?.remark}
              groupName={group?.desc || monitor.pricing_group}
              now={now}
              periodHours={props.periodHours}
              list={list}
            />
          )
        })}
      </div>
      <div className='text-muted-foreground flex flex-wrap items-center justify-between gap-2 px-0.5 text-xs @[696px]/health:grid @[696px]/health:grid-cols-[1fr_auto_1fr]'>
        <div className='flex flex-wrap items-center gap-x-3 gap-y-1'>
          <span className='hidden @[400px]/health:inline'>
            {t('Last 30 checks')}
          </span>
          <span className='inline-flex items-center gap-1.5'>
            <i className='h-[7px] w-2.5 rounded-[2px] bg-[#54ad93]' />
            {t('Success')}
          </span>
          <span className='inline-flex items-center gap-1.5'>
            <i className='h-3.5 w-2 rounded-[2px] bg-[#dc594e]' />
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

function GroupDescription({ remark }: { remark: string }) {
  const { t } = useTranslation()
  const [expanded, setExpanded] = useState(false)
  const [truncated, setTruncated] = useState(false)
  const measure = useCallback((text: HTMLSpanElement | null) => {
    if (!text || !text.parentElement) return
    const row = text.parentElement
    const observer = new ResizeObserver(() => {
      setTruncated(text.scrollWidth > row.clientWidth)
    })
    observer.observe(row)
    observer.observe(text)
    return () => observer.disconnect()
  }, [])

  return (
    <div className='text-foreground/80 mt-2.5 flex min-w-0 items-end gap-1.5 text-[13px] leading-5'>
      <span
        ref={expanded ? undefined : measure}
        className={
          expanded ? 'min-w-0 wrap-anywhere whitespace-pre-wrap' : 'truncate'
        }
      >
        {remark}
      </span>
      {(truncated || expanded) && (
        <button
          type='button'
          aria-expanded={expanded}
          onClick={() => setExpanded(!expanded)}
          className='text-primary ms-auto shrink-0 rounded text-xs leading-5 hover:underline'
        >
          {expanded ? t('Collapse') : t('Expand')}
        </button>
      )}
    </div>
  )
}

function PerformanceHealthRow(props: {
  monitor: GroupStatusMonitor
  tags?: PricingGroupTag[]
  remark?: string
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
  const latency = monitor.latest_latency_ms
  const testButton = list
    ? 'h-[34px] min-w-0 gap-1 rounded-[7px] bg-card px-2 text-xs shadow-xs pointer-coarse:h-11'
    : 'h-auto min-h-11 min-w-0 gap-1.5 rounded-none border-0 bg-transparent px-1 text-[13px] leading-4 whitespace-normal text-foreground/80 focus-visible:ring-inset dark:bg-transparent'

  return (
    <article
      aria-label={props.groupName}
      className={cn(
        '@container/card min-w-0',
        list
          ? 'grid grid-cols-1 items-center gap-x-6 gap-y-2.5 p-3.5 @[616px]/health:grid-cols-[minmax(0,1.1fr)_minmax(0,1fr)] @[1021px]/health:grid-cols-[minmax(0,1.24fr)_minmax(0,1fr)_minmax(0,0.88fr)]'
          : 'bg-card flex flex-col overflow-hidden rounded-xl border pt-3.5',
        !list && failed && 'border-red-300 dark:border-red-800'
      )}
    >
      <div
        className={cn(
          'min-w-0',
          !list && 'mb-auto px-4 pb-3 @max-[320px]/card:px-3'
        )}
      >
        <div className='flex min-w-0 items-start gap-2.5'>
          <span
            aria-hidden='true'
            className={cn(
              'grid w-8 shrink-0 place-items-center @max-[320px]/card:w-7 @max-[320px]/card:[&_svg]:size-7',
              props.tags?.length && 'mt-1.5'
            )}
          >
            {getLobeIcon(`${getChannelTypeIcon(monitor.logo_type)}.Color`, 31)}
          </span>
          <div className='min-w-0 flex-1 self-center'>
            <div className='flex items-center justify-between gap-2'>
              <h4
                className='truncate text-base leading-[21px] font-semibold @max-[320px]/card:text-[15px]'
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
                {failed ? (
                  <TriangleAlert aria-hidden='true' className='size-3.5' />
                ) : (
                  <i className='size-[7px] rounded-full bg-current' />
                )}
                {status}
              </span>
            </div>
            <GroupTags tags={props.tags} inlineLimit={3} className='mt-1' />
          </div>
        </div>
        {props.remark && (
          <GroupDescription key={props.remark} remark={props.remark} />
        )}
      </div>
      <div
        className={cn(
          'text-muted-foreground min-w-0 space-y-1.5 text-xs',
          !list && 'mx-4 border-t pt-2.5 @max-[320px]/card:mx-3'
        )}
      >
        <div className='flex flex-wrap items-baseline justify-between gap-x-2 gap-y-1'>
          <span className='inline-flex items-baseline gap-1.5'>
            <strong
              className={cn(
                'text-foreground text-[22px] leading-7 font-semibold tabular-nums @max-[320px]/card:text-xl',
                failed && 'text-red-700 dark:text-red-400'
              )}
            >
              {availability == null ? '--' : `${availability.toFixed(2)}%`}
            </strong>
            {t('Availability rate')}
          </span>
          <span className='inline-flex items-baseline gap-1.5'>
            <strong className='text-foreground text-[17px] leading-6 font-semibold tabular-nums'>
              {latency == null || (failed && latency === 0)
                ? '—'
                : `${latency} ms`}
            </strong>
            {t('Latency')}
          </span>
        </div>
        <MonitorHistoryBars results={monitor.recent_results} size='health' />
        <div className='flex min-w-0 items-center justify-between gap-2 leading-[18px]'>
          <span
            className='inline-flex min-w-0 items-center gap-1.5'
            title={`${t('Test model')} · ${monitor.test_model}`}
          >
            <Box aria-hidden='true' className='size-[13px] shrink-0' />
            <span className='truncate'>{monitor.test_model}</span>
          </span>
          <span
            className='inline-flex shrink-0 items-center gap-1 tabular-nums'
            title={`${t('Test interval')} ${monitor.interval_seconds} ${t('seconds')}`}
          >
            <Clock3 aria-hidden='true' className='size-[13px] shrink-0' />
            {seconds == null && '--'}
            {seconds != null &&
              seconds > 0 &&
              t('Next check in {{seconds}}s', { seconds })}
            {seconds != null && seconds <= 0 && t('Waiting')}
          </span>
        </div>
      </div>
      <div
        className={cn(
          'min-w-0',
          list
            ? 'grid gap-1.5 @[616px]/health:col-span-full @[616px]/health:grid-cols-[minmax(0,1fr)_auto] @[616px]/health:items-center @[1021px]/health:col-span-1 @[1021px]/health:grid-cols-1'
            : 'pt-1'
        )}
      >
        <LatestIQResult
          monitor={monitor}
          groupName={props.groupName}
          list={list}
          now={props.now}
        />
        <div
          className={cn(
            'grid min-w-0 grid-cols-2',
            list
              ? 'gap-2'
              : 'relative border-t before:pointer-events-none before:absolute before:inset-y-[11px] before:start-1/2 before:z-10 before:w-px before:bg-border'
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
      </div>
    </article>
  )
}

function LatestIQResult(props: {
  monitor: GroupStatusMonitor
  groupName: string
  list: boolean
  now: number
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
  const personal = usePersonalGroupIQResult(userId, props.monitor.id, props.now)
  const latest = personal ?? props.monitor.latest_iq_test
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
    enabled: !personal && playInline,
    staleTime: Infinity,
    retry: false,
  })
  const detail = personal ?? detailQuery.data
  const baseClass = cn(
    'text-muted-foreground @container/iq flex min-w-0 items-center gap-1.5 text-xs',
    props.list ? 'min-h-8' : 'mx-4 min-h-[42px] @max-[320px]/card:mx-3'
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
  let age: string | undefined
  if (personal) {
    const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
    const elapsedMinutes = Math.floor((props.now - personal.completed_at) / 60)
    const hours = Math.floor(elapsedMinutes / 60)
    const minutes = elapsedMinutes % 60
    if (hours === 0 && minutes > 0) {
      age = new Intl.RelativeTimeFormat(locale).format(-minutes, 'minute')
    } else if (hours > 0 && hours < 24 && minutes > 0) {
      age = t('{{hours}}h {{minutes}}m ago', { hours, minutes })
    } else {
      age = formatTimestampRelative(personal.completed_at, 'seconds', locale)
    }
  }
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
  const label = [
    engine,
    latest.model,
    age ?? t('Group reference result'),
    summary,
    confidence,
  ]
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
          'group/result hover:bg-primary/5 relative justify-between rounded-md'
        )}
      >
        <span
          className={cn(
            'inline-flex min-w-0 items-center gap-1.5',
            showThumbnail && 'me-auto'
          )}
        >
          {!showThumbnail && (
            <EngineIcon
              aria-hidden='true'
              className={cn(
                'size-4 shrink-0',
                fingerprint &&
                  latest.status === 'success' &&
                  'text-blue-700 dark:text-blue-400'
              )}
            />
          )}
          <span className='flex min-w-0 flex-col'>
            <span className='flex min-w-0 items-center gap-1.5'>
              <span className='text-foreground/80 group-hover/result:text-primary truncate font-medium'>
                {engine}
              </span>
              {age && (
                <span className='truncate tabular-nums @max-[280px]/iq:hidden'>
                  {age}
                </span>
              )}
            </span>
            {latest.model !== props.monitor.test_model && (
              <span className='truncate'>{latest.model}</span>
            )}
          </span>
        </span>
        {showThumbnail && (
          <span
            ref={hasBeenVisible ? undefined : observeThumbnail}
            aria-hidden='true'
            className='relative order-first grid h-8 w-14 shrink-0 place-items-center overflow-hidden rounded-[5px] border bg-white text-neutral-600'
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
              latest.status === 'inconclusive' &&
                'text-amber-700 dark:text-amber-400'
            )}
          >
            {summary}
          </span>
          {percentage && (
            <span className='shrink-0 font-medium text-blue-700 tabular-nums dark:text-blue-400'>
              {percentage}
            </span>
          )}
          {detailQuery.isFetching ? (
            <Spinner />
          ) : (
            <ChevronRight
              aria-hidden='true'
              className='size-3.5 shrink-0 @max-[245px]/iq:hidden'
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
      {preview && preview === detail && (
        <ChannelIQTestPreview
          channelName={props.groupName}
          resultInfo={
            personal
              ? `${t('Personal')} · ${formatTimestampToDate(personal.completed_at)}`
              : t('Group reference result')
          }
          run={preview}
          onClose={() => setPreview(null)}
        />
      )}
    </>
  )
}
