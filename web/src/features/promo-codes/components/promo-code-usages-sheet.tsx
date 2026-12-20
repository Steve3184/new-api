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
import { useQuery } from '@tanstack/react-query'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'

import { sideDrawerContentClassName } from '@/components/drawer-layout'
import { StatusBadge } from '@/components/status-badge'
import { Button } from '@/components/ui/button'
import {
  Sheet,
  SheetContent,
  SheetDescription,
  SheetHeader,
  SheetTitle,
} from '@/components/ui/sheet'
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from '@/components/ui/table'
import { toIntlLocale } from '@/i18n/languages'
import { formatNumber, formatQuota, formatTimestamp } from '@/lib/format'
import { requireServerSuccess } from '@/lib/server-error-message'

import { getPromoCodeUsages } from '../api'
import type { PromoCode, PromoCodeUsage } from '../types'

const PAGE_SIZE = 20

function UsageStatus(props: { usage: PromoCodeUsage }) {
  const { t } = useTranslation()
  if (props.usage.status === 'used') {
    return <StatusBadge label={t('Used')} variant='success' copyable={false} />
  }
  if (props.usage.status === 'released') {
    return (
      <StatusBadge label={t('Released')} variant='neutral' copyable={false} />
    )
  }
  return <StatusBadge label={t('Reserved')} variant='info' copyable={false} />
}

/** The orders placed with a promo code, with totals of what it gave. */
export function PromoCodeUsagesSheet(props: {
  promo: PromoCode | null
  open: boolean
  onOpenChange: (open: boolean) => void
}) {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  const [page, setPage] = useState(1)
  const promoId = props.promo?.id
  const { data, isLoading } = useQuery({
    queryKey: ['promo-code-usages', promoId, page],
    queryFn: async () => {
      const response = requireServerSuccess(
        await getPromoCodeUsages(promoId ?? 0, page, PAGE_SIZE)
      )
      return response.data
    },
    enabled: props.open && !!promoId,
  })
  const total = data?.total ?? 0
  const pages = Math.max(1, Math.ceil(total / PAGE_SIZE))

  return (
    <Sheet
      open={props.open}
      onOpenChange={(open) => {
        if (!open) setPage(1)
        props.onOpenChange(open)
      }}
    >
      <SheetContent className={sideDrawerContentClassName('sm:max-w-[760px]')}>
        <SheetHeader>
          <SheetTitle>
            {t('Usage records')} · {props.promo?.code}
          </SheetTitle>
          <SheetDescription>
            {t('Orders placed with this promo code.')}
          </SheetDescription>
        </SheetHeader>
        <div className='space-y-4 overflow-y-auto px-4 pb-4'>
          {data?.summary && (
            <dl className='grid grid-cols-2 gap-3 sm:grid-cols-4'>
              {[
                [
                  t('Paid orders'),
                  formatNumber(data.summary.used_count, locale),
                ],
                [
                  t('Unpaid holds'),
                  formatNumber(data.summary.reserved_count, locale),
                ],
                [t('Discount given'), formatQuota(data.summary.discount_quota)],
                [
                  t('Bonus credited'),
                  formatQuota(data.summary.credited_bonus_quota),
                ],
              ].map(([label, value]) => (
                <div key={label} className='rounded-md border p-3'>
                  <dt className='text-muted-foreground text-xs'>{label}</dt>
                  <dd className='text-sm font-semibold tabular-nums'>
                    {value}
                  </dd>
                </div>
              ))}
            </dl>
          )}
          <Table>
            <TableHeader>
              <TableRow>
                <TableHead>{t('User ID')}</TableHead>
                <TableHead>{t('Order Number')}</TableHead>
                <TableHead>{t('Payment')}</TableHead>
                <TableHead>{t('Benefit')}</TableHead>
                <TableHead>{t('Status')}</TableHead>
                <TableHead>{t('Created At')}</TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {(data?.items ?? []).map((usage) => (
                <TableRow key={usage.id}>
                  <TableCell>{usage.user_id}</TableCell>
                  <TableCell className='max-w-40 truncate font-mono text-xs'>
                    {usage.trade_no}
                  </TableCell>
                  <TableCell className='tabular-nums'>
                    {formatNumber(usage.payable_money, locale)} {usage.currency}
                  </TableCell>
                  <TableCell>
                    {usage.mode === 'discount'
                      ? `-${formatQuota(usage.discount_quota)}`
                      : `+${formatQuota(usage.credited_bonus_quota || usage.estimated_bonus_quota)}`}
                  </TableCell>
                  <TableCell>
                    <UsageStatus usage={usage} />
                  </TableCell>
                  <TableCell className='text-xs tabular-nums'>
                    {formatTimestamp(usage.created_at)}
                  </TableCell>
                </TableRow>
              ))}
              {!isLoading && (data?.items ?? []).length === 0 && (
                <TableRow>
                  <TableCell
                    colSpan={6}
                    className='text-muted-foreground text-center'
                  >
                    {t('No orders have used this promo code yet.')}
                  </TableCell>
                </TableRow>
              )}
            </TableBody>
          </Table>
          {pages > 1 && (
            <div className='flex items-center justify-end gap-2 text-sm'>
              <Button
                variant='outline'
                size='sm'
                disabled={page <= 1}
                onClick={() => setPage((value) => value - 1)}
              >
                {t('Previous')}
              </Button>
              <span className='tabular-nums'>
                {page} / {pages}
              </span>
              <Button
                variant='outline'
                size='sm'
                disabled={page >= pages}
                onClick={() => setPage((value) => value + 1)}
              >
                {t('Next')}
              </Button>
            </div>
          )}
        </div>
      </SheetContent>
    </Sheet>
  )
}
