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
import { ChevronDown, Clock3 } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { Progress } from '@/components/ui/progress'
import { cn } from '@/lib/utils'

import type { subscriptionAvailability } from '../lib/availability'
import type { QuotaLimit, UserSubscription } from '../types'
import { SubscriptionQuota } from './subscription-quota'

function Target(props: { limit: QuotaLimit }) {
  const { t } = useTranslation()
  const names = {
    vendor: t('Model vendor'),
    model: t('Model'),
  }
  return (
    <div className='min-w-0 wrap-anywhere'>
      <div className='text-muted-foreground text-xs'>
        {names[props.limit.scope]}
      </div>
      <div className='font-semibold'>
        {props.limit.label || props.limit.target}
      </div>
    </div>
  )
}

const row =
  'grid grid-cols-[1.25fr_1fr_1fr] items-center gap-3 border-t py-2.5 text-xs wrap-anywhere'
export function PlanLimitDetails(props: { limits: QuotaLimit[] }) {
  const { t } = useTranslation()
  return (
    <details>
      <summary className='text-primary cursor-pointer text-xs font-medium'>
        {t('Additional limits')} ({props.limits.length})
      </summary>
      <div className={cn(row, 'text-muted-foreground mt-2')}>
        <span>{t('Additional limits')}</span>
        <span>{t('5-hour limit')}</span>
        <span>{t('7-day limit')}</span>
      </div>
      {props.limits.map((limit) => (
        <div key={`${limit.scope}:${limit.target}`} className={row}>
          <Target limit={limit} />
          <SubscriptionQuota quota={limit.quota_5h} />
          <SubscriptionQuota quota={limit.quota_7d} />
        </div>
      ))}
    </details>
  )
}

export function RemainingBar(props: {
  label: string
  value: number | null
  compact?: boolean
}) {
  const { t } = useTranslation()
  const value = props.value
  let display = t('Unlimited')
  if (value !== null) {
    display = `${Math.round(value)}%`
    if (value > 0 && value < 1) display = '<1%'
    if (value > 99 && value < 100) display = '>99%'
    if (props.compact && value === 0) display = t('Limit reached')
  }
  return (
    <div className='min-w-0 space-y-2 tabular-nums'>
      <div className='flex flex-wrap items-baseline justify-between gap-1'>
        {!props.compact && (
          <span className='text-sm font-medium'>{props.label}</span>
        )}
        <span
          className={cn(
            'font-semibold',
            !props.compact && 'text-xl',
            value === 0 && 'text-primary'
          )}
        >
          {display}
        </span>
      </div>
      {value !== null && (
        <Progress
          aria-label={props.label}
          value={value}
          className={cn(
            '[&_[data-slot=progress-track]]:bg-secondary dark:[&_[data-slot=progress-track]]:bg-border [&_[data-slot=progress-indicator]]:bg-ring [&_[data-slot=progress-indicator]]:rounded-full',
            !props.compact && '[&_[data-slot=progress-track]]:h-2'
          )}
        />
      )}
    </div>
  )
}

export function SubscriptionLimitDetails(props: {
  status: ReturnType<typeof subscriptionAvailability>
  subscription: UserSubscription
  resetLabel: (timestamp: number) => string
  showModelDetails?: boolean
}) {
  const { t } = useTranslation()
  const { status, subscription: sub } = props
  const { exhausted, limits, models, overall } = status
  const available = models.filter((m) => m.available)
  const short = t('5-hour remaining')
  const week = t('7-day remaining')
  const first = exhausted[0]
  const subject = status.planBlocked
    ? t('Plan Quota')
    : first?.label || first?.target
  const limited = status.planBlocked ? overall : first
  const totalBlocked = status.total === 0
  const resetAt = status.planBlocked
    ? status.planResetAt
    : Math.max(
        first?.short === 0 ? sub.reset_5h_at : 0,
        first?.week === 0 ? sub.reset_7d_at : 0
      )
  const multiple = !status.planBlocked && exhausted.length > 1
  const label = [
    limited?.short === 0 && t('5-hour limit'),
    limited?.week === 0 && t('7-day limit'),
  ]
    .filter(Boolean)
    .join(' / ')
  const alternatives = available.slice(0, 3)
  return (
    <>
      {subject && (
        <div
          className='bg-primary/5 flex gap-2.5 rounded-xl p-3.5 text-sm'
          role='status'
        >
          <Clock3 className='text-primary mt-0.5 size-4 shrink-0' aria-hidden />
          <div className='min-w-0 space-y-1 wrap-anywhere'>
            <div className='font-medium'>
              {multiple ? (
                t('Multiple limits reached')
              ) : (
                <>
                  {subject} · {!totalBlocked && `${label} · `}
                  {t('Limit reached')}
                </>
              )}
            </div>
            <div className='text-muted-foreground flex flex-wrap gap-x-2 text-xs'>
              {!multiple && !!resetAt && resetAt < sub.end_time && (
                <span>{props.resetLabel(resetAt)}</span>
              )}
              {alternatives.length > 0 && (
                <span>
                  {t('Available models: {{models}}', {
                    models: alternatives.map((m) => m.name).join(', '),
                  })}
                </span>
              )}
              {models.length > 0 && !available.length && (
                <span>{t('No models available')}</span>
              )}
            </div>
          </div>
        </div>
      )}
      {props.showModelDetails && (limits.length > 0 || models.length > 0) && (
        <details className='group border-t pt-3'>
          <summary className='flex cursor-pointer list-none flex-wrap items-center justify-between gap-2 text-sm font-medium marker:hidden'>
            {t('Available models and limits')}
            <span className='text-muted-foreground flex items-center gap-2 text-xs font-normal'>
              {models.length > 0 &&
                t('{{available}} / {{total}} available', {
                  available: available.length,
                  total: models.length,
                })}
              <ChevronDown
                aria-hidden
                className='size-4 group-open:rotate-180'
              />
            </span>
          </summary>
          {models.length > 0 && (
            <div className='my-3 flex max-h-44 flex-wrap gap-1.5 overflow-y-auto'>
              {models.map((model) => (
                <span
                  key={model.name}
                  className={cn(
                    'rounded-md bg-muted px-2 py-1 text-xs wrap-anywhere',
                    !model.available && 'text-primary bg-primary/10'
                  )}
                >
                  {model.name}
                  {!model.available && ` · ${t('Limit reached')}`}
                </span>
              ))}
            </div>
          )}
          {!!limits.length && (
            <div className={cn(row, 'text-muted-foreground')}>
              <span>{t('Additional limits')}</span>
              <span>{short}</span>
              <span>{week}</span>
            </div>
          )}
          {limits.map((limit) => (
            <div className={row} key={`${limit.scope}:${limit.target}`}>
              <Target limit={limit} />
              <RemainingBar
                compact
                label={`${limit.label || limit.target} ${short}`}
                value={limit.short}
              />
              <RemainingBar
                compact
                label={`${limit.label || limit.target} ${week}`}
                value={limit.week}
              />
            </div>
          ))}
        </details>
      )}
    </>
  )
}
