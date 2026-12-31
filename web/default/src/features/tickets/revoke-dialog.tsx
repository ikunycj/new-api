/*
Copyright (C) 2023-2026 QuantumNous

This program is free software: you can redistribute it and/or modify
it under the terms of the GNU Affero General Public License as published by
the Free Software Foundation, either version 3 of the License, or (at your
option) any later version.
*/
import { useMutation } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { Dialog } from '@/components/dialog'
import { Button } from '@/components/ui/button'
import { formatQuotaWithCurrency } from '@/lib/currency'

import { revokeTicket, type Ticket } from './api'

export function RevokeDialog(props: {
  ticket: Ticket
  close: () => void
  onComplete: () => void
}) {
  const { t } = useTranslation()
  const ticket = props.ticket
  const mutation = useMutation({
    mutationFn: () => revokeTicket(ticket),
    onSuccess: () => {
      props.onComplete()
      props.close()
      toast.success(t('Operation successful'))
    },
  })
  const description =
    ticket.type === 'trial_quota'
      ? t(
          'Revoke this approval and return the request to pending. The granted credit will be deducted from the user balance.'
        )
      : t(
          'Revoke this approval, restore the prior role and domain, and return the application to pending.'
        )

  return (
    <Dialog
      open
      title={`${t('Revoke approval')} #${ticket.id}`}
      contentClassName='sm:max-w-md'
      description={description}
      onOpenChange={(open) => {
        if (!open && !mutation.isPending) props.close()
      }}
      footer={
        <>
          <Button
            variant='outline'
            disabled={mutation.isPending}
            onClick={props.close}
          >
            {t('Cancel')}
          </Button>
          <Button
            variant='destructive'
            disabled={mutation.isPending}
            onClick={() => mutation.mutate()}
          >
            {mutation.isPending ? t('Processing...') : t('Revoke approval')}
          </Button>
        </>
      }
    >
      <dl className='grid grid-cols-[auto_minmax(0,1fr)] gap-x-4 gap-y-2 text-sm'>
        <dt className='text-muted-foreground'>{t('Applicant')}</dt>
        <dd className='text-end wrap-anywhere'>
          {ticket.username} #{ticket.user_id}
        </dd>
        {ticket.type === 'trial_quota' ? (
          <>
            <dt className='text-muted-foreground'>{t('Trial credit')}</dt>
            <dd className='text-end font-medium'>
              {formatQuotaWithCurrency(ticket.details.amount)}
            </dd>
          </>
        ) : (
          <>
            <dt className='text-muted-foreground'>{t('Approved subdomain')}</dt>
            <dd className='text-end wrap-anywhere'>
              {ticket.details.approved_domain}
            </dd>
            <dt className='text-muted-foreground'>{t('Previous domain')}</dt>
            <dd className='text-end wrap-anywhere'>
              {ticket.details.previous_domain || '–'}
            </dd>
          </>
        )}
      </dl>
      {mutation.error instanceof Error && (
        <p className='text-destructive text-sm' role='alert'>
          {mutation.error.message}
        </p>
      )}
    </Dialog>
  )
}
