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
import i18next from 'i18next'
import { Plus } from 'lucide-react'
import { nanoid } from 'nanoid'
import { useEffect, useMemo, useState } from 'react'
import { useForm } from 'react-hook-form'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import * as z from 'zod'

import { AnnouncementStars } from '@/components/announcement-stars'
import { StaticDataTable } from '@/components/data-table/static/static-data-table'
import { DateTimePicker } from '@/components/datetime-picker'
import { Dialog } from '@/components/dialog'
import {
  AlertDialog,
  AlertDialogAction,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
} from '@/components/ui/alert-dialog'
import { Button } from '@/components/ui/button'
import {
  Form,
  FormControl,
  FormDescription,
  FormField,
  FormItem,
  FormLabel,
  FormMessage,
} from '@/components/ui/form'
import {
  Select,
  SelectContent,
  SelectGroup,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select'
import { Switch } from '@/components/ui/switch'
import { Textarea } from '@/components/ui/textarea'
import {
  Tooltip,
  TooltipContent,
  TooltipTrigger,
} from '@/components/ui/tooltip'
import { getAnnouncementBodyText } from '@/features/dashboard/lib/text'
import { useAnnouncementClock } from '@/hooks/use-announcement-clock'
import { getAnnouncementImportance } from '@/lib/announcement-importance'
import dayjs from '@/lib/dayjs'

import { FormDirtyIndicator } from '../components/form-dirty-indicator'
import { SettingsSwitchField } from '../components/settings-form-layout'
import { SettingsPageFormActions } from '../components/settings-page-context'
import { SettingsSection } from '../components/settings-section'
import { useUpdateOption } from '../hooks/use-update-option'

type Announcement = {
  id?: number | string
  expiresAt?: string
  withdrawn?: boolean
  pinned?: boolean
  content: string
  publishDate: string
  importance: number
  extra?: string
}

type AnnouncementsSectionProps = {
  enabled: boolean
  data: string
}

const announcementSchema = z
  .object({
    content: z
      .string()
      .min(1, { error: () => i18next.t('Enter a title') })
      .max(500, {
        error: () => i18next.t('Title cannot exceed 500 characters'),
      }),
    publishDate: z
      .string()
      .min(1, { error: () => i18next.t('Publish date is required') }),
    expiresAt: z.string().optional(),
    pinned: z.boolean(),
    importance: z.number().int().min(1).max(5),
    extra: z.string().optional(),
  })
  .refine(
    (item) =>
      !item.expiresAt ||
      Date.parse(item.expiresAt) > Date.parse(item.publishDate),
    {
      path: ['expiresAt'],
      error: () => i18next.t('Expiration must be after publication'),
    }
  )

type AnnouncementFormValues = z.infer<typeof announcementSchema>

const ANNOUNCEMENT_FORM_ID = 'announcement-form'
const ANNOUNCEMENT_DATE_FORMAT = 'YYYY-MM-DD HH:mm'

const importanceOptions = [1, 2, 3, 4, 5].map((value) => ({
  value,
  label: <AnnouncementStars importance={value} />,
}))

export function AnnouncementsSection({
  enabled,
  data,
}: AnnouncementsSectionProps) {
  const { t } = useTranslation()
  const updateOption = useUpdateOption()
  const [draft, setDraft] = useState(data)
  useEffect(() => setDraft(data), [data])
  const hasChanges = draft !== data
  const [isEnabled, setIsEnabled] = useState(enabled)
  const [showDialog, setShowDialog] = useState(false)
  const [showDeleteDialog, setShowDeleteDialog] = useState(false)
  const [editingAnnouncement, setEditingAnnouncement] =
    useState<Announcement | null>(null)

  const form = useForm<AnnouncementFormValues>({
    resolver: zodResolver(announcementSchema),
    defaultValues: {
      content: '',
      publishDate: new Date().toISOString(),
      expiresAt: undefined,
      pinned: true,
      importance: 1,
      extra: '',
    },
  })

  const announcements = useMemo<Announcement[]>(() => {
    try {
      const parsed = JSON.parse(draft || '[]')
      if (!Array.isArray(parsed)) return []
      return parsed.map((item) => {
        const { type, ...fields } = item
        // Older announcements without an ID include type in their read key.
        if (item.id == null && type !== undefined) fields.type = type
        return { ...fields, importance: getAnnouncementImportance(item) }
      })
    } catch {
      return []
    }
  }, [draft])
  const now = useAnnouncementClock(announcements)

  useEffect(() => {
    setIsEnabled(enabled)
  }, [enabled])

  const saveAnnouncements = () => {
    updateOption.mutate({ key: 'console_setting.announcements', value: draft })
  }

  const handleToggleEnabled = async (checked: boolean) => {
    try {
      await updateOption.mutateAsync({
        key: 'console_setting.announcements_enabled',
        value: checked,
      })
      setIsEnabled(checked)
      toast.success(t('Setting saved'))
    } catch {
      toast.error(t('Failed to update setting'))
    }
  }

  const handleAdd = () => {
    setEditingAnnouncement(null)
    form.reset({
      content: '',
      publishDate: new Date().toISOString(),
      expiresAt: undefined,
      pinned: true,
      importance: 1,
      extra: '',
    })
    setShowDialog(true)
  }

  const handleEdit = (announcement: Announcement) => {
    setEditingAnnouncement(announcement)
    form.reset({
      content: announcement.content,
      publishDate: announcement.publishDate,
      expiresAt: announcement.expiresAt,
      pinned: announcement.pinned ?? false,
      importance: announcement.importance,
      extra: announcement.extra || '',
    })
    setShowDialog(true)
  }

  const handleDelete = (announcement: Announcement) => {
    setEditingAnnouncement(announcement)
    setShowDeleteDialog(true)
  }

  const setAnnouncementFlag = (
    announcement: Announcement,
    flag: 'pinned' | 'withdrawn',
    checked: boolean
  ) => {
    const updated = announcements.map((item) =>
      item === announcement ? { ...item, [flag]: checked } : item
    )
    setDraft(JSON.stringify(updated))
  }

  const confirmDelete = () => {
    if (!editingAnnouncement) return
    const remaining = announcements.filter(
      (item) => item !== editingAnnouncement
    )
    setDraft(JSON.stringify(remaining))
    setShowDeleteDialog(false)
    setEditingAnnouncement(null)
  }

  const handleSubmitForm = (values: AnnouncementFormValues) => {
    if (editingAnnouncement) {
      const updated = announcements.map((item) =>
        item === editingAnnouncement ? { ...item, ...values } : item
      )
      setDraft(JSON.stringify(updated))
    } else {
      const newId = nanoid()
      setDraft(JSON.stringify([...announcements, { id: newId, ...values }]))
    }
    setShowDialog(false)
  }

  const sortedAnnouncements = useMemo(() => {
    return [...announcements].sort((a, b) => {
      return (
        new Date(b.publishDate).getTime() - new Date(a.publishDate).getTime()
      )
    })
  }, [announcements])

  return (
    <SettingsSection title={t('Announcements')}>
      <SettingsPageFormActions
        onSave={saveAnnouncements}
        isSaving={updateOption.isPending}
        isSaveDisabled={!hasChanges}
        saveLabel='Save'
      />
      <FormDirtyIndicator isDirty={hasChanges} />
      <fieldset className='min-w-0 space-y-4' disabled={updateOption.isPending}>
        <div className='flex flex-wrap items-center justify-between gap-2'>
          <Button type='button' onClick={handleAdd} size='sm'>
            <Plus className='mr-2 h-4 w-4' />
            {t('Add Announcement')}
          </Button>
          <SettingsSwitchField
            checked={isEnabled}
            onCheckedChange={handleToggleEnabled}
            label={t('Enabled')}
            className='py-0'
          />
        </div>

        <StaticDataTable
          data={sortedAnnouncements}
          getRowKey={(announcement, index) => announcement.id ?? index}
          emptyContent={t(
            'No announcements yet. Click "Add Announcement" to create one.'
          )}
          columns={[
            {
              id: 'content',
              header: t('Title'),
              cellClassName: 'max-w-xs truncate',
              cell: (announcement) => announcement.content,
            },
            {
              id: 'publish-date',
              header: t('Publish Date'),
              cell: (announcement) =>
                dayjs(announcement.publishDate).format(
                  ANNOUNCEMENT_DATE_FORMAT
                ),
            },
            {
              id: 'expires-at',
              header: t('Expiration time'),
              cell: (announcement) =>
                announcement.expiresAt
                  ? dayjs(announcement.expiresAt).format(
                      ANNOUNCEMENT_DATE_FORMAT
                    )
                  : t('Never'),
            },
            {
              id: 'importance',
              header: t('Importance'),
              cell: (announcement) => (
                <AnnouncementStars importance={announcement.importance} />
              ),
            },
            {
              id: 'extra',
              header: t('Content'),
              cellClassName: 'text-muted-foreground max-w-xs truncate',
              cell: (announcement) => {
                const text = getAnnouncementBodyText(announcement.extra ?? '')
                if (!text.trim()) return <span>-</span>
                return (
                  <Tooltip>
                    <TooltipTrigger
                      delay={0}
                      render={<span tabIndex={0} className='block truncate' />}
                    >
                      {text}
                    </TooltipTrigger>
                    <TooltipContent>
                      <span className='max-h-[min(40dvh,20rem)] overflow-y-auto overscroll-contain wrap-anywhere whitespace-pre-wrap'>
                        {text}
                      </span>
                    </TooltipContent>
                  </Tooltip>
                )
              },
            },
            {
              id: 'publication-settings',
              header: t('Publishing settings'),
              cell: (announcement) => {
                const expired = Boolean(
                  announcement.expiresAt &&
                  Date.parse(announcement.expiresAt) <= now
                )
                const scheduled = Date.parse(announcement.publishDate) > now
                return (
                  <div className='flex items-center gap-2'>
                    <label className='flex cursor-pointer items-center gap-1.5 text-xs whitespace-nowrap'>
                      <Switch
                        size='sm'
                        checked={announcement.pinned ?? false}
                        onCheckedChange={(pinned) =>
                          setAnnouncementFlag(announcement, 'pinned', pinned)
                        }
                        className='data-checked:bg-green-600 data-unchecked:bg-gray-400 dark:data-unchecked:bg-gray-600'
                      />
                      {t('Pop-up announcement')}
                    </label>
                    <label
                      className='flex items-center gap-1.5 text-xs whitespace-nowrap'
                      title={
                        expired
                          ? t('Change the expiration time to republish')
                          : undefined
                      }
                    >
                      <Switch
                        size='sm'
                        disabled={expired}
                        checked={!expired && !announcement.withdrawn}
                        onCheckedChange={(listed) =>
                          setAnnouncementFlag(
                            announcement,
                            'withdrawn',
                            !listed
                          )
                        }
                        className='data-checked:bg-green-600 data-unchecked:bg-gray-400 dark:data-unchecked:bg-gray-600'
                      />
                      {scheduled ? t('Schedule publication') : t('Publish')}
                    </label>
                  </div>
                )
              },
            },
            {
              id: 'actions',
              header: t('Actions'),
              className: 'w-px text-center',
              cell: (announcement) => (
                <div className='flex items-center justify-center gap-1'>
                  <Button
                    type='button'
                    variant='ghost'
                    size='sm'
                    onClick={() => handleEdit(announcement)}
                  >
                    {t('Edit')}
                  </Button>
                  <Button
                    type='button'
                    variant='ghost'
                    size='sm'
                    className='text-destructive hover:text-destructive'
                    onClick={() => handleDelete(announcement)}
                  >
                    {t('Delete')}
                  </Button>
                </div>
              ),
            },
          ]}
        />
      </fieldset>

      <Dialog
        open={showDialog}
        onOpenChange={setShowDialog}
        title={
          editingAnnouncement ? t('Edit Announcement') : t('Add Announcement')
        }
        description={t(
          'Create or update system announcements for the dashboard'
        )}
        contentClassName='max-w-2xl'
        contentHeight='auto'
        bodyClassName='space-y-4'
        footer={
          <>
            <Button
              type='button'
              variant='outline'
              onClick={() => setShowDialog(false)}
            >
              {t('Cancel')}
            </Button>
            <Button type='submit' form={ANNOUNCEMENT_FORM_ID}>
              {editingAnnouncement ? t('Update') : t('Add')}
            </Button>
          </>
        }
      >
        <Form {...form}>
          <form
            id={ANNOUNCEMENT_FORM_ID}
            onSubmit={form.handleSubmit(handleSubmitForm)}
            className='space-y-4'
          >
            <FormField
              control={form.control}
              name='content'
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('Title')}</FormLabel>
                  <FormControl>
                    <Textarea rows={4} {...field} />
                  </FormControl>
                  <FormMessage />
                </FormItem>
              )}
            />
            <FormField
              control={form.control}
              name='publishDate'
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('Publish Date')}</FormLabel>
                  <FormControl>
                    <DateTimePicker
                      value={field.value ? new Date(field.value) : undefined}
                      onChange={(date) =>
                        field.onChange(date ? date.toISOString() : '')
                      }
                      placeholder={t('Select publish date')}
                    />
                  </FormControl>
                  <FormDescription>
                    {t(
                      'Date and time when this announcement should be displayed'
                    )}
                  </FormDescription>
                  <FormMessage />
                </FormItem>
              )}
            />
            <FormField
              control={form.control}
              name='expiresAt'
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('Expiration time')}</FormLabel>
                  <FormControl>
                    <DateTimePicker
                      value={field.value ? new Date(field.value) : undefined}
                      onChange={(date) => field.onChange(date?.toISOString())}
                      placeholder={t('Never')}
                    />
                  </FormControl>
                  <div
                    role='group'
                    aria-label={t('Quick expiration options')}
                    className='flex flex-wrap gap-1.5'
                  >
                    {[1, 7, 30].map((days) => (
                      <Button
                        key={days}
                        type='button'
                        variant='outline'
                        size='sm'
                        onClick={() => {
                          const now = dayjs()
                          const publication = dayjs(
                            form.getValues('publishDate')
                          )
                          const start = publication.isAfter(now)
                            ? publication
                            : now
                          field.onChange(start.add(days, 'day').toISOString())
                        }}
                      >
                        {t('In {{days}} days', { days })}
                      </Button>
                    ))}
                  </div>
                  <FormMessage />
                </FormItem>
              )}
            />
            <FormField
              control={form.control}
              name='pinned'
              render={({ field }) => (
                <FormItem className='flex items-center gap-3'>
                  <FormLabel>{t('Pop-up announcement')}</FormLabel>
                  <FormControl>
                    <Switch
                      checked={field.value}
                      onCheckedChange={field.onChange}
                    />
                  </FormControl>
                </FormItem>
              )}
            />
            <FormField
              control={form.control}
              name='importance'
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('Importance')}</FormLabel>
                  <Select
                    items={importanceOptions}
                    onValueChange={field.onChange}
                    value={field.value}
                  >
                    <FormControl>
                      <SelectTrigger>
                        <SelectValue />
                      </SelectTrigger>
                    </FormControl>
                    <SelectContent alignItemWithTrigger={false}>
                      <SelectGroup>
                        {importanceOptions.map((option) => (
                          <SelectItem key={option.value} value={option.value}>
                            {option.label}
                          </SelectItem>
                        ))}
                      </SelectGroup>
                    </SelectContent>
                  </Select>
                  <FormMessage />
                </FormItem>
              )}
            />
            <FormField
              control={form.control}
              name='extra'
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('Content')}</FormLabel>
                  <FormControl>
                    <Textarea rows={8} {...field} />
                  </FormControl>
                  <FormDescription>
                    {t('Enter multiline text or HTML.')}
                  </FormDescription>
                  <FormMessage />
                </FormItem>
              )}
            />
          </form>
        </Form>
      </Dialog>

      <AlertDialog open={showDeleteDialog} onOpenChange={setShowDeleteDialog}>
        <AlertDialogContent>
          <AlertDialogHeader>
            <AlertDialogTitle>{t('Are you sure?')}</AlertDialogTitle>
            <AlertDialogDescription>
              {t('This announcement will be removed from the list.')}
            </AlertDialogDescription>
          </AlertDialogHeader>
          <AlertDialogFooter>
            <AlertDialogCancel>{t('Cancel')}</AlertDialogCancel>
            <AlertDialogAction variant='destructive' onClick={confirmDelete}>
              {t('Delete')}
            </AlertDialogAction>
          </AlertDialogFooter>
        </AlertDialogContent>
      </AlertDialog>
    </SettingsSection>
  )
}
