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
import { Plus, Trash2 } from 'lucide-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { StaticDataTable } from '@/components/data-table'
import {
  sideDrawerContentClassName,
  sideDrawerFooterClassName,
  sideDrawerFormClassName,
  sideDrawerHeaderClassName,
} from '@/components/drawer-layout'
import { GroupBadge, GroupMultiplierBadge } from '@/components/group-badge'
import { StatusBadge } from '@/components/status-badge'
import { Button } from '@/components/ui/button'
import { Combobox } from '@/components/ui/combobox'
import { Input } from '@/components/ui/input'
import {
  Sheet,
  SheetClose,
  SheetContent,
  SheetDescription,
  SheetFooter,
  SheetHeader,
  SheetTitle,
} from '@/components/ui/sheet'
import {
  getServerMessage,
  requireServerSuccess,
} from '@/lib/server-error-message'

import { getUserGroupOverrides, updateUserGroupOverrides } from '../api'
import type { UserGroupOverrideItem } from '../types'

interface UserGroupOverridesSheetProps {
  open: boolean
  onOpenChange: (open: boolean) => void
  user: { id: number; username?: string }
}

// A draft row keeps the ratio as typed; an empty string keeps the normal ratio.
type DraftRow = { group: string; ratio: string }

function parseRatio(value: string): number | null | undefined {
  if (value.trim() === '') return null
  const ratio = Number(value)
  return Number.isFinite(ratio) && ratio >= 0 ? ratio : undefined
}

export function UserGroupOverridesSheet(props: UserGroupOverridesSheetProps) {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const queryKey = ['user-group-overrides', props.user.id]
  const [draft, setDraft] = useState<DraftRow[] | null>(null)
  const [pendingGroup, setPendingGroup] = useState<string | null>(null)

  const overridesQuery = useQuery({
    queryKey,
    queryFn: async () =>
      requireServerSuccess(await getUserGroupOverrides(props.user.id)),
    enabled: props.open,
  })
  const data = overridesQuery.data?.data
  const rows: DraftRow[] =
    draft ??
    (data?.items ?? []).map((item) => ({
      group: item.group,
      ratio: item.ratio == null ? '' : String(item.ratio),
    }))
  const groupInfo = new Map((data?.groups ?? []).map((g) => [g.group, g]))
  const invalid = rows.some((row) => parseRatio(row.ratio) === undefined)

  const saveMutation = useMutation({
    mutationFn: async (items: UserGroupOverrideItem[]) =>
      requireServerSuccess(
        await updateUserGroupOverrides(props.user.id, items)
      ),
    onSuccess: (response) => {
      queryClient.setQueryData(queryKey, response)
      setDraft(null)
      toast.success(t('Saved successfully'))
    },
    onError: (error) => {
      toast.error(getServerMessage(error) || t('Operation failed'))
    },
  })

  const handleOpenChange = (open: boolean) => {
    if (!open) {
      setDraft(null)
      setPendingGroup(null)
    }
    props.onOpenChange(open)
  }

  const handleAdd = () => {
    if (!pendingGroup) return
    setDraft([...rows, { group: pendingGroup, ratio: '' }])
    setPendingGroup(null)
  }

  const handleSave = () => {
    saveMutation.mutate(
      rows.map((row) => ({
        group: row.group,
        ratio: parseRatio(row.ratio) ?? null,
      }))
    )
  }

  const addOptions = (data?.groups ?? [])
    .filter((g) => !rows.some((row) => row.group === g.group))
    .map((g) => ({
      value: g.group,
      label: `${g.group} (${g.base_ratio}x)`,
      description: g.desc,
    }))

  return (
    <Sheet open={props.open} onOpenChange={handleOpenChange}>
      <SheetContent className={sideDrawerContentClassName('sm:max-w-2xl')}>
        <SheetHeader className={sideDrawerHeaderClassName()}>
          <SheetTitle>{t('Exclusive groups & ratios')}</SheetTitle>
          <SheetDescription>
            {props.user.username || '-'} (ID: {props.user.id})
            {data ? ` · ${t('User group')}: ${data.user_group}` : ''}
          </SheetDescription>
        </SheetHeader>

        <div className={sideDrawerFormClassName()}>
          <p className='text-muted-foreground text-sm'>
            {t(
              'Grant this user groups beyond their user group, or set the ratio they pay in a group. An exclusive ratio replaces the normal ratio; leave it empty to keep it.'
            )}
          </p>
          <div className='flex gap-2'>
            <Combobox
              options={addOptions}
              value={pendingGroup}
              onValueChange={setPendingGroup}
              placeholder={t('Select a group to add')}
              aria-label={t('Select a group to add')}
              className='flex-1'
              disabled={!data}
            />
            <Button type='button' onClick={handleAdd} disabled={!pendingGroup}>
              <Plus className='mr-1 h-4 w-4' />
              {t('Add group')}
            </Button>
          </div>

          <StaticDataTable
            data={overridesQuery.isLoading ? [] : rows}
            getRowKey={(row) => row.group}
            emptyClassName='text-muted-foreground py-8'
            emptyContent={
              overridesQuery.isLoading
                ? t('Loading...')
                : t('No exclusive groups')
            }
            columns={[
              {
                id: 'group',
                header: t('Group'),
                cell: (row) => {
                  const info = groupInfo.get(row.group)
                  return (
                    <div className='flex flex-wrap items-center gap-1.5'>
                      <GroupBadge group={row.group} />
                      {!info && (
                        <StatusBadge
                          label={t('Not in pricing table')}
                          variant='warning'
                          copyable={false}
                        />
                      )}
                      {info && (
                        <StatusBadge
                          label={
                            info.usable
                              ? t('Via user group')
                              : t('Granted individually')
                          }
                          variant={info.usable ? 'neutral' : 'success'}
                          copyable={false}
                        />
                      )}
                    </div>
                  )
                },
              },
              {
                id: 'base',
                header: t('Normal ratio'),
                cell: (row) => {
                  const info = groupInfo.get(row.group)
                  return info ? (
                    <GroupMultiplierBadge ratio={info.base_ratio} />
                  ) : (
                    '—'
                  )
                },
              },
              {
                id: 'ratio',
                header: t('Exclusive ratio'),
                cell: (row) => {
                  const rowInvalid = parseRatio(row.ratio) === undefined
                  return (
                    <div className='space-y-1'>
                      <Input
                        type='number'
                        inputMode='decimal'
                        min={0}
                        step='any'
                        value={row.ratio}
                        placeholder={t('Normal ratio')}
                        aria-label={t('Exclusive ratio of {{group}}', {
                          group: row.group,
                        })}
                        aria-invalid={rowInvalid}
                        className='w-28'
                        onChange={(event) =>
                          setDraft(
                            rows.map((item) =>
                              item.group === row.group
                                ? { ...item, ratio: event.target.value }
                                : item
                            )
                          )
                        }
                      />
                      {rowInvalid && (
                        <p className='text-destructive text-xs'>
                          {t('Enter a ratio of 0 or more')}
                        </p>
                      )}
                    </div>
                  )
                },
              },
              {
                id: 'actions',
                header: t('Actions'),
                className: 'text-right',
                cellClassName: 'text-right',
                cell: (row) => (
                  <Button
                    type='button'
                    variant='ghost'
                    size='icon'
                    aria-label={t('Remove {{group}}', { group: row.group })}
                    onClick={() =>
                      setDraft(rows.filter((item) => item.group !== row.group))
                    }
                  >
                    <Trash2 className='h-4 w-4' />
                  </Button>
                ),
              },
            ]}
          />
        </div>

        <SheetFooter className={sideDrawerFooterClassName()}>
          <SheetClose render={<Button variant='outline' />}>
            {t('Cancel')}
          </SheetClose>
          <Button
            type='button'
            onClick={handleSave}
            disabled={!data || !draft || invalid || saveMutation.isPending}
          >
            {saveMutation.isPending ? t('Saving...') : t('Save')}
          </Button>
        </SheetFooter>
      </SheetContent>
    </Sheet>
  )
}
