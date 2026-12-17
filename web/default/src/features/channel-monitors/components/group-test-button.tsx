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
import { Activity01Icon, ClockIcon } from '@hugeicons/core-free-icons'
import { HugeiconsIcon } from '@hugeicons/react'
import {
  useMutation,
  useMutationState,
  useQueryClient,
} from '@tanstack/react-query'
import { useEffect, useState, type ComponentProps } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { Button } from '@/components/ui/button'
import { Spinner } from '@/components/ui/spinner'

import { GroupStatusTestCooldownError, runGroupStatusTest } from '../api'
import { getGroupTestKey } from '../hooks/use-group-test-result'
import type { GroupStatusMonitor, GroupStatusTestResponse } from '../types'
import { GroupTestModelDialog } from './group-test-model-dialog'

const nowSeconds = () => Math.floor(Date.now() / 1000)

type GroupTestButtonProps = Pick<
  ComponentProps<typeof Button>,
  'className' | 'size'
> & {
  monitor?: GroupStatusMonitor
  label?: string
  groupName?: string
}

export function GroupTestButton(props: GroupTestButtonProps) {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const monitorId = props.monitor?.id
  const mutationKey = getGroupTestKey(monitorId)
  const [now, setNow] = useState(nowSeconds)
  const [choosingModel, setChoosingModel] = useState(false)
  const testMutation = useMutation({
    mutationKey,
    mutationFn: ({ id, testModel }: { id: number; testModel?: string }) =>
      runGroupStatusTest(id, testModel),
    onSuccess: async (response, { testModel }) => {
      await queryClient.invalidateQueries({ queryKey: ['group-status'] })
      const description =
        testModel &&
        [
          testModel,
          response.result.latency_ms > 0 && `${response.result.latency_ms} ms`,
        ]
          .filter(Boolean)
          .join(' · ')
      if (response.result.success) {
        toast.success(t('Availability test succeeded'), { description })
      } else {
        toast.error(t('Availability test failed'), { description })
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
    filters: { mutationKey, exact: false },
    select: (mutation) => {
      const error = mutation.state.error
      const response = mutation.state.data as
        | GroupStatusTestResponse
        | undefined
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
  const isAvailabilityPending = tests.some(
    (test) => test.pending && !test.isIQTest
  )
  const nextTestAt = Math.max(
    props.monitor?.user_test_available_at ?? 0,
    ...tests.map((test) => test.nextTestAt)
  )
  const currentTime = Math.max(now, nowSeconds())
  const retrySeconds = Math.max(0, nextTestAt - currentTime)

  useEffect(() => {
    if (!retrySeconds) return
    const timer = window.setTimeout(() => setNow(nowSeconds()), 1000)
    return () => window.clearTimeout(timer)
  }, [currentTime, retrySeconds])

  let label = props.label ?? t('Run test now')
  let icon = <HugeiconsIcon icon={Activity01Icon} data-icon='inline-start' />
  if (retrySeconds > 0) {
    label = t('Test again in {{seconds}}s', { seconds: retrySeconds })
    icon = <HugeiconsIcon icon={ClockIcon} data-icon='inline-start' />
  }
  if (isAvailabilityPending) {
    label = t('Testing...')
    icon = <Spinner data-icon='inline-start' />
  }

  const disabled = !props.monitor?.can_test || isPending || retrySeconds > 0
  return (
    <>
      <Button
        type='button'
        variant='outline'
        size={props.size}
        className={props.className}
        aria-haspopup='dialog'
        disabled={disabled}
        onClick={() => setChoosingModel(true)}
      >
        {icon}
        {props.size === 'xs' && retrySeconds > 0 && !isPending ? (
          <>
            <span aria-hidden='true'>
              {t('{{value}}s', { value: retrySeconds })}
            </span>
            <span className='sr-only'>{label}</span>
          </>
        ) : (
          label
        )}
      </Button>
      {choosingModel && props.monitor && (
        <GroupTestModelDialog
          monitor={props.monitor}
          groupName={props.groupName}
          title={t('Availability test')}
          disabled={disabled}
          onClose={() => setChoosingModel(false)}
          onStart={(testModel) => {
            if (
              monitorId !== undefined &&
              !queryClient.isMutating({ mutationKey, exact: false })
            ) {
              testMutation.mutate({ id: monitorId, testModel })
            }
          }}
        />
      )}
    </>
  )
}
