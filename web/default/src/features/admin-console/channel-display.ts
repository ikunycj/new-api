import i18next from 'i18next'

export function formatChannelDisplayName(
  channelName?: string | null,
  channelId?: number | null
): string {
  const name = channelName?.trim() ?? ''
  const id = Number(channelId)

  if (!Number.isInteger(id) || id <= 0) {
    return name || i18next.t('Channel not recorded')
  }

  const fallback = i18next.t('Channel #{{id}}', { id })
  if (!name || name === fallback || name === `channel-${id}`) {
    return fallback
  }

  const suffix = ` #${id}`
  return name.endsWith(suffix) ? name : `${name}${suffix}`
}
