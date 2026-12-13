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
import { X } from 'lucide-react'
import { lazy, Suspense, useEffect } from 'react'
import { useTranslation } from 'react-i18next'

import { AnnouncementStars } from '@/components/announcement-stars'
import { Dialog } from '@/components/dialog'
import { Button } from '@/components/ui/button'
import {
  Dialog as DialogRoot,
  DialogContent,
  DialogTitle,
} from '@/components/ui/dialog'
import { ScrollArea } from '@/components/ui/scroll-area'
import { getAnnouncementBodyText } from '@/features/dashboard/lib/text'
import type { AnnouncementItem } from '@/features/dashboard/types'
import { getAnnouncementImportance } from '@/lib/announcement-importance'
import { formatDateTimeObject } from '@/lib/time'
import { useAuthStore } from '@/stores/auth-store'
import {
  getAnnouncementKey,
  useNotificationStore,
} from '@/stores/notification-store'

const RichContent = lazy(() =>
  import('@/components/rich-content').then((module) => ({
    default: module.RichContent,
  }))
)

interface AnnouncementDetailModalProps {
  open: boolean
  onOpenChange: (open: boolean) => void
  announcement: AnnouncementItem | null
  variant?: 'default' | 'popup'
}

export function AnnouncementDetailModal({
  open,
  onOpenChange,
  announcement,
  variant = 'default',
}: AnnouncementDetailModalProps) {
  const { t } = useTranslation()
  const reader = useAuthStore((state) => String(state.auth.user?.id ?? 'guest'))
  const key = open && announcement ? getAnnouncementKey(announcement) : null
  useEffect(() => {
    if (!key) return
    const markViewed = () => {
      const store = useNotificationStore.getState()
      if (!document.hidden && !store.acknowledged[reader]?.includes(key)) {
        store.acknowledge(reader, [key])
      }
    }
    if (!document.hidden) {
      markViewed()
      return
    }
    document.addEventListener('visibilitychange', markViewed)
    return () => document.removeEventListener('visibilitychange', markViewed)
  }, [reader, key])

  if (variant === 'popup') {
    return (
      <DialogRoot open={open} onOpenChange={onOpenChange}>
        <DialogContent
          showCloseButton={false}
          className='flex max-h-[calc(100dvh-1rem)] w-full max-w-[min(480px,calc(100vw-1rem))] flex-col gap-0 overflow-hidden rounded-[28px] p-0 sm:max-w-[min(480px,calc(100vw-2rem))]'
        >
          <div className='min-h-0 space-y-4 overflow-y-auto overscroll-contain px-4 py-5 sm:px-6'>
            <header className='flex items-start gap-2'>
              <div className='min-w-0 flex-1 space-y-1'>
                <div className='flex flex-wrap items-center gap-x-1.5 gap-y-0.5'>
                  <DialogTitle
                    render={<div role='heading' aria-level={2} />}
                    className='text-lg leading-7 font-semibold wrap-anywhere'
                  >
                    {announcement?.content ? (
                      <Suspense fallback={announcement.content}>
                        <RichContent
                          breaks
                          content={announcement.content}
                          className='text-inherit [&_p]:leading-7'
                        />
                      </Suspense>
                    ) : (
                      t('Announcement Details')
                    )}
                  </DialogTitle>
                  {announcement && (
                    <AnnouncementStars
                      importance={getAnnouncementImportance(announcement)}
                      className='shrink-0 text-xs'
                    />
                  )}
                </div>
                {announcement?.publishDate && (
                  <time
                    dateTime={announcement.publishDate}
                    className='text-muted-foreground block text-xs'
                  >
                    {formatDateTimeObject(new Date(announcement.publishDate))}
                  </time>
                )}
              </div>
              <Button
                type='button'
                variant='ghost'
                size='icon-sm'
                className='shrink-0'
                aria-label={t('Close')}
                onClick={() => onOpenChange(false)}
              >
                <X aria-hidden='true' />
              </Button>
            </header>
            {announcement?.extra && (
              <div className='text-base leading-7 wrap-anywhere'>
                <Suspense
                  fallback={getAnnouncementBodyText(announcement.extra)}
                >
                  <RichContent breaks content={announcement.extra} />
                </Suspense>
              </div>
            )}
          </div>
          <footer className='flex shrink-0 justify-end border-t px-4 py-3 sm:px-6'>
            <Button type='button' size='sm' onClick={() => onOpenChange(false)}>
              {t('Got it')}
            </Button>
          </footer>
        </DialogContent>
      </DialogRoot>
    )
  }

  return (
    <Dialog
      open={open}
      onOpenChange={onOpenChange}
      title={t('Announcement Details')}
      description={
        announcement?.publishDate
          ? `${t('Published:')} ${formatDateTimeObject(new Date(announcement.publishDate))}`
          : undefined
      }
      contentClassName='sm:max-w-lg'
      contentHeight='auto'
      bodyClassName='space-y-4'
    >
      <ScrollArea className='max-h-[min(58vh,520px)] pr-4'>
        <div className='space-y-4'>
          {announcement?.content && (
            <div>
              <h4 className='mb-2 font-medium'>{t('Title')}</h4>
              {open && (
                <Suspense fallback={announcement.content}>
                  <RichContent breaks content={announcement.content} />
                </Suspense>
              )}
            </div>
          )}
          {announcement?.extra && (
            <div>
              <h4 className='mb-2 font-medium'>{t('Content')}</h4>
              {open && (
                <Suspense
                  fallback={getAnnouncementBodyText(announcement.extra)}
                >
                  <RichContent
                    breaks
                    content={announcement.extra}
                    className='text-muted-foreground wrap-anywhere'
                  />
                </Suspense>
              )}
            </div>
          )}
        </div>
      </ScrollArea>
    </Dialog>
  )
}
