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
import { Plus, Trash2 } from 'lucide-react'
import { useRef, useState } from 'react'
import { useFieldArray, useFormContext } from 'react-hook-form'
import { useTranslation } from 'react-i18next'

import { Button } from '@/components/ui/button'
import {
  FormControl,
  FormDescription,
  FormField,
  FormItem,
  FormLabel,
  FormMessage,
} from '@/components/ui/form'
import { Input } from '@/components/ui/input'
import { cn } from '@/lib/utils'
import { useSystemConfigStore } from '@/stores/system-config-store'

import { formatSubscriptionAmount, type PlanFormValues } from '../lib'
import type { groupLimitChoices } from '../lib/plan-form'
import { SubscriptionLimitPicker } from './subscription-limit-picker'

const scopes = { vendor: 'Model vendor', model: 'Model' }
const windowFields = [
  ['quota_5h', '5-hour limit'],
  ['quota_7d', '7-day limit'],
] as const

type WindowName = (typeof windowFields)[number][0]
type FieldName =
  | 'total_amount'
  | WindowName
  | `quota_limits.${number}.${WindowName}`

function QuotaInput(props: {
  name: FieldName
  label: string
  target?: string
}) {
  const { t } = useTranslation()
  const { control } = useFormContext<PlanFormValues>()
  return (
    <FormField
      control={control}
      name={props.name}
      render={({ field }) => (
        <FormItem className='min-w-0 gap-1'>
          <FormLabel className={cn('text-xs', props.target && 'sm:sr-only')}>
            {props.target && <span className='sr-only'>{props.target} </span>}
            {props.label}
          </FormLabel>
          <FormControl>
            <Input
              {...field}
              type='number'
              min={0}
              max={Number.MAX_SAFE_INTEGER}
              step={1}
              inputMode='numeric'
              placeholder={t('Unlimited')}
              className='tabular-nums'
              value={
                field.value === 0 || Number.isNaN(field.value)
                  ? ''
                  : field.value
              }
              onChange={(e) =>
                field.onChange(
                  e.currentTarget.value === '' &&
                    !e.currentTarget.validity.badInput
                    ? 0
                    : e.currentTarget.valueAsNumber
                )
              }
            />
          </FormControl>
          <FormDescription className='text-xs wrap-anywhere tabular-nums'>
            {field.value === 0 && t('Unlimited')}
            {Number.isSafeInteger(field.value) &&
              field.value > 0 &&
              t('≈ {{amount}} at official API rates', {
                amount: formatSubscriptionAmount(field.value),
              })}
          </FormDescription>
          <FormMessage />
        </FormItem>
      )}
    />
  )
}

export function SubscriptionLimitEditor(props: {
  group?: string
  choices?: ReturnType<typeof groupLimitChoices>
  onRetry?: () => void
}) {
  const { t } = useTranslation()

  const { control } = useFormContext<PlanFormValues>()
  const { fields, append, remove } = useFieldArray({
    control,
    name: 'quota_limits',
  })
  const addButton = useRef<HTMLButtonElement>(null)
  const [adding, setAdding] = useState(false)
  useSystemConfigStore((s) => s.config.currency)
  const columnClass =
    'grid grid-cols-2 gap-x-3 gap-y-2 sm:grid-cols-[minmax(0,1.15fr)_minmax(0,1fr)_minmax(0,1fr)_2rem]'
  return (
    <>
      <p className='text-muted-foreground text-xs'>
        {t(
          'Enter a whole number of quota units. Leave blank or enter 0 for unlimited usage. Each window starts on first use and resets its individual limits.'
        )}
      </p>
      <div className='flex flex-wrap items-center justify-between gap-2'>
        <div className='flex flex-1 flex-wrap gap-1 text-xs'>
          {props.group ? (
            <span className='bg-primary/10 text-primary rounded-md px-2 py-1 wrap-anywhere'>
              {props.group}
            </span>
          ) : (
            <span className='text-muted-foreground'>
              {t('Select a subscription group first')}
            </span>
          )}
        </div>
        <Button
          type='button'
          variant='outline'
          size='sm'
          ref={addButton}
          onClick={() => setAdding(true)}
          disabled={!props.group || !!props.onRetry}
          aria-haspopup='dialog'
        >
          <Plus aria-hidden />
          {t('Add limits')}
        </Button>
      </div>
      {props.group && props.onRetry && (
        <div
          role='alert'
          className='text-destructive flex items-center gap-2 text-xs'
        >
          {t('Failed to load group limit options')}
          <Button
            type='button'
            variant='outline'
            size='sm'
            onClick={props.onRetry}
          >
            {t('Retry')}
          </Button>
        </div>
      )}
      {adding && props.group && !props.onRetry && (
        <SubscriptionLimitPicker
          key={props.group}
          choices={props.choices}
          existing={fields}
          onCancel={() => {
            setAdding(false)
            addButton.current?.focus()
          }}
          onAdd={(limits) => {
            setAdding(false)
            append(limits, {
              focusName: `quota_limits.${fields.length}.quota_5h`,
            })
          }}
        />
      )}
      <div className='divide-y'>
        <div
          className={cn(
            columnClass,
            'text-muted-foreground hidden pb-2 text-xs sm:grid'
          )}
        >
          <span>{t('Applies to')}</span>
          <span>{t('5-hour limit')}</span>
          <span>{t('7-day limit')}</span>
        </div>
        <div className={cn(columnClass, 'py-3')}>
          <div className='col-span-full text-sm font-medium sm:col-auto sm:pt-2'>
            {t('All requests')}
          </div>
          {windowFields.map(([name, label]) => (
            <QuotaInput
              key={name}
              name={name}
              label={t(label)}
              target={t('All requests')}
            />
          ))}
        </div>
        {fields.map((rule, i) => {
          const option = props.choices?.[rule.scope].find(
            (item) => item.value === rule.target
          )
          const title = option?.label || rule.label || rule.target
          return (
            <div key={rule.id} className={cn(columnClass, 'py-3')}>
              <div className='col-span-full row-start-1 min-w-0 pe-10 sm:col-auto sm:pe-0'>
                <div className='text-muted-foreground text-xs'>
                  {t(scopes[rule.scope])}
                </div>
                <span className='text-sm font-medium wrap-anywhere'>
                  {title}
                </span>
                {props.choices && !option && (
                  <p role='alert' className='text-destructive text-xs'>
                    {t(
                      'This group does not support the selection. Remove it or change the group.'
                    )}
                  </p>
                )}
              </div>
              {windowFields.map(([name, label]) => (
                <QuotaInput
                  key={name}
                  name={`quota_limits.${i}.${name}`}
                  label={t(label)}
                  target={title}
                />
              ))}
              <Button
                type='button'
                variant='ghost'
                size='icon-sm'
                className='text-muted-foreground col-start-2 row-start-1 justify-self-end sm:col-start-4'
                onClick={() => remove(i)}
                aria-label={t('Remove limit {{name}}', { name: title })}
              >
                <Trash2 aria-hidden />
              </Button>
            </div>
          )
        })}
      </div>
      <p className='text-muted-foreground bg-muted/50 rounded-lg p-3 text-xs leading-relaxed'>
        {t(
          'Each request is billed once and counts toward the plan, vendor and model limits. Quota changes apply only to new subscriptions.'
        )}
      </p>
      <QuotaInput name='total_amount' label={t('Total plan quota (Quota)')} />
    </>
  )
}
