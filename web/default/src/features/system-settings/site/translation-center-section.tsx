import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { ChevronLeft, ChevronRight, Search } from 'lucide-react'
import { useEffect, useMemo, useState, type FormEvent } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { PageFooterPortal } from '@/components/layout/components/page-footer'
import { Button } from '@/components/ui/button'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { NativeSelect } from '@/components/ui/native-select'
import { Spinner } from '@/components/ui/spinner'
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from '@/components/ui/table'
import { Textarea } from '@/components/ui/textarea'
import { toContentLocale } from '@/i18n/languages'

import {
  CONTENT_TRANSLATION_LOCALES,
  getContentTranslations,
  saveContentTranslations,
  type ContentLocale,
  type TranslationChange,
  type TranslationItem,
} from './translation-center-api'

const PAGE_SIZE_OPTIONS = [10, 20, 50, 100]

const STATUS_LABELS: Record<TranslationItem['status'], string> = {
  unassigned: 'Source language not set',
  source: 'Source language',
  missing: 'Not translated',
  synced: 'Up to date',
  stale: 'Needs update',
  review: 'Needs review',
}

const FIELD_LABELS: Record<string, string> = {
  name: 'Group name',
  description: 'Group description',
}

function translationKey(item: TranslationItem) {
  return `${item.resource_type}:${item.resource_id}:${item.field}`
}

function localeLabel(locale: string) {
  return (
    CONTENT_TRANSLATION_LOCALES.find((item) => item.value === locale)?.label ??
    locale
  )
}

function statusClassName(status: TranslationItem['status']) {
  if (status === 'synced' || status === 'source') {
    return 'bg-emerald-500/10 text-emerald-700 dark:text-emerald-400'
  }
  if (status === 'stale' || status === 'review') {
    return 'bg-amber-500/10 text-amber-700 dark:text-amber-400'
  }
  if (status === 'missing') {
    return 'bg-muted text-muted-foreground'
  }
  return 'bg-blue-500/10 text-blue-700 dark:text-blue-400'
}

export function TranslationCenterSection() {
  const { t, i18n } = useTranslation()
  const queryClient = useQueryClient()
  const currentLocale = toContentLocale(i18n.resolvedLanguage || i18n.language)
  const [locale, setLocale] = useState<ContentLocale>(
    CONTENT_TRANSLATION_LOCALES.find((item) => item.value === currentLocale)
      ?.value ?? 'en'
  )
  const [statusFilter, setStatusFilter] = useState('all')
  const [searchInput, setSearchInput] = useState('')
  const [keyword, setKeyword] = useState('')
  const [page, setPage] = useState(1)
  const [pageSize, setPageSize] = useState(20)
  const [targetLocales, setTargetLocales] = useState<ContentLocale[]>([locale])
  const [drafts, setDrafts] = useState<Record<string, Record<string, string>>>(
    {}
  )
  const [sourceLocales, setSourceLocales] = useState<
    Record<string, ContentLocale | ''>
  >({})
  const [editItem, setEditItem] = useState<TranslationItem | null>(null)
  const query = useQuery({
    queryKey: ['content-translations', locale],
    queryFn: () => getContentTranslations(locale),
  })

  const mutation = useMutation({
    mutationFn: saveContentTranslations,
    onSuccess: async () => {
      setDrafts({})
      setEditItem(null)
      await queryClient.invalidateQueries({
        queryKey: ['content-translations'],
      })
      await queryClient.invalidateQueries({ queryKey: ['user-groups'] })
      await queryClient.invalidateQueries({ queryKey: ['pricing-groups'] })
      toast.success(t('Translation saved'))
    },
    onError: () => toast.error(t('Failed to save translation')),
  })

  const filteredItems = useMemo(() => {
    const normalizedKeyword = keyword.trim().toLocaleLowerCase()
    const allItems = query.data?.items ?? []
    return allItems.filter((item) => {
      if (statusFilter !== 'all' && item.status !== statusFilter) return false
      if (!normalizedKeyword) return true
      const searchableValues = [
        item.resource_type,
        item.resource_id,
        item.field,
        item.label,
        item.value,
        ...Object.values(item.translations).map((version) => version.value),
      ]
      return searchableValues.some((value) =>
        value.toLocaleLowerCase().includes(normalizedKeyword)
      )
    })
  }, [keyword, query.data?.items, statusFilter])

  const totalPages = Math.max(1, Math.ceil(filteredItems.length / pageSize))
  const pageItems = useMemo(
    () => filteredItems.slice((page - 1) * pageSize, page * pageSize),
    [filteredItems, page, pageSize]
  )

  useEffect(() => {
    if (page > totalPages) setPage(totalPages)
  }, [page, totalPages])

  const updateLocale = (nextLocale: ContentLocale) => {
    setLocale(nextLocale)
    setPage(1)
    setTargetLocales((previous) =>
      previous.length > 0 ? previous : [nextLocale]
    )
  }

  const updateStatusFilter = (nextStatus: string) => {
    setStatusFilter(nextStatus)
    setPage(1)
  }

  const search = (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault()
    setKeyword(searchInput.trim())
    setPage(1)
  }

  const updateDraft = (
    item: TranslationItem,
    targetLocale: string,
    value: string
  ) => {
    const key = translationKey(item)
    setDrafts((previous) => ({
      ...previous,
      [key]: { ...previous[key], [targetLocale]: value },
    }))
  }

  const saveItem = (item: TranslationItem) => {
    const key = translationKey(item)
    const sourceLocale = sourceLocales[key] ?? item.source_locale
    if (!sourceLocale) return
    const changes: Record<string, TranslationChange> = {}
    for (const language of CONTENT_TRANSLATION_LOCALES) {
      if (
        !targetLocales.includes(language.value) ||
        language.value === sourceLocale
      ) {
        continue
      }
      const current = item.translations[language.value]?.value ?? ''
      const next = drafts[key]?.[language.value]
      if (next === undefined || next.trim() === current.trim()) continue
      changes[language.value] = next.trim()
        ? { action: 'save', value: next, method: 'manual' }
        : { action: 'delete' }
    }
    mutation.mutate({
      item,
      sourceLocale: sourceLocale as ContentLocale,
      changes,
    })
  }

  if (query.isLoading) {
    return (
      <div className='text-muted-foreground inline-flex items-center gap-2 p-4 text-sm'>
        <Spinner /> {t('Loading translations...')}
      </div>
    )
  }
  if (query.isError || !query.data) {
    return (
      <div className='text-destructive p-4 text-sm'>
        {t('Failed to load translations')}
      </div>
    )
  }

  return (
    <>
      <div className='flex flex-wrap items-end gap-3'>
        <label className='flex min-w-40 flex-col gap-1 text-sm'>
          {t('Status language')}
          <NativeSelect
            value={locale}
            onChange={(event) =>
              updateLocale(event.target.value as ContentLocale)
            }
          >
            {CONTENT_TRANSLATION_LOCALES.map((language) => (
              <option key={language.value} value={language.value}>
                {language.label}
              </option>
            ))}
          </NativeSelect>
        </label>
        <label className='flex min-w-40 flex-col gap-1 text-sm'>
          {t('Status')}
          <NativeSelect
            value={statusFilter}
            onChange={(event) => updateStatusFilter(event.target.value)}
          >
            <option value='all'>{t('All')}</option>
            {(
              ['unassigned', 'missing', 'stale', 'review', 'synced'] as const
            ).map((status) => (
              <option key={status} value={status}>
                {t(STATUS_LABELS[status])}
              </option>
            ))}
          </NativeSelect>
        </label>
        <form
          className='flex min-w-60 flex-1 items-center gap-2'
          onSubmit={search}
        >
          <Input
            aria-label={t('Search')}
            placeholder={t('Search')}
            value={searchInput}
            onChange={(event) => setSearchInput(event.target.value)}
          />
          <Button type='submit' variant='outline'>
            <Search data-icon='inline-start' />
            {t('Search')}
          </Button>
        </form>
        <div className='text-muted-foreground pb-2 text-sm'>
          {t('{{count}} translatable fields', { count: filteredItems.length })}
        </div>
      </div>

      <fieldset className='flex flex-wrap items-center gap-x-4 gap-y-2 text-sm'>
        <legend className='mr-2'>{t('Languages to translate')}</legend>
        {CONTENT_TRANSLATION_LOCALES.map((language) => (
          <label key={language.value} className='flex items-center gap-2'>
            <input
              type='checkbox'
              checked={targetLocales.includes(language.value)}
              onChange={(event) =>
                setTargetLocales((previous) =>
                  event.target.checked
                    ? [...previous, language.value]
                    : previous.filter((item) => item !== language.value)
                )
              }
            />
            {language.label}
          </label>
        ))}
      </fieldset>

      <div className='min-h-0 flex-1 overflow-auto rounded-lg border'>
        <Table aria-label={t('Translation')}>
          <TableHeader>
            <TableRow>
              <TableHead className='pl-4'>{t('Content')}</TableHead>
              <TableHead>{t('Field')}</TableHead>
              <TableHead>{t('Source')}</TableHead>
              <TableHead>{localeLabel(locale)}</TableHead>
              <TableHead>{t('Status')}</TableHead>
              <TableHead className='pr-4 text-right'>{t('Actions')}</TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            {query.isFetching && (
              <TableRow>
                <TableCell colSpan={6} className='py-8 text-center'>
                  <span
                    className='text-muted-foreground inline-flex items-center gap-2'
                    role='status'
                  >
                    <Spinner /> {t('Loading translations...')}
                  </span>
                </TableCell>
              </TableRow>
            )}
            {!query.isFetching && pageItems.length === 0 && (
              <TableRow>
                <TableCell
                  colSpan={6}
                  className='text-muted-foreground py-8 text-center'
                >
                  {t('No matching translatable fields')}
                </TableCell>
              </TableRow>
            )}
            {!query.isFetching &&
              pageItems.map((item) => {
                const version = item.translations[locale]
                const displayedValue =
                  item.status === 'source' ? item.value : (version?.value ?? '')
                return (
                  <TableRow key={translationKey(item)}>
                    <TableCell
                      className='max-w-48 truncate pl-4 font-medium'
                      title={`${t('Pricing group')} ${item.resource_id}`}
                    >
                      {t('Pricing group')} {item.resource_id}
                    </TableCell>
                    <TableCell className='whitespace-nowrap'>
                      {t(FIELD_LABELS[item.field] ?? item.label)}
                    </TableCell>
                    <TableCell className='max-w-72 truncate' title={item.value}>
                      {item.value}
                    </TableCell>
                    <TableCell
                      className='max-w-72 truncate'
                      title={displayedValue || t('Not translated')}
                    >
                      {displayedValue || (
                        <span className='text-muted-foreground'>—</span>
                      )}
                    </TableCell>
                    <TableCell>
                      <span
                        className={`inline-flex rounded px-2 py-1 text-xs ${statusClassName(item.status)}`}
                      >
                        {t(STATUS_LABELS[item.status])}
                      </span>
                    </TableCell>
                    <TableCell className='pr-4 text-right'>
                      <Button
                        size='sm'
                        variant='ghost'
                        disabled={mutation.isPending}
                        onClick={() => setEditItem(item)}
                      >
                        {t('Edit')}
                      </Button>
                    </TableCell>
                  </TableRow>
                )
              })}
          </TableBody>
        </Table>
      </div>

      <PageFooterPortal>
        <div className='text-muted-foreground flex flex-col gap-3 text-sm sm:flex-row sm:items-center sm:justify-between'>
          <span aria-live='polite' className='tabular-nums'>
            {t('{{total}} translatable fields · Page {{page}} of {{pages}}', {
              total: filteredItems.length,
              page,
              pages: totalPages,
            })}
          </span>
          <div className='flex items-center justify-between gap-3 sm:justify-end'>
            <div className='flex items-center gap-2 whitespace-nowrap'>
              <span>{t('Per page')}</span>
              <NativeSelect
                value={String(pageSize)}
                onChange={(event) => {
                  setPageSize(Number(event.target.value))
                  setPage(1)
                }}
                className='h-8 w-[76px]'
              >
                {PAGE_SIZE_OPTIONS.map((size) => (
                  <option key={size} value={size}>
                    {size}
                  </option>
                ))}
              </NativeSelect>
            </div>
            <div className='flex items-center gap-2'>
              <Button
                aria-label={t('Previous page')}
                disabled={page <= 1 || query.isFetching}
                onClick={() => setPage((current) => current - 1)}
                size='icon'
                variant='outline'
              >
                <ChevronLeft />
              </Button>
              <Button
                aria-label={t('Next page')}
                disabled={page >= totalPages || query.isFetching}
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

      {editItem && (
        <Dialog
          open
          onOpenChange={(open) => {
            if (!open && !mutation.isPending) setEditItem(null)
          }}
        >
          <DialogContent className='max-h-[90dvh] overflow-y-auto sm:max-w-3xl'>
            <DialogHeader>
              <DialogTitle>
                {t('Edit')} · {t(editItem.label)} · {t('Pricing group')}{' '}
                {editItem.resource_id}
              </DialogTitle>
              <DialogDescription>
                {t('Set the source language before adding translations')}
              </DialogDescription>
            </DialogHeader>
            <div className='flex flex-col gap-4'>
              <div className='grid gap-4 sm:grid-cols-2'>
                <label className='flex flex-col gap-1 text-sm'>
                  {t('Source language')}
                  <NativeSelect
                    value={
                      sourceLocales[translationKey(editItem)] ??
                      editItem.source_locale
                    }
                    onChange={(event) =>
                      setSourceLocales((previous) => ({
                        ...previous,
                        [translationKey(editItem)]: event.target.value as
                          | ContentLocale
                          | '',
                      }))
                    }
                  >
                    <option value=''>{t('Select a source language')}</option>
                    {CONTENT_TRANSLATION_LOCALES.map((language) => (
                      <option key={language.value} value={language.value}>
                        {language.label}
                      </option>
                    ))}
                  </NativeSelect>
                </label>
                <div className='flex flex-col gap-1 text-sm'>
                  <span>{t('Source')}</span>
                  <div className='bg-muted/50 min-h-9 rounded-md px-3 py-2 whitespace-pre-wrap'>
                    {editItem.value}
                  </div>
                </div>
              </div>
              <div className='grid gap-4 sm:grid-cols-2'>
                {targetLocales
                  .filter(
                    (targetLocale) =>
                      targetLocale !==
                      (sourceLocales[translationKey(editItem)] ??
                        editItem.source_locale)
                  )
                  .map((targetLocale) => {
                    const version = editItem.translations[targetLocale]
                    const value =
                      drafts[translationKey(editItem)]?.[targetLocale] ??
                      version?.value ??
                      ''
                    return (
                      <label
                        key={targetLocale}
                        className='flex min-w-0 flex-col gap-1 text-sm'
                      >
                        <span className='flex items-center justify-between gap-2'>
                          {localeLabel(targetLocale)}
                          <span className='text-muted-foreground text-xs'>
                            {t(STATUS_LABELS[version?.status ?? 'missing'])}
                          </span>
                        </span>
                        {editItem.field === 'description' ? (
                          <Textarea
                            value={value}
                            onChange={(event) =>
                              updateDraft(
                                editItem,
                                targetLocale,
                                event.target.value
                              )
                            }
                            rows={5}
                          />
                        ) : (
                          <Input
                            value={value}
                            onChange={(event) =>
                              updateDraft(
                                editItem,
                                targetLocale,
                                event.target.value
                              )
                            }
                          />
                        )}
                      </label>
                    )
                  })}
              </div>
              {targetLocales.length === 0 && (
                <p className='text-muted-foreground text-sm'>
                  {t('Languages to translate')}
                </p>
              )}
            </div>
            <DialogFooter>
              <Button
                type='button'
                variant='outline'
                disabled={mutation.isPending}
                onClick={() => setEditItem(null)}
              >
                {t('Cancel')}
              </Button>
              <Button
                type='button'
                disabled={
                  mutation.isPending ||
                  !(
                    sourceLocales[translationKey(editItem)] ??
                    editItem.source_locale
                  )
                }
                onClick={() => saveItem(editItem)}
              >
                {mutation.isPending && <Spinner />}
                {t('Save translations')}
              </Button>
            </DialogFooter>
          </DialogContent>
        </Dialog>
      )}
    </>
  )
}
