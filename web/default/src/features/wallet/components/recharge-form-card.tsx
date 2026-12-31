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
import { ArrowRight, Check, ExternalLink, Loader2, Ticket } from 'lucide-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'

import { CustomerServiceInfo } from '@/components/layout/components/customer-service-info'
import { Alert, AlertDescription } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import {
  Dialog,
  DialogContent,
  DialogHeader,
  DialogTitle,
  DialogTrigger,
} from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { Skeleton } from '@/components/ui/skeleton'
import { cn } from '@/lib/utils'

import { PAYMENT_TYPES } from '../constants'
import { useRedemption } from '../hooks'
import {
  formatCurrency,
  getPaymentIcon,
  rechargeMethodKey,
  type RechargeMethod,
} from '../lib'
import type {
  PaymentFee,
  PresetAmount,
  TopupInfo,
  CreemProduct,
  WaffoPancakeCurrency,
} from '../types'
import { CreemProductsSection } from './creem-products-section'
import { PaymentFeeLine } from './payment-fee-line'

interface RechargeFormCardProps {
  topupInfo: TopupInfo | null
  presetAmounts: PresetAmount[]
  selectedPreset: number | null
  onSelectPreset: (preset: PresetAmount) => void
  topupAmount: number
  amountInput: string
  onTopupAmountChange: (amount: string) => void
  rechargeCurrency: WaffoPancakeCurrency
  onRechargeCurrencyChange: (currency: WaffoPancakeCurrency) => void
  paymentMethods: RechargeMethod[]
  paymentMethod?: RechargeMethod
  paymentAmount?: number
  paymentAmountCurrency?: string
  paymentFee?: PaymentFee
  calculating: boolean
  onPaymentMethodSelect: (method: RechargeMethod) => void
  onReviewPayment: () => void
  openingPayment: boolean
  onRedeemed: () => Promise<void>
  loading: boolean
  onCreemProductSelect: (product: CreemProduct) => void
}

function RedeemCodeDialog(props: {
  link?: string
  onRedeemed: () => Promise<void>
}) {
  const { t } = useTranslation()
  const [open, setOpen] = useState(false)
  const [code, setCode] = useState('')
  const { redeeming, redeemCode } = useRedemption()
  return (
    <Dialog open={open} onOpenChange={setOpen}>
      <DialogTrigger
        render={
          <Button
            variant='link'
            size='sm'
            className='px-0 text-xs @sm:text-[13px]'
          />
        }
      >
        <Ticket aria-hidden className='size-4' />
        {t('Redeem a code')}
      </DialogTrigger>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>{t('Redeem a code')}</DialogTitle>
        </DialogHeader>
        <form
          className='flex flex-col gap-4'
          onSubmit={async (event) => {
            event.preventDefault()
            if (redeeming || !(await redeemCode(code.trim()))) return
            setCode('')
            setOpen(false)
            await props.onRedeemed()
          }}
        >
          <Input
            aria-label={t('Enter your redemption code')}
            placeholder={t('Enter your redemption code')}
            value={code}
            disabled={redeeming}
            onChange={(event) => setCode(event.target.value)}
            autoComplete='off'
          />
          {props.link && (
            <a
              className='text-primary inline-flex w-fit items-center gap-1 text-sm hover:underline'
              href={props.link}
              target='_blank'
              rel='noopener noreferrer'
            >
              {t('Buy redemption code')}
              <ExternalLink className='size-3.5' aria-hidden />
            </a>
          )}
          <Button type='submit' disabled={redeeming || !code.trim()}>
            {redeeming && <Loader2 className='animate-spin' aria-hidden />}
            {t('Redeem')}
          </Button>
        </form>
      </DialogContent>
    </Dialog>
  )
}

const optionClass =
  'bg-card dark:bg-card dark:border-border dark:aria-pressed:bg-primary/10 dark:aria-pressed:border-primary hover:border-primary/60 aria-pressed:text-primary aria-pressed:border-primary aria-pressed:bg-primary/[0.06] aria-pressed:ring-primary/60 aria-pressed:ring-1 min-w-0 rounded-md border transition-colors'

export function RechargeFormCard(props: RechargeFormCardProps) {
  const { t } = useTranslation()
  const info = props.topupInfo
  const configurable =
    info?.enable_online_topup ||
    info?.enable_stripe_topup ||
    info?.enable_waffo_topup ||
    info?.enable_waffo_pancake_topup
  const products = info?.enable_creem_topup ? info.creem_products : undefined
  const minimum = props.paymentMethod?.min_topup || 1
  const belowMin = props.topupAmount < minimum
  const custom = props.selectedPreset === null
  const pending = props.openingPayment
  const hasPancake = props.paymentMethods.some((method) => method.pancakeMethod)
  const redeemEnabled = info?.enable_redemption !== false
  if (props.loading) {
    return (
      <section className='bg-card space-y-5 rounded-lg border p-4 sm:p-6'>
        <Skeleton className='h-7 w-44' />
        <Skeleton className='h-24 sm:h-12' />
        <Skeleton className='h-11' />
      </section>
    )
  }
  return (
    <section
      id='wallet-add-funds'
      className='bg-card @container scroll-mt-4 space-y-3.5 rounded-lg border px-4 pt-3.5 pb-4 sm:space-y-5 sm:px-7 sm:pt-5 sm:pb-6'
    >
      <div className='flex flex-wrap items-center justify-between gap-x-1 gap-y-2'>
        <div className='flex flex-wrap items-center gap-2 @sm:gap-4'>
          <h2 className='text-base leading-7 font-semibold @min-[19rem]:text-[17px] @sm:text-[19px]'>
            {t('Add Funds')}
          </h2>
          {configurable && (
            <div
              role='group'
              aria-label={t('Payment currency')}
              className='bg-secondary inline-flex gap-0.5 rounded-md p-[3px]'
            >
              {(['CNY', 'USD'] as const).map((currency) => (
                <button
                  type='button'
                  key={currency}
                  aria-pressed={props.rechargeCurrency === currency}
                  className='text-muted-foreground aria-pressed:bg-card aria-pressed:text-foreground hover:text-foreground h-[26px] cursor-pointer rounded-sm px-1 text-[11px] font-medium aria-pressed:shadow-xs @min-[19rem]:px-2 @min-[19rem]:text-xs @sm:min-w-16'
                  onClick={() => props.onRechargeCurrencyChange(currency)}
                  disabled={pending}
                >
                  {currency === 'CNY' ? '¥ CNY' : '$ USD'}
                </button>
              ))}
            </div>
          )}
        </div>
        {redeemEnabled && (
          <RedeemCodeDialog
            link={info?.topup_link}
            onRedeemed={props.onRedeemed}
          />
        )}
      </div>
      {configurable && (
        <>
          <div
            role='group'
            aria-label={t('Recharge Amount')}
            className={cn(
              'grid grid-cols-3 gap-2 @2xl:gap-3',
              props.presetAmounts.length === 5
                ? '@2xl:grid-cols-[repeat(5,minmax(0,1fr))_1.35fr]'
                : '@2xl:flex @2xl:flex-wrap'
            )}
          >
            {props.presetAmounts.map((preset) => {
              const selected = preset.value === props.selectedPreset
              return (
                <Button
                  key={preset.value}
                  variant='outline'
                  disabled={pending}
                  aria-pressed={selected}
                  onClick={() => props.onSelectPreset(preset)}
                  className={cn(
                    optionClass,
                    'relative h-auto min-h-11 flex-1 basis-24 px-1 py-2.5 text-[15px] font-semibold wrap-anywhere whitespace-normal tabular-nums @2xl:min-h-12 @2xl:text-base'
                  )}
                >
                  {formatCurrency(
                    preset.value,
                    props.rechargeCurrency,
                    'narrowSymbol'
                  )}
                  {selected && (
                    <span className='bg-primary text-primary-foreground absolute end-1 top-1 grid size-3 place-items-center rounded-full @2xl:end-2 @2xl:top-2'>
                      <Check
                        className='size-2.5!'
                        strokeWidth={3}
                        aria-hidden
                      />
                    </span>
                  )}
                </Button>
              )
            })}
            <Input
              aria-label={t('Custom Amount')}
              inputMode='numeric'
              placeholder={t('Custom Amount')}
              value={custom ? props.amountInput : ''}
              disabled={pending}
              onChange={(event) => {
                if (/^\d*$/.test(event.target.value)) {
                  props.onTopupAmountChange(event.target.value)
                }
              }}
              className={cn(
                'border-border dark:bg-card dark:border-border placeholder:text-muted-foreground h-11 min-w-0 flex-1 basis-32 rounded-md px-1 text-center text-base font-medium tabular-nums placeholder:text-[13px] placeholder:font-normal md:text-base @2xl:h-12 @2xl:placeholder:text-sm',
                custom &&
                  props.amountInput &&
                  'border-primary bg-primary/[0.06] text-primary dark:border-primary dark:bg-primary/10'
              )}
            />
          </div>
          {props.paymentMethods.length > 0 ? (
            <div
              className={cn(
                'flex flex-col gap-3 @2xl:flex-row @2xl:flex-wrap @2xl:items-center @2xl:gap-4',
                !hasPancake && 'border-border/70 @2xl:border-t @2xl:pt-5'
              )}
            >
              <span className='text-foreground/80 text-xs font-medium @2xl:text-[13px]'>
                {t('Payment Method')}
              </span>
              <div
                role='group'
                aria-label={t('Payment Method')}
                className={cn(
                  'grid min-w-0 gap-2 @2xl:gap-2.5',
                  hasPancake
                    ? 'grid-cols-6 @2xl:flex-1 @2xl:flex @2xl:flex-wrap'
                    : 'grid-cols-2 @2xl:flex @2xl:flex-wrap'
                )}
              >
                {props.paymentMethods.map((method) => {
                  const selected = method === props.paymentMethod
                  const min = method.min_topup || 1
                  const belowMinimum = props.topupAmount < min
                  const currencyDisabled =
                    method.usdOnly && props.rechargeCurrency === 'CNY'
                  return (
                    <Button
                      key={rechargeMethodKey(method)}
                      variant='outline'
                      disabled={pending || belowMinimum || currencyDisabled}
                      aria-pressed={selected}
                      onClick={() => props.onPaymentMethodSelect(method)}
                      className={cn(
                        optionClass,
                        'aria-pressed:text-foreground min-h-11 h-auto max-w-full gap-2 px-2 py-1.5 text-[13px] only:col-span-full @2xl:min-h-[42px] @2xl:min-w-32 @2xl:px-3.5 @2xl:text-sm',
                        hasPancake && 'col-span-3 @2xl:flex-1',
                        method.pancakeMethod &&
                          'relative @max-2xl:py-2 @2xl:min-w-28 @2xl:px-2 @2xl:gap-1.5',
                        method.usdOnly &&
                          'col-span-2 @max-2xl:flex-col @max-2xl:gap-1 @max-2xl:px-1 @max-2xl:text-xs',
                        currencyDisabled &&
                          'bg-muted/40 text-muted-foreground disabled:opacity-65 grayscale'
                      )}
                    >
                      {method.waffoIndex !== undefined && method.icon ? (
                        <img
                          className='size-5 object-contain'
                          alt=''
                          src={method.icon}
                        />
                      ) : (
                        getPaymentIcon(
                          method.pancakeMethod ?? method.type,
                          'size-5!',
                          method.icon,
                          method.name
                        )
                      )}
                      <span className='flex min-w-0 flex-col wrap-anywhere whitespace-normal'>
                        {method.name}
                        {method.remark && (
                          <span className='text-muted-foreground max-w-48 text-xs font-normal whitespace-pre-line'>
                            {method.remark}
                          </span>
                        )}
                        {belowMinimum && !currencyDisabled && (
                          <span className='text-muted-foreground text-xs'>
                            {t('Minimum:')} {min}
                          </span>
                        )}
                      </span>
                      <span
                        aria-hidden
                        className={cn(
                          'border-input ms-1 size-3.5 shrink-0 rounded-full border',
                          method.pancakeMethod && 'hidden @4xl:block',
                          selected && 'border-primary border-4'
                        )}
                      />
                      {method.pancakeMethod && selected && (
                        <Check
                          aria-hidden
                          className='text-primary absolute end-1 top-1 size-3! @4xl:hidden'
                          strokeWidth={3}
                        />
                      )}
                    </Button>
                  )
                })}
              </div>
              <div
                className={cn(
                  'border-border/70 flex flex-wrap items-center justify-between gap-3 border-t pt-3.5 @2xl:gap-5',
                  hasPancake
                    ? 'w-full @2xl:pt-4'
                    : '@2xl:ms-auto @2xl:border-t-0 @2xl:pt-0'
                )}
              >
                {props.paymentMethod?.pancakeMethod && (
                  <div className='text-muted-foreground flex w-full items-center gap-3 text-xs @2xl:me-auto @2xl:w-auto @2xl:text-[13px]'>
                    <span className='text-foreground flex shrink-0 items-center gap-2.5 ps-1 font-semibold'>
                      <span aria-hidden>
                        {getPaymentIcon(PAYMENT_TYPES.WAFFO_PANCAKE)}
                      </span>
                      {t('Waffo')}
                    </span>
                    <span className='border-s ps-3'>
                      {props.rechargeCurrency === 'CNY'
                        ? t(
                            'Switch to USD for credit cards, Google Pay or Apple Pay.'
                          )
                        : t('Your device and region may affect availability.')}
                    </span>
                  </div>
                )}
                <div
                  className='text-muted-foreground flex min-w-0 flex-col items-start text-xs @2xl:items-end @2xl:text-[13px]'
                  aria-live='polite'
                >
                  <div className='flex items-center gap-2'>
                    {t('Amount due')}
                    {props.calculating ? (
                      <Skeleton className='h-6 w-20' />
                    ) : (
                      <strong className='text-foreground text-[21px] font-semibold tabular-nums @2xl:text-[23px]'>
                        {belowMin || props.paymentAmount === undefined
                          ? '—'
                          : formatCurrency(
                              props.paymentAmount,
                              props.paymentAmountCurrency,
                              'narrowSymbol',
                              2
                            )}
                      </strong>
                    )}
                  </div>
                  {!belowMin && !props.calculating && props.paymentFee && (
                    <PaymentFeeLine
                      fee={props.paymentFee}
                      currency={props.rechargeCurrency}
                    />
                  )}
                </div>
                <Button
                  onClick={props.onReviewPayment}
                  disabled={belowMin || props.calculating || pending}
                  aria-haspopup='dialog'
                  className='h-[42px] min-w-28 gap-3 px-4 font-semibold @2xl:min-w-34'
                >
                  {t('Confirm top-up')}
                  {pending ? (
                    <Loader2 className='animate-spin' aria-hidden />
                  ) : (
                    <ArrowRight aria-hidden />
                  )}
                </Button>
              </div>
            </div>
          ) : (
            <Alert>
              <AlertDescription>
                {t('No payment methods available in {{currency}}.', {
                  currency: props.rechargeCurrency,
                })}
              </AlertDescription>
            </Alert>
          )}
        </>
      )}
      {!!products?.length && (
        <div className='space-y-3'>
          <h3 className='text-sm font-medium'>{t('Creem Payment')}</h3>
          <CreemProductsSection
            products={products}
            onProductSelect={props.onCreemProductSelect}
          />
        </div>
      )}
      {!configurable && !products?.length && redeemEnabled && (
        <Alert>
          <AlertDescription>
            {t(
              'Online topup is not enabled. Please use redemption code or contact administrator.'
            )}
          </AlertDescription>
        </Alert>
      )}
      {!redeemEnabled && (
        <Alert>
          <AlertDescription>
            {t(
              'Redemption codes are disabled until the administrator confirms compliance terms.'
            )}
          </AlertDescription>
        </Alert>
      )}
      <CustomerServiceInfo inline />
    </section>
  )
}
