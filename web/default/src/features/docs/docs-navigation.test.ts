import assert from 'node:assert/strict'
import { test } from 'node:test'

import { buildDocsNavigation } from './docs-navigation'

test('groups documents by their displayed category and preserves server order', () => {
  const navigation = buildDocsNavigation(
    [
      {
        id: 1,
        name: 'Zeta.md',
        path: '/docs/zeta',
        category: '',
        priority: 1,
      },
      {
        id: 2,
        name: 'Alpha.md',
        path: '/docs/alpha',
        category: 'Other',
        priority: 5,
      },
      {
        id: 3,
        name: 'Home.md',
        path: '/docs',
        category: 'API',
        priority: 2,
      },
    ],
    'Other'
  )

  assert.deepEqual(navigation, [
    {
      label: 'Other',
      items: [
        { label: 'Zeta', path: '/docs/zeta' },
        { label: 'Alpha', path: '/docs/alpha' },
      ],
    },
    { label: 'API', items: [{ label: 'Home', path: '/docs' }] },
  ])
})
