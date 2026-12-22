/*
Copyright (C) 2023-2026 QuantumNous

This program is free software: you can redistribute it and/or modify
it under the terms of the GNU Affero General Public License as published by
the Free Software Foundation, either version 3 of the License, or
(at your option) any later version.

This program is distributed in the hope that it will be useful,
but WITHOUT ANY WARRANTY; without even the implied warranty of
MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the
GNU Affero General Public License for more details.

You should have received a copy of the GNU Affero General Public License
along with this program. If not, see <https://www.gnu.org/licenses/>.

For commercial licensing, please contact support@quantumnous.com
*/
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import type { ColumnFiltersState } from '@tanstack/react-table'
import { Plus } from 'lucide-react'
import { useMemo, useState, type FormEvent } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { ConfirmDialog } from '@/components/confirm-dialog'
import { DataTablePage, useDataTable } from '@/components/data-table'
import { MultiSelect, type Option } from '@/components/multi-select'
import { Button } from '@/components/ui/button'
import { Checkbox } from '@/components/ui/checkbox'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
import {
  Field,
  FieldError,
  FieldGroup,
  FieldLabel,
} from '@/components/ui/field'
import { Input } from '@/components/ui/input'
import { Spinner } from '@/components/ui/spinner'

import { getUserGroupColumns } from './user-group-columns'
import {
  createUserGroup,
  deleteUserGroup,
  getPricingGroupCatalog,
  PRICING_GROUP_CATALOG_QUERY_KEY,
  getUserGroupSummaries,
  updateUserGroup,
  type UpdateUserGroupRequest,
  type UserGroupSummary,
} from './user-groups-api'

const EMPTY_GROUPS: UserGroupSummary[] = []
const USER_GROUP_QUERY_KEY = ['admin', 'user-groups'] as const

type UpdateUserGroupVariables = {
  group: UserGroupSummary
  request: UpdateUserGroupRequest
}

export function UserGroupManagementSection() {
  const { t } = useTranslation()

  const queryClient = useQueryClient()
  const [columnFilters, setColumnFilters] = useState<ColumnFiltersState>([])
  const [createOpen, setCreateOpen] = useState(false)
  const [name, setName] = useState('')
  const [deleteTarget, setDeleteTarget] = useState<UserGroupSummary | null>(
    null
  )
  const [editTarget, setEditTarget] = useState<UserGroupSummary | null>(null)
  const [editName, setEditName] = useState('')
  const [topupRatio, setTopupRatio] = useState('1')
  const [pricingGroups, setPricingGroups] = useState<string[]>([])
  const [allPricingGroups, setAllPricingGroups] = useState(true)

  const openEditDialog = (group: UserGroupSummary) => {
    const selectedGroups = group.pricing_groups ?? []
    const isAll =
      group.pricing_groups_all === true ||
      selectedGroups.includes('*') ||
      selectedGroups.length === 0
    setEditName(group.name)
    setTopupRatio(String(group.topup_ratio ?? 1))
    setAllPricingGroups(isAll)
    setPricingGroups(isAll ? [] : selectedGroups)
    setEditTarget(group)
  }

  const groupsQuery = useQuery({
    queryKey: USER_GROUP_QUERY_KEY,
    queryFn: getUserGroupSummaries,
  })

  const pricingGroupsQuery = useQuery({
    queryKey: PRICING_GROUP_CATALOG_QUERY_KEY,
    queryFn: getPricingGroupCatalog,
  })

  const pricingGroupOptions = useMemo<Option[]>(
    () =>
      (pricingGroupsQuery.data?.names ?? [])
        .filter(
          (group) => pricingGroupsQuery.data?.groupTypes[group] === 'normal'
        )
        .map((group) => ({
          label: pricingGroupsQuery.data?.displayNames[group] || group,
          value: group,
        })),
    [pricingGroupsQuery.data]
  )

  const createMutation = useMutation({
    mutationFn: createUserGroup,
    onSuccess: async () => {
      setName('')
      setColumnFilters([])
      setCreateOpen(false)
      toast.success(t('User group created'))
      await Promise.all([
        queryClient.invalidateQueries({ queryKey: USER_GROUP_QUERY_KEY }),
        queryClient.invalidateQueries({ queryKey: ['groups'] }),
      ])
    },
    onError: (error) => {
      toast.error(
        error instanceof Error
          ? error.message
          : t('Failed to create user group')
      )
    },
  })

  const deleteMutation = useMutation({
    mutationFn: deleteUserGroup,
    onSuccess: async () => {
      setDeleteTarget(null)
      toast.success(t('User group deleted'))
      await Promise.all([
        queryClient.invalidateQueries({ queryKey: USER_GROUP_QUERY_KEY }),
        queryClient.invalidateQueries({ queryKey: ['groups'] }),
      ])
    },
    onError: (error) => {
      toast.error(
        error instanceof Error
          ? error.message
          : t('Failed to delete user group')
      )
    },
  })

  const updateMutation = useMutation({
    mutationFn: (variables: UpdateUserGroupVariables) =>
      updateUserGroup(variables.group.name, variables.request),
    onSuccess: async (updatedGroup) => {
      queryClient.setQueryData<UserGroupSummary[]>(
        USER_GROUP_QUERY_KEY,
        (groups) =>
          groups?.map((group) =>
            group.id === updatedGroup.id
              ? {
                  ...updatedGroup,
                  active_today: group.active_today,
                  active_month: group.active_month,
                }
              : group
          )
      )
      setEditTarget(null)
      toast.success(t('User group updated'))
      await Promise.all([
        queryClient.invalidateQueries({ queryKey: USER_GROUP_QUERY_KEY }),
        queryClient.invalidateQueries({ queryKey: ['groups'] }),
        queryClient.invalidateQueries({ queryKey: ['users'] }),
        queryClient.invalidateQueries({ queryKey: ['pricing-groups'] }),
      ])
    },
    onError: (error) => {
      toast.error(
        error instanceof Error
          ? error.message
          : t('Failed to update user group')
      )
    },
  })

  const submitCreate = (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault()
    const trimmedName = name.trim()
    if (!trimmedName) {
      toast.error(t('Enter a user group name'))
      return
    }
    createMutation.mutate(trimmedName)
  }

  const submitEdit = (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault()
    if (!editTarget) return

    const trimmedName = editName.trim()
    if (!trimmedName) {
      toast.error(t('Enter a user group name'))
      return
    }
    const parsedRatio = Number(topupRatio)
    if (
      topupRatio.trim() === '' ||
      !Number.isFinite(parsedRatio) ||
      parsedRatio < 0
    ) {
      toast.error(t('Enter a valid top-up multiplier'))
      return
    }
    if (!allPricingGroups && pricingGroups.length === 0) {
      toast.error(t('Select at least one pricing group or enable All'))
      return
    }

    updateMutation.mutate({
      group: editTarget,
      request: {
        name: editTarget.name === 'default' ? editTarget.name : trimmedName,
        topup_ratio: parsedRatio,
        pricing_groups: allPricingGroups ? ['*'] : pricingGroups,
        pricing_groups_all: allPricingGroups,
      },
    })
  }

  const columns = getUserGroupColumns({
    pricingGroupLabels: pricingGroupsQuery.data?.displayNames ?? {},
    normalPricingGroups: pricingGroupOptions,
    disabled: updateMutation.isPending,
    onEdit: openEditDialog,
    onDelete: setDeleteTarget,
  })
  const { table } = useDataTable({
    columns,
    data: groupsQuery.data ?? EMPTY_GROUPS,
    getRowId: (group) => String(group.id),
    columnFilters,
    onColumnFiltersChange: setColumnFilters,
    enableRowSelection: false,
  })
  if (groupsQuery.isError) {
    return (
      <div className='flex min-h-40 flex-col items-center justify-center gap-3 p-6 text-center'>
        <p className='text-destructive text-sm'>
          {t('Failed to load user groups')}
        </p>
        <Button
          variant='outline'
          size='sm'
          onClick={() => void groupsQuery.refetch()}
        >
          {t('Retry')}
        </Button>
      </div>
    )
  }
  return (
    <>
      <DataTablePage
        table={table}
        columns={columns}
        isLoading={groupsQuery.isLoading}
        isFetching={groupsQuery.isFetching}
        emptyTitle={
          columnFilters.length
            ? t('No matching user groups')
            : t('No user groups yet')
        }
        emptyDescription={
          columnFilters.length
            ? t('Try another group name.')
            : t('New user groups will appear here.')
        }
        getColumnClassName={(id) =>
          id === 'actions' ? 'text-right pr-4' : undefined
        }
        toolbarProps={{
          searchKey: 'name',
          searchPlaceholder: t('Search user groups by name'),
          preActions: (
            <Button onClick={() => setCreateOpen(true)}>
              <Plus />
              {t('Add user group')}
            </Button>
          ),
        }}
      />

      <Dialog
        open={createOpen}
        onOpenChange={(open) => {
          if (createMutation.isPending) return
          setCreateOpen(open)
          if (!open) setName('')
        }}
      >
        <DialogContent>
          <DialogHeader>
            <DialogTitle>{t('Add user group')}</DialogTitle>
            <DialogDescription>
              {t('Enter a new user group name.')}
            </DialogDescription>
          </DialogHeader>
          <form id='create-user-group-form' onSubmit={submitCreate}>
            <Input
              autoFocus
              value={name}
              maxLength={64}
              placeholder={t('e.g. Enterprise')}
              onChange={(event) => setName(event.target.value)}
              disabled={createMutation.isPending}
            />
          </form>
          <DialogFooter>
            <Button
              type='button'
              variant='outline'
              onClick={() => setCreateOpen(false)}
              disabled={createMutation.isPending}
            >
              {t('Cancel')}
            </Button>
            <Button
              type='submit'
              form='create-user-group-form'
              disabled={createMutation.isPending}
            >
              {createMutation.isPending && <Spinner />}
              {t('Create')}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>

      <Dialog
        open={editTarget !== null}
        onOpenChange={(open) => {
          if (updateMutation.isPending) return
          if (!open) setEditTarget(null)
        }}
      >
        <DialogContent>
          <DialogHeader>
            <DialogTitle>{t('Edit user group')}</DialogTitle>
            <DialogDescription>
              {editTarget
                ? t('Update settings for “{{name}}”.', {
                    name: editTarget.name,
                  })
                : ''}
            </DialogDescription>
          </DialogHeader>
          <form id='edit-user-group-form' onSubmit={submitEdit}>
            <FieldGroup>
              <Field
                data-disabled={
                  updateMutation.isPending || editTarget?.name === 'default'
                }
              >
                <FieldLabel htmlFor='user-group-name'>{t('Name')}</FieldLabel>
                <Input
                  id='user-group-name'
                  value={editName}
                  maxLength={64}
                  title={
                    editTarget?.name === 'default'
                      ? t('The default group cannot be renamed')
                      : undefined
                  }
                  disabled={
                    updateMutation.isPending || editTarget?.name === 'default'
                  }
                  onChange={(event) => setEditName(event.target.value)}
                />
              </Field>
              <Field>
                <FieldLabel htmlFor='user-group-topup-ratio'>
                  {t('Top-up ratio')}
                </FieldLabel>
                <Input
                  id='user-group-topup-ratio'
                  type='number'
                  min={0}
                  step={0.1}
                  value={topupRatio}
                  onChange={(event) => setTopupRatio(event.target.value)}
                  disabled={updateMutation.isPending}
                />
              </Field>
              <Field>
                <FieldLabel>{t('Regular pricing groups')}</FieldLabel>
                <p className='text-muted-foreground text-xs'>
                  {t(
                    'Subscription groups are granted through subscriptions and cannot be assigned to user groups.'
                  )}
                </p>
                <Field orientation='horizontal'>
                  <Checkbox
                    id='all-pricing-groups'
                    checked={allPricingGroups}
                    onCheckedChange={(checked) => {
                      const checkedAll = checked === true
                      setAllPricingGroups(checkedAll)
                      if (checkedAll) setPricingGroups([])
                    }}
                    disabled={updateMutation.isPending}
                  />
                  <FieldLabel
                    htmlFor='all-pricing-groups'
                    className='font-normal'
                  >
                    {t('All')}
                  </FieldLabel>
                </Field>
                <MultiSelect
                  id='user-group-pricing-groups'
                  options={pricingGroupOptions}
                  selected={pricingGroups}
                  onChange={(groups) => {
                    setPricingGroups(groups)
                    if (groups.length > 0) setAllPricingGroups(false)
                  }}
                  placeholder={
                    pricingGroupsQuery.isLoading
                      ? t('Loading pricing groups…')
                      : t('Select pricing groups')
                  }
                  emptyText={t('No pricing groups')}
                  disabled={
                    pricingGroupsQuery.isError || updateMutation.isPending
                  }
                  maxVisibleChips={4}
                />
                {pricingGroupsQuery.isError && (
                  <FieldError>{t('Failed to load pricing groups')}</FieldError>
                )}
              </Field>
            </FieldGroup>
          </form>
          <DialogFooter>
            <Button
              type='button'
              variant='outline'
              onClick={() => setEditTarget(null)}
              disabled={updateMutation.isPending}
            >
              {t('Cancel')}
            </Button>
            <Button
              type='submit'
              form='edit-user-group-form'
              disabled={updateMutation.isPending || pricingGroupsQuery.isError}
            >
              {updateMutation.isPending && <Spinner />}
              {t('Save')}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>

      <ConfirmDialog
        open={deleteTarget !== null}
        onOpenChange={(open) => {
          if (!open && !deleteMutation.isPending) setDeleteTarget(null)
        }}
        title={t('Delete user group')}
        desc={t(
          'Delete user group “{{name}}”? Groups with members cannot be deleted.',
          { name: deleteTarget?.name ?? '' }
        )}
        confirmText={t('Delete')}
        destructive
        handleConfirm={() => {
          if (deleteTarget) deleteMutation.mutate(deleteTarget.name)
        }}
        isLoading={deleteMutation.isPending}
      />
    </>
  )
}
