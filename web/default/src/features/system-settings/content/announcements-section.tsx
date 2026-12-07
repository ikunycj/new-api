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
import { Plus } from 'lucide-react'
import { nanoid } from 'nanoid'
import { useEffect, useMemo, useState } from 'react'
import { useForm } from 'react-hook-form'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import * as z from 'zod'

import { StaticDataTable } from '@/components/data-table/static/static-data-table'
import { StaticRowActions } from '@/components/data-table/static/static-row-actions'
import { DateTimePicker } from '@/components/datetime-picker'
import { Dialog } from '@/components/dialog'
import { StatusBadge } from '@/components/status-badge'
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
import { Input } from '@/components/ui/input'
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
import { useAnnouncementClock } from '@/hooks/use-announcement-clock'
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
  silent?: boolean
  content: string
  publishDate: string
  type: 'default' | 'ongoing' | 'success' | 'warning' | 'error'
  extra?: string
}

type AnnouncementsSectionProps = {
  enabled: boolean
  data: string
}

const announcementSchema = z
  .object({
    content: z.string().min(1, '请输入标题').max(500, '标题最多 500 个字符'),
    publishDate: z.string().min(1, 'Publish date is required'),
    expiresAt: z.string().optional(),
    silent: z.boolean(),
    type: z.enum(['default', 'ongoing', 'success', 'warning', 'error']),
    extra: z.string().max(100, '内容最多 100 个字符').optional(),
  })
  .refine(
    (item) =>
      !item.expiresAt ||
      Date.parse(item.expiresAt) > Date.parse(item.publishDate),
    {
      path: ['expiresAt'],
      message: '下架时间必须晚于发布时间',
    }
  )

type AnnouncementFormValues = z.infer<typeof announcementSchema>

const ANNOUNCEMENT_FORM_ID = 'announcement-form'

const typeOptions = [
  {
    value: 'default',
    label: 'Default',
    color: 'bg-gray-500',
    badgeVariant: 'neutral' as const,
  },
  {
    value: 'ongoing',
    label: 'In Progress',
    color: 'bg-blue-500',
    badgeVariant: 'info' as const,
  },
  {
    value: 'success',
    label: 'Success',
    color: 'bg-green-500',
    badgeVariant: 'success' as const,
  },
  {
    value: 'warning',
    label: 'Warning',
    color: 'bg-orange-500',
    badgeVariant: 'warning' as const,
  },
  {
    value: 'error',
    label: 'Error',
    color: 'bg-red-500',
    badgeVariant: 'danger' as const,
  },
]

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
      silent: false,
      type: 'default',
      extra: '',
    },
  })

  const announcements = useMemo<Announcement[]>(() => {
    try {
      const parsed = JSON.parse(draft || '[]')
      if (!Array.isArray(parsed)) return []
      return parsed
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
      silent: false,
      type: 'default',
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
      silent: announcement.silent ?? false,
      type: announcement.type,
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

  const getRelativeTime = (date: string) => {
    const now = new Date()
    const past = new Date(date)
    const diffMs = now.getTime() - past.getTime()
    const diffMins = Math.floor(diffMs / 60000)
    const diffHours = Math.floor(diffMins / 60)
    const diffDays = Math.floor(diffHours / 24)

    if (diffMins < 60) return `${diffMins}m ago`
    if (diffHours < 24) return `${diffHours}h ago`
    return `${diffDays}d ago`
  }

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
              cell: (announcement) => (
                <div className='flex flex-col gap-1'>
                  <span className='text-sm font-medium'>
                    {getRelativeTime(announcement.publishDate)}
                  </span>
                  <span className='text-muted-foreground text-xs'>
                    {dayjs(announcement.publishDate).format(
                      'YYYY-MM-DD HH:mm:ss'
                    )}
                  </span>
                </div>
              ),
            },
            {
              id: 'expires-at',
              header: '下架时间',
              cell: (announcement) =>
                announcement.expiresAt
                  ? dayjs(announcement.expiresAt).format('YYYY-MM-DD HH:mm')
                  : '永久',
            },
            {
              id: 'type',
              header: t('Type'),
              cell: (announcement) => {
                const option = typeOptions.find(
                  (item) => item.value === announcement.type
                )
                return (
                  <StatusBadge
                    label={option && t(option.label)}
                    variant={option?.badgeVariant ?? 'neutral'}
                    copyable={false}
                  />
                )
              },
            },
            {
              id: 'extra',
              header: t('Content'),
              cellClassName: 'text-muted-foreground max-w-xs truncate',
              cell: (announcement) => announcement.extra || '-',
            },
            {
              id: 'actions',
              header: t('Actions'),
              cell: (announcement) => {
                const expired = Boolean(
                  announcement.expiresAt &&
                  Date.parse(announcement.expiresAt) <= now
                )
                const scheduled = Date.parse(announcement.publishDate) > now
                return (
                  <div className='flex items-center justify-end gap-2'>
                    <label className='flex cursor-pointer items-center gap-1.5 text-xs whitespace-nowrap'>
                      <Switch
                        size='sm'
                        checked={announcement.pinned ?? false}
                        onCheckedChange={(pinned) =>
                          setAnnouncementFlag(announcement, 'pinned', pinned)
                        }
                        className='data-checked:bg-green-600 data-unchecked:bg-gray-400 dark:data-unchecked:bg-gray-600'
                      />
                      钉住
                    </label>
                    <label
                      className='flex items-center gap-1.5 text-xs whitespace-nowrap'
                      title={expired ? '修改下架时间后可重新上架' : undefined}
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
                      {scheduled ? '定时上架' : '上架'}
                    </label>
                    <StaticRowActions
                      editLabel={t('Edit')}
                      deleteLabel={t('Delete')}
                      menuLabel={t('Open menu')}
                      onEdit={() => handleEdit(announcement)}
                      onDelete={() => handleDelete(announcement)}
                    />
                  </div>
                )
              },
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
                  <FormDescription>
                    {t('Maximum 500 characters. Supports Markdown and HTML.')}
                  </FormDescription>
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
                  <FormLabel>下架时间</FormLabel>
                  <FormControl>
                    <DateTimePicker
                      value={field.value ? new Date(field.value) : undefined}
                      onChange={(date) => field.onChange(date?.toISOString())}
                      placeholder='永久'
                    />
                  </FormControl>
                  <FormMessage />
                </FormItem>
              )}
            />
            <FormField
              control={form.control}
              name='silent'
              render={({ field }) => (
                <FormItem className='flex items-center gap-3'>
                  <FormLabel>静默通知</FormLabel>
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
              name='type'
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('Type')}</FormLabel>
                  <Select
                    items={typeOptions.map((option) => ({
                      value: option.value,
                      label: (
                        <div className='flex items-center gap-2'>
                          <div
                            className={`h-3 w-3 rounded-full ${option.color}`}
                          />
                          {t(option.label)}
                        </div>
                      ),
                    }))}
                    onValueChange={field.onChange}
                    value={field.value}
                  >
                    <FormControl>
                      <SelectTrigger>
                        <SelectValue
                          placeholder={t('Select announcement type')}
                        />
                      </SelectTrigger>
                    </FormControl>
                    <SelectContent alignItemWithTrigger={false}>
                      <SelectGroup>
                        {typeOptions.map((option) => (
                          <SelectItem key={option.value} value={option.value}>
                            <div className='flex items-center gap-2'>
                              <div
                                className={`h-3 w-3 rounded-full ${option.color}`}
                              />
                              {t(option.label)}
                            </div>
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
                    <Input {...field} />
                  </FormControl>
                  <FormDescription>
                    {t('Optional, up to 100 characters.')}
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
