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
import { Edit, ListOrdered, Power, PowerOff, Trash2 } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { DataTableRowActionMenu } from '@/components/data-table/core/row-action-menu'
import { Button } from '@/components/ui/button'
import {
  DropdownMenuItem,
  DropdownMenuSeparator,
  DropdownMenuShortcut,
} from '@/components/ui/dropdown-menu'
import { handleServerError } from '@/lib/handle-server-error'

import { updatePromoCodeStatus } from '../api'
import { PROMO_STATUS } from '../lib/promo-form'
import type { PromoCode } from '../types'
import { usePromoCodes } from './use-promo-codes'

/** Edit, usage records, enable or disable, and delete for one promo code. */
export function PromoRowActions(props: { promo: PromoCode }) {
  const { t } = useTranslation()
  const { setOpen, setCurrentRow, triggerRefresh } = usePromoCodes()
  const promo = props.promo
  const enabled = promo.status === PROMO_STATUS.ENABLED

  const toggleStatus = async () => {
    try {
      const result = await updatePromoCodeStatus(
        promo.id,
        enabled ? PROMO_STATUS.DISABLED : PROMO_STATUS.ENABLED
      )
      if (!result.success) {
        handleServerError(result)
        return
      }
      toast.success(
        enabled ? t('Promo code disabled') : t('Promo code enabled')
      )
      triggerRefresh()
    } catch (error) {
      handleServerError(error)
    }
  }

  const open = (dialog: 'update' | 'usages' | 'delete') => {
    setCurrentRow(promo)
    setOpen(dialog)
  }

  return (
    <div className='-ml-1.5 flex items-center gap-1'>
      <Button
        variant='ghost'
        size='icon-sm'
        onClick={() => open('update')}
        aria-label={t('Edit')}
      >
        <Edit />
      </Button>
      <DataTableRowActionMenu ariaLabel={t('Open menu')} modal={false}>
        <DropdownMenuItem onClick={() => open('usages')}>
          {t('Usage records')}
          <DropdownMenuShortcut>
            <ListOrdered size={16} />
          </DropdownMenuShortcut>
        </DropdownMenuItem>
        <DropdownMenuItem onClick={() => void toggleStatus()}>
          {enabled ? t('Disable') : t('Enable')}
          <DropdownMenuShortcut>
            {enabled ? <PowerOff size={16} /> : <Power size={16} />}
          </DropdownMenuShortcut>
        </DropdownMenuItem>
        <DropdownMenuSeparator />
        <DropdownMenuItem
          onClick={() => open('delete')}
          className='text-destructive focus:text-destructive'
        >
          {t('Delete')}
          <DropdownMenuShortcut>
            <Trash2 size={16} />
          </DropdownMenuShortcut>
        </DropdownMenuItem>
      </DataTableRowActionMenu>
    </div>
  )
}
