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
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { ConfirmDialog } from '@/components/confirm-dialog'
import { DataTablePage, useDataTable } from '@/components/data-table'
import { Alert, AlertDescription } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { Combobox } from '@/components/ui/combobox'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'

import {
  getReferralHolds,
  holdInviter,
  rejectInviterRewards,
  releaseInviter,
  type ReferralHold,
} from './api'
import { useReferralHoldColumns } from './referral-hold-columns'

const EMPTY_HOLDS: ReferralHold[] = []
const LEDGER_QUERY_KEYS = [
  ['referral-holds'],
  ['invite-rewards'],
  ['referral-rewards'],
]

// Inviters on hold receive none of their pending rewards until an
// administrator releases them (the worker then pays what is due) or rejects
// them (every pending reward is reversed).
export function ReferralHoldsPanel() {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const [pagination, setPagination] = useState({ pageIndex: 0, pageSize: 20 })
  const [status, setStatus] = useState('held')
  const [releasing, setReleasing] = useState<ReferralHold | null>(null)
  const [rejecting, setRejecting] = useState<ReferralHold | null>(null)
  const [holdOpen, setHoldOpen] = useState(false)
  const [holdUserId, setHoldUserId] = useState('')
  const [reason, setReason] = useState('')
  const query = useQuery({
    queryKey: ['referral-holds', pagination, status],
    queryFn: () =>
      getReferralHolds({
        p: pagination.pageIndex + 1,
        page_size: pagination.pageSize,
        status,
      }),
    refetchInterval: 60000,
  })
  const refreshLedgers = () => {
    for (const queryKey of LEDGER_QUERY_KEYS) {
      void queryClient.invalidateQueries({ queryKey })
    }
  }
  const hold = useMutation({
    mutationFn: (inviterId: number) => holdInviter(inviterId, reason.trim()),
    onSuccess: (_data, inviterId) => {
      setHoldOpen(false)
      setHoldUserId('')
      setReason('')
      refreshLedgers()
      toast.success(
        t('Put inviter {{inviter_id}} on hold', { inviter_id: inviterId })
      )
    },
  })
  const release = useMutation({
    mutationFn: (target: ReferralHold) => releaseInviter(target.inviter_id),
    onSuccess: (_data, target) => {
      setReleasing(null)
      refreshLedgers()
      toast.success(
        t('Released the hold on inviter {{inviter_id}}', {
          inviter_id: target.inviter_id,
        })
      )
    },
  })
  const reject = useMutation({
    mutationFn: (target: ReferralHold) =>
      rejectInviterRewards(target.inviter_id, reason.trim()),
    onSuccess: (data, target) => {
      setRejecting(null)
      setReason('')
      refreshLedgers()
      toast.success(
        t('Reversed {{count}} pending rewards of inviter {{inviter_id}}', {
          count: data?.reversed ?? 0,
          inviter_id: target.inviter_id,
        })
      )
    },
  })
  const columns = useReferralHoldColumns({
    onRelease: setReleasing,
    onReject: (target) => {
      setReason('')
      setRejecting(target)
    },
  })
  const { table } = useDataTable({
    columns,
    data: query.isError ? EMPTY_HOLDS : (query.data?.items ?? EMPTY_HOLDS),
    getRowId: (item) => String(item.inviter_id),
    totalCount: query.isError ? 0 : (query.data?.total ?? 0),
    pagination,
    onPaginationChange: setPagination,
    enableRowSelection: false,
    enableSorting: false,
    manualFiltering: true,
    manualPagination: true,
  })
  const holdInviterId = Number(holdUserId)
  const holdInviterIdValid =
    Number.isInteger(holdInviterId) && holdInviterId > 0

  const reasonField = (id: string) => (
    <div className='space-y-2'>
      <Label htmlFor={id}>{t('Reason')}</Label>
      <Input
        id={id}
        maxLength={500}
        value={reason}
        onChange={(e) => setReason(e.target.value)}
      />
    </div>
  )

  return (
    <section
      className='flex h-full min-h-0 flex-col gap-3'
      aria-label={t('Held inviters')}
    >
      <p className='text-muted-foreground shrink-0 text-sm'>
        {t(
          'Inviters with too many high-risk invitees are held automatically. Their pending rewards and their invitees’ bonuses stay frozen, and affiliate transfers are paused, until you release them. Rejecting reverses everything pending.'
        )}
      </p>
      <DataTablePage
        table={table}
        columns={columns}
        isLoading={query.isPending}
        isFetching={query.isFetching}
        emptyTitle={query.isError ? t('Failed to load') : t('No held inviters')}
        className='h-auto min-h-0 flex-1'
        applyHeaderSize
        getColumnClassName={() => 'py-2'}
        tableHeaderClassName='[background-color:var(--table-header)]'
        tableClassName='[&_[data-slot=table]]:text-[13px] [&_[data-slot=table]_td]:text-[13px] [&_[data-slot=table]_td_*]:text-[13px] [&_[data-slot=table]_th]:text-[13px] [&_[data-slot=table]_th_*]:text-[13px]'
        toolbar={
          <div className='shrink-0 space-y-2'>
            <div className='flex flex-wrap items-center justify-between gap-2'>
              <div className='w-40'>
                <Combobox
                  options={[
                    { value: 'held', label: t('On hold') },
                    { value: 'released', label: t('Hold released') },
                    { value: 'all', label: t('All') },
                  ]}
                  value={status}
                  onValueChange={(value) => {
                    if (value === null) return
                    setStatus(value)
                    setPagination((p) => ({ ...p, pageIndex: 0 }))
                  }}
                  aria-label={t('Hold status')}
                  className='w-full'
                />
              </div>
              <Button
                size='sm'
                onClick={() => {
                  setHoldUserId('')
                  setReason('')
                  setHoldOpen(true)
                }}
              >
                {t('Hold an inviter')}
              </Button>
            </div>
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
        open={holdOpen}
        onOpenChange={setHoldOpen}
        title={t('Hold an inviter')}
        desc={t(
          'The inviter’s pending rewards and their invitees’ bonuses are frozen, and affiliate transfers are paused, until the hold is released.'
        )}
        confirmText={t('Hold inviter')}
        handleConfirm={() => {
          if (holdInviterIdValid) hold.mutate(holdInviterId)
        }}
        isLoading={hold.isPending}
        disabled={!holdInviterIdValid || !reason.trim()}
      >
        <div className='space-y-4'>
          <div className='space-y-2'>
            <Label htmlFor='referral-hold-user-id'>{t('User ID')}</Label>
            <Input
              id='referral-hold-user-id'
              type='number'
              min={1}
              value={holdUserId}
              onChange={(e) => setHoldUserId(e.target.value)}
            />
          </div>
          {reasonField('referral-hold-reason')}
        </div>
      </ConfirmDialog>
      <ConfirmDialog
        open={releasing !== null}
        onOpenChange={(open) => {
          if (!open) setReleasing(null)
        }}
        title={t('Release hold')}
        desc={t(
          'Pending rewards of inviter {{inviter_id}} that are due will be paid by the next settlement run.',
          { inviter_id: releasing?.inviter_id ?? 0 }
        )}
        confirmText={t('Release')}
        handleConfirm={() => {
          if (releasing) release.mutate(releasing)
        }}
        isLoading={release.isPending}
      />
      <ConfirmDialog
        open={rejecting !== null}
        onOpenChange={(open) => {
          if (!open) setRejecting(null)
        }}
        title={t('Reject pending rewards')}
        desc={t(
          'Every pending reward of inviter {{inviter_id}}, including their invitees’ pending bonuses, will be reversed. Credited rewards are not affected and the inviter stays on hold.',
          { inviter_id: rejecting?.inviter_id ?? 0 }
        )}
        destructive
        confirmText={t('Reject')}
        handleConfirm={() => {
          if (rejecting) reject.mutate(rejecting)
        }}
        isLoading={reject.isPending}
        disabled={!reason.trim()}
      >
        {reasonField('referral-reject-reason')}
      </ConfirmDialog>
    </section>
  )
}
