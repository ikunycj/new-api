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
import { test } from 'node:test'

import {
  strategyWeightPercentages,
  validMultiplierBounds,
  validStrategyLimit,
  type StrategyWeightDraft,
} from './routing-strategy-weights'

const zeroWeights: StrategyWeightDraft = {
  priceWeight: '0',
  availabilityWeight: '0',
  loadWeight: '0',
  ttftWeight: '0',
  recentTestTTFTWeight: '0',
  iqTestConfidenceWeight: '0',
  dailyCacheHitRateWeight: '0',
}

test('shows the same scoring percentages regardless of the input scale', () => {
  for (const [price, confidence] of [
    ['0.25', '0.75'],
    ['25', '75'],
    ['200', '600'],
    ['5e307', '1.5e308'],
  ]) {
    assert.deepEqual(
      strategyWeightPercentages({
        ...zeroWeights,
        priceWeight: price,
        iqTestConfidenceWeight: confidence,
      }),
      [25, 0, 0, 0, 0, 75, 0]
    )
  }
})

test('accepts a single positive weight and rejects invalid drafts', () => {
  const iqOnly = { ...zeroWeights, iqTestConfidenceWeight: '0.5' }
  assert.deepEqual(strategyWeightPercentages(iqOnly), [0, 0, 0, 0, 0, 100, 0])
  assert.equal(strategyWeightPercentages(zeroWeights), null)
  for (const priceWeight of ['', ' ', '-1', 'invalid', '1e309']) {
    assert.equal(strategyWeightPercentages({ ...iqOnly, priceWeight }), null)
  }
})

test('includes daily cache hits in the scoring percentages', () => {
  const cacheOnly = { ...zeroWeights, dailyCacheHitRateWeight: '3' }
  assert.deepEqual(
    strategyWeightPercentages(cacheOnly),
    [0, 0, 0, 0, 0, 0, 100]
  )
  assert.deepEqual(
    strategyWeightPercentages({ ...cacheOnly, recentTestTTFTWeight: '1' }),
    [0, 0, 0, 0, 25, 0, 75]
  )
})

test('allows optional cache percentages and millisecond thresholds', () => {
  for (const raw of ['', '0', '35.5', '100']) {
    assert.equal(validStrategyLimit(raw, 100), true)
    assert.equal(validStrategyLimit(raw), true)
  }
  assert.equal(validStrategyLimit('100.1', 100), false)
  assert.equal(validStrategyLimit('1000.5'), true)
  for (const raw of ['-1', 'invalid', '1e309']) {
    assert.equal(validStrategyLimit(raw, 100), false)
    assert.equal(validStrategyLimit(raw), false)
  }
})

test('accepts unbounded or inclusive multiplier ranges and rejects invalid limits', () => {
  for (const [min, max] of [
    ['', ''],
    ['', '0'],
    ['2.5', ''],
    ['0.7', '0.7'],
  ]) {
    assert.equal(validMultiplierBounds(min, max), true)
  }
  for (const [min, max] of [
    ['-1', ''],
    ['2', '1.9'],
    ['0', '1e309'],
    ['x', '2'],
  ]) {
    assert.equal(validMultiplierBounds(min, max), false)
  }
})
