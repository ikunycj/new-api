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
import {
  Tooltip,
  TooltipContent,
  TooltipTrigger,
} from '@/components/ui/tooltip'
import { cn } from '@/lib/utils'

import type { ChannelMonitorResult, ChannelMonitorStatus } from '../types'

type MonitorStatusBadgeProps = {
  status: ChannelMonitorStatus
}

export function MonitorStatusBadge(props: MonitorStatusBadgeProps) {
  const { t } = useTranslation()

  if (props.status === 'success') {
    return (
      <Badge
        variant='outline'
        className='border-success/30 bg-success/10 text-success'
      >
        {t('Operational')}
      </Badge>
    )
  }
  if (props.status === 'failed') {
    return <Badge variant='destructive'>{t('Failed')}</Badge>
  }
  return <Badge variant='secondary'>{t('Not tested')}</Badge>
}

type MonitorHistoryBarsProps = {
  results: ChannelMonitorResult[]
  size?: 'mini' | 'compact' | 'health'
}

export function MonitorHistoryBars(props: MonitorHistoryBarsProps) {
  const { t } = useTranslation()
  const card = props.size === 'health'
  const recent = props.results.slice(-30)
  const padded: Array<ChannelMonitorResult | null> = [
    ...Array<null>(Math.max(0, 30 - recent.length)).fill(null),
    ...recent,
  ]

  return (
    <div
      className={cn(
        'grid w-full items-end',
        props.size === 'mini'
          ? 'h-2.5 grid-cols-[repeat(30,minmax(0,1fr))] gap-px'
          : 'grid-cols-[repeat(30,minmax(3px,1fr))] gap-1',
        props.size === 'compact' && 'h-5',
        !props.size && 'h-7',
        card &&
          'h-3.5 grid-cols-[repeat(30,minmax(0,1fr))] items-center gap-0.5'
      )}
      aria-label={t('Latest 30 test results')}
    >
      {padded.map((result, index) => {
        let title = t('No test result')
        if (result) {
          title = result.success ? t('Success') : t('Failed')
          if (result.latency_ms > 0) title += ` · ${result.latency_ms} ms`
        }
        const bar = (
          <span
            key={result?.id ?? `empty-${index}`}
            title={card && result ? undefined : title}
            className={cn(
              'w-full rounded-[2px]',
              !result && 'bg-muted h-2',
              result?.success && 'bg-success h-full',
              result && !result.success && 'bg-destructive h-2.5',
              props.size === 'mini' && 'max-h-2 rounded-[1px]',
              props.size === 'mini' && !result && 'h-1',
              props.size === 'mini' && result && !result.success && 'h-[5px]',
              props.size === 'compact' && 'max-h-4',
              !props.size && 'max-h-6',
              card && !result && 'h-[7px]',
              card && result?.success && 'h-[7px] bg-[#54ad93]',
              card && result && !result.success && 'h-full bg-[#dc594e]'
            )}
          />
        )
        if (!card || !result) return bar

        const model = result.test_model ?? t('Unknown')
        return (
          <Tooltip key={result.id} disableHoverablePopup>
            <TooltipTrigger
              render={bar}
              aria-label={`${title} · ${t('Test model')} · ${model}`}
            />
            <TooltipContent className='flex-col items-start gap-0.5'>
              <span className='wrap-anywhere'>
                {t('Test model')} · {model}
              </span>
              <span>{title}</span>
            </TooltipContent>
          </Tooltip>
        )
      })}
    </div>
  )
}
