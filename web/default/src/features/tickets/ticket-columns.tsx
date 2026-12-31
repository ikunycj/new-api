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
import type { ColumnDef, Row, Table } from '@tanstack/react-table'
import dayjs from 'dayjs'
import { useTranslation } from 'react-i18next'

import { Dialog } from '@/components/dialog'
import { Button } from '@/components/ui/button'
import { Checkbox } from '@/components/ui/checkbox'
import { formatQuotaWithCurrency as money } from '@/lib/currency'

import type { Decision, Ticket } from './api'

function when(time: number) {
  return time ? dayjs.unix(time).format('YYYY-MM-DD HH:mm') : '–'
}

function useTicketLabels() {
  const { t } = useTranslation()
  const states = {
    pending: t('Pending approval'),
    approved: t('Request approved'),
    rejected: t('Request rejected'),
  }
  function reviewer(row: Ticket) {
    if (!row.reviewed_at) return '–'
    return row.reviewer_id ? `${t('Admin')} #${row.reviewer_id}` : t('System')
  }
  const types = {
    trial_quota: t('New user trial credit request'),
    agent_application: t('Agent application'),
  }
  return { types, states, reviewer }
}

export function SelectPendingTrials(props: { table: Table<Ticket> }) {
  const { t } = useTranslation()
  return (
    <Checkbox
      aria-label={t('Select pending trial credit requests')}
      checked={props.table.getIsAllPageRowsSelected()}
      indeterminate={props.table.getIsSomePageRowsSelected()}
      onCheckedChange={(checked) =>
        props.table.toggleAllPageRowsSelected(checked)
      }
    />
  )
}

function TrialCheckbox(props: { row: Row<Ticket> }) {
  if (!props.row.getCanSelect()) return null
  return (
    <Checkbox
      aria-label={`#${props.row.original.id}`}
      checked={props.row.getIsSelected()}
      onCheckedChange={(checked) => props.row.toggleSelected(checked)}
    />
  )
}

// oxlint-disable-next-line react/only-export-components
export function useTicketColumns(props: {
  hasPendingTrials: boolean
  isMobile: boolean
  showDetails: (ticket: Ticket) => void
  review: (tickets: Ticket[], decision: Decision) => void
  revoke: (ticket: Ticket) => void
}) {
  const { t } = useTranslation()
  const { types, states, reviewer } = useTicketLabels()
  const columns: ColumnDef<Ticket>[] = [
    {
      accessorKey: 'id',
      header: t('Application number'),
      size: 90,
      enableHiding: false,
      enableSorting: false,
      cell: ({ row }) => (
        <div className='text-muted-foreground flex items-center gap-2'>
          {props.isMobile && <TrialCheckbox row={row} />}#{row.original.id}
        </div>
      ),
    },
    {
      accessorKey: 'type',
      header: t('Summary'),
      enableHiding: false,
      enableSorting: false,
      size: 185,
      meta: { mobileTitle: true },
      cell: ({ row: { original: ticket } }) => (
        <div className='wrap-anywhere whitespace-normal sm:max-w-64'>
          <div className='text-muted-foreground text-xs'>
            {types[ticket.type]}
          </div>
          <strong>
            {ticket.type === 'trial_quota'
              ? money(ticket.details.amount)
              : ticket.details.approved_domain || ticket.details.subdomain}
          </strong>
          {ticket.type === 'trial_quota' &&
            ticket.status === 'pending' &&
            !!ticket.details.previous_at && (
              <div className='text-muted-foreground text-xs'>
                {t('Previous request from this IP')} ·{' '}
                {when(ticket.details.previous_at)}
              </div>
            )}
        </div>
      ),
    },
    {
      accessorKey: 'username',
      header: t('Applicant'),
      size: 205,
      enableHiding: false,
      enableSorting: false,
      cell: ({ row }) => (
        <div className='wrap-anywhere whitespace-normal sm:max-w-64'>
          <strong>{row.original.username}</strong>
          <div className='text-muted-foreground'>{row.original.email}</div>
        </div>
      ),
    },
    {
      accessorKey: 'ip',
      header: t('Request IP'),
      size: 134,
      enableSorting: false,
      cell: ({ row }) => (
        <span className='wrap-anywhere whitespace-normal'>
          {row.original.ip}
        </span>
      ),
    },
    {
      accessorKey: 'submitted_at',
      header: t('Submitted at'),
      size: 160,
      enableSorting: false,
      cell: ({ row }) => when(row.original.submitted_at),
    },
    {
      accessorKey: 'status',
      header: t('Status'),
      size: 100,
      enableSorting: false,
      meta: { mobileBadge: true },
      cell: ({ row }) => (
        <span
          className='bg-muted data-[status=pending]:bg-warning/20 data-[status=approved]:text-success data-[status=rejected]:text-destructive rounded-full px-2 py-1'
          data-status={row.original.status}
        >
          {states[row.original.status]}
        </span>
      ),
    },
    {
      accessorKey: 'reviewer_id',
      header: t('Reviewed by'),
      size: 102,
      enableSorting: false,
      cell: ({ row }) => reviewer(row.original),
    },
    {
      accessorKey: 'reviewed_at',
      header: t('Reviewed at'),
      size: 160,
      enableSorting: false,
      cell: ({ row }) => when(row.original.reviewed_at),
    },
    {
      id: 'actions',
      header: t('Actions'),
      enableHiding: false,
      meta: { pinned: 'right' },
      cell: ({ row: { original: ticket } }) => (
        <div className='flex flex-wrap items-center justify-end sm:flex-nowrap'>
          {ticket.status === 'pending' && (
            <>
              <Button
                variant='ghost'
                size='sm'
                className='text-primary'
                onClick={() => props.review([ticket], 'approved')}
              >
                {t('Approve request')}
              </Button>
              <Button
                variant='ghost'
                size='sm'
                onClick={() => props.review([ticket], 'rejected')}
              >
                {t('Reject request')}
              </Button>
            </>
          )}
          {ticket.status === 'approved' && ticket.can_revoke && (
            <Button
              variant='ghost'
              size='sm'
              className='text-destructive'
              onClick={() => props.revoke(ticket)}
            >
              {t('Revoke approval')}
            </Button>
          )}
          <Button
            variant='ghost'
            size='sm'
            className='text-muted-foreground'
            onClick={() => props.showDetails(ticket)}
          >
            {t('Details')}
          </Button>
        </div>
      ),
    },
  ]
  if (props.hasPendingTrials && !props.isMobile) {
    columns.unshift({
      id: 'select',
      header: ({ table }) => <SelectPendingTrials table={table} />,
      cell: ({ row }) => <TrialCheckbox row={row} />,
      size: 40,
      enableHiding: false,
      enableSorting: false,
    })
  }
  const filters = [
    {
      columnId: 'type',
      title: t('Type'),
      singleSelect: true,
      options: Object.entries(types).map(([value, label]) => ({
        value,
        label,
      })),
    },
    {
      columnId: 'submitted_at',
      title: t('Date range'),
      singleSelect: true,
      options: [
        { value: '1', label: t('Today') },
        { value: '7', label: t('Last 7 days') },
        { value: '30', label: t('Last 30 days') },
      ],
    },
    {
      columnId: 'status',
      title: t('Status'),
      singleSelect: true,
      options: Object.entries(states).map(([value, label]) => ({
        value,
        label,
      })),
    },
  ]
  return { columns, filters }
}

export function TicketDetailsDialog(props: {
  ticket: Ticket
  close: () => void
}) {
  const { t } = useTranslation()
  const { types, states, reviewer } = useTicketLabels()
  const detail = props.ticket
  return (
    <Dialog
      open
      title={`${types[detail.type]} #${detail.id}`}
      onOpenChange={props.close}
    >
      <dl className='space-y-3 text-sm'>
        {[
          [t('Applicant'), `${detail.username} #${detail.user_id}`],
          [t('Email'), detail.email],
          [t('Request IP'), detail.ip],
          [t('Submitted at'), when(detail.submitted_at)],
          ...(detail.type === 'trial_quota'
            ? [
                [
                  t('Same-IP detection window'),
                  `${detail.details.window_minutes} ${t('Minutes')}`,
                ],
                [
                  t('Previous request from this IP'),
                  when(detail.details.previous_at),
                ],
                [t('Trial credit'), money(detail.details.amount)],
              ]
            : [
                [t('Previous domain'), detail.details.previous_domain],
                [t('Requested subdomain'), detail.details.subdomain],
                [t('Approved subdomain'), detail.details.approved_domain],
              ]),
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
  )
}
