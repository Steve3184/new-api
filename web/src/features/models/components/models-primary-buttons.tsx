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
import { useQueryClient } from '@tanstack/react-query'
import {
  Plus,
  MoreHorizontal,
  RefreshCw,
  List,
  AlertCircle,
} from 'lucide-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { ConfirmDialog } from '@/components/confirm-dialog'
import { Button } from '@/components/ui/button'
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuSeparator,
  DropdownMenuShortcut,
  DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu'
import { useCanEditModelPricing } from '@/features/model-pricing/api'
import { ROLE } from '@/lib/roles'
import { useAuthStore } from '@/stores/auth-store'

import { deleteUnusedModels } from '../api'
import { useModels } from './models-provider'

export function ModelsPrimaryButtons() {
  const { t } = useTranslation()
  const { setOpen, setCurrentRow } = useModels()
  const queryClient = useQueryClient()
  const [deleteUnusedOpen, setDeleteUnusedOpen] = useState(false)
  const [isDeletingUnused, setIsDeletingUnused] = useState(false)
  const canPrice = useCanEditModelPricing()
  // The order is a site setting, which only the root user can save.
  const isRoot = useAuthStore(
    (state) => state.auth.user?.role === ROLE.SUPER_ADMIN
  )

  const handleCreateModel = () => {
    setCurrentRow(null)
    setOpen('create-model')
  }

  const handleMissingModels = () => {
    setOpen('missing-models')
  }

  const handleSync = () => {
    setOpen('sync-wizard')
  }

  const handlePrefillGroups = () => {
    setOpen('prefill-groups')
  }

  const handleDeleteUnused = async () => {
    setIsDeletingUnused(true)
    try {
      const result = await deleteUnusedModels()
      toast.success(
        t('Deleted {{count}} unused models', {
          count: result.data?.deleted ?? 0,
        })
      )
      await queryClient.invalidateQueries({ queryKey: ['models'] })
      setDeleteUnusedOpen(false)
    } catch (error) {
      toast.error(error instanceof Error ? error.message : t('Delete failed'))
    } finally {
      setIsDeletingUnused(false)
    }
  }

  return (
    <div className='flex items-center gap-2'>
      {/* Create Model */}
      <Button onClick={handleCreateModel} size='sm'>
        <Plus className='h-4 w-4' />
        {t('Add Model')}
      </Button>

      {/* More Actions */}
      <DropdownMenu>
        <DropdownMenuTrigger
          render={
            <Button
              variant='outline'
              size='sm'
              aria-label={t('More actions')}
            />
          }
        >
          <MoreHorizontal className='h-4 w-4' />
        </DropdownMenuTrigger>
        <DropdownMenuContent align='end' className='w-56'>
          <DropdownMenuItem onClick={handleMissingModels}>
            {t('Missing Models')}
            <DropdownMenuShortcut>
              <AlertCircle className='h-4 w-4' />
            </DropdownMenuShortcut>
          </DropdownMenuItem>
          <DropdownMenuItem onClick={() => setDeleteUnusedOpen(true)}>
            {t('Delete unused models')}
          </DropdownMenuItem>

          <DropdownMenuItem onClick={handleSync}>
            {t('Sync Upstream')}
            <DropdownMenuShortcut>
              <RefreshCw className='h-4 w-4' />
            </DropdownMenuShortcut>
          </DropdownMenuItem>
          {canPrice && (
            <DropdownMenuItem onClick={() => setOpen('price-sync')}>
              {t('Sync pricing')}
            </DropdownMenuItem>
          )}
          {isRoot && (
            <DropdownMenuItem onClick={() => setOpen('model-square-order')}>
              {t('Model square order')}
            </DropdownMenuItem>
          )}

          <DropdownMenuSeparator />

          <DropdownMenuItem onClick={handlePrefillGroups}>
            {t('Prefill Groups')}
            <DropdownMenuShortcut>
              <List className='h-4 w-4' />
            </DropdownMenuShortcut>
          </DropdownMenuItem>
        </DropdownMenuContent>
      </DropdownMenu>
      <ConfirmDialog
        open={deleteUnusedOpen}
        onOpenChange={setDeleteUnusedOpen}
        title={t('Delete unused models')}
        desc={t('Delete unused described models?')}
        destructive
        isLoading={isDeletingUnused}
        handleConfirm={() => void handleDeleteUnused()}
        confirmText={t('Delete')}
      />
    </div>
  )
}
