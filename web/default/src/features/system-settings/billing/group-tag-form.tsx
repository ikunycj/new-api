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
import { zodResolver } from '@hookform/resolvers/zod'
import { Check, Info, Pipette, Trash2 } from 'lucide-react'
import { useId } from 'react'
import { useController, useForm, useWatch } from 'react-hook-form'
import { useTranslation } from 'react-i18next'

import { GroupTag } from '@/components/group-tags'
import { Button } from '@/components/ui/button'
import { CardContent, CardFooter } from '@/components/ui/card'
import { Input } from '@/components/ui/input'
import {
  InputGroup,
  InputGroupAddon,
  InputGroupInput,
} from '@/components/ui/input-group'
import { Label } from '@/components/ui/label'
import {
  getGroupTagColor,
  GROUP_TAG_COLORS,
  isGroupTagPreset,
  type PricingGroupTag,
} from '@/lib/group-tags'
import { cn } from '@/lib/utils'

import {
  customTagColorPattern,
  groupTagColorNames,
  pricingGroupTagSchema,
  type PricingGroupTagValues,
} from '../lib/pricing-group-tag'

type GroupTagFormProps = {
  tags: PricingGroupTag[]
  selected?: PricingGroupTag
  linked?: string[]
  pending: boolean
  error: Error | null
  onSubmit: (tag: PricingGroupTagValues) => void
  onCancel: () => void
  onDelete?: () => void
}

export function GroupTagForm(props: GroupTagFormProps) {
  const { t } = useTranslation()

  const id = useId()
  const pickerId = `${id}-picker`
  const nameErrorId = `${id}-name-error`
  const colorErrorId = `${id}-color-error`
  const form = useForm<PricingGroupTagValues>({
    resolver: zodResolver(
      pricingGroupTagSchema(props.tags, props.selected?.id)
    ),
    mode: 'onChange',
    values: {
      name: props.selected?.name ?? '',
      color: props.selected?.color ?? 'violet',
    },
  })
  const name = useWatch({ control: form.control, name: 'name' })
  const { field } = useController({ control: form.control, name: 'color' })
  const color = field.value
  const preset = isGroupTagPreset(color)
  const activeColor =
    preset || customTagColorPattern.test(color)
      ? getGroupTagColor(color)
      : undefined
  const custom = !preset && activeColor
  const { errors, isValid } = form.formState

  return (
    <form onSubmit={form.handleSubmit(props.onSubmit)}>
      <CardContent className='space-y-5 p-4 sm:p-5'>
        <div className='space-y-2.5'>
          <Label htmlFor={id}>{t('Tag Name')}</Label>
          <InputGroup className='h-10'>
            <InputGroupInput
              id={id}
              placeholder={t('Enter 1 to 6 characters')}
              autoComplete='off'
              {...form.register('name')}
              disabled={props.pending}
              aria-invalid={!!errors.name}
              aria-describedby={errors.name && nameErrorId}
            />
            <InputGroupAddon
              align='inline-end'
              className='text-xs tabular-nums'
            >
              {[...name].length} / 6
            </InputGroupAddon>
          </InputGroup>
          {errors.name && (
            <p
              id={nameErrorId}
              role='alert'
              className='text-destructive text-xs'
            >
              {errors.name.message}
            </p>
          )}
        </div>
        <fieldset disabled={props.pending} className='min-w-0 space-y-2'>
          <legend className='mb-2.5 text-sm font-medium'>
            {t('Tag color')}
          </legend>
          <div className='grid grid-cols-4 gap-1.5'>
            {GROUP_TAG_COLORS.map((value) => {
              const selected = color === value
              const style = getGroupTagColor(value)
              return (
                <label
                  key={value}
                  className={cn(
                    'has-focus-visible:ring-ring/50 flex h-9 cursor-pointer items-center justify-center gap-1 rounded-lg border text-xs font-medium has-focus-visible:ring-3',
                    selected && style.className
                  )}
                  style={selected ? { borderColor: style.dot } : undefined}
                >
                  <input
                    type='radio'
                    className='sr-only'
                    name={field.name}
                    value={value}
                    checked={selected}
                    onChange={field.onChange}
                  />
                  <span
                    className='grid size-3.5 place-items-center rounded-full'
                    style={{ backgroundColor: style.dot }}
                  >
                    {selected && (
                      <Check className='size-3 text-white' aria-hidden='true' />
                    )}
                  </span>
                  {t(groupTagColorNames[value])}
                </label>
              )
            })}
          </div>
          <div className='flex items-center gap-2'>
            <label
              className={cn(
                'has-focus-visible:ring-ring/50 relative flex h-9 cursor-pointer items-center gap-2 rounded-lg border px-3 text-xs font-medium whitespace-nowrap has-focus-visible:ring-3',
                custom ? custom.className : 'hover:bg-muted'
              )}
              style={
                custom
                  ? { ...custom.style, borderColor: custom.dot }
                  : undefined
              }
            >
              <Pipette className='size-3.5' aria-hidden='true' />
              {t('Custom color')}
              <input
                type='color'
                id={pickerId}
                value={activeColor?.dot ?? '#000000'}
                onChange={(event) =>
                  field.onChange(event.target.value.toUpperCase())
                }
                className='absolute inset-0 size-full cursor-pointer opacity-0'
              />
            </label>
            <div className='relative min-w-0 flex-1'>
              <label
                htmlFor={pickerId}
                aria-hidden='true'
                className='absolute start-3 top-1/2 size-4 -translate-y-1/2 cursor-pointer rounded-[4px] ring-1 ring-current/15 ring-inset'
                style={{ backgroundColor: activeColor?.dot }}
              />
              <Input
                ref={field.ref}
                aria-label={t('Hex color')}
                aria-invalid={!!errors.color}
                aria-describedby={errors.color && colorErrorId}
                placeholder={activeColor?.dot.toUpperCase() ?? '#RRGGBB'}
                value={preset ? '' : color}
                spellCheck={false}
                autoComplete='off'
                onBlur={field.onBlur}
                onChange={(event) => {
                  const hex = event.target.value.trim().toUpperCase()
                  field.onChange(hex && !hex.startsWith('#') ? `#${hex}` : hex)
                }}
                className='h-9 pl-9 font-mono text-sm'
              />
            </div>
          </div>
          {errors.color && (
            <p
              id={colorErrorId}
              role='alert'
              className='text-destructive text-xs'
            >
              {errors.color.message}
            </p>
          )}
        </fieldset>
        <div className='space-y-2.5 border-t pt-5'>
          <h3 className='text-sm font-medium'>{t('Preview')}</h3>
          {activeColor && name.trim() && [...name.trim()].length <= 6 ? (
            <GroupTag tag={{ name: name.trim(), color }} />
          ) : (
            <p className='text-muted-foreground text-xs'>
              {activeColor
                ? t('Enter a valid name to preview the tag')
                : t('Enter a valid tag color')}
            </p>
          )}
        </div>
        {props.linked && (
          <div className='space-y-2.5'>
            <h3 className='text-sm font-medium'>{t('Linked groups')}</h3>
            <div className='flex max-h-32 flex-wrap gap-1.5 overflow-y-auto'>
              {props.linked.map((group) => (
                <span
                  key={group}
                  title={group}
                  className='bg-muted inline-flex max-w-full items-center gap-1.5 rounded-full px-2 py-1 text-xs'
                >
                  <span className='bg-muted-foreground size-1.5 shrink-0 rounded-full' />
                  <span className='truncate'>{group}</span>
                </span>
              ))}
              {!props.linked.length && (
                <span className='text-muted-foreground text-xs'>
                  {t('No groups use this tag yet')}
                </span>
              )}
            </div>
          </div>
        )}
        <p className='bg-muted/60 text-muted-foreground flex items-start gap-2 rounded-lg p-3 text-xs leading-5'>
          <Info className='mt-0.5 size-4 shrink-0' aria-hidden='true' />
          {props.selected
            ? t(
                'Changing the name or color updates every group using this tag.'
              )
            : t(
                'Once saved, this tag can be assigned when editing a pricing group.'
              )}
        </p>
        {props.error && (
          <p className='text-destructive text-sm' role='alert'>
            {props.error.message}
          </p>
        )}
      </CardContent>
      <CardFooter className='justify-end gap-2 bg-transparent sm:px-5'>
        {props.onDelete && (
          <Button
            type='button'
            variant='ghost'
            className='text-destructive hover:text-destructive mr-auto px-0'
            disabled={props.pending}
            onClick={props.onDelete}
          >
            <Trash2 aria-hidden='true' />
            {t('Delete')}
          </Button>
        )}
        <Button
          type='button'
          variant='outline'
          disabled={props.pending}
          onClick={props.onCancel}
        >
          {t('Cancel')}
        </Button>
        <Button type='submit' disabled={!isValid || props.pending}>
          {t('Save tag')}
        </Button>
      </CardFooter>
    </form>
  )
}
