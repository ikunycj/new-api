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
import { Link } from '@tanstack/react-router'
import {
  BookOpen,
  FileText,
  KeyRound,
  RadioTower,
  type LucideIcon,
} from 'lucide-react'
import { useEffect, useMemo } from 'react'
import { useTranslation } from 'react-i18next'

import {
  CardStaggerContainer,
  CardStaggerItem,
} from '@/components/page-transition'
import { Button } from '@/components/ui/button'
import { getSelf } from '@/lib/api'
import { ROLE } from '@/lib/roles'
import { cn } from '@/lib/utils'
import { useAuthStore } from '@/stores/auth-store'

import { useDashboardContentVisibility } from '../../hooks/use-status-data'
import { AnnouncementsPanel } from './announcements-panel'
import { ApiInfoPanel } from './api-info-panel'
import { FAQPanel } from './faq-panel'
import { PerformanceHealthPanel } from './performance-health-panel'
import { SummaryCards } from './summary-cards'
import { UptimePanel } from './uptime-panel'

interface QuickAction {
  title: string
  description: string
  to: '/keys' | '/channels' | '/usage-logs' | '/pricing'
  icon: LucideIcon
  adminOnly?: boolean
}

function CompactQuickAction(props: { action: QuickAction }) {
  const Icon = props.action.icon

  return (
    <Button
      variant='outline'
      size='sm'
      className='bg-background/70 h-8 min-w-24 scroll-mb-3 gap-1.5 px-2.5'
      render={<Link to={props.action.to} />}
      data-tour={props.action.to === '/pricing' ? 'pricing' : undefined}
      title={props.action.description}
    >
      <Icon data-icon='inline-start' />
      <span>{props.action.title}</span>
    </Button>
  )
}

export function OverviewDashboard() {
  const { t } = useTranslation()
  const user = useAuthStore((state) => state.auth.user)
  const setUser = useAuthStore((state) => state.auth.setUser)
  const {
    apiInfo: showApiInfoPanel,
    announcements: showAnnouncementsPanel,
    faq: showFAQPanel,
    uptimeKuma: showUptimePanel,
  } = useDashboardContentVisibility()

  useEffect(() => {
    if (!user?.id) return

    let disposed = false

    const refreshSelf = async () => {
      if (disposed) return

      const currentUser = useAuthStore.getState().auth.user
      if (!currentUser || currentUser.id !== user.id) return

      try {
        const result = await getSelf()
        if (disposed || !result?.success || !result.data) return

        const latestUser = useAuthStore.getState().auth.user
        if (!latestUser || latestUser.id !== user.id) return

        const refreshedUser = { ...latestUser, ...result.data }
        // The tour may have finished while this refresh was in flight.
        if (
          currentUser.onboarding_required === true &&
          latestUser.onboarding_required === false
        ) {
          refreshedUser.onboarding_required = latestUser.onboarding_required
          refreshedUser.onboarding_version = latestUser.onboarding_version
        }
        const localRequestCount = Number(latestUser.request_count ?? 0)
        const serverRequestCount = Number(result.data.request_count ?? 0)
        if (
          Number.isFinite(localRequestCount) &&
          Number.isFinite(serverRequestCount)
        ) {
          // Server-side batch updates may briefly lag the successful request.
          refreshedUser.request_count = Math.max(
            localRequestCount,
            serverRequestCount
          )
        }
        setUser(refreshedUser)
      } catch {
        // Keep the cached snapshot when the refresh is unavailable.
      }
    }

    void refreshSelf()

    return () => {
      disposed = true
    }
  }, [setUser, user?.id])

  const isAdmin = Boolean(user?.role && user.role >= ROLE.ADMIN)

  const quickActions = useMemo<QuickAction[]>(
    () => [
      {
        title: t('API Keys'),
        description: t('Create a key for your app or service'),
        to: '/keys',
        icon: KeyRound,
      },
      {
        title: t('Channels'),
        description: t('Configure upstream providers and routing.'),
        to: '/channels',
        icon: RadioTower,
        adminOnly: true,
      },
      {
        title: t('Usage Logs'),
        description: t('Inspect requests, errors, and billing details'),
        to: '/usage-logs',
        icon: FileText,
      },
      {
        title: t('Model Square'),
        description: t('Review model rates before scaling traffic'),
        to: '/pricing',
        icon: BookOpen,
      },
    ],
    [t]
  )

  const visibleQuickActions = useMemo(
    () => quickActions.filter((action) => !action.adminOnly || isAdmin),
    [isAdmin, quickActions]
  )

  return (
    <div className='flex flex-col gap-4'>
      <SummaryCards />

      <CardStaggerContainer
        className={cn(
          'grid grid-cols-1 gap-4',
          showUptimePanel && 'xl:grid-cols-[minmax(0,1fr)_22rem]'
        )}
      >
        <div
          className={cn(
            'grid min-w-0 grid-cols-1 gap-4',
            (showApiInfoPanel || showAnnouncementsPanel || showFAQPanel) &&
              'lg:grid-cols-2'
          )}
        >
          <CardStaggerItem className='col-span-full'>
            <PerformanceHealthPanel />
          </CardStaggerItem>
          <CardStaggerItem className='col-span-full flex flex-wrap items-center gap-2'>
            <h3 className='text-muted-foreground me-1 text-sm font-medium'>
              {t('Recommended actions')}
            </h3>
            {visibleQuickActions.map((action) => (
              <CompactQuickAction key={action.title} action={action} />
            ))}
          </CardStaggerItem>
          {showApiInfoPanel && (
            <CardStaggerItem>
              <ApiInfoPanel />
            </CardStaggerItem>
          )}
          {showAnnouncementsPanel && (
            <CardStaggerItem>
              <AnnouncementsPanel />
            </CardStaggerItem>
          )}
          {showFAQPanel && (
            <CardStaggerItem>
              <FAQPanel />
            </CardStaggerItem>
          )}
        </div>
        {showUptimePanel && (
          <CardStaggerItem>
            <UptimePanel />
          </CardStaggerItem>
        )}
      </CardStaggerContainer>
    </div>
  )
}
