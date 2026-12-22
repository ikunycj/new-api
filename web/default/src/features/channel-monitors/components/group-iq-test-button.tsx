/*
Copyright (C) 2023-2026 QuantumNous

This program is free software: you can redistribute it and/or modify
it under the terms of the GNU Affero General Public License as published by
the Free Software Foundation, either version 3 of the License, or
(at your option) any later version.

This program is distributed in the hope that it will be useful,
but WITHOUT ANY WARRANTY; without even the implied warranty of
MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the
GNU Affero General Public License for more details.

You should have received a copy of the GNU Affero General Public License
along with this program. If not, see <https://www.gnu.org/licenses/>.

For commercial licensing, please contact support@quantumnous.com
*/
import { BirdIcon, FingerPrintIcon } from '@hugeicons/core-free-icons'
import { HugeiconsIcon } from '@hugeicons/react'
import {
  useMutation,
  useMutationState,
  useQueryClient,
} from '@tanstack/react-query'
import { BrainCircuit, ChevronDown } from 'lucide-react'
import { useEffect, useState, type ComponentProps } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { Button } from '@/components/ui/button'
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu'
import { Spinner } from '@/components/ui/spinner'
import { useAuthStore } from '@/stores/auth-store'

import { GroupStatusTestCooldownError, runGroupIQTest } from '../api'
import {
  getGroupTestKey,
  getGroupIQTestKey,
} from '../hooks/use-group-test-result'
import { savePersonalGroupIQResult } from '../hooks/use-personal-group-iq-result'
import type {
  GroupIQTestEngine,
  GroupIQTestResponse,
  GroupStatusMonitor,
} from '../types'
import { GroupTestModelDialog } from './group-test-model-dialog'

const nowSeconds = () => Math.floor(Date.now() / 1000)

type GroupIQTestButtonProps = Pick<
  ComponentProps<typeof Button>,
  'className' | 'size'
> & {
  monitor: GroupStatusMonitor
}

export function GroupIQTestButton(props: GroupIQTestButtonProps) {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const userId = useAuthStore((state) => state.auth.user?.id)
  const { monitor } = props
  const mutationKey = getGroupIQTestKey(monitor.id)
  const sharedMutationKey = getGroupTestKey(monitor.id)
  const [now, setNow] = useState(nowSeconds)
  const [engine, setEngine] = useState<GroupIQTestEngine | null>(null)
  const testMutation = useMutation({
    mutationKey,
    mutationFn: (input: {
      userId: number
      monitorId: number
      engine: GroupIQTestEngine
      testModel?: string
    }) => runGroupIQTest(input.monitorId, input.engine, input.testModel),
    onSuccess: async (response, input) => {
      try {
        savePersonalGroupIQResult(
          queryClient,
          input.userId,
          input.monitorId,
          response.result
        )
      } catch {
        toast.warning(t('Could not save the IQ test result in this browser'))
      }
      await queryClient.invalidateQueries({
        queryKey: ['group-status', input.userId],
        exact: true,
      })
      if (response.result.status === 'success') {
        toast.success(t('IQ test completed: {{count}} succeeded', { count: 1 }))
      } else if (response.result.status === 'inconclusive') {
        toast.message(t('Not scored'))
      } else {
        toast.error(response.result.error_message || t('Failed'))
      }
    },
    onError: (error) => {
      if (error instanceof GroupStatusTestCooldownError) {
        toast.error(
          t('Test again in {{seconds}}s', {
            seconds: Math.max(1, error.nextTestAt - nowSeconds()),
          })
        )
      } else {
        toast.error(error.message || t('Operation failed'))
      }
    },
  })
  const tests = useMutationState({
    filters: { mutationKey: sharedMutationKey, exact: false },
    select: (mutation) => {
      const error = mutation.state.error
      const response = mutation.state.data as GroupIQTestResponse | undefined
      return {
        pending: mutation.state.status === 'pending',
        isIQTest: mutation.options.mutationKey?.includes('iq') ?? false,
        nextTestAt:
          error instanceof GroupStatusTestCooldownError
            ? error.nextTestAt
            : (response?.next_test_at ?? 0),
      }
    },
  })
  const isPending = tests.some((test) => test.pending)
  const isIQPending = tests.some((test) => test.pending && test.isIQTest)
  const nextTestAt = Math.max(
    monitor.user_test_available_at ?? 0,
    ...tests.map((test) => test.nextTestAt)
  )
  const retrySeconds = Math.max(0, nextTestAt - Math.max(now, nowSeconds()))

  useEffect(() => {
    if (!retrySeconds) return
    const timer = window.setTimeout(() => setNow(nowSeconds()), 1000)
    return () => window.clearTimeout(timer)
  }, [now, retrySeconds])

  const disabled =
    userId == null || !monitor.can_test || isPending || retrySeconds > 0
  const run = (testModel?: string) => {
    if (!engine || disabled) return
    if (
      queryClient.isMutating({ mutationKey: sharedMutationKey, exact: false })
    ) {
      return
    }
    testMutation.mutate({ userId, monitorId: monitor.id, engine, testModel })
  }

  return (
    <>
      <DropdownMenu>
        <DropdownMenuTrigger
          render={
            <Button
              type='button'
              variant='outline'
              size={props.size}
              className={props.className}
              disabled={disabled}
            />
          }
        >
          {isIQPending ? (
            <Spinner data-icon='inline-start' />
          ) : (
            <BrainCircuit data-icon='inline-start' />
          )}
          <span className='truncate'>{t('IQ Test')}</span>
          <ChevronDown aria-hidden='true' className='size-3.5 shrink-0' />
          {retrySeconds > 0 && (
            <span className='sr-only'>
              {t('Test again in {{seconds}}s', { seconds: retrySeconds })}
            </span>
          )}
        </DropdownMenuTrigger>
        <DropdownMenuContent align='end' className='w-48'>
          <DropdownMenuItem
            disabled={isPending || retrySeconds > 0}
            aria-haspopup='dialog'
            onClick={() => setEngine('pelican')}
          >
            <HugeiconsIcon icon={BirdIcon} />
            {t('Pelican test')}
          </DropdownMenuItem>
          <DropdownMenuItem
            disabled={isPending || retrySeconds > 0}
            aria-haspopup='dialog'
            onClick={() => setEngine('fingerprint')}
          >
            <HugeiconsIcon icon={FingerPrintIcon} />
            {t('Fingerprint test')}
          </DropdownMenuItem>
        </DropdownMenuContent>
      </DropdownMenu>
      {engine && (
        <GroupTestModelDialog
          monitor={monitor}
          title={
            engine === 'pelican' ? t('Pelican test') : t('Fingerprint test')
          }
          description={t(
            'Your latest result is saved only in this browser for 30 days and takes priority over the group default.'
          )}
          disabled={disabled}
          onClose={() => setEngine(null)}
          onStart={run}
        />
      )}
    </>
  )
}
