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
import type {
  ColumnDef,
  RowSelectionState,
  Table as TanStackTable,
} from '@tanstack/react-table'
import { ScanSearch, Square } from 'lucide-react'
import { useMemo, useState } from 'react'
import { useTranslation } from 'react-i18next'

import {
  DataTableBulkActions,
  DataTablePagination,
  DataTableView,
  useDataTable,
} from '@/components/data-table'
import { Dialog } from '@/components/dialog'
import { StatusBadge } from '@/components/status-badge'
import { Button } from '@/components/ui/button'
import { Checkbox } from '@/components/ui/checkbox'
import { Input } from '@/components/ui/input'
import {
  Tooltip,
  TooltipContent,
  TooltipTrigger,
} from '@/components/ui/tooltip'
import { DegradationControls } from '@/features/status-check/degradation-controls'
import {
  degradationConfig,
  isAstraModel,
  type DegradationModelConfig,
} from '@/features/status-check/lib/degradation'

import { CHANNEL_TYPE_GROUP_REFERENCE } from '../../constants'
import {
  useDegradationChecks,
  type DegradationCheck,
} from '../../hooks/use-degradation-checks'
import { useReferencedGroupModels } from '../../hooks/use-referenced-group-models'
import { parseChannelOtherSettings } from '../../lib'
import { parseModelsList } from '../../lib/channel-utils'
import type { Channel } from '../../types'
import {
  DegradationResultCell,
  DegradationStatusCell,
} from './degradation-check-cells'

type ModelRow = { model: string }

const COLUMN_CLASS: Record<string, string> = {
  select: 'w-10 min-w-10',
  model: 'w-auto min-w-48 whitespace-nowrap',
  status: 'w-28 min-w-28 whitespace-nowrap',
  result: 'w-80 min-w-80 max-w-80 whitespace-normal',
  actions: 'bg-popover w-px whitespace-nowrap',
}

export function ChannelDegradationDialog(props: {
  channel: Channel
  onClose: () => void
}) {
  const { t } = useTranslation()
  const checks = useDegradationChecks(props.channel.id)
  const [settings, setSettings] = useState<DegradationModelConfig>(() =>
    degradationConfig('', 'auto')
  )
  const [searchTerm, setSearchTerm] = useState('')
  const [rowSelection, setRowSelection] = useState<RowSelectionState>({})
  const [pagination, setPagination] = useState({ pageIndex: 0, pageSize: 30 })

  const configuredModels = useMemo(
    () => [...new Set(parseModelsList(props.channel.models))],
    [props.channel.models]
  )
  // A group reference with an empty list serves its referenced groups'
  // models, as in the channel test dialog.
  const servesReferencedGroupModels =
    props.channel.type === CHANNEL_TYPE_GROUP_REFERENCE &&
    configuredModels.length === 0
  const referenceGroups = useMemo(
    () => parseChannelOtherSettings(props.channel.settings).reference_groups,
    [props.channel.settings]
  )
  const referencedGroupModels = useReferencedGroupModels(
    referenceGroups,
    servesReferencedGroupModels
  )
  const channelModels = servesReferencedGroupModels
    ? referencedGroupModels
    : configuredModels
  const hasAstraModels = channelModels.some(isAstraModel)
  const method = settings.method ?? 'auto'
  // The Astra test only applies to 6.3 Astra models.
  const models = useMemo(
    () =>
      method === 'astra' ? channelModels.filter(isAstraModel) : channelModels,
    [channelModels, method]
  )
  const filteredModels = useMemo(() => {
    const keyword = searchTerm.trim().toLowerCase()
    if (!keyword) return models
    return models.filter((model) => model.toLowerCase().includes(keyword))
  }, [models, searchTerm])
  const tableData = useMemo<ModelRow[]>(
    () => filteredModels.map((model) => ({ model })),
    [filteredModels]
  )
  const defaultModel = props.channel.test_model?.trim()

  const configFor = (model: string) =>
    degradationConfig(model, method, settings.effort)
  const runBatch = (batch: string[]) => {
    setRowSelection({})
    void checks.runBatch(batch.map(configFor))
  }

  let hint = t('The candy test expects the answer 21.')
  if (method === 'auto') {
    hint = t(
      'Fingerprints each model. 6.3 Astra models run the Astra test first and switch to fingerprint detection if it fails.'
    )
  } else if (method === 'astra') {
    hint = `${t(
      'Checks whether the Responses API accepts reasoning.effort = disabled.'
    )} ${t('Only 6.3 Astra models can run this test.')}`
  } else if (method === 'fingerprint') {
    hint = t(
      'Dubias compares three samples with its reference models. Each failed sample is retried once. Matches are estimates.'
    )
  }

  const columns: ColumnDef<ModelRow>[] = [
    {
      id: 'select',
      header: ({ table }) => (
        <Checkbox
          checked={table.getIsAllRowsSelected()}
          indeterminate={
            table.getIsSomeRowsSelected() && !table.getIsAllRowsSelected()
          }
          onCheckedChange={(value) => table.toggleAllRowsSelected(!!value)}
          aria-label={t('Select all models')}
        />
      ),
      cell: ({ row }) => (
        <Checkbox
          checked={row.getIsSelected()}
          onCheckedChange={(value) => row.toggleSelected(!!value)}
          aria-label={t('Select model {{model}}', {
            model: row.original.model,
          })}
        />
      ),
      enableSorting: false,
      enableHiding: false,
    },
    {
      accessorKey: 'model',
      header: t('Model'),
      cell: ({ row }) => (
        <div className='flex w-max items-center gap-2 whitespace-nowrap'>
          <span className='font-medium' title={row.original.model}>
            {row.original.model}
          </span>
          {row.original.model === defaultModel && (
            <StatusBadge
              label={t('Default')}
              variant='info'
              size='sm'
              copyable={false}
            />
          )}
        </div>
      ),
    },
    {
      id: 'status',
      header: t('Status'),
      cell: ({ row }) => (
        <DegradationStatusCell check={checks.checks[row.original.model]} />
      ),
      enableSorting: false,
    },
    {
      id: 'result',
      header: t('Result'),
      cell: ({ row }) => (
        <DegradationResultCell check={checks.checks[row.original.model]} />
      ),
      enableSorting: false,
    },
    {
      id: 'actions',
      header: t('Actions'),
      cell: ({ row }) => (
        <DegradationRowAction
          model={row.original.model}
          check={checks.checks[row.original.model]}
          disabled={checks.isBatchRunning}
          onRun={() => void checks.run(configFor(row.original.model))}
          onCancel={() => checks.cancel(row.original.model)}
        />
      ),
      enableSorting: false,
    },
  ]

  const { table } = useDataTable({
    data: tableData,
    columns,
    rowSelection,
    pagination,
    enableRowSelection: true,
    getRowId: (row) => row.model,
    onRowSelectionChange: setRowSelection,
    onPaginationChange: setPagination,
    withFilteredRowModel: false,
    withSortedRowModel: false,
    withFacetedRowModel: false,
  })

  return (
    <Dialog
      open
      onOpenChange={(open) => {
        if (!open) props.onClose()
      }}
      title={
        <span className='inline-flex max-w-full min-w-0 items-center gap-1.5'>
          <span className='shrink-0'>{t('Model degradation detection')}:</span>
          <span className='min-w-0 truncate'>{props.channel.name}</span>
        </span>
      }
      contentClassName='max-h-[min(90dvh,var(--dialog-available-height))] overflow-y-auto sm:max-w-4xl'
      contentHeight='auto'
      bodyClassName='space-y-4'
      initialFocus={false}
      footer={
        <Button variant='outline' onClick={props.onClose}>
          {t('Close')}
        </Button>
      }
    >
      <div className='max-h-[78vh] space-y-4 overflow-y-auto py-4 pr-1'>
        <div className='space-y-2'>
          <DegradationControls
            value={settings}
            astraAvailable={hasAstraModels}
            disabled={checks.isChecking}
            onChange={setSettings}
          />
          <p className='text-muted-foreground text-xs'>{hint}</p>
        </div>

        <div className='space-y-3 max-sm:has-[div[role="toolbar"]]:pb-16'>
          <div className='flex flex-col gap-3 sm:flex-row sm:items-start sm:justify-between'>
            <div className='min-w-0 space-y-2'>
              <p className='text-sm font-medium'>{t('Channel models')}</p>
              <p className='text-muted-foreground text-xs'>
                {t('Select models to run batch tests.')}
              </p>
              {checks.isBatchRunning ? (
                <Button variant='outline' size='sm' onClick={checks.stopAll}>
                  {t('Stop testing')}
                </Button>
              ) : (
                <Button
                  size='sm'
                  onClick={() => runBatch(filteredModels)}
                  disabled={checks.isChecking || filteredModels.length === 0}
                >
                  {searchTerm.trim()
                    ? t('Test {{count}} matching models', {
                        count: filteredModels.length,
                      })
                    : t('Test all {{count}} models', {
                        count: filteredModels.length,
                      })}
                </Button>
              )}
            </div>
            <Input
              placeholder={t('Filter models...')}
              value={searchTerm}
              onChange={(event) => {
                setSearchTerm(event.target.value)
                setPagination((prev) => ({ ...prev, pageIndex: 0 }))
              }}
              className='sm:w-64'
            />
          </div>

          <div className='space-y-3'>
            <DataTableView
              table={table}
              containerClassName='rounded-md'
              containerProps={{
                role: 'region',
                'aria-label': t('Channel models'),
              }}
              tableContainerClassName='max-h-90 overflow-auto **:data-[slot=table-container]:overflow-visible'
              tableClassName='w-max min-w-full table-auto'
              pinnedColumns={[
                {
                  columnId: 'actions',
                  side: 'right',
                  cellClassName: 'bg-popover',
                },
              ]}
              colgroup={
                <colgroup>
                  <col className='w-10 min-w-10' />
                  <col className='w-auto' />
                  <col className='w-28' />
                  <col className='w-80' />
                  <col className='w-px' />
                </colgroup>
              }
              getColumnClassName={(columnId) => COLUMN_CLASS[columnId]}
              emptyContent={
                channelModels.length
                  ? t('No models matched your search.')
                  : t('This channel has no configured models.')
              }
              emptyCellClassName='text-muted-foreground h-16 text-center text-sm'
            />
            <DataTablePagination table={table} />
          </div>

          <DegradationBulkActions
            table={table}
            disabled={checks.isChecking}
            onRun={runBatch}
          />
        </div>
      </div>
    </Dialog>
  )
}

function DegradationRowAction(props: {
  model: string
  check?: DegradationCheck
  disabled: boolean
  onRun: () => void
  onCancel: () => void
}) {
  const { t } = useTranslation()
  const checking = props.check?.status === 'checking'
  const label = checking ? t('Stop testing') : t('Run check')

  return (
    <Tooltip>
      <TooltipTrigger
        render={
          <Button
            variant='ghost'
            size='icon-sm'
            onClick={checking ? props.onCancel : props.onRun}
            disabled={props.disabled}
            aria-label={`${label}: ${props.model}`}
          />
        }
      >
        {checking ? (
          <Square className='size-3.5 fill-current' />
        ) : (
          <ScanSearch className='size-4' />
        )}
      </TooltipTrigger>
      <TooltipContent>{label}</TooltipContent>
    </Tooltip>
  )
}

function DegradationBulkActions(props: {
  table: TanStackTable<ModelRow>
  disabled: boolean
  onRun: (models: string[]) => void
}) {
  const { t } = useTranslation()
  const selected = props.table
    .getFilteredSelectedRowModel()
    .rows.map((row) => row.original.model)

  return (
    <DataTableBulkActions table={props.table} entityName='model'>
      <Button
        size='sm'
        onClick={() => props.onRun(selected)}
        disabled={props.disabled || selected.length === 0}
      >
        <ScanSearch data-icon='inline-start' />
        {t('Test selected models')}
      </Button>
    </DataTableBulkActions>
  )
}
