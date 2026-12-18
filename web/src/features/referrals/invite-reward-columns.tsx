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
import { useMemo } from 'react'
import { useTranslation } from 'react-i18next'

import { TruncatedCell } from '@/components/data-table'
import { Button } from '@/components/ui/button'
import { toIntlLocale } from '@/i18n/languages'
import { formatNumber, formatQuota, formatTimestamp } from '@/lib/format'

import type { InviteReward } from './api'
import { RewardStatusCell } from './reward-status-cell'

export function useInviteRewardColumns(props: {
  admin?: boolean
  statusLabels: Record<InviteReward['status'], string>
  kindLabels: Record<InviteReward['kind'], string>
  heldInviterIds: ReadonlySet<number>
  onReverse: (reward: InviteReward) => void
}): ColumnDef<InviteReward>[] {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  const admin = Boolean(props.admin)
  const statusLabels = props.statusLabels
  const kindLabels = props.kindLabels
  const heldInviterIds = props.heldInviterIds
  const onReverse = props.onReverse
  return useMemo(() => {
    const columns: ColumnDef<InviteReward>[] = []
    if (admin) {
      columns.push(
        {
          accessorKey: 'id',
          header: t('ID'),
          size: 70,
          cell: ({ row }) => (
            <span className='font-mono tabular-nums'>
              {formatNumber(row.original.id, locale)}
            </span>
          ),
          meta: { label: t('ID') },
        },
        {
          accessorKey: 'inviter_id',
          header: t('Inviter ID'),
          size: 90,
          cell: ({ row }) => (
            <span className='font-mono tabular-nums'>
              {formatNumber(row.original.inviter_id, locale)}
            </span>
          ),
          meta: { label: t('Inviter ID') },
        }
      )
    }
    columns.push(
      {
        accessorKey: 'invitee_id',
        header: t('Invitee ID'),
        size: 90,
        cell: ({ row }) => (
          <span className='font-mono tabular-nums'>
            {formatNumber(row.original.invitee_id, locale)}
          </span>
        ),
        meta: { label: t('Invitee ID') },
      },
      {
        accessorKey: 'kind',
        header: t('Bonus type'),
        size: 120,
        cell: ({ row }) => kindLabels[row.original.kind],
        meta: { label: t('Bonus type') },
      },
      {
        accessorKey: 'quota',
        header: t('Reward'),
        size: 100,
        cell: ({ row }) => (
          <span className='font-mono font-medium tabular-nums'>
            {formatQuota(row.original.quota)}
          </span>
        ),
        meta: { label: t('Reward'), mobileTitle: true },
      },
      {
        accessorKey: 'status',
        header: t('Status'),
        size: 120,
        cell: ({ row }) => (
          <RewardStatusCell
            status={row.original.status}
            label={statusLabels[row.original.status]}
            held={heldInviterIds.has(row.original.inviter_id)}
            admin={admin}
          />
        ),
        meta: { label: t('Status'), mobileBadge: true },
      },
      {
        accessorKey: 'available_at',
        header: t('Scheduled credit time'),
        size: 170,
        cell: ({ row }) => (
          <span className='font-mono tabular-nums'>
            {formatTimestamp(row.original.available_at)}
          </span>
        ),
        meta: { label: t('Scheduled credit time') },
      },
      {
        accessorKey: 'credited_at',
        header: t('Credited at'),
        size: 170,
        cell: ({ row }) => (
          <span className='font-mono tabular-nums'>
            {row.original.credited_at
              ? formatTimestamp(row.original.credited_at)
              : '—'}
          </span>
        ),
        meta: { label: t('Credited at') },
      }
    )
    if (!admin) return columns
    columns.push(
      {
        accessorKey: 'reason',
        header: t('Reason'),
        size: 160,
        cell: ({ row }) => (
          <TruncatedCell className='max-w-40'>
            {row.original.reason || '—'}
          </TruncatedCell>
        ),
        meta: { label: t('Reason') },
      },
      {
        id: 'actions',
        header: t('Actions'),
        size: 100,
        enableHiding: false,
        cell: ({ row }) => (
          <Button
            variant='ghost'
            size='sm'
            className='h-7 px-2'
            disabled={row.original.status === 'reversed'}
            onClick={() => onReverse(row.original)}
          >
            {t('Reverse reward')}
          </Button>
        ),
        meta: { label: t('Actions') },
      }
    )
    return columns
  }, [admin, heldInviterIds, kindLabels, locale, onReverse, statusLabels, t])
}
