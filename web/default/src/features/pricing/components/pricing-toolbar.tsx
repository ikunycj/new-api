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
  Check,
  Code,
  Grid2X2,
  FlaskConical,
  RotateCcw,
  Trophy,
  Star,
  Table2,
} from 'lucide-react'
import { useId, useMemo } from 'react'
import { useTranslation } from 'react-i18next'

import { RadioGroup } from '@/components/ui/radio-group'
import { ScrollBar } from '@/components/ui/scroll-area'
import {
  Tooltip,
  TooltipContent,
  TooltipTrigger,
} from '@/components/ui/tooltip'
import { getChannelTypeIcon } from '@/features/channels/lib/channel-utils'
import type { ModelLeaderboardKind } from '@/hooks/use-model-leaderboards'
import { getGroupTagColor, type PricingGroupTag } from '@/lib/group-tags'
import { getLobeIcon } from '@/lib/lobe-icon'
import { cn } from '@/lib/utils'

import {
  SORT_OPTIONS,
  VIEW_MODES,
  type SortOption,
  type ViewMode,
} from '../constants'
import { getFilterCounts } from '../lib/filter-counts'
import { formatGroupRatio, getConfiguredGroupRatio } from '../lib/model-helpers'
import type { PricingData, PricingDisplayModel, PricingVendor } from '../types'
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
  viewMode: ViewMode
  onViewModeChange: (value: ViewMode) => void
  vendorFilters: string[]
  groupFilters: string[]
  tagFilters: number[]
  tagOptions: PricingGroupTag[]
  resultCount: number
  hasActiveFilters: boolean
  onClearFilters: () => void
  onVendorToggle: (value: string) => void
  onGroupToggle: (value: string) => void
  onTagToggle: (value: number) => void
  vendors: PricingVendor[]
  groups: string[]
  groupLabels: Record<string, string>
  groupLogoTypes: Record<string, number>
  groupRemarks: Record<string, string>
  groupRatios: Record<string, number>
  models: PricingDisplayModel[]
  groupTags: PricingData['group_tags']
}

export function SegmentedControl(props: {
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
  'inline-flex h-8 shrink-0 items-center justify-center gap-1.5 rounded-md border px-2.5 text-xs font-medium transition-colors focus-visible:ring-ring/50 focus-visible:ring-2 focus-visible:ring-inset disabled:cursor-not-allowed disabled:opacity-45'

export function PricingToolbar(props: PricingToolbarProps) {
  const { t } = useTranslation()
  const sortingRulesLabelId = useId()
  const filterCounts = useMemo(
    () =>
      getFilterCounts(
        props.models,
        {
          search: props.searchInput,
          vendors: props.vendorFilters,
          groups: props.groupFilters,
          tagIds: props.tagFilters,
        },
        props.groupTags
      ),
    [
      props.models,
      props.searchInput,
      props.vendorFilters,
      props.groupFilters,
      props.tagFilters,
      props.groupTags,
    ]
  )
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
  const sortingOptions = [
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
  ] as const

  const handleViewModeChange = (value: string) => {
    props.onViewModeChange(value as ViewMode)
  }

  return (
    <section className='flex flex-col gap-3'>
      <div className='grid min-w-0 grid-cols-[max-content_minmax(0,1fr)] gap-x-3'>
        <section className={filterRow}>
          <h2
            id={sortingRulesLabelId}
            className='text-muted-foreground text-xs font-semibold'
          >
            {t('Sorting rules')}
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
              const count = filterCounts.vendorCounts.get(vendor.name) || 0
              return (
                <button
                  key={vendor.id}
                  type='button'
                  aria-pressed={selected}
                  disabled={!selected && count === 0}
                  onClick={() => props.onVendorToggle(vendor.name)}
                  className={cn(
                    filterChip,
                    selected
                      ? 'border-primary/50 bg-primary/10 text-foreground'
                      : 'border-border/70 bg-background text-muted-foreground enabled:hover:bg-muted/60 enabled:hover:text-foreground'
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
                  const count = filterCounts.groupCounts.get(group) || 0
                  const ratio = formatGroupRatio(
                    getConfiguredGroupRatio(props.groupRatios, group)
                  )
                  const remark = props.groupRemarks[group]
                  const button = (
                    <button
                      key={group}
                      type='button'
                      aria-pressed={selected}
                      disabled={!selected && count === 0}
                      onClick={() => props.onGroupToggle(group)}
                      className={cn(
                        filterChip,
                        'max-sm:gap-1 max-sm:px-1.5',
                        selected
                          ? 'border-primary/50 bg-primary/10 text-foreground'
                          : 'border-border/70 bg-background text-muted-foreground enabled:hover:bg-muted/60 enabled:hover:text-foreground'
                      )}
                    >
                      <span aria-hidden='true' className='shrink-0'>
                        {getLobeIcon(
                          `${getChannelTypeIcon(props.groupLogoTypes[group])}.Color`,
                          15
                        )}
                      </span>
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

        {props.tagOptions.length > 0 && (
          <section aria-label={t('Group tags')} className={filterRow}>
            <h2 className='text-muted-foreground self-start text-xs leading-10 font-semibold'>
              {t('Group tags')}
            </h2>
            <div
              className='flex max-h-30 min-w-0 [scrollbar-width:thin] flex-wrap items-center gap-1.5 overflow-y-auto overscroll-contain py-1'
              role='group'
              aria-label={t('Group tags')}
            >
              {props.tagOptions.map((tag) => {
                const selected = props.tagFilters.includes(tag.id)
                const color = getGroupTagColor(tag.color)
                return (
                  <button
                    key={tag.id}
                    type='button'
                    aria-pressed={selected}
                    disabled={
                      !selected && !filterCounts.availableTagIds.has(tag.id)
                    }
                    onClick={() => props.onTagToggle(tag.id)}
                    className={cn(
                      filterChip,
                      'max-sm:px-2',
                      selected
                        ? color.className
                        : 'border-border/70 bg-background enabled:hover:bg-muted/60'
                    )}
                    style={
                      selected
                        ? { ...color.style, borderColor: color.dot }
                        : undefined
                    }
                  >
                    {selected ? (
                      <Check aria-hidden='true' className='size-3.5' />
                    ) : (
                      <span
                        className='size-1.75 rounded-full ring-1 ring-current/15 ring-inset'
                        style={{ backgroundColor: color.dot }}
                      />
                    )}
                    {tag.name}
                  </button>
                )
              })}
            </div>
          </section>
        )}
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

        {props.tagOptions.length > 0 && (
          <div className='text-muted-foreground flex flex-wrap items-center gap-3 text-xs'>
            <span
              role='status'
              className='text-foreground font-medium tabular-nums'
            >
              {t('{{count}} models', { count: props.resultCount })}
            </span>
            <button
              type='button'
              onClick={props.onClearFilters}
              disabled={!props.hasActiveFilters && !props.searchInput}
              className='text-primary disabled:text-muted-foreground inline-flex h-8 items-center gap-1 enabled:hover:underline'
            >
              <RotateCcw className='size-3.5' aria-hidden='true' />
              {t('Clear filters')}
            </button>
          </div>
        )}
        <div className='flex flex-wrap items-center gap-2'>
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
