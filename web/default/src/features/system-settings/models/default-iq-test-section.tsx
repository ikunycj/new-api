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
import { Bird, Fingerprint } from 'lucide-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'

import { Button } from '@/components/ui/button'
import { Label } from '@/components/ui/label'
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select'
import { Spinner } from '@/components/ui/spinner'
import { Switch } from '@/components/ui/switch'
import type {
  GroupIQTestEngine,
  GroupIQTestResult,
} from '@/features/channel-monitors/types'
import { ChannelIQTestPreview } from '@/features/channels/components/dialogs/channel-iq-test-preview'
import { formatTimestamp } from '@/lib/format'

type DefaultIQTestSectionProps = {
  groupId: number
  groupName: string
  enabled: boolean
  onEnabledChange: (enabled: boolean) => void
  saved?: GroupIQTestResult | null
  scheduled: boolean
  defaultModel?: string
  models: string[]
  modelsStatus: 'pending' | 'error' | 'success'
  draft: GroupIQTestResult | null
  running: GroupIQTestEngine | null
  onRun: (input: { engine: GroupIQTestEngine; model: string }) => void
}

export function DefaultIQTestSection(props: DefaultIQTestSectionProps) {
  const { t } = useTranslation()
  const [choice, setChoice] = useState('')
  const [preview, setPreview] = useState(false)
  const result = props.draft ?? props.saved
  const model =
    [choice, result?.model, props.defaultModel].find(
      (name) => name && props.models.includes(name)
    ) ?? props.models[0]
  let hint = ''
  if (!props.groupId) {
    hint = t(
      'Save the group and associate a channel before running a default IQ test.'
    )
  } else if (props.modelsStatus === 'pending') {
    hint = t('Loading models…')
  } else if (props.modelsStatus === 'error') {
    hint = t('Could not load the default IQ test')
  } else if (!model) {
    hint = t(
      'Associate an enabled channel and check the group model allowlist to run a test.'
    )
  }
  let outcome = t('Success')
  if (result?.status === 'error') outcome = t('Failed')
  if (result?.status === 'inconclusive') outcome = t('Not scored')
  if (result?.status === 'success' && result.analysis?.probability != null) {
    outcome = `${t('Confidence')} ${(result.analysis.probability * 100).toFixed(1)}%`
  }
  return (
    <section aria-label={t('Default IQ test')} className='min-w-0 space-y-3'>
      <div className='flex flex-wrap items-center justify-between gap-2'>
        <h3 className='text-sm font-semibold'>{t('Default IQ test')}</h3>
        <Label className='text-xs' htmlFor='group-default-iq'>
          {t('Show default IQ test in the console')}
          <Switch
            id='group-default-iq'
            checked={props.enabled}
            onCheckedChange={props.onEnabledChange}
          />
        </Label>
      </div>
      <p className='text-muted-foreground text-xs leading-5'>
        {t(
          'Run a test and save the group to publish its result. Turning this off keeps the selected result.'
        )}
      </p>
      {props.enabled && !props.scheduled && (
        <p className='text-xs text-amber-800 dark:text-amber-300'>
          {t(
            'Enable scheduled tests to show this group and its default IQ test in the console.'
          )}
        </p>
      )}
      {hint ? (
        <p role='status' className='text-muted-foreground text-xs'>
          {hint}
        </p>
      ) : (
        <>
          <div className='space-y-2'>
            <Label htmlFor='group-iq-model'>{t('Test model')}</Label>
            <Select
              value={model}
              disabled={!!props.running}
              onValueChange={(name) => name && setChoice(name)}
            >
              <SelectTrigger id='group-iq-model' className='w-full min-w-0'>
                <SelectValue className='truncate' />
              </SelectTrigger>
              <SelectContent>
                {props.models.map((name) => (
                  <SelectItem key={name} value={name}>
                    {name}
                  </SelectItem>
                ))}
              </SelectContent>
            </Select>
          </div>
          <div className='grid grid-cols-2 gap-2'>
            {(['pelican', 'fingerprint'] as const).map((engine) => {
              const Icon = engine === 'pelican' ? Bird : Fingerprint
              return (
                <Button
                  key={engine}
                  type='button'
                  variant='outline'
                  disabled={!!props.running}
                  onClick={() => props.onRun({ engine, model })}
                >
                  {props.running === engine ? (
                    <Spinner />
                  ) : (
                    <Icon aria-hidden='true' />
                  )}
                  {engine === 'pelican'
                    ? t('Pelican test')
                    : t('Fingerprint test')}
                </Button>
              )
            })}
          </div>
        </>
      )}
      {props.groupId > 0 && (result || props.modelsStatus === 'success') && (
        <div
          className='bg-muted/40 space-y-1 rounded-md border p-3 text-xs'
          aria-live='polite'
        >
          {result && (
            <>
              <div className='flex flex-wrap items-center justify-between gap-2'>
                <span className='font-medium'>
                  {result.engine === 'pelican'
                    ? t('Pelican test')
                    : t('Fingerprint test')}{' '}
                  · {outcome}
                </span>
                <Button
                  variant='outline'
                  size='xs'
                  type='button'
                  aria-label={t('Default IQ test result')}
                  onClick={() => setPreview(true)}
                >
                  {t('View result')}
                </Button>
              </div>
              <p className='text-muted-foreground wrap-anywhere'>
                {result.model} · {formatTimestamp(result.completed_at)}
              </p>
              {props.draft && props.enabled && (
                <p className='text-primary'>
                  {t('Save the group to publish this result.')}
                </p>
              )}
            </>
          )}
          {!result && t('No default IQ test selected')}
        </div>
      )}
      {result && preview && (
        <ChannelIQTestPreview
          channelName={props.groupName}
          run={result}
          onClose={() => setPreview(false)}
        />
      )}
    </section>
  )
}
