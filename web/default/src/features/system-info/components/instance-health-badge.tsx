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
import { ChevronDown } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { Badge } from '@/components/ui/badge'
import {
  Popover,
  PopoverContent,
  PopoverHeader,
  PopoverTitle,
  PopoverTrigger,
} from '@/components/ui/popover'
import { formatTimestampToDate } from '@/lib/format'
import { cn } from '@/lib/utils'

import type { InstanceHealth, SystemInstance } from '../types'

const colors: Record<InstanceHealth['status'], string> = {
  healthy:
    'bg-emerald-50 text-emerald-800 dark:bg-emerald-500/15 dark:text-emerald-300',
  warning:
    'bg-amber-50 text-amber-800 dark:bg-amber-500/15 dark:text-amber-300',
  degraded: 'bg-red-50 text-red-800 dark:bg-red-500/15 dark:text-red-300',
  recovering: 'bg-blue-50 text-blue-800 dark:bg-blue-500/15 dark:text-blue-300',
}

export function InstanceHealthBadge(props: { instance: SystemInstance }) {
  const { t } = useTranslation()
  const health = props.instance.info?.health
  if (props.instance.status === 'stale' || !health) {
    return <span className='text-muted-foreground text-xs'>{t('Unknown')}</span>
  }

  const status = {
    healthy: t('Healthy'),
    warning: t('Health warning'),
    degraded: t('Degraded state'),
    recovering: t('Recovering'),
  }
  const metrics = {
    cpu: t('CPU'),
    memory: t('Memory'),
    upload: t('Upload bandwidth'),
    download: t('Download bandwidth'),
    postgresql: 'PostgreSQL',
    redis: 'Redis',
    service: 'New API',
    sampling: t('Resource sampling'),
  }

  return (
    <Popover>
      <PopoverTrigger className='inline-flex cursor-pointer rounded-full focus-visible:ring-2 focus-visible:outline-none'>
        <Badge variant='secondary' className={colors[health.status]}>
          {status[health.status]}
          <ChevronDown aria-hidden='true' />
        </Badge>
      </PopoverTrigger>
      <PopoverContent
        align='start'
        className='max-h-[min(80vh,var(--available-height))] w-88 max-w-[calc(100vw-2rem)] overflow-y-auto p-3 text-xs'
      >
        <PopoverHeader>
          <PopoverTitle className='flex items-center justify-between gap-2'>
            <span className='truncate'>{props.instance.node_name}</span>
            <Badge variant='secondary' className={colors[health.status]}>
              {status[health.status]}
            </Badge>
          </PopoverTitle>
          <p className='text-muted-foreground mt-1 flex flex-wrap justify-between gap-x-2 text-xs'>
            <span>{t('Last sample')}</span>
            <span className='tabular-nums'>
              {formatTimestampToDate(health.sampled_at)}
            </span>
          </p>
        </PopoverHeader>
        {health.issues.map((issue) => (
          <div key={issue.metric} className='space-y-1 border-t pt-2'>
            <div className='flex items-center justify-between gap-2'>
              <span className='font-medium'>{metrics[issue.metric]}</span>
              <Badge variant='secondary' className={colors[issue.status]}>
                {status[issue.status]}
              </Badge>
            </div>
            <div className='text-muted-foreground flex flex-wrap justify-between gap-x-2 tabular-nums'>
              <span>{t('Since')}</span>
              <span>{formatTimestampToDate(issue.since)}</span>
            </div>
            {issue.status === 'recovering' && (
              <div className='flex flex-wrap justify-between gap-x-2 tabular-nums'>
                <span>{t('Recovery progress')}</span>
                <span>
                  {issue.healthy_seconds} / {issue.recovery_seconds} s
                </span>
              </div>
            )}
          </div>
        ))}
        <div className='space-y-2 border-t pt-2'>
          {(['postgresql', 'redis'] as const).map((name) => {
            const check = health[name]
            let result = t('Disabled')
            if (check) result = check.ok ? t('Healthy') : t('Failed')
            return (
              <div key={name} className='space-y-0.5'>
                <div className='flex items-center gap-2'>
                  <span className='font-medium'>{metrics[name]}</span>
                  <span
                    className={cn(
                      'ml-auto',
                      check && !check.ok && 'text-destructive'
                    )}
                  >
                    {result}
                  </span>
                  {check && (
                    <span className='text-muted-foreground tabular-nums'>
                      {check.latency_ms} ms
                    </span>
                  )}
                </div>
                {check && check.consecutive_failures > 0 && (
                  <div className='text-muted-foreground flex justify-between gap-x-2'>
                    <span>{t('Consecutive failures')}</span>
                    <span>{check.consecutive_failures}</span>
                  </div>
                )}
              </div>
            )
          })}
        </div>
      </PopoverContent>
    </Popover>
  )
}
