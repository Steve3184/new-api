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
import type { TOptions } from 'i18next'
import { Plus, Trash2 } from 'lucide-react'
import { useId, useState } from 'react'
import { useTranslation } from 'react-i18next'

import { DataTableRowActionMenu } from '@/components/data-table'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { DropdownMenuItem } from '@/components/ui/dropdown-menu'
import {
  Field,
  FieldDescription,
  FieldError,
  FieldLabel,
} from '@/components/ui/field'
import { Input } from '@/components/ui/input'
import {
  Select,
  SelectContent,
  SelectGroup,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select'
import { toIntlLocale } from '@/i18n/languages'
import { getCurrencyLabel } from '@/lib/currency'
import { parseQuotaFromDollars } from '@/lib/format'

import { DraftNumberInput } from '../models/draft-number-input'
import { EditorPreviewPanel } from '../models/editor-preview-panel'
import {
  ConditionAddMenu,
  ConditionGroupFrame,
  ConditionKindSelect,
  ConditionRowFrame,
} from '../models/visual-condition-tree'
import { VisualRuleCard } from '../models/visual-rule-card'
import {
  GROUP_ACCESS_CONDITION_TYPES,
  createGroupAccessCondition,
  createGroupAccessRule,
  createGroupAccessThreshold,
  describeGroupAccessCondition,
  describeGroupAccessRule,
  groupAccessRuleIds,
  groupAccessQuotaToAmount,
  maxGroupAccessAmount,
  type GroupAccessCondition,
  type GroupAccessConditionType,
  type GroupAccessIssue,
  type GroupAccessRule,
  type GroupAccessThreshold,
} from './group-access-rules'

type Translate = (key: string, options?: TOptions) => string

const CONDITION_TYPE_LABELS: Record<GroupAccessConditionType, string> = {
  oauth: 'OAuth',
  github_registration_days: 'GitHub account age',
  balance: 'Minimum balance',
  spend: 'User spend',
}

function logicLabel(rule: GroupAccessRule, t: Translate): string {
  return rule.logic === 'or' ? t('Any condition') : t('All conditions')
}

function IssueMessages(props: {
  issues: GroupAccessIssue[]
  id: string
  className: string
}) {
  const { t } = useTranslation()
  return props.issues
    .filter((issue) => issue.id === props.id)
    .map((issue) => (
      <p
        key={`${issue.id}:${issue.message}`}
        role='alert'
        className={props.className}
      >
        {t(issue.message, issue.values)}
      </p>
    ))
}

function OAuthProvidersInput(props: {
  providers: string[]
  invalid: boolean
  onChange: (providers: string[]) => void
}) {
  const { t } = useTranslation()
  // The text keeps separators while typing; the providers list drops them.
  const [draft, setDraft] = useState(() => props.providers.join(', '))
  return (
    <Input
      aria-label={t('OAuth providers')}
      aria-invalid={props.invalid || undefined}
      placeholder='github, linuxdo'
      value={draft}
      onChange={(event) => {
        setDraft(event.target.value)
        props.onChange(
          event.target.value
            .split(',')
            .map((provider) => provider.trim())
            .filter(Boolean)
        )
      }}
      onBlur={() => setDraft(props.providers.join(', '))}
      className='w-56'
    />
  )
}

/**
 * A balance or spend threshold typed as money in the site's display currency
 * and kept as quota units, the way the backend stores and compares it.
 */
function QuotaAmountInput(props: {
  quota: number
  invalid: boolean
  onChange: (quota: number) => void
}) {
  const { t } = useTranslation()
  const [draft, setDraft] = useState(() =>
    groupAccessQuotaToAmount(props.quota)
  )
  return (
    <>
      <Input
        type='number'
        inputMode='decimal'
        min={0}
        step='any'
        aria-label={t('Condition value')}
        aria-invalid={props.invalid || undefined}
        value={draft}
        onChange={(event) => {
          setDraft(event.target.value)
          props.onChange(parseQuotaFromDollars(Number(event.target.value)))
        }}
        onBlur={() => setDraft(groupAccessQuotaToAmount(props.quota))}
        className='w-32'
      />
      <span className='text-muted-foreground text-xs'>
        {getCurrencyLabel()}
      </span>
    </>
  )
}

function GroupAccessConditionRow(props: {
  condition: GroupAccessCondition
  path: string
  issues: GroupAccessIssue[]
  onChange: (condition: GroupAccessCondition) => void
  onRemove: () => void
}) {
  const { t } = useTranslation()
  const condition = props.condition
  const invalid = props.issues.some((issue) => issue.id === condition.id)
  const maxDays = maxGroupAccessAmount('github_registration_days')
  const typeItems = GROUP_ACCESS_CONDITION_TYPES.map((type) => ({
    value: type,
    label: t(CONDITION_TYPE_LABELS[type]),
  }))
  return (
    <ConditionRowFrame
      path={props.path}
      actions={
        <Button
          type='button'
          variant='ghost'
          size='icon-sm'
          aria-label={t('Remove condition')}
          onClick={props.onRemove}
        >
          <Trash2 aria-hidden='true' />
        </Button>
      }
    >
      <div className='flex min-w-0 flex-1 flex-wrap items-center gap-2'>
        <Select
          items={typeItems}
          value={condition.type}
          onValueChange={(type) =>
            type &&
            type !== condition.type &&
            props.onChange({ ...condition, type, amount: 0 })
          }
        >
          <SelectTrigger
            size='sm'
            className='bg-background w-44'
            aria-label={t('Condition type')}
          >
            <SelectValue />
          </SelectTrigger>
          <SelectContent>
            <SelectGroup>
              {typeItems.map((item) => (
                <SelectItem key={item.value} value={item.value}>
                  {item.label}
                </SelectItem>
              ))}
            </SelectGroup>
          </SelectContent>
        </Select>
        {condition.type === 'oauth' && (
          <OAuthProvidersInput
            providers={condition.providers}
            invalid={invalid}
            onChange={(providers) =>
              props.onChange({ ...condition, providers })
            }
          />
        )}
        {condition.type === 'github_registration_days' && (
          <>
            <DraftNumberInput
              aria-label={t('Condition value')}
              min={0}
              max={maxDays}
              step={1}
              value={condition.amount}
              onValueChange={(next) =>
                props.onChange({
                  ...condition,
                  amount: Math.min(maxDays, Math.max(0, Math.trunc(next))),
                })
              }
              className='w-32'
            />
            <span className='text-muted-foreground text-xs'>{t('days')}</span>
          </>
        )}
        {(condition.type === 'balance' || condition.type === 'spend') && (
          <QuotaAmountInput
            // A new type starts from zero rather than the previous draft.
            key={condition.type}
            quota={condition.amount}
            invalid={invalid}
            onChange={(amount) => props.onChange({ ...condition, amount })}
          />
        )}
      </div>
      <IssueMessages
        issues={props.issues}
        id={condition.id}
        className='text-destructive w-full text-xs'
      />
    </ConditionRowFrame>
  )
}

function GroupAccessRuleTree(props: {
  rule: GroupAccessRule
  path: string
  issues: GroupAccessIssue[]
  onChange: (rule: GroupAccessRule) => void
  onRemove?: () => void
}) {
  const { t } = useTranslation()
  const rule = props.rule
  const addChild = (group: boolean) =>
    props.onChange(
      group
        ? {
            ...rule,
            rules: [...rule.rules, { ...createGroupAccessRule(), logic: 'or' }],
          }
        : {
            ...rule,
            conditions: [...rule.conditions, createGroupAccessCondition()],
          }
    )
  return (
    <ConditionGroupFrame
      kind={rule.logic === 'or' ? 'any' : 'all'}
      path={props.path}
      combinator={
        <ConditionKindSelect
          value={rule.logic === 'or' ? 'any' : 'all'}
          onChange={(kind) =>
            props.onChange({ ...rule, logic: kind === 'any' ? 'or' : 'and' })
          }
        />
      }
      actions={
        <>
          <ConditionAddMenu path={props.path} onAdd={addChild} />
          {props.onRemove && (
            <DataTableRowActionMenu
              ariaLabel={t('Condition actions {{path}}', { path: props.path })}
            >
              <DropdownMenuItem variant='destructive' onClick={props.onRemove}>
                <Trash2 aria-hidden='true' />
                {t('Remove condition group')}
              </DropdownMenuItem>
            </DataTableRowActionMenu>
          )}
        </>
      }
    >
      <ol className='billing-condition-children'>
        {rule.conditions.map((condition, index) => (
          <li key={condition.id}>
            <GroupAccessConditionRow
              condition={condition}
              path={`${props.path}.${index + 1}`}
              issues={props.issues}
              onChange={(next) =>
                props.onChange({
                  ...rule,
                  conditions: rule.conditions.map((item) =>
                    item.id === next.id ? next : item
                  ),
                })
              }
              onRemove={() =>
                props.onChange({
                  ...rule,
                  conditions: rule.conditions.filter(
                    (item) => item.id !== condition.id
                  ),
                })
              }
            />
          </li>
        ))}
        {rule.rules.map((child, index) => (
          <li key={child.id}>
            <GroupAccessRuleTree
              rule={child}
              path={`${props.path}.${rule.conditions.length + index + 1}`}
              issues={props.issues}
              onChange={(next) =>
                props.onChange({
                  ...rule,
                  rules: rule.rules.map((item) =>
                    item.id === next.id ? next : item
                  ),
                })
              }
              onRemove={() =>
                props.onChange({
                  ...rule,
                  rules: rule.rules.filter((item) => item.id !== child.id),
                })
              }
            />
          </li>
        ))}
      </ol>
      <IssueMessages
        issues={props.issues}
        id={rule.id}
        className='text-destructive px-3 pb-2 text-xs'
      />
    </ConditionGroupFrame>
  )
}

function GroupAccessThresholdCard(props: {
  threshold: GroupAccessThreshold
  number: string
  defaultOpen: boolean
  issues: GroupAccessIssue[]
  onChange: (threshold: GroupAccessThreshold) => void
  onRemove: () => void
}) {
  const { t, i18n } = useTranslation()
  const inputId = useId()
  const threshold = props.threshold
  const [open, setOpen] = useState(props.defaultOpen)
  const groupIssueId = `${threshold.id}:group`
  const ids = groupAccessRuleIds(threshold).add(groupIssueId)
  const hasIssues = props.issues.some((issue) => ids.has(issue.id))
  // A card with problems stays open so its messages are visible.
  if (hasIssues && !open) setOpen(true)
  const groupIssue = props.issues.find((issue) => issue.id === groupIssueId)
  const name = threshold.group.trim() || t('Unnamed group')
  return (
    <VisualRuleCard
      open={open}
      onOpenChange={setOpen}
      label={t('Threshold for group {{name}}', { name })}
      triggerLabel={t('Edit threshold for group {{name}}', { name })}
      number={props.number}
      title={
        <>
          <span className='break-all'>{name}</span>
          <Badge variant='outline'>{logicLabel(threshold, t)}</Badge>
        </>
      }
      description={describeGroupAccessRule(
        threshold,
        t,
        toIntlLocale(i18n.resolvedLanguage || i18n.language)
      )}
      actions={
        <DataTableRowActionMenu
          ariaLabel={t('Threshold actions for group {{name}}', { name })}
        >
          <DropdownMenuItem variant='destructive' onClick={props.onRemove}>
            <Trash2 aria-hidden='true' />
            {t('Remove threshold')}
          </DropdownMenuItem>
        </DataTableRowActionMenu>
      }
    >
      <div className='space-y-4'>
        <Field data-invalid={Boolean(groupIssue) || undefined}>
          <FieldLabel htmlFor={inputId}>{t('Group name')}</FieldLabel>
          <Input
            id={inputId}
            value={threshold.group}
            aria-invalid={Boolean(groupIssue) || undefined}
            onChange={(event) =>
              props.onChange({ ...threshold, group: event.target.value })
            }
            className='sm:max-w-xs'
          />
          <FieldDescription>
            {t(
              'Users can use this group only when the conditions below are met. The group needs a ratio in Group Pricing, or its threshold is dropped on save.'
            )}
          </FieldDescription>
          {groupIssue && <FieldError>{t(groupIssue.message)}</FieldError>}
        </Field>
        <div className='space-y-2'>
          <p className='text-sm font-medium'>{t('Conditions')}</p>
          <GroupAccessRuleTree
            rule={threshold}
            path={props.number}
            issues={props.issues}
            onChange={(rule) => props.onChange({ ...threshold, ...rule })}
          />
        </div>
      </div>
    </VisualRuleCard>
  )
}

export function GroupAccessThresholdEditor(props: {
  thresholds: GroupAccessThreshold[]
  issues: GroupAccessIssue[]
  onChange: (thresholds: GroupAccessThreshold[]) => void
}) {
  const { t } = useTranslation()
  const [addedId, setAddedId] = useState<string | null>(null)
  return (
    <div className='space-y-3'>
      <div className='flex flex-wrap items-center justify-between gap-2'>
        <p className='text-muted-foreground text-xs'>
          {t('Groups without a threshold have no extra requirement.')}
        </p>
        <Button
          type='button'
          variant='outline'
          size='sm'
          onClick={() => {
            const threshold = createGroupAccessThreshold()
            setAddedId(threshold.id)
            props.onChange([...props.thresholds, threshold])
          }}
        >
          <Plus data-icon='inline-start' />
          {t('Add group')}
        </Button>
      </div>
      {props.thresholds.length === 0 ? (
        <p className='text-muted-foreground py-6 text-center text-sm'>
          {t('No rules yet')}
        </p>
      ) : (
        <ol aria-label={t('Group Access Thresholds')} className='space-y-3'>
          {props.thresholds.map((threshold, index) => (
            <li key={threshold.id} className='min-w-0'>
              <GroupAccessThresholdCard
                threshold={threshold}
                number={String(index + 1)}
                defaultOpen={index === 0 || threshold.id === addedId}
                issues={props.issues}
                onChange={(next) =>
                  props.onChange(
                    props.thresholds.map((item) =>
                      item.id === next.id ? next : item
                    )
                  )
                }
                onRemove={() =>
                  props.onChange(
                    props.thresholds.filter((item) => item.id !== threshold.id)
                  )
                }
              />
            </li>
          ))}
        </ol>
      )}
    </div>
  )
}

function GroupAccessPreviewItems(props: { rule: GroupAccessRule }) {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  return (
    <ul className='marker:text-muted-foreground list-disc space-y-1 pl-4 text-xs leading-5'>
      {props.rule.conditions.map((condition) => (
        <li key={condition.id} className='break-words'>
          {describeGroupAccessCondition(condition, t, locale)}
        </li>
      ))}
      {props.rule.rules.map((child) => (
        <li key={child.id}>
          <span className='text-muted-foreground'>{logicLabel(child, t)}</span>
          <GroupAccessPreviewItems rule={child} />
        </li>
      ))}
    </ul>
  )
}

/** The readable result of the thresholds, beside the editor. */
export function GroupAccessPreview(props: {
  thresholds: GroupAccessThreshold[] | null
  className?: string
}) {
  const { t } = useTranslation()
  let content
  if (props.thresholds === null) {
    content = (
      <p role='status' className='text-muted-foreground px-3 py-2 text-xs'>
        {t(
          'This expression cannot be edited visually without losing information.'
        )}
      </p>
    )
  } else if (props.thresholds.length === 0) {
    content = (
      <p role='status' className='text-muted-foreground px-3 py-2 text-xs'>
        {t('No rules yet')}
      </p>
    )
  } else {
    content = props.thresholds.map((threshold) => (
      <div key={threshold.id} className='grid gap-1.5 px-3 py-2.5'>
        <span className='flex flex-wrap items-center gap-2'>
          <span className='min-w-0 text-sm font-medium break-all'>
            {threshold.group.trim() || t('Unnamed group')}
          </span>
          <Badge variant='outline'>{logicLabel(threshold, t)}</Badge>
        </span>
        <GroupAccessPreviewItems rule={threshold} />
      </div>
    ))
  }
  return (
    <EditorPreviewPanel
      label={t('Preview')}
      title={t('Preview')}
      className={props.className}
    >
      {content}
    </EditorPreviewPanel>
  )
}
