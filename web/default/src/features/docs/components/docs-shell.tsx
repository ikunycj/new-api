import {
  ArrowDown01Icon,
  ArrowLeft01Icon,
  ArrowRight01Icon,
  BookOpen01Icon,
} from '@hugeicons/core-free-icons'
import { HugeiconsIcon } from '@hugeicons/react'
import { Link } from '@tanstack/react-router'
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
import { useTranslation } from 'react-i18next'

import { PublicLayout } from '@/components/layout/components/public-layout'
import { Separator } from '@/components/ui/separator'
import { cn } from '@/lib/utils'

export type DocsTocItem = {
  id: string
  label: string
  level?: 1 | 2 | 3
}

type DocsNavigationItem = {
  label: string
  path: string
}

export type DocsNavigationSection = {
  label: string
  items: DocsNavigationItem[]
}

export function DocsArticleLink(props: {
  path: string
  className?: string
  current?: boolean
  children: React.ReactNode
}) {
  const linkProps = {
    className: props.className,
    'aria-current': props.current ? ('page' as const) : undefined,
  }

  if (props.path === '/docs') {
    return (
      <Link to='/docs' {...linkProps}>
        {props.children}
      </Link>
    )
  }

  if (!props.path.startsWith('/docs/')) {
    const devOrigin = import.meta.env.PUBLIC_SITE_FILES_DEV_ORIGIN
    const href = devOrigin ? new URL(props.path, devOrigin).href : props.path
    return (
      <a href={href} {...linkProps}>
        {props.children}
      </a>
    )
  }

  return (
    <Link
      to='/docs/$'
      params={{ _splat: props.path.slice('/docs/'.length) }}
      {...linkProps}
    >
      {props.children}
    </Link>
  )
}

function DocsNavigationItems(props: {
  items: DocsNavigationItem[]
  currentPath: string
}) {
  return (
    <div className='flex flex-col gap-px'>
      {props.items.map((item) => {
        const isCurrent = item.path === props.currentPath
        return (
          <DocsArticleLink
            key={item.path}
            path={item.path}
            current={isCurrent}
            className={cn(
              'block rounded-md border border-transparent px-2.5 py-2.5 text-sm leading-5 transition-colors md:py-2 md:text-[13px]',
              isCurrent
                ? 'bg-muted text-foreground font-semibold md:border-border'
                : 'text-muted-foreground hover:bg-muted/50 hover:text-foreground md:font-medium'
            )}
          >
            {item.label}
          </DocsArticleLink>
        )
      })}
    </div>
  )
}

function DocsNavigation(props: {
  currentPath: string
  groups: DocsNavigationSection[]
  ariaLabel: string
}) {
  return (
    <nav aria-label={props.ariaLabel} className='flex flex-col'>
      <Link
        to='/docs'
        activeOptions={{ exact: true }}
        className='text-foreground hover:bg-muted/50 rounded-md border border-transparent px-3 py-2 text-sm font-semibold transition-colors'
      >
        {props.ariaLabel}
      </Link>

      {props.groups.map((group, index) => {
        const contentId = `docs-group-${index}`

        return (
          <details key={group.label} open className='group/docs-section mt-1.5'>
            <summary
              aria-controls={contentId}
              className='text-foreground hover:bg-muted/50 focus-visible:ring-ring/50 flex min-h-10 cursor-pointer list-none items-center rounded-md px-3 text-left text-sm font-semibold transition-colors outline-none focus-visible:ring-3 [&::-webkit-details-marker]:hidden'
            >
              <span>{group.label}</span>
              <HugeiconsIcon
                icon={ArrowDown01Icon}
                strokeWidth={2}
                aria-hidden='true'
                className='text-muted-foreground ml-auto size-3.5 -rotate-90 transition-transform group-open/docs-section:rotate-0'
              />
            </summary>

            <div id={contentId} className='border-border/70 ml-2 border-l pl-3'>
              <DocsNavigationItems
                items={group.items}
                currentPath={props.currentPath}
              />
            </div>
          </details>
        )
      })}
    </nav>
  )
}

function DocsMobileNavigation(props: {
  currentPath: string
  groups: DocsNavigationSection[]
  ariaLabel: string
}) {
  const currentItem = props.groups
    .flatMap((group) => group.items)
    .find((item) => item.path === props.currentPath)

  return (
    <details className='group/docs-mobile relative mx-auto w-full max-w-[1400px]'>
      <summary
        aria-label={props.ariaLabel}
        className='border-border bg-background/90 focus-visible:ring-ring/50 flex min-h-11 cursor-pointer list-none items-center gap-3 rounded-lg border px-2.5 py-1.5 shadow-sm backdrop-blur-xl outline-none focus-visible:ring-3 [&::-webkit-details-marker]:hidden'
      >
        <span className='bg-muted flex size-8 shrink-0 items-center justify-center rounded-md'>
          <HugeiconsIcon
            icon={BookOpen01Icon}
            className='text-muted-foreground size-4'
            aria-hidden='true'
          />
        </span>
        <span className='flex min-w-0 flex-1 flex-col gap-0.5 text-left'>
          <span className='text-muted-foreground text-[11px] leading-none font-medium'>
            {props.ariaLabel}
          </span>
          <span className='truncate text-sm leading-5 font-semibold'>
            {currentItem?.label ?? props.ariaLabel}
          </span>
        </span>
        <HugeiconsIcon
          icon={ArrowDown01Icon}
          strokeWidth={2}
          aria-hidden='true'
          className='text-muted-foreground mr-1 size-4 transition-transform group-open/docs-mobile:rotate-180'
        />
      </summary>

      <nav
        aria-label={props.ariaLabel}
        className='border-border bg-popover absolute inset-x-0 top-[calc(100%+0.375rem)] max-h-[min(68svh,36rem)] overflow-y-auto rounded-lg border p-2 shadow-lg'
      >
        <Link
          to='/docs'
          activeOptions={{ exact: true }}
          className='text-foreground hover:bg-muted/50 block rounded-md px-2.5 py-2.5 text-sm font-semibold transition-colors'
        >
          {props.ariaLabel}
        </Link>
        {props.groups.map((group) => (
          <section key={group.label} className='py-1'>
            <p className='text-muted-foreground px-2.5 py-1.5 text-xs font-semibold'>
              {group.label}
            </p>
            <DocsNavigationItems
              items={group.items}
              currentPath={props.currentPath}
            />
          </section>
        ))}
      </nav>
    </details>
  )
}

type DocsLayoutProps = {
  currentPath: string
  title: string
  groups: DocsNavigationSection[]
  toc: DocsTocItem[]
  children: React.ReactNode
}

export function DocsLayout(props: DocsLayoutProps) {
  const { t } = useTranslation()
  const navigation = props.groups.flatMap((group) => group.items)
  const currentIndex = navigation.findIndex(
    (item) => item.path === props.currentPath
  )
  const previous = currentIndex > 0 ? navigation[currentIndex - 1] : undefined
  const next =
    currentIndex >= 0 && currentIndex < navigation.length - 1
      ? navigation[currentIndex + 1]
      : undefined

  return (
    <PublicLayout showMainContainer={false} showCustomerServiceInfo={false}>
      <div>
        <div className='pointer-events-none sticky top-16 z-30 mt-16 px-3 pt-2 md:hidden'>
          <div className='pointer-events-auto'>
            <DocsMobileNavigation
              key={props.currentPath}
              currentPath={props.currentPath}
              groups={props.groups}
              ariaLabel={t('Documentation')}
            />
          </div>
        </div>

        <div className='mx-auto grid w-full max-w-[1400px] grid-cols-1 px-4 md:grid-cols-[256px_minmax(0,1fr)] md:gap-10 md:px-6 md:pt-16 xl:grid-cols-[256px_minmax(0,760px)_190px] xl:gap-12'>
          <aside className='hidden md:block'>
            <div className='border-border bg-card sticky top-24 mt-8 max-h-[calc(100svh-7rem)] overflow-y-auto rounded-lg border p-3'>
              <DocsNavigation
                currentPath={props.currentPath}
                groups={props.groups}
                ariaLabel={t('Documentation')}
              />
            </div>
          </aside>

          <main className='min-w-0 py-8 md:py-12'>
            <nav
              aria-label={t('Breadcrumb')}
              className='text-muted-foreground mb-8 flex items-center gap-2 text-sm'
            >
              <Link to='/' className='hover:text-foreground transition-colors'>
                {t('Home')}
              </Link>
              <span aria-hidden='true'>/</span>
              <Link
                to='/docs'
                className='hover:text-foreground transition-colors'
              >
                {t('Documentation')}
              </Link>
              {props.currentPath !== '/docs' && (
                <>
                  <span aria-hidden='true'>/</span>
                  <span className='text-foreground truncate'>
                    {props.title}
                  </span>
                </>
              )}
            </nav>

            <header>
              <h1 className='text-3xl font-semibold'>{props.title}</h1>
            </header>

            <Separator className='my-8' />

            <article className='flex flex-col gap-8'>{props.children}</article>

            {(previous || next) && (
              <>
                <Separator className='mt-12 mb-6' />
                <nav
                  aria-label={t('Document pagination')}
                  className='grid min-h-16 grid-cols-2 gap-4'
                >
                  <div>
                    {previous && (
                      <DocsArticleLink
                        path={previous.path}
                        className='group text-muted-foreground hover:text-foreground inline-flex items-center gap-2 text-sm transition-colors'
                      >
                        <HugeiconsIcon
                          icon={ArrowLeft01Icon}
                          className='size-4 transition-transform group-hover:-translate-x-0.5'
                          aria-hidden='true'
                        />
                        <span>
                          <span className='block text-xs'>{t('Previous')}</span>
                          <span className='text-foreground font-medium'>
                            {previous.label}
                          </span>
                        </span>
                      </DocsArticleLink>
                    )}
                  </div>
                  <div className='text-right'>
                    {next && (
                      <DocsArticleLink
                        path={next.path}
                        className='group text-muted-foreground hover:text-foreground inline-flex items-center gap-2 text-left text-sm transition-colors'
                      >
                        <span>
                          <span className='block text-xs'>{t('Next')}</span>
                          <span className='text-foreground font-medium'>
                            {next.label}
                          </span>
                        </span>
                        <HugeiconsIcon
                          icon={ArrowRight01Icon}
                          className='size-4 transition-transform group-hover:translate-x-0.5'
                          aria-hidden='true'
                        />
                      </DocsArticleLink>
                    )}
                  </div>
                </nav>
              </>
            )}
          </main>

          {props.toc.length > 0 && (
            <aside className='hidden xl:block'>
              <nav
                aria-label={t('On this page')}
                className='border-border sticky top-24 mt-12 border-l pl-5'
              >
                <p className='text-muted-foreground mb-3 text-xs font-semibold'>
                  {t('On this page')}
                </p>
                <div className='flex flex-col gap-2.5'>
                  {props.toc.map((item) => (
                    <a
                      key={item.id}
                      href={`#${item.id}`}
                      className={cn(
                        'text-muted-foreground hover:text-foreground text-sm transition-colors',
                        item.level === 1 && 'text-foreground font-semibold',
                        item.level === 2 && 'pl-2 text-xs leading-5',
                        item.level === 3 && 'pl-4 text-[11px] leading-4'
                      )}
                    >
                      {item.label}
                    </a>
                  ))}
                </div>
              </nav>
            </aside>
          )}
        </div>
      </div>
    </PublicLayout>
  )
}
