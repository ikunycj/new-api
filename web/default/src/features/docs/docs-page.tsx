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
import { useQuery } from '@tanstack/react-query'
import { useEffect, useMemo, useState } from 'react'
import { useTranslation } from 'react-i18next'

import { Button } from '@/components/ui/button'

import {
  DocsArticleLink,
  DocsLayout,
  type DocsNavigationSection,
} from './components/docs-shell'
import { ManagedArticle } from './components/managed-article'
import { formatManagedArticle } from './components/managed-article-html'
import {
  formatManagedErrorArticle,
  ManagedErrorSelfCheckSearch,
} from './components/managed-error-self-check'
import { buildDocsNavigation, getDocumentTitle } from './docs-navigation'
import {
  publicDocumentQuery,
  publicDocumentsQuery,
  useDocumentDirectoryLocale,
  type PublicDocument,
} from './public-documents'

const emptyDocuments: PublicDocument[] = []

function DocsDirectory(props: { groups: DocsNavigationSection[] }) {
  const { t } = useTranslation()
  if (props.groups.length === 0) {
    return <p className='text-muted-foreground'>{t('No results found')}</p>
  }
  return (
    <div className='grid gap-5 sm:grid-cols-2'>
      {props.groups.map((group) => (
        <section
          key={group.label}
          className='border-border bg-card h-fit rounded-lg border px-4 pt-4 pb-3'
        >
          <h2 className='mb-2 text-sm font-semibold'>{group.label}</h2>
          <ul>
            {group.items.map((item) => (
              <li key={item.path}>
                <DocsArticleLink
                  path={item.path}
                  className='text-muted-foreground hover:text-foreground hover:bg-muted block rounded-md px-2 py-2 text-sm transition-colors'
                >
                  {item.label}
                </DocsArticleLink>
              </li>
            ))}
          </ul>
        </section>
      ))}
    </div>
  )
}

function DocsFeedback(props: {
  state: 'pending' | 'error' | 'missing'
  onRetry: () => void
}) {
  const { t } = useTranslation()
  if (props.state === 'error') {
    return (
      <div className='flex items-center gap-3'>
        <p role='alert' className='text-muted-foreground text-sm'>
          {t('Failed to load')}
        </p>
        <Button size='sm' variant='outline' onClick={props.onRetry}>
          {t('Retry')}
        </Button>
      </div>
    )
  }
  if (props.state === 'missing') {
    return <p className='text-muted-foreground'>{t('Content not found.')}</p>
  }
  return (
    <div aria-busy='true' aria-label={t('Loading...')} className='space-y-3'>
      <div className='bg-muted h-4 w-full animate-pulse rounded' />
      <div className='bg-muted h-4 w-5/6 animate-pulse rounded' />
      <div className='bg-muted h-4 w-3/4 animate-pulse rounded' />
    </div>
  )
}

export function DocsPage(props: { route: string }) {
  const { t } = useTranslation()
  const [errorSearch, setErrorSearch] = useState({ route: '', value: '' })
  const locale = useDocumentDirectoryLocale()
  const list = useQuery(publicDocumentsQuery(locale))
  const page = useQuery(publicDocumentQuery(props.route))
  const standalonePath = page.data?.standalone ? page.data.path : undefined
  useEffect(() => {
    if (!standalonePath) return
    const devOrigin = import.meta.env.PUBLIC_SITE_FILES_DEV_ORIGIN
    if (devOrigin) {
      const url = new URL(standalonePath, devOrigin)
      url.search = window.location.search
      url.hash = window.location.hash
      window.location.replace(url)
    } else {
      window.location.reload()
    }
  }, [standalonePath])
  const docs = list.data ?? emptyDocuments
  const isDirectory = props.route === '/docs'
  const isErrorSelfCheck = props.route === '/docs/error-self-check'
  const errorSearchValue =
    errorSearch.route === props.route ? errorSearch.value : ''
  const groups = useMemo(() => buildDocsNavigation(docs, t('Other')), [docs, t])
  const copyLabel = t('Copy code')
  const article = useMemo(
    () => formatManagedArticle(page.data?.html ?? '', copyLabel),
    [page.data?.html, copyLabel]
  )
  const errorArticle = useMemo(
    () => formatManagedErrorArticle(page.data?.html ?? '', errorSearchValue),
    [page.data?.html, errorSearchValue]
  )
  const retryPage = () => void page.refetch()
  const title = page.data
    ? getDocumentTitle(page.data.name)
    : t('Documentation')

  if (standalonePath) return null

  return (
    <DocsLayout
      currentPath={props.route}
      title={title}
      groups={groups}
      toc={isErrorSelfCheck ? errorArticle.toc : article.toc}
    >
      {page.isPending && <DocsFeedback state='pending' onRetry={retryPage} />}
      {page.isError && <DocsFeedback state='error' onRetry={retryPage} />}
      {page.data === null && !isDirectory && (
        <DocsFeedback state='missing' onRetry={retryPage} />
      )}
      {article.html && isErrorSelfCheck && (
        <>
          <ManagedErrorSelfCheckSearch
            value={errorSearchValue}
            onChange={(value) => setErrorSearch({ route: props.route, value })}
          />
          {errorArticle.hasResults ? (
            <ManagedArticle html={errorArticle.html} documents={docs} />
          ) : (
            <p
              role='status'
              className='border-border bg-muted/20 text-muted-foreground rounded-lg border px-4 py-8 text-center text-sm'
            >
              {t('No matching errors found.')}
            </p>
          )}
        </>
      )}
      {article.html && !isErrorSelfCheck && (
        <ManagedArticle html={article.html} documents={docs} />
      )}
      {isDirectory && list.isPending && !page.isPending && (
        <DocsFeedback state='pending' onRetry={() => void list.refetch()} />
      )}
      {isDirectory && list.isError && (
        <DocsFeedback state='error' onRetry={() => void list.refetch()} />
      )}
      {isDirectory && list.isSuccess && <DocsDirectory groups={groups} />}
    </DocsLayout>
  )
}
