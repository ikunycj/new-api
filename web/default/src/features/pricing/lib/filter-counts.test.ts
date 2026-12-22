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
import assert from 'node:assert/strict'
import { describe, test } from 'node:test'

import type { PricingGroupTag } from '@/lib/group-tags'

import type { PricingData, PricingModel } from '../types'
import { getFilterCounts } from './filter-counts'
import { expandModelsByGroup } from './model-helpers'

const catalog: PricingModel[] = [
  {
    id: 1,
    model_name: 'alpha-model',
    vendor_name: 'OpenAI',
    quota_type: 0,
    model_ratio: 1,
    completion_ratio: 1,
    enable_groups: ['cheap', 'premium'],
  },
  {
    id: 2,
    model_name: 'beta-model',
    vendor_name: 'Anthropic',
    quota_type: 0,
    model_ratio: 1,
    completion_ratio: 1,
    enable_groups: ['cheap'],
  },
  {
    id: 3,
    model_name: 'gamma-model',
    vendor_name: 'OpenAI',
    quota_type: 0,
    model_ratio: 1,
    completion_ratio: 1,
    enable_groups: ['regional'],
  },
  {
    id: 4,
    model_name: 'delta-model',
    vendor_name: 'Gemini',
    quota_type: 0,
    model_ratio: 1,
    completion_ratio: 1,
    enable_groups: ['premium'],
  },
  {
    id: 5,
    model_name: 'hidden-model',
    vendor_name: 'Hidden',
    quota_type: 0,
    model_ratio: 1,
    completion_ratio: 1,
    enable_groups: ['hidden'],
  },
]
const models = expandModelsByGroup(catalog, ['cheap', 'premium', 'regional'], {
  cheap: 1,
  premium: 2,
  regional: 3,
})
const fast: PricingGroupTag = { id: 1, name: 'Fast', color: 'blue' }
const stable: PricingGroupTag = { id: 2, name: 'Stable', color: 'slate' }
const global: PricingGroupTag = { id: 3, name: 'Global', color: 'violet' }
const regional: PricingGroupTag = { id: 4, name: 'Regional', color: 'ochre' }
const groupTags: PricingData['group_tags'] = {
  cheap: [fast, stable],
  premium: [fast, global],
  regional: [stable, regional],
}
const noFilters = { search: '', vendors: [], groups: [], tagIds: [] }

describe('pricing filter counts', () => {
  test('counts each visible model once per vendor and per enabled group', () => {
    const result = getFilterCounts(models, noFilters, groupTags)

    assert.deepEqual(
      result.vendorCounts,
      new Map([
        ['OpenAI', 2],
        ['Anthropic', 1],
        ['Gemini', 1],
      ])
    )
    assert.deepEqual(
      result.groupCounts,
      new Map([
        ['cheap', 2],
        ['premium', 2],
        ['regional', 1],
      ])
    )
    assert.deepEqual(result.availableTagIds, new Set([1, 2, 3, 4]))
  })

  test('keeps other dimensions when counting vendor and group alternatives', () => {
    const result = getFilterCounts(
      models,
      {
        search: '',
        vendors: ['OpenAI'],
        groups: ['cheap'],
        tagIds: [1],
      },
      groupTags
    )

    assert.deepEqual(
      result.vendorCounts,
      new Map([
        ['OpenAI', 1],
        ['Anthropic', 1],
      ])
    )
    assert.deepEqual(
      result.groupCounts,
      new Map([
        ['cheap', 1],
        ['premium', 1],
      ])
    )
    assert.deepEqual(result.availableTagIds, new Set([1, 2]))
  })

  test('search scopes every count and available tag', () => {
    const result = getFilterCounts(
      models,
      {
        ...noFilters,
        search: ' BETA ',
      },
      groupTags
    )

    assert.deepEqual(result.vendorCounts, new Map([['Anthropic', 1]]))
    assert.deepEqual(result.groupCounts, new Map([['cheap', 1]]))
    assert.deepEqual(result.availableTagIds, new Set([1, 2]))
  })

  test('requires all selected and candidate tags in the same matching group', () => {
    const compatible = getFilterCounts(
      models,
      {
        ...noFilters,
        tagIds: [1],
      },
      groupTags
    )
    const disjoint = getFilterCounts(
      models,
      {
        ...noFilters,
        tagIds: [2, 3],
      },
      groupTags
    )

    assert.deepEqual(compatible.availableTagIds, new Set([1, 2, 3]))
    assert.deepEqual(disjoint.vendorCounts, new Map())
    assert.deepEqual(disjoint.groupCounts, new Map())
    assert.deepEqual(disjoint.availableTagIds, new Set())
  })
})
