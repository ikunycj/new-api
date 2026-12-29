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
import { Gift, Loader2 } from 'lucide-react'
import { useEffect, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { Turnstile } from '@/components/turnstile'
import { Button } from '@/components/ui/button'
import { EmailBindDialog } from '@/features/profile/components/dialogs/email-bind-dialog'
import { api } from '@/lib/api'
import { useAuthStore } from '@/stores/auth-store'

import type { ApiResponse } from '../types'

type TrialStatus = {
  eligible: boolean
  submitted: boolean
  email_verified: boolean
  granted_at: number
  finished: boolean
}
type Challenge = {
  site_key: string
  challenge_id: string
  action: string
  expires_at: number
}
const endpoint = '/api/user/trial-quota'

export function TrialQuotaButton(props: {
  userId: number
  onRefresh: () => Promise<void>
}) {
  const { t } = useTranslation()
  const client = useQueryClient()
  const email = useAuthStore((s) => s.auth.user?.email)
  const [binding, setBinding] = useState(false)
  const [challenge, setChallenge] = useState<Challenge>()
  const queryKey = ['trial-quota', props.userId]
  const status = useQuery({
    queryKey,
    queryFn: async () => {
      const { data } = await api.get<ApiResponse<TrialStatus>>(endpoint)
      if (!data.success || !data.data) throw new Error(data.message)
      return data.data
    },
    refetchOnWindowFocus: true,
    refetchInterval: (q) =>
      q.state.data?.submitted && !q.state.data.finished ? 60000 : false,
  })
  const grantedAt = status.data?.granted_at
  const refresh = props.onRefresh
  const [initialGrant, setInitialGrant] = useState<number>()
  useEffect(() => {
    if (grantedAt === undefined) return
    if (initialGrant === 0 && grantedAt > 0) void refresh()
    setInitialGrant(grantedAt)
  }, [grantedAt, initialGrant, refresh])
  const start = useMutation({
    mutationFn: async () =>
      (await api.post<ApiResponse<Challenge>>(`${endpoint}/challenge`)).data,
    onSuccess: (result) => {
      if (result.success) setChallenge(result.data)
      else void status.refetch()
    },
  })
  const submit = useMutation({
    mutationFn: async (body: { challenge_id: string; token: string }) =>
      (
        await api.post<ApiResponse<{ created: boolean; granted: boolean }>>(
          `${endpoint}/claim`,
          body,
          { skipErrorHandler: true }
        )
      ).data,
    onSuccess: (result) => {
      if (!result.success || !result.data) {
        void status.refetch()
        return
      }
      if (result.data.created) {
        toast.success(t('Trial credit request submitted'))
      }
      client.setQueryData<TrialStatus>(
        queryKey,
        (old) => old && { ...old, submitted: true }
      )
      void status.refetch()
    },
    onError: async () => {
      const current = await status.refetch()
      if (current.data?.submitted) {
        toast.success(t('Trial credit request submitted'))
      } else toast.error(t('Request failed'))
    },
  })
  useEffect(() => {
    if (!challenge) return
    const timeout = window.setTimeout(
      () => {
        setChallenge(undefined)
        toast.error(t('Verification failed. Please try again.'))
      },
      challenge.expires_at * 1000 - Date.now()
    )
    return () => window.clearTimeout(timeout)
  }, [challenge, t])
  if (!status.data?.eligible || status.data.submitted) return null
  const busy = start.isPending || !!challenge || submit.isPending
  return (
    <>
      <Button
        data-trial=''
        size='sm'
        className='h-auto min-h-9 max-w-[55%] shrink-0 rounded-full px-3.5 py-2 whitespace-normal @max-2xl:ms-auto'
        disabled={busy}
        onClick={() => {
          if (!status.data.email_verified) setBinding(true)
          else start.mutate()
        }}
      >
        {busy ? (
          <Loader2 className='animate-spin' aria-hidden />
        ) : (
          <Gift aria-hidden />
        )}
        {t('Claim trial credit')}
      </Button>
      {binding && (
        <EmailBindDialog
          open
          onOpenChange={setBinding}
          initialEmail={email}
          onSuccess={() => {
            void status.refetch()
            start.mutate()
          }}
        />
      )}
      {challenge && (
        <Turnstile
          className='fixed top-1/2 left-1/2 z-50 -translate-x-1/2 -translate-y-1/2'
          action={challenge.action}
          cData={challenge.challenge_id}
          siteKey={challenge.site_key}
          onExpire={() => {
            setChallenge(undefined)
            toast.error(t('Verification failed. Please try again.'))
          }}
          onVerify={(token) => {
            setChallenge(undefined)
            submit.mutate({ challenge_id: challenge.challenge_id, token })
          }}
        />
      )}
    </>
  )
}
