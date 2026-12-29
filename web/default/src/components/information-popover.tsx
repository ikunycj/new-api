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
import {
  Bell,
  CheckCheck,
  LifeBuoy,
  Megaphone,
  MessageSquareText,
} from 'lucide-react'
import { type ReactNode, useEffect, useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'

import { AnnouncementStars } from '@/components/announcement-stars'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import {
  Popover,
  PopoverContent,
  PopoverTitle,
  PopoverTrigger,
} from '@/components/ui/popover'
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { AnnouncementDetailModal } from '@/features/dashboard/components/overview/announcement-detail-dialog'
import { useAnnouncementPages } from '@/features/dashboard/hooks/use-announcement-pages'
import { useHeaderAnnouncements } from '@/features/dashboard/hooks/use-status-data'
import {
  getAnnouncementBodyText,
  getPreviewText,
} from '@/features/dashboard/lib/text'
import type { AnnouncementItem } from '@/features/dashboard/types'
import { useAnnouncementClock } from '@/hooks/use-announcement-clock'
import { getAnnouncementImportance } from '@/lib/announcement-importance'
import dayjs from '@/lib/dayjs'
import { cn } from '@/lib/utils'
import { useAuthStore } from '@/stores/auth-store'
import {
  getAnnouncementKey,
  useNotificationStore,
} from '@/stores/notification-store'

type InformationTab = 'announcements' | 'messages' | 'tickets'

export function InformationPopover(props: { compactInHeader?: boolean }) {
  const { t } = useTranslation()
  const [open, setOpen] = useState(false)
  const [activeTab, setActiveTab] = useState<InformationTab>('announcements')
  const [selectedAnnouncement, setSelectedAnnouncement] =
    useState<AnnouncementItem | null>(null)
  const [detailOpen, setDetailOpen] = useState(false)
  const { index: announcementIndex, enabled } = useHeaderAnnouncements()
  const showAnnouncements = enabled && open && activeTab === 'announcements'
  const {
    data,
    isPending,
    isError,
    isFetching,
    isFetchingNextPage,
    isFetchNextPageError,
    hasNextPage,
    fetchNextPage,
    refetch,
  } = useAnnouncementPages(showAnnouncements)
  const scrollArea = useRef<HTMLDivElement>(null)
  const loadMore = useRef<HTMLDivElement>(null)

  useEffect(() => {
    const target = loadMore.current
    if (
      !showAnnouncements ||
      !hasNextPage ||
      isFetching ||
      isError ||
      !target
    ) {
      return
    }

    const observer = new IntersectionObserver(
      ([entry]) => {
        if (entry.isIntersecting) void fetchNextPage({ cancelRefetch: false })
      },
      { root: scrollArea.current }
    )
    observer.observe(target)
    return () => observer.disconnect()
  }, [showAnnouncements, hasNextPage, isFetching, isError, fetchNextPage])
  const reader = useAuthStore((state) => String(state.auth.user?.id ?? 'guest'))
  const acknowledged = useNotificationStore(
    (state) => state.acknowledged[reader]
  )
  const acknowledge = useNotificationStore((state) => state.acknowledge)
  const readKeys = new Set(acknowledged)
  const unreadKeys = announcementIndex
    .map(getAnnouncementKey)
    .filter((key) => !readKeys.has(key))
  const unreadCount = unreadKeys.length

  const openAnnouncement = (announcement: AnnouncementItem) => {
    setSelectedAnnouncement(announcement)
    setOpen(false)
    setDetailOpen(true)
  }

  const handleOpenChange = (nextOpen: boolean) => {
    setOpen(nextOpen)
    if (nextOpen) setActiveTab('announcements')
  }

  const loadedAnnouncements = data?.pages.flatMap((page) => page.items) ?? []
  const now = useAnnouncementClock(loadedAnnouncements)
  const unreadItems: AnnouncementItem[] = []
  const readItems: AnnouncementItem[] = []
  for (const item of loadedAnnouncements) {
    if (item.expiresAt && Date.parse(item.expiresAt) <= now) continue
    if (readKeys.has(getAnnouncementKey(item))) readItems.push(item)
    else unreadItems.push(item)
  }
  // Pages arrive newest first. Keep read items behind unread items on later pages.
  const visibleAnnouncements =
    !hasNextPage || unreadItems.length >= unreadCount
      ? [...unreadItems, ...readItems]
      : unreadItems
  const loadError = isError && !isFetching
  const retry = (
    <div className='text-muted-foreground flex flex-wrap items-center justify-center gap-2 px-4 py-4 text-sm'>
      <span role='status'>{t('Failed to load')}</span>
      <Button
        size='sm'
        variant='outline'
        onClick={() =>
          void (isFetchNextPageError ? fetchNextPage() : refetch())
        }
      >
        {t('Retry')}
      </Button>
    </div>
  )
  let announcementContent: ReactNode

  if (!enabled || (data && visibleAnnouncements.length === 0 && !hasNextPage)) {
    announcementContent = (
      <p className='text-muted-foreground px-4 py-12 text-center text-sm'>
        {t('No announcements at this time')}
      </p>
    )
  } else if (isPending || (!data && isFetching)) {
    announcementContent = (
      <p
        role='status'
        className='text-muted-foreground px-4 py-12 text-center text-sm'
      >
        {t('Loading...')}
      </p>
    )
  } else if (!data && loadError) {
    announcementContent = retry
  } else {
    announcementContent = (
      <div
        ref={scrollArea}
        className='min-h-0 flex-1 overflow-y-auto overscroll-contain px-3'
      >
        <div className='space-y-2 pt-1 pb-3'>
          {visibleAnnouncements.map((announcement) => {
            const key = getAnnouncementKey(announcement)
            const isUnread = !readKeys.has(key)
            const importance = getAnnouncementImportance(announcement)
            const title = getPreviewText(announcement.content, 42)
            const bodyText = getAnnouncementBodyText(announcement.extra ?? '')
            const preview =
              bodyText.length > 76 ? `${bodyText.slice(0, 76)}…` : bodyText
            const publishDate = announcement.publishDate
              ? new Date(announcement.publishDate)
              : null

            return (
              <button
                key={key}
                type='button'
                onClick={() => openAnnouncement(announcement)}
                className={cn(
                  'group focus-visible:ring-ring flex w-full items-start gap-3 rounded-xl px-3 py-3 text-left transition-colors focus-visible:ring-2 focus-visible:outline-none',
                  isUnread
                    ? 'bg-primary/10 hover:bg-primary/15'
                    : 'bg-neutral-100 text-muted-foreground hover:bg-neutral-200 dark:bg-neutral-800 dark:hover:bg-neutral-700'
                )}
              >
                <span className='mt-1 flex w-[54px] shrink-0 flex-col items-center gap-1'>
                  <Megaphone
                    className='text-muted-foreground size-4'
                    aria-hidden='true'
                  />
                  <AnnouncementStars
                    importance={importance}
                    className='text-[9px] sm:text-[10px]'
                  />
                </span>
                <span className='min-w-0 flex-1'>
                  <span className='flex items-start justify-between gap-3'>
                    <span className='line-clamp-1 text-sm font-semibold'>
                      {title}
                    </span>
                    {publishDate && (
                      <time
                        dateTime={publishDate.toISOString()}
                        className='text-muted-foreground shrink-0 text-xs tabular-nums'
                      >
                        {dayjs(publishDate).format('MM-DD HH:mm')}
                      </time>
                    )}
                  </span>
                  {preview && (
                    <span className='text-muted-foreground mt-1 line-clamp-2 text-sm'>
                      {preview}
                    </span>
                  )}
                </span>
                {isUnread && (
                  <span className='bg-primary mt-1.5 size-2 shrink-0 rounded-full' />
                )}
              </button>
            )
          })}
          {hasNextPage && (
            <div ref={loadMore} className='h-px' aria-hidden='true' />
          )}
          {isFetchingNextPage && (
            <p
              role='status'
              className='text-muted-foreground py-3 text-center text-sm'
            >
              {t('Loading...')}
            </p>
          )}
          {loadError && retry}
        </div>
      </div>
    )
  }

  return (
    <>
      <Popover open={open} onOpenChange={handleOpenChange}>
        <PopoverTrigger
          render={
            <Button
              type='button'
              variant='ghost'
              size='sm'
              className={cn(
                'relative h-9 w-fit px-2',
                props.compactInHeader && 'max-xl:w-8 max-xl:p-0'
              )}
              aria-label={t('Information')}
            />
          }
        >
          <Bell className='size-4' aria-hidden='true' />
          <span
            className={cn(
              'text-xs font-medium',
              props.compactInHeader && 'max-xl:hidden'
            )}
          >
            {t('Information')}
          </span>
          {unreadCount > 0 && (
            <Badge
              variant='destructive'
              className='absolute -top-1 -right-1 h-5 min-w-5 justify-center rounded-full px-1 text-[10px] tabular-nums'
            >
              {unreadCount > 99 ? '99+' : unreadCount}
            </Badge>
          )}
        </PopoverTrigger>
        <PopoverContent
          align='end'
          sideOffset={8}
          collisionPadding={8}
          className='flex h-[min(34.5rem,calc(58dvh+6.5rem))] max-h-[var(--available-height)] w-[min(24rem,calc(100vw-1rem))] flex-col gap-0 overflow-hidden rounded-2xl p-0 shadow-xl'
        >
          <PopoverTitle className='sr-only'>{t('Notifications')}</PopoverTitle>
          <Tabs
            value={activeTab}
            onValueChange={(value) => setActiveTab(value as InformationTab)}
            className='grid min-h-0 flex-1 grid-rows-[auto_minmax(0,1fr)] gap-2 pt-3 [&>[data-slot=tabs-content]]:col-start-1 [&>[data-slot=tabs-content]]:row-start-2'
          >
            <TabsList className='mx-3 grid h-11 w-auto grid-cols-3 rounded-xl border bg-transparent p-1'>
              <TabsTrigger value='announcements' className='h-full rounded-lg'>
                {t('Announcements')}
              </TabsTrigger>
              <TabsTrigger value='messages' className='h-full rounded-lg'>
                {t('Site Messages')}
              </TabsTrigger>
              <TabsTrigger value='tickets' className='h-full rounded-lg'>
                {t('Support Tickets')}
              </TabsTrigger>
            </TabsList>
            <TabsContent
              value='announcements'
              className='flex min-h-0 flex-col'
            >
              {announcementContent}
            </TabsContent>
            <TabsContent value='messages'>
              <EmptyCategory
                icon={<MessageSquareText aria-hidden='true' />}
                label={t('No messages yet')}
              />
            </TabsContent>
            <TabsContent value='tickets'>
              <EmptyCategory
                icon={<LifeBuoy aria-hidden='true' />}
                label={t('No support tickets yet')}
              />
            </TabsContent>
          </Tabs>
          <div className='flex shrink-0 justify-end border-t px-3 py-2'>
            <Button
              type='button'
              variant='ghost'
              size='sm'
              className='h-8 gap-1.5 rounded-lg px-2.5 text-xs'
              disabled={unreadCount === 0}
              onClick={() => acknowledge(reader, unreadKeys)}
            >
              <CheckCheck aria-hidden='true' className='size-3.5' />
              {t('Mark all as read')}
            </Button>
          </div>
        </PopoverContent>
      </Popover>
      <AnnouncementDetailModal
        open={enabled && detailOpen}
        onOpenChange={setDetailOpen}
        announcement={selectedAnnouncement}
        variant='popup'
      />
    </>
  )
}

function EmptyCategory(props: { icon: ReactNode; label: string }) {
  return (
    <div className='text-muted-foreground flex h-full flex-col items-center justify-center gap-2 px-4 text-center text-sm'>
      <span className='[&_svg]:size-5'>{props.icon}</span>
      <span>{props.label}</span>
    </div>
  )
}
