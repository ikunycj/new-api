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
import { useWatch } from 'react-hook-form'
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
import { Textarea } from '@/components/ui/textarea'
import { useThemeCustomization } from '@/context/theme-customization-provider'
import { DEFAULT_SYSTEM_NAME } from '@/lib/constants'
import {
  CUSTOM_COLOR_KEYS,
  THEME_PRESETS,
  type ThemeCustomization,
} from '@/lib/theme-customization'

import { FormDirtyIndicator } from '../components/form-dirty-indicator'
import { FormNavigationGuard } from '../components/form-navigation-guard'
import {
  SettingsForm,
  SettingsFormGrid,
  SettingsFormGridItem,
} from '../components/settings-form-layout'
import { SettingsPageFormActions } from '../components/settings-page-context'
import { SettingsSection } from '../components/settings-section'
import { useSettingsForm } from '../hooks/use-settings-form'
import { useUpdateOption } from '../hooks/use-update-option'
import { LogoImagesDialog } from './logo-images-dialog'
import { SiteThemeCustomizationSection } from './site-theme-customization-section'

const paletteSchema = z.record(
  z.enum(CUSTOM_COLOR_KEYS),
  z.string().regex(/^#[0-9a-f]{6}$/i)
)

const themeSchema = z.object({
  mode: z.enum(['system', 'light', 'dark']),
  preset: z.enum([...THEME_PRESETS.map((preset) => preset.value), 'custom']),
  customColors: z
    .object({ light: paletteSchema, dark: paletteSchema })
    .optional(),
  font: z.enum(['default', 'sans', 'serif']),
  radius: z.enum(['default', 'none', 'sm', 'md', 'lg', 'xl']),
  scale: z.enum(['default', 'sm', 'lg', 'xl']),
  contentLayout: z.enum(['full', 'centered']),
  sidebar: z.enum(['inset', 'floating', 'sidebar']),
  layout: z.enum(['default', 'icon', 'offcanvas']),
  direction: z.enum(['ltr', 'rtl']),
})

const logoUrlSchema = z
  .union(
    [z.string().url(), z.string().regex(/^\/logo\/[^/?#]+$/), z.literal('')],
    { error: () => i18next.t('Enter an absolute image URL or /logo/filename') }
  )
  .optional()

const systemInfoSchema = z.object({
  SystemName: z.string().min(1),
  ServerAddress: z.string().optional(),
  TopUpLink: z.string(),
  Logo: logoUrlSchema,
  Footer: z.string().optional(),
  About: z.string().optional(),
  HomePageContent: z.string().optional(),
  CustomerService: z.string().optional(),
  legal: z.object({
    user_agreement: z.string().optional(),
    privacy_policy: z.string().optional(),
  }),
})

type SystemInfoSettingsValues = z.infer<typeof systemInfoSchema>

type SystemInfoSectionProps = {
  defaultValues: SystemInfoSettingsValues
  agentSite?: {
    domain: string
    theme: ThemeCustomization
    save: (
      changes: Record<string, string | ThemeCustomization>
    ) => Promise<boolean>
  }
}

function normalizeValue(value: unknown): string {
  if (value === undefined || value === null) return ''
  return typeof value === 'string' ? value : String(value)
}

export function SystemInfoSection({
  defaultValues,
  agentSite,
}: SystemInfoSectionProps) {
  const { t } = useTranslation()
  const updateOption = useUpdateOption()
  const { customization, defaults } = useThemeCustomization()

  const normalizedSystemInfo: SystemInfoSettingsValues = {
    SystemName: normalizeValue(defaultValues.SystemName),
    ServerAddress: normalizeValue(defaultValues.ServerAddress),
    TopUpLink: normalizeValue(defaultValues.TopUpLink),
    Logo: normalizeValue(defaultValues.Logo),
    Footer: normalizeValue(defaultValues.Footer),
    About: normalizeValue(defaultValues.About),
    HomePageContent: normalizeValue(defaultValues.HomePageContent),
    CustomerService: normalizeValue(defaultValues.CustomerService),
    legal: {
      user_agreement: normalizeValue(defaultValues.legal?.user_agreement),
      privacy_policy: normalizeValue(defaultValues.legal?.privacy_policy),
    },
  }

  const formSchema = systemInfoSchema.extend({
    SiteThemeCustomization: themeSchema,
    SystemName: z.string().min(1, {
      error: () => t('System name is required'),
    }),
  })

  const { form, handleSubmit, handleReset, isDirty, isSubmitting } =
    useSettingsForm<z.infer<typeof formSchema>>({
      resolver: zodResolver(formSchema),
      defaultValues: {
        ...normalizedSystemInfo,
        SiteThemeCustomization: agentSite?.theme ?? customization,
      },
      keepDirtyValuesOnRefresh: true,
      onSubmit: async (data, changedFields) => {
        const options = new Map<string, string>()
        for (const [key, value] of Object.entries(changedFields)) {
          if (
            key === 'SiteThemeCustomization' ||
            key.startsWith('SiteThemeCustomization.')
          ) {
            options.set(
              'SiteThemeCustomization',
              JSON.stringify(data.SiteThemeCustomization)
            )
            continue
          }
          let v = normalizeValue(value)
          if (key === 'ServerAddress') {
            v = v.replace(/\/+$/, '')
          }
          options.set(key, v)
        }

        if (agentSite) {
          if (!agentSite.domain) return false
          const changes: Record<string, string | ThemeCustomization> =
            Object.fromEntries(options)
          if (options.has('SiteThemeCustomization')) {
            changes.SiteThemeCustomization = data.SiteThemeCustomization
          }
          if (!(await agentSite.save(changes))) return false
          return
        }
        for (const [key, value] of options) {
          const response = await updateOption.mutateAsync({ key, value })
          if (!response.success) return false
        }
      },
    })

  const serverAddress = useWatch({
    control: form.control,
    name: 'ServerAddress',
  })

  return (
    <>
      <FormNavigationGuard when={isDirty} />

      <SettingsSection title={t('System Information')}>
        <Form {...form}>
          <fieldset className='min-w-0' disabled={agentSite?.domain === ''}>
            <SettingsForm onSubmit={handleSubmit}>
              <SettingsPageFormActions
                onSave={handleSubmit}
                onReset={handleReset}
                isSaving={isSubmitting || updateOption.isPending}
                isResetDisabled={!isDirty}
                isSaveDisabled={
                  agentSite != null && (!agentSite.domain || !isDirty)
                }
              />
              <FormDirtyIndicator isDirty={isDirty} />
              <SettingsFormGrid>
                <FormField
                  control={form.control}
                  name='SystemName'
                  render={({ field }) => (
                    <FormItem>
                      <FormLabel>{t('System Name')}</FormLabel>
                      <FormControl>
                        <Input placeholder={DEFAULT_SYSTEM_NAME} {...field} />
                      </FormControl>
                      <FormDescription>
                        {t('The name displayed across the application')}
                      </FormDescription>
                      <FormMessage />
                    </FormItem>
                  )}
                />

                <FormField
                  control={form.control}
                  name='ServerAddress'
                  render={({ field }) => (
                    <FormItem>
                      <FormLabel>{t('Server Address')}</FormLabel>
                      <FormControl>
                        <Input
                          readOnly={!!agentSite}
                          placeholder='https://yourdomain.com'
                          {...field}
                        />
                      </FormControl>
                      <FormDescription>
                        {t(
                          'The public URL of your server, used for OAuth callbacks, webhooks, and other external integrations'
                        )}
                      </FormDescription>
                      <FormMessage />
                    </FormItem>
                  )}
                />

                <FormField
                  control={form.control}
                  name='TopUpLink'
                  render={({ field }) => (
                    <FormItem>
                      <FormLabel>{t('Top-Up Link')}</FormLabel>
                      <FormControl>
                        <Input
                          readOnly={!!agentSite}
                          placeholder={t('https://example.com/topup')}
                          {...field}
                        />
                      </FormControl>
                      <FormDescription>
                        {t('External link for users to purchase quota')}
                      </FormDescription>
                      <FormMessage />
                    </FormItem>
                  )}
                />

                <FormField
                  control={form.control}
                  name='Logo'
                  render={({ field }) => (
                    <FormItem>
                      <FormLabel>{t('Logo URL')}</FormLabel>
                      <div className='flex flex-wrap gap-2'>
                        <FormControl>
                          <Input
                            className='min-w-0 flex-1'
                            placeholder={t('https://example.com/logo.png')}
                            {...field}
                          />
                        </FormControl>
                        {!agentSite && (
                          <LogoImagesDialog
                            serverAddress={serverAddress ?? ''}
                            selectedUrl={field.value ?? ''}
                            onSelect={field.onChange}
                          />
                        )}
                      </div>
                      <FormDescription>
                        {t('URL to your logo image (optional)')}
                      </FormDescription>
                      <FormMessage />
                    </FormItem>
                  )}
                />

                <FormField
                  control={form.control}
                  name='Footer'
                  render={({ field }) => (
                    <FormItem>
                      <FormLabel>{t('Footer')}</FormLabel>
                      <FormControl>
                        <Textarea
                          placeholder={t(
                            '© 2025 Your Company. All rights reserved.'
                          )}
                          rows={4}
                          {...field}
                        />
                      </FormControl>
                      <FormDescription>
                        {t('Footer text displayed at the bottom of pages')}
                      </FormDescription>
                      <FormMessage />
                    </FormItem>
                  )}
                />

                <FormField
                  control={form.control}
                  name='About'
                  render={({ field }) => (
                    <FormItem>
                      <FormLabel>{t('Contact us')}</FormLabel>
                      <FormControl>
                        <Textarea
                          placeholder={t(
                            'Enter HTML code (e.g., <p>Contact details...</p>) or a URL (e.g., https://example.com) to embed it as an iframe'
                          )}
                          rows={4}
                          {...field}
                        />
                      </FormControl>
                      <FormDescription>
                        {t(
                          'Supports HTML markup or iframe embedding. Enter HTML code directly, or provide a complete URL to automatically embed it as an iframe.'
                        )}
                      </FormDescription>
                      <FormMessage />
                    </FormItem>
                  )}
                />

                <SettingsFormGridItem span='full'>
                  <FormField
                    control={form.control}
                    name='HomePageContent'
                    render={({ field }) => (
                      <FormItem>
                        <FormLabel>{t('Home Page Content')}</FormLabel>
                        <FormControl>
                          <Textarea
                            placeholder={t('Welcome to {{systemName}}...', {
                              systemName:
                                defaultValues.SystemName || DEFAULT_SYSTEM_NAME,
                            })}
                            rows={6}
                            {...field}
                          />
                        </FormControl>
                        <FormDescription>
                          {t(
                            'Content displayed on the home page (supports Markdown)'
                          )}
                        </FormDescription>
                        <FormMessage />
                      </FormItem>
                    )}
                  />
                </SettingsFormGridItem>

                <SettingsFormGridItem span='full'>
                  <FormField
                    control={form.control}
                    name='CustomerService'
                    render={({ field }) => (
                      <FormItem>
                        <FormLabel>{t('Customer Service')}</FormLabel>
                        <FormControl>
                          <Textarea
                            placeholder={t(
                              'Enter customer service contact information'
                            )}
                            rows={4}
                            {...field}
                          />
                        </FormControl>
                        <FormDescription>
                          {t(
                            'Information displayed to users for contacting customer service'
                          )}
                        </FormDescription>
                        <FormMessage />
                      </FormItem>
                    )}
                  />
                </SettingsFormGridItem>

                <FormField
                  control={form.control}
                  name='legal.user_agreement'
                  render={({ field }) => (
                    <FormItem>
                      <FormLabel>{t('User Agreement')}</FormLabel>
                      <FormControl>
                        <Textarea
                          placeholder={t(
                            'Provide Markdown, HTML, or an external URL for the user agreement'
                          )}
                          readOnly={!!agentSite}
                          rows={6}
                          {...field}
                        />
                      </FormControl>
                      <FormDescription>
                        {t(
                          'Leave empty to disable the agreement requirement. Supports Markdown, HTML, or a full URL to redirect users.'
                        )}
                      </FormDescription>
                      <FormMessage />
                    </FormItem>
                  )}
                />

                <FormField
                  control={form.control}
                  name='legal.privacy_policy'
                  render={({ field }) => (
                    <FormItem>
                      <FormLabel>{t('Privacy Policy')}</FormLabel>
                      <FormControl>
                        <Textarea
                          placeholder={t(
                            'Provide Markdown, HTML, or an external URL for the privacy policy'
                          )}
                          readOnly={!!agentSite}
                          rows={6}
                          {...field}
                        />
                      </FormControl>
                      <FormDescription>
                        {t(
                          'Leave empty to disable the privacy policy requirement. Supports Markdown, HTML, or a full URL to redirect users.'
                        )}
                      </FormDescription>
                      <FormMessage />
                    </FormItem>
                  )}
                />
              </SettingsFormGrid>
              <FormField
                control={form.control}
                name='SiteThemeCustomization'
                render={({ field }) => (
                  <SiteThemeCustomizationSection
                    theme={field.value}
                    defaults={defaults}
                    disabled={
                      isSubmitting ||
                      updateOption.isPending ||
                      agentSite?.domain === ''
                    }
                    domain={agentSite?.domain}
                    onChange={field.onChange}
                  />
                )}
              />
            </SettingsForm>
          </fieldset>
        </Form>
      </SettingsSection>
    </>
  )
}
