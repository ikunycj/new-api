import { api } from '@/lib/api'

export const CONTENT_TRANSLATION_LOCALES = [
  { value: 'zh-CN', label: '简体中文' },
  { value: 'zh-TW', label: '繁體中文' },
  { value: 'en', label: 'English' },
  { value: 'fr', label: 'Français' },
  { value: 'ru', label: 'Русский' },
  { value: 'ja', label: '日本語' },
  { value: 'vi', label: 'Tiếng Việt' },
] as const

export type ContentLocale = (typeof CONTENT_TRANSLATION_LOCALES)[number]['value']

export type TranslationVersion = {
  value: string
  method: string
  status: 'synced' | 'stale' | 'review'
  source_hash: string
}

export type TranslationItem = {
  resource_type: string
  resource_id: string
  field: string
  label: string
  value: string
  source_locale: string
  locale: string
  status: 'unassigned' | 'source' | 'missing' | 'synced' | 'stale' | 'review'
  revision: string
  translations: Record<string, TranslationVersion>
}

export type TranslationList = {
  items: TranslationItem[]
  total: number
  counts: Record<string, number>
}

export type TranslationChange = {
  action: 'save' | 'delete'
  value?: string
  method?: 'manual' | 'ai_accepted'
}

export async function getContentTranslations(locale: ContentLocale) {
  const response = await api.get<{ success: boolean; data: TranslationList }>(
    '/api/option/content-translations',
    { params: { locale } }
  )
  return response.data.data
}

export async function saveContentTranslations(input: {
  item: TranslationItem
  sourceLocale: ContentLocale
  changes: Record<string, TranslationChange>
}) {
  const response = await api.put(
    `/api/option/pricing-groups/${input.item.resource_id}/translations/${input.item.field}`,
    {
      source_locale: input.sourceLocale,
      revision: input.item.revision,
      translation_changes: input.changes,
    }
  )
  return response.data
}
