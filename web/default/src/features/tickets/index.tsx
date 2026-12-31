/*
Copyright (C) 2023-2026 QuantumNous

This program is free software: you can redistribute it and/or modify
it under the terms of the GNU Affero General Public License as published by
the Free Software Foundation, either version 3 of the License, or (at your
option) any later version.
*/
import { useQuery, useQueryClient } from '@tanstack/react-query'
import { getRouteApi } from '@tanstack/react-router'
import dayjs from 'dayjs'
import { CheckCheck, RefreshCw, X } from 'lucide-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'

import { DataTablePage, useDataTable } from '@/components/data-table'
import { SectionPageLayout } from '@/components/layout'
import { Button } from '@/components/ui/button'
import { useMediaQuery } from '@/hooks'
import { useTableUrlState } from '@/hooks/use-table-url-state'
import { formatQuotaWithCurrency as money } from '@/lib/currency'
import { useAuthStore } from '@/stores/auth-store'

import {
  fetchTickets,
  type Decision,
  type Ticket,
  type TrialTicket,
} from './api'
import { ReviewDialog } from './review-dialog'
import { RevokeDialog } from './revoke-dialog'
import { TicketDetailsDialog, useTicketColumns } from './ticket-columns'

const route = getRouteApi('/_authenticated/tickets/')

export function Tickets() {
  const { t } = useTranslation()
  const userID = useAuthStore((s) => s.auth.user?.id)
  const client = useQueryClient()
  const isMobile = useMediaQuery('(max-width: 640px)')
  const search = route.useSearch()
  const navigate = route.useNavigate()
  const [detail, setDetail] = useState<Ticket>()
  const [revoke, setRevoke] = useState<Ticket>()
  const [review, setReview] = useState<{
    tickets: Ticket[]
    decision: Decision
  }>()

  const params = {
    p: search.page ?? 1,
    page_size: search.pageSize ?? 20,
    status: search.status?.[0] ?? '',
    type: search.type?.[0] ?? '',
    q: search.filter ?? '',
    from: search.days?.[0]
      ? dayjs()
          .startOf('day')
          .subtract(Number(search.days[0]) - 1, 'day')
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
  const {
    globalFilter,
    onGlobalFilterChange,
    columnFilters,
    onColumnFiltersChange,
    pagination,
    onPaginationChange,
    ensurePageInRange,
  } = useTableUrlState({
    search,
    navigate,
    pagination: { defaultPage: 1, defaultPageSize: 20 },
    globalFilter: { enabled: true, key: 'filter' },
    columnFilters: [
      { columnId: 'type', searchKey: 'type', type: 'array' },
      { columnId: 'status', searchKey: 'status', type: 'array' },
      { columnId: 'submitted_at', searchKey: 'days', type: 'array' },
    ],
  })
  const onReview = (tickets: Ticket[], decision: Decision) => {
    setReview({ tickets, decision })
  }
  const { columns, filters } = useTicketColumns({
    hasPendingTrials: rows.some(
      (row) => row.status === 'pending' && row.type === 'trial_quota'
    ),
    isMobile,
    showDetails: setDetail,
    review: onReview,
    revoke: setRevoke,
  })
  const { table } = useDataTable({
    data: rows,
    columns,
    enableRowSelection: (row) =>
      row.original.type === 'trial_quota' && row.original.status === 'pending',
    getRowId: (row) => `${row.type}-${row.id}`,
    columnFilters,
    globalFilter,
    pagination,
    onPaginationChange,
    onGlobalFilterChange,
    onColumnFiltersChange,
    manualFiltering: true,
    manualPagination: true,
    totalCount: total,
    ensurePageInRange,
  })
  const reviewable = table
    .getSelectedRowModel()
    .rows.map((row) => row.original)
    .filter((row): row is TrialTicket => row.type === 'trial_quota')
  const onComplete = () => {
    table.resetRowSelection()
    void client.invalidateQueries({ queryKey: ['tickets'] })
  }

  return (
    <SectionPageLayout fixedContent>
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
        <DataTablePage
          table={table}
          columns={columns}
          isLoading={list.isPending}
          isFetching={list.isFetching}
          emptyTitle={t('No records')}
          emptyDescription={t('No records')}
          applyHeaderSize
          toolbarProps={{
            searchPlaceholder: t('Search by user, ID, IP or subdomain'),
            searchDebounceMs: 300,
            filters,
          }}
          bulkActions={
            reviewable.length > 0 ? (
              <div className='ms-auto flex items-center gap-2'>
                <span className='text-muted-foreground text-sm'>
                  {t('{{n}} selected, total {{amount}}', {
                    n: reviewable.length,
                    amount: money(
                      reviewable.reduce(
                        (sum, row) => sum + row.details.amount,
                        0
                      )
                    ),
                  })}
                </span>
                <Button
                  variant='outline'
                  className='text-destructive'
                  onClick={() => onReview(reviewable, 'rejected')}
                >
                  <X />
                  {t('Batch reject')}
                </Button>
                <Button onClick={() => onReview(reviewable, 'approved')}>
                  <CheckCheck />
                  {t('Batch approve')}
                </Button>
              </div>
            ) : null
          }
        />
        {review && (
          <ReviewDialog
            {...review}
            suffix={list.data?.domain_suffix ?? ''}
            close={() => setReview(undefined)}
            onComplete={onComplete}
          />
        )}
        {detail && (
          <TicketDetailsDialog
            ticket={detail}
            close={() => setDetail(undefined)}
          />
        )}
        {revoke && (
          <RevokeDialog
            ticket={revoke}
            close={() => setRevoke(undefined)}
            onComplete={onComplete}
          />
        )}
      </SectionPageLayout.Content>
    </SectionPageLayout>
  )
}
