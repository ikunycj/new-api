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
import { ChevronLeft, ChevronRight, Plus, Search } from 'lucide-react'
import { useEffect, useState, type FormEvent } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { ConfirmDialog } from '@/components/confirm-dialog'
import { PageFooterPortal } from '@/components/layout/components/page-footer'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import {
  Select,
  SelectContent,
  SelectGroup,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select'
import { Spinner } from '@/components/ui/spinner'
import { Switch } from '@/components/ui/switch'
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from '@/components/ui/table'
import { useDocumentDirectoryLocale } from '@/features/docs/public-documents'

import { SettingsPageActionsPortal } from '../components/settings-page-context'
import { PublicSiteFilePriorityInput } from './public-site-file-priority-input'
import {
  deletePublicSiteFile,
  listPublicSiteFiles,
  publicSiteFileErrorMessage,
  publicSiteFileHref,
  setPublicSiteFileDocsVisibility,
  setPublicSiteFileHidden,
  setPublicSiteFilePriority,
  type PublicSiteFile,
} from './public-site-files-api'
import { PublicSiteFileDialog } from './public-site-files-dialog'

const filesQueryKey = ['system-settings', 'public-site-files'] as const
const pageSizeOptions = [10, 20, 50, 100]

export function PublicSiteFilesSection() {
  const [dialog, setDialog] = useState<{ file?: PublicSiteFile } | null>(null)
  const [deleteTarget, setDeleteTarget] = useState<PublicSiteFile | null>(null)
  const [page, setPage] = useState(1)
  const [pageSize, setPageSize] = useState(20)
  const [searchInput, setSearchInput] = useState('')
  const [keyword, setKeyword] = useState('')
  const queryClient = useQueryClient()
  const { t } = useTranslation()
  const locale = useDocumentDirectoryLocale()
  const files = useQuery({
    queryKey: [...filesQueryKey, page, pageSize, keyword, locale],
    queryFn: () => listPublicSiteFiles({ page, pageSize, keyword, locale }),
  })
  const total = files.data?.total ?? 0
  const totalPages = Math.max(1, Math.ceil(total / pageSize))

  useEffect(() => {
    if (files.data && page > totalPages) setPage(totalPages)
  }, [files.data, page, totalPages])

  function search(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    setPage(1)
    setKeyword(searchInput.trim())
  }

  async function refreshFiles(): Promise<void> {
    await Promise.all([
      queryClient.invalidateQueries({ queryKey: filesQueryKey }),
      queryClient.invalidateQueries({ queryKey: ['site-documents'] }),
    ])
  }

  const setHidden = useMutation({
    mutationFn: setPublicSiteFileHidden,
    onSuccess: (_data, input) => {
      toast.success(
        input.hidden ? t('Document hidden') : t('Document made public')
      )
      return refreshFiles()
    },
    onError: (error) => toast.error(publicSiteFileErrorMessage(error)),
  })

  const setDocsVisibility = useMutation({
    mutationFn: setPublicSiteFileDocsVisibility,
    onSuccess: (_data, input) => {
      toast.success(
        input.showInDocs
          ? t('Added to documentation')
          : t('Removed from documentation')
      )
      return refreshFiles()
    },
    onError: (error) => toast.error(publicSiteFileErrorMessage(error)),
  })

  const setPriority = useMutation({
    mutationFn: setPublicSiteFilePriority,
    onSuccess: () => {
      toast.success(t('Priority updated'))
      return refreshFiles()
    },
    onError: (error) => toast.error(publicSiteFileErrorMessage(error)),
  })

  const remove = useMutation({
    mutationFn: deletePublicSiteFile,
    onSuccess: () => {
      setDeleteTarget(null)
      toast.success(t('Document deleted'))
      return refreshFiles()
    },
    onError: (error) => toast.error(publicSiteFileErrorMessage(error)),
  })

  const busy =
    setHidden.isPending ||
    setDocsVisibility.isPending ||
    setPriority.isPending ||
    remove.isPending

  return (
    <>
      <SettingsPageActionsPortal>
        <Button size='sm' onClick={() => setDialog({})} disabled={busy}>
          <Plus data-icon='inline-start' />
          {t('Add document')}
        </Button>
      </SettingsPageActionsPortal>
      <form
        className='flex w-full max-w-xl shrink-0 items-center gap-2'
        onSubmit={search}
      >
        <Input
          aria-label={t('Search by document name, route or category')}
          placeholder={t('Search by document name, route or category')}
          value={searchInput}
          onChange={(event) => setSearchInput(event.target.value)}
        />
        <Button type='submit' variant='outline'>
          <Search data-icon='inline-start' />
          {t('Search')}
        </Button>
      </form>
      <div className='min-h-0 flex-1 overflow-auto rounded-lg border'>
        <Table aria-label={t('Documentation')}>
          <TableHeader>
            <TableRow>
              <TableHead className='pl-4'>{t('Document name')}</TableHead>
              <TableHead>{t('Route')}</TableHead>
              <TableHead>{t('Category')}</TableHead>
              <TableHead>{t('Priority')}</TableHead>
              <TableHead>{t('Public')}</TableHead>
              <TableHead>{t('Show in documentation')}</TableHead>
              <TableHead className='pr-4 text-right'>{t('Actions')}</TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            {files.isPending && (
              <TableRow>
                <TableCell colSpan={7} className='py-8 text-center'>
                  <span
                    className='text-muted-foreground inline-flex items-center gap-2'
                    role='status'
                  >
                    <Spinner /> {t('Loading documents…')}
                  </span>
                </TableCell>
              </TableRow>
            )}
            {files.isError && (
              <TableRow>
                <TableCell colSpan={7} className='py-8 text-center'>
                  <span className='text-destructive mr-3' role='alert'>
                    {publicSiteFileErrorMessage(files.error)}
                  </span>
                  <Button
                    size='sm'
                    variant='outline'
                    disabled={files.isFetching}
                    onClick={() => void files.refetch()}
                  >
                    {t('Retry')}
                  </Button>
                </TableCell>
              </TableRow>
            )}
            {files.isSuccess && files.data.items.length === 0 && (
              <TableRow>
                <TableCell
                  colSpan={7}
                  className='text-muted-foreground py-8 text-center'
                >
                  {keyword ? t('No matching documents') : t('No documents yet')}
                </TableCell>
              </TableRow>
            )}
            {files.data?.items.map((file) => (
              <TableRow key={file.id}>
                <TableCell className='max-w-48 truncate pl-4 font-medium'>
                  {file.name}
                </TableCell>
                <TableCell className='max-w-56 truncate font-mono'>
                  {file.hidden ? (
                    <span className='text-muted-foreground' title={file.path}>
                      {file.path}
                    </span>
                  ) : (
                    <a
                      className='underline-offset-4 hover:underline'
                      href={publicSiteFileHref(file.path)}
                      rel='noreferrer'
                      target='_blank'
                      title={file.path}
                    >
                      {file.path}
                    </a>
                  )}
                </TableCell>
                <TableCell
                  className='max-w-40 truncate'
                  title={file.category || t('Other')}
                >
                  {file.category || t('Other')}
                </TableCell>
                <TableCell>
                  <PublicSiteFilePriorityInput
                    key={file.priority}
                    name={file.name}
                    priority={file.priority}
                    disabled={busy}
                    onSave={(priority) =>
                      setPriority.mutate({ id: file.id, priority })
                    }
                  />
                </TableCell>
                <TableCell>
                  <Switch
                    aria-label={t('Make {{name}} public', { name: file.name })}
                    checked={!file.hidden}
                    disabled={busy}
                    onCheckedChange={(checked) =>
                      setHidden.mutate({ id: file.id, hidden: !checked })
                    }
                  />
                </TableCell>
                <TableCell>
                  <Switch
                    aria-label={t('Show {{name}} in documentation', {
                      name: file.name,
                    })}
                    checked={file.show_in_docs}
                    disabled={busy || file.path === '/docs'}
                    onCheckedChange={(showInDocs) =>
                      setDocsVisibility.mutate({ id: file.id, showInDocs })
                    }
                  />
                </TableCell>
                <TableCell className='pr-4 text-right'>
                  <div className='flex justify-end gap-1'>
                    <Button
                      size='sm'
                      variant='ghost'
                      disabled={busy}
                      onClick={() => setDialog({ file })}
                    >
                      {t('Edit')}
                    </Button>
                    <Button
                      size='sm'
                      variant='ghost'
                      className='text-destructive hover:text-destructive'
                      disabled={busy}
                      onClick={() => setDeleteTarget(file)}
                    >
                      {t('Delete')}
                    </Button>
                  </div>
                </TableCell>
              </TableRow>
            ))}
          </TableBody>
        </Table>
      </div>
      {!files.isError && (
        <PageFooterPortal>
          <div className='text-muted-foreground flex flex-col gap-3 text-sm sm:flex-row sm:items-center sm:justify-between'>
            <span aria-live='polite' className='tabular-nums'>
              {files.data
                ? t('{{total}} documents · Page {{page}} of {{pages}}', {
                    total,
                    page,
                    pages: totalPages,
                  })
                : t('Loading pagination…')}
            </span>
            <div className='flex items-center justify-between gap-3 sm:justify-end'>
              <div className='flex items-center gap-2 whitespace-nowrap'>
                <span>{t('Per page')}</span>
                <Select
                  items={pageSizeOptions.map((size) => ({
                    value: String(size),
                    label: size,
                  }))}
                  value={String(pageSize)}
                  onValueChange={(value) => {
                    if (!value) return
                    setPageSize(Number(value))
                    setPage(1)
                  }}
                >
                  <SelectTrigger className='h-8 w-[76px]'>
                    <SelectValue />
                  </SelectTrigger>
                  <SelectContent alignItemWithTrigger={false}>
                    <SelectGroup>
                      {pageSizeOptions.map((size) => (
                        <SelectItem key={size} value={String(size)}>
                          {size}
                        </SelectItem>
                      ))}
                    </SelectGroup>
                  </SelectContent>
                </Select>
              </div>
              <div className='flex items-center gap-2'>
                <Button
                  aria-label={t('Previous page')}
                  disabled={page <= 1 || files.isFetching}
                  onClick={() => setPage((current) => current - 1)}
                  size='icon'
                  variant='outline'
                >
                  <ChevronLeft />
                </Button>
                <Button
                  aria-label={t('Next page')}
                  disabled={page >= totalPages || files.isFetching}
                  onClick={() => setPage((current) => current + 1)}
                  size='icon'
                  variant='outline'
                >
                  <ChevronRight />
                </Button>
              </div>
            </div>
          </div>
        </PageFooterPortal>
      )}
      {dialog && (
        <PublicSiteFileDialog
          file={dialog.file}
          onClose={() => setDialog(null)}
          onSaved={refreshFiles}
        />
      )}
      <ConfirmDialog
        open={deleteTarget !== null}
        onOpenChange={(open) => {
          if (!open && !remove.isPending) setDeleteTarget(null)
        }}
        title={t('Delete document')}
        desc={t(
          'Delete “{{name}}”? This document will no longer be available at its route.',
          { name: deleteTarget?.name ?? '' }
        )}
        cancelBtnText={t('Cancel')}
        confirmText={t('Delete')}
        destructive
        isLoading={remove.isPending}
        handleConfirm={() => {
          if (deleteTarget) remove.mutate(deleteTarget.id)
        }}
      />
    </>
  )
}
