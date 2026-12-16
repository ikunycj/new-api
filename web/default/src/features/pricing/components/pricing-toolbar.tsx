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
import { Radio } from '@base-ui/react/radio'
import { ScrollArea } from '@base-ui/react/scroll-area'
import {
  ArrowDownAZ,
  ArrowDownNarrowWide,
  ArrowDownWideNarrow,
  ArrowUpRight,
  BookOpen,
  BriefcaseBusiness,
  ChartScatter,
  Code,
  Grid2X2,
  FlaskConical,
  Trophy,
  Star,
  Table2,
} from 'lucide-react'
import { useId } from 'react'
import { useTranslation } from 'react-i18next'

import { RadioGroup } from '@/components/ui/radio-group'
import { ScrollBar } from '@/components/ui/scroll-area'
import {
  Tooltip,
  TooltipContent,
  TooltipTrigger,
} from '@/components/ui/tooltip'
import type { ModelLeaderboardKind } from '@/hooks/use-model-leaderboards'
import { getLobeIcon } from '@/lib/lobe-icon'
import { cn } from '@/lib/utils'

import {
  PRICING_CURRENCIES,
  SORT_OPTIONS,
  VIEW_MODES,
  type PricingCurrency,
  type SortOption,
  type ViewMode,
} from '../constants'
import { formatGroupRatio, getConfiguredGroupRatio } from '../lib/model-helpers'
import type { PricingModel, PricingVendor } from '../types'
import { SearchBar } from './search-bar'

type SegmentOption = {
  value: string
  label?: React.ReactNode
  icon?: React.ComponentType<{ className?: string }>
  tooltip?: string
}

export interface PricingToolbarProps {
  searchInput: string
  onSearchChange: (value: string) => void
  onClearSearch: () => void
  sortingRule: SortOption
  leaderboardKind?: ModelLeaderboardKind
  onSortingRuleChange: (value: SortOption) => void
  displayCurrency: PricingCurrency
  onCurrencyChange: (value: PricingCurrency) => void
  viewMode: ViewMode
  onViewModeChange: (value: ViewMode) => void
  vendorFilters: string[]
  groupFilters: string[]
  onVendorToggle: (value: string) => void
  onGroupToggle: (value: string) => void
  vendors: PricingVendor[]
  groups: string[]
  groupLabels: Record<string, string>
  groupRemarks: Record<string, string>
  groupRatios: Record<string, number>
  models: PricingModel[]
}

function SegmentedControl(props: {
  options: SegmentOption[]
  value: string
  onChange: (value: string) => void
  ariaLabel: string
}) {
  return (
    <div
      role='group'
      aria-label={props.ariaLabel}
      className='bg-muted/60 inline-flex h-8 shrink-0 items-center rounded-lg border p-0.5'
    >
      {props.options.map((option) => {
        const Icon = option.icon
        const isActive = option.value === props.value
        const button = (
          <button
            key={option.value}
            type='button'
            onClick={() => props.onChange(option.value)}
            aria-label={option.tooltip}
            aria-pressed={isActive}
            className={cn(
              'inline-flex h-full items-center justify-center rounded-md text-xs font-medium transition-all',
              Icon && !option.label ? 'w-7' : 'gap-1 px-2 sm:px-3',
              isActive
                ? 'bg-primary text-primary-foreground shadow-sm'
                : 'text-muted-foreground hover:text-foreground'
            )}
          >
            {Icon && <Icon className='size-3.5' />}
            {option.label}
          </button>
        )

        if (!option.tooltip) {
          return button
        }

        return (
          <Tooltip key={option.value}>
            <TooltipTrigger render={button} />
            <TooltipContent side='bottom' className='text-xs'>
              {option.tooltip}
            </TooltipContent>
          </Tooltip>
        )
      })}
    </div>
  )
}

const filterRow = 'col-span-full grid grid-cols-subgrid items-center'
const filterChips =
  'flex min-w-0 flex-nowrap items-center gap-1.5 py-1 whitespace-nowrap'
const filterOptions = `${filterChips} overflow-x-auto overscroll-x-contain [scrollbar-width:thin]`
const filterChip =
  'inline-flex h-8 shrink-0 items-center justify-center gap-1.5 rounded-md border px-2.5 text-xs font-medium transition-colors focus-visible:ring-ring/50 focus-visible:ring-2 focus-visible:ring-inset'

export function PricingToolbar(props: PricingToolbarProps) {
  const { t } = useTranslation()
  const sortingRulesLabelId = useId()
  const isFrontier = props.viewMode === VIEW_MODES.FRONTIER
  const rankings = [
    { value: SORT_OPTIONS.OVERALL, label: t('Overall ranking'), icon: Trophy },
    { value: SORT_OPTIONS.CODING, label: t('Coding ranking'), icon: Code },
    {
      value: SORT_OPTIONS.REASONING,
      label: t('Research ranking'),
      icon: FlaskConical,
    },
    {
      value: SORT_OPTIONS.PROFESSIONAL,
      label: t('Professional work ranking'),
      icon: BriefcaseBusiness,
    },
    {
      value: SORT_OPTIONS.KNOWLEDGE,
      label: t('Knowledge Q&A ranking'),
      icon: BookOpen,
    },
  ] as const
  const sortingOptions = isFrontier
    ? rankings
    : ([
        { value: SORT_OPTIONS.BEST_VALUE, label: t('Best Value'), icon: Star },
        ...rankings,
        {
          value: SORT_OPTIONS.PRICE_LOW,
          label: t('Price: Low to High'),
          icon: ArrowDownNarrowWide,
        },
        {
          value: SORT_OPTIONS.PRICE_HIGH,
          label: t('Price: High to Low'),
          icon: ArrowDownWideNarrow,
        },
        { value: SORT_OPTIONS.NAME, label: t('Name'), icon: ArrowDownAZ },
      ] as const)

  const handleViewModeChange = (value: string) => {
    props.onViewModeChange(value as ViewMode)
  }

  const handleCurrencyChange = (value: string) => {
    props.onCurrencyChange(value as PricingCurrency)
  }

  return (
    <section className='flex flex-col gap-3'>
      <div className='grid min-w-0 grid-cols-[max-content_minmax(0,1fr)] gap-x-3'>
        <section className={filterRow}>
          <h2
            id={sortingRulesLabelId}
            className='text-muted-foreground text-xs font-semibold'
          >
            {isFrontier ? t('Score ranking') : t('Sorting rules')}
          </h2>
          <RadioGroup
            aria-labelledby={sortingRulesLabelId}
            value={props.sortingRule}
            onValueChange={(value) => {
              const option = sortingOptions.find(
                (option) => option.value === value
              )
              if (option) props.onSortingRuleChange(option.value)
            }}
            className={filterOptions}
          >
            {sortingOptions.map(({ value, label, icon: Icon }) => (
              <Radio.Root
                key={value}
                value={value}
                className={cn(
                  filterChip,
                  'group border-border/70 bg-background text-muted-foreground hover:bg-muted/60 hover:text-foreground data-checked:border-primary/50 data-checked:bg-primary/10 data-checked:text-foreground outline-none'
                )}
              >
                <Icon
                  aria-hidden='true'
                  className='group-data-checked:text-primary size-3.5 shrink-0'
                />
                {label}
              </Radio.Root>
            ))}
          </RadioGroup>
        </section>

        <section aria-label={t('Vendor')} className={filterRow}>
          <h2 className='text-muted-foreground text-xs font-semibold'>
            {t('Vendor')}
          </h2>
          <div className={filterOptions} role='group'>
            {props.vendors.map((vendor) => {
              const selected = props.vendorFilters.includes(vendor.name)
              const count = props.models.filter(
                (model) => model.vendor_name === vendor.name
              ).length
              if (count === 0) return null
              return (
                <button
                  key={vendor.id}
                  type='button'
                  aria-pressed={selected}
                  onClick={() => props.onVendorToggle(vendor.name)}
                  className={cn(
                    filterChip,
                    selected
                      ? 'border-primary/50 bg-primary/10 text-foreground'
                      : 'border-border/70 bg-background text-muted-foreground hover:bg-muted/60 hover:text-foreground'
                  )}
                >
                  {vendor.icon && (
                    <span className='shrink-0'>
                      {getLobeIcon(vendor.icon, 15)}
                    </span>
                  )}
                  <span className='max-w-40 truncate'>{vendor.name}</span>
                  <span className='text-xs tabular-nums opacity-70'>
                    {count}
                  </span>
                </button>
              )
            })}
          </div>
        </section>

        <section aria-label={t('Pricing group')} className={filterRow}>
          <h2 className='text-muted-foreground self-start text-xs leading-10 font-semibold'>
            {t('Pricing group')}
          </h2>
          <ScrollArea.Root className='min-w-0 data-[has-overflow-x]:pb-2.5'>
            <ScrollArea.Viewport
              role='group'
              aria-label={t('Pricing group')}
              className='overscroll-x-contain'
            >
              <ScrollArea.Content className={filterChips}>
                {props.groups.map((group) => {
                  const selected = props.groupFilters.includes(group)
                  const count = props.models.filter((model) =>
                    model.enable_groups?.includes(group)
                  ).length
                  const ratio = formatGroupRatio(
                    getConfiguredGroupRatio(props.groupRatios, group)
                  )
                  const remark = props.groupRemarks[group]
                  const button = (
                    <button
                      key={group}
                      type='button'
                      aria-pressed={selected}
                      onClick={() => props.onGroupToggle(group)}
                      className={cn(
                        filterChip,
                        selected
                          ? 'border-primary/50 bg-primary/10 text-foreground'
                          : 'border-border/70 bg-background text-muted-foreground hover:bg-muted/60 hover:text-foreground'
                      )}
                    >
                      <span className='max-w-48 truncate'>
                        {props.groupLabels[group] || group}
                      </span>
                      {ratio && (
                        <span className='bg-muted text-muted-foreground rounded px-1.5 py-0.5 text-xs tabular-nums'>
                          {ratio}
                        </span>
                      )}
                      <span className='text-xs tabular-nums opacity-70'>
                        {count}
                      </span>
                    </button>
                  )
                  if (!remark) return button
                  return (
                    <Tooltip key={group}>
                      <TooltipTrigger render={button} closeOnClick={false} />
                      <TooltipContent
                        side='top'
                        className='max-w-72 wrap-anywhere whitespace-pre-wrap'
                      >
                        {remark}
                      </TooltipContent>
                    </Tooltip>
                  )
                })}
              </ScrollArea.Content>
            </ScrollArea.Viewport>
            <ScrollBar
              orientation='horizontal'
              className='bg-muted *:bg-muted-foreground/70 hover:*:bg-muted-foreground rounded-full'
            />
          </ScrollArea.Root>
        </section>
      </div>

      <div className='border-border/70 flex flex-wrap items-center gap-2 border-t pt-3'>
        <div className='flex min-w-0 grow basis-80 items-center gap-3'>
          <SearchBar
            value={props.searchInput}
            onChange={props.onSearchChange}
            onClear={props.onClearSearch}
            className='w-full max-w-56 min-w-0'
          />
          <a
            href={
              props.leaderboardKind && props.leaderboardKind !== 'overall'
                ? `https://aihot.news/leaderboard/category/${props.leaderboardKind}`
                : 'https://aihot.news/leaderboard'
            }
            target='_blank'
            rel='noreferrer'
            className='text-muted-foreground hover:text-foreground inline-flex shrink-0 items-center gap-0.5 text-xs whitespace-nowrap underline-offset-4 hover:underline'
          >
            {t('Model rankings')}
            <ArrowUpRight aria-hidden='true' className='size-3.5' />
          </a>
        </div>

        <div className='flex flex-wrap items-center gap-2'>
          <SegmentedControl
            options={[
              { value: PRICING_CURRENCIES.CNY, label: '¥ CNY' },
              { value: PRICING_CURRENCIES.USD, label: '$ USD' },
            ]}
            value={props.displayCurrency}
            onChange={handleCurrencyChange}
            ariaLabel={t('Currency')}
          />

          <SegmentedControl
            options={[
              {
                value: VIEW_MODES.CARD,
                icon: Grid2X2,
                tooltip: t('Card view'),
              },
              {
                value: VIEW_MODES.TABLE,
                icon: Table2,
                tooltip: t('Table view'),
              },
              {
                value: VIEW_MODES.FRONTIER,
                icon: ChartScatter,
                tooltip: t('Price vs. score'),
                label: (
                  <>
                    <span className='hidden sm:inline'>
                      {t('Price vs. score')}
                    </span>
                    <span className='sm:hidden'>{t('Chart')}</span>
                  </>
                ),
              },
            ]}
            value={props.viewMode}
            onChange={handleViewModeChange}
            ariaLabel={t('View mode')}
          />
        </div>
      </div>
    </section>
  )
}
