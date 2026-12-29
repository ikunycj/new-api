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
import { Megaphone } from 'lucide-react'
import { memo, useState } from 'react'
import { useTranslation } from 'react-i18next'

import { AnnouncementStars } from '@/components/announcement-stars'
import { IconBadge } from '@/components/ui/icon-badge'
import { ScrollArea } from '@/components/ui/scroll-area'
import { useAnnouncementPages } from '@/features/dashboard/hooks/use-announcement-pages'
import { useDashboardContentVisibility } from '@/features/dashboard/hooks/use-status-data'
import { getPreviewText } from '@/features/dashboard/lib'
import type { AnnouncementItem } from '@/features/dashboard/types'
import { useAnnouncementClock } from '@/hooks/use-announcement-clock'
import {
  getAnnouncementColorType,
  getAnnouncementImportance,
} from '@/lib/announcement-importance'
import { announcementCardColors, getAnnouncementColorClass } from '@/lib/colors'
import { formatDateTimeObject } from '@/lib/time'
import { cn } from '@/lib/utils'

import { PanelWrapper } from '../ui/panel-wrapper'
import { AnnouncementDetailModal } from './announcement-detail-dialog'

const AnnouncementStatusDot = memo(function AnnouncementStatusDot(props: {
  importance: number
}) {
  return (
    <span className='mt-1 flex w-10 shrink-0 flex-col items-center gap-1'>
      <span
        className={cn(
          'inline-block size-2 rounded-full',
          getAnnouncementColorClass(getAnnouncementColorType(props.importance))
        )}
      />
      <AnnouncementStars
        importance={props.importance}
        className='gap-0 text-[8px]'
      />
    </span>
  )
})

export function AnnouncementsPanel() {
  const { t } = useTranslation()
  const { announcements: enabled } = useDashboardContentVisibility()
  const { data, isPending: loading } = useAnnouncementPages(enabled, 100)
  const announcements = data?.pages[0]?.items ?? []
  const now = useAnnouncementClock(announcements)
  const list = announcements.filter(
    (item) => !item.expiresAt || Date.parse(item.expiresAt) > now
  )
  const [selectedAnnouncement, setSelectedAnnouncement] =
    useState<AnnouncementItem | null>(null)
  const [isDialogOpen, setIsDialogOpen] = useState(false)

  if (!enabled) return null

  const handleAnnouncementClick = (item: AnnouncementItem) => {
    setSelectedAnnouncement(item)
    setIsDialogOpen(true)
  }

  return (
    <PanelWrapper
      title={
        <span className='flex items-center gap-2'>
          <IconBadge tone='warning' size='sm'>
            <Megaphone />
          </IconBadge>
          {t('Announcements')}
        </span>
      }
      description={t('Latest platform updates and notices')}
      loading={loading}
      empty={!list.length}
      emptyMessage={t('No announcements at this time')}
      height='h-72'
      contentClassName='p-0'
    >
      <ScrollArea className='h-72'>
        <div className='grid gap-2 p-3'>
          {list.map((item: AnnouncementItem, idx: number) => {
            const key = item.id ?? `announcement-${idx}`
            const importance = getAnnouncementImportance(item)
            const colorType = getAnnouncementColorType(importance)
            return (
              <button
                key={key}
                type='button'
                onClick={() => handleAnnouncementClick(item)}
                className={cn(
                  'group border-border/50 hover:border-border w-full rounded-lg border p-3 text-left transition-colors',
                  announcementCardColors[colorType]
                )}
              >
                <div className='flex items-start gap-2.5'>
                  <AnnouncementStatusDot importance={importance} />
                  <div className='flex min-w-0 flex-1 flex-col gap-1'>
                    <p className='line-clamp-1 text-sm font-medium'>
                      {getPreviewText(item.content)}
                    </p>
                    <div className='flex items-center justify-between'>
                      {item.publishDate && (
                        <time className='text-muted-foreground/60 text-xs'>
                          {formatDateTimeObject(new Date(item.publishDate))}
                        </time>
                      )}
                      <span className='text-muted-foreground/40 text-xs opacity-0 transition-opacity group-hover:opacity-100'>
                        {t('Click for details')}
                      </span>
                    </div>
                  </div>
                </div>
              </button>
            )
          })}
        </div>
      </ScrollArea>

      <AnnouncementDetailModal
        open={isDialogOpen}
        onOpenChange={setIsDialogOpen}
        announcement={selectedAnnouncement}
      />
    </PanelWrapper>
  )
}
