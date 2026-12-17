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
import { useState, useEffect } from 'react'
import { useTranslation } from 'react-i18next'

import { Progress } from '@/components/ui/progress'
import {
  Tooltip,
  TooltipContent,
  TooltipTrigger,
} from '@/components/ui/tooltip'
import type {
  UserSubscriptionRecord,
  PlanRecord,
} from '@/features/subscriptions/types'
import { toIntlLocale } from '@/i18n/languages'
import { formatQuota } from '@/lib/format'
import { cn } from '@/lib/utils'

import { SubscriptionPlanMark } from './subscription-plan-mark'

function remainingDuration(seconds: number, locale: string | undefined) {
  const minutes = Math.ceil(seconds / 60)
  const hours = Math.floor(minutes / 60)
  const unit = (value: number, unit: string) =>
    new Intl.NumberFormat(locale, {
      style: 'unit',
      unit,
      unitDisplay: 'short',
    }).format(value)
  if (hours >= 24) {
    return [
      unit(Math.floor(hours / 24), 'day'),
      hours % 24 && unit(hours % 24, 'hour'),
    ]
      .filter(Boolean)
      .join(' ')
  }
  return [
    hours && unit(hours, 'hour'),
    minutes % 60 && unit(minutes % 60, 'minute'),
  ]
    .filter(Boolean)
    .join(' ')
}

export function SubscriptionUsage(props: {
  records: UserSubscriptionRecord[]
  plans: PlanRecord[]
  details?: boolean
}) {
  const { t, i18n } = useTranslation()
  const [now, setNow] = useState(() => Date.now() / 1000)
  useEffect(() => {
    const timer = window.setInterval(() => setNow(Date.now() / 1000), 60000)
    return () => window.clearInterval(timer)
  }, [])
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  return (
    <div className='@container/usage divide-y'>
      {props.records.map(({ subscription: sub }) => {
        const index = props.plans.findIndex(
          ({ plan }) => plan.id === sub.plan_id
        )
        const title = props.plans[index]?.plan.title
        const active = sub.status === 'active' && sub.end_time > now
        const cancelled = sub.status === 'cancelled'
        const end = new Date(sub.end_time * 1000)
        const remaining = Math.max(0, sub.amount_total - sub.amount_used)
        const windows = [
          {
            label: t('5-hour usage'),
            quota: sub.quota_5h,
            used: sub.used_5h,
            reset: sub.reset_5h_at,
          },
          {
            label: t('7-day usage'),
            quota: sub.quota_7d,
            used: sub.used_7d,
            reset: sub.reset_7d_at,
          },
        ].filter((window) => window.quota > 0)
        const showTotal =
          sub.amount_total > 0 || !windows.length || props.details
        const description = props.details
          ? end.toLocaleString(locale)
          : end.toLocaleDateString(locale, { dateStyle: 'long' })
        let endLabel = t('Expires {{date}}', { date: description })
        if (!active) {
          endLabel = `${cancelled ? t('Cancelled at') : t('Expired at')} ${description}`
        }
        return (
          <article
            key={sub.id}
            className='min-w-0 space-y-3 py-4 first:pt-0 last:pb-0'
          >
            <div
              className={cn(
                'grid items-center gap-4 @lg/usage:gap-5',
                active &&
                  windows.length > 0 &&
                  '@[760px]/usage:grid-cols-[minmax(0,.94fr)_minmax(0,2.06fr)]'
              )}
            >
              <div className='flex min-w-0 items-center gap-3'>
                <SubscriptionPlanMark
                  index={index < 0 ? 1 : index}
                  className='size-11'
                />
                <div className='min-w-0 space-y-1'>
                  <div className='flex flex-wrap items-center gap-x-2 gap-y-1'>
                    <h3 className='text-[15px] leading-5 font-semibold wrap-anywhere @lg/usage:text-base'>
                      {title}
                      {title && props.details && ' · '}
                      {(!title || props.details) &&
                        `${t('Subscription')} #${sub.id}`}
                    </h3>
                    {active ? (
                      <span className='bg-success/15 dark:text-success inline-flex items-center gap-1.5 rounded-full px-2 py-0.5 text-[11px] font-medium text-[color-mix(in_oklch,var(--success)_43%,var(--foreground))]'>
                        <span
                          aria-hidden='true'
                          className='bg-success size-1.5 rounded-full brightness-85 dark:brightness-100'
                        />
                        {t('Active')}
                      </span>
                    ) : (
                      <span className='text-muted-foreground text-xs'>
                        {cancelled ? t('Cancelled') : t('Expired')}
                      </span>
                    )}
                  </div>
                  <p className='text-muted-foreground text-xs'>
                    <time dateTime={end.toISOString()}>{endLabel}</time>
                    {props.details && active && (
                      <>
                        {' '}
                        ·{' '}
                        {t('{{count}} days remaining', {
                          count: Math.ceil((sub.end_time - now) / 86400),
                        })}
                      </>
                    )}
                  </p>
                </div>
              </div>
              {active && windows.length > 0 && (
                <div
                  className={cn(
                    'grid min-w-0 gap-y-4 @lg/usage:divide-x @[760px]/usage:border-s @[760px]/usage:ps-8',
                    windows.length > 1 && '@lg/usage:grid-cols-2'
                  )}
                >
                  {windows.map(({ label, quota, used, reset }) => {
                    let resetLabel = t('Starts on first use')
                    if (reset > now) {
                      resetLabel = t('Resets in {{duration}}', {
                        duration: remainingDuration(reset - now, locale),
                      })
                    }
                    const usage = reset && reset <= now ? 0 : used
                    return (
                      <div
                        key={label}
                        className='min-w-0 space-y-2 @[760px]/usage:not-last:pe-8 @[760px]/usage:even:ps-8 @lg/usage:not-last:pe-5 @lg/usage:even:ps-5'
                      >
                        <div className='flex flex-wrap items-baseline justify-between gap-x-2 text-[13px] leading-4 tabular-nums'>
                          <span className='font-medium'>{label}</span>
                          <span className='text-muted-foreground wrap-anywhere'>
                            <strong className='text-foreground font-semibold'>
                              {formatQuota(usage)}
                            </strong>{' '}
                            / {formatQuota(quota)}
                          </span>
                        </div>
                        <Progress
                          aria-label={label}
                          value={Math.min(100, (usage / quota) * 100)}
                          className='[&_[data-slot=progress-track]]:bg-secondary dark:[&_[data-slot=progress-track]]:bg-border [&_[data-slot=progress-indicator]]:bg-ring [&_[data-slot=progress-indicator]]:rounded-full [&_[data-slot=progress-track]]:h-1.5'
                        />
                        <p className='text-muted-foreground text-xs'>
                          {props.details && reset > now
                            ? t('Resets {{time}}', {
                                time: new Date(reset * 1000).toLocaleString(
                                  locale
                                ),
                              })
                            : resetLabel}
                        </p>
                      </div>
                    )
                  })}
                </div>
              )}
            </div>
            {showTotal && (
              <div className='text-muted-foreground flex flex-wrap items-center gap-x-3 gap-y-1 text-xs tabular-nums'>
                <span>{t('Total Quota')}</span>
                {sub.amount_total > 0 ? (
                  <Tooltip>
                    <TooltipTrigger
                      render={
                        <button
                          type='button'
                          className='text-start wrap-anywhere'
                        />
                      }
                    >
                      {formatQuota(sub.amount_used)} /{' '}
                      {formatQuota(sub.amount_total)} · {t('Remaining')}{' '}
                      {formatQuota(remaining)}
                    </TooltipTrigger>
                    <TooltipContent>
                      {t('Raw Quota')} {sub.amount_used}/{sub.amount_total} ·{' '}
                      {t('Remaining')} {remaining}
                    </TooltipContent>
                  </Tooltip>
                ) : (
                  t('Unlimited')
                )}
                {sub.amount_total > 0 && (
                  <>
                    <span>
                      {t('Used')}{' '}
                      {Math.round((sub.amount_used / sub.amount_total) * 100)}%
                    </span>
                    {active && (
                      <Progress
                        aria-label={t('Total Quota')}
                        value={Math.min(
                          100,
                          (sub.amount_used / sub.amount_total) * 100
                        )}
                        className='min-w-20 flex-1'
                      />
                    )}
                  </>
                )}
                {active && !!sub.next_reset_time && (
                  <span>
                    {t('Next reset')}{' '}
                    {new Date(sub.next_reset_time * 1000).toLocaleString(
                      locale
                    )}
                  </span>
                )}
              </div>
            )}
          </article>
        )
      })}
    </div>
  )
}
