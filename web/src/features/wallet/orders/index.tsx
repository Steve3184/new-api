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
import { getRouteApi, useNavigate } from '@tanstack/react-router'
import { ArrowLeft } from 'lucide-react'
import { useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'

import { SectionPageLayout } from '@/components/layout'
import { Button } from '@/components/ui/button'
import { useIsAdmin } from '@/hooks/use-admin'

import { OrdersTable } from './orders-table'
import { RevenueOverviewPanel } from './revenue-overview/revenue-overview-panel'
import { useRevenueOverviewOpen } from './revenue-overview/use-revenue-overview-open'

const route = getRouteApi('/_authenticated/wallet/orders')

export function WalletOrders() {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const navigateOrders = route.useNavigate()
  const isAdmin = useIsAdmin()
  const [overviewOpen, setOverviewOpen] = useRevenueOverviewOpen()
  const tableRef = useRef<HTMLDivElement>(null)
  // While the overview is open the whole page scrolls, so neither the charts
  // nor the table have to share a fixed height; closed, the table fills the
  // page as before.
  const overviewExpanded = isAdmin && overviewOpen

  // The table reads its search box from the URL when it mounts, so it is
  // remounted after the URL names the chosen user.
  const [tableVersion, setTableVersion] = useState(0)

  const showUserOrders = async (userId: number) => {
    await navigateOrders({
      search: (prev) => ({ ...prev, filter: String(userId), page: undefined }),
    })
    setTableVersion((version) => version + 1)
    tableRef.current?.scrollIntoView?.({ behavior: 'smooth', block: 'start' })
  }

  let content = <OrdersTable />
  if (isAdmin) {
    content = (
      <div
        className={
          overviewExpanded
            ? 'flex flex-col gap-3'
            : 'flex h-full min-h-0 flex-col gap-3'
        }
      >
        <RevenueOverviewPanel
          open={overviewOpen}
          onOpenChange={setOverviewOpen}
          onSelectUser={(userId) => void showUserOrders(userId)}
        />
        <div
          ref={tableRef}
          className={
            overviewExpanded ? undefined : 'flex min-h-0 flex-1 flex-col'
          }
        >
          <OrdersTable key={tableVersion} fixedHeight={!overviewExpanded} />
        </div>
      </div>
    )
  }

  return (
    <SectionPageLayout fixedContent={!overviewExpanded}>
      <SectionPageLayout.Breadcrumb>
        <Button
          variant='ghost'
          size='sm'
          className='-ml-2'
          onClick={() => void navigate({ to: '/wallet' })}
        >
          <ArrowLeft aria-hidden='true' />
          {t('Back to Wallet')}
        </Button>
      </SectionPageLayout.Breadcrumb>
      <SectionPageLayout.Title>{t('Billing History')}</SectionPageLayout.Title>
      <SectionPageLayout.Content>{content}</SectionPageLayout.Content>
    </SectionPageLayout>
  )
}
