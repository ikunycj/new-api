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
import { useTranslation } from 'react-i18next'

import { Badge } from '@/components/ui/badge'
import { Skeleton } from '@/components/ui/skeleton'

import type { ChannelMonitor } from '../types'
import { MonitorStatusBadge } from './monitor-status'

export function PricingGroupMonitorStatus(props: {
  monitor: ChannelMonitor | null
  isLoading: boolean
  hasError: boolean
}) {
  const { t } = useTranslation()

  if (props.isLoading) return <Skeleton className='h-5 w-24' />
  if (props.hasError) {
    return <Badge variant='destructive'>{t('Loading failed')}</Badge>
  }
  if (!props.monitor) {
    return <Badge variant='secondary'>{t('Not configured')}</Badge>
  }

  return (
    <div className='flex min-w-0 flex-col gap-0.5'>
      <div className='flex min-w-0 items-center gap-1.5'>
        {props.monitor.enabled ? (
          <MonitorStatusBadge status={props.monitor.status} />
        ) : (
          <Badge variant='secondary'>{t('Disabled')}</Badge>
        )}
        <code
          className='text-muted-foreground min-w-0 flex-1 truncate text-xs'
          title={props.monitor.test_model}
        >
          {props.monitor.test_model}
        </code>
      </div>
      <div className='text-muted-foreground text-xs'>
        {t('Latest latency')}{' '}
        <strong className='text-foreground font-medium tabular-nums'>
          {props.monitor.latest_latency_ms == null
            ? '--'
            : `${props.monitor.latest_latency_ms} ms`}
        </strong>
      </div>
    </div>
  )
}
