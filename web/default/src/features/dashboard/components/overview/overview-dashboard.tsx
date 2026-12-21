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
import { useEffect } from 'react'

import {
  CardStaggerContainer,
  CardStaggerItem,
} from '@/components/page-transition'
import { getSelf } from '@/lib/api'
import { cn } from '@/lib/utils'
import { useAuthStore } from '@/stores/auth-store'

import { useDashboardContentVisibility } from '../../hooks/use-status-data'
import { ApiInfoPanel } from './api-info-panel'
import { FAQPanel } from './faq-panel'
import { PerformanceHealthPanel } from './performance-health-panel'
import { SummaryCards } from './summary-cards'
import { UptimePanel } from './uptime-panel'

export function OverviewDashboard() {
  const user = useAuthStore((state) => state.auth.user)
  const setUser = useAuthStore((state) => state.auth.setUser)
  const {
    apiInfo: showApiInfoPanel,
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
            (showApiInfoPanel || showFAQPanel) && 'lg:grid-cols-2'
          )}
        >
          <CardStaggerItem className='col-span-full'>
            <PerformanceHealthPanel />
          </CardStaggerItem>
          {showApiInfoPanel && (
            <CardStaggerItem>
              <ApiInfoPanel />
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
