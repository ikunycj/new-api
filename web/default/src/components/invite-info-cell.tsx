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
import type { ColumnDef } from '@tanstack/react-table'
import { Search } from 'lucide-react'
import { useState, type FormEvent } from 'react'
import { useTranslation } from 'react-i18next'

import { DataTablePage, useDataTable } from '@/components/data-table'
import { Button } from '@/components/ui/button'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
import {
  InputGroup,
  InputGroupButton,
  InputGroupInput,
} from '@/components/ui/input-group'
import { NativeSelect, NativeSelectOption } from '@/components/ui/native-select'
import { api } from '@/lib/api'
import { cn } from '@/lib/utils'

export type InviteInfo = {
  invited_count?: number
  income_cents?: number
  inviter_user_id?: number
  inviter_username?: string
  inviter_email?: string
}

type InviteActivity = {
  id: number
  invitee_user_id: number
  username: string
  email: string
  operation_type: 'invitation' | 'top_up'
  topup_amount_cents: number
  cashback_amount_cents: number
  cumulative_cashback_cents: number
  occurred_at: number
}

type InviteActivityResponse = {
  success: boolean
  message?: string
  data?: {
    items: InviteActivity[]
    total: number
  }
}

function formatCNY(cents: number) {
  return new Intl.NumberFormat(undefined, {
    style: 'currency',
    currency: 'CNY',
  }).format(cents / 100)
}

function inviterLabel(info: InviteInfo) {
  if (!info.inviter_user_id) return ''
  const identity = info.inviter_email || info.inviter_username || ''
  return identity
    ? `${identity} ${info.inviter_user_id}`
    : String(info.inviter_user_id)
}

function operationLabel(
  t: (key: string) => string,
  operationType: InviteActivity['operation_type']
) {
  return operationType === 'invitation' ? t('Invitation') : t('Top-up')
}

export function InviteActivityList({
  scope,
  userId,
}: {
  scope: 'admin' | 'agent'
  userId: number
}) {
  const { t } = useTranslation()
  const [keywordInput, setKeywordInput] = useState('')
  const [keyword, setKeyword] = useState('')
  const [operationType, setOperationType] = useState('')
  const [pagination, setPagination] = useState({ pageIndex: 0, pageSize: 10 })

  const query = useQuery({
    queryKey: [
      scope,
      'affiliate',
      'invite-activities',
      userId,
      keyword,
      operationType,
      pagination,
    ],
    queryFn: async ({ signal }) => {
      const { data } = await api.get<InviteActivityResponse>(
        scope === 'agent'
          ? '/api/affiliate/invite-activities'
          : `/api/affiliate/admin/users/${userId}/invite-activities`,
        {
          signal,
          disableDuplicate: true,
          params: {
            keyword,
            operation_type: operationType,
            p: pagination.pageIndex + 1,
            page_size: pagination.pageSize,
          },
        }
      )
      if (!data.success || !data.data) {
        throw new Error(data.message || t('Loading failed'))
      }
      return data.data
    },
  })
  const columns: ColumnDef<InviteActivity>[] = [
    {
      id: 'invitee_user_id',
      header: t('User ID'),
      size: 96,
      cell: ({ row }) => row.original.invitee_user_id,
    },
    {
      id: 'username',
      header: t('Username'),
      meta: { mobileTitle: true },
      cell: ({ row }) => row.original.username || '-',
    },
    {
      id: 'email',
      header: t('Email'),
      size: 210,
      cell: ({ row }) => row.original.email || '-',
    },
    {
      id: 'operation_type',
      header: t('Operation type'),
      size: 116,
      meta: { mobileBadge: true },
      cell: ({ row }) => operationLabel(t, row.original.operation_type),
    },
    {
      id: 'topup_amount_cents',
      header: t('Top-up amount'),
      cell: ({ row }) => formatCNY(row.original.topup_amount_cents),
    },
    {
      id: 'cashback_amount_cents',
      header: t('Cashback amount'),
      cell: ({ row }) => formatCNY(row.original.cashback_amount_cents),
    },
    {
      id: 'cumulative_cashback_cents',
      header: t('Cumulative cashback'),
      cell: ({ row }) => formatCNY(row.original.cumulative_cashback_cents),
    },
  ]
  const { table } = useDataTable({
    data: query.data?.items ?? [],
    columns,
    getRowId: (item) => `${item.operation_type}-${item.id}`,
    manualFiltering: true,
    manualPagination: true,
    pagination,
    onPaginationChange: setPagination,
    totalCount: query.data?.total ?? 0,
    enableRowSelection: false,
  })

  function search(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    setKeyword(keywordInput.trim())
    setPagination({ ...pagination, pageIndex: 0 })
  }

  return (
    <DataTablePage
      table={table}
      columns={columns}
      className={scope === 'admin' ? 'h-[min(60dvh,34rem)]' : undefined}
      paginationInFooter={scope === 'agent'}
      showPagination={!!query.data?.total}
      isLoading={query.isPending}
      isFetching={query.isFetching}
      emptyTitle={
        query.isError ? t('Loading failed') : t('No referral records')
      }
      emptyDescription=''
      toolbar={
        <form className='flex flex-wrap items-center gap-2' onSubmit={search}>
          <InputGroup className='min-w-64 flex-1'>
            <InputGroupInput
              value={keywordInput}
              placeholder={t('Search by user ID, username, or email')}
              onChange={(event) => setKeywordInput(event.target.value)}
            />
            <InputGroupButton type='submit' aria-label={t('Search')}>
              <Search />
            </InputGroupButton>
          </InputGroup>
          <NativeSelect
            value={operationType}
            aria-label={t('Operation type')}
            onChange={(event) => {
              setOperationType(event.target.value)
              setPagination({ ...pagination, pageIndex: 0 })
            }}
          >
            <NativeSelectOption value=''>
              {t('All operations')}
            </NativeSelectOption>
            <NativeSelectOption value='invitation'>
              {t('Invitation')}
            </NativeSelectOption>
            <NativeSelectOption value='top_up'>
              {t('Top-up')}
            </NativeSelectOption>
          </NativeSelect>
        </form>
      }
    />
  )
}

export function InviteInfoCell(props: {
  userId: number
  info?: InviteInfo
  className?: string
}) {
  const { t } = useTranslation()
  const [open, setOpen] = useState(false)
  const info = props.info ?? {}
  const inviter = inviterLabel(info)

  return (
    <>
      <div
        className={cn('max-w-80 min-w-64 space-y-1 text-sm', props.className)}
      >
        <div className='font-medium'>
          {t('Invited: {{count}}', { count: info.invited_count ?? 0 })}{' '}
          {t('Revenue: {{amount}}', {
            amount: formatCNY(info.income_cents ?? 0),
          })}
        </div>
        <div className='text-muted-foreground flex flex-wrap items-center gap-x-2 gap-y-1'>
          <span>
            {t('Inviter: {{name}}', {
              name: inviter || t('No Inviter'),
            })}
          </span>
          <Button
            type='button'
            variant='link'
            size='sm'
            className='h-auto p-0'
            onClick={() => setOpen(true)}
          >
            {t('Details')}
          </Button>
        </div>
      </div>
      <Dialog open={open} onOpenChange={setOpen}>
        <DialogContent className='flex max-h-[90vh] max-w-[calc(100%-2rem)] flex-col overflow-hidden sm:max-w-6xl'>
          <DialogHeader>
            <DialogTitle>{t('Invitation details')}</DialogTitle>
            <DialogDescription>
              {t(
                'View invitation and successful top-up records for this user.'
              )}
            </DialogDescription>
          </DialogHeader>
          {open && (
            <InviteActivityList
              key={props.userId}
              scope='admin'
              userId={props.userId}
            />
          )}
        </DialogContent>
      </Dialog>
    </>
  )
}
