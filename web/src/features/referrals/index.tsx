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
import { useState } from 'react'
import { useTranslation } from 'react-i18next'

import { SectionPageLayout } from '@/components/layout'
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs'

import { InviteRewardsPanel } from './invite-rewards-panel'
import { ReferralHoldsPanel } from './referral-holds-panel'
import { ReferralRewardsPanel } from './rewards-panel'

export function Referrals() {
  const { t } = useTranslation()
  const [tab, setTab] = useState('rebates')
  return (
    <SectionPageLayout fixedContent>
      <SectionPageLayout.Title>
        {t('Referral management')}
      </SectionPageLayout.Title>
      <SectionPageLayout.Content>
        <Tabs
          value={tab}
          onValueChange={setTab}
          className='flex h-full min-h-0 flex-col gap-4'
        >
          <div className='shrink-0 border-b'>
            <TabsList
              variant='line'
              className='justify-start gap-4 group-data-horizontal/tabs:h-10'
            >
              <TabsTrigger value='rebates'>{t('Top-up rebates')}</TabsTrigger>
              <TabsTrigger value='invites'>{t('Invite bonuses')}</TabsTrigger>
              <TabsTrigger value='holds'>{t('Held inviters')}</TabsTrigger>
            </TabsList>
          </div>
          <TabsContent value='rebates' className='min-h-0 flex-1'>
            <ReferralRewardsPanel admin />
          </TabsContent>
          <TabsContent value='invites' className='min-h-0 flex-1'>
            <InviteRewardsPanel admin />
          </TabsContent>
          <TabsContent value='holds' className='min-h-0 flex-1'>
            <ReferralHoldsPanel />
          </TabsContent>
        </Tabs>
      </SectionPageLayout.Content>
    </SectionPageLayout>
  )
}
