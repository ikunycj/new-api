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
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { CircleQuestionMark } from 'lucide-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { Dialog } from '@/components/dialog'
import { Button } from '@/components/ui/button'
import {
  Tooltip,
  TooltipContent,
  TooltipTrigger,
} from '@/components/ui/tooltip'
import {
  checkAgentSubdomain,
  getAgentApplication,
  submitAgentApplication,
  type AgentApplicationState,
} from '@/features/tickets/api'
import { SubdomainInput } from '@/features/tickets/subdomain-input'
import { useDebounce } from '@/hooks/use-debounce'
import { useAuthStore } from '@/stores/auth-store'

export function AgentApplication() {
  const { t } = useTranslation()
  const [open, setOpen] = useState(false)
  const benefits = t(
    'Agents can earn a higher cashback rate and customize their subdomain, UI, system name, and logo.'
  )
  return (
    <>
      <Tooltip>
        <TooltipTrigger
          aria-description={benefits}
          aria-haspopup='dialog'
          onClick={() => setOpen(true)}
          render={
            <Button
              variant='link'
              size='sm'
              className='h-8 px-0 text-xs @2xl:text-[13px]'
            />
          }
        >
          {t('Apply to become an agent')}
          <CircleQuestionMark aria-hidden />
        </TooltipTrigger>
        <TooltipContent
          role='tooltip'
          className='max-w-72 leading-5 text-balance'
        >
          {benefits}
        </TooltipContent>
      </Tooltip>
      {open && (
        <ApplicationDialog benefits={benefits} close={() => setOpen(false)} />
      )}
    </>
  )
}

function ApplicationDialog({
  benefits,
  close,
}: {
  benefits: string
  close: () => void
}) {
  const { t } = useTranslation()
  const client = useQueryClient()
  const userID = useAuthStore((s) => s.auth.user?.id)
  const queryKey = ['agent-application', userID]
  const state = useQuery({
    queryKey,
    queryFn: getAgentApplication,
    gcTime: 0,
    retry: false,
  })
  const account = state.data
  const latest = account?.application
  const canApply = !!account && latest?.status !== 'pending'
  const currentLabel = account?.domain.split('.')[0] ?? ''
  const [draft, setDraft] = useState<string>()
  const value = draft ?? currentLabel
  const label = value.trim()
  const changed = !!label && label !== currentLabel
  const debounced = useDebounce(label, 350)
  const checking = changed && debounced === label && canApply
  const check = useQuery({
    queryKey: ['agent-subdomain', userID, debounced],
    queryFn: () => checkAgentSubdomain(debounced),
    enabled: checking,
    retry: false,
    gcTime: 0,
  })
  const submit = useMutation({
    mutationFn: submitAgentApplication,
    onSuccess: (application) => {
      client.setQueryData<AgentApplicationState>(
        queryKey,
        (current) => current && { ...current, application }
      )
      void client.invalidateQueries({ queryKey: ['tickets'] })
      close()
      toast.success(t('Application submitted. Please wait for admin review.'))
    },
    onError: () => {
      void state.refetch()
      void check.refetch()
    },
  })
  const ready =
    checking &&
    !check.isFetching &&
    check.isSuccess &&
    check.data &&
    !submit.isPending
  const waiting = changed && (!checking || check.isFetching)
  const error = check.error || submit.error
  return (
    <Dialog
      open
      title={
        account?.domain
          ? t('Request a subdomain change')
          : t('Apply to become an agent')
      }
      description={benefits}
      contentClassName='sm:max-w-md'
      onOpenChange={(open) => {
        if (!open && !submit.isPending) close()
      }}
      footer={
        <>
          <Button variant='outline' disabled={submit.isPending} onClick={close}>
            {canApply ? t('Cancel') : t('Close')}
          </Button>
          {canApply && (
            <Button type='submit' form='agent-application' disabled={!ready}>
              {submit.isPending ? t('Submitting...') : t('Submit application')}
            </Button>
          )}
        </>
      }
    >
      <div className='space-y-3 text-sm wrap-anywhere'>
        {state.isPending && t('Loading...')}
        {state.isError && (
          <Button variant='outline' onClick={() => state.refetch()}>
            {t('Retry')}
          </Button>
        )}
        {account?.domain && (
          <p>
            {t('Current domain')} · {account.domain}
          </p>
        )}
        {account && latest?.status === 'pending' && (
          <div role='status' className='space-y-1'>
            <p className='font-medium'>
              {t('Pending approval')} · #{latest.id}
            </p>
            <p>
              {t('Requested subdomain')} · {latest.subdomain}
              {account.domain_suffix && `.${account.domain_suffix}`}
            </p>
          </div>
        )}
        {canApply && (
          <form
            id='agent-application'
            className='space-y-2'
            onSubmit={(e) => {
              e.preventDefault()
              if (ready) submit.mutate(label)
            }}
          >
            {latest?.status === 'rejected' && (
              <p className='text-destructive mb-4'>
                {t('Rejection reason')} · {latest.reason}
              </p>
            )}
            <SubdomainInput
              label={t('Subdomain')}
              value={value}
              suffix={account.domain_suffix}
              disabled={submit.isPending}
              onChange={(next) => {
                setDraft(next)
                submit.reset()
              }}
            />
            <div
              role='status'
              className='text-muted-foreground min-h-5 text-xs'
            >
              {!changed &&
                currentLabel &&
                t('Enter a different subdomain to request a change.')}
              {!changed &&
                !currentLabel &&
                t('An administrator may adjust the subdomain before approval.')}
              {waiting && t('Checking name...')}
              {checking && !waiting && error && (
                <span className='text-destructive'>
                  {error.message || t('Request failed')}
                </span>
              )}
              {!waiting && !error && checking && check.data && (
                <span className='text-success'>
                  {t('Available')} · {label}
                  {account.domain_suffix && `.${account.domain_suffix}`}
                </span>
              )}
            </div>
          </form>
        )}
      </div>
    </Dialog>
  )
}
