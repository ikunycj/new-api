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
import { useQuery, useQueryClient } from '@tanstack/react-query'
import dayjs from 'dayjs'
import {
  CheckCheck,
  ChevronLeft,
  ChevronRight,
  RefreshCw,
  Search,
  X,
} from 'lucide-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'

import { Dialog } from '@/components/dialog'
import { SectionPageLayout } from '@/components/layout'
import { Button } from '@/components/ui/button'
import { Checkbox } from '@/components/ui/checkbox'
import { Input } from '@/components/ui/input'
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from '@/components/ui/table'
import { Tabs, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { formatQuotaWithCurrency as money } from '@/lib/currency'
import { useAuthStore } from '@/stores/auth-store'

import { fetchTickets, type Ticket, type Decision } from './api'
import { ReviewDialog } from './review-dialog'

function when(time: number) {
  return time ? dayjs.unix(time).format('YYYY-MM-DD HH:mm') : '–'
}

export function Tickets() {
  const { t } = useTranslation()
  const userID = useAuthStore((s) => s.auth.user?.id)
  const client = useQueryClient()
  const [all, setAll] = useState(false)
  const [query, setQuery] = useState('')
  const [days, setDays] = useState(0)
  const [status, setStatus] = useState('')
  const [page, setPage] = useState(1)
  const [size, setSize] = useState(10)
  const [ids, setIds] = useState<number[]>([])
  const [detail, setDetail] = useState<Ticket>()
  const [review, setReview] = useState<{
    tickets: Ticket[]
    decision: Decision
  }>()
  function reset(next = 1) {
    setIds([])
    setPage(next)
  }
  const params = {
    p: page,
    page_size: size,
    status: all ? status : 'pending',
    q: query,
    from: days
      ? dayjs()
          .startOf('day')
          .subtract(days - 1, 'day')
          .unix()
      : 0,
  }
  const list = useQuery({
    queryKey: ['tickets', 'list', userID, params],
    queryFn: () => fetchTickets(params),
    refetchInterval: 60000,
  })
  const rows = list.data?.records.items ?? []
  const total = list.data?.records.total ?? 0
  const pending = rows.filter((row) => row.status === 'pending')
  const selected = pending.filter((row) => ids.includes(row.id))
  const states = {
    pending: t('Pending approval'),
    approved: t('Request approved'),
    rejected: t('Request rejected'),
  }
  function reviewer(row: Ticket) {
    if (!row.reviewed_at) return '–'
    return row.reviewer_id ? `${t('Admin')} #${row.reviewer_id}` : t('System')
  }
  const type = t('New user trial credit request')
  const search = t('Search by username, request ID or IP')
  const selectClass = 'h-9 rounded-full border bg-card px-3 text-sm'
  return (
    <SectionPageLayout>
      <SectionPageLayout.Title>
        {t('Tickets and approvals')}
      </SectionPageLayout.Title>
      <SectionPageLayout.Actions>
        <Button
          variant='outline'
          disabled={list.isFetching}
          onClick={() => client.invalidateQueries({ queryKey: ['tickets'] })}
        >
          <RefreshCw aria-hidden />
          {t('Refresh')}
        </Button>
      </SectionPageLayout.Actions>
      <SectionPageLayout.Content>
        <div className='min-w-0 space-y-4'>
          <Tabs
            className='border-b pb-0.5'
            value={all ? 'all' : 'pending'}
            onValueChange={(value) => {
              setAll(value === 'all')
              reset()
            }}
          >
            <TabsList variant='line'>
              <TabsTrigger value='pending'>
                {states.pending}
                <span className='bg-primary/10 text-primary rounded-full px-2 text-xs'>
                  {list.data?.pending ?? 0}
                </span>
              </TabsTrigger>
              <TabsTrigger value='all'>{t('All records')}</TabsTrigger>
            </TabsList>
          </Tabs>
          <div className='flex flex-wrap items-center gap-2'>
            <form
              className='relative w-full sm:w-72'
              onSubmit={(e) => {
                e.preventDefault()
                setQuery(
                  String(
                    new FormData(e.currentTarget).get('search') ?? ''
                  ).trim()
                )
                reset()
              }}
            >
              <Input
                name='search'
                type='search'
                placeholder={search}
                aria-label={search}
                className='ps-9'
                onChange={(e) => {
                  if (!e.target.value) {
                    setQuery('')
                    reset()
                  }
                }}
              />
              <Button
                className='absolute start-1 top-1/2 -translate-y-1/2'
                variant='ghost'
                size='icon-sm'
                type='submit'
                aria-label={t('Search')}
              >
                <Search aria-hidden />
              </Button>
            </form>
            <span className='text-muted-foreground text-sm'>{type}</span>
            <select
              aria-label={t('Date range')}
              className={selectClass}
              value={days}
              onChange={(e) => {
                setDays(Number(e.target.value))
                reset()
              }}
            >
              <option value={0}>{t('All time')}</option>
              <option value={1}>{t('Today')}</option>
              <option value={7}>{t('Last 7 days')}</option>
              <option value={30}>{t('Last 30 days')}</option>
            </select>
            {all && (
              <select
                className={selectClass}
                aria-label={t('Status')}
                value={status}
                onChange={(e) => {
                  setStatus(e.target.value)
                  reset()
                }}
              >
                <option value=''>{t('All statuses')}</option>
                {Object.entries(states).map(([k, v]) => (
                  <option key={k} value={k}>
                    {v}
                  </option>
                ))}
              </select>
            )}
            {selected.length > 0 && (
              <div className='ms-auto flex flex-wrap items-center gap-2'>
                <span className='text-muted-foreground text-sm'>
                  {t('{{n}} selected, total {{amount}}', {
                    n: selected.length,
                    amount: money(
                      selected.reduce((sum, row) => sum + row.amount, 0)
                    ),
                  })}
                </span>
                <Button
                  variant='outline'
                  className='text-destructive'
                  onClick={() =>
                    setReview({ tickets: selected, decision: 'rejected' })
                  }
                >
                  <X />
                  {t('Batch reject')}
                </Button>
                <Button
                  onClick={() =>
                    setReview({ tickets: selected, decision: 'approved' })
                  }
                >
                  <CheckCheck />
                  {t('Batch approve')}
                </Button>
              </div>
            )}
          </div>
          <div className='bg-card overflow-hidden rounded-lg border'>
            <Table>
              <TableHeader className='bg-muted/50'>
                <TableRow>
                  <TableHead className='w-10 ps-4'>
                    <Checkbox
                      aria-label={t('Select all')}
                      disabled={!pending.length}
                      checked={
                        !!pending.length && selected.length === pending.length
                      }
                      indeterminate={
                        selected.length > 0 && selected.length < pending.length
                      }
                      onCheckedChange={(value) =>
                        setIds(value ? pending.map((row) => row.id) : [])
                      }
                    />
                  </TableHead>
                  <TableHead>{t('Application number')}</TableHead>
                  <TableHead>{t('Applicant')}</TableHead>
                  <TableHead>{t('Request IP')}</TableHead>
                  <TableHead>{t('Submitted at')}</TableHead>
                  {!all && (
                    <TableHead>{t('Previous request from this IP')}</TableHead>
                  )}
                  <TableHead>{t('Trial credit')}</TableHead>
                  <TableHead>{t('Status')}</TableHead>
                  {all && (
                    <>
                      <TableHead>{t('Reviewed by')}</TableHead>
                      <TableHead>{t('Reviewed at')}</TableHead>
                    </>
                  )}
                  <TableHead className='pe-4 text-end'>
                    {t('Actions')}
                  </TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {rows.map((row) => (
                  <TableRow
                    key={row.id}
                    data-state={ids.includes(row.id) ? 'selected' : undefined}
                  >
                    <TableCell className='ps-4'>
                      {row.status === 'pending' && (
                        <Checkbox
                          aria-label={`#${row.id}`}
                          checked={ids.includes(row.id)}
                          onCheckedChange={(checked) =>
                            setIds(
                              checked
                                ? [...ids, row.id]
                                : ids.filter((id) => id !== row.id)
                            )
                          }
                        />
                      )}
                    </TableCell>
                    <TableCell className='text-muted-foreground'>
                      #{row.id}
                    </TableCell>
                    <TableCell>
                      <strong>{row.username}</strong>
                      <div className='text-muted-foreground'>{row.email}</div>
                    </TableCell>
                    <TableCell>{row.ip}</TableCell>
                    <TableCell>{when(row.submitted_at)}</TableCell>
                    {!all && <TableCell>{when(row.previous_at)}</TableCell>}
                    <TableCell className='font-semibold'>
                      {money(row.amount)}
                    </TableCell>
                    <TableCell>
                      <span
                        className='bg-muted data-[status=pending]:bg-warning/20 data-[status=approved]:text-success data-[status=rejected]:text-destructive rounded-full px-2 py-1'
                        data-status={row.status}
                      >
                        {states[row.status]}
                      </span>
                    </TableCell>
                    {all && (
                      <>
                        <TableCell>{reviewer(row)}</TableCell>
                        <TableCell>{when(row.reviewed_at)}</TableCell>
                      </>
                    )}
                    <TableCell className='text-end'>
                      {row.status === 'pending' && (
                        <>
                          <Button
                            variant='ghost'
                            size='sm'
                            className='text-primary'
                            onClick={() =>
                              setReview({
                                tickets: [row],
                                decision: 'approved',
                              })
                            }
                          >
                            {t('Approve request')}
                          </Button>
                          <Button
                            variant='ghost'
                            size='sm'
                            onClick={() =>
                              setReview({
                                tickets: [row],
                                decision: 'rejected',
                              })
                            }
                          >
                            {t('Reject request')}
                          </Button>
                        </>
                      )}
                      <Button
                        variant='ghost'
                        size='sm'
                        className='text-muted-foreground'
                        onClick={() => setDetail(row)}
                      >
                        {t('Details')}
                      </Button>
                    </TableCell>
                  </TableRow>
                ))}
              </TableBody>
            </Table>
            {!rows.length && (
              <div className='text-muted-foreground py-12 text-center'>
                {list.isPending && t('Loading...')}
                {list.isError && t('Request failed')}
                {list.isSuccess && t('No records')}
              </div>
            )}
          </div>
          <div className='flex items-center justify-end gap-3 text-sm'>
            <span className='me-auto'>
              {t('Total')} {total}
            </span>
            <select
              className={selectClass}
              aria-label={t('Rows per page')}
              value={size}
              onChange={(e) => {
                setSize(Number(e.target.value))
                reset()
              }}
            >
              {[10, 20, 50].map((n) => (
                <option key={n}>{n}</option>
              ))}
            </select>
            <Button
              size='icon-sm'
              variant='outline'
              disabled={page === 1}
              aria-label={t('Previous')}
              onClick={() => reset(page - 1)}
            >
              <ChevronLeft />
            </Button>
            {page} / {Math.max(1, Math.ceil(total / size))}
            <Button
              size='icon-sm'
              variant='outline'
              disabled={page * size >= total}
              aria-label={t('Next')}
              onClick={() => reset(page + 1)}
            >
              <ChevronRight />
            </Button>
          </div>
          {review && (
            <ReviewDialog
              {...review}
              close={() => setReview(undefined)}
              onComplete={() =>
                reset(
                  page > 1 && review.tickets.length === rows.length
                    ? page - 1
                    : page
                )
              }
            />
          )}
          {detail && (
            <Dialog
              open
              title={`${type} #${detail.id}`}
              onOpenChange={() => setDetail(undefined)}
            >
              <dl className='space-y-3 text-sm'>
                {[
                  [t('Applicant'), `${detail.username} #${detail.user_id}`],
                  [t('Email'), detail.email],
                  [t('Request IP'), detail.ip],
                  [t('Submitted at'), when(detail.submitted_at)],
                  [
                    t('Same-IP detection window'),
                    `${detail.window_minutes} ${t('Minutes')}`,
                  ],
                  [
                    t('Previous request from this IP'),
                    when(detail.previous_at),
                  ],
                  [t('Trial credit'), money(detail.amount)],
                  [t('Status'), states[detail.status]],
                  [t('Reviewed by'), reviewer(detail)],
                  [t('Reviewed at'), when(detail.reviewed_at)],
                  [t('Rejection reason'), detail.reason],
                ].map(
                  ([key, value]) =>
                    value && (
                      <div key={key} className='flex justify-between gap-4'>
                        <dt className='text-muted-foreground'>{key}</dt>
                        <dd className='text-end wrap-anywhere'>{value}</dd>
                      </div>
                    )
                )}
              </dl>
            </Dialog>
          )}
        </div>
      </SectionPageLayout.Content>
    </SectionPageLayout>
  )
}
