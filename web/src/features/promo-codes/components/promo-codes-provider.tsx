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
import { Plus } from 'lucide-react'
import { useState, type ReactNode } from 'react'
import { useTranslation } from 'react-i18next'

import { Button } from '@/components/ui/button'

import type { PromoCode } from '../types'
import {
  PromoCodesContext,
  usePromoCodes,
  type PromoDialog,
} from './use-promo-codes'

export function PromoCodesProvider(props: { children: ReactNode }) {
  const [open, setOpen] = useState<PromoDialog>(null)
  const [currentRow, setCurrentRow] = useState<PromoCode | null>(null)
  const [refreshTrigger, setRefreshTrigger] = useState(0)
  return (
    <PromoCodesContext
      value={{
        open,
        setOpen,
        currentRow,
        setCurrentRow,
        refreshTrigger,
        triggerRefresh: () => setRefreshTrigger((value) => value + 1),
      }}
    >
      {props.children}
    </PromoCodesContext>
  )
}

export function PromoCodesPrimaryButtons() {
  const { t } = useTranslation()
  const { setOpen, setCurrentRow } = usePromoCodes()
  return (
    <Button
      size='sm'
      onClick={() => {
        setCurrentRow(null)
        setOpen('create')
      }}
    >
      <Plus aria-hidden='true' />
      {t('Create Promo Code')}
    </Button>
  )
}
