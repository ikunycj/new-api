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
import { useLocation, useNavigate } from '@tanstack/react-router'
import { useEffect, useRef, type MouseEvent } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { cn } from '@/lib/utils'

import type { PublicDocument } from '../public-documents'

export function ManagedArticle(props: {
  html: string
  documents: PublicDocument[]
}) {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const hash = useLocation({ select: (location) => location.hash })
  const article = useRef<HTMLDivElement>(null)

  useEffect(() => {
    if (!hash || !props.html) return
    article.current?.querySelector(`#${CSS.escape(hash)}`)?.scrollIntoView()
  }, [hash, props.html])

  const handleClick = async (event: MouseEvent<HTMLDivElement>) => {
    const target = event.target
    if (!(target instanceof Element)) return

    const copy = target.closest('[data-doc-copy]')
    if (copy) {
      const code = copy.nextElementSibling
      if (!code) return
      try {
        await navigator.clipboard.writeText(code.textContent)
        toast.success(t('Code copied'))
      } catch {
        toast.error(t('Could not copy code'))
      }
      return
    }

    const anchor = target.closest<HTMLAnchorElement>('a[href]')
    if (
      !anchor ||
      anchor.target ||
      anchor.hasAttribute('download') ||
      anchor.getAttribute('href')?.startsWith('#') ||
      event.button !== 0 ||
      event.metaKey ||
      event.ctrlKey ||
      event.shiftKey ||
      event.altKey
    ) {
      return
    }
    const url = new URL(anchor.href)
    if (url.origin !== window.location.origin) return
    const path = url.pathname.replace(/\/$/, '')
    if (path === '/docs') {
      event.preventDefault()
      await navigate({ to: '/docs', hash: url.hash.slice(1) })
      return
    }
    const linkedDocument = props.documents.find(
      (item) => encodeURI(item.path) === path
    )
    if (!linkedDocument || !linkedDocument.path.startsWith('/docs/')) return
    event.preventDefault()
    await navigate({
      to: '/docs/$',
      params: { _splat: linkedDocument.path.slice('/docs/'.length) },
      search: Object.fromEntries(url.searchParams),
      hash: url.hash.slice(1),
    })
  }

  return (
    <div
      ref={article}
      className={cn(
        'prose dark:prose-invert max-w-none wrap-break-word',
        '[&_h2]:mt-9 [&_h2]:mb-4 [&_h2]:scroll-mt-28 [&_h2]:text-xl [&_h2]:font-semibold',
        '[&_h3]:mt-7 [&_h3]:mb-3 [&_h3]:scroll-mt-28 [&_h3]:text-lg [&_h3]:font-semibold',
        '[&_h4]:mt-5 [&_h4]:mb-2 [&_h4]:font-semibold',
        '[&_p]:my-4 [&_p]:leading-7 [&_a]:text-primary [&_a]:underline [&_hr]:my-7 [&_img]:my-4 [&_img]:max-w-full [&_img]:rounded-lg',
        '[&_blockquote]:my-4 [&_blockquote]:border-s-2 [&_blockquote]:border-primary [&_blockquote]:ps-4',
        '[&_li]:my-1 [&_ol]:my-4 [&_ol]:list-decimal [&_ol]:ps-6 [&_ul]:my-4 [&_ul]:list-disc [&_ul]:ps-6',
        '[&_table]:my-4 [&_table]:block [&_table]:max-w-full [&_table]:overflow-x-auto [&_td]:border [&_td]:px-3 [&_td]:py-2 [&_th]:border [&_th]:bg-muted [&_th]:px-3 [&_th]:py-2',
        '[&_code]:rounded [&_code]:bg-muted [&_code]:px-1 [&_code]:py-0.5 [&_code]:font-mono [&_pre]:overflow-x-auto [&_pre]:bg-muted/40 [&_pre]:p-3 [&_pre_code]:bg-transparent [&_pre_code]:p-0 [&_pre_code]:text-sm',
        '[&_.docs-code-block]:my-5 [&_.docs-code-block]:overflow-hidden [&_.docs-code-block]:rounded-md [&_.docs-code-block]:border',
        '[&_.docs-code-block>button]:block [&_.docs-code-block>button]:w-full [&_.docs-code-block>button]:border-b [&_.docs-code-block>button]:bg-muted [&_.docs-code-block>button]:px-3 [&_.docs-code-block>button]:py-2 [&_.docs-code-block>button]:text-end [&_.docs-code-block>button]:text-xs [&_.docs-code-block>button]:text-muted-foreground [&_.docs-code-block>button:hover]:text-foreground'
      )}
      onClick={(event) => void handleClick(event)}
      // eslint-disable-next-line react/no-danger -- The server renders and sanitizes the public document.
      dangerouslySetInnerHTML={{ __html: props.html }}
    />
  )
}
