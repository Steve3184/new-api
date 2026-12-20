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
import { getRouteApi } from '@tanstack/react-router'
import { useTranslation } from 'react-i18next'

import { SectionPageLayout } from '@/components/layout'
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs'
import {
  PromoCodesPrimaryButtons,
  PromoCodesProvider,
} from '@/features/promo-codes/components/promo-codes-provider'
import { PromoCodesTab } from '@/features/promo-codes/components/promo-codes-tab'

import { RedemptionsDialogs } from './components/redemptions-dialogs'
import { RedemptionsPrimaryButtons } from './components/redemptions-primary-buttons'
import { RedemptionsProvider } from './components/redemptions-provider'
import { RedemptionsTable } from './components/redemptions-table'

const route = getRouteApi('/_authenticated/redemption-codes/')

/**
 * Redemption codes (credited at once) and promo codes (applied at checkout)
 * share one page: each tab keeps its own table and dialogs.
 */
export function Redemptions() {
  const { t } = useTranslation()
  const search = route.useSearch()
  const navigate = route.useNavigate()
  const tab = search.tab === 'promo' ? 'promo' : 'redemption'
  return (
    <RedemptionsProvider>
      <PromoCodesProvider>
        <SectionPageLayout fixedContent>
          <SectionPageLayout.Title>
            {t('Redemption & Promo Codes')}
          </SectionPageLayout.Title>
          <SectionPageLayout.Actions>
            {tab === 'promo' ? (
              <PromoCodesPrimaryButtons />
            ) : (
              <RedemptionsPrimaryButtons />
            )}
          </SectionPageLayout.Actions>
          <SectionPageLayout.Content>
            <Tabs
              value={tab}
              onValueChange={(value) =>
                void navigate({
                  search: (previous) => ({
                    ...previous,
                    tab: value === 'promo' ? 'promo' : undefined,
                  }),
                })
              }
              className='flex h-full min-h-0 flex-col gap-4'
            >
              <div className='shrink-0 border-b'>
                <TabsList
                  variant='line'
                  className='justify-start gap-4 group-data-horizontal/tabs:h-10'
                >
                  <TabsTrigger value='redemption'>
                    {t('Redemption Codes')}
                  </TabsTrigger>
                  <TabsTrigger value='promo'>{t('Promo Codes')}</TabsTrigger>
                </TabsList>
              </div>
              <TabsContent value='redemption' className='min-h-0 flex-1'>
                <RedemptionsTable />
              </TabsContent>
              <TabsContent value='promo' className='min-h-0 flex-1'>
                <PromoCodesTab />
              </TabsContent>
            </Tabs>
          </SectionPageLayout.Content>
        </SectionPageLayout>

        <RedemptionsDialogs />
      </PromoCodesProvider>
    </RedemptionsProvider>
  )
}
