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
import { Info } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { SectionPageLayout } from '@/components/layout'
import { Alert, AlertDescription } from '@/components/ui/alert'
import { Label } from '@/components/ui/label'
import { Switch } from '@/components/ui/switch'

import {
  getSubscriptionSettings,
  subscriptionSettingsKey,
  updateSubscriptionSettings,
} from './api'
import { SubscriptionsDialogs } from './components/subscriptions-dialogs'
import { SubscriptionsPrimaryButtons } from './components/subscriptions-primary-buttons'
import {
  SubscriptionsProvider,
  useSubscriptions,
} from './components/subscriptions-provider'
import { SubscriptionsTable } from './components/subscriptions-table'

function SubscriptionsContent() {
  const { t } = useTranslation()
  const { complianceConfirmed, loadFailed, isLoading } = useSubscriptions()
  const queryClient = useQueryClient()
  const settings = useQuery({
    queryKey: subscriptionSettingsKey,
    queryFn: getSubscriptionSettings,
  })
  const updateSettings = useMutation({
    mutationFn: updateSubscriptionSettings,
    onSuccess: (_, allowMixedGroups) => {
      queryClient.setQueryData(subscriptionSettingsKey, {
        allow_mixed_groups: allowMixedGroups,
      })
      toast.success(t('Subscription settings saved'))
    },
    onError: (error) =>
      toast.error(error.message || t('Failed to save subscription settings')),
  })

  return (
    <>
      <SectionPageLayout fixedContent>
        <SectionPageLayout.Title>
          {t('Subscription Management')}
        </SectionPageLayout.Title>
        <SectionPageLayout.Actions>
          <div className='flex items-center gap-2'>
            <Alert variant='default' className='hidden px-3 py-2 sm:flex'>
              <Info className='h-4 w-4' />
              <AlertDescription className='text-xs'>
                {t(
                  'Stripe/Creem requires creating products on the third-party platform and entering the ID'
                )}
              </AlertDescription>
            </Alert>
            <SubscriptionsPrimaryButtons />
          </div>
        </SectionPageLayout.Actions>
        <SectionPageLayout.Content>
          <div className='flex h-full min-h-0 flex-col gap-4'>
            <div className='flex shrink-0 items-center justify-between gap-4 rounded-xl border px-4 py-3'>
              <div className='space-y-1'>
                <Label htmlFor='allow-mixed-groups'>
                  {t('Allow mixed group types')}
                </Label>
                <p className='text-muted-foreground text-xs'>
                  {settings.isError
                    ? t(
                        'Could not load subscription settings. Refresh and try again.'
                      )
                    : t(
                        'When disabled, new or edited API keys can only use one group type. Existing API keys keep their current routing order.'
                      )}
                </p>
              </div>
              <Switch
                id='allow-mixed-groups'
                checked={settings.data?.allow_mixed_groups ?? false}
                disabled={!settings.data || updateSettings.isPending}
                onCheckedChange={(checked) => updateSettings.mutate(checked)}
              />
            </div>
            {loadFailed && (
              <Alert variant='destructive' className='shrink-0'>
                <AlertDescription>
                  {t(
                    'Could not load plans, groups or payment settings. Refresh and try again.'
                  )}
                </AlertDescription>
              </Alert>
            )}
            {!isLoading && !loadFailed && !complianceConfirmed ? (
              <Alert variant='destructive' className='shrink-0'>
                <AlertDescription>
                  {t(
                    'Subscription plan creation and changes are locked until the administrator confirms compliance terms in Payment Gateway settings.'
                  )}
                </AlertDescription>
              </Alert>
            ) : null}
            <div className='min-h-0 flex-1'>
              <SubscriptionsTable />
            </div>
          </div>
        </SectionPageLayout.Content>
      </SectionPageLayout>

      <SubscriptionsDialogs />
    </>
  )
}

export function Subscriptions() {
  return (
    <SubscriptionsProvider>
      <SubscriptionsContent />
    </SubscriptionsProvider>
  )
}
