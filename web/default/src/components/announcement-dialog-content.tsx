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
import type { TFunction } from 'i18next'
import { Bell, Megaphone } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { RichContent } from '@/components/rich-content'
import { Button } from '@/components/ui/button'
import { DialogContent, DialogTitle } from '@/components/ui/dialog'
import { ScrollArea } from '@/components/ui/scroll-area'
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs'
import type { AnnouncementItem } from '@/features/dashboard/types'
import { getAnnouncementKey } from '@/hooks/use-notifications'
import { announcementCardColors, getAnnouncementColorClass } from '@/lib/colors'
import { formatDateTimeObject } from '@/lib/time'
import { cn } from '@/lib/utils'

interface AnnouncementDialogContentProps {
  activeTab: 'latest' | 'announcements'
  onTabChange: (tab: 'latest' | 'announcements') => void
  announcements: AnnouncementItem[]
  featured: AnnouncementItem[]
  onAcknowledge: () => void
  announcementsLoading: boolean
}

/**
 * Get relative time string from a date
 */
function getRelativeTime(publishDate: string | Date, t: TFunction): string {
  if (!publishDate) return ''

  const now = new Date()
  const pubDate = new Date(publishDate)

  // If invalid date, return original string
  if (Number.isNaN(pubDate.getTime())) {
    return typeof publishDate === 'string' ? publishDate : ''
  }

  const diffMs = now.getTime() - pubDate.getTime()
  const diffSeconds = Math.floor(diffMs / 1000)
  const diffMinutes = Math.floor(diffSeconds / 60)
  const diffHours = Math.floor(diffMinutes / 60)
  const diffDays = Math.floor(diffHours / 24)
  const diffWeeks = Math.floor(diffDays / 7)
  const diffMonths = Math.floor(diffDays / 30)
  const diffYears = Math.floor(diffDays / 365)

  // If future time, show specific date
  if (diffMs < 0) return formatDateTimeObject(pubDate)

  // Return relative time based on difference
  if (diffSeconds < 60) return t('Just now')
  if (diffMinutes < 60) {
    return diffMinutes === 1
      ? t('1 minute ago')
      : t('{{count}} minutes ago', { count: diffMinutes })
  }
  if (diffHours < 24) {
    return diffHours === 1
      ? t('1 hour ago')
      : t('{{count}} hours ago', { count: diffHours })
  }
  if (diffDays < 7) {
    return diffDays === 1
      ? t('1 day ago')
      : t('{{count}} days ago', { count: diffDays })
  }
  if (diffWeeks < 4) {
    return diffWeeks === 1
      ? t('1 week ago')
      : t('{{count}} weeks ago', { count: diffWeeks })
  }
  if (diffMonths < 12) {
    return diffMonths === 1
      ? t('1 month ago')
      : t('{{count}} months ago', { count: diffMonths })
  }
  if (diffYears < 2) return t('1 year ago')

  // Over 2 years, show specific date
  return formatDateTimeObject(pubDate)
}

/**
 * Announcement status dot indicator
 */
function AnnouncementDot({ type }: { type?: string }) {
  return (
    <span
      className={cn(
        'mt-1.5 inline-block size-2 shrink-0 rounded-full',
        getAnnouncementColorClass(type)
      )}
    />
  )
}

/**
 * Render an announcement with its publication time and supplementary notes.
 */
function AnnouncementCardContent({
  announcement,
  loading,
  t,
}: {
  announcement?: AnnouncementItem
  loading: boolean
  t: TFunction
}) {
  if (loading) {
    return <p className='text-muted-foreground text-sm'>{t('Loading...')}</p>
  }

  if (!announcement) {
    return (
      <p className='text-muted-foreground text-sm'>
        {t('No announcements at this time')}
      </p>
    )
  }

  const publishDate = announcement.publishDate
    ? new Date(announcement.publishDate)
    : null
  const relativeTime = publishDate ? getRelativeTime(publishDate, t) : ''
  const absoluteTime = publishDate ? formatDateTimeObject(publishDate) : ''

  return (
    <article
      className={cn(
        'border-border/50 flex items-start gap-3 rounded-lg border p-3',
        announcementCardColors[announcement.type ?? 'default'] ??
          announcementCardColors.default
      )}
    >
      <AnnouncementDot type={announcement.type} />
      <div className='flex min-w-0 flex-1 flex-col gap-2'>
        <div className='text-sm'>
          <RichContent breaks content={announcement.content || ''} />
        </div>
        {announcement.extra ? (
          <div className='text-muted-foreground text-xs'>
            <RichContent breaks content={announcement.extra} />
          </div>
        ) : null}
        {absoluteTime ? (
          <div className='text-muted-foreground text-xs'>
            {relativeTime ? `${relativeTime} • ` : null}
            {absoluteTime}
          </div>
        ) : null}
      </div>
    </article>
  )
}

function AnnouncementsContent({
  announcements,
  loading,
  t,
}: {
  announcements: AnnouncementItem[]
  loading: boolean
  t: TFunction
}) {
  if (loading) {
    return (
      <p className='text-muted-foreground py-8 text-center text-sm'>
        {t('Loading...')}
      </p>
    )
  }

  if (announcements.length === 0) {
    return (
      <p className='text-muted-foreground py-8 text-center text-sm'>
        {t('No announcements at this time')}
      </p>
    )
  }

  return (
    <ScrollArea className='h-[min(52vh,28rem)] pr-3'>
      <div className='flex flex-col gap-2'>
        {announcements.map((announcement) => (
          <AnnouncementCardContent
            key={getAnnouncementKey(announcement)}
            announcement={announcement}
            loading={false}
            t={t}
          />
        ))}
      </div>
    </ScrollArea>
  )
}

export default function AnnouncementDialogContent({
  activeTab,
  onTabChange,
  announcements,
  announcementsLoading,
  featured,
  onAcknowledge,
}: AnnouncementDialogContentProps) {
  const { t } = useTranslation()
  return (
    <DialogContent
      showCloseButton={false}
      className='max-h-[calc(100dvh-2rem)] gap-3 overflow-y-auto sm:max-w-md'
    >
      <DialogTitle className='sr-only'>{t('Announcements')}</DialogTitle>
      <Tabs
        value={activeTab}
        onValueChange={onTabChange as (value: string) => void}
      >
        <TabsList className='grid w-full grid-cols-2'>
          <TabsTrigger value='latest' className='gap-1.5'>
            <Bell className='size-3.5' />
            {t('Announcements')}
          </TabsTrigger>
          <TabsTrigger value='announcements' className='gap-1.5'>
            <Megaphone className='size-3.5' />
            {t('Timeline')}
          </TabsTrigger>
        </TabsList>
        <TabsContent value='latest' className='mt-2'>
          <section className='max-h-[52dvh] overflow-y-auto py-2'>
            <h3 className='mb-2 text-sm font-medium'>
              {t('Latest Announcement')}
            </h3>
            <AnnouncementCardContent
              announcement={featured[0]}
              loading={announcementsLoading}
              t={t}
            />
            {featured.length > 1 && (
              <div className='mt-4 space-y-2'>
                <h3 className='text-sm font-medium'>
                  {t('Other announcements')}
                </h3>
                {featured.slice(1).map((item) => (
                  <AnnouncementCardContent
                    key={getAnnouncementKey(item)}
                    announcement={item}
                    loading={false}
                    t={t}
                  />
                ))}
              </div>
            )}
          </section>
        </TabsContent>
        <TabsContent value='announcements' className='mt-2'>
          <AnnouncementsContent
            announcements={announcements}
            loading={announcementsLoading}
            t={t}
          />
        </TabsContent>
      </Tabs>

      <div className='flex justify-end'>
        <Button size='sm' onClick={onAcknowledge}>
          {t('Mark as read and close')}
        </Button>
      </div>
    </DialogContent>
  )
}
