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
import i18next from 'i18next'
import { useState, useCallback, useRef } from 'react'
import { toast } from 'sonner'

import {
  calculateAmount,
  calculateStripeAmount,
  calculateWaffoAmount,
  calculateWaffoPancakeAmount,
  requestPayment,
  requestStripePayment,
  isApiSuccess,
} from '../api'
import { PAYMENT_TYPES } from '../constants'
import {
  isStripePayment,
  isWaffoPancakePayment,
  type RechargeMethod,
  submitPaymentForm,
} from '../lib'
import type {
  PaymentFee,
  TopupQuoteResponse,
  WaffoPancakeCurrency,
} from '../types'

type QuotedPayment = { amount: string; quota: number }

type PaymentQuote = {
  amount?: number
  currency?: string
  paymentFee?: PaymentFee
  quotedPayment?: QuotedPayment
}

// ============================================================================
// Payment Hook
// ============================================================================

export function usePayment() {
  const [paymentQuote, setPaymentQuote] = useState<PaymentQuote>({})
  const [calculating, setCalculating] = useState(false)
  const [processing, setProcessing] = useState(false)
  const latestQuote = useRef(0)

  // Calculate payment amount
  const calculatePaymentAmount = useCallback(
    async (
      topupAmount: number,
      method: RechargeMethod | undefined,
      currency: WaffoPancakeCurrency,
      waffoCurrency?: string
    ) => {
      const quote = ++latestQuote.current
      let calculatedQuote: PaymentQuote = {}
      try {
        if (!method || !Number.isSafeInteger(topupAmount) || topupAmount <= 0) {
          return false
        }
        setCalculating(true)

        const isStripe = isStripePayment(method.type)
        const isPancake = isWaffoPancakePayment(method.type)
        const isWaffo = method.type === PAYMENT_TYPES.WAFFO
        let response: TopupQuoteResponse
        let paymentCurrency: string | undefined
        if (isStripe) {
          response = await calculateStripeAmount({ amount: topupAmount })
          // The configured Stripe Price determines the actual currency.
        } else if (isWaffo) {
          response = await calculateWaffoAmount({ amount: topupAmount })
          paymentCurrency = waffoCurrency
        } else if (isPancake) {
          if (!method.pancakeMethod) return false
          response = await calculateWaffoPancakeAmount({
            amount: topupAmount,
            currency,
            payment_method: method.pancakeMethod,
            face_value: true,
          })
          paymentCurrency = currency
        } else {
          response = await calculateAmount({
            amount: topupAmount,
            face_value: true,
          })
          paymentCurrency = 'CNY'
        }

        const needsQuote = !isStripe && !isWaffo
        const amount = Number(response.data)
        if (
          isApiSuccess(response) &&
          response.data &&
          Number.isFinite(amount) &&
          amount > 0 &&
          (!needsQuote ||
            (response.currency === paymentCurrency &&
              response.quota &&
              response.quota > 0))
        ) {
          calculatedQuote = {
            amount,
            currency: paymentCurrency,
            paymentFee: response.payment_fee,
            quotedPayment:
              needsQuote && response.quota
                ? { amount: response.data, quota: response.quota }
                : undefined,
          }
        }

        return (
          quote === latestQuote.current && calculatedQuote.amount !== undefined
        )
      } catch {
        return false
      } finally {
        if (quote === latestQuote.current) {
          setPaymentQuote(calculatedQuote)
          setCalculating(false)
        }
      }
    },
    []
  )

  // Process payment
  const processPayment = useCallback(
    async (topupAmount: number, paymentType: string, quote?: QuotedPayment) => {
      try {
        setProcessing(true)

        const isStripe = isStripePayment(paymentType)
        const response = isStripe
          ? await requestStripePayment({
              amount: topupAmount,
              payment_method: 'stripe',
            })
          : await requestPayment({
              amount: topupAmount,
              payment_method: paymentType,
              face_value: true,
              quoted_amount: quote?.amount,
              quoted_quota: quote?.quota,
            })

        if (!isApiSuccess(response)) {
          if (response.data === 'quote_changed') {
            toast.error(
              i18next.t(
                'The payment quote changed. Review the updated amount and try again.'
              )
            )
            return 'quote_changed'
          }
          if (response.data === 'wallet_quota_limit') {
            toast.error(
              i18next.t(
                'This top-up would exceed your wallet balance limit. Choose a smaller amount.'
              )
            )
            return false
          }
          toast.error(
            typeof response.data === 'string'
              ? response.data
              : response.message || i18next.t('Payment request failed')
          )
          return false
        }

        // Handle Stripe payment
        if (
          isStripe &&
          typeof response.data === 'object' &&
          typeof response.data?.pay_link === 'string'
        ) {
          window.open(response.data.pay_link, '_blank')
          toast.success(i18next.t('Redirecting to payment page...'))
          return true
        }

        // Handle non-Stripe payment
        if (!isStripe && response.data && typeof response.data === 'object') {
          const url = (response as unknown as { url?: string }).url
          if (url) {
            submitPaymentForm(url, response.data)
            toast.success(i18next.t('Redirecting to payment page...'))
            return true
          }
        }

        return false
      } catch {
        toast.error(i18next.t('Payment request failed'))
        return false
      } finally {
        setProcessing(false)
      }
    },
    []
  )

  return {
    ...paymentQuote,
    calculating,
    processing,
    calculatePaymentAmount,
    processPayment,
  }
}
