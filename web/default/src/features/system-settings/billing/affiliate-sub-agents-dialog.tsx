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
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Search } from 'lucide-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { Button } from '@/components/ui/button'
import {
  Dialog,
  DialogContent,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
import { Empty, EmptyHeader, EmptyTitle } from '@/components/ui/empty'
import { Field, FieldGroup, FieldLabel } from '@/components/ui/field'
import {
  InputGroup,
  InputGroupAddon,
  InputGroupButton,
  InputGroupInput,
  InputGroupText,
} from '@/components/ui/input-group'
import { Spinner } from '@/components/ui/spinner'

import {
  getAffiliateSubAgents,
  saveAffiliateAgents,
  searchAffiliateUserOverrides,
} from '../api'
import type { AffiliateSubAgent, AffiliateUserOverrideView } from '../types'
import {
  formatSubAgentRatePercent,
  parseSubAgentRateBps,
} from './affiliate-sub-agent-rate'

type AffiliateSubAgentDraft = Omit<AffiliateSubAgent, 'rate_bps'> & {
  ratePercent: string | null
}

export function AffiliateSubAgentsDialog(props: {
  parent: AffiliateUserOverrideView
  onSaved: (parent: AffiliateUserOverrideView) => void
  onClose: () => void
}) {
  const { t } = useTranslation()

  const queryClient = useQueryClient()
  const [searchInput, setSearchInput] = useState('')
  const [keyword, setKeyword] = useState('')
  const [changes, setChanges] = useState<
    Record<number, AffiliateSubAgentDraft>
  >({})
  const [validationError, setValidationError] = useState('')
  const bindingsKey = ['admin', 'affiliate', 'sub-agents', props.parent.user_id]
  const bindings = useQuery({
    queryKey: bindingsKey,
    queryFn: () => getAffiliateSubAgents(props.parent.user_id),
  })
  const search = useQuery({
    queryKey: ['admin', 'affiliate', 'sub-agent-search', keyword],
    queryFn: async () => {
      const response = await searchAffiliateUserOverrides({
        keyword,
        page: 1,
        pageSize: 20,
      })
      if (!response.success) {
        throw new Error(response.message || t('Failed to search users'))
      }
      return response.data?.items ?? []
    },
    enabled: keyword !== '',
  })
  const save = useMutation({
    mutationFn: async (
      subAgents: Pick<AffiliateSubAgent, 'user_id' | 'rate_bps'>[]
    ) => {
      const response = await saveAffiliateAgents([
        {
          user_id: props.parent.user_id,
          override: {},
          invitee_user_ids: [],
          sub_agents: subAgents,
        },
      ])
      const parent = response.data?.[0]
      if (!response.success || !parent) {
        throw new Error(
          response.message || t('Failed to save subagents. Please try again.')
        )
      }
      return parent
    },
    onSuccess: async (parent) => {
      await Promise.all([
        queryClient.invalidateQueries({ queryKey: ['admin', 'affiliate'] }),
        queryClient.invalidateQueries({ queryKey: ['users'] }),
      ])
      props.onSaved({
        ...parent,
        sub_agents: queryClient.getQueryData<AffiliateSubAgent[]>(bindingsKey),
      })
      toast.success(t('Subagents saved'))
      props.onClose()
    },
  })

  function updateDraft(userId: number, draft: AffiliateSubAgentDraft | null) {
    setValidationError('')
    save.reset()
    setChanges((current) => {
      const next = { ...current }
      if (draft) {
        next[userId] = draft
      } else {
        delete next[userId]
      }
      return next
    })
  }

  function saveChanges() {
    const updates: Pick<AffiliateSubAgent, 'user_id' | 'rate_bps'>[] = []
    for (const row of Object.values(changes)) {
      const rateBps =
        row.ratePercent === null ? -1 : parseSubAgentRateBps(row.ratePercent)
      if (rateBps === null) {
        setValidationError(
          t(
            'Enter a nonnegative cashback percentage for {{name}} with up to two decimal places.',
            { name: row.username }
          )
        )
        return
      }
      updates.push({ user_id: row.user_id, rate_bps: rateBps })
    }
    setValidationError('')
    save.mutate(updates)
  }

  const saved = bindings.data ?? []
  const savedByID = new Map(saved.map((item) => [item.user_id, item]))
  const rows = [
    ...Object.values(changes).filter((item) => !savedByID.has(item.user_id)),
    ...saved.map(
      (item) =>
        changes[item.user_id] ?? {
          user_id: item.user_id,
          username: item.username,
          email: item.email,
          ratePercent: formatSubAgentRatePercent(item.rate_bps),
        }
    ),
  ]
  const loading = bindings.isLoading
  const failed = bindings.isError
  const disabled = loading || failed || save.isPending
  const error = validationError || save.error?.message

  return (
    <Dialog
      open
      onOpenChange={(open) => {
        if (!open && !save.isPending) props.onClose()
      }}
    >
      <DialogContent
        className='flex max-h-[90dvh] flex-col sm:max-w-2xl'
        showCloseButton={!save.isPending}
      >
        <DialogHeader>
          <DialogTitle>
            {t('Manage subagents ·')} {props.parent.username}
          </DialogTitle>
        </DialogHeader>
        <div className='min-h-0 space-y-4 overflow-y-auto'>
          <form
            onSubmit={(event) => {
              event.preventDefault()
              const nextKeyword = searchInput.trim()
              if (nextKeyword && nextKeyword === keyword) {
                void search.refetch()
              } else {
                setKeyword(nextKeyword)
              }
            }}
          >
            <FieldGroup>
              <Field>
                <FieldLabel htmlFor='affiliate-sub-agent-search'>
                  {t('Add subagent')}
                </FieldLabel>
                <InputGroup>
                  <InputGroupInput
                    id='affiliate-sub-agent-search'
                    value={searchInput}
                    onChange={(event) => setSearchInput(event.target.value)}
                    placeholder={t('User ID, name or email')}
                    disabled={disabled}
                  />
                  <InputGroupAddon align='inline-end'>
                    <InputGroupButton
                      type='submit'
                      aria-label={t('Search user')}
                      disabled={disabled}
                    >
                      <Search />
                    </InputGroupButton>
                  </InputGroupAddon>
                </InputGroup>
              </Field>
            </FieldGroup>
          </form>
          {search.isFetching ? <Spinner className='mx-auto' /> : null}
          {search.isError ? (
            <p role='alert' className='text-destructive'>
              {t('Search failed. Please try again.')}
            </p>
          ) : null}
          {keyword && !search.isFetching && search.data?.length === 0 ? (
            <p className='text-muted-foreground'>{t('No users found.')}</p>
          ) : null}
          {search.data?.length ? (
            <div className='max-h-48 divide-y overflow-y-auto rounded-md border'>
              {search.data.map((user) => {
                let unavailableReason = ''
                if (user.user_id === props.parent.user_id) {
                  unavailableReason = t('Current agent')
                } else if (
                  savedByID.has(user.user_id) ||
                  changes[user.user_id]
                ) {
                  unavailableReason = t('Selected')
                }
                return (
                  <div
                    key={user.user_id}
                    className='flex items-center justify-between gap-3 px-3 py-2'
                  >
                    <div className='min-w-0'>
                      <div className='truncate font-medium'>
                        {user.username} · {user.user_id}
                      </div>
                      {user.email ? (
                        <div className='text-muted-foreground truncate text-xs'>
                          {user.email}
                        </div>
                      ) : null}
                    </div>
                    <Button
                      type='button'
                      size='sm'
                      variant='outline'
                      disabled={disabled || Boolean(unavailableReason)}
                      onClick={() => {
                        updateDraft(user.user_id, {
                          user_id: user.user_id,
                          username: user.username,
                          email: user.email,
                          ratePercent: '',
                        })
                        setSearchInput('')
                        setKeyword('')
                      }}
                    >
                      {unavailableReason || t('Add')}
                    </Button>
                  </div>
                )
              })}
            </div>
          ) : null}
          <section aria-label={t('Current subagent')}>
            <h3 className='mb-2 text-sm font-medium'>
              {t('Current subagent')}
            </h3>
            {loading ? <Spinner className='mx-auto' /> : null}
            {failed ? (
              <div className='flex items-center justify-between gap-2'>
                <p role='alert' className='text-destructive'>
                  {t('Failed to load subagents')}
                </p>
                <Button
                  type='button'
                  size='sm'
                  variant='outline'
                  onClick={() => void bindings.refetch()}
                >
                  {t('Retry')}
                </Button>
              </div>
            ) : null}
            {!loading && !failed && rows.length === 0 ? (
              <Empty className='min-h-20 border'>
                <EmptyHeader>
                  <EmptyTitle>{t('No subagents')}</EmptyTitle>
                </EmptyHeader>
              </Empty>
            ) : null}
            {rows.length > 0 ? (
              <div className='divide-y rounded-md border'>
                {rows.map((row) => {
                  const existing = savedByID.get(row.user_id)
                  const staged = changes[row.user_id]
                  const ratePercent = row.ratePercent
                  const removed = ratePercent === null
                  let actionLabel = existing ? t('Unlink') : t('Remove')
                  if (removed) actionLabel = t('Undo')
                  const fieldId = `affiliate-sub-agent-rate-${row.user_id}`
                  return (
                    <div
                      key={row.user_id}
                      className='grid gap-2 px-3 py-2 sm:grid-cols-[1fr_8rem_auto] sm:items-start'
                    >
                      <div className='min-w-0 self-center'>
                        <div className='truncate font-medium'>
                          {row.username} · {row.user_id}
                        </div>
                        {row.email ? (
                          <div className='text-muted-foreground truncate text-xs'>
                            {row.email}
                          </div>
                        ) : null}
                        {staged ? (
                          <div className='text-muted-foreground text-xs'>
                            {removed ? t('Pending removal') : t('Unsaved')}
                          </div>
                        ) : null}
                      </div>
                      {!removed ? (
                        <Field>
                          <FieldLabel htmlFor={fieldId} className='text-xs'>
                            {t('Shared cashback percentage')}
                          </FieldLabel>
                          <InputGroup>
                            <InputGroupInput
                              id={fieldId}
                              type='text'
                              inputMode='decimal'
                              placeholder={t('e.g. 5')}
                              value={ratePercent}
                              disabled={disabled}
                              onChange={(event) => {
                                const updatedRate = event.target.value
                                const unchanged =
                                  existing &&
                                  updatedRate ===
                                    formatSubAgentRatePercent(existing.rate_bps)
                                updateDraft(
                                  row.user_id,
                                  unchanged
                                    ? null
                                    : { ...row, ratePercent: updatedRate }
                                )
                              }}
                            />
                            <InputGroupAddon align='inline-end'>
                              <InputGroupText>%</InputGroupText>
                            </InputGroupAddon>
                          </InputGroup>
                        </Field>
                      ) : (
                        <div />
                      )}
                      <Button
                        type='button'
                        size='sm'
                        variant='ghost'
                        className='self-end justify-self-start'
                        disabled={disabled}
                        aria-label={`${actionLabel} ${row.username}`}
                        onClick={() =>
                          updateDraft(
                            row.user_id,
                            existing && !removed
                              ? { ...row, ratePercent: null }
                              : null
                          )
                        }
                      >
                        {actionLabel}
                      </Button>
                    </div>
                  )
                })}
              </div>
            ) : null}
          </section>
        </div>
        {error ? (
          <p role='alert' className='text-destructive'>
            {error}
          </p>
        ) : null}
        <DialogFooter>
          <Button
            type='button'
            variant='outline'
            disabled={save.isPending}
            onClick={props.onClose}
          >
            {t('Close')}
          </Button>
          <Button
            type='button'
            disabled={disabled || Object.keys(changes).length === 0}
            onClick={saveChanges}
          >
            {save.isPending ? t('Saving…') : t('Save subagents')}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}
