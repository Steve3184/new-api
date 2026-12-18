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

import { StatusBadge, type StatusVariant } from '@/components/status-badge'

import type { ReferralReward } from './api'

const STATUS_VARIANTS: Record<ReferralReward['status'], StatusVariant> = {
  pending: 'warning',
  credited: 'success',
  reversed: 'neutral',
}

// A pending reward of a held inviter waits for an administrator's review:
// administrators see it as frozen, the beneficiary as under review.
export function RewardStatusCell(props: {
  status: ReferralReward['status']
  label: string
  held: boolean
  admin: boolean
}) {
  const { t } = useTranslation()
  return (
    <div className='flex min-w-0 flex-wrap items-center gap-1'>
      <StatusBadge
        label={props.label}
        variant={STATUS_VARIANTS[props.status]}
        copyable={false}
      />
      {props.held && props.status === 'pending' && (
        <StatusBadge
          label={props.admin ? t('Frozen') : t('Under review')}
          variant={props.admin ? 'danger' : 'info'}
          copyable={false}
        />
      )}
    </div>
  )
}
