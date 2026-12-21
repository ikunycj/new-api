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
import { useQuery, useQueryClient } from '@tanstack/react-query'
import { Check, ChevronRight, RefreshCw } from 'lucide-react'
import { useMemo, useState } from 'react'
import { useTranslation } from 'react-i18next'

import { Dialog } from '@/components/dialog'
import { Button } from '@/components/ui/button'
import { Skeleton } from '@/components/ui/skeleton'
import {
  getPublicPlans,
  getSelfSubscriptionFull,
  invalidateSubscriptionAccess,
} from '@/features/subscriptions/api'
import { SubscriptionPurchaseDialog } from '@/features/subscriptions/components/dialogs/subscription-purchase-dialog'
import { PlanLimitDetails } from '@/features/subscriptions/components/subscription-limit-details'
import { SubscriptionQuota } from '@/features/subscriptions/components/subscription-quota'
import {
  formatDuration,
  formatResetPeriod,
  formatSubscriptionAmount,
} from '@/features/subscriptions/lib'
import type { PlanRecord } from '@/features/subscriptions/types'
import { cn } from '@/lib/utils'
import { useAuthStore } from '@/stores/auth-store'
import { useSystemConfigStore } from '@/stores/system-config-store'

import type { TopupInfo, WaffoPancakeCurrency } from '../types'
import { SubscriptionPlanMark } from './subscription-plan-mark'
import { SubscriptionUsage } from './subscription-usage'

interface SubscriptionPlansCardProps {
  topupInfo: TopupInfo | null
  userQuota?: number
  onPurchaseSuccess?: () => void | Promise<void>
  paymentCurrency: WaffoPancakeCurrency
}

const comparisonColumns =
  '@[680px]/plans:grid-cols-[1.65fr_1fr_1.18fr_1.18fr_1fr_5.625rem] @[680px]/plans:gap-x-3 @[680px]/plans:px-4'

export function SubscriptionPlansCard(props: SubscriptionPlansCardProps) {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  useSystemConfigStore((s) => s.config.currency)
  const userId = useAuthStore((state) => state.auth.user?.id)
  const [selectedPlan, setSelectedPlan] = useState<PlanRecord | null>(null)
  const catalog = useQuery({
    queryKey: ['wallet-plans', userId],
    queryFn: async () => {
      const res = await getPublicPlans()
      if (!res.success) throw new Error(res.message)
      return res.data ?? []
    },
    staleTime: 0,
    retry: false,
  })
  const subscriptions = useQuery({
    queryKey: ['wallet-subscriptions', userId],
    queryFn: async () => {
      const res = await getSelfSubscriptionFull()
      if (!res.success || !res.data) throw new Error(res.message)
      return res.data
    },
    staleTime: 0,
    retry: false,
  })

  const epayMethods = useMemo(
    () =>
      props.topupInfo?.pay_methods?.filter(
        (m) => m.type && m.type !== 'stripe' && m.type !== 'creem'
      ) ?? [],
    [props.topupInfo?.pay_methods]
  )
  const refresh = async () => {
    await Promise.all([
      catalog.refetch(),
      subscriptions.refetch(),
      invalidateSubscriptionAccess(queryClient),
    ])
  }

  if (catalog.isPending || subscriptions.isPending) {
    return (
      <div className='bg-card space-y-5 rounded-lg border p-4 sm:px-7 sm:py-5'>
        <Skeleton className='h-7 w-32' />
        <Skeleton className='h-16 w-full' />
        <Skeleton className='h-32 w-full' />
      </div>
    )
  }
  const plans = catalog.data ?? []
  const active = subscriptions.data?.subscriptions ?? []
  const records = subscriptions.data?.all_subscriptions ?? []
  const hasError = catalog.isError || subscriptions.isError
  const refreshing = catalog.isFetching || subscriptions.isFetching
  if (!hasError && !plans.length && !records.length) return null

  const counts = new Map<number, number>()
  for (const { subscription: sub } of records) {
    counts.set(sub.plan_id, (counts.get(sub.plan_id) ?? 0) + 1)
  }
  const activeIds = new Set(active.map(({ subscription: sub }) => sub.plan_id))
  const refreshButton = (
    <Button
      variant='ghost'
      size='icon'
      aria-label={t('Refresh')}
      title={t('Refresh')}
      onClick={refresh}
      disabled={refreshing}
    >
      <RefreshCw
        aria-hidden
        className={cn('size-4', refreshing && 'motion-safe:animate-spin')}
      />
    </Button>
  )
  return (
    <>
      <section className='bg-card @container/plans min-w-0 rounded-lg border px-4 pt-3.5 pb-1.5 sm:px-7 sm:pt-5'>
        <div className='mb-3 flex min-h-8 flex-wrap items-center justify-between gap-2 @[680px]/plans:mb-5'>
          <h2 className='text-[17px] leading-7 font-semibold sm:text-[19px]'>
            {t('Subscription Plans')}
          </h2>
          {records.length === 0 && !hasError && refreshButton}
          {records.length > 0 && (
            <Dialog
              title={t('My Subscriptions')}
              trigger={
                <Button
                  variant='ghost'
                  size='sm'
                  className='text-muted-foreground hover:text-primary h-8 gap-1 px-0 text-xs hover:bg-transparent sm:text-[13px]'
                >
                  {t('My Subscriptions')}{' '}
                  <ChevronRight aria-hidden className='size-4 rtl:rotate-180' />
                </Button>
              }
              description={
                <span className='inline-flex items-center gap-2'>
                  {t('Active')} {active.length} · {t('Total')} {records.length}
                  {refreshButton}
                </span>
              }
              contentClassName='sm:max-w-2xl'
            >
              <SubscriptionUsage records={records} plans={plans} details />
            </Dialog>
          )}
        </div>
        {hasError && (
          <div
            role='alert'
            className='text-muted-foreground mb-4 flex items-center gap-2 text-sm'
          >
            {t('Failed to load')}
            <Button
              variant='outline'
              size='sm'
              onClick={refresh}
              disabled={refreshing}
            >
              {t('Retry')}
            </Button>
          </div>
        )}
        {active.length > 0 && (
          <div className='mb-4 @[680px]/plans:mb-6'>
            <SubscriptionUsage records={active} plans={plans} />
          </div>
        )}
        {plans.length > 0 ? (
          <div
            role='table'
            aria-label={t('Subscription Plans')}
            className='text-sm tabular-nums'
          >
            <div
              role='row'
              className={cn(
                comparisonColumns,
                'text-muted-foreground hidden min-h-9 items-center rounded-sm bg-[var(--table-header)] py-2 text-xs font-medium wrap-anywhere @[680px]/plans:grid'
              )}
            >
              <span role='columnheader'>{t('Plan Name')}</span>
              <span role='columnheader'>{t('Validity Period')}</span>
              <span role='columnheader'>{t('5-hour limit')}</span>
              <span role='columnheader'>{t('7-day limit')}</span>
              <span role='columnheader'>{t('Price')}</span>
              <span role='columnheader' className='sr-only'>
                {t('Actions')}
              </span>
            </div>
            {plans.map((record, index) => {
              const plan = record.plan
              const count = counts.get(plan.id) ?? 0
              const limit = plan.max_purchase_per_user
              const reached = limit > 0 && count >= limit
              const subscribed = activeIds.has(plan.id)
              const title = plan.title || t('Subscription Plans')
              const details = [
                plan.subtitle,
                plan.quota_reset_period &&
                  plan.quota_reset_period !== 'never' &&
                  `${t('Quota Reset')} ${formatResetPeriod(plan, t)}`,
                limit > 0 && `${t('Purchase Limit')} ${count}/${limit}`,
              ]
                .filter(Boolean)
                .join(' · ')
              return (
                <div
                  role='row'
                  key={plan.id}
                  className={cn(
                    comparisonColumns,
                    'grid grid-cols-[minmax(0,1fr)_minmax(0,max-content)_minmax(0,max-content)] items-center gap-x-2.5 gap-y-1.5 border-t py-3.5 wrap-anywhere @[680px]/plans:min-h-16 @[680px]/plans:py-3 @[680px]/plans:nth-[2]:border-t-0'
                  )}
                >
                  <div
                    role='rowheader'
                    className='flex min-w-0 items-center gap-2 font-semibold @[680px]/plans:gap-3'
                  >
                    <SubscriptionPlanMark
                      index={index}
                      className='@[680px]/plans:size-[30px]'
                    />
                    <span className='min-w-0'>{title}</span>
                  </div>
                  <div
                    role='presentation'
                    className='col-span-full row-start-2 grid grid-cols-2 gap-x-3 gap-y-2 text-[13px] @[680px]/plans:contents @[680px]/plans:text-sm'
                  >
                    <span
                      role='cell'
                      className='text-muted-foreground @[680px]/plans:text-foreground col-span-full text-xs @[680px]/plans:col-auto @[680px]/plans:text-sm'
                    >
                      <span className='@[680px]/plans:hidden'>
                        {t('Validity Period')}{' '}
                      </span>
                      {formatDuration(plan, t)}
                    </span>
                    <span role='cell' className='grid content-start gap-0.5'>
                      <span className='text-muted-foreground text-xs @[680px]/plans:hidden'>
                        {t('5-hour limit')}
                      </span>
                      <SubscriptionQuota quota={plan.quota_5h} />
                    </span>
                    <span role='cell' className='grid content-start gap-0.5'>
                      <span className='text-muted-foreground text-xs @[680px]/plans:hidden'>
                        {t('7-day limit')}
                      </span>
                      <SubscriptionQuota quota={plan.quota_7d} />
                    </span>
                  </div>
                  <span
                    role='cell'
                    className='text-[15px] font-semibold tracking-tight @[680px]/plans:text-base'
                  >
                    {formatSubscriptionAmount(plan.price_quota)}
                  </span>
                  <div
                    role='cell'
                    className='flex min-h-8 max-w-24 min-w-16 items-center justify-center text-xs @[680px]/plans:text-[13px]'
                  >
                    {reached ? (
                      <span
                        title={`${t('Purchase limit reached')} (${count}/${limit})`}
                        className='text-muted-foreground flex items-center gap-1'
                      >
                        {subscribed && <Check className='size-4' aria-hidden />}
                        {subscribed ? t('Subscribed') : t('Limit Reached')}
                      </span>
                    ) : (
                      <Button
                        variant='outline'
                        size='sm'
                        disabled={subscriptions.isError || catalog.isError}
                        className='bg-card dark:bg-card h-auto min-h-8 w-full rounded-md px-2 py-1 text-xs whitespace-normal @[680px]/plans:text-[13px]'
                        aria-label={`${t('Subscribe')} ${title}`}
                        onClick={() => setSelectedPlan(record)}
                      >
                        {t('Subscribe')}
                      </Button>
                    )}
                  </div>
                  {!!plan.quota_limits?.length && (
                    <div
                      role='cell'
                      className='col-span-full @[680px]/plans:ps-[42px]'
                    >
                      <PlanLimitDetails limits={plan.quota_limits} />
                    </div>
                  )}
                  {(details || plan.total_amount > 0) && (
                    <span
                      role='cell'
                      className='text-muted-foreground col-span-full text-xs @[680px]/plans:ps-[42px]'
                    >
                      {details}
                      {plan.total_amount > 0 && (
                        <>
                          {details && ' · '}
                          {t('Total Quota')}{' '}
                          <SubscriptionQuota quota={plan.total_amount} inline />
                        </>
                      )}
                    </span>
                  )}
                </div>
              )
            })}
          </div>
        ) : (
          !catalog.isError && (
            <p className='text-muted-foreground pb-3 text-center text-sm'>
              {t('No plans available')}
            </p>
          )
        )}
      </section>
      <SubscriptionPurchaseDialog
        open={selectedPlan !== null}
        onOpenChange={(open) => {
          if (!open) {
            setSelectedPlan(null)
            void subscriptions.refetch()
          }
        }}
        plan={selectedPlan}
        enableStripe={!!props.topupInfo?.enable_stripe_topup}
        enableCreem={!!props.topupInfo?.enable_creem_topup}
        enableWaffoPancake={!!props.topupInfo?.enable_waffo_pancake_topup}
        enableOnlineTopUp={!!props.topupInfo?.enable_online_topup}
        epayMethods={epayMethods}
        userQuota={props.userQuota}
        onPurchaseSuccess={async () => {
          await Promise.all([
            invalidateSubscriptionAccess(queryClient),
            props.onPurchaseSuccess?.(),
          ])
        }}
        purchaseLimit={selectedPlan?.plan.max_purchase_per_user}
        purchaseCount={
          selectedPlan ? counts.get(selectedPlan.plan.id) : undefined
        }
        paymentCurrency={props.paymentCurrency}
      />
    </>
  )
}
