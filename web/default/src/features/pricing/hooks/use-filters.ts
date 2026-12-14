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
import { useNavigate, useSearch } from '@tanstack/react-router'
import { useMemo, useCallback, useState } from 'react'

import { useModelLeaderboards } from '@/hooks/use-model-leaderboards'
import { useDisplayCurrency } from '@/lib/currency'
import { useSystemConfigStore } from '@/stores/system-config-store'

import {
  LEADERBOARD_SORTS,
  SORT_OPTIONS,
  DEFAULT_TOKEN_UNIT,
  VIEW_MODES,
  type SortOption,
  type ViewMode,
} from '../constants'
import { filterAndSortModels } from '../lib/filters'
import type { PricingDisplayModel, TokenUnit } from '../types'

type FilterState = {
  search?: string
  vendors?: string[]
  groups?: string[]
  tokenUnit?: TokenUnit
}

function parseSearchValues(value?: string): string[] | undefined {
  const values = value
    ?.split(',')
    .map((item) => item.trim())
    .filter(Boolean)
  return values && values.length > 0 ? values : undefined
}

export function useFilters(models: PricingDisplayModel[]) {
  const { data: leaderboards, isPending: loadingLeaderboards } =
    useModelLeaderboards()
  const search = useSearch({ from: '/pricing/' })
  const navigate = useNavigate({ from: '/pricing/' })
  const [filterState, setFilterState] = useState<FilterState>(() => ({
    search: search.search,
    vendors: parseSearchValues(search.vendor),
    groups: parseSearchValues(search.group),
    tokenUnit: search.tokenUnit,
  }))

  const searchInput = filterState.search || ''
  const viewMode = search.view ?? VIEW_MODES.TABLE
  const leaderboardKind =
    Object.values(LEADERBOARD_SORTS).find((kind) => kind === search.sort) ??
    (viewMode === VIEW_MODES.FRONTIER ? LEADERBOARD_SORTS.OVERALL : undefined)
  const sortBy = leaderboardKind ?? search.sort ?? SORT_OPTIONS.BEST_VALUE
  const boards = leaderboards?.boards
  const leaderboardEntries =
    boards?.[leaderboardKind ?? LEADERBOARD_SORTS.OVERALL]
  const scores = useMemo(() => {
    const byModel = new Map<string, number>()
    const rankedEntries = [...(leaderboardEntries ?? [])].sort(
      (a, b) => a.rank - b.rank
    )
    for (const entry of rankedEntries) {
      for (const id of entry.model_ids ?? []) {
        byModel.set(id, entry.score)
      }
    }
    return byModel
  }, [leaderboardEntries])
  const releaseDates = useMemo(() => {
    const dates = new Map<string, string>()
    for (const entries of Object.values(boards ?? {})) {
      for (const entry of entries) {
        if (!entry.release_date) continue
        for (const id of entry.model_ids ?? []) {
          dates.set(id, entry.release_date)
        }
      }
    }
    return dates
  }, [boards])
  const recommendedModels = leaderboards?.recommended_models
  const rankedModelOrder = useMemo(
    () =>
      sortBy === SORT_OPTIONS.BEST_VALUE
        ? (recommendedModels ?? [])
        : [...scores.keys()],
    [sortBy, recommendedModels, scores]
  )
  const vendorFilters = useMemo(
    () => filterState.vendors ?? [],
    [filterState.vendors]
  )
  const groupFilters = useMemo(
    () => filterState.groups ?? [],
    [filterState.groups]
  )
  const tokenUnit: TokenUnit =
    filterState.tokenUnit === 'K' ? 'K' : DEFAULT_TOKEN_UNIT
  const displayCurrency = useDisplayCurrency(search.currency)

  const updateFilters = useCallback((updates: Record<string, unknown>) => {
    setFilterState((prev) => {
      const next: Record<string, unknown> = { ...prev, ...updates }
      for (const key of Object.keys(next)) {
        if (next[key] === undefined || next[key] === null) {
          delete next[key]
        }
      }
      return next as FilterState
    })
  }, [])

  const setSearchInput = useCallback(
    (v: string) => updateFilters({ search: v || undefined }),
    [updateFilters]
  )
  const setSortingRule = useCallback(
    (sort: SortOption) => {
      void navigate({
        search: (previous) => ({ ...previous, sort }),
        replace: true,
        resetScroll: false,
      })
    },
    [navigate]
  )
  const toggleSelection = useCallback(
    (key: 'vendors' | 'groups', value: string) => {
      setFilterState((previous) => {
        const current = previous[key] || []
        const next = current.includes(value)
          ? current.filter((item) => item !== value)
          : [...current, value]

        return { ...previous, [key]: next.length > 0 ? next : undefined }
      })
    },
    []
  )
  const toggleVendorFilter = useCallback(
    (value: string) => toggleSelection('vendors', value),
    [toggleSelection]
  )
  const toggleGroupFilter = useCallback(
    (value: string) => toggleSelection('groups', value),
    [toggleSelection]
  )
  const setTokenUnit = useCallback(
    (v: TokenUnit) =>
      updateFilters({ tokenUnit: v === DEFAULT_TOKEN_UNIT ? undefined : v }),
    [updateFilters]
  )
  const setDisplayCurrency = useSystemConfigStore(
    (state) => state.setPreferredCurrency
  )
  const setViewMode = useCallback(
    (v: ViewMode) => {
      void navigate({
        search: (previous) => ({
          ...previous,
          view: v === VIEW_MODES.TABLE ? undefined : v,
        }),
        replace: true,
        resetScroll: false,
      })
    },
    [navigate]
  )

  const filteredModels = useMemo(() => {
    if (!models || models.length === 0) return []

    const filtered = filterAndSortModels(
      models,
      {
        search: searchInput,
        vendors: vendorFilters,
        groups: groupFilters,
        sortBy,
      },
      rankedModelOrder
    )
    if (viewMode === VIEW_MODES.CARD) return filtered
    return filtered.map((model) => ({
      ...model,
      release_date: model.release_date || releaseDates.get(model.model_name),
      leaderboard_score: scores.get(model.model_name),
    }))
  }, [
    models,
    viewMode,
    releaseDates,
    scores,
    searchInput,
    vendorFilters,
    groupFilters,
    sortBy,
    rankedModelOrder,
  ])

  const hasActiveFilters = vendorFilters.length > 0 || groupFilters.length > 0

  const clearFilters = useCallback(() => {
    updateFilters({
      vendors: undefined,
      groups: undefined,
    })
  }, [updateFilters])

  const clearSearch = useCallback(() => {
    updateFilters({ search: undefined })
  }, [updateFilters])

  return {
    searchInput,
    sortingRule: sortBy,
    leaderboardKind,
    loadingLeaderboards,
    leaderboardUnavailable: Boolean(
      leaderboardKind && !loadingLeaderboards && !rankedModelOrder.length
    ),
    vendorFilters,
    groupFilters,
    tokenUnit,
    displayCurrency,
    viewMode,
    setSearchInput,
    setSortingRule,
    toggleVendorFilter,
    toggleGroupFilter,
    setTokenUnit,
    setDisplayCurrency,
    setViewMode,
    filteredModels,
    hasActiveFilters,
    clearFilters,
    clearSearch,
  }
}
