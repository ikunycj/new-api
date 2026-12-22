import { useTranslation } from 'react-i18next'

import { InviteActivityList } from '@/components/invite-info-cell'
import { SectionPageLayout } from '@/components/layout'

export function InvitedUsers({ userId }: { userId: number }) {
  const { t } = useTranslation()
  return (
    <SectionPageLayout fixedContent>
      <SectionPageLayout.Title>
        {t('Invitation details')}
      </SectionPageLayout.Title>
      <SectionPageLayout.Content>
        <InviteActivityList scope='agent' userId={userId} />
      </SectionPageLayout.Content>
    </SectionPageLayout>
  )
}
