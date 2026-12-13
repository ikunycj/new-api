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
import { useQuery, useQueryClient } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import * as z from 'zod'

import { ErrorState } from '@/components/error-state'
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
import {
  InputGroup,
  InputGroupAddon,
  InputGroupInput,
  InputGroupText,
} from '@/components/ui/input-group'
import { Switch } from '@/components/ui/switch'
import { Textarea } from '@/components/ui/textarea'
import { useThemeCustomization } from '@/context/theme-customization-provider'
import { FormDirtyIndicator } from '@/features/system-settings/components/form-dirty-indicator'
import { FormNavigationGuard } from '@/features/system-settings/components/form-navigation-guard'
import {
  SettingsForm,
  SettingsFormGrid,
  SettingsFormGridItem,
} from '@/features/system-settings/components/settings-form-layout'
import { SettingsPageFrame } from '@/features/system-settings/components/settings-page'
import { SettingsPageFormActions } from '@/features/system-settings/components/settings-page-context'
import { SettingsSection } from '@/features/system-settings/components/settings-section'
import { SiteThemeCustomizationSection } from '@/features/system-settings/general/site-theme-customization-section'
import { useSettingsForm } from '@/features/system-settings/hooks/use-settings-form'
import { api } from '@/lib/api'
import { DEFAULT_SYSTEM_NAME } from '@/lib/constants'
import {
  CUSTOM_COLOR_KEYS,
  THEME_PRESETS,
  type ThemeCustomization,
} from '@/lib/theme-customization'
import { useAuthStore } from '@/stores/auth-store'

const endpoint = '/api/affiliate/site-info'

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

const logoUrlSchema = z.union([
  z.string().url(),
  z.string().regex(/^\/logo\/[^/?#]+$/),
  z.literal(''),
])

const agentSiteSchema = z.object({
  domain: z
    .string()
    .trim()
    .regex(/^(?:[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?)?$/i, {
      message: 'Enter subdomain, e.g. a',
    }),
  SystemName: z.string(),
  Logo: logoUrlSchema,
  Footer: z.string(),
  About: z.string(),
  HomePageContent: z.string(),
  CustomerService: z.string(),
  SiteThemeCustomizationEnabled: z.boolean(),
  SiteThemeCustomization: themeSchema,
})

type AgentSiteInfoValues = {
  SystemName: string
  Logo: string
  Footer: string
  About: string
  HomePageContent: string
  CustomerService: string
  SiteThemeCustomization?: ThemeCustomization
}

type AgentSiteInfo = {
  domain: string
  domain_suffix: string
  values: AgentSiteInfoValues
}

type AgentSiteInfoResponse = {
  success: boolean
  message: string
  data: AgentSiteInfo
}

type AgentSiteFormValues = z.infer<typeof agentSiteSchema>

function normalizeString(value: unknown): string {
  return typeof value === 'string' ? value : ''
}

function AgentSiteForm(props: {
  site: AgentSiteInfo
  queryKey: readonly unknown[]
}) {
  const { t } = useTranslation()
  const client = useQueryClient()
  const { customization, defaults } = useThemeCustomization()
  const theme = props.site.values.SiteThemeCustomization ?? customization
  const defaultValues: AgentSiteFormValues = {
    domain: props.site.domain.split('.')[0],
    SystemName: normalizeString(props.site.values.SystemName),
    Logo: normalizeString(props.site.values.Logo),
    Footer: normalizeString(props.site.values.Footer),
    About: normalizeString(props.site.values.About),
    HomePageContent: normalizeString(props.site.values.HomePageContent),
    CustomerService: normalizeString(props.site.values.CustomerService),
    SiteThemeCustomizationEnabled: Boolean(
      props.site.values.SiteThemeCustomization
    ),
    SiteThemeCustomization: theme,
  }

  const { form, handleSubmit, handleReset, isDirty, isSubmitting } =
    useSettingsForm<AgentSiteFormValues>({
      resolver: zodResolver(agentSiteSchema),
      defaultValues,
      keepDirtyValuesOnRefresh: true,
      onSubmit: async (data, changedFields) => {
        const values: Record<string, string | ThemeCustomization | null> = {}
        let domainChanged = false
        let themeChanged = false
        const hasTargetDomain = Boolean(data.domain.trim())

        for (const [key, value] of Object.entries(changedFields)) {
          if (key === 'domain') {
            domainChanged = true
            continue
          }
          if (key === 'SiteThemeCustomizationEnabled') {
            themeChanged = true
            continue
          }
          if (
            key === 'SiteThemeCustomization' ||
            key.startsWith('SiteThemeCustomization.')
          ) {
            themeChanged = true
            continue
          }
          if (!hasTargetDomain) continue
          values[key] = normalizeString(value)
        }
        if (themeChanged && hasTargetDomain) {
          values.SiteThemeCustomization = data.SiteThemeCustomizationEnabled
            ? data.SiteThemeCustomization
            : null
        }

        try {
          const request: {
            expected_domain: string
            domain?: string
            values: Record<string, string | ThemeCustomization | null>
          } = {
            expected_domain: props.site.domain,
            values,
          }
          if (domainChanged) request.domain = data.domain.trim()

          const response = await api.put<AgentSiteInfoResponse>(
            endpoint,
            request
          )
          if (!response.data.success) return false

          client.setQueryData(props.queryKey, response.data.data)
          if (
            window.location.hostname === props.site.domain ||
            window.location.hostname === response.data.data.domain
          ) {
            void client.invalidateQueries({ queryKey: ['status'] })
          }
          toast.success(t('Setting updated successfully'))
        } catch {
          return false
        }
      },
    })
  const domainInput = form.watch('domain').trim()
  const hasDomainValue = Boolean(domainInput)
  const fullDomain =
    domainInput &&
    props.site.domain_suffix &&
    agentSiteSchema.shape.domain.safeParse(domainInput).success
      ? `${domainInput.toLowerCase()}.${props.site.domain_suffix}`
      : ''
  const canClearDomain = Boolean(props.site.domain && !domainInput)

  return (
    <>
      <FormNavigationGuard when={isDirty} />
      <SettingsSection title={t('System Information')}>
        <Form {...form}>
          <fieldset className='min-w-0 space-y-6'>
            <SettingsForm onSubmit={handleSubmit}>
              <SettingsPageFormActions
                onSave={handleSubmit}
                onReset={handleReset}
                isSaving={isSubmitting}
                isResetDisabled={!isDirty}
                isSaveDisabled={
                  !isDirty || (!hasDomainValue && !canClearDomain)
                }
              />
              <FormDirtyIndicator isDirty={isDirty} />

              <SettingsFormGrid>
                <div className='lg:col-span-2'>
                  <h3 className='text-base font-semibold'>
                    {t('Domain Configuration')}
                  </h3>
                </div>
                <SettingsFormGridItem span='full'>
                  <FormField
                    control={form.control}
                    name='domain'
                    render={({ field }) => (
                      <FormItem>
                        <FormLabel>{t('Subdomain')}</FormLabel>
                        <InputGroup>
                          <FormControl>
                            <InputGroupInput
                              placeholder={t('Enter subdomain, e.g. a')}
                              {...field}
                            />
                          </FormControl>
                          {props.site.domain_suffix ? (
                            <InputGroupAddon align='inline-end'>
                              <InputGroupText>
                                .{props.site.domain_suffix}
                              </InputGroupText>
                            </InputGroupAddon>
                          ) : null}
                        </InputGroup>
                        {fullDomain && (
                          <FormDescription className='text-xs break-all'>
                            {fullDomain}
                          </FormDescription>
                        )}
                        <FormMessage />
                      </FormItem>
                    )}
                  />
                </SettingsFormGridItem>
              </SettingsFormGrid>

              <fieldset
                className='min-w-0'
                disabled={!hasDomainValue || isSubmitting}
              >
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
                    name='Logo'
                    render={({ field }) => (
                      <FormItem>
                        <FormLabel>{t('Logo URL')}</FormLabel>
                        <FormControl>
                          <Input
                            placeholder={t('https://example.com/logo.png')}
                            {...field}
                          />
                        </FormControl>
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
                            rows={4}
                            placeholder={t(
                              '© 2025 Your Company. All rights reserved.'
                            )}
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
                            rows={4}
                            placeholder={t(
                              'Enter HTML code (e.g., <p>Contact details...</p>) or a URL (e.g., https://example.com) to embed it as an iframe'
                            )}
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
                              rows={6}
                              placeholder={t('Welcome to {{systemName}}...', {
                                systemName: defaultValues.SystemName || DEFAULT_SYSTEM_NAME,
                              })}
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
                              rows={4}
                              placeholder={t(
                                'Enter customer service contact information'
                              )}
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
                </SettingsFormGrid>
              </fieldset>

              <FormField
                control={form.control}
                name='SiteThemeCustomizationEnabled'
                render={({ field }) => (
                  <FormItem className='flex flex-row items-center justify-between gap-4'>
                    <div className='space-y-0.5'>
                      <FormLabel>{t('Customize theme')}</FormLabel>
                      <FormDescription>
                        {t(
                          "When disabled, the root account's theme is inherited."
                        )}
                      </FormDescription>
                    </div>
                    <FormControl>
                      <Switch
                        checked={field.value}
                        onCheckedChange={field.onChange}
                        disabled={!hasDomainValue || isSubmitting}
                      />
                    </FormControl>
                  </FormItem>
                )}
              />

              <SiteThemeCustomizationSection
                theme={form.watch('SiteThemeCustomization')}
                defaults={defaults}
                disabled={
                  isSubmitting ||
                  !hasDomainValue ||
                  !form.watch('SiteThemeCustomizationEnabled')
                }
                domain={props.site.domain}
                onChange={(nextTheme) =>
                  form.setValue('SiteThemeCustomization', nextTheme, {
                    shouldDirty: true,
                  })
                }
              />
            </SettingsForm>
          </fieldset>
        </Form>
      </SettingsSection>
    </>
  )
}

export function AgentSiteInfo() {
  const { t } = useTranslation()
  const userId = useAuthStore((state) => state.auth.user?.id)
  const queryKey = ['affiliate-site-info', userId] as const
  const query = useQuery({
    queryKey,
    queryFn: async () => {
      const { data } = await api.get<AgentSiteInfoResponse>(endpoint)
      if (!data.success) throw new Error(data.message)
      return data.data
    },
  })

  return (
    <SettingsPageFrame title={t('System Info')}>
      {query.isError ? (
        <ErrorState
          description={query.error.message}
          onRetry={() => void query.refetch()}
        />
      ) : null}
      {query.isPending ? (
        <p className='text-muted-foreground text-sm' role='status'>
          {t('Loading settings...')}
        </p>
      ) : null}
      {query.data ? (
        <AgentSiteForm
          key={`${query.data.domain}:${query.data.domain_suffix}`}
          site={query.data}
          queryKey={queryKey}
        />
      ) : null}
    </SettingsPageFrame>
  )
}
