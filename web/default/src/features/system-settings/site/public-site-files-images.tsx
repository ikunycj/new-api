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
      toast.success('图片已上传')
      await queryClient.invalidateQueries({ queryKey })
    },
  })
  const remove = useMutation({
    mutationFn: (imageId: number) =>
      deletePublicSiteFileImage(props.fileId, imageId),
    onSuccess: async () => {
      setDeleteTarget(null)
      toast.success('图片已删除')
      await queryClient.invalidateQueries({ queryKey })
    },
    onError: (error) => toast.error(publicSiteFileErrorMessage(error)),
  })
  const { copiedText, copyToClipboard } = useCopyToClipboard({
    successMessage: '图片地址已复制',
    errorMessage: '复制图片地址失败',
  })

  return (
    <section className='flex flex-col gap-2' aria-label='文档图片'>
      <div className='flex items-center justify-between gap-3'>
        <h3 className='text-sm font-medium'>文档图片</h3>
        <input
          ref={inputRef}
          type='file'
          accept='image/png,image/jpeg,image/webp,image/gif'
          className='hidden'
          aria-label='选择文档图片'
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
          上传图片
        </Button>
      </div>
      {images.isPending && (
        <p className='text-muted-foreground text-sm' role='status'>
          加载图片中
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
            重试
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
                {copiedText === image.url ? '已复制' : '复制地址'}
              </Button>
              <Button
                type='button'
                size='sm'
                variant='ghost'
                className='text-destructive hover:text-destructive'
                disabled={props.disabled || remove.isPending}
                aria-label={`删除图片 ${image.name}`}
                onClick={() => setDeleteTarget(image)}
              >
                删除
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
        title='删除图片'
        desc={`确定删除「${deleteTarget?.name ?? ''}」？已引用此图片的文档需要更新图片地址。`}
        cancelBtnText='取消'
        confirmText='删除'
        destructive
        isLoading={remove.isPending}
        handleConfirm={() => {
          if (deleteTarget) remove.mutate(deleteTarget.id)
        }}
      />
    </section>
  )
}
