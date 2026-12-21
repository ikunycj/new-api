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

import { formatNumber } from '@/lib/format'
import { cn } from '@/lib/utils'
import { useSystemConfigStore } from '@/stores/system-config-store'

import { formatSubscriptionAmount } from '../lib/format'

export function SubscriptionQuota(props: {
  quota: number
  used?: number
  inline?: boolean
}) {
  const { t } = useTranslation()
  useSystemConfigStore((state) => state.config.currency)
  if (props.quota === 0) return <span>{t('Unlimited')}</span>

  const total = formatSubscriptionAmount(props.quota)
  const amount =
    props.used === undefined
      ? total
      : `${formatSubscriptionAmount(props.used)} / ${total}`

  return (
    <span
      className={cn(
        'inline-flex min-w-0 flex-wrap gap-x-1.5 gap-y-0.5 tabular-nums',
        props.inline ? 'items-baseline' : 'flex-col'
      )}
    >
      <span className='wrap-anywhere'>
        {props.used !== undefined && (
          <strong className='font-semibold'>
            {formatNumber(props.used)} /{' '}
          </strong>
        )}
        {formatNumber(props.quota)} {t('Quota')}
      </span>
      <span className='text-muted-foreground text-xs wrap-anywhere'>
        {t('≈ {{amount}} at official API rates', { amount })}
      </span>
    </span>
  )
}
