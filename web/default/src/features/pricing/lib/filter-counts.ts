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
import type { PricingData, PricingDisplayModel } from '../types'
import { filterBySearch } from './filters'

export function getFilterCounts(
  models: PricingDisplayModel[],
  filters: {
    search: string
    vendors: readonly string[]
    groups: readonly string[]
    tagIds: readonly number[]
  },
  groupTags: PricingData['group_tags']
): {
  vendorCounts: Map<string, number>
  groupCounts: Map<string, number>
  availableTagIds: Set<number>
} {
  const vendorCounts = new Map<string, number>()
  const groupCounts = new Map<string, number>()
  const availableTagIds = new Set<number>()
  const selectedVendors = new Set(filters.vendors)
  const selectedGroups = new Set(filters.groups)
  const matchingTagGroups = new Set<string>()

  for (const [group, tags] of Object.entries(groupTags)) {
    if (filters.tagIds.every((id) => tags.some((tag) => tag.id === id))) {
      matchingTagGroups.add(group)
    }
  }

  for (const model of filterBySearch(models, filters.search)) {
    const vendor = model.vendor_name || ''
    const matchesVendor =
      selectedVendors.size === 0 || selectedVendors.has(vendor)
    let matchesGroup = false

    for (const { group } of model.display_groups) {
      if (filters.tagIds.length > 0 && !matchingTagGroups.has(group)) continue

      // Facet counts keep other dimensions and allow alternatives in this one.
      if (matchesVendor) {
        groupCounts.set(group, (groupCounts.get(group) || 0) + 1)
      }
      if (selectedGroups.size > 0 && !selectedGroups.has(group)) continue
      matchesGroup = true

      if (matchesVendor) {
        for (const tag of groupTags[group] || []) availableTagIds.add(tag.id)
      }
    }

    if (matchesGroup) {
      vendorCounts.set(vendor, (vendorCounts.get(vendor) || 0) + 1)
    }
  }

  return { vendorCounts, groupCounts, availableTagIds }
}
