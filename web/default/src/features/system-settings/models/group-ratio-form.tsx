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
import { memo, useCallback, useState } from 'react'
import { useFormState, useWatch, type UseFormReturn } from 'react-hook-form'
import { useTranslation } from 'react-i18next'

import { Button } from '@/components/ui/button'
import { Form } from '@/components/ui/form'

import { SettingsPageActionsPortal } from '../components/settings-page-context'
import { GroupRatioVisualEditor } from './group-ratio-visual-editor'

type GroupFormValues = {
  GroupRatio: string
  PricingGroupType: string
  PricingGroupLogoType: string
  PricingGroupEnabled: string
  PricingGroupDisplayName: string
  PricingGroupRemark: string
  PricingGroupModelAllowlist: string
  PricingGroupOrder: string
  PricingGroupRetryPolicy: string
  PricingGroupRoutingStrategy: string
}

type GroupRatioFormProps = {
  form: UseFormReturn<GroupFormValues>
  savedGroupRatio: string
  onSave: (values: GroupFormValues) => Promise<string | undefined>
}

export const GroupRatioForm = memo(function GroupRatioForm({
  form,
  savedGroupRatio,
  onSave,
}: GroupRatioFormProps) {
  const { t } = useTranslation()
  const [isEditorValid, setIsEditorValid] = useState(true)
  const [saveError, setSaveError] = useState<string>()
  const [
    groupRatio,
    pricingGroupType,
    pricingGroupLogoType,
    pricingGroupEnabled,
    pricingGroupDisplayName,
    pricingGroupRemark,
    pricingGroupModelAllowlist,
    pricingGroupOrder,
    pricingGroupRetryPolicy,
    pricingGroupRoutingStrategy,
  ] = useWatch({
    control: form.control,
    name: [
      'GroupRatio',
      'PricingGroupType',
      'PricingGroupLogoType',
      'PricingGroupEnabled',
      'PricingGroupDisplayName',
      'PricingGroupRemark',
      'PricingGroupModelAllowlist',
      'PricingGroupOrder',
      'PricingGroupRetryPolicy',
      'PricingGroupRoutingStrategy',
    ],
  })
  const { isSubmitting, isValid } = useFormState({ control: form.control })
  const isSaveDisabled = isSubmitting || !isEditorValid || !isValid

  const submit = useCallback(
    (onSaved?: () => void) => {
      void form.handleSubmit(async (values) => {
        setSaveError(undefined)
        const error = await onSave(values)
        setSaveError(error)
        if (!error) onSaved?.()
      })()
    },
    [form, onSave]
  )

  const handleFieldChange = useCallback(
    (field: keyof GroupFormValues, value: string) => {
      form.setValue(field, value, {
        shouldValidate: true,
        shouldDirty: true,
      })
    },
    [form]
  )

  return (
    <Form {...form}>
      <SettingsPageActionsPortal>
        <Button
          type='button'
          size='sm'
          onClick={() => submit()}
          disabled={isSaveDisabled}
        >
          {isSubmitting ? t('Saving...') : t('Save')}
        </Button>
      </SettingsPageActionsPortal>
      <GroupRatioVisualEditor
        groupRatio={groupRatio}
        pricingGroupType={pricingGroupType}
        pricingGroupLogoType={pricingGroupLogoType}
        pricingGroupEnabled={pricingGroupEnabled}
        pricingGroupDisplayName={pricingGroupDisplayName}
        pricingGroupRemark={pricingGroupRemark}
        pricingGroupModelAllowlist={pricingGroupModelAllowlist}
        pricingGroupOrder={pricingGroupOrder}
        pricingGroupRetryPolicy={pricingGroupRetryPolicy}
        pricingGroupRoutingStrategy={pricingGroupRoutingStrategy}
        savedGroupRatio={savedGroupRatio}
        isSaving={isSubmitting}
        isSaveDisabled={isSaveDisabled}
        saveError={saveError}
        onSave={submit}
        onValidationChange={setIsEditorValid}
        onChange={(field, value) =>
          handleFieldChange(field as keyof GroupFormValues, value)
        }
      />
    </Form>
  )
})
