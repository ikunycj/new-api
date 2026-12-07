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
import { Bell } from 'lucide-react'
import { lazy, Suspense } from 'react'
import { useTranslation } from 'react-i18next'

import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Dialog, DialogTrigger } from '@/components/ui/dialog'
import { useNotifications } from '@/hooks/use-notifications'
import { cn } from '@/lib/utils'

const AnnouncementDialogContent = lazy(
  () => import('./announcement-dialog-content')
)

export function AnnouncementDialog({
  compactInHeader = false,
}: {
  compactInHeader?: boolean
}) {
  const { t } = useTranslation()
  const notifications = useNotifications()

  return (
    <Dialog open={notifications.open} onOpenChange={notifications.setOpen}>
      <DialogTrigger
        render={
          <Button
            variant='ghost'
            size='sm'
            className={cn(
              'relative h-9 w-fit px-2',
              compactInHeader && 'max-xl:w-8 max-xl:p-0'
            )}
            aria-label={t('Announcements')}
          />
        }
      >
        <Bell className='size-4' aria-hidden='true' />
        <span
          className={cn(
            'text-xs font-medium',
            compactInHeader && 'max-xl:hidden'
          )}
        >
          {t('Announcements')}
        </span>
        {notifications.unreadCount > 0 && (
          <Badge
            variant='destructive'
            className='absolute -top-1 -right-1 h-5 min-w-5 justify-center rounded-full px-1 text-[10px] tabular-nums'
          >
            {notifications.unreadCount > 99 ? '99+' : notifications.unreadCount}
          </Badge>
        )}
      </DialogTrigger>
      {notifications.open && (
        <Suspense fallback={null}>
          <AnnouncementDialogContent
            announcements={notifications.announcements}
            featured={notifications.featured}
            onAcknowledge={notifications.acknowledgeAndClose}
            announcementsLoading={notifications.announcementsLoading}
            activeTab={notifications.activeTab}
            onTabChange={notifications.setActiveTab}
          />
        </Suspense>
      )}
    </Dialog>
  )
}
