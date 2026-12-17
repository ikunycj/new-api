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
import { useQuery } from '@tanstack/react-query'
import React, { useMemo, useState } from 'react'

import {
  getPricingGroupCatalog,
  PRICING_GROUP_CATALOG_QUERY_KEY,
} from '@/features/system-settings/billing/user-groups-api'
import { getTopupInfo } from '@/features/wallet/api'
import useDialogState from '@/hooks/use-dialog'

import { getAdminPlans } from '../api'
import type { PlanRecord, SubscriptionsDialogType } from '../types'

type SubscriptionsContextType = {
  open: SubscriptionsDialogType | null
  setOpen: (str: SubscriptionsDialogType | null) => void
  currentRow: PlanRecord | null
  setCurrentRow: React.Dispatch<React.SetStateAction<PlanRecord | null>>
  plans: PlanRecord[]
  subscriptionGroups: { value: number; label: string }[]
  isLoading: boolean
  triggerRefresh: () => void
  loadFailed: boolean
  complianceConfirmed: boolean
}

const SubscriptionsContext =
  React.createContext<SubscriptionsContextType | null>(null)

export function SubscriptionsProvider({
  children,
}: {
  children: React.ReactNode
}) {
  const [open, setOpen] = useDialogState<SubscriptionsDialogType>(null)
  const [currentRow, setCurrentRow] = useState<PlanRecord | null>(null)
  const [refreshTrigger, setRefreshTrigger] = useState(0)
  const {
    data: plans = [],
    isLoading,
    isError: plansFailed,
  } = useQuery({
    queryKey: ['admin-subscription-plans', refreshTrigger],
    queryFn: async () => {
      const result = await getAdminPlans()
      if (!result.success || !result.data) throw new Error(result.message)
      return result.data
    },
    placeholderData: (prev) => prev,
  })
  const {
    data: catalog,
    isLoading: catalogLoading,
    isError: catalogFailed,
  } = useQuery({
    queryKey: PRICING_GROUP_CATALOG_QUERY_KEY,
    queryFn: getPricingGroupCatalog,
    staleTime: 0,
  })
  const subscriptionGroups = useMemo(
    () =>
      catalog?.names
        .filter((name) => catalog.groupTypes[name] === 'subscription')
        .map((name) => ({
          value: catalog.groupIds[name],
          label:
            catalog.displayNames[name] && catalog.displayNames[name] !== name
              ? `${catalog.displayNames[name]} (${name})`
              : name,
        })) ?? [],
    [catalog]
  )
  const compliance = useQuery({
    queryKey: ['subscription-payment-compliance'],
    queryFn: async () => {
      const result = await getTopupInfo()
      if (!result.success || !result.data) throw new Error(result.message)
      return result.data.payment_compliance_confirmed === true
    },
    staleTime: 0,
  })

  const triggerRefresh = () => setRefreshTrigger((prev) => prev + 1)

  return (
    <SubscriptionsContext
      value={{
        open,
        setOpen,
        currentRow,
        setCurrentRow,
        plans,
        subscriptionGroups,
        isLoading: isLoading || catalogLoading || compliance.isLoading,
        triggerRefresh,
        loadFailed: plansFailed || catalogFailed || compliance.isError,
        complianceConfirmed: compliance.data === true,
      }}
    >
      {children}
    </SubscriptionsContext>
  )
}

// eslint-disable-next-line react-refresh/only-export-components
export const useSubscriptions = () => {
  const ctx = React.useContext(SubscriptionsContext)
  if (!ctx) {
    throw new Error(
      'useSubscriptions has to be used within <SubscriptionsProvider>'
    )
  }
  return ctx
}
