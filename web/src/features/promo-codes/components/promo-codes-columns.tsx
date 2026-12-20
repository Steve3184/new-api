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
import type { ColumnDef } from '@tanstack/react-table'
import { useTranslation } from 'react-i18next'

import { CopyButton } from '@/components/copy-button'
import { StatusBadge } from '@/components/status-badge'
import { TableId } from '@/components/table-id'
import { Progress } from '@/components/ui/progress'
import { formatPromoTerms } from '@/features/wallet/lib/promo'
import { formatQuota, formatTimestampToDate } from '@/lib/format'

import { getPromoDisplayStatus } from '../lib/promo-form'
import type { PromoCode, PromoDisplayStatus } from '../types'
import { PromoRowActions } from './promo-code-row-actions'

const STATUS_VARIANTS: Record<
  PromoDisplayStatus,
  'success' | 'neutral' | 'warning' | 'info'
> = {
  enabled: 'success',
  disabled: 'neutral',
  not_started: 'info',
  expired: 'warning',
  exhausted: 'warning',
}

export function usePromoStatusLabels(): Record<PromoDisplayStatus, string> {
  const { t } = useTranslation()
  return {
    enabled: t('Enabled'),
    disabled: t('Disabled'),
    not_started: t('Not started'),
    expired: t('Expired'),
    exhausted: t('Used up'),
  }
}

function formatValidity(promo: PromoCode, t: (key: string) => string) {
  if (!promo.starts_at && !promo.ends_at) return t('Always')
  const start = promo.starts_at ? formatTimestampToDate(promo.starts_at) : '…'
  const end = promo.ends_at ? formatTimestampToDate(promo.ends_at) : '…'
  return `${start} → ${end}`
}

export function usePromoCodesColumns(): ColumnDef<PromoCode>[] {
  const { t } = useTranslation()
  const statusLabels = usePromoStatusLabels()
  return [
    {
      accessorKey: 'id',
      header: t('ID'),
      meta: { mobileHidden: true },
      cell: ({ row }) => (
        <TableId value={row.original.id} className='w-[60px]' />
      ),
      size: 70,
    },
    {
      accessorKey: 'code',
      header: t('Promo code'),
      meta: { mobileTitle: true },
      cell: ({ row }) => (
        <span className='flex items-center gap-1'>
          <span className='font-mono font-semibold'>{row.original.code}</span>
          <CopyButton
            value={row.original.code}
            size='icon'
            className='h-6 w-6'
            tooltip={t('Copy')}
          />
        </span>
      ),
      size: 170,
    },
    {
      accessorKey: 'name',
      header: t('Name'),
      cell: ({ row }) => row.original.name || '—',
      size: 140,
    },
    {
      id: 'terms',
      header: t('Benefit'),
      cell: ({ row }) => (
        <span className='text-sm'>{formatPromoTerms(row.original, t)}</span>
      ),
      size: 180,
    },
    {
      id: 'scope',
      header: t('Applies to'),
      cell: ({ row }) =>
        row.original.scopes
          .split(',')
          .map((scope) =>
            scope === 'subscription' ? t('Subscriptions') : t('Top-ups')
          )
          .join(', '),
      size: 140,
    },
    {
      id: 'threshold',
      header: t('Minimum order'),
      meta: { mobileHidden: true },
      cell: ({ row }) =>
        row.original.min_order_quota > 0
          ? formatQuota(row.original.min_order_quota)
          : '—',
      size: 110,
    },
    {
      id: 'usage',
      header: t('Used / limit'),
      cell: ({ row }) => {
        const promo = row.original
        if (promo.total_limit <= 0) {
          return `${promo.used_count} / ${t('Unlimited')}`
        }
        return (
          <div className='w-28 space-y-1'>
            <span className='text-xs tabular-nums'>
              {promo.used_count} / {promo.total_limit}
            </span>
            <Progress
              value={Math.min(
                100,
                (promo.used_count / promo.total_limit) * 100
              )}
              aria-label={t('Used / limit')}
            />
          </div>
        )
      },
      size: 140,
    },
    {
      accessorKey: 'per_user_limit',
      header: t('Per user'),
      meta: { mobileHidden: true },
      cell: ({ row }) =>
        row.original.per_user_limit > 0
          ? row.original.per_user_limit
          : t('Unlimited'),
      size: 90,
    },
    {
      id: 'validity',
      header: t('Validity'),
      meta: { mobileHidden: true },
      cell: ({ row }) => (
        <span className='text-xs tabular-nums'>
          {formatValidity(row.original, t)}
        </span>
      ),
      size: 200,
    },
    {
      accessorKey: 'status',
      header: t('Status'),
      meta: { mobileBadge: true },
      cell: ({ row }) => {
        const status = getPromoDisplayStatus(row.original)
        return (
          <StatusBadge
            label={statusLabels[status]}
            variant={STATUS_VARIANTS[status]}
            copyable={false}
            className='-ml-1.5'
          />
        )
      },
      size: 100,
    },
    {
      id: 'actions',
      header: () => t('Actions'),
      cell: ({ row }) => <PromoRowActions promo={row.original} />,
      meta: { pinned: 'right' as const },
      size: 90,
    },
  ]
}
