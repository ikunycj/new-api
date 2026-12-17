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
import { History, ReceiptText } from 'lucide-react'
import { useState, useEffect, useCallback, useMemo } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { DisplayCurrencyMenu } from '@/components/display-currency-menu'
import { Main } from '@/components/layout'
import { Button } from '@/components/ui/button'
import { useStatus } from '@/hooks/use-status'
import { getSelf } from '@/lib/api'
import { getDefaultDisplayCurrency } from '@/lib/currency'
import { useAuthStore } from '@/stores/auth-store'
import { useSystemConfigStore } from '@/stores/system-config-store'

import { AffiliateRewardsCard } from './components/affiliate-rewards-card'
import { AffiliateCenterDialog } from './components/dialogs/affiliate-center-dialog'
import { BillingHistoryDialog } from './components/dialogs/billing-history-dialog'
import { CreemConfirmDialog } from './components/dialogs/creem-confirm-dialog'
import { PaymentConfirmDialog } from './components/dialogs/payment-confirm-dialog'
import { RechargeFormCard } from './components/recharge-form-card'
import { SubscriptionPlansCard } from './components/subscription-plans-card'
import { WalletStatsCard } from './components/wallet-stats-card'
import { DEFAULT_DISCOUNT_RATE } from './constants'
import {
  useTopupInfo,
  usePayment,
  useAffiliate,
  useCreemPayment,
  useWaffoPayment,
  useWaffoPancakePayment,
} from './hooks'
import {
  getRechargeMethods,
  isWaffoPancakePayment,
  rechargeMethodKey,
} from './lib'
import type {
  UserWalletData,
  PresetAmount,
  CreemProduct,
  AffiliateInviteeTopUpsQuery,
  WaffoPancakeCurrency,
} from './types'

interface WalletProps {
  initialShowHistory?: boolean
}

export function Wallet(props: WalletProps) {
  useSystemConfigStore((state) => state.preferredCurrency)
  const { t, i18n } = useTranslation()
  const [selectedCurrency, setSelectedCurrency] =
    useState<WaffoPancakeCurrency>()
  const rechargeCurrency =
    selectedCurrency ?? getDefaultDisplayCurrency(i18n.language)
  const [user, setUser] = useState<UserWalletData | null>(null)
  const [userLoading, setUserLoading] = useState(true)
  const [enteredAmount, setEnteredAmount] = useState<string>()
  const [selectedPreset, setSelectedPreset] = useState<number | null>(null)
  const [selectedPaymentKey, setSelectedPaymentKey] = useState<string>()
  const [openingPayment, setOpeningPayment] = useState(false)
  const [confirmDialogOpen, setConfirmDialogOpen] = useState(false)
  const [affiliateDialogOpen, setAffiliateDialogOpen] = useState(false)
  const [affiliateTopUpQuery, setAffiliateTopUpQuery] =
    useState<AffiliateInviteeTopUpsQuery>({
      page: 1,
    })
  const [billingDialogOpen, setBillingDialogOpen] = useState(false)
  const [creemDialogOpen, setCreemDialogOpen] = useState(false)
  const [selectedCreemProduct, setSelectedCreemProduct] =
    useState<CreemProduct | null>(null)

  const { status } = useStatus()
  const { topupInfo, presetAmounts, loading: topupLoading } = useTopupInfo()
  const rechargeMethods = useMemo(
    () => getRechargeMethods(topupInfo, rechargeCurrency, t),
    [topupInfo, rechargeCurrency, t]
  )
  const paymentMethod =
    rechargeMethods.methods.find(
      (method) =>
        (!method.usdOnly || rechargeCurrency === 'USD') &&
        rechargeMethodKey(method) === selectedPaymentKey
    ) ?? rechargeMethods.defaultMethod
  const minimum = paymentMethod?.min_topup || 1
  const amountInput =
    enteredAmount ?? String(rechargeMethods.defaultMethod?.min_topup || 1)
  const parsedAmount = Number(amountInput)
  const topupAmount = Number.isSafeInteger(parsedAmount) ? parsedAmount : 0
  const {
    amount: paymentAmount,
    currency: paymentAmountCurrency,
    quotedPayment,
    calculating,
    processing,
    calculatePaymentAmount,
    processPayment,
  } = usePayment()
  const {
    summary: affiliateSummary,
    topUps: affiliateTopUps,
    topUpsTotal: affiliateTopUpsTotal,
    affiliateLink,
    loading: affiliateLoading,
    loadingDetails: affiliateDetailsLoading,
    transferring: affiliateTransferring,
    transferToBalance,
  } = useAffiliate(affiliateDialogOpen, {
    topUps: affiliateTopUpQuery,
  })
  const { processing: creemProcessing, processCreemPayment } = useCreemPayment()
  const { processWaffoPayment, processing: waffoProcessing } = useWaffoPayment()
  const { processing: pancakeProcessing, processWaffoPancakePayment } =
    useWaffoPancakePayment()

  // Fetch and refresh user data
  const fetchUser = useCallback(async () => {
    try {
      setUserLoading(true)
      const response = await getSelf()
      if (response.success && response.data) {
        const walletUser = response.data as UserWalletData
        setUser(walletUser)
        const auth = useAuthStore.getState().auth
        if (
          auth.user?.id === walletUser.id &&
          auth.user.quota !== walletUser.quota
        ) {
          auth.setUser({ ...auth.user, quota: walletUser.quota })
        }
      }
    } catch (error) {
      // eslint-disable-next-line no-console
      console.error('Failed to fetch user data:', error)
    } finally {
      setUserLoading(false)
    }
  }, [])

  useEffect(() => {
    fetchUser()
  }, [fetchUser])

  useEffect(() => {
    if (props.initialShowHistory) {
      setBillingDialogOpen(true)
      window.history.replaceState({}, '', window.location.pathname)
    }
  }, [props.initialShowHistory])

  const currentPaymentType =
    topupAmount >= minimum ? paymentMethod?.type : undefined
  const waffoCurrency = topupInfo?.waffo_currency
  // Keep the preview in sync when the amount, language or payment channel changes.
  useEffect(() => {
    if (confirmDialogOpen) return
    void calculatePaymentAmount(
      topupAmount,
      currentPaymentType,
      rechargeCurrency,
      waffoCurrency
    )
  }, [
    confirmDialogOpen,
    topupAmount,
    currentPaymentType,
    calculatePaymentAmount,
    rechargeCurrency,
    waffoCurrency,
  ])

  // Handle preset selection
  const handleSelectPreset = (preset: PresetAmount) => {
    setEnteredAmount(String(preset.value))
    setSelectedPreset(preset.value)
  }

  // Handle topup amount change
  const handleTopupAmountChange = (amount: string) => {
    setEnteredAmount(amount)
    setSelectedPreset(null)
  }

  const handleReviewPayment = async () => {
    if (!currentPaymentType || openingPayment) return
    setOpeningPayment(true)
    try {
      const quoted = await calculatePaymentAmount(
        topupAmount,
        currentPaymentType,
        rechargeCurrency,
        waffoCurrency
      )
      if (!quoted) {
        toast.error(t('Payment request failed'))
        return
      }
      setConfirmDialogOpen(true)
    } finally {
      setOpeningPayment(false)
    }
  }

  // Handle payment confirmation
  const handlePaymentConfirm = async () => {
    if (!paymentMethod || calculating || !paymentAmount) return
    if (paymentMethod.waffoIndex !== undefined) {
      if (await processWaffoPayment(topupAmount, paymentMethod.waffoIndex)) {
        setConfirmDialogOpen(false)
      }
      return
    }

    const isPancake = isWaffoPancakePayment(paymentMethod.type)
    let success: boolean | 'quote_changed'
    if (isPancake) {
      if (
        !paymentMethod.pancakeMethod ||
        !quotedPayment ||
        paymentAmountCurrency !== rechargeCurrency
      ) {
        return
      }
      success = await processWaffoPancakePayment(
        topupAmount,
        rechargeCurrency,
        paymentMethod.pancakeMethod,
        quotedPayment
      )
    } else {
      success = await processPayment(
        topupAmount,
        paymentMethod.type,
        quotedPayment
      )
    }

    if (success === 'quote_changed') {
      await calculatePaymentAmount(
        topupAmount,
        paymentMethod.type,
        rechargeCurrency
      )
      return
    }
    if (success) {
      setConfirmDialogOpen(false)
      await fetchUser()
    }
  }

  // Handle Creem product selection
  const handleCreemProductSelect = (product: CreemProduct) => {
    setSelectedCreemProduct(product)
    setCreemDialogOpen(true)
  }

  // Handle Creem payment confirmation
  const handleCreemConfirm = async () => {
    if (!selectedCreemProduct) return

    const success = await processCreemPayment(selectedCreemProduct.productId)
    if (success) {
      setCreemDialogOpen(false)
      setSelectedCreemProduct(null)
      await fetchUser()
    }
  }

  // Get discount rate for current topup amount
  const getDiscountRate = useCallback(() => {
    return topupInfo?.discount?.[topupAmount] || DEFAULT_DISCOUNT_RATE
  }, [topupInfo, topupAmount])

  return (
    <>
      <Main className='overflow-y-auto'>
        <div className='mx-auto w-full max-w-[1120px] px-3.5 pt-4 pb-6 sm:px-4 sm:pt-6 sm:pb-9'>
          <header className='mb-3 flex flex-wrap items-center justify-between gap-2 sm:mb-4'>
            <div className='flex items-center gap-2 sm:gap-3'>
              <h1 className='text-[22px] leading-9 font-semibold tracking-tight sm:text-[26px]'>
                {t('Wallet')}
              </h1>
              <DisplayCurrencyMenu compact />
            </div>
            <div className='text-foreground/80 flex flex-wrap items-center gap-2 text-xs sm:gap-4 sm:text-[13px]'>
              <Button
                variant='ghost'
                size='sm'
                className='px-1 text-inherit'
                aria-haspopup='dialog'
                onClick={() => setBillingDialogOpen(true)}
              >
                <History className='max-sm:hidden' aria-hidden='true' />
                {t('Order History')}
              </Button>
              <span className='bg-border hidden h-3.5 w-px sm:block' />
              <Button
                variant='ghost'
                size='sm'
                className='px-1 text-inherit'
                aria-haspopup='dialog'
                onClick={() => setBillingDialogOpen(true)}
              >
                <ReceiptText className='max-sm:hidden' aria-hidden='true' />
                {t('Self-service invoicing')}
              </Button>
            </div>
          </header>
          <div className='flex flex-col gap-3.5 sm:gap-5'>
            <div className='space-y-2 sm:space-y-3'>
              <WalletStatsCard
                user={user}
                lifetimeCampaignBonusQuota={
                  affiliateSummary?.lifetime_campaign_bonus_quota
                }
                showCampaignBonus={
                  affiliateSummary?.campaign.enabled === true &&
                  affiliateSummary.campaign.ends_at >
                    Math.floor(Date.now() / 1000)
                }
                loading={userLoading}
              />

              <AffiliateRewardsCard
                summary={affiliateSummary}
                affiliateLink={affiliateLink}
                onManage={() => setAffiliateDialogOpen(true)}
                loading={affiliateLoading}
              />
            </div>
            <RechargeFormCard
              topupInfo={topupInfo}
              presetAmounts={presetAmounts}
              rechargeCurrency={rechargeCurrency}
              onRechargeCurrencyChange={(currency) => {
                if (currency === rechargeCurrency) return
                setSelectedCurrency(currency)
                if (!paymentMethod?.pancakeMethod || paymentMethod.usdOnly) {
                  setSelectedPaymentKey(undefined)
                }
              }}
              paymentMethods={rechargeMethods.methods}
              paymentMethod={paymentMethod}
              onPaymentMethodSelect={(method) =>
                setSelectedPaymentKey(rechargeMethodKey(method))
              }
              selectedPreset={
                enteredAmount === undefined
                  ? (presetAmounts.find(
                      (preset) => preset.value === topupAmount
                    )?.value ?? null)
                  : selectedPreset
              }
              onSelectPreset={handleSelectPreset}
              topupAmount={topupAmount}
              amountInput={amountInput}
              onTopupAmountChange={handleTopupAmountChange}
              paymentAmount={paymentAmount}
              paymentAmountCurrency={paymentAmountCurrency}
              calculating={calculating}
              onReviewPayment={handleReviewPayment}
              openingPayment={openingPayment}
              onRedeemed={fetchUser}
              loading={topupLoading}
              onCreemProductSelect={handleCreemProductSelect}
            />
            <SubscriptionPlansCard
              topupInfo={topupInfo}
              userQuota={user?.quota}
              onPurchaseSuccess={fetchUser}
            />
          </div>
        </div>
      </Main>

      <PaymentConfirmDialog
        open={confirmDialogOpen}
        onOpenChange={setConfirmDialogOpen}
        onConfirm={handlePaymentConfirm}
        topupAmount={topupAmount}
        paymentAmount={paymentAmount}
        paymentAmountCurrency={paymentAmountCurrency}
        paymentMethod={paymentMethod}
        rechargeCurrency={rechargeCurrency}
        quotedQuota={quotedPayment?.quota}
        calculating={calculating}
        processing={processing || pancakeProcessing || waffoProcessing}
        discountRate={getDiscountRate()}
      />

      <AffiliateCenterDialog
        open={affiliateDialogOpen}
        onOpenChange={setAffiliateDialogOpen}
        customerService={status?.customer_service?.trim()}
        summary={affiliateSummary}
        affiliateLink={affiliateLink}
        topUps={affiliateTopUps}
        topUpsTotal={affiliateTopUpsTotal}
        topUpQuery={affiliateTopUpQuery}
        onTopUpQueryChange={setAffiliateTopUpQuery}
        loading={affiliateDetailsLoading}
        transferring={affiliateTransferring}
        onTransfer={async (request) => {
          const response = await transferToBalance(request)
          if (response.success) await fetchUser()
          return response
        }}
      />

      <BillingHistoryDialog
        open={billingDialogOpen}
        onOpenChange={setBillingDialogOpen}
      />

      <CreemConfirmDialog
        open={creemDialogOpen}
        onOpenChange={setCreemDialogOpen}
        onConfirm={handleCreemConfirm}
        product={selectedCreemProduct}
        processing={creemProcessing}
      />
    </>
  )
}
