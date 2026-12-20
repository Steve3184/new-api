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

import { formatQuota } from '@/lib/format'

import type { TopupPromo } from '../types'

/** The promo code of an order and what it gave: a discount or a bonus. */
export function OrderPromo(props: { promo: TopupPromo }) {
  const { t } = useTranslation()
  const promo = props.promo
  let effect = t('Bonus {{amount}}', {
    amount: formatQuota(
      promo.credited_bonus_quota || promo.estimated_bonus_quota
    ),
  })
  if (promo.mode === 'discount') {
    effect = t('Saved {{amount}}', {
      amount: formatQuota(promo.discount_quota),
    })
  }
  return (
    <div
      className='text-xs text-emerald-600 dark:text-emerald-400'
      data-testid='order-promo'
    >
      <span className='font-mono'>{promo.code}</span> · {effect}
    </div>
  )
}
