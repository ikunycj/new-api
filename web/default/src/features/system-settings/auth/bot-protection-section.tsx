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
import i18next from 'i18next'
import { useEffect, useId } from 'react'
import { useForm } from 'react-hook-form'
import { useTranslation } from 'react-i18next'
import * as z from 'zod'

import {
  Form,
  FormControl,
  FormDescription,
  FormField,
  FormItem,
  FormLabel,
  FormMessage,
} from '@/components/ui/form'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { RadioGroup, RadioGroupItem } from '@/components/ui/radio-group'

import { SettingsForm } from '../components/settings-form-layout'
import { SettingsPageFormActions } from '../components/settings-page-context'
import { SettingsSection } from '../components/settings-section'
import { useUpdateOption } from '../hooks/use-update-option'

const maxIPWindowMinutes = 2_147_483_647
const invalidIPWindowMessage = () =>
  i18next.t('Enter a whole number of minutes between 0 and {{max}}', {
    max: maxIPWindowMinutes,
  })

const botProtectionSchema = z.object({
  NewUserQuotaIPWindowMinutes: z
    .number({ error: invalidIPWindowMessage })
    .int({ error: invalidIPWindowMessage })
    .min(0, { error: invalidIPWindowMessage })
    .max(maxIPWindowMinutes, { error: invalidIPWindowMessage }),
  TurnstileSiteKey: z.string().optional(),
  TurnstileSecretKey: z.string().optional(),
  TurnstileRepeatRegistrationEnabled: z.boolean(),
  TurnstileCheckEnabled: z.boolean(),
  TrialQuotaClaimEnabled: z.boolean(),
  TurnstileSiteConfigured: z.boolean(),
  TurnstileSecretConfigured: z.boolean(),
})

type BotProtectionFormValues = z.infer<typeof botProtectionSchema>

type BotProtectionSectionProps = {
  defaultValues: BotProtectionFormValues
}

export function BotProtectionSection({
  defaultValues,
}: BotProtectionSectionProps) {
  const { t } = useTranslation()
  const updateOption = useUpdateOption()

  const form = useForm<BotProtectionFormValues>({
    resolver: zodResolver(botProtectionSchema),
    defaultValues,
  })

  const claim = form.watch('TrialQuotaClaimEnabled')
  const protectionDescriptionId = useId()
  const enabledMode = form.watch('TurnstileRepeatRegistrationEnabled')
    ? 'repeat'
    : 'global'
  const mode = form.watch('TurnstileCheckEnabled') ? enabledMode : 'disabled'
  const modes = {
    global: {
      label: t('Enable Turnstile globally'),
      description: t(
        'Protect login, signup, password recovery, email binding and daily check-in with Turnstile.'
      ),
    },
    repeat: {
      label: t('Enable Turnstile for repeat signups from the same IP'),
      description: t(
        'Only check signup and verification email requests after a signup from the same IP within this window. Set to 0 to disable both checks.'
      ),
    },
    disabled: {
      label: t('Disable'),
      description: t(
        'Disabling Turnstile does not affect the same-IP signup bonus limit.'
      ),
    },
  }

  useEffect(() => {
    form.reset(defaultValues)
  }, [defaultValues, form])

  const onSubmit = async (data: BotProtectionFormValues) => {
    data.TurnstileSiteKey = data.TurnstileSiteKey?.trim()
    data.TurnstileSecretKey = data.TurnstileSecretKey?.trim()
    if (data.TrialQuotaClaimEnabled || data.TurnstileCheckEnabled) {
      const needSite = !data.TurnstileSiteConfigured && !data.TurnstileSiteKey
      const needSecret =
        !data.TurnstileSecretConfigured && !data.TurnstileSecretKey
      if (needSite) {
        form.setError('TurnstileSiteKey', {
          message: t('Your Turnstile site key'),
        })
      }
      if (needSecret) {
        form.setError('TurnstileSecretKey', {
          message: t('Your Turnstile secret key'),
        })
      }
      if (needSite || needSecret) return
    }
    const updates = Object.entries(data).filter(
      ([key, value]) =>
        value !== defaultValues[key as keyof BotProtectionFormValues]
    )

    for (const [key, value] of updates) {
      const result = await updateOption.mutateAsync({ key, value: value ?? '' })
      if (!result.success) return
    }
  }

  return (
    <SettingsSection title={t('Bot Protection')}>
      <Form {...form}>
        <SettingsForm onSubmit={form.handleSubmit(onSubmit)} autoComplete='off'>
          <SettingsPageFormActions
            onSave={form.handleSubmit(onSubmit)}
            isSaving={form.formState.isSubmitting || updateOption.isPending}
          />
          <div className='space-y-2' data-settings-form-span='full'>
            <Label>{t('New user trial credit')}</Label>
            <RadioGroup
              aria-label={t('New user trial credit')}
              className='flex flex-wrap'
              value={claim ? 'claim' : 'signup'}
              onValueChange={(value) =>
                form.setValue('TrialQuotaClaimEnabled', value === 'claim', {
                  shouldDirty: true,
                })
              }
            >
              {['signup', 'claim'].map((value) => (
                <Label
                  key={value}
                  className='hover:bg-muted/50 has-data-checked:border-primary has-data-checked:bg-primary/5 flex min-h-10 cursor-pointer rounded-lg border px-3 py-2'
                >
                  <RadioGroupItem value={value} />
                  {value === 'claim'
                    ? t('Claim after verification')
                    : t('Grant at signup')}
                </Label>
              ))}
            </RadioGroup>
            {claim && (
              <p className='text-muted-foreground text-sm'>
                {t(
                  'Wallet claims always require email verification and a separate Turnstile check.'
                )}
              </p>
            )}
          </div>
          <FormField
            control={form.control}
            name='NewUserQuotaIPWindowMinutes'
            render={({ field }) => (
              <FormItem data-settings-form-span='full'>
                <FormLabel>{t('Same-IP detection window')}</FormLabel>
                <FormControl>
                  <Input
                    {...field}
                    className='max-w-40'
                    type='number'
                    min={0}
                    max={maxIPWindowMinutes}
                    onChange={(event) => {
                      const value = event.currentTarget.valueAsNumber
                      field.onChange(Number.isNaN(value) ? '' : value)
                    }}
                  />
                </FormControl>
                <FormDescription>
                  {claim
                    ? t(
                        'Repeat requests from the same IP within this many minutes require admin approval. Set to 0 to disable review.'
                      )
                    : t(
                        'Enter the time in minutes. Repeat signups from the same IP within this window receive no signup bonus. Set to 0 to disable the limit.'
                      )}
                </FormDescription>
                <FormMessage />
              </FormItem>
            )}
          />

          <div className='space-y-2'>
            <RadioGroup
              aria-label={t('Bot Protection')}
              aria-describedby={protectionDescriptionId}
              className='sm:flex sm:flex-wrap'
              value={mode}
              onValueChange={(value) => {
                form.setValue('TurnstileCheckEnabled', value !== 'disabled', {
                  shouldDirty: true,
                })
                form.setValue(
                  'TurnstileRepeatRegistrationEnabled',
                  value === 'repeat',
                  {
                    shouldDirty: true,
                  }
                )
              }}
            >
              {Object.entries(modes).map(([value, option]) => (
                <Label
                  key={value}
                  className='hover:bg-muted/50 has-data-checked:border-primary has-data-checked:bg-primary/5 has-data-checked:text-primary min-h-11 cursor-pointer rounded-lg border px-3 py-2 leading-5 sm:min-h-10'
                >
                  <RadioGroupItem value={value} />
                  {option.label}
                </Label>
              ))}
            </RadioGroup>
            <p
              id={protectionDescriptionId}
              className='text-muted-foreground text-sm'
            >
              {!(claim && mode === 'disabled') && modes[mode].description}
            </p>
          </div>

          <FormField
            control={form.control}
            name='TurnstileSiteKey'
            render={({ field }) => (
              <FormItem>
                <FormLabel>{t('Site Key')}</FormLabel>
                <FormControl>
                  <Input
                    placeholder={
                      defaultValues.TurnstileSiteConfigured
                        ? t('Configured')
                        : t('Your Turnstile site key')
                    }
                    autoComplete='off'
                    {...field}
                  />
                </FormControl>
                <FormMessage />
              </FormItem>
            )}
          />

          <FormField
            control={form.control}
            name='TurnstileSecretKey'
            render={({ field }) => (
              <FormItem>
                <FormLabel>{t('Secret Key')}</FormLabel>
                <FormControl>
                  <Input
                    type='password'
                    placeholder={
                      defaultValues.TurnstileSecretConfigured
                        ? t('Configured')
                        : t('Your Turnstile secret key')
                    }
                    autoComplete='new-password'
                    {...field}
                  />
                </FormControl>
                <FormMessage />
              </FormItem>
            )}
          />
        </SettingsForm>
      </Form>
    </SettingsSection>
  )
}
