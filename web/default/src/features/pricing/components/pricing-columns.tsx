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
import type { ColumnDef } from '@tanstack/react-table'
import { useTranslation } from 'react-i18next'

import { BadgeCell, DataTableColumnHeader } from '@/components/data-table'
import { GroupBadge } from '@/components/group-badge'
import { getLobeIcon } from '@/lib/lobe-icon'

import { DEFAULT_TOKEN_UNIT } from '../constants'
import type { PricingDisplayModel, TokenUnit } from '../types'
import { BasePrice } from './base-price'
import { ModelBillingModeBadge } from './model-billing-mode-badge'
import { GroupTooltip } from './pricing-group-tooltip'

// ----------------------------------------------------------------------------
// Pricing Table Columns
// ----------------------------------------------------------------------------

export interface PricingColumnsOptions {
  groups: PricingDisplayModel['display_groups']
  tokenUnit?: TokenUnit
  priceRate?: number
  usdExchangeRate?: number
  showRechargePrice?: boolean
}

export function usePricingColumns(
  options: PricingColumnsOptions
): ColumnDef<PricingDisplayModel>[] {
  const { t } = useTranslation()
  const {
    tokenUnit = DEFAULT_TOKEN_UNIT,
    priceRate = 1,
    usdExchangeRate = 1,
    showRechargePrice = false,
  } = options

  return [
    // Model column
    {
      accessorKey: 'model_name',
      meta: { label: t('Model') },
      header: ({ column }) => (
        <DataTableColumnHeader column={column} title={t('Model')} />
      ),
      cell: ({ row }) => {
        const model = row.original
        const modelIconKey = model.icon || model.vendor_icon
        const modelIcon = modelIconKey ? getLobeIcon(modelIconKey, 14) : null

        return (
          <div className='flex max-w-full min-w-0 items-center gap-2 max-sm:w-[30vw] max-sm:gap-1'>
            {modelIcon}
            <span className='font-mono text-sm font-medium max-sm:wrap-anywhere max-sm:whitespace-normal sm:truncate'>
              {model.model_name}
            </span>
          </div>
        )
      },
      minSize: 200,
    },

    {
      accessorKey: 'leaderboard_score',
      header: t('Score'),
      cell: ({ row }) => (
        <span className='text-sm font-medium tabular-nums'>
          {row.original.leaderboard_score?.toFixed(1) ?? '—'}
        </span>
      ),
      size: 72,
      enableSorting: false,
    },

    {
      id: 'price',
      header: () => (
        <span className='inline-flex items-baseline gap-1.5 whitespace-nowrap'>
          {t('Price')}
          <span className='text-muted-foreground/80 text-xs! font-normal'>
            {t('Our price')}/{t('Official list price')}
          </span>
        </span>
      ),
      cell: ({ row }) => (
        <BasePrice
          model={row.original}
          showTokenUnit={false}
          tokenUnit={tokenUnit}
          showRechargePrice={showRechargePrice}
          priceRate={priceRate}
          usdExchangeRate={usdExchangeRate}
        />
      ),
      size: 255,
      enableSorting: false,
    },

    {
      accessorKey: 'release_date',
      header: t('Release date'),
      cell: ({ row }) => (
        <span className='text-muted-foreground text-xs whitespace-nowrap tabular-nums'>
          {row.original.release_date || '—'}
        </span>
      ),
      size: 112,
      enableSorting: false,
    },

    // Type column
    {
      accessorKey: 'quota_type',
      header: t('Type'),
      cell: ({ row }) => (
        <ModelBillingModeBadge model={row.original} className='-ml-1.5' />
      ),
      size: 110,
      enableSorting: false,
    },

    {
      accessorKey: 'display_group',
      header: () => (
        <GroupTooltip groups={options.groups}>{t('Groups')}</GroupTooltip>
      ),
      cell: ({ row }) => {
        const model = row.original
        return (
          <BadgeCell>
            <GroupTooltip groups={model.display_groups}>
              <GroupBadge
                group={model.display_group}
                label={model.display_group_label}
                ratio={model.display_group_ratio}
                size='sm'
                title=''
              />
              {model.display_groups.length > 1 && (
                <span className='text-muted-foreground text-xs!'>
                  +{model.display_groups.length - 1}
                </span>
              )}
            </GroupTooltip>
          </BadgeCell>
        )
      },
      size: 150,
      enableSorting: false,
    },
  ]
}
