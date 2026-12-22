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

import type { PricingDisplayModel } from '../types'
import {
  frontierPriceAxis,
  layoutFrontierLabels,
  layoutFrontierMarkers,
} from './frontier-layout'
import { expandModelsByGroup } from './model-helpers'
import { buildPriceFrontier, getFrontierIcon } from './price-frontier'

const [base] = expandModelsByGroup(
  [
    {
      id: 1,
      model_name: 'example',
      quota_type: 0,
      model_ratio: 1,
      completion_ratio: 5,
      cache_ratio: 0.1,
      enable_groups: ['regular', 'discount', 'free'],
    },
  ],
  ['regular', 'discount', 'free'],
  { regular: 1, discount: 0.25, free: 0 }
)
const sample: PricingDisplayModel = { ...base, leaderboard_score: 70 }

describe('Model price frontier', () => {
  test('prefers the configured vendor logo and identifies untagged leaderboard models', () => {
    const hy4 = { ...sample, model_name: 'hy4' }
    assert.equal(getFrontierIcon(hy4), 'Hunyuan.Color')
    assert.equal(
      getFrontierIcon({ ...sample, model_name: 'mimo-v2.6-pro' }),
      'XiaomiMiMo'
    )
    assert.equal(
      getFrontierIcon({ ...hy4, icon: 'Hunyuan', vendor_icon: 'Tencent' }),
      'Tencent'
    )
    assert.equal(getFrontierIcon({ ...hy4, icon: 'Hunyuan' }), 'Hunyuan')
    assert.equal(getFrontierIcon(sample), undefined)
  })
  test('spreads out low prices but keeps free models on the axis', () => {
    const paid = frontierPriceAxis([0.1078, 2.058, 40.18], false)
    assert.equal(paid.scale, 'log')
    assert.ok(paid.domain[0] > 0 && paid.domain[0] <= 0.1078)
    assert.ok(paid.domain[1] >= 40.18)
    assert.ok(paid.ticks.includes(0.1) && paid.ticks.includes(10))
    const free = frontierPriceAxis([0, 0.1078, 40.18], true)
    assert.equal(free.scale, 'linear')
    assert.equal(free.domain[0], 0)
    assert.ok(free.ticks.includes(0))
  })
  test('keeps both logos selectable at equal prices without hiding a nearby ordinary quote', () => {
    const [site, official] = [false, true].map(
      (original) =>
        buildPriceFrontier([sample], 'overall', ['regular'], original)
          .frontier[0]
    )
    const [a, b, dot] = layoutFrontierMarkers(
      [
        { x: 120, y: 80, point: site },
        { x: 120, y: 80, point: official },
        { x: 123, y: 85, point: { ...site, onFrontier: false } },
      ],
      { x: 28, y: 32, width: 260, height: 200 },
      32
    )
    assert.deepEqual([a.x, a.y, b.x, b.y], [120, 80, 120, 80])
    assert.ok(Math.hypot(a.cx - b.cx, a.cy - b.cy) >= 32)
    assert.deepEqual([dot.cx, dot.cy], [123, 85])
    for (const badge of [a, b]) {
      assert.ok(Math.hypot(badge.cx - dot.cx, badge.cy - dot.cy) > 21)
    }
  })
  test('labels only line logos and points from each displayed logo to its own name', () => {
    const site = buildPriceFrontier([sample], 'overall', ['regular'], false)
      .frontier[0]
    const official = { ...site, official: true }
    const area = { x: 28, y: 32, width: 314, height: 260 }
    const markers = layoutFrontierMarkers(
      [
        { x: 152, y: 120, point: site },
        { x: 152, y: 120, point: official },
        { x: 90, y: 120, point: { ...site, onFrontier: false } },
      ],
      area,
      22
    )
    const labels = layoutFrontierLabels(markers, area, 22)
    assert.equal(labels.length, 2)
    for (const marker of markers.slice(0, 2)) {
      const label = labels.find((item) => item.point === marker.point)
      assert.ok(label)
      assert.equal(label.title, sample.model_name)
      const { x1, y1, x2, y2 } = label.arrow
      const start = Math.hypot(x1 - marker.cx, y1 - marker.cy)
      assert.ok(start >= 11 && start <= 15)
      assert.ok(x2 >= label.left && x2 <= label.left + label.width)
      assert.ok(y2 >= label.top - 1 && y2 <= label.top + 17)
      assert.ok(
        label.left > 95 ||
          label.left + label.width < 85 ||
          label.top > 125 ||
          label.top + 16 < 115
      )
    }
  })
  test('shares a ring for overlapping site and official dots without changing either quote position', () => {
    const site = {
      models: [sample],
      price: 10.045,
      score: 71.4,
      official: false,
      onFrontier: false,
    }
    const official = { ...site, price: 10.29, score: 71.2, official: true }
    const [left, right] = layoutFrontierMarkers(
      [
        { x: 120, y: 80, point: site },
        { x: 122, y: 81, point: official },
      ],
      { x: 28, y: 32, width: 260, height: 200 },
      24
    )
    assert.deepEqual([left.x, left.y, right.x, right.y], [120, 80, 122, 81])
    assert.deepEqual([left.cx, left.cy], [121, 80.5])
    assert.deepEqual([right.cx, right.cy], [left.cx, left.cy])
    assert.equal(left.paired, official)
    assert.equal(right.paired, site)
  })
  test('prioritizes exact overlaps and leaves same-series and distant dots separate', () => {
    const site = {
      models: [sample],
      price: 10,
      score: 70,
      official: false,
      onFrontier: false,
    }
    const official = { ...site, official: true }
    const [near, exact, match, far, neighbor] = layoutFrontierMarkers(
      [
        { x: 118, y: 80, point: { ...site, price: 9.8 } },
        { x: 120, y: 80, point: site },
        { x: 120, y: 80, point: official },
        { x: 150, y: 80, point: { ...official, price: 13 } },
        { x: 152, y: 80, point: { ...official, price: 13.2 } },
      ],
      { x: 28, y: 32, width: 260, height: 200 },
      24
    )
    assert.equal(exact.paired, official)
    assert.equal(match.paired, site)
    for (const dot of [near, far, neighbor]) {
      assert.equal(dot.paired, undefined)
      assert.deepEqual([dot.cx, dot.cy], [dot.x, dot.y])
    }
  })
  test('weights base input, output and cache quotes by benchmark use case', () => {
    for (const [kind, price] of [
      ['overall', 1.54],
      ['coding', 0.334],
      ['professional', 1.54],
      ['reasoning', 8],
      ['knowledge', 4],
    ] as const) {
      assert.equal(
        buildPriceFrontier([sample], kind, [], true).points[0].price,
        price
      )
    }
  })
  test('uses the cheapest selected rate including zero, or the unscaled official price', () => {
    assert.equal(
      buildPriceFrontier([sample], 'reasoning', [], false).points[0].price,
      0
    )
    assert.equal(
      buildPriceFrontier([sample], 'reasoning', ['regular', 'discount'], false)
        .points[0].price,
      2
    )
    assert.equal(
      buildPriceFrontier([sample], 'reasoning', ['discount'], true).points[0]
        .price,
      8
    )
  })
  test('uses the short-context tier regardless of order and retains explicit zero quotes', () => {
    const model = {
      ...sample,
      billing_mode: 'tiered_expr',
      billing_expr:
        'len > 272000 ? tier("long", p * 8 + c * 30 + cr * 1) : tier("base", p * 2 + c * 12 + cr * 0)',
    }
    assert.equal(
      buildPriceFrontier([model], 'coding', ['discount'], false).points[0]
        .price,
      0.04
    )
  })
  test('requires a cache quote only for profiles that use cache, not a synthetic zero', () => {
    const models = [
      { ...sample, cache_ratio: null },
      {
        ...sample,
        billing_mode: 'tiered_expr',
        billing_expr: 'tier("base", p * 2 + c * 10)',
      },
    ]
    assert.equal(buildPriceFrontier(models, 'coding', [], true).excluded, 2)
    assert.equal(buildPriceFrontier(models, 'knowledge', [], true).included, 2)
  })
  test('omits missing and zero scores from both price series while retaining scored models', () => {
    const models = [
      { ...base, model_name: 'missing' },
      { ...base, model_name: 'zero', model_ratio: 0, leaderboard_score: 0 },
      { ...sample, model_name: 'ranked', model_ratio: 2 },
    ]
    for (const official of [false, true]) {
      const result = buildPriceFrontier(
        models,
        'knowledge',
        ['regular'],
        official
      )
      assert.equal(result.included, 1)
      assert.equal(result.excluded, 2)
      assert.equal(result.points.length, 1)
      assert.equal(result.points[0].score, 70)
      assert.deepEqual(result.points[0].models, [models[2]])
      assert.deepEqual(result.frontier, result.points)
    }
  })
  test('returns no chart points when every score is missing or zero', () => {
    const result = buildPriceFrontier(
      [base, { ...sample, leaderboard_score: 0 }],
      'overall',
      [],
      false
    )
    assert.equal(result.included, 0)
    assert.equal(result.excluded, 2)
    assert.deepEqual(result.points, [])
    assert.deepEqual(result.frontier, [])
  })
  test('counts invalid prices, incomplete tiers and non-token fees as excluded', () => {
    const dynamic = { ...sample, billing_mode: 'tiered_expr' }
    const models = [
      { ...sample, completion_ratio: Number.NaN },
      { ...sample, quota_type: 1 },
      { ...dynamic, billing_expr: 'tier("input", p * 1)' },
      { ...dynamic, billing_expr: 'tier("per", fixed(1))' },
      {
        ...dynamic,
        billing_expr: 'tier("image", p * 1 + c * 3) * image_count',
      },
    ]
    const result = buildPriceFrontier(models, 'knowledge', [], true)
    assert.equal(result.excluded, models.length)
    assert.deepEqual(result.frontier, [])
  })
  test('keeps exact ties but not lower scores at the same price or more expensive equal scores', () => {
    const models = [
      [2, 75],
      [1, 70],
      [1, 65],
      [1, 70],
      [3, 75],
      [4, 80],
    ].map(([ratio, score], index) => ({
      ...sample,
      model_name: String(index),
      model_ratio: ratio,
      leaderboard_score: score,
    }))
    const result = buildPriceFrontier(models, 'knowledge', [], true)
    assert.deepEqual(
      result.frontier.map((p) => p.models.map((m) => m.model_name)),
      [['1', '3'], ['0'], ['5']]
    )
    assert.equal(result.included, 6)
    assert.equal(result.points.length, 5)
    assert.deepEqual(result.frontier[2].previous, { price: 8, score: 75 })
  })
})
