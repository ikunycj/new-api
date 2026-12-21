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
import { ArrowUpRight, LoaderCircle } from 'lucide-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'

import { CopyButton } from '@/components/copy-button'
import { StatusBadge } from '@/components/status-badge'
import { Button } from '@/components/ui/button'
import { formatCurrencyFromUSD, formatQuotaWithCurrency } from '@/lib/currency'
import { cn } from '@/lib/utils'

import { getOrderInvoice } from '../../api'
import {
  getPaymentMethodName,
  getStatusConfig,
  formatTimestamp,
} from '../../lib/billing'
import { formatCurrency } from '../../lib/format'
import { getPaymentIcon } from '../../lib/ui'
import type { TopupRecord } from '../../types'

interface BillingHistoryRowProps {
  record: TopupRecord
  isAdmin: boolean
  onComplete: (tradeNo: string) => void
}

const quotaOptions = { digitsLarge: 2, digitsSmall: 2, abbreviate: false }

export function BillingHistoryRow(props: BillingHistoryRowProps) {
  const { t } = useTranslation()
  const [opening, setOpening] = useState(false)
  const [invoiceError, setInvoiceError] = useState('')
  const order = props.record
  const status = getStatusConfig(order.status)
  const tradeNo = order.trade_no
  const hasQuota =
    (order.credited_quota != null &&
      (order.status === 'success' || order.credited_quota > 0)) ||
    order.payment_method === 'creem'
  const amount = hasQuota
    ? formatQuotaWithCurrency(
        order.credited_quota ?? order.amount,
        quotaOptions
      )
    : formatCurrencyFromUSD(order.amount, quotaOptions)
  const canComplete = props.isAdmin && order.status === 'pending'

  async function openInvoice() {
    // Open during the click so browsers don't block the tab after the request.
    setInvoiceError('')
    const tab = window.open('about:blank', '_blank')
    if (!tab) {
      setInvoiceError(t('Please allow pop-ups to view the invoice.'))
      return
    }
    tab.opener = null
    setOpening(true)
    try {
      const response = await getOrderInvoice(order.id)
      if (!response.success || !response.data?.url) {
        tab.close()
        setInvoiceError(
          (!response.success && response.message) ||
            t('Unable to open the invoice. Please try again.')
        )
        return
      }
      tab.location.replace(response.data.url)
    } catch {
      tab.close()
      setInvoiceError(t('Unable to open the invoice. Please try again.'))
    } finally {
      setOpening(false)
    }
  }

  return (
    <tr className='border-border hover:bg-muted/30 border-b last:border-0 max-lg:grid max-lg:grid-cols-[minmax(0,1fr)_auto] max-lg:items-center max-lg:gap-x-2 max-lg:gap-y-2 max-lg:py-4'>
      <td className='min-w-0 max-lg:col-start-1 max-lg:row-span-2 lg:py-4 lg:pl-4'>
        <div className='font-medium tabular-nums'>
          {formatTimestamp(order.create_time)}
        </div>
        <div className='text-muted-foreground mt-0.5 flex min-w-0 items-center gap-1'>
          <code className='truncate text-xs' title={tradeNo}>
            {tradeNo.length > 22
              ? `${tradeNo.slice(0, 13)}…${tradeNo.slice(-6)}`
              : tradeNo}
          </code>
          <CopyButton
            value={tradeNo}
            className='size-6'
            iconClassName='size-3.5'
            tooltip={t('Copy order number')}
          />
        </div>
        {props.isAdmin && (
          <StatusBadge
            className='mt-1 text-xs'
            label={`${t('User ID')}: ${order.user_id}`}
            copyText={String(order.user_id)}
          />
        )}
      </td>
      <td className='min-w-0 max-lg:col-start-1 max-lg:row-start-3'>
        <div className='flex items-center gap-2 text-[13px] font-medium'>
          <span
            className='bg-card inline-flex size-6 shrink-0 items-center justify-center rounded-md border'
            aria-hidden='true'
          >
            {getPaymentIcon(order.payment_method, 'size-3.5')}
          </span>
          <span className='wrap-anywhere'>
            {getPaymentMethodName(order.payment_method, t)}
          </span>
        </div>
      </td>
      <td className='text-muted-foreground text-right tabular-nums max-lg:col-start-1 max-lg:row-start-4 max-lg:text-left max-lg:text-xs'>
        <span className='lg:hidden'>{t('Top-up amount')} </span>
        {amount}
      </td>
      <td className='text-right text-[15px] font-semibold tabular-nums max-lg:col-start-2 max-lg:row-start-1'>
        {formatCurrency(order.money, order.payment_currency, 'narrowSymbol')}
      </td>
      <td className='text-center max-lg:col-start-2 max-lg:row-start-2 max-lg:text-right'>
        <StatusBadge
          label={t(status.label)}
          variant={status.variant}
          className={cn(
            'h-6 gap-1.5 rounded-md px-2 text-xs [&>span:first-child]:bg-current',
            {
              'bg-emerald-500/10 text-emerald-700 dark:text-emerald-300':
                status.variant === 'success',
              'bg-amber-500/15 text-amber-800 dark:text-amber-300':
                status.variant === 'warning',
              'bg-destructive/10': status.variant === 'danger',
              'bg-muted': status.variant === 'neutral',
            }
          )}
          showDot
          copyable={false}
        />
      </td>
      <td className='text-right max-lg:col-start-2 max-lg:row-span-2 max-lg:row-start-3 lg:pr-4'>
        {order.can_view_invoice && (
          <Button
            size='sm'
            variant='ghost'
            className='bg-primary/10 text-primary hover:bg-primary/15 hover:text-primary h-9 gap-1.5 lg:h-8'
            onClick={openInvoice}
            disabled={opening}
            aria-busy={opening}
          >
            {t('View invoice')}
            {opening ? (
              <LoaderCircle className='animate-spin' aria-hidden='true' />
            ) : (
              <ArrowUpRight aria-hidden='true' />
            )}
          </Button>
        )}
        {invoiceError && (
          <p
            role='alert'
            className='text-destructive mt-1 ml-auto max-w-32 text-xs text-pretty'
          >
            {invoiceError}
          </p>
        )}
        {canComplete && (
          <Button
            size='sm'
            variant='outline'
            onClick={() => props.onComplete(tradeNo)}
          >
            {t('Complete Order')}
          </Button>
        )}
        {!order.can_view_invoice && !canComplete && (
          <span className='text-muted-foreground max-lg:hidden'>–</span>
        )}
      </td>
    </tr>
  )
}
