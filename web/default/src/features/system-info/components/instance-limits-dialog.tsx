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
import { useMutation } from '@tanstack/react-query'
import { Loader2, Save } from 'lucide-react'
import { useForm } from 'react-hook-form'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { Button } from '@/components/ui/button'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { handleServerError } from '@/lib/handle-server-error'

import { updateSystemInstanceLimits } from '../api'
import {
  instanceLimitsSchema,
  type SystemInstanceLimits,
} from '../lib/instance-limits'
import type { SystemInstance } from '../types'

type InstanceLimitsDialogProps = {
  instance: SystemInstance
  onClose: () => void
  onSaved: () => Promise<void>
}

export function InstanceLimitsDialog({
  instance,
  onClose,
  onSaved,
}: InstanceLimitsDialogProps) {
  const { t } = useTranslation()
  const {
    register,
    handleSubmit,
    formState: { errors },
  } = useForm<SystemInstanceLimits>({
    resolver: zodResolver(instanceLimitsSchema),
    defaultValues: instance.limits,
  })
  const save = useMutation({
    mutationFn: (limits: SystemInstanceLimits) =>
      updateSystemInstanceLimits(instance.node_name, limits),
    onSuccess: async (res) => {
      if (!res.success) {
        toast.error(res.message || t('Save failed'))
        return
      }
      toast.success(t('Saved successfully'))
      await onSaved()
      onClose()
    },
    onError: handleServerError,
  })
  const fields = [
    { name: 'upload_mbps', label: t('Upload bandwidth'), unit: 'Mbps' },
    { name: 'download_mbps', label: t('Download bandwidth'), unit: 'Mbps' },
    { name: 'traffic_gb', label: t('Total traffic quota'), unit: 'GB' },
  ] as const

  return (
    <Dialog
      open
      onOpenChange={(open) => {
        if (!open && !save.isPending) onClose()
      }}
    >
      <DialogContent showCloseButton={!save.isPending}>
        <DialogHeader>
          <DialogTitle>{t('Edit instance')}</DialogTitle>
          <DialogDescription className='break-all'>
            {instance.node_name}
          </DialogDescription>
        </DialogHeader>
        <form
          className='grid gap-4'
          onSubmit={handleSubmit((values) => save.mutate(values))}
        >
          {fields.map(({ name, label, unit }) => (
            <div key={name} className='grid gap-2'>
              <Label htmlFor={name}>{label}</Label>
              <div className='relative'>
                <Input
                  id={name}
                  type='number'
                  step='any'
                  inputMode='decimal'
                  className='pr-16'
                  placeholder={t('Not set')}
                  disabled={save.isPending}
                  aria-invalid={!!errors[name]}
                  aria-describedby={errors[name] ? `${name}-error` : undefined}
                  {...register(name, {
                    setValueAs: (value) =>
                      value === '' || value === null ? null : Number(value),
                  })}
                />
                <span className='text-muted-foreground pointer-events-none absolute inset-y-0 right-3 flex items-center text-xs'>
                  {unit}
                </span>
              </div>
              {errors[name] && (
                <p
                  id={`${name}-error`}
                  role='alert'
                  className='text-destructive text-xs'
                >
                  {t('Enter a positive number')}
                </p>
              )}
            </div>
          ))}
          <DialogFooter>
            <Button
              type='button'
              variant='outline'
              onClick={onClose}
              disabled={save.isPending}
            >
              {t('Cancel')}
            </Button>
            <Button type='submit' disabled={save.isPending}>
              {save.isPending ? (
                <Loader2 className='animate-spin' aria-hidden='true' />
              ) : (
                <Save aria-hidden='true' />
              )}
              {save.isPending ? t('Saving...') : t('Save')}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  )
}
