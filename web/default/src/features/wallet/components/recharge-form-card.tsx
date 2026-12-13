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
import { Gift, ExternalLink, Loader2, Receipt, WalletCards } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { CustomerServiceInfo } from '@/components/layout/components/customer-service-info'
import { Alert, AlertDescription } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardHeader } from '@/components/ui/card'
import { IconBadge } from '@/components/ui/icon-badge'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Skeleton } from '@/components/ui/skeleton'
import { TitledCard } from '@/components/ui/titled-card'
import { ToggleGroup, ToggleGroupItem } from '@/components/ui/toggle-group'
import {
  Tooltip,
  TooltipContent,
  TooltipProvider,
  TooltipTrigger,
} from '@/components/ui/tooltip'
import { cn } from '@/lib/utils'

import { formatCurrency, getPaymentIcon } from '../lib'
import type {
  PaymentMethod,
  PresetAmount,
  TopupInfo,
  CreemProduct,
  WaffoPayMethod,
  WaffoPancakeCurrency,
} from '../types'
import { CreemProductsSection } from './creem-products-section'

const presetGridClassName =
  'grid grid-cols-2 gap-1.5 @min-[20rem]:grid-cols-3 @min-[30rem]:grid-cols-6'

function PaymentMethodLabel(props: {
  name: string
  remark?: string
  minimumLabel?: string
}) {
  return (
    <span className='flex min-w-0 flex-1 items-center gap-x-1.5'>
      <span
        className={cn(
          'flex min-w-0 flex-col items-start gap-0.5',
          props.remark && 'max-w-[55%] shrink-0'
        )}
      >
        <span className='max-w-full truncate' title={props.name}>
          {props.name}
        </span>
        {props.minimumLabel && (
          <span className='text-muted-foreground max-w-full truncate text-[11px] leading-4 font-normal'>
            {props.minimumLabel}
          </span>
        )}
      </span>
      {props.remark && (
        <span
          title={props.remark}
          className='text-muted-foreground line-clamp-2 min-w-0 text-xs leading-4 font-normal wrap-anywhere whitespace-pre-line'
        >
          {props.remark}
        </span>
      )}
    </span>
  )
}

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
  minTopup: number
  paymentMethods: PaymentMethod[]
  paymentAmount?: number
  paymentAmountCurrency?: string
  calculating: boolean
  onPaymentMethodSelect: (method: PaymentMethod) => void
  paymentLoading: string | null
  redemptionCode: string
  onRedemptionCodeChange: (code: string) => void
  onRedeem: () => void
  redeeming: boolean
  topupLink?: string
  loading?: boolean
  onOpenBilling?: () => void
  creemProducts?: CreemProduct[]
  enableCreemTopup?: boolean
  onCreemProductSelect?: (product: CreemProduct) => void
  enableWaffoTopup?: boolean
  waffoPayMethods?: WaffoPayMethod[]
  waffoMinTopup?: number
  onWaffoMethodSelect?: (method: WaffoPayMethod, index: number) => void
  enableWaffoPancakeTopup?: boolean
}

export function RechargeFormCard({
  topupInfo,
  presetAmounts,
  selectedPreset,
  onSelectPreset,
  topupAmount,
  amountInput,
  onTopupAmountChange,
  rechargeCurrency,
  onRechargeCurrencyChange,
  minTopup,
  paymentMethods,
  paymentAmount,
  paymentAmountCurrency,
  calculating,
  onPaymentMethodSelect,
  paymentLoading,
  redemptionCode,
  onRedemptionCodeChange,
  onRedeem,
  redeeming,
  topupLink,
  loading,
  onOpenBilling,
  creemProducts,
  enableCreemTopup,
  onCreemProductSelect,
  enableWaffoTopup,
  waffoPayMethods,
  waffoMinTopup,
  onWaffoMethodSelect,
  enableWaffoPancakeTopup,
}: RechargeFormCardProps) {
  const { t } = useTranslation()

  const hasConfigurableTopup =
    topupInfo?.enable_online_topup ||
    topupInfo?.enable_stripe_topup ||
    enableWaffoTopup ||
    enableWaffoPancakeTopup
  const hasAnyTopup = hasConfigurableTopup || enableCreemTopup
  const hasStandardPaymentMethods = paymentMethods.length > 0
  const hasWaffoPaymentMethods =
    Array.isArray(waffoPayMethods) && waffoPayMethods.length > 0
  const redemptionEnabled = topupInfo?.enable_redemption !== false
  const redemptionPurchaseLink = topupLink

  if (loading) {
    return (
      <Card data-card-hover='false' className='gap-0 overflow-hidden py-0'>
        <CardHeader className='border-b p-3 !pb-3 sm:p-5 sm:!pb-5'>
          <Skeleton className='h-6 w-32' />
          <Skeleton className='mt-2 h-4 w-48' />
        </CardHeader>
        <CardContent className='space-y-4 p-3 sm:space-y-6 sm:p-5'>
          <div className='space-y-4 sm:space-y-6'>
            {/* Preset Amounts Skeleton */}
            <div className='@container space-y-3'>
              <Skeleton className='h-3 w-16' />
              <div className={presetGridClassName}>
                {Array.from({ length: 6 }, (_, index) => `preset-${index}`).map(
                  (key) => (
                    <Skeleton key={key} className='h-12 rounded-lg' />
                  )
                )}
              </div>
            </div>

            {/* Custom Amount Input Skeleton */}
            <div className='space-y-3'>
              <Skeleton className='h-3 w-28' />
              <Skeleton className='h-9 w-28 sm:h-10 sm:w-36' />
            </div>

            {/* Payment Methods Skeleton */}
            <div className='space-y-3'>
              <Skeleton className='h-3 w-32' />
              <div className='flex flex-wrap gap-3'>
                {['primary', 'secondary', 'tertiary'].map((key) => (
                  <Skeleton key={key} className='h-10 w-24 rounded-lg' />
                ))}
              </div>
            </div>
          </div>

          {/* Redemption Code Section Skeleton */}
          <div className='space-y-3 border-t pt-8'>
            <Skeleton className='h-3 w-24' />
            <div className='flex gap-2'>
              <Skeleton className='h-10 flex-1' />
              <Skeleton className='h-10 w-20' />
            </div>
          </div>
        </CardContent>
      </Card>
    )
  }

  return (
    <TitledCard
      title={t('Add Funds')}
      description={t('Choose an amount and payment method')}
      icon={<WalletCards className='h-4 w-4' />}
      iconTone='success'
      disableHoverEffect
      action={
        onOpenBilling ? (
          <Button
            variant='outline'
            size='sm'
            onClick={onOpenBilling}
            className='w-full gap-2 sm:w-auto'
          >
            <Receipt className='h-4 w-4' />
            {t('Order History')}
          </Button>
        ) : null
      }
      contentClassName='space-y-4 sm:space-y-6'
    >
      {/* Online Topup Section */}
      {hasAnyTopup ? (
        <div className='space-y-4 sm:space-y-6'>
          {hasConfigurableTopup && (
            <>
              {presetAmounts.length > 0 && (
                <div className='@container space-y-2.5 sm:space-y-3'>
                  <Label className='text-muted-foreground text-xs font-medium tracking-wider uppercase'>
                    {t('Amount')}
                  </Label>
                  <div className={presetGridClassName}>
                    {presetAmounts.map((preset) => (
                      <Button
                        key={preset.value}
                        variant='outline'
                        className={cn(
                          'flex h-auto min-h-12 min-w-0 flex-col items-start gap-0.5 px-2 py-1.5 text-left whitespace-normal',
                          selectedPreset === preset.value
                            ? 'border-foreground bg-foreground/5 dark:border-foreground dark:bg-foreground/10'
                            : 'border-muted'
                        )}
                        onClick={() => onSelectPreset(preset)}
                        aria-pressed={selectedPreset === preset.value}
                        disabled={!!paymentLoading}
                      >
                        <div className='flex w-full flex-wrap items-baseline justify-between gap-x-1'>
                          <div className='text-sm leading-4 font-semibold wrap-anywhere'>
                            {formatCurrency(
                              preset.value,
                              rechargeCurrency,
                              'narrowSymbol'
                            )}
                          </div>
                        </div>
                      </Button>
                    ))}
                  </div>
                </div>
              )}

              <div className='flex flex-wrap items-end gap-2 sm:gap-3'>
                <div className='flex w-28 flex-col gap-2.5 sm:w-36 sm:gap-3'>
                  <Label
                    htmlFor='topup-amount'
                    className='text-muted-foreground text-xs font-medium tracking-wider uppercase'
                  >
                    {t('Custom Amount')}
                  </Label>
                  <Input
                    id='topup-amount'
                    inputMode='numeric'
                    value={amountInput}
                    onChange={(e) => {
                      if (/^\d*$/.test(e.target.value)) {
                        onTopupAmountChange(e.target.value)
                      }
                    }}
                    placeholder={t('Minimum topup amount: {{amount}}', {
                      amount: minTopup,
                    })}
                    className='h-9 text-base sm:h-10'
                    disabled={!!paymentLoading}
                  />
                </div>
                <div className='flex flex-col gap-2.5 sm:gap-3'>
                  <span
                    id='topup-payment-currency-label'
                    className='text-muted-foreground text-xs font-medium tracking-wider uppercase'
                  >
                    {t('Payment currency')}
                  </span>
                  <ToggleGroup
                    aria-labelledby='topup-payment-currency-label'
                    value={[rechargeCurrency]}
                    onValueChange={([value]) => {
                      if (value === 'CNY' || value === 'USD') {
                        onRechargeCurrencyChange(value)
                      }
                    }}
                    disabled={!!paymentLoading}
                    variant='outline'
                  >
                    <ToggleGroupItem className='h-9 sm:h-10' value='CNY'>
                      ¥ CNY
                    </ToggleGroupItem>
                    <ToggleGroupItem className='h-9 sm:h-10' value='USD'>
                      $ USD
                    </ToggleGroupItem>
                  </ToggleGroup>
                </div>
                <div
                  aria-live='polite'
                  className='bg-muted/30 flex min-h-9 items-center gap-2 rounded-md border px-3 sm:min-h-10'
                >
                  <span className='text-muted-foreground text-xs'>
                    {t('Amount to pay:')}
                  </span>
                  {calculating ? (
                    <Skeleton className='h-4 w-10' />
                  ) : (
                    <span className='text-sm font-semibold'>
                      {paymentAmount === undefined
                        ? '—'
                        : formatCurrency(paymentAmount, paymentAmountCurrency)}
                    </span>
                  )}
                </div>
              </div>

              <div className='space-y-2.5 sm:space-y-3'>
                <div className='flex flex-wrap items-baseline gap-x-3 gap-y-1'>
                  <Label className='text-muted-foreground text-xs font-medium tracking-wider uppercase'>
                    {t('Payment Method')}
                  </Label>
                  <CustomerServiceInfo inline />
                </div>
                {hasStandardPaymentMethods ? (
                  <div className='grid grid-cols-2 gap-1.5 sm:gap-3 lg:grid-cols-3'>
                    {paymentMethods.map((method) => {
                      const minTopup = method.min_topup || 1
                      const disabled = minTopup > topupAmount
                      const disabledReason = disabled
                        ? t('Minimum topup amount: {{amount}}', {
                            amount: minTopup,
                          })
                        : undefined
                      const disabledLabel = disabled
                        ? `${t('Minimum:')} ${minTopup}`
                        : undefined

                      const button = (
                        <Button
                          key={method.type}
                          variant='outline'
                          onClick={() => onPaymentMethodSelect(method)}
                          disabled={disabled || !!paymentLoading}
                          title={disabledReason}
                          aria-label={
                            disabledReason
                              ? `${method.name}. ${disabledReason}`
                              : method.name
                          }
                          aria-description={method.remark}
                          className='h-auto min-h-14 min-w-0 justify-start gap-2 rounded-lg px-3 py-2 text-left'
                        >
                          {paymentLoading === method.type ? (
                            <Loader2 className='h-4 w-4 animate-spin' />
                          ) : (
                            getPaymentIcon(
                              method.type,
                              'h-4 w-4',
                              method.icon,
                              method.name
                            )
                          )}
                          <PaymentMethodLabel
                            name={method.name}
                            remark={method.remark}
                            minimumLabel={disabledLabel}
                          />
                        </Button>
                      )

                      return disabled ? (
                        <TooltipProvider key={method.type}>
                          <Tooltip>
                            <TooltipTrigger render={button} />
                            <TooltipContent>{disabledReason}</TooltipContent>
                          </Tooltip>
                        </TooltipProvider>
                      ) : (
                        button
                      )
                    })}
                  </div>
                ) : null}
                {!hasStandardPaymentMethods && !hasWaffoPaymentMethods && (
                  <Alert>
                    <AlertDescription>
                      {t('No payment methods available in {{currency}}.', {
                        currency: rechargeCurrency,
                      })}
                    </AlertDescription>
                  </Alert>
                )}
              </div>

              {enableWaffoTopup &&
                hasWaffoPaymentMethods &&
                onWaffoMethodSelect && (
                  <div className='space-y-2.5 sm:space-y-3'>
                    <Label className='text-muted-foreground text-xs font-medium tracking-wider uppercase'>
                      {t('Waffo Payment')}
                    </Label>
                    <div className='grid grid-cols-2 gap-1.5 sm:gap-3 lg:grid-cols-3'>
                      {waffoPayMethods?.map((method, index) => {
                        const loadingKey = `waffo-${index}`
                        const methodKey = `${method.payMethodType ?? 'unknown'}-${method.payMethodName ?? method.name}`
                        const waffoMin = waffoMinTopup || 1
                        const belowMin = waffoMin > topupAmount
                        const disabledReason = belowMin
                          ? t('Minimum topup amount: {{amount}}', {
                              amount: waffoMin,
                            })
                          : undefined
                        const disabledLabel = belowMin
                          ? `${t('Minimum:')} ${waffoMin}`
                          : undefined

                        let methodIcon = getPaymentIcon('waffo')
                        if (paymentLoading === loadingKey) {
                          methodIcon = (
                            <Loader2 className='h-4 w-4 animate-spin' />
                          )
                        } else if (method.icon) {
                          methodIcon = (
                            <img
                              src={method.icon}
                              alt={method.name}
                              className='h-4 w-4 object-contain'
                            />
                          )
                        }

                        const button = (
                          <Button
                            key={methodKey}
                            variant='outline'
                            onClick={() => onWaffoMethodSelect(method, index)}
                            disabled={belowMin || !!paymentLoading}
                            title={disabledReason}
                            aria-label={
                              disabledReason
                                ? `${method.name}. ${disabledReason}`
                                : method.name
                            }
                            aria-description={method.remark}
                            className='h-auto min-h-14 min-w-0 justify-start gap-2 rounded-lg px-3 py-2 text-left'
                          >
                            {methodIcon}
                            <PaymentMethodLabel
                              name={method.name}
                              remark={method.remark}
                              minimumLabel={disabledLabel}
                            />
                          </Button>
                        )

                        return belowMin ? (
                          <TooltipProvider key={methodKey}>
                            <Tooltip>
                              <TooltipTrigger render={button} />
                              <TooltipContent>{disabledReason}</TooltipContent>
                            </Tooltip>
                          </TooltipProvider>
                        ) : (
                          button
                        )
                      })}
                    </div>
                  </div>
                )}
            </>
          )}
        </div>
      ) : (
        <Alert>
          <AlertDescription>
            {t(
              'Online topup is not enabled. Please use redemption code or contact administrator.'
            )}
          </AlertDescription>
        </Alert>
      )}

      {/* Creem Products Section */}
      {enableCreemTopup &&
        Array.isArray(creemProducts) &&
        creemProducts.length > 0 &&
        onCreemProductSelect && (
          <div className='space-y-2.5 border-t pt-4 sm:space-y-3 sm:pt-6'>
            <Label className='text-muted-foreground text-xs font-medium tracking-wider uppercase'>
              {t('Creem Payment')}
            </Label>
            <CreemProductsSection
              products={creemProducts}
              onProductSelect={onCreemProductSelect}
            />
          </div>
        )}

      {!hasConfigurableTopup && <CustomerServiceInfo compact />}

      {/* Redemption Code Section */}
      {redemptionEnabled ? (
        <div className='space-y-2.5 border-t pt-4 sm:space-y-3 sm:pt-6'>
          <div className='flex items-center gap-2'>
            <IconBadge tone='warning' size='xs'>
              <Gift />
            </IconBadge>
            <Label
              htmlFor='redemption-code'
              className='text-muted-foreground text-xs font-medium tracking-wider uppercase'
            >
              {t('Have a Code?')}
            </Label>
          </div>
          <div className='grid grid-cols-[minmax(0,1fr)_auto] gap-2'>
            <Input
              id='redemption-code'
              value={redemptionCode}
              onChange={(e) => onRedemptionCodeChange(e.target.value)}
              placeholder={t('Enter your redemption code')}
              className='h-9 min-w-0'
            />
            <Button
              onClick={onRedeem}
              disabled={redeeming}
              variant='outline'
              className='h-9 px-4'
            >
              {redeeming && <Loader2 className='mr-2 h-4 w-4 animate-spin' />}
              {t('Redeem')}
            </Button>
          </div>
          {redemptionPurchaseLink && (
            <p className='text-muted-foreground text-xs'>
              {t('Need a redemption code?')}{' '}
              <a
                href={redemptionPurchaseLink}
                target='_blank'
                rel='noopener noreferrer'
                className='inline-flex items-center gap-1 underline-offset-4 hover:underline'
              >
                {t('Buy redemption code')}
                <ExternalLink className='h-3 w-3' />
              </a>
            </p>
          )}
        </div>
      ) : (
        <Alert className='border-t'>
          <AlertDescription>
            {t(
              'Redemption codes are disabled until the administrator confirms compliance terms.'
            )}
          </AlertDescription>
        </Alert>
      )}
    </TitledCard>
  )
}
