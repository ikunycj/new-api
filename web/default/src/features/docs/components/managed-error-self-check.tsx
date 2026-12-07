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
import { Search, X } from 'lucide-react'
import type { ChangeEvent } from 'react'
import { useTranslation } from 'react-i18next'

import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'

import type { DocsTocItem } from './docs-shell'

type ManagedErrorEntry = {
  heading: HTMLHeadingElement
  body: Node[]
}

type ManagedErrorCategory = {
  heading: HTMLHeadingElement
  introduction: Node[]
  entries: ManagedErrorEntry[]
}

export type ManagedErrorArticle = {
  html: string
  toc: DocsTocItem[]
  hasResults: boolean
}

function headingLevel(node: Node): number | undefined {
  if (node.nodeType !== Node.ELEMENT_NODE) return undefined
  const tag = (node as Element).tagName
  if (tag === 'H2') return 2
  if (tag === 'H3') return 3
  return undefined
}

function matchesSearch(value: string, terms: string[]): boolean {
  const normalized = value.normalize('NFKC').toLowerCase()
  return terms.every((term) => normalized.includes(term))
}

// eslint-disable-next-line react/only-export-components -- The page uses this formatter to keep its outline in sync with filtered content.
export function formatManagedErrorArticle(
  html: string,
  query: string
): ManagedErrorArticle {
  if (!html || typeof document === 'undefined') {
    return { html, toc: [], hasResults: true }
  }

  const template = document.createElement('template')
  template.innerHTML = html

  const categories: ManagedErrorCategory[] = []
  const preamble: Node[] = []
  let category: ManagedErrorCategory | undefined
  let entry: ManagedErrorEntry | undefined

  for (const node of template.content.childNodes) {
    const level = headingLevel(node)
    if (level === 2) {
      category = {
        heading: node as HTMLHeadingElement,
        introduction: [],
        entries: [],
      }
      categories.push(category)
      entry = undefined
      continue
    }
    if (level === 3 && category) {
      entry = { heading: node as HTMLHeadingElement, body: [] }
      category.entries.push(entry)
      continue
    }
    if (entry) {
      entry.body.push(node)
    } else if (category) {
      category.introduction.push(node)
    } else {
      preamble.push(node)
    }
  }

  if (
    categories.length === 0 ||
    !categories.some((item) => item.entries.length > 0)
  ) {
    const toc = [...template.content.querySelectorAll('h2[id], h3[id]')].map(
      (heading): DocsTocItem => ({
        id: heading.id,
        label: heading.textContent.trim(),
        level: heading.tagName === 'H2' ? 1 : 2,
      })
    )
    return { html, toc, hasResults: true }
  }

  const terms = query
    .trim()
    .normalize('NFKC')
    .toLowerCase()
    .split(/\s+/)
    .filter(Boolean)
  const output = document.createDocumentFragment()
  for (const node of preamble) output.append(node.cloneNode(true))

  const toc: DocsTocItem[] = []
  let hasResults = false
  for (const [categoryIndex, currentCategory] of categories.entries()) {
    const categoryText = currentCategory.heading.textContent.trim()
    const categoryMatches =
      terms.length > 0 && matchesSearch(categoryText, terms)
    const matchingEntries = currentCategory.entries.filter((currentEntry) => {
      const bodyText = currentEntry.body
        .map((node) => node.textContent ?? '')
        .join(' ')
      return (
        terms.length === 0 ||
        categoryMatches ||
        matchesSearch(`${currentEntry.heading.textContent} ${bodyText}`, terms)
      )
    })
    const introductionMatches = currentCategory.introduction.some((node) =>
      matchesSearch(node.textContent ?? '', terms)
    )
    if (matchingEntries.length === 0 && !introductionMatches) continue

    hasResults = true
    const sectionHeading = currentCategory.heading.cloneNode(
      true
    ) as HTMLHeadingElement
    sectionHeading.prepend(`${categoryIndex + 1}. `)
    output.append(sectionHeading)
    toc.push({
      id: currentCategory.heading.id,
      label: `${categoryIndex + 1}. ${categoryText}`,
      level: 1,
    })
    for (const node of currentCategory.introduction) {
      output.append(node.cloneNode(true))
    }

    for (const [entryIndex, currentEntry] of matchingEntries.entries()) {
      const details = document.createElement('details')
      details.className =
        'border-border bg-card my-3 overflow-hidden rounded-lg border px-4 sm:px-5'
      const summary = document.createElement('summary')
      summary.className =
        'min-h-14 cursor-pointer py-4 text-sm leading-6 font-semibold'
      const title = document.createElement('span')
      title.className = 'text-foreground break-words'
      title.id = currentEntry.heading.id
      title.setAttribute('role', 'heading')
      title.setAttribute('aria-level', '3')
      title.innerHTML = currentEntry.heading.innerHTML
      title.prepend(`${categoryIndex + 1}.${entryIndex + 1} `)
      summary.append(title)
      details.append(summary)

      const body = document.createElement('div')
      body.className =
        'border-border/70 space-y-5 border-t pt-4 pb-4 [&_p:first-child]:mt-0 [&_p:last-child]:mb-0'
      for (const node of currentEntry.body) {
        body.append(node.cloneNode(true))
      }
      details.append(body)
      output.append(details)
      toc.push({
        id: currentEntry.heading.id,
        label: `${categoryIndex + 1}.${entryIndex + 1} ${currentEntry.heading.textContent.trim()}`,
        level: 2,
      })
    }
  }

  const resultTemplate = document.createElement('template')
  resultTemplate.content.append(output)
  return {
    html: resultTemplate.innerHTML,
    toc,
    hasResults: hasResults || terms.length === 0,
  }
}

export function ManagedErrorSelfCheckSearch(props: {
  value: string
  onChange: (value: string) => void
}) {
  const { t } = useTranslation()
  const handleChange = (event: ChangeEvent<HTMLInputElement>) => {
    props.onChange(event.target.value)
  }

  return (
    <div
      className='relative mb-6 max-w-2xl'
      role='search'
      aria-label={t('Search error keywords')}
    >
      <Search
        className='text-muted-foreground pointer-events-none absolute top-1/2 left-3 size-4 -translate-y-1/2'
        aria-hidden='true'
      />
      <Input
        type='text'
        value={props.value}
        onChange={handleChange}
        placeholder={t('Search error keywords...')}
        aria-label={t('Search error keywords')}
        className='h-10 pr-10 pl-9'
      />
      {props.value && (
        <Button
          type='button'
          variant='ghost'
          size='icon-sm'
          onClick={() => props.onChange('')}
          aria-label={t('Clear search')}
          className='text-muted-foreground hover:text-foreground absolute top-1/2 right-1 -translate-y-1/2'
        >
          <X aria-hidden='true' />
        </Button>
      )}
    </div>
  )
}
