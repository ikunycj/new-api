import assert from 'node:assert/strict'
import { test } from 'node:test'

import {
  buildDocsNavigation,
  getDocumentExtension,
  getDocumentTitle,
} from './docs-navigation'

test('recognizes document formats without stripping version numbers', () => {
  assert.equal(getDocumentExtension('API v1.2'), '')
  assert.equal(getDocumentExtension('.html'), '')
  for (const suffix of [
    '.md',
    '.markdown',
    '.HTML',
    '.json',
    '.txt',
    '.xml',
    '.yaml',
    '.yml',
  ]) {
    const name = `API v1.2${suffix}`
    assert.equal(getDocumentExtension(name), suffix)
    assert.equal(getDocumentTitle(name), 'API v1.2')
  }
})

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
