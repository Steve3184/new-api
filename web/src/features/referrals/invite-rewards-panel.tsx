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
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useMemo, useState, type KeyboardEvent } from 'react'
import { useTranslation } from 'react-i18next'

import { ConfirmDialog } from '@/components/confirm-dialog'
import { DataTablePage, useDataTable } from '@/components/data-table'
import { Alert, AlertDescription } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { Combobox } from '@/components/ui/combobox'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import {
  LogsFilterField,
  LogsFilterInput,
  LogsFilterToolbar,
} from '@/features/usage-logs/components/logs-filter-toolbar'
import { formatQuota } from '@/lib/format'
import { useAuthStore } from '@/stores/auth-store'

import { getInviteRewards, reverseInviteReward, type InviteReward } from './api'
import { useInviteRewardColumns } from './invite-reward-columns'

const EMPTY_REWARDS: InviteReward[] = []
const EMPTY_SEARCH = { inviter_id: '', invitee_id: '' }
const STATUSES = ['pending', 'credited', 'reversed'] as const

// One-time invitation bonuses. Administrators review and reverse them; users
// see the bonuses paid to them.
export function InviteRewardsPanel(props: { admin?: boolean }) {
  const { t } = useTranslation()
  const userId = useAuthStore((s) => s.auth.user?.id)
  const queryClient = useQueryClient()
  const [pagination, setPagination] = useState({
    pageIndex: 0,
    pageSize: props.admin ? 20 : 10,
  })
  const [status, setStatus] = useState('all')
  const [kind, setKind] = useState('all')
  const [search, setSearch] = useState(EMPTY_SEARCH)
  const [filters, setFilters] = useState(EMPTY_SEARCH)
  const [selected, setSelected] = useState<InviteReward | null>(null)
  const [reason, setReason] = useState('')
  const query = useQuery({
    queryKey: [
      'invite-rewards',
      userId,
      Boolean(props.admin),
      pagination,
      status,
      kind,
      filters,
    ],
    queryFn: () =>
      getInviteRewards(Boolean(props.admin), {
        p: pagination.pageIndex + 1,
        page_size: pagination.pageSize,
        status: status === 'all' ? '' : status,
        kind: kind === 'all' ? '' : kind,
        ...(props.admin ? filters : {}),
      }),
    refetchInterval: 60000,
  })
  const reversal = useMutation({
    mutationFn: (reward: InviteReward) =>
      reverseInviteReward(reward.id, reason.trim()),
    onSuccess: () => {
      setSelected(null)
      setReason('')
      void queryClient.invalidateQueries({ queryKey: ['invite-rewards'] })
      void queryClient.invalidateQueries({ queryKey: ['referral-holds'] })
    },
  })
  const statusLabels = useMemo(
    () => ({
      pending: t('Pending'),
      credited: t('Credited'),
      reversed: t('Reversed'),
    }),
    [t]
  )
  const kindLabels = useMemo(
    () => ({
      invitee: t('Invitee bonus'),
      inviter: t('Inviter bonus'),
    }),
    [t]
  )
  const heldInviterIds = useMemo(
    () => new Set(query.data?.held_inviter_ids ?? []),
    [query.data?.held_inviter_ids]
  )
  const columns = useInviteRewardColumns({
    admin: props.admin,
    statusLabels,
    kindLabels,
    heldInviterIds,
    onReverse: setSelected,
  })
  const { table } = useDataTable({
    columns,
    data: query.isError ? EMPTY_REWARDS : (query.data?.items ?? EMPTY_REWARDS),
    getRowId: (reward) => String(reward.id),
    totalCount: query.isError ? 0 : (query.data?.total ?? 0),
    pagination,
    onPaginationChange: setPagination,
    enableRowSelection: false,
    enableSorting: false,
    manualFiltering: true,
    manualPagination: true,
  })
  const applySearch = () => {
    setFilters(search)
    setPagination((p) => ({ ...p, pageIndex: 0 }))
  }
  const searchOnEnter = (event: KeyboardEvent) => {
    if (event.key === 'Enter') applySearch()
  }

  const choiceFilters = (
    <>
      <LogsFilterField>
        <Combobox
          options={[
            { value: 'all', label: t('All') },
            ...STATUSES.map((key) => ({
              value: key,
              label: statusLabels[key],
            })),
          ]}
          value={status}
          onValueChange={(value) => {
            if (value === null) return
            setStatus(value)
            setPagination((p) => ({ ...p, pageIndex: 0 }))
          }}
          aria-label={t('Reward status')}
          className='w-full'
        />
      </LogsFilterField>
      <LogsFilterField>
        <Combobox
          options={[
            { value: 'all', label: t('All bonus types') },
            { value: 'invitee', label: kindLabels.invitee },
            { value: 'inviter', label: kindLabels.inviter },
          ]}
          value={kind}
          onValueChange={(value) => {
            if (value === null) return
            setKind(value)
            setPagination((p) => ({ ...p, pageIndex: 0 }))
          }}
          aria-label={t('Bonus type')}
          className='w-full'
        />
      </LogsFilterField>
    </>
  )
  const searchFilters = (
    <>
      <LogsFilterField>
        <LogsFilterInput
          type='number'
          min={1}
          aria-label={t('Inviter ID')}
          placeholder={t('Inviter ID')}
          value={search.inviter_id}
          onChange={(e) => setSearch({ ...search, inviter_id: e.target.value })}
          onKeyDown={searchOnEnter}
        />
      </LogsFilterField>
      <LogsFilterField>
        <LogsFilterInput
          type='number'
          min={1}
          aria-label={t('Invitee ID')}
          placeholder={t('Invitee ID')}
          value={search.invitee_id}
          onChange={(e) => setSearch({ ...search, invitee_id: e.target.value })}
          onKeyDown={searchOnEnter}
        />
      </LogsFilterField>
    </>
  )
  const searchCount = Object.values(search).filter(Boolean).length
  const toolbar = props.admin ? (
    <LogsFilterToolbar
      table={table}
      primaryFilters={
        <>
          {choiceFilters}
          {searchFilters}
        </>
      }
      mobilePinnedFilters={choiceFilters}
      mobileFilters={searchFilters}
      mobileFilterCount={searchCount}
      hasActiveFilters={status !== 'all' || kind !== 'all' || searchCount > 0}
      searchLoading={query.isFetching}
      onSearch={applySearch}
      onReset={() => {
        setStatus('all')
        setKind('all')
        setSearch(EMPTY_SEARCH)
        setFilters(EMPTY_SEARCH)
        setPagination((p) => ({ ...p, pageIndex: 0 }))
      }}
    />
  ) : (
    <div className='grid w-full max-w-sm grid-cols-2 gap-2'>
      {choiceFilters}
    </div>
  )

  return (
    <section
      className={
        props.admin ? 'flex h-full min-h-0 flex-col gap-3' : 'min-w-0 space-y-4'
      }
      aria-label={t('Invite bonuses')}
    >
      <p className='text-muted-foreground shrink-0 text-sm'>
        {props.admin
          ? t(
              'Invite bonuses are paid after the referral delay. Bonuses of held inviters stay frozen until the hold is released.'
            )
          : t(
              'Invite bonuses are credited after a waiting period. Bonuses under review stay pending until the review ends.'
            )}
      </p>
      <div className='grid shrink-0 grid-cols-1 gap-3 sm:grid-cols-3'>
        {STATUSES.map((key) => (
          <div key={key} className='rounded-lg border p-3'>
            <div className='text-muted-foreground text-xs'>
              {statusLabels[key]}
            </div>
            <div className='mt-1 text-lg font-semibold'>
              {formatQuota(
                query.data?.summary?.find((entry) => entry.status === key)
                  ?.quota ?? 0
              )}
            </div>
          </div>
        ))}
      </div>
      <DataTablePage
        table={table}
        columns={columns}
        isLoading={query.isPending}
        isFetching={query.isFetching}
        emptyTitle={
          query.isError ? t('Failed to load') : t('No invite bonuses yet')
        }
        fixedHeight={Boolean(props.admin)}
        paginationInFooter={Boolean(props.admin)}
        compactPagination={!props.admin}
        className={props.admin ? 'h-auto min-h-0 flex-1' : undefined}
        applyHeaderSize
        getColumnClassName={() => 'py-2'}
        tableHeaderClassName='[background-color:var(--table-header)]'
        tableClassName='[&_[data-slot=table]]:text-[13px] [&_[data-slot=table]_td]:text-[13px] [&_[data-slot=table]_td_*]:text-[13px] [&_[data-slot=table]_th]:text-[13px] [&_[data-slot=table]_th_*]:text-[13px]'
        toolbar={
          <div className='shrink-0 space-y-2'>
            {toolbar}
            {query.isError && (
              <Alert variant='destructive'>
                <AlertDescription className='flex items-center justify-between gap-2'>
                  <span>{t('Failed to load')}</span>
                  <Button
                    size='sm'
                    variant='outline'
                    onClick={() => void query.refetch()}
                  >
                    {t('Retry')}
                  </Button>
                </AlertDescription>
              </Alert>
            )}
          </div>
        }
      />
      <ConfirmDialog
        open={selected !== null}
        onOpenChange={(open) => {
          if (open) return
          setSelected(null)
          setReason('')
        }}
        title={t('Reverse reward')}
        desc={t(
          'Pending bonuses will be cancelled. Credited bonuses will be deducted from the recipient’s balance, which may become negative.'
        )}
        destructive
        confirmText={t('Reverse reward')}
        handleConfirm={() => {
          if (selected) reversal.mutate(selected)
        }}
        isLoading={reversal.isPending}
        disabled={!reason.trim()}
      >
        <div className='space-y-2'>
          <Label htmlFor='invite-reversal-reason'>{t('Reason')}</Label>
          <Input
            id='invite-reversal-reason'
            maxLength={500}
            value={reason}
            onChange={(e) => setReason(e.target.value)}
          />
        </div>
      </ConfirmDialog>
    </section>
  )
}
