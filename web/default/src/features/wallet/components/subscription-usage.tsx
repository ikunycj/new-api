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

import {
  RemainingBar,
  SubscriptionLimitDetails,
} from '@/features/subscriptions/components/subscription-limit-details'
import { SubscriptionQuota } from '@/features/subscriptions/components/subscription-quota'
import { subscriptionAvailability } from '@/features/subscriptions/lib/availability'
import type {
  UserSubscriptionRecord,
  PlanRecord,
} from '@/features/subscriptions/types'
import { toIntlLocale } from '@/i18n/languages'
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
  const resetLabel = (timestamp: number) => {
    if (timestamp <= now) return t('Starts on first use')
    if (props.details) {
      return t('Resets {{time}}', {
        time: new Date(timestamp * 1000).toLocaleString(locale),
      })
    }
    return t('Resets in {{duration}}', {
      duration: remainingDuration(timestamp - now, locale),
    })
  }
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
        const status = subscriptionAvailability(sub, now)
        const windows = [
          {
            label: t('5-hour remaining'),
            value: status.overall.short,
            quota: sub.quota_5h,
            used: sub.used_5h,
            reset: sub.reset_5h_at,
            visible: status.limits.some((limit) => limit.short !== null),
          },
          {
            label: t('7-day remaining'),
            value: status.overall.week,
            quota: sub.quota_7d,
            used: sub.used_7d,
            reset: sub.reset_7d_at,
            visible: status.limits.some((limit) => limit.week !== null),
          },
        ].filter((window) => window.quota > 0 || window.visible)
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
            <div className='to-primary/5 flex min-w-0 items-center gap-3 rounded-xl bg-linear-to-r from-transparent py-1'>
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
                  'grid min-w-0 gap-x-8 gap-y-4',
                  windows.length > 1 && '@lg/usage:grid-cols-2'
                )}
              >
                {windows.map((window) => (
                  <div className='min-w-0 space-y-2' key={window.label}>
                    <RemainingBar label={window.label} value={window.value} />
                    <p className='text-muted-foreground text-xs'>
                      {resetLabel(window.reset)}
                    </p>
                    {props.details && window.quota > 0 && (
                      <div className='text-xs'>
                        <SubscriptionQuota
                          quota={window.quota}
                          used={
                            window.reset && window.reset <= now
                              ? 0
                              : window.used
                          }
                          inline
                        />
                      </div>
                    )}
                  </div>
                ))}
              </div>
            )}
            {active && sub.amount_total > 0 && (
              <RemainingBar
                label={`${t('Total Quota')} · ${t('Remaining')}`}
                value={status.total}
              />
            )}
            {(props.details || !windows.length) && (
              <div className='text-muted-foreground flex flex-wrap items-baseline gap-2 text-xs'>
                <span>{t('Total Quota')}</span>
                <SubscriptionQuota
                  quota={sub.amount_total}
                  used={active ? status.totalUsed : sub.amount_used}
                  inline
                />
              </div>
            )}
            {active && !!sub.next_reset_time && sub.next_reset_time > now && (
              <p className='text-muted-foreground text-xs'>
                {t('Next reset')}{' '}
                {new Date(sub.next_reset_time * 1000).toLocaleString(locale)}
              </p>
            )}
            {active && (
              <SubscriptionLimitDetails
                subscription={sub}
                status={status}
                resetLabel={resetLabel}
                showModelDetails={props.details}
              />
            )}
          </article>
        )
      })}
    </div>
  )
}
