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
import { zodResolver } from '@hookform/resolvers/zod'
import { useMutation, useQuery } from '@tanstack/react-query'
import i18next from 'i18next'
import { useState } from 'react'
import { Controller, useForm, useWatch } from 'react-hook-form'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { z } from 'zod'

import { Button } from '@/components/ui/button'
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
  FieldDescription,
  FieldError,
  FieldGroup,
  FieldLabel,
} from '@/components/ui/field'
import { Input } from '@/components/ui/input'
import { NativeSelect, NativeSelectOption } from '@/components/ui/native-select'
import { Spinner } from '@/components/ui/spinner'
import { Switch } from '@/components/ui/switch'
import { Textarea } from '@/components/ui/textarea'
import {
  getDocumentExtension,
  getDocumentTitle,
} from '@/features/docs/docs-navigation'
import { useDebounce } from '@/hooks/use-debounce'

import {
  checkPublicSiteFilePath,
  maxPublicSiteFilePriority,
  publicSiteFileErrorMessage,
  savePublicSiteFile,
  type PublicSiteFile,
  type PublicSiteFileFields,
} from './public-site-files-api'
import { PublicSiteFileImages } from './public-site-files-images'

const fileSchema = z
  .object({
    name: z
      .string()
      .trim()
      .min(1, { error: () => i18next.t('Enter a document name.') })
      .refine((name) => new TextEncoder().encode(name).length <= 255, {
        error: () => i18next.t('Document names cannot exceed 255 bytes.'),
      }),
    path: z
      .string()
      .trim()
      .min(1, { error: () => i18next.t('Enter a route.') }),
    content: z
      .string()
      .refine(
        (content) => new TextEncoder().encode(content).length <= 1024 * 1024,
        { error: () => i18next.t('Document content cannot exceed 1 MiB.') }
      ),
    show_in_docs: z.boolean(),
    category: z.string().trim(),
    priority: z.string(),
  })
  .superRefine((file, ctx) => {
    if (new TextEncoder().encode(file.category).length > 150) {
      ctx.addIssue({
        code: 'custom',
        path: ['category'],
        message: i18next.t('Category names cannot exceed 150 bytes.'),
      })
    }
    const priority = Number(file.priority)
    if (
      !Number.isInteger(priority) ||
      priority < 0 ||
      priority > maxPublicSiteFilePriority
    ) {
      ctx.addIssue({
        code: 'custom',
        path: ['priority'],
        message: i18next.t(
          'Priority must be a whole number from 0 to 2147483647.'
        ),
      })
    }
  })

type FileForm = z.infer<typeof fileSchema>

type PublicSiteFileDialogProps = {
  file?: PublicSiteFile
  onClose: () => void
  onSaved: () => Promise<void>
}

export function PublicSiteFileDialog(props: PublicSiteFileDialogProps) {
  const { t } = useTranslation()

  const [fileId, setFileId] = useState(props.file?.id)
  const isDocsHome = props.file?.path === '/docs'
  const { control, register, handleSubmit, formState, setValue } =
    useForm<FileForm>({
      resolver: zodResolver(fileSchema),
      defaultValues: {
        name: props.file?.name ?? '',
        path: props.file?.path ?? '',
        content: props.file?.content ?? '',
        show_in_docs: props.file?.show_in_docs ?? false,
        category: props.file?.category ?? '',
        priority: String(props.file?.priority ?? 0),
      },
    })
  const name = useWatch({ control, name: 'name' }).trim()
  const extension = getDocumentExtension(name).toLowerCase()
  const format = extension === '.yml' ? '.yaml' : extension
  const path = useWatch({ control, name: 'path' }).trim()
  const debouncedPath = useDebounce(path, 300)
  const shouldCheck = path !== '' && path !== props.file?.path
  const pathCheck = useQuery({
    queryKey: ['public-site-file-path', debouncedPath, fileId],
    queryFn: () => checkPublicSiteFilePath(debouncedPath, fileId),
    enabled: shouldCheck && path === debouncedPath,
    retry: false,
    staleTime: 0,
  })
  const checkingPath =
    shouldCheck && (path !== debouncedPath || pathCheck.isFetching)
  const pathError =
    shouldCheck && !checkingPath && !pathCheck.isError
      ? pathCheck.data
      : undefined
  let pathHint = t(
    'Choose a local route that is not used by the system or another document.'
  )
  if (checkingPath) {
    pathHint = t('Checking route…')
  } else if (shouldCheck && pathCheck.isError) {
    pathHint = t(
      'Cannot check this route now. It will be checked again when you save.'
    )
  }

  const save = useMutation({
    mutationFn: (input: { file: PublicSiteFileFields; keepOpen: boolean }) =>
      savePublicSiteFile({ file: input.file, id: fileId }),
    onSuccess: async (id, input) => {
      await props.onSaved()
      toast.success(
        fileId === undefined ? t('Document added') : t('Document updated')
      )
      if (input.keepOpen) {
        setFileId(id)
      } else {
        props.onClose()
      }
    },
  })

  const saveDisabled = save.isPending || checkingPath || !!pathError

  function submitFile(file: FileForm, keepOpen: boolean) {
    if (saveDisabled) return
    save.mutate({
      file: {
        ...file,
        path: isDocsHome ? '/docs' : file.path,
        priority: Number(file.priority),
      },
      keepOpen,
    })
  }

  return (
    <Dialog
      open
      onOpenChange={(open) => {
        if (!open && !save.isPending) props.onClose()
      }}
    >
      <DialogContent
        className='max-h-[90dvh] overflow-y-auto sm:max-w-2xl'
        showCloseButton={false}
      >
        <DialogHeader>
          <DialogTitle>
            {fileId === undefined ? t('Add document') : t('Edit document')}
          </DialogTitle>
          <DialogDescription className='sr-only'>
            {t('Set the document name, public route and content.')}
          </DialogDescription>
        </DialogHeader>
        <form
          className='flex flex-col gap-4'
          onSubmit={handleSubmit((file) => submitFile(file, false))}
        >
          <FieldGroup className='gap-4'>
            <div className='grid grid-cols-[minmax(0,1fr)_auto] gap-4 sm:grid-cols-[minmax(0,1fr)_auto_minmax(0,1fr)]'>
              <Field data-invalid={!!formState.errors.name}>
                <FieldLabel htmlFor='public-site-file-name'>
                  {t('Document name')}
                </FieldLabel>
                <Input
                  id='public-site-file-name'
                  placeholder={t('e.g. Getting Started.md or Region.html')}
                  disabled={save.isPending}
                  aria-invalid={!!formState.errors.name}
                  aria-describedby='public-site-file-name-error'
                  {...register('name')}
                />
                <FieldError
                  id='public-site-file-name-error'
                  errors={[formState.errors.name]}
                />
              </Field>
              <Field>
                <FieldLabel htmlFor='public-site-file-format'>
                  {t('Content format')}
                </FieldLabel>
                <NativeSelect
                  id='public-site-file-format'
                  disabled={!name || save.isPending}
                  value={!format || format === '.markdown' ? '.md' : format}
                  onChange={(event) =>
                    setValue(
                      'name',
                      getDocumentTitle(name) + event.target.value,
                      {
                        shouldDirty: true,
                        shouldValidate: true,
                      }
                    )
                  }
                >
                  <NativeSelectOption value='.md'>Markdown</NativeSelectOption>
                  <NativeSelectOption value='.html'>HTML</NativeSelectOption>
                  <NativeSelectOption value='.json'>JSON</NativeSelectOption>
                  <NativeSelectOption value='.txt'>TXT</NativeSelectOption>
                  <NativeSelectOption value='.xml'>XML</NativeSelectOption>
                  <NativeSelectOption value='.yaml'>YAML</NativeSelectOption>
                </NativeSelect>
              </Field>
              <Field
                className='col-span-2 sm:col-span-1'
                data-invalid={!!formState.errors.path || !!pathError}
              >
                <FieldLabel htmlFor='public-site-file-path'>
                  {t('Route')}
                </FieldLabel>
                <Input
                  id='public-site-file-path'
                  placeholder={t('e.g. /robots.txt, /guide or /docs/guide')}
                  disabled={save.isPending}
                  readOnly={isDocsHome}
                  aria-invalid={!!formState.errors.path || !!pathError}
                  aria-describedby='public-site-file-path-error'
                  {...register('path')}
                />
                {pathError || formState.errors.path ? (
                  <FieldError id='public-site-file-path-error'>
                    {pathError || formState.errors.path?.message}
                  </FieldError>
                ) : (
                  <FieldDescription
                    id='public-site-file-path-error'
                    aria-live='polite'
                  >
                    {pathHint}
                  </FieldDescription>
                )}
              </Field>
            </div>
            <Field orientation='horizontal'>
              <FieldLabel htmlFor='public-site-file-show-in-docs'>
                {t('Show in documentation')}
              </FieldLabel>
              <Controller
                control={control}
                name='show_in_docs'
                render={({ field }) => (
                  <Switch
                    id='public-site-file-show-in-docs'
                    checked={field.value}
                    disabled={save.isPending}
                    onCheckedChange={field.onChange}
                  />
                )}
              />
            </Field>
            <p className='text-muted-foreground text-sm'>
              {t(
                'The route remains accessible when this is off. The document is hidden from the directory.'
              )}
            </p>
            <div className='grid gap-4 sm:grid-cols-2'>
              <Field data-invalid={!!formState.errors.category}>
                <FieldLabel htmlFor='public-site-file-category'>
                  {t('Category')}
                </FieldLabel>
                <Input
                  id='public-site-file-category'
                  disabled={save.isPending}
                  aria-invalid={!!formState.errors.category}
                  aria-describedby='public-site-file-category-error'
                  {...register('category')}
                />
                <FieldError
                  id='public-site-file-category-error'
                  errors={[formState.errors.category]}
                />
              </Field>
              <Field data-invalid={!!formState.errors.priority}>
                <FieldLabel htmlFor='public-site-file-priority'>
                  {t('Priority')}
                </FieldLabel>
                <Input
                  id='public-site-file-priority'
                  type='number'
                  min={0}
                  max={maxPublicSiteFilePriority}
                  step={1}
                  disabled={save.isPending}
                  aria-invalid={!!formState.errors.priority}
                  aria-describedby='public-site-file-priority-help public-site-file-priority-error'
                  {...register('priority')}
                />
                <FieldDescription id='public-site-file-priority-help'>
                  {t('Higher numbers appear first in this category.')}
                </FieldDescription>
                <FieldError
                  id='public-site-file-priority-error'
                  errors={[formState.errors.priority]}
                />
              </Field>
            </div>
            <Field data-invalid={!!formState.errors.content}>
              <FieldLabel htmlFor='public-site-file-content'>
                {t('Content')}
              </FieldLabel>
              <Textarea
                id='public-site-file-content'
                className='min-h-56 font-mono'
                rows={12}
                spellCheck={false}
                disabled={save.isPending}
                aria-invalid={!!formState.errors.content}
                aria-describedby='public-site-file-content-error'
                {...register('content')}
              />
              <FieldError
                id='public-site-file-content-error'
                errors={[formState.errors.content]}
              />
            </Field>
          </FieldGroup>
          {fileId === undefined ? (
            <div className='flex items-center justify-between gap-3'>
              <h3 className='text-sm font-medium'>{t('Document images')}</h3>
              <Button
                type='button'
                size='sm'
                variant='outline'
                disabled={saveDisabled}
                onClick={handleSubmit((file) => submitFile(file, true))}
              >
                {t('Upload after saving')}
              </Button>
            </div>
          ) : (
            <PublicSiteFileImages fileId={fileId} disabled={save.isPending} />
          )}
          {save.error && (
            <p className='text-destructive' role='alert'>
              {publicSiteFileErrorMessage(save.error)}
            </p>
          )}
          <DialogFooter>
            <Button
              type='button'
              variant='outline'
              disabled={save.isPending}
              onClick={props.onClose}
            >
              {t('Cancel')}
            </Button>
            <Button type='submit' disabled={saveDisabled}>
              {save.isPending && <Spinner />}
              {t('Save')}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  )
}
