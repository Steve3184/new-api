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
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { StatusBadge } from '@/components/status-badge'
import { Button } from '@/components/ui/button'
import { formatTimestampToDate } from '@/lib/format'
import { requireServerSuccess } from '@/lib/server-error-message'

import { updateRegistrationRiskASN } from '../api'
import type { RegistrationRiskStatus } from '../types'

// IP2LocationStatus shows the database the server downloads with the
// IP2Location token and lets the administrator refresh it on demand.
export function IP2LocationStatus(props: {
  status: RegistrationRiskStatus['ip2location']
}) {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const update = useMutation({
    mutationFn: async () =>
      requireServerSuccess(await updateRegistrationRiskASN()).data,
    onSuccess: (status) => {
      queryClient.setQueryData(['registration-risk-status'], status)
      toast.success(t('IP2Location ASN database updated'))
    },
    // A failed update is reported by the shared error toast; refreshing the
    // status shows the recorded error next to the button.
    onSettled: (_status, error) => {
      if (error) {
        void queryClient.invalidateQueries({
          queryKey: ['registration-risk-status'],
        })
      }
    },
  })
  const updating = props.status.updating || update.isPending

  return (
    <div className='min-w-0 space-y-1 md:col-span-2'>
      <dt className='font-medium'>IP2Location</dt>
      <dd className='flex flex-wrap items-center gap-2'>
        {props.status.configured ? (
          <StatusBadge
            label={t('Configured')}
            variant='success'
            copyable={false}
          />
        ) : (
          <StatusBadge
            label={t('Not configured')}
            variant='neutral'
            copyable={false}
          />
        )}
        <Button
          type='button'
          size='sm'
          variant='outline'
          disabled={!props.status.configured || updating}
          onClick={() => update.mutate()}
        >
          {updating ? t('Updating...') : t('Update now')}
        </Button>
      </dd>
      {props.status.file_time > 0 && (
        <dd className='text-muted-foreground text-xs'>
          {t('Downloaded at {{time}}', {
            time: formatTimestampToDate(props.status.file_time),
          })}
        </dd>
      )}
      {props.status.configured && (
        <dd className='text-muted-foreground text-xs break-all'>
          {props.status.path}
        </dd>
      )}
      {props.status.last_error && (
        <dd className='text-destructive text-xs break-words'>
          {props.status.last_error}
        </dd>
      )}
    </div>
  )
}
