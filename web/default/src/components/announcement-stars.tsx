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
import { Star } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { cn } from '@/lib/utils'

type AnnouncementStarsProps = {
  importance: number
  className?: string
}

export function AnnouncementStars(props: AnnouncementStarsProps) {
  const { t } = useTranslation()
  return (
    <span
      role='img'
      aria-label={t('Announcement importance {{importance}} out of 5', {
        importance: props.importance,
      })}
      className={cn(
        'inline-flex items-center gap-px leading-none',
        'text-amber-500 dark:text-amber-400',
        props.className
      )}
    >
      {Array.from({ length: props.importance }, (_, index) => (
        <Star
          key={index}
          aria-hidden='true'
          className='size-[1em] shrink-0 fill-current'
        />
      ))}
    </span>
  )
}
