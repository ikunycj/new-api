import { useQuery, useQueryClient } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { ErrorState } from '@/components/error-state'
import { SettingsPageFrame } from '@/features/system-settings/components/settings-page'
import { SystemInfoSection } from '@/features/system-settings/general/system-info-section'
import { api } from '@/lib/api'
import type { ThemeCustomization } from '@/lib/theme-customization'
import { useAuthStore } from '@/stores/auth-store'

type AgentSiteInfoResponse = {
  success: boolean
  message: string
  data: {
    domain: string
    values: {
      SystemName: string
      Logo: string
      Footer: string
      About: string
      HomePageContent: string
      CustomerService: string
      ServerAddress: string
      TopUpLink: string
      'legal.user_agreement': string
      'legal.privacy_policy': string
      SiteThemeCustomization: ThemeCustomization
    }
  }
}

const endpoint = '/api/affiliate/site-info'

export function AgentSiteInfo() {
  const { t } = useTranslation()
  const client = useQueryClient()
  const userId = useAuthStore((state) => state.auth.user?.id)
  const queryKey = ['affiliate-site-info', userId]
  const query = useQuery({
    queryKey,
    queryFn: async () => {
      const { data } = await api.get<AgentSiteInfoResponse>(endpoint)
      if (!data.success) throw new Error(data.message)
      return data.data
    },
  })
  const site = query.data

  return (
    <SettingsPageFrame title={t('System Info')}>
      {query.isError && (
        <ErrorState
          description={query.error.message}
          onRetry={() => void query.refetch()}
        />
      )}
      {query.isPending && (
        <p role='status'>{t('Loading settings...')}</p>
      )}
      {site && !query.isError && (
        <>
          <p className='text-muted-foreground text-sm'>
            {site.domain
              ? t('Changes apply only to {{domain}}.', { domain: site.domain })
              : t(
                  'An administrator must assign a unique subdomain before you can edit these settings.'
                )}
          </p>
          <SystemInfoSection
            key={site.domain}
            defaultValues={{
              ...site.values,
              legal: {
                user_agreement: site.values['legal.user_agreement'],
                privacy_policy: site.values['legal.privacy_policy'],
              },
            }}
            agentSite={{
              domain: site.domain,
              theme: site.values.SiteThemeCustomization,
              save: async (values) => {
                try {
                  const { data } = await api.put<AgentSiteInfoResponse>(
                    endpoint,
                    { domain: site.domain, values }
                  )
                  if (!data.success) {
                    void query.refetch()
                    return false
                  }
                  client.setQueryData(queryKey, data.data)
                  if (window.location.hostname === site.domain) {
                    void client.invalidateQueries({ queryKey: ['status'] })
                  }
                  toast.success(t('Setting updated successfully'))
                  return true
                } catch {
                  // The shared API client reports HTTP errors.
                  return false
                }
              },
            }}
          />
        </>
      )}
    </SettingsPageFrame>
  )
}
