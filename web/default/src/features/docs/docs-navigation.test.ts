import assert from 'node:assert/strict'
import { test } from 'node:test'

import { buildDocsNavigation, getDocumentTitle } from './docs-navigation'

test('keeps version numbers in titles with or without a Markdown suffix', () => {
  assert.equal(getDocumentTitle('配置 / API v1.2'), '配置 / API v1.2')
  assert.equal(getDocumentTitle('API v1.2.md'), 'API v1.2')
})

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
        name: 'Alpha.HTML',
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
