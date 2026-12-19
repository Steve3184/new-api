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
import {
  AlertTriangle,
  ChevronDown,
  GripVertical,
  Info,
  Plus,
  Trash2,
} from 'lucide-react'
import {
  useState,
  useMemo,
  useEffect,
  useCallback,
  memo,
  type ReactNode,
} from 'react'
import { useTranslation } from 'react-i18next'

import { StaticDataTable } from '@/components/data-table/static/static-data-table'
import { StaticRowActions } from '@/components/data-table/static/static-row-actions'
import { Dialog } from '@/components/dialog'
import {
  sideDrawerContentClassName,
  sideDrawerFormClassName,
  sideDrawerHeaderClassName,
} from '@/components/drawer-layout'
import { LobeIconField } from '@/components/lobe-icon-field'
import { SortableChipList } from '@/components/sortable-chip-list'
import { StatusBadge } from '@/components/status-badge'
import { Button } from '@/components/ui/button'
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from '@/components/ui/card'
import { Checkbox } from '@/components/ui/checkbox'
import {
  Collapsible,
  CollapsibleContent,
  CollapsibleTrigger,
} from '@/components/ui/collapsible'
import { Combobox } from '@/components/ui/combobox'
import { Field, FieldError } from '@/components/ui/field'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import {
  Sheet,
  SheetContent,
  SheetDescription,
  SheetHeader,
  SheetTitle,
} from '@/components/ui/sheet'
import { Textarea } from '@/components/ui/textarea'
import { useDragReorder } from '@/hooks/use-drag-reorder'

import { safeJsonParse } from '../utils/json-parser'

type GroupRatioVisualEditorProps = {
  groupRatio: string
  topupGroupRatio: string
  userUsableGroups: string
  modelSquareVisibleGroups: string
  modelSquareGroupCategories: string
  modelSquareGroupCategoryIcons: string
  /** JSON array of the categorized groups in model square order. */
  modelSquareGroupCategoryOrder: string
  groupGroupRatio: string
  groupModelRatio: string
  autoGroups: string
  maxTokenAutoGroupsField: ReactNode
  groupSpecialUsableGroup: string
  groupRetryTimes: string
  onChange: (field: string, value: string) => void
}

type GroupPricingRow = {
  _id: string
  name: string
  ratio: string
  topupRatio: string
  retryTimes: string
  selectable: boolean
  modelSquareVisible: boolean
  description: string
}

type GroupCategoryRow = {
  _id: string
  name: string
  /** Lobe icon key shown before the category heading; empty for none. */
  icon: string
  groups: string[]
}

type RegistryEntry = {
  name: string
  ratio: number
}

const sectionCardClassName =
  'relative shadow-sm ring-0 before:pointer-events-none before:absolute before:inset-0 before:rounded-xl before:border before:border-border/90'
const sectionHeaderClassName = 'border-b bg-muted/20'

let groupPricingIdCounter = 0
function createGroupPricingId() {
  groupPricingIdCounter += 1
  return `gpr_${groupPricingIdCounter}`
}

let groupCategoryIdCounter = 0
function createGroupCategoryId() {
  groupCategoryIdCounter += 1
  return `gcat_${groupCategoryIdCounter}`
}

function normalizeRatio(value: unknown): number {
  const parsed = Number(value)
  return Number.isFinite(parsed) ? parsed : 1
}

function parseRatioMap(value: string): Record<string, number> {
  return safeJsonParse<Record<string, number>>(value, {
    fallback: {},
    silent: true,
  })
}

function parseUsableMap(value: string): Record<string, string> {
  return safeJsonParse<Record<string, string>>(value, {
    fallback: {},
    silent: true,
  })
}

function parseVisibleGroups(value: string): string[] {
  const parsed = safeJsonParse<unknown>(value, { fallback: [], silent: true })
  if (Array.isArray(parsed)) {
    return parsed.filter((item): item is string => typeof item === 'string')
  }
  if (parsed && typeof parsed === 'object') return Object.keys(parsed)
  return []
}

function parseVisibleGroupDescriptions(value: string): Record<string, string> {
  const parsed = safeJsonParse<unknown>(value, { fallback: {}, silent: true })
  if (!parsed || typeof parsed !== 'object' || Array.isArray(parsed)) return {}
  return Object.fromEntries(
    Object.entries(parsed).filter(
      ([, description]) => typeof description === 'string'
    )
  )
}

// Reads the group name -> category name map with the same trimming and
// blank-entry rules the backend applies on save.
function parseGroupCategories(value: string): Record<string, string> {
  const parsed = safeJsonParse<unknown>(value, { fallback: {}, silent: true })
  if (!parsed || typeof parsed !== 'object' || Array.isArray(parsed)) return {}
  const entries: [string, string][] = []
  for (const [group, category] of Object.entries(parsed)) {
    if (typeof category !== 'string') continue
    const groupName = group.trim()
    const categoryName = category.trim()
    if (groupName && categoryName) entries.push([groupName, categoryName])
  }
  return Object.fromEntries(entries)
}

// Case-insensitive name order, matching the backend's fallback for groups
// that have no saved position yet.
function compareCategoryNames(a: string, b: string): number {
  const lowerA = a.toLowerCase()
  const lowerB = b.toLowerCase()
  if (lowerA !== lowerB) return lowerA < lowerB ? -1 : 1
  if (a === b) return 0
  return a < b ? -1 : 1
}

// Reads the saved order of categorized groups (a JSON array of group names).
function parseGroupCategoryOrder(value: string): string[] {
  const parsed = safeJsonParse<unknown>(value, { fallback: [], silent: true })
  if (!Array.isArray(parsed)) return []
  return parsed
    .filter((item): item is string => typeof item === 'string')
    .map((item) => item.trim())
    .filter(Boolean)
}

// Rows follow the saved order: a category sits where its first group is
// listed. Groups without a saved position follow, by category then group name.
function buildGroupCategoryRows(
  value: string,
  iconsValue: string,
  orderValue: string
): GroupCategoryRow[] {
  const categories = parseGroupCategories(value)
  const icons = parseGroupCategories(iconsValue)
  const ordered = new Set(
    parseGroupCategoryOrder(orderValue).filter((group) =>
      Object.hasOwn(categories, group)
    )
  )
  const unordered = Object.keys(categories)
    .filter((group) => !ordered.has(group))
    .sort(
      (a, b) =>
        compareCategoryNames(categories[a], categories[b]) ||
        compareCategoryNames(a, b)
    )
  const rowsByName = new Map<string, GroupCategoryRow>()
  for (const group of [...ordered, ...unordered]) {
    const category = categories[group]
    const row = rowsByName.get(category)
    if (row) {
      row.groups.push(group)
      continue
    }
    rowsByName.set(category, {
      _id: createGroupCategoryId(),
      name: category,
      icon: icons[category] ?? '',
      groups: [group],
    })
  }
  return [...rowsByName.values()]
}

// Keys are sorted the way the backend stores the map, so an edit that ends
// where it started yields the saved value again instead of a reordered one.
function serializeGroupCategoryRows(
  rows: GroupCategoryRow[]
): Record<string, string> {
  const entries: [string, string][] = []
  for (const row of rows) {
    const name = row.name.trim()
    if (!name) continue
    for (const group of row.groups) {
      const groupName = group.trim()
      if (groupName) entries.push([groupName, name])
    }
  }
  entries.sort(([a], [b]) => {
    if (a === b) return 0
    return a < b ? -1 : 1
  })
  return Object.fromEntries(entries)
}

// Only categories that are saved (named, with groups) keep their icon.
function serializeGroupCategoryIcons(
  rows: GroupCategoryRow[]
): Record<string, string> {
  const entries: [string, string][] = []
  for (const row of rows) {
    const name = row.name.trim()
    const icon = row.icon.trim()
    if (!name || !icon || !row.groups.some((group) => group.trim())) continue
    entries.push([name, icon])
  }
  entries.sort(([a], [b]) => {
    if (a === b) return 0
    return a < b ? -1 : 1
  })
  return Object.fromEntries(entries)
}

// Groups of the saved categories in the order they are shown, which the
// model square follows for categories and the groups inside them.
function serializeGroupCategoryOrder(rows: GroupCategoryRow[]): string[] {
  const order: string[] = []
  for (const row of rows) {
    if (!row.name.trim()) continue
    for (const group of row.groups) {
      const groupName = group.trim()
      if (groupName && !order.includes(groupName)) order.push(groupName)
    }
  }
  return order
}

function groupCategorySignature(rows: GroupCategoryRow[]): string {
  return JSON.stringify([
    serializeGroupCategoryRows(rows),
    serializeGroupCategoryIcons(rows),
    serializeGroupCategoryOrder(rows),
  ])
}

function parseNestedRatioMap(
  value: string
): Record<string, Record<string, number>> {
  return safeJsonParse<Record<string, Record<string, number>>>(value, {
    fallback: {},
    silent: true,
  })
}

function buildGroupPricingRows(
  groupRatio: string,
  userUsableGroups: string,
  modelSquareVisibleGroups: string,
  topupGroupRatio: string,
  groupRetryTimes: string
): GroupPricingRow[] {
  const ratioMap = parseRatioMap(groupRatio)
  const usableMap = parseUsableMap(userUsableGroups)
  const visibleGroups = new Set(parseVisibleGroups(modelSquareVisibleGroups))
  const visibleDescriptions = parseVisibleGroupDescriptions(
    modelSquareVisibleGroups
  )
  const topupMap = parseRatioMap(topupGroupRatio)
  const retryTimesMap = parseRatioMap(groupRetryTimes)
  const names = new Set([
    ...Object.keys(ratioMap),
    ...Object.keys(usableMap),
    ...Object.keys(topupMap),
    ...Object.keys(retryTimesMap),
    ...visibleGroups,
  ])

  return [...names].map((name) => ({
    _id: createGroupPricingId(),
    name,
    ratio: String(normalizeRatio(ratioMap[name])),
    topupRatio: Object.hasOwn(topupMap, name) ? String(topupMap[name]) : '',
    retryTimes: Object.hasOwn(retryTimesMap, name)
      ? String(retryTimesMap[name])
      : '',
    selectable: Object.hasOwn(usableMap, name),
    modelSquareVisible: visibleGroups.has(name),
    description: String(usableMap[name] ?? visibleDescriptions[name] ?? ''),
  }))
}

function serializeGroupPricingRows(rows: GroupPricingRow[]) {
  const groupRatio: Record<string, number> = {}
  const userUsableGroups: Record<string, string> = {}
  const topupGroupRatio: Record<string, number> = {}
  const groupRetryTimes: Record<string, number> = {}
  const modelSquareVisibleGroups: string[] = []

  for (const row of rows) {
    const name = row.name.trim()
    if (!name) continue
    groupRatio[name] = normalizeRatio(row.ratio)
    if (row.selectable) {
      userUsableGroups[name] = row.description
    }
    if (row.modelSquareVisible) {
      modelSquareVisibleGroups.push(name)
    }
    const topup = row.topupRatio.trim()
    if (topup !== '' && Number.isFinite(Number(topup))) {
      topupGroupRatio[name] = Number(topup)
    }
    const retries = row.retryTimes.trim()
    if (retries !== '' && Number.isFinite(Number(retries))) {
      groupRetryTimes[name] = Number(retries)
    }
  }

  const visibleDescriptions = Object.fromEntries(
    rows
      .filter(
        (row) =>
          row.modelSquareVisible &&
          !row.selectable &&
          row.description.trim() !== ''
      )
      .map((row) => [row.name.trim(), row.description])
  )
  return {
    GroupRatio: JSON.stringify(groupRatio, null, 2),
    UserUsableGroups: JSON.stringify(userUsableGroups, null, 2),
    TopupGroupRatio: JSON.stringify(topupGroupRatio, null, 2),
    GroupRetryTimes: JSON.stringify(groupRetryTimes, null, 2),
    ModelSquareVisibleGroups: JSON.stringify(
      Object.keys(visibleDescriptions).length > 0
        ? Object.fromEntries(
            modelSquareVisibleGroups.map((name) => [
              name,
              visibleDescriptions[name] ?? '',
            ])
          )
        : modelSquareVisibleGroups,
      null,
      2
    ),
  }
}

function groupPricingSignature(rows: GroupPricingRow[]): string {
  const serialized = serializeGroupPricingRows(rows)
  return JSON.stringify({
    groupRatio: parseRatioMap(serialized.GroupRatio),
    userUsableGroups: parseUsableMap(serialized.UserUsableGroups),
    topupGroupRatio: parseRatioMap(serialized.TopupGroupRatio),
    groupRetryTimes: parseRatioMap(serialized.GroupRetryTimes),
    modelSquareVisibleGroups: parseVisibleGroups(
      serialized.ModelSquareVisibleGroups
    ),
    modelSquareGroupDescriptions: parseVisibleGroupDescriptions(
      serialized.ModelSquareVisibleGroups
    ),
  })
}

function sourceGroupPricingSignature(
  groupRatio: string,
  userUsableGroups: string,
  topupGroupRatio: string,
  groupRetryTimes: string,
  modelSquareVisibleGroups: string
): string {
  return JSON.stringify({
    groupRatio: parseRatioMap(groupRatio),
    userUsableGroups: parseUsableMap(userUsableGroups),
    topupGroupRatio: parseRatioMap(topupGroupRatio),
    groupRetryTimes: parseRatioMap(groupRetryTimes),
    modelSquareVisibleGroups: parseVisibleGroups(modelSquareVisibleGroups),
    modelSquareGroupDescriptions: parseVisibleGroupDescriptions(
      modelSquareVisibleGroups
    ),
  })
}

type GroupNameSelectProps = {
  options: string[]
  value: string | null
  placeholder: string
  onValueChange: (value: string) => void
  className?: string
}

function GroupNameSelect(props: GroupNameSelectProps) {
  const options = useMemo(() => {
    if (props.value && !props.options.includes(props.value)) {
      return [props.value, ...props.options]
    }
    return props.options
  }, [props.options, props.value])

  return (
    <Combobox
      options={options.map((name) => ({ value: name, label: name }))}
      value={props.value}
      onValueChange={(value) => {
        if (value) props.onValueChange(value)
      }}
      className={props.className ?? 'w-48'}
      placeholder={props.placeholder}
      aria-label={props.placeholder}
    />
  )
}

export const GroupRatioVisualEditor = memo(function GroupRatioVisualEditor({
  groupRatio,
  topupGroupRatio,
  userUsableGroups,
  modelSquareVisibleGroups,
  modelSquareGroupCategories,
  modelSquareGroupCategoryIcons,
  modelSquareGroupCategoryOrder,
  groupGroupRatio,
  groupModelRatio,
  autoGroups,
  maxTokenAutoGroupsField,
  groupSpecialUsableGroup,
  groupRetryTimes,
  onChange,
}: GroupRatioVisualEditorProps) {
  const { t } = useTranslation()
  const [detailGroup, setDetailGroup] = useState<string | null>(null)

  const registry = useMemo<RegistryEntry[]>(() => {
    const ratioMap = parseRatioMap(groupRatio)
    const usableMap = parseUsableMap(userUsableGroups)
    const topupMap = parseRatioMap(topupGroupRatio)
    const retryTimesMap = parseRatioMap(groupRetryTimes)
    const names = new Set([
      ...Object.keys(ratioMap),
      ...Object.keys(usableMap),
      ...Object.keys(topupMap),
      ...Object.keys(retryTimesMap),
    ])
    return [...names].map((name) => ({
      name,
      ratio: normalizeRatio(ratioMap[name]),
    }))
  }, [groupRatio, userUsableGroups, topupGroupRatio, groupRetryTimes])

  const registryNames = useMemo(
    () => registry.map((entry) => entry.name),
    [registry]
  )

  // Auto groups
  const autoGroupsList = useMemo(() => {
    return safeJsonParse<string[]>(autoGroups, {
      fallback: [],
      context: 'auto groups',
    })
  }, [autoGroups])

  const handleAutoGroupAdd = useCallback(
    (name: string) => {
      if (autoGroupsList.includes(name)) return
      onChange('AutoGroups', JSON.stringify([...autoGroupsList, name], null, 2))
    },
    [autoGroupsList, onChange]
  )

  const handleAutoGroupsChange = useCallback(
    (list: string[]) => {
      onChange('AutoGroups', JSON.stringify(list, null, 2))
    },
    [onChange]
  )

  const autoGroupCandidates = useMemo(
    () => registryNames.filter((name) => !autoGroupsList.includes(name)),
    [registryNames, autoGroupsList]
  )
  const unknownAutoGroups = autoGroupsList.filter(
    (name) => !registryNames.includes(name)
  )

  return (
    <div className='space-y-4'>
      <GroupPricingTable
        groupRatio={groupRatio}
        userUsableGroups={userUsableGroups}
        modelSquareVisibleGroups={modelSquareVisibleGroups}
        topupGroupRatio={topupGroupRatio}
        groupRetryTimes={groupRetryTimes}
        onChange={onChange}
        onShowDetail={setDetailGroup}
      />

      <GroupCategoryCard
        groups={registryNames}
        value={modelSquareGroupCategories}
        iconsValue={modelSquareGroupCategoryIcons}
        orderValue={modelSquareGroupCategoryOrder}
        onChange={onChange}
      />

      <GroupOverrideRules
        kind='group'
        registry={registry}
        value={groupGroupRatio}
        onChange={onChange}
      />

      <GroupOverrideRules
        kind='model'
        registry={registry}
        value={groupModelRatio}
        onChange={onChange}
      />

      {/* Auto Groups */}
      <Card className={sectionCardClassName}>
        <CardHeader className={sectionHeaderClassName}>
          <CardTitle>{t('Auto assignment order')}</CardTitle>
          <CardDescription>
            {t(
              'Priority order for tokens in the auto group. The system tries groups in the numbered order, from first to last.'
            )}
          </CardDescription>
        </CardHeader>
        <CardContent>
          <div className='space-y-4'>
            {maxTokenAutoGroupsField}
            <div className='flex flex-wrap items-center justify-between gap-2'>
              <GroupNameSelect
                options={autoGroupCandidates}
                value={null}
                placeholder={t('Add group')}
                onValueChange={handleAutoGroupAdd}
              />
              {autoGroupsList.length > 1 && (
                <p className='text-muted-foreground text-xs'>
                  {t('Drag or use the arrow keys to reorder')}
                </p>
              )}
            </div>
            {autoGroupsList.length > 0 && (
              <div className='bg-muted/20 space-y-2 rounded-lg border p-3'>
                <SortableChipList
                  chain
                  aria-label={t('Auto assignment order')}
                  items={autoGroupsList}
                  onReorder={handleAutoGroupsChange}
                  onRemove={(group) =>
                    handleAutoGroupsChange(
                      autoGroupsList.filter((item) => item !== group)
                    )
                  }
                  getWarning={(group) =>
                    registryNames.includes(group)
                      ? undefined
                      : t('Not in pricing table')
                  }
                />
                {unknownAutoGroups.length > 0 && (
                  <p className='text-destructive text-xs'>
                    {t('Not in pricing table: {{names}}', {
                      names: unknownAutoGroups.join(', '),
                    })}
                  </p>
                )}
              </div>
            )}
          </div>
        </CardContent>
      </Card>

      <GroupDetailSheet
        groupName={detailGroup}
        onOpenChange={(open) => {
          if (!open) setDetailGroup(null)
        }}
        registry={registry}
        topupGroupRatio={topupGroupRatio}
        userUsableGroups={userUsableGroups}
        groupGroupRatio={groupGroupRatio}
        modelSquareGroupCategories={modelSquareGroupCategories}
        autoGroups={autoGroupsList}
        groupSpecialUsableGroup={groupSpecialUsableGroup}
      />
    </div>
  )
})

type GroupPricingTableProps = {
  groupRatio: string
  userUsableGroups: string
  modelSquareVisibleGroups: string
  topupGroupRatio: string
  groupRetryTimes: string
  onChange: (field: string, value: string) => void
  onShowDetail: (name: string) => void
}

function GroupPricingTable({
  groupRatio,
  userUsableGroups,
  topupGroupRatio,
  groupRetryTimes,
  modelSquareVisibleGroups,
  onChange,
  onShowDetail,
}: GroupPricingTableProps) {
  const { t } = useTranslation()
  const [rows, setRows] = useState<GroupPricingRow[]>(() =>
    buildGroupPricingRows(
      groupRatio,
      userUsableGroups,
      modelSquareVisibleGroups,
      topupGroupRatio,
      groupRetryTimes
    )
  )

  useEffect(() => {
    const incomingSignature = sourceGroupPricingSignature(
      groupRatio,
      userUsableGroups,
      topupGroupRatio,
      groupRetryTimes,
      modelSquareVisibleGroups
    )
    setRows((currentRows) => {
      if (groupPricingSignature(currentRows) === incomingSignature) {
        return currentRows
      }
      return buildGroupPricingRows(
        groupRatio,
        userUsableGroups,
        modelSquareVisibleGroups,
        topupGroupRatio,
        groupRetryTimes
      )
    })
  }, [
    groupRatio,
    userUsableGroups,
    modelSquareVisibleGroups,
    topupGroupRatio,
    groupRetryTimes,
  ])

  const emitRows = useCallback(
    (nextRows: GroupPricingRow[]) => {
      setRows(nextRows)
      const serialized = serializeGroupPricingRows(nextRows)
      onChange('GroupRatio', serialized.GroupRatio)
      onChange('UserUsableGroups', serialized.UserUsableGroups)
      onChange('TopupGroupRatio', serialized.TopupGroupRatio)
      onChange('GroupRetryTimes', serialized.GroupRetryTimes)
      onChange('ModelSquareVisibleGroups', serialized.ModelSquareVisibleGroups)
    },
    [onChange]
  )

  const updateRow = useCallback(
    (
      id: string,
      field: Exclude<keyof GroupPricingRow, '_id'>,
      value: string | number | boolean
    ) => {
      emitRows(
        rows.map((row) => (row._id === id ? { ...row, [field]: value } : row))
      )
    },
    [emitRows, rows]
  )

  const addRow = useCallback(() => {
    const existingNames = new Set(rows.map((row) => row.name))
    let index = 1
    let name = `group_${index}`
    while (existingNames.has(name)) {
      index += 1
      name = `group_${index}`
    }
    emitRows([
      {
        _id: createGroupPricingId(),
        name,
        ratio: '1',
        topupRatio: '',
        retryTimes: '',
        selectable: true,
        modelSquareVisible: false,
        description: '',
      },
      ...rows,
    ])
  }, [emitRows, rows])

  const removeRow = useCallback(
    (id: string) => {
      emitRows(rows.filter((row) => row._id !== id))
    },
    [emitRows, rows]
  )

  const duplicateNames = useMemo(() => {
    const counts = new Map<string, number>()
    for (const row of rows) {
      const name = row.name.trim()
      if (!name) continue
      counts.set(name, (counts.get(name) ?? 0) + 1)
    }
    return [...counts.entries()]
      .filter(([, count]) => count > 1)
      .map(([name]) => name)
  }, [rows])

  return (
    <Card className={sectionCardClassName}>
      <CardHeader className={sectionHeaderClassName}>
        <div className='flex flex-col gap-3 sm:flex-row sm:items-start sm:justify-between'>
          <div>
            <CardTitle>{t('Pricing groups')}</CardTitle>
            <CardDescription>
              {t(
                'All group names live here. Ratio applies when calls are billed as this group; top-up ratio applies to users whose account is in this group.'
              )}
            </CardDescription>
          </div>
          <Button onClick={addRow} size='sm' className='sm:self-start'>
            <Plus className='mr-2 h-4 w-4' />
            {t('Add group')}
          </Button>
        </div>
      </CardHeader>
      <CardContent>
        <div className='space-y-3'>
          <StaticDataTable
            data={rows}
            getRowKey={(row) => row._id}
            emptyClassName='text-muted-foreground h-20 text-sm'
            emptyContent={t('No groups yet. Add a group to get started.')}
            columns={[
              {
                id: 'group',
                header: t('Group name'),
                className: 'min-w-40',
                cell: (row) => (
                  <Input
                    aria-label={t('Group name')}
                    value={row.name}
                    onChange={(event) =>
                      updateRow(row._id, 'name', event.target.value)
                    }
                    aria-invalid={duplicateNames.includes(row.name.trim())}
                  />
                ),
              },
              {
                id: 'ratio',
                header: t('Ratio'),
                className: 'w-32 min-w-32',
                cell: (row) => (
                  <Input
                    type='number'
                    min={0}
                    step={0.0001}
                    value={row.ratio}
                    onChange={(event) =>
                      updateRow(row._id, 'ratio', event.target.value)
                    }
                  />
                ),
              },
              {
                id: 'topup-ratio',
                header: t('Top-up ratio'),
                className: 'w-32 min-w-32',
                cell: (row) => (
                  <Input
                    type='number'
                    min={0}
                    step={0.0001}
                    value={row.topupRatio}
                    placeholder={t('Not set')}
                    onChange={(event) =>
                      updateRow(row._id, 'topupRatio', event.target.value)
                    }
                  />
                ),
              },
              {
                id: 'retry-times',
                header: t('Retry Times'),
                className: 'w-32',
                cell: (row) => (
                  <Input
                    type='number'
                    min={0}
                    max={10}
                    step={1}
                    value={row.retryTimes}
                    placeholder={t('Inherit global')}
                    onChange={(event) =>
                      updateRow(row._id, 'retryTimes', event.target.value)
                    }
                  />
                ),
              },
              {
                id: 'selectable',
                header: t('User selectable'),
                className: 'w-28 text-center',
                cell: (row) => (
                  <div className='flex justify-center'>
                    <Checkbox
                      checked={row.selectable}
                      onCheckedChange={(checked) =>
                        updateRow(row._id, 'selectable', checked === true)
                      }
                      aria-label={t('User selectable')}
                    />
                  </div>
                ),
              },
              {
                id: 'model-square-visible',
                header: t('Model plaza visible'),
                className: 'w-32 text-center',
                cell: (row) => (
                  <div className='flex justify-center'>
                    <Checkbox
                      checked={row.modelSquareVisible}
                      onCheckedChange={(checked) =>
                        updateRow(
                          row._id,
                          'modelSquareVisible',
                          checked === true
                        )
                      }
                      aria-label={t('Model plaza visible')}
                    />
                  </div>
                ),
              },
              {
                id: 'description',
                header: t('Description'),
                className: 'min-w-56',
                cell: (row) => (
                  <Textarea
                    rows={Math.max(1, row.description.split('\n').length)}
                    className='max-h-none min-h-0 resize-y py-1.5'
                    value={row.description}
                    placeholder={t('Group description')}
                    onChange={(event) =>
                      updateRow(row._id, 'description', event.target.value)
                    }
                  />
                ),
              },
              {
                id: 'actions',
                header: t('Actions'),
                className: 'text-right',
                cellClassName: 'text-right',
                cell: (row) => (
                  <div className='flex justify-end gap-1'>
                    <Button
                      variant='ghost'
                      size='sm'
                      onClick={() => onShowDetail(row.name.trim())}
                      disabled={!row.name.trim()}
                      aria-label={t('Details')}
                    >
                      <Info className='h-4 w-4' />
                    </Button>
                    <Button
                      variant='ghost'
                      size='sm'
                      onClick={() => removeRow(row._id)}
                      aria-label={t('Delete')}
                    >
                      <Trash2 className='h-4 w-4' />
                    </Button>
                  </div>
                ),
              },
            ]}
          />

          {duplicateNames.length > 0 && (
            <p className='text-destructive text-sm'>
              {t('Duplicate group names: {{names}}', {
                names: duplicateNames.join(', '),
              })}
            </p>
          )}
        </div>
      </CardContent>
    </Card>
  )
}

const MAX_GROUP_CATEGORY_NAME_LENGTH = 32

type GroupCategoryCardProps = {
  groups: string[]
  value: string
  /** Category name -> Lobe icon key JSON. */
  iconsValue: string
  /** JSON array of the categorized groups in display order. */
  orderValue: string
  onChange: (field: string, value: string) => void
}

const categoryRowClassName =
  'data-[dragging]:opacity-50 data-[drop=after]:*:shadow-[inset_0_-2px_0_0_var(--primary)] data-[drop=before]:*:shadow-[inset_0_2px_0_0_var(--primary)]'

function GroupCategoryCard(props: GroupCategoryCardProps) {
  const { t } = useTranslation()
  const [rows, setRows] = useState<GroupCategoryRow[]>(() =>
    buildGroupCategoryRows(props.value, props.iconsValue, props.orderValue)
  )

  // Keep local rows (including unnamed or empty categories that are not
  // serialized) unless the incoming value really differs, e.g. after a JSON
  // edit or a reset.
  useEffect(() => {
    const incomingRows = buildGroupCategoryRows(
      props.value,
      props.iconsValue,
      props.orderValue
    )
    const incomingSignature = groupCategorySignature(incomingRows)
    setRows((currentRows) =>
      groupCategorySignature(currentRows) === incomingSignature
        ? currentRows
        : incomingRows
    )
  }, [props.value, props.iconsValue, props.orderValue])

  const emitRows = (nextRows: GroupCategoryRow[]) => {
    setRows(nextRows)
    props.onChange(
      'ModelSquareGroupCategories',
      JSON.stringify(serializeGroupCategoryRows(nextRows), null, 2)
    )
    props.onChange(
      'ModelSquareGroupCategoryIcons',
      JSON.stringify(serializeGroupCategoryIcons(nextRows), null, 2)
    )
    props.onChange(
      'ModelSquareGroupCategoryOrder',
      JSON.stringify(serializeGroupCategoryOrder(nextRows), null, 2)
    )
  }

  const updateRow = (
    id: string,
    patch: Partial<Omit<GroupCategoryRow, '_id'>>
  ) => {
    emitRows(rows.map((row) => (row._id === id ? { ...row, ...patch } : row)))
  }

  // A new category has no groups yet, so it does not change the saved value.
  const addRow = () => {
    setRows([
      ...rows,
      { _id: createGroupCategoryId(), name: '', icon: '', groups: [] },
    ])
  }

  const rowById = new Map(rows.map((row) => [row._id, row]))
  const rowReorder = useDragReorder({
    items: rows.map((row) => row._id),
    axis: 'vertical',
    followPointer: false,
    onReorder: (ids) => emitRows(ids.flatMap((id) => rowById.get(id) ?? [])),
    getLabel: (id) => rowById.get(id)?.name.trim() || t('Category name'),
  })

  const knownGroups = new Set(props.groups)
  const categoryIdByGroup = new Map<string, string>()
  const nameCounts = new Map<string, number>()
  for (const row of rows) {
    for (const group of row.groups) categoryIdByGroup.set(group, row._id)
    const name = row.name.trim()
    if (name) nameCounts.set(name, (nameCounts.get(name) ?? 0) + 1)
  }
  const duplicateNames = new Set(
    [...nameCounts.entries()]
      .filter(([, count]) => count > 1)
      .map(([name]) => name)
  )

  return (
    <Card className={sectionCardClassName}>
      <CardHeader className={sectionHeaderClassName}>
        <div className='flex flex-col gap-3 sm:flex-row sm:items-start sm:justify-between'>
          <div>
            <CardTitle>{t('Model plaza categories')}</CardTitle>
            <CardDescription>
              {t(
                'The model plaza group filter lists uncategorized groups first, then each category under its own heading in the order below. A group belongs to at most one category; categories without groups are not saved.'
              )}
            </CardDescription>
          </div>
          <Button onClick={addRow} size='sm' className='sm:self-start'>
            <Plus className='mr-2 h-4 w-4' />
            {t('Add category')}
          </Button>
        </div>
      </CardHeader>
      <CardContent>
        <StaticDataTable
          data={rows}
          getRowKey={(row) => row._id}
          getRowProps={(row) => rowReorder.getItemProps(row._id)}
          getRowClassName={() => categoryRowClassName}
          emptyClassName='text-muted-foreground h-20 text-sm'
          emptyContent={t(
            'No categories yet. All groups appear uncategorized in the model plaza.'
          )}
          columns={[
            {
              id: 'order',
              header: <span className='sr-only'>{t('Reorder')}</span>,
              className: 'w-10',
              cellClassName: 'align-top',
              cell: (row) => (
                <Button
                  type='button'
                  variant='ghost'
                  size='icon-sm'
                  className='text-muted-foreground cursor-grab touch-none active:cursor-grabbing'
                  aria-label={t('Drag {{group}} to reorder', {
                    group: row.name.trim() || t('Category name'),
                  })}
                  title={t('Drag or use the arrow keys to reorder')}
                  {...rowReorder.getHandleProps(row._id)}
                >
                  <GripVertical className='h-4 w-4' aria-hidden='true' />
                </Button>
              ),
            },
            {
              id: 'name',
              header: t('Category name'),
              className: 'w-56 min-w-44',
              cellClassName: 'align-top whitespace-normal',
              cell: (row) => {
                const name = row.name.trim()
                let error: string | null = null
                if (!name && row.groups.length > 0) {
                  error = t('Category name is required')
                } else if (duplicateNames.has(name)) {
                  error = t('Duplicate category names: {{names}}', {
                    names: name,
                  })
                }
                const errorId = `${row._id}-name-error`
                return (
                  <Field data-invalid={error !== null} className='gap-1.5'>
                    <Input
                      aria-label={t('Category name')}
                      value={row.name}
                      maxLength={MAX_GROUP_CATEGORY_NAME_LENGTH}
                      placeholder={t('Category name')}
                      aria-invalid={error !== null}
                      aria-describedby={error ? errorId : undefined}
                      onChange={(event) =>
                        updateRow(row._id, { name: event.target.value })
                      }
                    />
                    {error && (
                      <FieldError id={errorId} className='text-xs'>
                        {error}
                      </FieldError>
                    )}
                  </Field>
                )
              },
            },
            {
              id: 'icon',
              header: t('Icon'),
              className: 'w-72 min-w-60',
              cellClassName: 'align-top whitespace-normal',
              cell: (row) => (
                <LobeIconField
                  compact
                  allowReactIcons
                  aria-label={t('Category icon')}
                  value={row.icon}
                  onChange={(icon) => updateRow(row._id, { icon })}
                />
              ),
            },
            {
              id: 'groups',
              header: t('Groups'),
              className: 'min-w-72',
              cellClassName: 'align-top whitespace-normal',
              cell: (row) => {
                const missingGroups = row.groups.filter(
                  (group) => !knownGroups.has(group)
                )
                const candidates = props.groups.filter(
                  (group) =>
                    !row.groups.includes(group) &&
                    (categoryIdByGroup.get(group) ?? row._id) === row._id
                )
                return (
                  <div className='space-y-1.5'>
                    <div className='flex flex-wrap items-center gap-1.5'>
                      <SortableChipList
                        aria-label={t('Groups')}
                        items={row.groups}
                        onReorder={(groups) => updateRow(row._id, { groups })}
                        onRemove={(group) =>
                          updateRow(row._id, {
                            groups: row.groups.filter((item) => item !== group),
                          })
                        }
                        getWarning={(group) =>
                          knownGroups.has(group)
                            ? undefined
                            : t('Not in pricing table')
                        }
                      />
                      <GroupNameSelect
                        className='w-40'
                        options={candidates}
                        value={null}
                        placeholder={t('Add group')}
                        onValueChange={(group) =>
                          updateRow(row._id, {
                            groups: [...row.groups, group],
                          })
                        }
                      />
                    </div>
                    {missingGroups.length > 0 && (
                      <p className='text-destructive text-xs'>
                        {t('Not in pricing table: {{names}}', {
                          names: missingGroups.join(', '),
                        })}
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
              cellClassName: 'text-right align-top',
              cell: (row) => (
                <Button
                  variant='ghost'
                  size='sm'
                  onClick={() =>
                    emitRows(rows.filter((item) => item._id !== row._id))
                  }
                  aria-label={t('Delete')}
                >
                  <Trash2 className='h-4 w-4' />
                </Button>
              ),
            },
          ]}
        />
        <span role='status' aria-live='polite' className='sr-only'>
          {rowReorder.announcement}
        </span>
      </CardContent>
    </Card>
  )
}

type GroupOverride = {
  targetGroup: string
  ratio: number
}

/**
 * Rules keyed by group then by an inner key with a ratio. `group` edits the
 * special ratio rules (user group → billing group); `model` edits the group
 * model ratios (group → model rule).
 */
type GroupOverrideKind = 'group' | 'model'

type GroupOverrideRulesProps = {
  kind: GroupOverrideKind
  registry: RegistryEntry[]
  value: string
  onChange: (field: string, value: string) => void
}

function GroupOverrideRules({
  kind,
  registry,
  value,
  onChange,
}: GroupOverrideRulesProps) {
  const { t } = useTranslation()
  const isModelRules = kind === 'model'
  const copy = isModelRules
    ? {
        title: t('Group model ratios'),
        description: t(
          'Multiply the price of matching models in a group. Rules: vendor:<Vendor name>, <prefix>*, an exact model name, or * for all models. The most specific match wins: exact name > longest prefix > vendor > *. The rule ratio multiplies the group ratio; in subscription groups it sets how fast plan credits are used.'
        ),
        addOuter: t('Add group rules'),
        addOuterDescription: t('Choose a group to configure model rules for.'),
        outerLabel: t('Group name'),
        innerHeader: t('Model rule'),
      }
    : {
        title: t('Special ratio rules'),
        description: t(
          'Each rule reads as a sentence: users of one group pay a special ratio when billed as another group. Without a rule, the billing group base ratio applies.'
        ),
        addOuter: t('Add user group'),
        addOuterDescription: t(
          'Create a new user group to configure ratio overrides for.'
        ),
        outerLabel: t('User group name'),
        innerHeader: t('Billing group'),
      }
  const [userGroupDialogOpen, setUserGroupDialogOpen] = useState(false)
  const [userGroupInput, setUserGroupInput] = useState<string | null>(null)
  const [overrideDialogOpen, setOverrideDialogOpen] = useState(false)
  const [overrideUserGroup, setOverrideUserGroup] = useState<string | null>(
    null
  )
  const [overrideEditData, setOverrideEditData] =
    useState<GroupOverride | null>(null)

  const registryNames = useMemo(
    () => registry.map((entry) => entry.name),
    [registry]
  )

  const baseRatioByName = useMemo(() => {
    const map = new Map<string, number>()
    for (const entry of registry) map.set(entry.name, entry.ratio)
    return map
  }, [registry])

  const ruleGroups = useMemo(() => {
    const map = parseNestedRatioMap(value)
    return Object.entries(map).map(([userGroup, overrides]) => ({
      userGroup,
      overrides: Object.entries(overrides).map(([targetGroup, ratio]) => ({
        targetGroup,
        ratio,
      })),
    }))
  }, [value])

  const emitMap = useCallback(
    (map: Record<string, Record<string, number>>) => {
      onChange(
        isModelRules ? 'GroupModelRatio' : 'GroupGroupRatio',
        JSON.stringify(map, null, 2)
      )
    },
    [isModelRules, onChange]
  )

  const handleUserGroupSave = useCallback(() => {
    if (!userGroupInput) return
    const map = parseNestedRatioMap(value)
    if (!map[userGroupInput]) {
      map[userGroupInput] = {}
    }
    emitMap(map)
    setUserGroupDialogOpen(false)
    setUserGroupInput(null)
  }, [userGroupInput, value, emitMap])

  const handleUserGroupDelete = useCallback(
    (userGroup: string) => {
      const map = parseNestedRatioMap(value)
      delete map[userGroup]
      emitMap(map)
    },
    [value, emitMap]
  )

  const handleOverrideAdd = useCallback((userGroup: string) => {
    setOverrideUserGroup(userGroup)
    setOverrideEditData(null)
    setOverrideDialogOpen(true)
  }, [])

  const handleOverrideEdit = useCallback(
    (userGroup: string, override: GroupOverride) => {
      setOverrideUserGroup(userGroup)
      setOverrideEditData(override)
      setOverrideDialogOpen(true)
    },
    []
  )

  const handleOverrideSave = useCallback(
    (targetGroup: string, ratio: number, oldTargetGroup?: string) => {
      if (!overrideUserGroup) return
      const map = parseNestedRatioMap(value)
      if (!map[overrideUserGroup]) {
        map[overrideUserGroup] = {}
      }
      if (oldTargetGroup && oldTargetGroup !== targetGroup) {
        delete map[overrideUserGroup][oldTargetGroup]
      }
      map[overrideUserGroup][targetGroup] = ratio
      emitMap(map)
      setOverrideDialogOpen(false)
    },
    [overrideUserGroup, value, emitMap]
  )

  const handleOverrideDelete = useCallback(
    (userGroup: string, targetGroup: string) => {
      const map = parseNestedRatioMap(value)
      if (map[userGroup]) {
        delete map[userGroup][targetGroup]
        if (Object.keys(map[userGroup]).length === 0) {
          delete map[userGroup]
        }
      }
      emitMap(map)
    },
    [value, emitMap]
  )

  return (
    <Card className={sectionCardClassName}>
      <CardHeader className={sectionHeaderClassName}>
        <CardTitle>{copy.title}</CardTitle>
        <CardDescription>{copy.description}</CardDescription>
      </CardHeader>
      <CardContent>
        <div className='space-y-4'>
          <Button
            onClick={() => {
              setUserGroupInput(null)
              setUserGroupDialogOpen(true)
            }}
            size='sm'
          >
            <Plus className='mr-2 h-4 w-4' />
            {copy.addOuter}
          </Button>
          {ruleGroups.length > 0 && (
            <div className='space-y-3'>
              {ruleGroups.map((userGroupData) => (
                <Collapsible key={userGroupData.userGroup}>
                  <div className='rounded-lg border'>
                    <div className='flex items-center justify-between p-4'>
                      <div className='flex items-center gap-2'>
                        <CollapsibleTrigger
                          render={<Button variant='ghost' size='sm' />}
                          aria-label={t('Show rules for {{group}}', {
                            group: userGroupData.userGroup,
                          })}
                        >
                          <ChevronDown className='h-4 w-4' />
                        </CollapsibleTrigger>
                        <span className='font-semibold'>
                          {userGroupData.userGroup}
                        </span>
                        {!registryNames.includes(userGroupData.userGroup) && (
                          <AlertTriangle
                            className='text-destructive h-4 w-4'
                            aria-label={t('Not in pricing table')}
                          />
                        )}
                        <span className='text-muted-foreground text-sm'>
                          {isModelRules
                            ? t('{{count}} rule', {
                                count: userGroupData.overrides.length,
                              })
                            : t('{{count}} override', {
                                count: userGroupData.overrides.length,
                              })}
                        </span>
                      </div>
                      <div className='flex gap-2'>
                        <Button
                          variant='ghost'
                          size='sm'
                          aria-label={t('Add rule for {{group}}', {
                            group: userGroupData.userGroup,
                          })}
                          onClick={() =>
                            handleOverrideAdd(userGroupData.userGroup)
                          }
                        >
                          <Plus className='h-4 w-4' />
                        </Button>
                        <Button
                          variant='ghost'
                          size='sm'
                          aria-label={t('Delete rules for {{group}}', {
                            group: userGroupData.userGroup,
                          })}
                          onClick={() =>
                            handleUserGroupDelete(userGroupData.userGroup)
                          }
                        >
                          <Trash2 className='h-4 w-4' />
                        </Button>
                      </div>
                    </div>
                    <CollapsibleContent>
                      {userGroupData.overrides.length > 0 && (
                        <div className='border-t'>
                          <StaticDataTable
                            className='rounded-none border-0'
                            data={userGroupData.overrides}
                            getRowKey={(override) => override.targetGroup}
                            columns={[
                              {
                                id: 'target-group',
                                header: copy.innerHeader,
                                cellClassName: 'font-medium',
                                cell: (override) => (
                                  <span className='inline-flex items-center gap-1.5'>
                                    {override.targetGroup}
                                    {!isModelRules &&
                                      !registryNames.includes(
                                        override.targetGroup
                                      ) && (
                                        <AlertTriangle
                                          className='text-destructive h-3.5 w-3.5'
                                          aria-label={t('Not in pricing table')}
                                        />
                                      )}
                                  </span>
                                ),
                              },
                              {
                                id: 'ratio',
                                header: t('Ratio'),
                                cell: (override) => {
                                  const baseRatio = isModelRules
                                    ? undefined
                                    : baseRatioByName.get(override.targetGroup)
                                  return (
                                    <span className='inline-flex items-center gap-1.5'>
                                      {override.ratio}
                                      {baseRatio !== undefined &&
                                        baseRatio !== override.ratio && (
                                          <span className='text-muted-foreground text-xs'>
                                            {t('(instead of {{ratio}})', {
                                              ratio: baseRatio,
                                            })}
                                          </span>
                                        )}
                                    </span>
                                  )
                                },
                              },
                              {
                                id: 'actions',
                                header: t('Actions'),
                                className: 'text-right',
                                cellClassName: 'text-right',
                                cell: (override) => (
                                  <StaticRowActions
                                    editLabel={t('Edit')}
                                    deleteLabel={t('Delete')}
                                    menuLabel={t('Open menu')}
                                    onEdit={() =>
                                      handleOverrideEdit(
                                        userGroupData.userGroup,
                                        override
                                      )
                                    }
                                    onDelete={() =>
                                      handleOverrideDelete(
                                        userGroupData.userGroup,
                                        override.targetGroup
                                      )
                                    }
                                  />
                                ),
                              },
                            ]}
                          />
                        </div>
                      )}
                    </CollapsibleContent>
                  </div>
                </Collapsible>
              ))}
            </div>
          )}
        </div>
      </CardContent>

      {/* Add user group dialog */}
      <Dialog
        open={userGroupDialogOpen}
        onOpenChange={setUserGroupDialogOpen}
        title={copy.addOuter}
        description={copy.addOuterDescription}
        contentHeight='auto'
        bodyClassName='space-y-4'
        footer={
          <>
            <Button
              variant='outline'
              onClick={() => setUserGroupDialogOpen(false)}
            >
              {t('Cancel')}
            </Button>
            <Button onClick={handleUserGroupSave} disabled={!userGroupInput}>
              {t('Add')}
            </Button>
          </>
        }
      >
        <div className='space-y-4 py-4'>
          <div className='space-y-2'>
            <Label>{copy.outerLabel}</Label>
            <GroupNameSelect
              className='w-full'
              options={registryNames}
              value={userGroupInput}
              placeholder={t('Select a group')}
              onValueChange={setUserGroupInput}
            />
          </div>
        </div>
      </Dialog>

      <GroupOverrideDialog
        kind={kind}
        open={overrideDialogOpen}
        onOpenChange={setOverrideDialogOpen}
        onSave={handleOverrideSave}
        editData={overrideEditData}
        userGroup={overrideUserGroup}
        groupOptions={registryNames}
        baseRatioByName={baseRatioByName}
      />
    </Card>
  )
}

type GroupOverrideDialogProps = {
  kind: GroupOverrideKind
  open: boolean
  onOpenChange: (open: boolean) => void
  onSave: (targetGroup: string, ratio: number, oldTargetGroup?: string) => void
  editData: GroupOverride | null
  userGroup: string | null
  groupOptions: string[]
  baseRatioByName: Map<string, number>
}

function GroupOverrideDialog({
  kind,
  open,
  onOpenChange,
  onSave,
  editData,
  userGroup,
  groupOptions,
  baseRatioByName,
}: GroupOverrideDialogProps) {
  const { t } = useTranslation()
  const [targetGroup, setTargetGroup] = useState<string | null>(null)
  const [ratio, setRatio] = useState('')

  useEffect(() => {
    if (!open) {
      setTargetGroup(null)
      setRatio('')
      return
    }

    setTargetGroup(editData?.targetGroup ?? null)
    setRatio(editData ? String(editData.ratio) : '')
  }, [editData, open])

  const isModelRules = kind === 'model'
  const baseRatio =
    targetGroup && !isModelRules ? baseRatioByName.get(targetGroup) : undefined

  const handleSave = () => {
    const key = targetGroup?.trim()
    if (!key || !ratio.trim()) return
    const parsedRatio = Number.parseFloat(ratio)
    if (Number.isNaN(parsedRatio) || parsedRatio < 0) return

    onSave(key, parsedRatio, editData?.targetGroup)
    setTargetGroup(null)
    setRatio('')
  }

  let dialogTitle = editData
    ? t('Edit ratio override')
    : t('Add ratio override')
  let dialogDescription = userGroup
    ? t(
        'Configure a custom ratio for "{{userGroup}}" users when using a specific token group.',
        { userGroup }
      )
    : t('Configure a custom ratio for when users use a specific token group.')
  let ratioHint =
    baseRatio === undefined
      ? t('Multiplier applied when {{userGroup}} uses {{targetGroup}}', {
          userGroup: userGroup || t('this user group'),
          targetGroup: targetGroup || t('this token group'),
        })
      : t('(instead of {{ratio}})', { ratio: baseRatio })
  if (isModelRules) {
    dialogTitle = editData ? t('Edit model rule') : t('Add model rule')
    dialogDescription = t(
      'Models in "{{group}}" that match the rule are billed at the group ratio times this ratio.',
      { group: userGroup ?? '' }
    )
    ratioHint = t(
      'Multiplies the group ratio. In a subscription group it sets how fast plan credits are used.'
    )
  }

  return (
    <Dialog
      open={open}
      onOpenChange={onOpenChange}
      title={dialogTitle}
      description={dialogDescription}
      contentHeight='auto'
      bodyClassName='space-y-4'
      footer={
        <>
          <Button variant='outline' onClick={() => onOpenChange(false)}>
            {t('Cancel')}
          </Button>
          <Button onClick={handleSave}>
            {editData ? t('Update') : t('Add')}
          </Button>
        </>
      }
    >
      <div className='space-y-4 py-4'>
        {isModelRules ? (
          <div className='space-y-2'>
            <Label htmlFor='group-model-rule'>{t('Model rule')}</Label>
            <Input
              id='group-model-rule'
              value={targetGroup ?? ''}
              onChange={(e) => setTargetGroup(e.target.value)}
              placeholder='vendor:OpenAI, gpt-4o*, gpt-4o, *'
            />
            <p className='text-muted-foreground text-xs'>
              {t(
                'vendor:<Vendor name> matches a vendor, <prefix>* matches a name prefix, an exact name matches one model, and * matches every model.'
              )}
            </p>
          </div>
        ) : (
          <div className='space-y-2'>
            <Label>{t('Billing group')}</Label>
            <GroupNameSelect
              className='w-full'
              options={groupOptions}
              value={targetGroup}
              placeholder={t('Select a group')}
              onValueChange={setTargetGroup}
            />
            <p className='text-muted-foreground text-xs'>
              {t('The token group that will have a custom ratio')}
            </p>
          </div>
        )}
        <div className='space-y-2'>
          <Label htmlFor={`${kind}-override-ratio`}>{t('Ratio')}</Label>
          <Input
            id={`${kind}-override-ratio`}
            value={ratio}
            onChange={(e) => {
              const val = e.target.value
              if (val === '' || !Number.isNaN(Number.parseFloat(val))) {
                setRatio(val)
              }
            }}
            placeholder={baseRatio === undefined ? '0.9' : String(baseRatio)}
          />
          <p className='text-muted-foreground text-xs'>{ratioHint}</p>
        </div>
      </div>
    </Dialog>
  )
}

type GroupDetailSheetProps = {
  groupName: string | null
  onOpenChange: (open: boolean) => void
  registry: RegistryEntry[]
  topupGroupRatio: string
  userUsableGroups: string
  groupGroupRatio: string
  modelSquareGroupCategories: string
  autoGroups: string[]
  groupSpecialUsableGroup: string
}

type VisibilityRule = {
  userGroup: string
  visible: boolean
  description: string
}

function parseSpecialGroupKey(rawKey: string): {
  visible: boolean
  groupName: string
} {
  if (rawKey.startsWith('-:')) {
    return { visible: false, groupName: rawKey.slice(2) }
  }
  if (rawKey.startsWith('+:')) {
    return { visible: true, groupName: rawKey.slice(2) }
  }
  return { visible: true, groupName: rawKey }
}

function GroupDetailSheet(props: GroupDetailSheetProps) {
  const { t } = useTranslation()
  const name = props.groupName

  const detail = useMemo(() => {
    if (!name) return null

    const entry = props.registry.find((item) => item.name === name)
    const topupMap = parseRatioMap(props.topupGroupRatio)
    const usableMap = parseUsableMap(props.userUsableGroups)
    const overrideMap = parseNestedRatioMap(props.groupGroupRatio)
    const specialMap = safeJsonParse<Record<string, Record<string, string>>>(
      props.groupSpecialUsableGroup,
      { fallback: {}, silent: true }
    )

    // Overrides that apply when other user groups bill as this group
    const incomingOverrides: { userGroup: string; ratio: number }[] = []
    for (const [userGroup, overrides] of Object.entries(overrideMap)) {
      if (Object.hasOwn(overrides, name)) {
        incomingOverrides.push({ userGroup, ratio: overrides[name] })
      }
    }

    // Overrides that apply when users of this group bill as other groups
    const outgoingOverrides = Object.entries(overrideMap[name] ?? {}).map(
      ([targetGroup, ratio]) => ({ targetGroup, ratio })
    )

    // Visibility rules targeting this group
    const visibilityRules: VisibilityRule[] = []
    for (const [userGroup, inner] of Object.entries(specialMap)) {
      if (typeof inner !== 'object' || inner === null) continue
      for (const [rawKey, desc] of Object.entries(inner)) {
        const parsed = parseSpecialGroupKey(rawKey)
        if (parsed.groupName !== name) continue
        visibilityRules.push({
          userGroup,
          visible: parsed.visible,
          description: typeof desc === 'string' ? desc : '',
        })
      }
    }

    const autoIndex = props.autoGroups.indexOf(name)
    const categoryMap = parseGroupCategories(props.modelSquareGroupCategories)

    return {
      ratio: entry?.ratio,
      topupRatio: Object.hasOwn(topupMap, name) ? String(topupMap[name]) : null,
      selectable: Object.hasOwn(usableMap, name),
      description: String(usableMap[name] ?? ''),
      category: Object.hasOwn(categoryMap, name) ? categoryMap[name] : null,
      incomingOverrides,
      outgoingOverrides,
      visibilityRules,
      autoIndex,
    }
  }, [
    name,
    props.registry,
    props.topupGroupRatio,
    props.userUsableGroups,
    props.groupGroupRatio,
    props.modelSquareGroupCategories,
    props.autoGroups,
    props.groupSpecialUsableGroup,
  ])

  return (
    <Sheet open={name !== null} onOpenChange={props.onOpenChange}>
      <SheetContent
        side='right'
        className={sideDrawerContentClassName('sm:max-w-lg')}
      >
        <SheetHeader className={sideDrawerHeaderClassName()}>
          <SheetTitle>
            {t('Group details')}
            {name ? `: ${name}` : ''}
          </SheetTitle>
          <SheetDescription>
            {t('Everything configured for this group, in one place.')}
          </SheetDescription>
        </SheetHeader>

        {detail && (
          <div className={sideDrawerFormClassName('gap-5')}>
            <section className='space-y-2'>
              <h3 className='text-sm font-semibold'>{t('Overview')}</h3>
              <dl className='space-y-1.5 text-sm'>
                <div className='flex justify-between'>
                  <dt className='text-muted-foreground'>{t('Ratio')}</dt>
                  <dd className='font-medium'>{detail.ratio ?? '-'}</dd>
                </div>
                <div className='flex justify-between'>
                  <dt className='text-muted-foreground'>{t('Top-up ratio')}</dt>
                  <dd className='font-medium'>
                    {detail.topupRatio ?? t('Not set')}
                  </dd>
                </div>
                <div className='flex justify-between'>
                  <dt className='text-muted-foreground'>
                    {t('User selectable')}
                  </dt>
                  <dd className='font-medium'>
                    {detail.selectable ? t('Yes') : t('No')}
                  </dd>
                </div>
                {detail.selectable && detail.description && (
                  <div className='flex justify-between gap-4'>
                    <dt className='text-muted-foreground'>
                      {t('Description')}
                    </dt>
                    <dd className='text-right font-medium'>
                      {detail.description}
                    </dd>
                  </div>
                )}
                <div className='flex justify-between gap-4'>
                  <dt className='text-muted-foreground'>
                    {t('Model plaza category')}
                  </dt>
                  <dd className='text-right font-medium'>
                    {detail.category ?? t('Uncategorized')}
                  </dd>
                </div>
                <div className='flex justify-between'>
                  <dt className='text-muted-foreground'>
                    {t('Auto assignment order')}
                  </dt>
                  <dd className='font-medium'>
                    {detail.autoIndex >= 0
                      ? t('Position {{position}}', {
                          position: detail.autoIndex + 1,
                        })
                      : t('Not included')}
                  </dd>
                </div>
              </dl>
            </section>

            <section className='space-y-2'>
              <h3 className='text-sm font-semibold'>
                {t('Ratio overrides when billed as this group')}
              </h3>
              {detail.incomingOverrides.length === 0 ? (
                <p className='text-muted-foreground text-sm'>{t('None')}</p>
              ) : (
                <ul className='space-y-1 text-sm'>
                  {detail.incomingOverrides.map((item) => (
                    <li
                      key={item.userGroup}
                      className='flex justify-between rounded-md border px-3 py-1.5'
                    >
                      <span>
                        {t('Users in {{group}}', { group: item.userGroup })}
                      </span>
                      <span className='font-medium'>{item.ratio}</span>
                    </li>
                  ))}
                </ul>
              )}
            </section>

            <section className='space-y-2'>
              <h3 className='text-sm font-semibold'>
                {t('Ratio overrides for users of this group')}
              </h3>
              {detail.outgoingOverrides.length === 0 ? (
                <p className='text-muted-foreground text-sm'>{t('None')}</p>
              ) : (
                <ul className='space-y-1 text-sm'>
                  {detail.outgoingOverrides.map((item) => (
                    <li
                      key={item.targetGroup}
                      className='flex justify-between rounded-md border px-3 py-1.5'
                    >
                      <span>
                        {t('When billed as {{group}}', {
                          group: item.targetGroup,
                        })}
                      </span>
                      <span className='font-medium'>{item.ratio}</span>
                    </li>
                  ))}
                </ul>
              )}
            </section>

            <section className='space-y-2'>
              <h3 className='text-sm font-semibold'>
                {t('Special visibility rules')}
              </h3>
              {detail.visibilityRules.length === 0 ? (
                <p className='text-muted-foreground text-sm'>{t('None')}</p>
              ) : (
                <ul className='space-y-1 text-sm'>
                  {detail.visibilityRules.map((rule) => (
                    <li
                      key={`${rule.userGroup}-${rule.visible}`}
                      className='flex items-center justify-between rounded-md border px-3 py-1.5'
                    >
                      <span>
                        {rule.visible
                          ? t('Extra visible to {{group}}', {
                              group: rule.userGroup,
                            })
                          : t('Hidden from {{group}}', {
                              group: rule.userGroup,
                            })}
                      </span>
                      <StatusBadge
                        variant={rule.visible ? 'info' : 'danger'}
                        copyable={false}
                      >
                        {rule.visible ? t('Visible') : t('Hidden')}
                      </StatusBadge>
                    </li>
                  ))}
                </ul>
              )}
            </section>
          </div>
        )}
      </SheetContent>
    </Sheet>
  )
}
