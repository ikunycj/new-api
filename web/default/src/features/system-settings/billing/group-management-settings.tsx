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
import { useTranslation } from 'react-i18next'

import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs'

import { SettingsPageFrame } from '../components/settings-page'
import { GroupRatioForm } from '../models/group-ratio-form'
import { GroupTagManagementSection } from './group-tag-management-section'
import { RoutingStrategyManagementSection } from './routing-strategy-management-section'
import { UserGroupManagementSection } from './user-group-management-section'

export type GroupManagementTab =
  | 'pricing-groups'
  | 'user-groups'
  | 'group-tags'
  | 'routing-strategies'

type GroupManagementSettingsProps = {
  activeTab: GroupManagementTab
  onTabChange: (tab: GroupManagementTab) => void
}

export function GroupManagementSettings({
  activeTab,
  onTabChange,
}: GroupManagementSettingsProps) {
  const { t } = useTranslation()

  return (
    <SettingsPageFrame title={t('Group Management')} fixedContent>
      <Tabs
        value={activeTab}
        onValueChange={(value) => onTabChange(value as GroupManagementTab)}
        className='h-full min-h-0 gap-4'
      >
        <TabsList className='grid w-full max-w-xl grid-cols-4'>
          <TabsTrigger value='pricing-groups'>
            {t('Pricing groups')}
          </TabsTrigger>
          <TabsTrigger value='user-groups'>{t('User groups')}</TabsTrigger>
          <TabsTrigger value='group-tags'>{t('Group tags')}</TabsTrigger>
          <TabsTrigger value='routing-strategies'>
            {t('Routing strategies')}
          </TabsTrigger>
        </TabsList>
        <TabsContent value='pricing-groups' className='min-h-0 min-w-0'>
          <GroupRatioForm />
        </TabsContent>
        <TabsContent value='user-groups' className='min-h-0 min-w-0'>
          <UserGroupManagementSection />
        </TabsContent>
        <TabsContent value='group-tags' className='min-h-0 min-w-0'>
          <GroupTagManagementSection />
        </TabsContent>
        <TabsContent value='routing-strategies' className='min-h-0 min-w-0'>
          <RoutingStrategyManagementSection />
        </TabsContent>
      </Tabs>
    </SettingsPageFrame>
  )
}
