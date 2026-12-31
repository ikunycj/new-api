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
import { toast } from 'sonner'

import { Dialog } from '@/components/dialog'
import { Button } from '@/components/ui/button'
import { Textarea } from '@/components/ui/textarea'
import { formatQuotaWithCurrency } from '@/lib/currency'

import { reviewTickets, type Decision, type Ticket } from './api'
import { SubdomainInput } from './subdomain-input'

export function ReviewDialog(props: {
  tickets: Ticket[]
  decision: Decision
  suffix: string
  close: () => void
  onComplete: () => void
}) {
  const { t } = useTranslation()
  const client = useQueryClient()
  const [reason, setReason] = useState('')
  const first = props.tickets[0]
  const agent = first.type === 'agent_application' ? first : null
  const [subdomain, setSubdomain] = useState(agent?.details.subdomain ?? '')
  const reject = props.decision === 'rejected'
  const editDomain = !!agent && !reject
  const previousDomain = agent?.details.previous_domain
  const review = useMutation({
    mutationFn: () =>
      reviewTickets(
        props.tickets,
        props.decision,
        reason.trim(),
        editDomain ? subdomain.trim() : undefined
      ),
    onSuccess: (results) => {
      if (!results.some((result) => result.success)) {
        void client.invalidateQueries({ queryKey: ['tickets'] })
        return
      }
      props.onComplete()
      if (agent && !reject) {
        props.close()
        toast.success(t('Request approved'))
      }
    },
  })
  const finished = review.data && (!agent || review.data[0].success)
  const title = reject ? t('Reject request') : t('Approve request')
  return (
    <Dialog
      open
      onOpenChange={(open) => {
        if (!open && !review.isPending) props.close()
      }}
      title={title}
      contentClassName={agent ? 'sm:max-w-md' : undefined}
      description={
        agent
          ? t('Agent application')
          : t('{{n}} selected, total {{amount}}', {
              n: props.tickets.length,
              amount: formatQuotaWithCurrency(
                props.tickets.reduce(
                  (sum, row) =>
                    row.type === 'trial_quota' ? sum + row.details.amount : sum,
                  0
                )
              ),
            })
      }
      footer={
        <>
          <Button
            variant='outline'
            disabled={review.isPending}
            onClick={props.close}
          >
            {finished ? t('Close') : t('Cancel')}
          </Button>
          {!finished && (
            <Button
              variant={reject ? 'destructive' : 'default'}
              disabled={
                review.isPending ||
                (reject && !reason.trim()) ||
                (editDomain &&
                  (!subdomain.trim() ||
                    subdomain.trim() === previousDomain?.split('.')[0]))
              }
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
              {!result &&
                ticket.type === 'trial_quota' &&
                formatQuotaWithCurrency(ticket.details.amount)}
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
      {agent && (
        <div className='space-y-3 text-sm wrap-anywhere'>
          {previousDomain && (
            <p className='text-muted-foreground'>
              {t('Previous domain')} · {previousDomain}
            </p>
          )}
          <p className='text-muted-foreground'>
            {t('Requested subdomain')} · {agent.details.subdomain}
          </p>
          {editDomain && (
            <SubdomainInput
              label={t('Approved subdomain')}
              suffix={props.suffix}
              value={subdomain}
              disabled={review.isPending || !!finished}
              onChange={(next) => {
                setSubdomain(next)
                review.reset()
              }}
            />
          )}
        </div>
      )}
      {reject && !finished && (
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
