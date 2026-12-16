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
import { ReceiptText } from 'lucide-react'
import { useState, useEffect, useCallback, useMemo } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { DisplayCurrencyMenu } from '@/components/display-currency-menu'
import { SectionPageLayout } from '@/components/layout'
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
  useRedemption,
  useCreemPayment,
  useWaffoPayment,
  useWaffoPancakePayment,
} from './hooks'
import { getRechargeMethods, isWaffoPancakePayment } from './lib'
import type {
  UserWalletData,
  PaymentMethod,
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
  const [selectedPaymentMethod, setSelectedPaymentMethod] =
    useState<PaymentMethod>()
  const [paymentLoading, setPaymentLoading] = useState<string | null>(null)
  const [confirmDialogOpen, setConfirmDialogOpen] = useState(false)
  const [affiliateDialogOpen, setAffiliateDialogOpen] = useState(false)
  const [affiliateTopUpQuery, setAffiliateTopUpQuery] =
    useState<AffiliateInviteeTopUpsQuery>({
      page: 1,
    })
  const [billingDialogOpen, setBillingDialogOpen] = useState(false)
  const [redemptionCode, setRedemptionCode] = useState('')
  const [creemDialogOpen, setCreemDialogOpen] = useState(false)
  const [selectedCreemProduct, setSelectedCreemProduct] =
    useState<CreemProduct | null>(null)
  const [showSubscriptionPanel, setShowSubscriptionPanel] = useState(true)

  const { status } = useStatus()
  const { topupInfo, presetAmounts, loading: topupLoading } = useTopupInfo()
  const rechargeMethods = useMemo(
    () => getRechargeMethods(topupInfo, rechargeCurrency),
    [topupInfo, rechargeCurrency]
  )
  const amountInput = enteredAmount ?? String(rechargeMethods.minAmount)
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
  const { redeeming, redeemCode } = useRedemption()
  const { processing: creemProcessing, processCreemPayment } = useCreemPayment()
  const { processWaffoPayment } = useWaffoPayment()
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

  const currentPaymentType = confirmDialogOpen
    ? selectedPaymentMethod?.type
    : rechargeMethods.quoteType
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

  // Handle payment method selection
  const handlePaymentMethodSelect = async (method: PaymentMethod) => {
    if (
      !Number.isSafeInteger(topupAmount) ||
      topupAmount < (method.min_topup || 1)
    ) {
      return
    }

    setSelectedPaymentMethod(method)
    setPaymentLoading(method.type)

    try {
      const quoted = await calculatePaymentAmount(
        topupAmount,
        method.type,
        rechargeCurrency
      )
      if (!quoted) {
        toast.error(t('Payment request failed'))
        return
      }
      setConfirmDialogOpen(true)
    } finally {
      setPaymentLoading(null)
    }
  }

  // Handle payment confirmation
  const handlePaymentConfirm = async () => {
    if (!selectedPaymentMethod || calculating || !paymentAmount) return

    const isPancake = isWaffoPancakePayment(selectedPaymentMethod.type)
    let success: boolean | 'quote_changed'
    if (isPancake) {
      if (!quotedPayment || paymentAmountCurrency !== rechargeCurrency) return
      success = await processWaffoPancakePayment(
        topupAmount,
        rechargeCurrency,
        quotedPayment
      )
    } else {
      success = await processPayment(
        topupAmount,
        selectedPaymentMethod.type,
        quotedPayment
      )
    }

    if (success === 'quote_changed') {
      await calculatePaymentAmount(
        topupAmount,
        selectedPaymentMethod.type,
        rechargeCurrency
      )
      return
    }
    if (success) {
      setConfirmDialogOpen(false)
      await fetchUser()
    }
  }

  // Handle redemption
  const handleRedeem = async () => {
    if (!redemptionCode) return

    const success = await redeemCode(redemptionCode)
    if (success) {
      setRedemptionCode('')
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

  const handleWaffoMethodSelect = async (_method: unknown, index: number) => {
    const loadingKey = `waffo-${index}`
    setPaymentLoading(loadingKey)

    try {
      await processWaffoPayment(topupAmount, index)
    } finally {
      setPaymentLoading(null)
    }
  }

  // Get discount rate for current topup amount
  const getDiscountRate = useCallback(() => {
    return topupInfo?.discount?.[topupAmount] || DEFAULT_DISCOUNT_RATE
  }, [topupInfo, topupAmount])

  const handleSubscriptionAvailabilityChange = useCallback(
    (available: boolean) => {
      setShowSubscriptionPanel(available)
    },
    []
  )

  return (
    <>
      <SectionPageLayout>
        <SectionPageLayout.Title
          action={
            <div className='flex min-w-0 flex-1 flex-wrap items-center gap-2'>
              <DisplayCurrencyMenu />
              <Button
                size='xs'
                variant='ghost'
                className='bg-primary/10 text-primary hover:bg-primary/15 hover:text-primary'
                aria-haspopup='dialog'
                onClick={() => setBillingDialogOpen(true)}
              >
                <ReceiptText aria-hidden='true' />
                {t('Self-service invoicing')}
              </Button>
            </div>
          }
        >
          {t('Wallet')}
        </SectionPageLayout.Title>
        <SectionPageLayout.Content>
          <div className='mx-auto flex w-full max-w-7xl flex-col gap-4 sm:gap-5'>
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

            <div
              className={
                showSubscriptionPanel
                  ? 'grid gap-4 xl:grid-cols-[minmax(0,1.05fr)_minmax(360px,0.95fr)] xl:items-start'
                  : 'grid gap-4'
              }
            >
              <div id='wallet-add-funds' className='scroll-mt-4'>
                <RechargeFormCard
                  topupInfo={topupInfo}
                  presetAmounts={presetAmounts}
                  rechargeCurrency={rechargeCurrency}
                  onRechargeCurrencyChange={(currency) => {
                    setEnteredAmount(amountInput)
                    setSelectedCurrency(currency)
                  }}
                  minTopup={rechargeMethods.minAmount}
                  paymentMethods={rechargeMethods.payMethods}
                  selectedPreset={selectedPreset}
                  onSelectPreset={handleSelectPreset}
                  topupAmount={topupAmount}
                  amountInput={amountInput}
                  onTopupAmountChange={handleTopupAmountChange}
                  paymentAmount={paymentAmount}
                  paymentAmountCurrency={paymentAmountCurrency}
                  calculating={calculating}
                  onPaymentMethodSelect={handlePaymentMethodSelect}
                  paymentLoading={paymentLoading}
                  redemptionCode={redemptionCode}
                  onRedemptionCodeChange={setRedemptionCode}
                  onRedeem={handleRedeem}
                  redeeming={redeeming}
                  topupLink={topupInfo?.topup_link}
                  loading={topupLoading}
                  onOpenBilling={() => setBillingDialogOpen(true)}
                  creemProducts={topupInfo?.creem_products}
                  enableCreemTopup={topupInfo?.enable_creem_topup}
                  onCreemProductSelect={handleCreemProductSelect}
                  enableWaffoTopup={topupInfo?.enable_waffo_topup}
                  waffoPayMethods={rechargeMethods.waffoMethods}
                  waffoMinTopup={topupInfo?.waffo_min_topup}
                  onWaffoMethodSelect={handleWaffoMethodSelect}
                  enableWaffoPancakeTopup={
                    topupInfo?.enable_waffo_pancake_topup
                  }
                />
              </div>

              <SubscriptionPlansCard
                topupInfo={topupInfo}
                onAvailabilityChange={handleSubscriptionAvailabilityChange}
                userQuota={user?.quota}
                onPurchaseSuccess={fetchUser}
              />
            </div>
          </div>
        </SectionPageLayout.Content>
      </SectionPageLayout>

      <PaymentConfirmDialog
        open={confirmDialogOpen}
        onOpenChange={setConfirmDialogOpen}
        onConfirm={handlePaymentConfirm}
        topupAmount={topupAmount}
        paymentAmount={paymentAmount}
        paymentAmountCurrency={paymentAmountCurrency}
        paymentMethod={selectedPaymentMethod}
        rechargeCurrency={rechargeCurrency}
        quotedQuota={quotedPayment?.quota}
        calculating={calculating}
        processing={processing || pancakeProcessing}
        discountRate={getDiscountRate()}
      />

      <AffiliateCenterDialog
        open={affiliateDialogOpen}
        onOpenChange={setAffiliateDialogOpen}
        customerService={status?.customer_service?.trim()}
        summary={affiliateSummary}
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
