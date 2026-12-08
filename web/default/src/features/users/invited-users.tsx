import { useQuery } from '@tanstack/react-query'
import { ChevronLeft, ChevronRight, Search } from 'lucide-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'

import { SectionPageLayout } from '@/components/layout'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from '@/components/ui/table'
import { api } from '@/lib/api'
import { formatTimestamp } from '@/lib/format'

import type { ApiResponse } from './types'

type InvitedUser = {
  id: number
  username: string
  display_name: string
  created_at: number
}
type InvitedUserPage = {
  items: InvitedUser[]
  total: number
  page_size: number
}

export function InvitedUsers({ userId }: { userId: number }) {
  const { t } = useTranslation()
  const [input, setInput] = useState('')
  const [keyword, setKeyword] = useState('')
  const [page, setPage] = useState(1)
  const query = useQuery({
    queryKey: ['invited-users', userId, page, keyword],
    queryFn: async ({ signal }) => {
      const { data } = await api.get<ApiResponse<InvitedUserPage>>(
        '/api/affiliate/invited-users',
        {
          params: { p: page, page_size: 20, keyword },
          disableDuplicate: true,
          signal,
        }
      )
      if (!data.success || !data.data)
        {throw new Error(data.message || t('Failed to load users'))}
      return data.data
    },
  })
  const pages = query.data
    ? Math.max(1, Math.ceil(query.data.total / query.data.page_size))
    : 1

  return (
    <SectionPageLayout>
      <SectionPageLayout.Title>{t('My invited users')}</SectionPageLayout.Title>
      <SectionPageLayout.Content>
        <div className='space-y-4'>
          <form
            className='flex max-w-md gap-2'
            onSubmit={(event) => {
              event.preventDefault()
              setKeyword(input.trim())
              setPage(1)
            }}
          >
            <Input
              type='search'
              aria-label={t('Search invited users')}
              placeholder={t('Search invited users')}
              value={input}
              onChange={(event) => setInput(event.target.value)}
            />
            <Button type='submit' variant='outline'>
              <Search aria-hidden='true' />
              {t('Search')}
            </Button>
          </form>
          {query.isError ? (
            <div role='alert' className='flex items-center gap-3 text-sm'>
              <span>{query.error.message}</span>
              <Button
                variant='outline'
                size='sm'
                onClick={() => void query.refetch()}
              >
                {t('Retry')}
              </Button>
            </div>
          ) : (
            <div className='rounded-md border'>
              <Table>
                <TableHeader>
                  <TableRow>
                    <TableHead>{t('User ID')}</TableHead>
                    <TableHead>{t('Username')}</TableHead>
                    <TableHead>{t('Display Name')}</TableHead>
                    <TableHead>{t('Created At')}</TableHead>
                  </TableRow>
                </TableHeader>
                <TableBody>
                  {query.data?.items.map((user) => (
                    <TableRow key={user.id}>
                      <TableCell className='tabular-nums'>{user.id}</TableCell>
                      <TableCell>{user.username}</TableCell>
                      <TableCell>{user.display_name || '—'}</TableCell>
                      <TableCell>
                        {user.created_at
                          ? formatTimestamp(user.created_at)
                          : '—'}
                      </TableCell>
                    </TableRow>
                  ))}
                  {!query.data?.items.length && (
                    <TableRow>
                      <TableCell
                        colSpan={4}
                        className='text-muted-foreground h-24 text-center'
                      >
                        {query.isPending
                          ? t('Loading...')
                          : t('No results found.')}
                      </TableCell>
                    </TableRow>
                  )}
                </TableBody>
              </Table>
            </div>
          )}
          {(pages > 1 || page > 1) && (
            <div className='flex items-center justify-end gap-3'>
              <Button
                type='button'
                variant='outline'
                size='icon'
                aria-label={t('Previous page')}
                disabled={page <= 1}
                onClick={() => setPage(page - 1)}
              >
                <ChevronLeft />
              </Button>
              <span className='text-sm'>
                {t('Page {{current}} of {{total}}', {
                  current: page,
                  total: pages,
                })}
              </span>
              <Button
                type='button'
                variant='outline'
                size='icon'
                aria-label={t('Next page')}
                disabled={page >= pages}
                onClick={() => setPage(page + 1)}
              >
                <ChevronRight />
              </Button>
            </div>
          )}
        </div>
      </SectionPageLayout.Content>
    </SectionPageLayout>
  )
}
