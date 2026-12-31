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
import { ChevronRight, Gift } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { CopyButton } from '@/components/copy-button'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Skeleton } from '@/components/ui/skeleton'

import { formatAffiliateAccountCashback } from '../lib/affiliate'
import type { AffiliateSummary } from '../types'
import { AgentApplication } from './agent-application'

interface AffiliateRewardsCardProps {
  summary?: AffiliateSummary
  affiliateLink: string
  onManage: () => void
  loading?: boolean
}

export function AffiliateRewardsCard(props: AffiliateRewardsCardProps) {
  const { t } = useTranslation()
  if (props.loading) {
    return <Skeleton className='h-12 rounded-lg sm:h-14' />
  }

  return (
    <div className='bg-card @container rounded-lg border'>
      <div className='flex min-h-11.5 flex-wrap items-center gap-x-2 gap-y-0.5 px-3 py-1 text-xs @xs:px-4 @2xl:min-h-13.5 @2xl:gap-x-4 @2xl:px-7 @2xl:text-[13px] @4xl:gap-x-7'>
        <div className='flex flex-wrap items-center gap-x-2 @2xl:gap-x-2.5'>
          <Gift className='text-primary size-4.5 shrink-0' aria-hidden />
          <h3 className='text-[13px] font-semibold @2xl:text-sm'>
            {t('Referral Cashback')}
          </h3>
          {!props.summary?.enabled && (
            <Badge variant='outline'>{t('Disabled')}</Badge>
          )}
          <AgentApplication />
        </div>
        <dl className='text-muted-foreground hidden flex-wrap gap-x-4 gap-y-1 border-s ps-4 tabular-nums @2xl:flex @4xl:gap-x-6 @4xl:ps-7'>
          <div className='flex gap-1.5'>
            <dt>{t('Invited')}</dt>
            <dd className='text-foreground font-semibold'>
              {props.summary?.referral_count ?? 0}
            </dd>
          </div>
          <div className='hidden gap-1.5 @3xl:flex'>
            <dt>{t('Frozen')}</dt>
            <dd className='text-foreground font-semibold'>
              {formatAffiliateAccountCashback(props.summary, 'pending')}
            </dd>
          </div>
          <div className='flex gap-1.5'>
            <dt>{t('Transferred')}</dt>
            <dd className='text-foreground font-semibold'>
              {formatAffiliateAccountCashback(props.summary, 'transferred')}
            </dd>
          </div>
        </dl>
        <div className='ms-auto flex max-w-full flex-wrap items-center justify-end gap-x-2 @xs:gap-x-3 @2xl:gap-x-5'>
          {props.affiliateLink && (
            <CopyButton
              value={props.affiliateLink}
              size='sm'
              className='text-primary hover:text-primary h-8 gap-1.5 px-0 text-xs hover:bg-transparent hover:underline @2xl:text-[13px]'
              iconClassName='hidden size-4 @sm:block'
              aria-label={t('Copy invitation link')}
            >
              {t('Copy invitation link')}
            </CopyButton>
          )}
          <Button
            variant='ghost'
            size='sm'
            className='text-foreground/80 hover:text-primary h-8 gap-0.5 px-0 text-xs hover:bg-transparent @2xl:text-[13px]'
            onClick={props.onManage}
            aria-haspopup='dialog'
          >
            {t('Manage')}
            <ChevronRight className='hidden size-4 @xs:block' aria-hidden />
          </Button>
        </div>
      </div>
    </div>
  )
}
