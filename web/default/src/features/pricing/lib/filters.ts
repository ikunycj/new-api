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
import type { PricingGroupTag } from '@/lib/group-tags'
import { sortModelsByRank } from '@/lib/model-sort'

import { QUOTA_TYPE_VALUES, SORT_OPTIONS, type SortOption } from '../constants'
import type { PricingData, PricingDisplayModel, PricingModel } from '../types'
import { getBasePricingTier, isDynamicPricingModel } from './dynamic-price'
import { calculateTokenPrice } from './price'

// ----------------------------------------------------------------------------
// Filter Utilities
// ----------------------------------------------------------------------------

/**
 * Filter models by search query
 */
export function filterBySearch(
  models: PricingDisplayModel[],
  query: string
): PricingDisplayModel[] {
  if (!query) return models

  const lowerQuery = query.trim().toLowerCase()
  if (!lowerQuery) return models

  return models.filter(
    (m) =>
      m.model_name?.toLowerCase().includes(lowerQuery) ||
      m.vendor_name?.toLowerCase().includes(lowerQuery) ||
      m.enable_groups?.some((group) => group.toLowerCase().includes(lowerQuery))
  )
}

/**
 * Filter models by vendor
 */
function filterByVendor(
  models: PricingDisplayModel[],
  vendors: readonly string[]
): PricingDisplayModel[] {
  if (vendors.length === 0) return models
  const selectedVendors = new Set(vendors)
  return models.filter((model) => selectedVendors.has(model.vendor_name || ''))
}

export function getGroupTagOptions(
  availableGroups: string[],
  groupTags: PricingData['group_tags']
): PricingGroupTag[] {
  const options = new Map<number, PricingGroupTag>()
  for (const group of availableGroups) {
    for (const tag of groupTags[group] ?? []) options.set(tag.id, tag)
  }
  return [...options.values()]
}

// All selected tags must belong to the same visible pricing group.
export function getMatchingGroups(
  availableGroups: string[],
  groupTags: PricingData['group_tags'],
  groups: string[],
  tagIds: number[]
): string[] {
  if (!tagIds.length) return groups
  return availableGroups.filter((group) => {
    if (groups.length && !groups.includes(group)) return false
    const groupTagIds = new Set(groupTags[group]?.map((tag) => tag.id))
    return tagIds.every((id) => groupTagIds.has(id))
  })
}

/**
 * Filter models by group
 */
export function filterByGroup<T extends PricingModel>(
  models: T[],
  groups: readonly string[]
): T[] {
  if (groups.length === 0) return models
  const selectedGroups = new Set(groups)
  return models.filter((model) =>
    model.enable_groups?.some((group) => selectedGroups.has(group))
  )
}

function getModelInputPrice(model: PricingDisplayModel): number | undefined {
  if (isDynamicPricingModel(model)) {
    const tier = getBasePricingTier(model)
    if (
      tier?.billingUnit === 'token' &&
      typeof tier.inputPrice === 'number' &&
      tier.inputPrice > 0
    ) {
      return tier.inputPrice * model.display_group_ratio
    }
    return undefined
  }

  if (model.quota_type === QUOTA_TYPE_VALUES.TOKEN) {
    return calculateTokenPrice(model, 'input', model.display_group_ratio)
  }
}

/**
 * Sort models by specified option
 */
export function sortModels(
  models: PricingDisplayModel[],
  sortBy: SortOption,
  rankedModelOrder: readonly string[] = []
): PricingDisplayModel[] {
  if (sortBy === SORT_OPTIONS.PRICE_LOW || sortBy === SORT_OPTIONS.PRICE_HIGH) {
    const direction = sortBy === SORT_OPTIONS.PRICE_LOW ? 1 : -1
    return models
      .map((model) => ({ model, price: getModelInputPrice(model) }))
      .sort((a, b) => {
        if (a.price === b.price) return 0
        if (a.price === undefined) return 1
        if (b.price === undefined) return -1
        return direction * (a.price - b.price)
      })
      .map(({ model }) => model)
  }

  switch (sortBy) {
    case SORT_OPTIONS.OVERALL:
    case SORT_OPTIONS.CODING:
    case SORT_OPTIONS.REASONING:
    case SORT_OPTIONS.PROFESSIONAL:
    case SORT_OPTIONS.KNOWLEDGE:
    case SORT_OPTIONS.BEST_VALUE:
      return sortModelsByRank(
        models,
        rankedModelOrder,
        (model) => model.model_name || ''
      )
    case SORT_OPTIONS.NAME:
      return [...models].sort((a, b) =>
        (a.model_name || '').localeCompare(b.model_name || '')
      )
  }
}

/**
 * Apply all filters and sorting to models
 */
export function filterAndSortModels(
  models: PricingDisplayModel[],
  filters: {
    search: string
    vendors: readonly string[]
    groups: readonly string[]
    sortBy: SortOption
  },
  rankedModelOrder: readonly string[] = []
): PricingDisplayModel[] {
  let result = filterBySearch(models, filters.search)
  result = filterByVendor(result, filters.vendors)
  if (filters.groups.length) {
    const selectedGroups = new Set(filters.groups)
    result = result.flatMap((model) => {
      // Visible groups are ordered by price, so the first match is the
      // summary price shared by cards, tables, leaderboards, and sorting.
      const lowest = model.display_groups.find(({ group }) =>
        selectedGroups.has(group)
      )
      if (!lowest) return []
      return [
        {
          ...model,
          display_group: lowest.group,
          display_group_label: lowest.label,
          display_group_ratio: lowest.ratio,
        },
      ]
    })
  }
  return sortModels(result, filters.sortBy, rankedModelOrder)
}

/**
 * Parse tags from comma-separated string
 */
export function parseTags(tagsString?: string): string[] {
  if (!tagsString) return []
  return tagsString
    .split(/[,;|\s]+/)
    .map((t) => t.trim())
    .filter(Boolean)
}
