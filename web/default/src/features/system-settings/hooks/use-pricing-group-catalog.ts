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
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import {
  applyPricingGroupChange,
  getPricingGroupConfiguration,
  type PricingGroupChange,
} from '../api'
import type { PricingGroupCatalog } from '../types'

const catalogKey = ['pricing-group-catalog'] as const

export function usePricingGroupCatalog() {
  return useQuery({
    queryKey: catalogKey,
    queryFn: getPricingGroupConfiguration,
    refetchOnWindowFocus: false,
  })
}

export function usePricingGroupChange(options: {
  onSuccess: (catalog: PricingGroupCatalog, change: PricingGroupChange) => void
  onSettled?: () => void
}) {
  const { t } = useTranslation()

  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: applyPricingGroupChange,
    onSuccess: async (result, change) => {
      if (change.kind === 'group' && change.monitor) {
        await queryClient.invalidateQueries({ queryKey: ['channel-monitors'] })
      }
      queryClient.setQueryData(catalogKey, result)
      options.onSuccess(result, change)
      for (const key of [
        'group-status',
        'pricing',
        'pricing-groups',
        'user-groups',
        'api-key-model-catalog',
      ]) {
        void queryClient.invalidateQueries({ queryKey: [key] })
      }
      if (change.kind !== 'tag' && change.kind !== 'deleteTag') {
        void queryClient.invalidateQueries({
          queryKey: ['admin', 'user-groups'],
        })
        for (const key of [
          'system-options',
          ...(change.kind === 'deleteGroup' ? ['channel-monitors'] : []),
          'pricing-group-metrics',
          'user-models',
        ]) {
          void queryClient.invalidateQueries({ queryKey: [key] })
        }
      }
      const messages = {
        group: t('Group saved'),
        deleteGroup: t('Group deleted'),
        order: t('Group order saved'),
        strategy: t('Strategy saved'),
        deleteStrategy: t('Strategy deleted'),
        tag: t('Tag saved'),
        deleteTag: t('Tag deleted'),
      }
      toast.success(messages[change.kind])
    },
    onError: (error, change) => {
      if (change.kind === 'order') {
        toast.error(
          t(
            'Could not save the order. The original order has been restored. {{error}}',
            { error: error.message }
          )
        )
      }
    },
    onSettled: options.onSettled,
  })
}
