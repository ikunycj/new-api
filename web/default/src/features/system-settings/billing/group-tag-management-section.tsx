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
import type { ColumnFiltersState } from '@tanstack/react-table'
import { useMemo, useState } from 'react'
import { useTranslation } from 'react-i18next'

import { ConfirmDialog } from '@/components/confirm-dialog'
import {
  Dialog,
  DialogContent,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
import type { PricingGroupTag } from '@/lib/group-tags'

import {
  usePricingGroupCatalog,
  usePricingGroupChange,
} from '../hooks/use-pricing-group-catalog'
import type { PricingGroupCatalog } from '../types'
import { GroupTagForm } from './group-tag-form'
import { GroupTagTable } from './group-tag-table'

export function GroupTagManagementSection() {
  const { t } = useTranslation()

  const catalog = usePricingGroupCatalog()
  if (catalog.isPending) return <p>{t('Loading group tags…')}</p>
  if (catalog.isError) return <p role='alert'>{catalog.error.message}</p>
  return <GroupTagLibrary catalog={catalog.data} />
}

function GroupTagLibrary({ catalog }: { catalog: PricingGroupCatalog }) {
  const { t } = useTranslation()

  const [columnFilters, setColumnFilters] = useState<ColumnFiltersState>([])
  const [selected, setSelected] = useState<PricingGroupTag>()
  const [dialog, setDialog] = useState<'form' | 'delete' | null>(null)
  const groupNames = useMemo(() => {
    const names = new Map<number, string[]>()
    for (const group of catalog.groups) {
      for (const id of group.tag_ids) {
        const linked = names.get(id)
        if (linked) linked.push(group.name)
        else names.set(id, [group.name])
      }
    }
    return names
  }, [catalog.groups])
  const linked = selected ? (groupNames.get(selected.id) ?? []) : []
  const save = usePricingGroupChange({
    onSuccess: () => {
      setColumnFilters([])
      setDialog(null)
    },
  })

  function openForm(tag?: PricingGroupTag) {
    save.reset()
    setSelected(tag)
    setDialog('form')
  }

  function toggleDelete(open: boolean) {
    if (save.isPending) return
    save.reset()
    setDialog(open ? 'delete' : 'form')
  }

  return (
    <>
      <GroupTagTable
        tags={catalog.tags}
        groupNames={groupNames}
        columnFilters={columnFilters}
        onColumnFiltersChange={setColumnFilters}
        onCreate={() => openForm()}
        onEdit={openForm}
        pending={save.isPending}
      />
      <Dialog
        open={dialog !== null}
        onOpenChange={(open) => {
          if (!open && !save.isPending) setDialog(null)
        }}
      >
        <DialogContent
          className='max-h-[calc(100dvh-2rem)] gap-0 overflow-y-auto p-0 sm:max-w-md'
          showCloseButton={!save.isPending}
        >
          <DialogHeader className='border-b px-4 py-4 sm:px-5'>
            <DialogTitle className='leading-snug font-semibold'>
              {selected ? t('Edit Tag') : t('New tag')}
            </DialogTitle>
          </DialogHeader>
          <GroupTagForm
            tags={catalog.tags}
            selected={selected}
            linked={selected ? linked : undefined}
            pending={save.isPending}
            error={dialog === 'form' ? save.error : null}
            onSubmit={(tag) =>
              save.mutate({ kind: 'tag', id: selected?.id, tag })
            }
            onCancel={() => setDialog(null)}
            onDelete={selected ? () => toggleDelete(true) : undefined}
          />
          {selected && (
            <ConfirmDialog
              open={dialog === 'delete'}
              onOpenChange={toggleDelete}
              title={t('Delete group tag')}
              desc={
                <>
                  {t('Delete “{{name}}”?', { name: selected.name })}{' '}
                  {linked.length > 0
                    ? t(
                        'This also removes the tag from {{amount}} linked groups.',
                        { amount: linked.length }
                      )
                    : t('This tag has no linked groups.')}
                </>
              }
              confirmText={t('Delete tag')}
              destructive
              isLoading={save.isPending}
              handleConfirm={() =>
                save.mutate({ kind: 'deleteTag', id: selected.id })
              }
            >
              {save.isError && (
                <p className='text-destructive text-sm' role='alert'>
                  {save.error.message}
                </p>
              )}
            </ConfirmDialog>
          )}
        </DialogContent>
      </Dialog>
    </>
  )
}
