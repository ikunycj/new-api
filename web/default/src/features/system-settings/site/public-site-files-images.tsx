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
import { useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { ConfirmDialog } from '@/components/confirm-dialog'
import { Button } from '@/components/ui/button'
import { Spinner } from '@/components/ui/spinner'
import { useCopyToClipboard } from '@/hooks/use-copy-to-clipboard'

import {
  deletePublicSiteFileImage,
  listPublicSiteFileImages,
  publicSiteFileErrorMessage,
  publicSiteFileHref,
  uploadPublicSiteFileImage,
  type PublicSiteFileImage,
} from './public-site-files-api'

type PublicSiteFileImagesProps = {
  fileId: number
  disabled: boolean
}

export function PublicSiteFileImages(props: PublicSiteFileImagesProps) {
  const { t } = useTranslation()

  const inputRef = useRef<HTMLInputElement>(null)
  const [deleteTarget, setDeleteTarget] = useState<PublicSiteFileImage | null>(
    null
  )
  const queryClient = useQueryClient()
  const queryKey = ['system-settings', 'public-site-file-images', props.fileId]
  const images = useQuery({
    queryKey,
    queryFn: () => listPublicSiteFileImages(props.fileId),
  })
  const upload = useMutation({
    mutationFn: (file: File) => uploadPublicSiteFileImage(props.fileId, file),
    onSuccess: async () => {
      toast.success(t('Image uploaded'))
      await queryClient.invalidateQueries({ queryKey })
    },
  })
  const remove = useMutation({
    mutationFn: (imageId: number) =>
      deletePublicSiteFileImage(props.fileId, imageId),
    onSuccess: async () => {
      setDeleteTarget(null)
      toast.success(t('Image deleted'))
      await queryClient.invalidateQueries({ queryKey })
    },
    onError: (error) => toast.error(publicSiteFileErrorMessage(error)),
  })
  const { copiedText, copyToClipboard } = useCopyToClipboard({
    successMessage: t('Image URL copied'),
    errorMessage: t('Failed to copy image URL'),
  })

  return (
    <section className='flex flex-col gap-2' aria-label={t('Document images')}>
      <div className='flex items-center justify-between gap-3'>
        <h3 className='text-sm font-medium'>{t('Document images')}</h3>
        <input
          ref={inputRef}
          type='file'
          accept='image/png,image/jpeg,image/webp,image/gif'
          className='hidden'
          aria-label={t('Choose a document image')}
          onChange={(event) => {
            const file = event.target.files?.[0]
            event.target.value = ''
            if (file) upload.mutate(file)
          }}
        />
        <Button
          type='button'
          size='sm'
          variant='outline'
          disabled={props.disabled || upload.isPending}
          onClick={() => inputRef.current?.click()}
        >
          {upload.isPending && <Spinner />}
          {t('Upload image')}
        </Button>
      </div>
      {images.isPending && (
        <p className='text-muted-foreground text-sm' role='status'>
          {t('Loading images…')}
        </p>
      )}
      {images.isError && (
        <div className='flex items-center gap-2'>
          <p className='text-destructive text-sm' role='alert'>
            {publicSiteFileErrorMessage(images.error)}
          </p>
          <Button
            type='button'
            size='sm'
            variant='ghost'
            onClick={() => void images.refetch()}
          >
            {t('Retry')}
          </Button>
        </div>
      )}
      {upload.error && (
        <p className='text-destructive text-sm' role='alert'>
          {publicSiteFileErrorMessage(upload.error)}
        </p>
      )}
      {images.data?.length ? (
        <ul className='max-h-40 divide-y overflow-y-auto rounded-md border'>
          {images.data.map((image) => (
            <li
              key={image.id}
              className='flex items-center justify-between gap-2 px-2 py-1'
            >
              <a
                className='min-w-0 truncate text-sm underline-offset-4 hover:underline'
                href={publicSiteFileHref(image.url)}
                target='_blank'
                rel='noreferrer'
                title={image.name}
              >
                {image.name}
              </a>
              <Button
                type='button'
                size='sm'
                variant='ghost'
                disabled={props.disabled || remove.isPending}
                onClick={() => void copyToClipboard(image.url)}
              >
                {copiedText === image.url ? t('Copied') : t('Copy link')}
              </Button>
              <Button
                type='button'
                size='sm'
                variant='ghost'
                className='text-destructive hover:text-destructive'
                disabled={props.disabled || remove.isPending}
                aria-label={t('Delete image {{name}}', { name: image.name })}
                onClick={() => setDeleteTarget(image)}
              >
                {t('Delete')}
              </Button>
            </li>
          ))}
        </ul>
      ) : null}
      <ConfirmDialog
        open={deleteTarget !== null}
        onOpenChange={(open) => {
          if (!open && !remove.isPending) setDeleteTarget(null)
        }}
        title={t('Delete image')}
        desc={t(
          'Delete “{{name}}”? Update the image URL in any documents that use it.',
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
    </section>
  )
}
