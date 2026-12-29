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
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'

import { Dialog } from '@/components/dialog'
import { Button } from '@/components/ui/button'
import { Textarea } from '@/components/ui/textarea'
import { formatQuotaWithCurrency } from '@/lib/currency'

import { reviewTickets, type Decision, type Ticket } from './api'

export function ReviewDialog(props: {
  tickets: Ticket[]
  decision: Decision
  close: () => void
  onComplete: () => void
}) {
  const { t } = useTranslation()
  const client = useQueryClient()
  const [reason, setReason] = useState('')
  const review = useMutation({
    mutationFn: () =>
      reviewTickets(props.tickets, props.decision, reason.trim()),
    onSuccess: () => {
      props.onComplete()
      void client.invalidateQueries({ queryKey: ['tickets'] })
    },
  })
  const reject = props.decision === 'rejected'
  const title = reject ? t('Reject request') : t('Approve request')
  return (
    <Dialog
      open
      onOpenChange={(open) => {
        if (!open && !review.isPending) props.close()
      }}
      title={title}
      description={t('{{n}} selected, total {{amount}}', {
        n: props.tickets.length,
        amount: formatQuotaWithCurrency(
          props.tickets.reduce((sum, row) => sum + row.amount, 0)
        ),
      })}
      footer={
        <>
          <Button
            variant='outline'
            disabled={review.isPending}
            onClick={props.close}
          >
            {review.data ? t('Close') : t('Cancel')}
          </Button>
          {!review.data && (
            <Button
              variant={reject ? 'destructive' : 'default'}
              disabled={review.isPending || (reject && !reason.trim())}
              onClick={() => review.mutate()}
            >
              {review.isPending ? t('Processing...') : t('Confirm')}
            </Button>
          )}
        </>
      }
    >
      <ul className='max-h-64 overflow-auto text-sm'>
        {props.tickets.map((ticket, i) => {
          const result = review.data?.[i]
          return (
            <li key={ticket.id} className='flex justify-between gap-3 py-1.5'>
              <span>
                #{ticket.id} · {ticket.username}
              </span>
              {!result && formatQuotaWithCurrency(ticket.amount)}
              {result?.success && (
                <span className='text-success'>
                  {reject ? t('Request rejected') : t('Request approved')}
                </span>
              )}
              {result && !result.success && (
                <span className='text-destructive'>
                  {result.message || t('Request failed')}
                </span>
              )}
            </li>
          )
        })}
      </ul>
      {reject && !review.data && (
        <label className='mt-3 block text-sm'>
          {t('Rejection reason')}
          <Textarea
            className='mt-2'
            maxLength={500}
            required
            disabled={review.isPending}
            value={reason}
            onChange={(e) => setReason(e.target.value)}
          />
        </label>
      )}
    </Dialog>
  )
}
