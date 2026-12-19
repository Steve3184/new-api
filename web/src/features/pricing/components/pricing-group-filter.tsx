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
import { ChevronDown, Search } from 'lucide-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'

import { IconByKey } from '@/components/icon-by-key'
import {
  Collapsible,
  CollapsibleContent,
  CollapsibleTrigger,
} from '@/components/ui/collapsible'
import {
  InputGroup,
  InputGroupAddon,
  InputGroupInput,
} from '@/components/ui/input-group'

import { FILTER_ALL } from '../constants'
import { PricingFilterRow } from './pricing-filter-row'

/** Above this many groups the list gets a search box. */
const GROUP_SEARCH_THRESHOLD = 8

type GroupRow = {
  value: string
  label: string
  suffix?: string
  subscription?: boolean
}

export interface PricingGroupFilterProps {
  value: string
  groups: string[]
  groupRatios?: Record<string, number>
  /** Groups spent from subscription plans; tagged instead of a ratio. */
  subscriptionGroups?: readonly string[]
  groupCategories?: Record<string, string>
  /** Category name -> Lobe icon key shown before the heading. */
  groupCategoryIcons?: Record<string, string>
  /**
   * Categorized groups in the order set by the administrator; a category is
   * listed where its first group is.
   */
  groupCategoryOrder?: readonly string[]
  onChange: (value: string) => void
}

function formatGroupRatio(ratio: number | undefined): string | undefined {
  if (ratio == null) return undefined
  const formatted = Number.isInteger(ratio)
    ? ratio.toString()
    : ratio.toFixed(3).replace(/0+$/, '').replace(/\.$/, '')
  return `x${formatted}`
}

function GroupRowButton(props: {
  row: GroupRow
  active: boolean
  onClick: () => void
}) {
  return (
    <PricingFilterRow
      label={props.row.label}
      suffix={props.row.suffix}
      suffixVariant={props.row.subscription ? 'tag' : 'ratio'}
      active={props.active}
      onClick={props.onClick}
    />
  )
}

/**
 * Model square group filter: one row per group so long group lists stay
 * scannable, with categories as collapsible headings and a search box once the
 * list grows past a few entries.
 */
export function PricingGroupFilter(props: PricingGroupFilterProps) {
  const { t } = useTranslation()
  const [query, setQuery] = useState('')
  const keyword = query.trim().toLowerCase()

  const position = new Map(
    props.groupCategoryOrder?.map((group, index) => [group, index])
  )
  const groups = [...props.groups].sort(
    (a, b) =>
      (position.get(a) ?? Number.MAX_SAFE_INTEGER) -
      (position.get(b) ?? Number.MAX_SAFE_INTEGER)
  )
  const uncategorized: GroupRow[] = []
  const categories = new Map<string, GroupRow[]>()
  for (const group of groups) {
    const category = props.groupCategories?.[group]
    const matches =
      !keyword ||
      group.toLowerCase().includes(keyword) ||
      Boolean(category?.toLowerCase().includes(keyword))
    if (!matches) continue
    const subscription = props.subscriptionGroups?.includes(group) ?? false
    const row: GroupRow = {
      value: group,
      label: group,
      subscription,
      suffix: subscription
        ? t('Subscription')
        : formatGroupRatio(props.groupRatios?.[group]),
    }
    if (category) {
      categories.set(category, [...(categories.get(category) ?? []), row])
    } else {
      uncategorized.push(row)
    }
  }
  const hasMatches = uncategorized.length > 0 || categories.size > 0

  return (
    <Collapsible
      defaultOpen
      className='border-border/70 border-b pb-3 last:border-b-0'
    >
      <CollapsibleTrigger className='group flex w-full items-center justify-between py-2.5 text-left'>
        <span className='text-foreground text-sm font-semibold'>
          {t('Groups')}
        </span>
        <ChevronDown className='text-muted-foreground size-4 transition-transform group-data-[panel-open]:rotate-180' />
      </CollapsibleTrigger>
      <CollapsibleContent className='space-y-0.5'>
        {props.groups.length > GROUP_SEARCH_THRESHOLD && (
          <InputGroup className='mb-2'>
            <InputGroupAddon>
              <Search aria-hidden='true' />
            </InputGroupAddon>
            <InputGroupInput
              type='search'
              value={query}
              onChange={(event) => setQuery(event.target.value)}
              placeholder={t('Search groups')}
              aria-label={t('Search groups')}
            />
          </InputGroup>
        )}
        <GroupRowButton
          row={{ value: FILTER_ALL, label: t('All Groups') }}
          active={props.value === FILTER_ALL}
          onClick={() => props.onChange(FILTER_ALL)}
        />
        {uncategorized.map((row) => (
          <GroupRowButton
            key={row.value}
            row={row}
            active={props.value === row.value}
            onClick={() => props.onChange(row.value)}
          />
        ))}
        {Array.from(categories, ([title, rows]) => (
          <Collapsible key={title} defaultOpen className='pt-2'>
            <CollapsibleTrigger className='group text-muted-foreground hover:text-foreground flex w-full items-center gap-1.5 px-1 py-1 text-left text-xs font-semibold'>
              <ChevronDown className='size-3.5 shrink-0 -rotate-90 transition-transform group-data-[panel-open]:rotate-0' />
              {props.groupCategoryIcons?.[title] && (
                <span className='flex shrink-0' aria-hidden='true'>
                  <IconByKey
                    iconKey={props.groupCategoryIcons[title]}
                    size={14}
                  />
                </span>
              )}
              <span className='truncate'>{title}</span>
            </CollapsibleTrigger>
            <CollapsibleContent className='border-border/60 ml-[11px] space-y-0.5 border-l pt-0.5 pl-2'>
              {rows.map((row) => (
                <GroupRowButton
                  key={row.value}
                  row={row}
                  active={props.value === row.value}
                  onClick={() => props.onChange(row.value)}
                />
              ))}
            </CollapsibleContent>
          </Collapsible>
        ))}
        {!hasMatches && (
          <p className='text-muted-foreground px-2 py-1.5 text-xs'>
            {t('No matching groups')}
          </p>
        )}
      </CollapsibleContent>
    </Collapsible>
  )
}
