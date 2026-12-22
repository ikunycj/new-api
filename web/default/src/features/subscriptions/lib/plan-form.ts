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
import { z } from 'zod'

import { DEFAULT_CURRENCY_CONFIG } from '@/stores/system-config-store'

import {
  quotaLimitSchema,
  type SubscriptionPlan,
  type PlanPayload,
  type LimitOptions,
} from '../types'

export const MAX_PRICE_QUOTA = 9999 * DEFAULT_CURRENCY_CONFIG.quotaPerUnit

export function getPlanFormSchema(t: TFunction) {
  const quota = z
    .int(t('Enter a whole number of quota units'))
    .min(0, t('Quota cannot be negative'))
  return z.object({
    title: z.string().min(1, t('Please enter plan title')),
    subtitle: z.string().optional(),
    price_quota: quota.max(MAX_PRICE_QUOTA, t('Plan price exceeds the limit')),
    duration_unit: z.enum(['year', 'month', 'day', 'hour', 'custom']),
    duration_value: z.coerce.number().min(1),
    custom_seconds: z.coerce.number().min(0).optional(),
    quota_reset_period: z.enum([
      'never',
      'daily',
      'weekly',
      'monthly',
      'custom',
    ]),
    quota_reset_custom_seconds: z.coerce.number().min(0).optional(),
    enabled: z.boolean(),
    sort_order: z.coerce.number(),
    allow_balance_pay: z.boolean(),
    pricing_group_id: z.int().positive(t('Select a subscription group')),
    quota_limits: z.array(
      quotaLimitSchema
        .extend({
          quota_5h: quota,
          quota_7d: quota,
        })
        .refine((row) => row.quota_5h > 0 || row.quota_7d > 0, {
          message: t('Set a limit for at least one window or remove the item.'),
          path: ['quota_5h'],
        })
    ),
    quota_5h: quota,
    quota_7d: quota,
    max_purchase_per_user: z.coerce.number().min(0),
    total_amount: quota,
    stripe_price_id: z.string().optional(),
    creem_product_id: z.string().optional(),
    waffo_pancake_product_id: z.string().optional(),
  })
}

export type PlanFormValues = z.infer<ReturnType<typeof getPlanFormSchema>>

export const PLAN_FORM_DEFAULTS: PlanFormValues = {
  title: '',
  subtitle: '',
  price_quota: 0,
  duration_unit: 'month',
  duration_value: 1,
  custom_seconds: 0,
  quota_reset_period: 'never',
  quota_reset_custom_seconds: 0,
  enabled: true,
  sort_order: 0,
  allow_balance_pay: true,
  pricing_group_id: 0,
  quota_limits: [],
  quota_5h: 0,
  quota_7d: 0,
  max_purchase_per_user: 0,
  total_amount: 0,
  stripe_price_id: '',
  creem_product_id: '',
  waffo_pancake_product_id: '',
}

export function planToFormValues(plan: SubscriptionPlan): PlanFormValues {
  return {
    title: plan.title || '',
    subtitle: plan.subtitle || '',
    price_quota: plan.price_quota,
    duration_unit: plan.duration_unit || 'month',
    duration_value: Number(plan.duration_value || 1),
    custom_seconds: Number(plan.custom_seconds || 0),
    quota_reset_period: plan.quota_reset_period || 'never',
    quota_reset_custom_seconds: Number(plan.quota_reset_custom_seconds || 0),
    enabled: plan.enabled !== false,
    sort_order: Number(plan.sort_order || 0),
    allow_balance_pay: plan.allow_balance_pay !== false,
    pricing_group_id: plan.pricing_group_id ?? 0,
    quota_limits: plan.quota_limits ?? [],
    quota_5h: plan.quota_5h,
    quota_7d: plan.quota_7d,
    max_purchase_per_user: Number(plan.max_purchase_per_user || 0),
    total_amount: plan.total_amount,
    stripe_price_id: plan.stripe_price_id || '',
    creem_product_id: plan.creem_product_id || '',
    waffo_pancake_product_id: plan.waffo_pancake_product_id || '',
  }
}

export function formValuesToPlanPayload(values: PlanFormValues): PlanPayload {
  return {
    plan: {
      ...values,
      quota_limits: values.quota_limits.map(
        ({ scope, target, quota_5h, quota_7d }) => ({
          scope,
          target,
          quota_5h,
          quota_7d,
        })
      ),
      duration_value: Number(values.duration_value || 0),
      custom_seconds: Number(values.custom_seconds || 0),
      quota_reset_period: values.quota_reset_period || 'never',
      quota_reset_custom_seconds:
        values.quota_reset_period === 'custom'
          ? Number(values.quota_reset_custom_seconds || 0)
          : 0,
      sort_order: Number(values.sort_order || 0),
      max_purchase_per_user: Number(values.max_purchase_per_user || 0),
    },
  }
}

export function groupLimitChoices(options: LimitOptions, groupId: number) {
  const models = options.models.filter((model) => model.group_id === groupId)
  const vendors = new Set(models.map((model) => model.vendor_id))
  return {
    vendor: options.vendors
      .filter((vendor) => vendors.has(vendor.id))
      .map((vendor) => ({ value: String(vendor.id), label: vendor.name })),
    model: models.map((model) => ({ value: model.name, label: model.name })),
  }
}
