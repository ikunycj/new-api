import type { AnnouncementType } from '@/lib/colors'

const announcementColors: readonly AnnouncementType[] = [
  'default',
  'ongoing',
  'success',
  'warning',
  'error',
]

export function getAnnouncementImportance(item: {
  importance?: number
  type?: AnnouncementType
}): number {
  if (item.importance !== undefined) return item.importance
  return Math.max(1, announcementColors.indexOf(item.type ?? 'default') + 1)
}

export function getAnnouncementColorType(importance: number): AnnouncementType {
  return announcementColors[importance - 1] ?? 'default'
}
