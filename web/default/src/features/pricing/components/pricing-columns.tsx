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
import { GroupTags } from '@/components/group-tags'
import { Button } from '@/components/ui/button'
import { getLobeIcon } from '@/lib/lobe-icon'
import { cn } from '@/lib/utils'

import { DEFAULT_TOKEN_UNIT } from '../constants'
import type {
  PricingDisplayModel,
  PricingGroupSelection,
  TokenUnit,
} from '../types'
import { BasePrice } from './base-price'
import { ModelBillingModeBadge } from './model-billing-mode-badge'
import { GroupTooltip } from './pricing-group-tooltip'

// ----------------------------------------------------------------------------
// Pricing Table Columns
// ----------------------------------------------------------------------------

export interface PricingColumnsOptions {
  onModelDetails?: (modelName: string) => void
  groups: PricingDisplayModel['display_groups']
  groupSelection: PricingGroupSelection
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
  const { tags, matchingGroups, selectedIds } = options.groupSelection
  const hasTags = Object.values(tags).some((groupTags) => groupTags.length)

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
            <div className='min-w-0'>
              <span className='block font-mono text-sm font-medium max-sm:wrap-anywhere max-sm:whitespace-normal sm:truncate'>
                {model.model_name}
              </span>
              {options.onModelDetails && (
                <Button
                  variant='link'
                  size='xs'
                  className='h-auto px-0 text-xs'
                  onClick={(event) => {
                    event.stopPropagation()
                    options.onModelDetails?.(model.model_name)
                  }}
                >
                  {t('View details')}
                </Button>
              )}
            </div>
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
        <GroupTooltip groups={options.groups} groupTags={tags}>
          {t('Groups')}
        </GroupTooltip>
      ),
      cell: ({ row }) => {
        const model = row.original
        const visible = model.display_groups.filter(
          ({ group }) => group === model.display_group
        )
        const remaining = model.display_groups.length - visible.length
        return (
          <BadgeCell
            className={cn(
              'flex-col items-stretch',
              hasTags && 'w-full min-w-64'
            )}
          >
            {visible.map(({ group, label, ratio }, index) => (
              <div
                key={group}
                className={cn(
                  'flex min-w-0 items-center gap-1.5',
                  matchingGroups?.includes(group) &&
                    'bg-primary/5 rounded-md p-1'
                )}
              >
                <GroupTooltip groups={model.display_groups} groupTags={tags}>
                  <GroupBadge
                    group={group}
                    label={label}
                    ratio={ratio}
                    size='sm'
                    title=''
                  />
                  {index === 0 && remaining > 0 && (
                    <span className='text-muted-foreground text-xs!'>
                      +{remaining}
                    </span>
                  )}
                </GroupTooltip>
                {tags[group]?.length > 0 && (
                  <GroupTags
                    tags={tags[group]}
                    selectedIds={selectedIds}
                    className='min-w-8 flex-1 [contain:inline-size]'
                  />
                )}
              </div>
            ))}
          </BadgeCell>
        )
      },
      size: hasTags ? 280 : 150,
      enableSorting: false,
    },
  ]
}
