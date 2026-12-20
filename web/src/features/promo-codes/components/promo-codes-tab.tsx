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
import { getRouteApi } from '@tanstack/react-router'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { ConfirmDialog } from '@/components/confirm-dialog'
import {
  DISABLED_ROW_DESKTOP,
  DISABLED_ROW_MOBILE,
  DataTablePage,
  useDataTable,
} from '@/components/data-table'
import { useTableUrlState } from '@/hooks/use-table-url-state'
import { handleServerError } from '@/lib/handle-server-error'
import { requireServerSuccess } from '@/lib/server-error-message'

import { deletePromoCode, getPromoCodes } from '../api'
import { PROMO_STATUS, getPromoDisplayStatus } from '../lib/promo-form'
import { PromoCodeDrawer } from './promo-code-drawer'
import { PromoCodeUsagesSheet } from './promo-code-usages-sheet'
import { usePromoCodesColumns } from './promo-codes-columns'
import { usePromoCodes } from './use-promo-codes'

const route = getRouteApi('/_authenticated/redemption-codes/')

/** The promo code tab of the codes page: table, drawer and dialogs. */
export function PromoCodesTab() {
  const { t } = useTranslation()
  const columns = usePromoCodesColumns()
  const { open, setOpen, currentRow, refreshTrigger, triggerRefresh } =
    usePromoCodes()
  const [deleting, setDeleting] = useState(false)

  const {
    globalFilter,
    onGlobalFilterChange,
    columnFilters,
    onColumnFiltersChange,
    pagination,
    onPaginationChange,
    ensurePageInRange,
  } = useTableUrlState({
    search: route.useSearch(),
    navigate: route.useNavigate(),
    pagination: {
      defaultPage: 1,
      defaultPageSize: 20,
      pageKey: 'promo_page',
      pageSizeKey: 'promo_page_size',
    },
    globalFilter: { enabled: true, key: 'promo_filter' },
    columnFilters: [
      { columnId: 'status', searchKey: 'promo_status', type: 'array' },
    ],
  })
  const statusFilter =
    (
      columnFilters.find((filter) => filter.id === 'status')?.value as
        | string[]
        | undefined
    )?.[0] ?? ''

  const { data, isLoading, isFetching } = useQuery({
    queryKey: [
      'promo-codes',
      pagination.pageIndex + 1,
      pagination.pageSize,
      globalFilter,
      statusFilter,
      refreshTrigger,
    ],
    queryFn: async () => {
      const response = requireServerSuccess(
        await getPromoCodes({
          p: pagination.pageIndex + 1,
          page_size: pagination.pageSize,
          keyword: globalFilter,
          status: statusFilter,
        })
      )
      return {
        items: response.data?.items ?? [],
        total: response.data?.total ?? 0,
      }
    },
    placeholderData: (previous) => previous,
  })

  const { table } = useDataTable({
    data: data?.items ?? [],
    columns,
    columnFilters,
    globalFilter,
    pagination,
    onPaginationChange,
    onGlobalFilterChange,
    onColumnFiltersChange,
    manualPagination: true,
    manualFiltering: true,
    totalCount: data?.total ?? 0,
    ensurePageInRange,
  })

  const handleDelete = async () => {
    if (!currentRow) return
    setDeleting(true)
    try {
      const result = await deletePromoCode(currentRow.id)
      if (!result.success) {
        handleServerError(result)
        return
      }
      toast.success(t('Promo code deleted'))
      setOpen(null)
      triggerRefresh()
    } catch (error) {
      handleServerError(error)
    } finally {
      setDeleting(false)
    }
  }

  return (
    <>
      <DataTablePage
        table={table}
        columns={columns}
        isLoading={isLoading}
        isFetching={isFetching}
        emptyTitle={t('No promo codes yet')}
        emptyDescription={t(
          'Create a promo code to give a discount or a bonus at checkout.'
        )}
        skeletonKeyPrefix='promo-codes-skeleton'
        applyHeaderSize
        toolbarProps={{
          searchPlaceholder: t('Filter by code, name or ID...'),
          searchDebounceMs: 500,
          filters: [
            {
              columnId: 'status',
              title: t('Status'),
              options: [
                { label: t('Enabled'), value: String(PROMO_STATUS.ENABLED) },
                { label: t('Disabled'), value: String(PROMO_STATUS.DISABLED) },
              ],
              singleSelect: true,
            },
          ],
        }}
        getRowClassName={(row, { isMobile }) => {
          if (getPromoDisplayStatus(row.original) === 'enabled') {
            return undefined
          }
          return isMobile ? DISABLED_ROW_MOBILE : DISABLED_ROW_DESKTOP
        }}
      />
      <PromoCodeDrawer
        open={open === 'create' || open === 'update'}
        onOpenChange={(value) => setOpen(value ? open : null)}
        promo={open === 'update' ? currentRow : null}
        onSaved={triggerRefresh}
      />
      <PromoCodeUsagesSheet
        promo={currentRow}
        open={open === 'usages'}
        onOpenChange={(value) => setOpen(value ? 'usages' : null)}
      />
      <ConfirmDialog
        destructive
        open={open === 'delete'}
        onOpenChange={(value) => setOpen(value ? 'delete' : null)}
        handleConfirm={() => void handleDelete()}
        isLoading={deleting}
        className='max-w-md'
        title={t('Delete promo code {{code}}?', { code: currentRow?.code })}
        desc={t(
          'A code that was never used is removed. A used code is hidden but kept in its orders, and its text cannot be reused.'
        )}
        confirmText={t('Delete')}
      />
    </>
  )
}
