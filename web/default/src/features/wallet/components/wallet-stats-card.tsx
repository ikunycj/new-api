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
import { Activity, ChartNoAxesColumn, Eye, EyeOff, Gift } from 'lucide-react'
import { useId, useState } from 'react'
import { useTranslation } from 'react-i18next'

import { Button } from '@/components/ui/button'
import { Skeleton } from '@/components/ui/skeleton'
import { toIntlLocale } from '@/i18n/languages'
import { formatQuotaWithCurrency } from '@/lib/currency'
import { formatQuota } from '@/lib/format'
import { cn } from '@/lib/utils'

import type { UserWalletData } from '../types'
import { TrialQuotaButton } from './trial-quota-button'

interface WalletStatsCardProps {
  onRefresh: () => Promise<void>
  user: UserWalletData | null
  lifetimeCampaignBonusQuota?: number
  showCampaignBonus?: boolean
  loading?: boolean
}

function WalletIcon() {
  const id = useId()
  return (
    <svg
      viewBox='0 0 48 48'
      aria-hidden='true'
      className='hidden size-12 shrink-0 @2xl:block'
    >
      <defs>
        <linearGradient id={id} x2='.7' y2='1'>
          <stop stopColor='color-mix(in oklch, var(--ring) 48%, var(--warning))' />
          <stop offset='1' stopColor='var(--primary)' />
        </linearGradient>
        <linearGradient id={`${id}-clasp`} x2='1' y2='.5'>
          <stop stopColor='color-mix(in oklch, var(--warning) 25%, white)' />
          <stop offset='1' stopColor='var(--warning)' />
        </linearGradient>
      </defs>
      <path
        d='M4 16Q4 12 9 11L31 4q4-1 5 3l3 12L4 30Z'
        fill='color-mix(in oklch,var(--primary) 75%,black)'
      />
      <rect
        x='8'
        y='13'
        width='30'
        height='19'
        rx='3.2'
        transform='rotate(-11 8 13)'
        fill='var(--warning)'
      />
      <rect x='4' y='14' width='39' height='29' rx='6' fill={`url(#${id})`} />
      <path
        d='M12 20h12'
        stroke='white'
        strokeWidth='2.5'
        strokeLinecap='round'
        opacity='.82'
      />
      <path d='M44 25v11H33a5.5 5.5 0 0 1 0-11Z' fill='black' opacity='.19' />
      <rect
        x='28'
        y='23'
        width='18'
        height='11'
        rx='4'
        fill={`url(#${id}-clasp)`}
      />
      <circle cx='34' cy='28.5' r='1.8' fill='var(--primary)' />
    </svg>
  )
}

export function WalletStatsCard(props: WalletStatsCardProps) {
  const { t, i18n } = useTranslation()
  const [hidden, setHidden] = useState(false)
  const requestCount = props.user?.request_count ?? 0
  const bonus = props.lifetimeCampaignBonusQuota ?? 0
  const stats = [
    {
      key: 'balance',
      label: t('Current Balance'),
      value: hidden
        ? '••••••'
        : formatQuotaWithCurrency(props.user?.quota ?? 0, {
            digitsLarge: 2,
            digitsSmall: 4,
            minimumFractionDigits: 2,
            abbreviate: true,
          }),
      icon: <WalletIcon />,
    },
    {
      key: 'usage',
      label: t('Total spent'),
      value: formatQuotaWithCurrency(props.user?.used_quota ?? 0, {
        digitsLarge: 2,
        digitsSmall: 4,
        minimumFractionDigits: 2,
        abbreviate: true,
      }),
      icon: (
        <span className='bg-info/10 dark:text-info hidden size-10.5 shrink-0 place-items-center rounded-md text-[color-mix(in_oklch,var(--info)_62%,var(--foreground))] @3xl:grid'>
          <ChartNoAxesColumn className='size-6' aria-hidden />
        </span>
      ),
    },
    {
      key: 'requests',
      label: t('API Requests'),
      value: requestCount.toLocaleString(
        toIntlLocale(i18n.resolvedLanguage || i18n.language)
      ),
      icon: (
        <span className='bg-warning/25 dark:bg-warning/10 dark:text-warning hidden size-10.5 shrink-0 place-items-center rounded-md text-[color-mix(in_oklch,var(--warning)_55%,var(--foreground))] @3xl:grid'>
          <Activity className='size-5.5' aria-hidden />
        </span>
      ),
    },
  ]

  return (
    <div className='bg-card @container rounded-lg border'>
      <div className='grid min-h-19 grid-cols-[1.25fr_1fr_.9fr] items-center px-1 py-2 has-[[data-trial]]:@max-2xl:grid-cols-2 has-[[data-trial]]:@max-2xl:gap-y-3 has-[[data-trial]]:@max-2xl:p-4 @2xl:min-h-22.5 @2xl:grid-cols-[1.14fr_1fr_.86fr] @2xl:px-7 has-[[data-trial]]:@2xl:grid-cols-[1.45fr_1fr_.9fr] has-[[data-trial]]:@max-2xl:[&>div]:justify-start has-[[data-trial]]:@max-2xl:[&>div:last-child]:ps-5 has-[[data-trial]]:@max-2xl:[&>div:nth-child(2)]:before:hidden'>
        {stats.map((stat) => (
          <div
            key={stat.key}
            className='not-first:before:border-border relative flex min-w-0 items-center justify-center gap-4 px-1 not-first:before:absolute not-first:before:start-0 not-first:before:h-7.5 not-first:before:border-s has-[[data-trial]]:@max-2xl:col-span-2 has-[[data-trial]]:@max-2xl:border-b has-[[data-trial]]:@max-2xl:pb-3 @2xl:justify-start @2xl:px-0 @2xl:not-first:ps-[9%] @2xl:not-first:before:h-10 @4xl:not-first:ps-[15%]'
          >
            {stat.icon}
            <div className='min-w-0'>
              <div className='text-muted-foreground flex items-center gap-1 text-[11px] leading-5 font-medium @xs:text-xs @2xl:text-[13px]'>
                <span className='truncate' title={stat.label}>
                  {stat.label}
                </span>
                {stat.key === 'balance' && (
                  <Button
                    variant='ghost'
                    size='icon-xs'
                    className='-my-0.5 shrink-0'
                    aria-label={hidden ? t('Show balance') : t('Hide balance')}
                    onClick={() => setHidden(!hidden)}
                  >
                    {hidden ? <EyeOff aria-hidden /> : <Eye aria-hidden />}
                  </Button>
                )}
              </div>
              {props.loading ? (
                <Skeleton className='mt-1 h-6 w-16 @2xl:w-24' />
              ) : (
                <div
                  className={cn(
                    'mt-0.5 leading-6.5 tracking-tight tabular-nums [overflow-wrap:anywhere]',
                    stat.key === 'balance'
                      ? 'text-lg font-bold @xs:text-xl @2xl:text-[28px] @2xl:leading-8'
                      : 'text-sm font-semibold @xs:text-base @2xl:text-[22px] @2xl:leading-7.5',
                    stat.value.length > 9 && '@max-2xl:text-xs'
                  )}
                >
                  {stat.value}
                </div>
              )}
            </div>
            {stat.key === 'balance' && props.user && (
              <TrialQuotaButton
                key={props.user.id}
                userId={props.user.id}
                onRefresh={props.onRefresh}
              />
            )}
          </div>
        ))}
      </div>
      {!props.loading && (props.showCampaignBonus || bonus > 0) && (
        <div className='text-muted-foreground -mt-1.5 flex items-center gap-1.5 px-4 pb-3 text-xs @2xl:px-7'>
          <Gift className='text-primary size-3.5 shrink-0' aria-hidden />
          {t('Campaign bonus earned: {{amount}}', {
            amount: hidden ? '••••••' : formatQuota(bonus),
          })}
        </div>
      )}
    </div>
  )
}
