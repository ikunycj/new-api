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

import { pricingGroupTagSchema } from './pricing-group-tag'

const tags = [{ id: 1, name: '低延迟', color: 'blue' as const }]

test('changing a tag color may keep its name, creating a duplicate may not', () => {
  const draft = { name: '低延迟', color: '#0D9488' }
  assert.deepEqual(pricingGroupTagSchema(tags, 1).parse(draft), draft)
  assert.equal(pricingGroupTagSchema(tags).safeParse(draft).success, false)
})

test('accepts presets and six-digit hex colors and rejects other input', () => {
  const schema = pricingGroupTagSchema(tags)
  for (const color of [
    'violet',
    'blue',
    'ochre',
    'slate',
    '#000000',
    '#fFfFfF',
  ]) {
    const draft = { name: '高并发', color }
    assert.deepEqual(schema.parse(draft), draft)
  }
  for (const color of ['', '#abc', '#ABCDEF44', '#12345Z', 'red', 'toString']) {
    assert.equal(schema.safeParse({ name: '高并发', color }).success, false)
  }
})
