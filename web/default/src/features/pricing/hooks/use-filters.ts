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
import { useMemo, useCallback, useEffect, useRef, useState } from 'react'

import { useModelLeaderboards } from '@/hooks/use-model-leaderboards'

import {
  LEADERBOARD_SORTS,
  SORT_OPTIONS,
  VIEW_MODES,
  type SortOption,
  type ViewMode,
} from '../constants'
import {
  filterAndSortModels,
  getGroupTagOptions,
  getMatchingGroups,
} from '../lib/filters'
import type { PricingData, PricingDisplayModel } from '../types'

function parseSearchValues(value?: string): string[] {
  return (
    value
      ?.split(',')
      .map((item) => item.trim())
      .filter(Boolean) ?? []
  )
}

export function useFilters(
  models: PricingDisplayModel[],
  availableGroups: string[],
  groupTags: PricingData['group_tags']
) {
  const { data: leaderboards, isPending: loadingLeaderboards } =
    useModelLeaderboards()
  const search = useSearch({ from: '/pricing/' })
  const navigate = useNavigate({ from: '/pricing/' })
  const [searchInput, setSearchInput] = useState(search.search ?? '')
  const submittedSearch = useRef(search.search ?? '')

  useEffect(() => {
    if ((search.search ?? '') !== submittedSearch.current) {
      setSearchInput(search.search ?? '')
    }
  }, [search.search])

  useEffect(() => {
    if (searchInput === (search.search ?? '')) return
    const timeout = setTimeout(() => {
      submittedSearch.current = searchInput
      void navigate({
        search: (previous) => ({
          ...previous,
          search: searchInput || undefined,
        }),
        replace: true,
        resetScroll: false,
      })
    }, 250)
    return () => clearTimeout(timeout)
  }, [searchInput, search.search, navigate])

  const updateFilters = useCallback(
    (
      updates:
        | Partial<typeof search>
        | ((previous: typeof search) => Partial<typeof search>)
    ) => {
      void navigate({
        search: (previous) => {
          const next =
            typeof updates === 'function' ? updates(previous) : updates
          const nextSearch =
            'search' in next ? (next.search ?? '') : searchInput
          submittedSearch.current = nextSearch
          if ('search' in next) setSearchInput(nextSearch)
          return { ...previous, search: nextSearch || undefined, ...next }
        },
        replace: true,
        resetScroll: false,
      })
    },
    [searchInput, navigate]
  )
  const viewMode = search.view ?? VIEW_MODES.TABLE
  const sortBy = search.sort ?? SORT_OPTIONS.OVERALL
  const leaderboardKind = Object.values(LEADERBOARD_SORTS).find(
    (kind) => kind === sortBy
  )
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
    () => parseSearchValues(search.vendor),
    [search.vendor]
  )
  const groupFilters = useMemo(
    () => parseSearchValues(search.group),
    [search.group]
  )
  const tagOptions = useMemo(
    () => getGroupTagOptions(availableGroups, groupTags),
    [availableGroups, groupTags]
  )
  const tagFilters = useMemo(
    () => parseSearchValues(search.tags).map(Number),
    [search.tags]
  )
  const matchingGroups = useMemo(
    () =>
      getMatchingGroups(availableGroups, groupTags, groupFilters, tagFilters),
    [availableGroups, groupTags, groupFilters, tagFilters]
  )

  const setSortingRule = useCallback(
    (sort: SortOption) => updateFilters({ sort }),
    [updateFilters]
  )
  const toggleSelection = useCallback(
    (key: 'vendor' | 'group' | 'tags', value: string) => {
      updateFilters((previous) => {
        const current = parseSearchValues(previous[key])
        const next = current.includes(value)
          ? current.filter((item) => item !== value)
          : [...current, value]
        return { [key]: next.length ? next.join(',') : undefined }
      })
    },
    [updateFilters]
  )
  const toggleVendorFilter = useCallback(
    (value: string) => toggleSelection('vendor', value),
    [toggleSelection]
  )
  const toggleGroupFilter = useCallback(
    (value: string) => toggleSelection('group', value),
    [toggleSelection]
  )
  const toggleTagFilter = useCallback(
    (id: number) => toggleSelection('tags', String(id)),
    [toggleSelection]
  )
  const setViewMode = useCallback(
    (view: ViewMode) =>
      updateFilters({ view: view === VIEW_MODES.TABLE ? undefined : view }),
    [updateFilters]
  )

  const filteredModels = useMemo(() => {
    if (!models || models.length === 0) return []
    if (tagFilters.length && !matchingGroups.length) return []

    const filtered = filterAndSortModels(
      models,
      {
        search: searchInput,
        vendors: vendorFilters,
        groups: matchingGroups,
        sortBy,
      },
      rankedModelOrder
    )
    return filtered.map((model) => ({
      ...model,
      release_date: model.release_date || releaseDates.get(model.model_name),
      leaderboard_score: scores.get(model.model_name) ?? 0,
    }))
  }, [
    models,
    releaseDates,
    scores,
    searchInput,
    vendorFilters,
    matchingGroups,
    tagFilters,
    sortBy,
    rankedModelOrder,
  ])

  const hasActiveFilters =
    vendorFilters.length > 0 || groupFilters.length > 0 || tagFilters.length > 0

  const clearFilters = useCallback(() => {
    updateFilters({
      search: undefined,
      vendor: undefined,
      group: undefined,
      tags: undefined,
    })
  }, [updateFilters])

  const clearSearch = useCallback(() => {
    updateFilters({ search: undefined })
  }, [updateFilters])

  const clearTagFilters = useCallback(() => {
    updateFilters({ tags: undefined })
  }, [updateFilters])

  return {
    searchInput,
    sortingRule: sortBy,
    leaderboardKind,
    loadingLeaderboards,
    vendorFilters,
    groupFilters,
    matchingGroups,
    tagOptions,
    tagFilters,
    viewMode,
    setSearchInput,
    setSortingRule,
    toggleVendorFilter,
    toggleGroupFilter,
    toggleTagFilter,
    setViewMode,
    filteredModels,
    hasActiveFilters,
    clearFilters,
    clearTagFilters,
    clearSearch,
  }
}
