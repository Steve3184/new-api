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
import { StatusBadge } from '@/components/status-badge'
import { Button } from '@/components/ui/button'
import { toIntlLocale } from '@/i18n/languages'
import { formatNumber, formatQuota, formatTimestamp } from '@/lib/format'

import type { ReferralHold } from './api'

export function useReferralHoldColumns(props: {
  onRelease: (hold: ReferralHold) => void
  onReject: (hold: ReferralHold) => void
}): ColumnDef<ReferralHold>[] {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  const onRelease = props.onRelease
  const onReject = props.onReject
  return useMemo<ColumnDef<ReferralHold>[]>(
    () => [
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
      },
      {
        accessorKey: 'username',
        header: t('Username'),
        size: 140,
        cell: ({ row }) => (
          <TruncatedCell className='max-w-36'>
            {row.original.username || '—'}
          </TruncatedCell>
        ),
        meta: { label: t('Username'), mobileTitle: true },
      },
      {
        accessorKey: 'status',
        header: t('Status'),
        size: 90,
        cell: ({ row }) => (
          <StatusBadge
            label={
              row.original.status === 'held' ? t('On hold') : t('Hold released')
            }
            variant={row.original.status === 'held' ? 'danger' : 'neutral'}
            copyable={false}
          />
        ),
        meta: { label: t('Status'), mobileBadge: true },
      },
      {
        accessorKey: 'risky_invitees',
        header: t('High-risk invitees'),
        size: 110,
        cell: ({ row }) => (
          <span className='font-mono tabular-nums'>
            {formatNumber(row.original.risky_invitees, locale)}
          </span>
        ),
        meta: { label: t('High-risk invitees') },
      },
      {
        accessorKey: 'pending_rewards',
        header: t('Pending rewards'),
        size: 110,
        cell: ({ row }) => (
          <span className='font-mono tabular-nums'>
            {formatNumber(row.original.pending_rewards, locale)}
          </span>
        ),
        meta: { label: t('Pending rewards') },
      },
      {
        accessorKey: 'pending_quota',
        header: t('Pending amount'),
        size: 110,
        cell: ({ row }) => (
          <span className='font-mono font-medium tabular-nums'>
            {formatQuota(row.original.pending_quota)}
          </span>
        ),
        meta: { label: t('Pending amount') },
      },
      {
        accessorKey: 'reason',
        header: t('Reason'),
        size: 180,
        cell: ({ row }) => (
          <TruncatedCell className='max-w-44'>
            {row.original.reason || '—'}
          </TruncatedCell>
        ),
        meta: { label: t('Reason') },
      },
      {
        accessorKey: 'created_at',
        header: t('Held at'),
        size: 170,
        cell: ({ row }) => (
          <span className='font-mono tabular-nums'>
            {formatTimestamp(row.original.created_at)}
          </span>
        ),
        meta: { label: t('Held at') },
      },
      {
        accessorKey: 'updated_at',
        header: t('Updated at'),
        size: 170,
        cell: ({ row }) => (
          <span className='font-mono tabular-nums'>
            {formatTimestamp(row.original.updated_at)}
          </span>
        ),
        meta: { label: t('Updated at') },
      },
      {
        accessorKey: 'reviewed_at',
        header: t('Reviewed at'),
        size: 170,
        cell: ({ row }) => (
          <span className='font-mono tabular-nums'>
            {row.original.reviewed_at
              ? formatTimestamp(row.original.reviewed_at)
              : '—'}
          </span>
        ),
        meta: { label: t('Reviewed at') },
      },
      {
        id: 'actions',
        header: t('Actions'),
        size: 160,
        enableHiding: false,
        cell: ({ row }) => (
          <div className='flex items-center gap-1'>
            <Button
              variant='ghost'
              size='sm'
              className='h-7 px-2'
              disabled={row.original.status !== 'held'}
              onClick={() => onRelease(row.original)}
            >
              {t('Release')}
            </Button>
            <Button
              variant='ghost'
              size='sm'
              className='text-destructive hover:text-destructive h-7 px-2'
              disabled={row.original.status !== 'held'}
              onClick={() => onReject(row.original)}
            >
              {t('Reject')}
            </Button>
          </div>
        ),
        meta: { label: t('Actions') },
      },
    ],
    [locale, onReject, onRelease, t]
  )
}
