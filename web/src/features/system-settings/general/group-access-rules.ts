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

import { formatLocalCurrencyAmount, getCurrencyDisplay } from '@/lib/currency'
import {
  formatNumber,
  parseQuotaFromDollars,
  quotaUnitsToDollars,
} from '@/lib/format'

// The visual model of `console_setting.group_access_rules`. The stored JSON is
// the one the backend writes (setting/console_setting/group_access.go): fields
// in struct order, empty values omitted. Parsing refuses anything the editor
// could not write back, so a visual edit never drops part of a saved rule.

export const GROUP_ACCESS_CONDITION_TYPES = [
  'oauth',
  'github_registration_days',
  'balance',
  'spend',
] as const

export type GroupAccessConditionType =
  (typeof GROUP_ACCESS_CONDITION_TYPES)[number]

/** Upper bounds the backend accepts for days and quota amounts. */
const GROUP_ACCESS_MAX_DAYS = 36500
const GROUP_ACCESS_MAX_QUOTA = 2147483647

export type GroupAccessCondition = {
  id: string
  type: GroupAccessConditionType
  providers: string[]
  /** Days for github_registration_days, quota units for balance and spend. */
  amount: number
}

export type GroupAccessRule = {
  id: string
  logic: 'and' | 'or'
  conditions: GroupAccessCondition[]
  rules: GroupAccessRule[]
}

export type GroupAccessThreshold = GroupAccessRule & { group: string }

export type GroupAccessIssue = {
  id: string
  message: string
  values?: Record<string, string>
}

type StoredCondition = {
  type: string
  providers?: string[]
  days?: number
  min_quota?: number
  min_spend?: number
}

type StoredRule = {
  group?: string
  logic: string
  conditions?: StoredCondition[]
  rules?: StoredRule[]
}

const TYPE_ALIASES: Record<string, GroupAccessConditionType> = {
  oauth: 'oauth',
  github_registration_days: 'github_registration_days',
  github_days: 'github_registration_days',
  balance: 'balance',
  min_quota: 'balance',
  spend: 'spend',
  min_spend: 'spend',
  user_spend: 'spend',
}

const AMOUNT_FIELDS = {
  github_registration_days: 'days',
  balance: 'min_quota',
  spend: 'min_spend',
} as const

const CONDITION_KEYS = new Set([
  'type',
  'providers',
  'days',
  'min_quota',
  'min_spend',
])
const RULE_KEYS = new Set(['group', 'logic', 'conditions', 'rules'])

/** Enough decimals to reach a single quota unit at any realistic rate. */
const MAX_AMOUNT_DIGITS = 8

let nextId = 0

function groupAccessNodeId(): string {
  return `access-${++nextId}`
}

export function maxGroupAccessAmount(type: GroupAccessConditionType): number {
  return type === 'github_registration_days'
    ? GROUP_ACCESS_MAX_DAYS
    : GROUP_ACCESS_MAX_QUOTA
}

export function createGroupAccessCondition(
  type: GroupAccessConditionType = 'spend'
): GroupAccessCondition {
  return { id: groupAccessNodeId(), type, providers: [], amount: 0 }
}

export function createGroupAccessRule(): GroupAccessRule {
  return { id: groupAccessNodeId(), logic: 'and', conditions: [], rules: [] }
}

export function createGroupAccessThreshold(): GroupAccessThreshold {
  return {
    ...createGroupAccessRule(),
    group: '',
    conditions: [createGroupAccessCondition()],
  }
}

function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === 'object' && value !== null && !Array.isArray(value)
}

function optionalList(value: unknown): unknown[] | null {
  if (value === undefined || value === null) return []
  return Array.isArray(value) ? value : null
}

function parseCondition(value: unknown): GroupAccessCondition | null {
  if (!isRecord(value) || typeof value.type !== 'string') return null
  if (Object.keys(value).some((key) => !CONDITION_KEYS.has(key))) return null
  const type = TYPE_ALIASES[value.type.trim().toLowerCase()]
  if (!type) return null

  const providers = optionalList(value.providers)
  if (!providers?.every((provider) => typeof provider === 'string')) {
    return null
  }
  if (type !== 'oauth' && providers.length > 0) return null

  let amount = 0
  for (const field of ['days', 'min_quota', 'min_spend'] as const) {
    const fieldValue = value[field]
    if (fieldValue === undefined || fieldValue === null) continue
    if (
      typeof fieldValue !== 'number' ||
      !Number.isInteger(fieldValue) ||
      fieldValue < 0
    ) {
      return null
    }
    if (type !== 'oauth' && AMOUNT_FIELDS[type] === field) {
      if (fieldValue > maxGroupAccessAmount(type)) return null
      amount = fieldValue
    } else if (fieldValue !== 0) {
      // A value for another condition type would be lost on save.
      return null
    }
  }
  return {
    id: groupAccessNodeId(),
    type,
    providers: providers as string[],
    amount,
  }
}

function parseRule(value: unknown, root: boolean): GroupAccessRule | null {
  if (!isRecord(value)) return null
  if (Object.keys(value).some((key) => !RULE_KEYS.has(key))) return null
  if (root ? typeof value.group !== 'string' : value.group) return null
  if (value.logic !== undefined && typeof value.logic !== 'string') return null
  const logic = (value.logic ?? '').trim().toLowerCase() || 'and'
  if (logic !== 'and' && logic !== 'or') return null

  const conditionValues = optionalList(value.conditions)
  const ruleValues = optionalList(value.rules)
  if (!conditionValues || !ruleValues) return null
  const conditions = conditionValues.map(parseCondition)
  const rules = ruleValues.map((rule) => parseRule(rule, false))
  if (conditions.includes(null) || rules.includes(null)) return null
  return {
    id: groupAccessNodeId(),
    logic,
    conditions: conditions as GroupAccessCondition[],
    rules: rules as GroupAccessRule[],
  }
}

/**
 * Reads stored rules for the visual editor, or returns null when the JSON
 * holds something the editor cannot show and write back unchanged.
 */
export function parseGroupAccessRules(
  source: string
): GroupAccessThreshold[] | null {
  let parsed: unknown
  try {
    parsed = JSON.parse(source.trim() || '[]')
  } catch {
    return null
  }
  if (!Array.isArray(parsed)) return null
  const thresholds: GroupAccessThreshold[] = []
  for (const item of parsed) {
    const rule = parseRule(item, true)
    if (!rule) return null
    thresholds.push({ ...rule, group: (item as { group: string }).group })
  }
  return thresholds
}

function serializeCondition(condition: GroupAccessCondition): StoredCondition {
  if (condition.type === 'oauth') {
    return condition.providers.length > 0
      ? { type: condition.type, providers: condition.providers }
      : { type: condition.type }
  }
  if (condition.amount === 0) return { type: condition.type }
  return {
    type: condition.type,
    [AMOUNT_FIELDS[condition.type]]: condition.amount,
  }
}

function serializeRule(rule: GroupAccessRule): StoredRule {
  const stored: StoredRule = { logic: rule.logic }
  if (rule.conditions.length > 0) {
    stored.conditions = rule.conditions.map(serializeCondition)
  }
  if (rule.rules.length > 0) stored.rules = rule.rules.map(serializeRule)
  return stored
}

/** Writes thresholds in the backend's field order with empty values omitted. */
export function serializeGroupAccessRules(
  thresholds: GroupAccessThreshold[]
): StoredRule[] {
  return thresholds.map((threshold) => ({
    group: threshold.group,
    ...serializeRule(threshold),
  }))
}

/**
 * The amount an admin edits for a balance or spend threshold: the stored quota
 * in the site's display currency (raw quota when the site shows tokens), with
 * the fewest decimals that still convert back to exactly that quota.
 */
export function groupAccessQuotaToAmount(quota: number): string {
  const amount = quotaUnitsToDollars(quota)
  for (let digits = 0; digits <= MAX_AMOUNT_DIGITS; digits++) {
    const fixed = amount.toFixed(digits)
    const text = digits === 0 ? fixed : fixed.replace(/\.?0+$/, '')
    if (parseQuotaFromDollars(Number(text)) === quota) return text
  }
  return amount.toFixed(MAX_AMOUNT_DIGITS)
}

/** A balance or spend threshold as money, exact to the quota unit. */
export function formatGroupAccessQuota(quota: number, locale?: string): string {
  const amount = Number(groupAccessQuotaToAmount(quota))
  if (getCurrencyDisplay().meta.kind === 'tokens') {
    return formatNumber(amount, locale)
  }
  return formatLocalCurrencyAmount(amount, {
    digitsLarge: MAX_AMOUNT_DIGITS,
    digitsSmall: MAX_AMOUNT_DIGITS,
    locale,
  })
}

/** The largest balance or spend amount the backend accepts, rounded down to cents. */
function maxGroupAccessQuotaLabel(locale?: string): string {
  if (getCurrencyDisplay().meta.kind === 'tokens') {
    return formatNumber(GROUP_ACCESS_MAX_QUOTA, locale)
  }
  const amount = quotaUnitsToDollars(GROUP_ACCESS_MAX_QUOTA)
  return formatLocalCurrencyAmount(Math.floor(amount * 100) / 100, { locale })
}

function collectRuleIssues(
  rule: GroupAccessRule,
  issues: GroupAccessIssue[],
  locale?: string
): void {
  if (rule.conditions.length === 0 && rule.rules.length === 0) {
    issues.push({
      id: rule.id,
      message: 'Add at least one condition to this group.',
    })
  }
  for (const condition of rule.conditions) {
    if (
      condition.type === 'oauth' &&
      !condition.providers.some((provider) => provider.trim())
    ) {
      issues.push({
        id: condition.id,
        message: 'Enter at least one OAuth provider.',
      })
    }
    if (
      (condition.type === 'balance' || condition.type === 'spend') &&
      (condition.amount < 0 || condition.amount > GROUP_ACCESS_MAX_QUOTA)
    ) {
      issues.push({
        id: condition.id,
        message: 'Enter an amount from 0 to {{max}}.',
        values: { max: maxGroupAccessQuotaLabel(locale) },
      })
    }
  }
  for (const child of rule.rules) collectRuleIssues(child, issues, locale)
}

/** Problems the backend would reject, or would silently drop on save. */
export function groupAccessIssues(
  thresholds: GroupAccessThreshold[],
  locale?: string
): GroupAccessIssue[] {
  const issues: GroupAccessIssue[] = []
  for (const threshold of thresholds) {
    if (!threshold.group.trim()) {
      issues.push({
        id: `${threshold.id}:group`,
        message: 'Enter a group name.',
      })
    }
    collectRuleIssues(threshold, issues, locale)
  }
  return issues
}

/** Every node id inside a rule, for matching issues to the card that owns them. */
export function groupAccessRuleIds(rule: GroupAccessRule): Set<string> {
  const ids = new Set<string>([rule.id])
  for (const condition of rule.conditions) ids.add(condition.id)
  for (const child of rule.rules) {
    for (const id of groupAccessRuleIds(child)) ids.add(id)
  }
  return ids
}

type Translate = (key: string, options?: TOptions) => string

export function describeGroupAccessCondition(
  condition: GroupAccessCondition,
  t: Translate,
  locale?: string
): string {
  if (condition.type === 'oauth') {
    return t('Linked OAuth account: {{providers}}', {
      providers: condition.providers.join(' / ') || '—',
    })
  }
  if (condition.type === 'github_registration_days') {
    return t('GitHub account older than {{days}} days', {
      days: formatNumber(condition.amount, locale),
    })
  }
  const amount = formatGroupAccessQuota(condition.amount, locale)
  return condition.type === 'balance'
    ? t('Balance at least {{amount}}', { amount })
    : t('Total spend at least {{amount}}', { amount })
}

/** One line for a rule: nested groups in parentheses, joined by AND / OR. */
export function describeGroupAccessRule(
  rule: GroupAccessRule,
  t: Translate,
  locale?: string,
  nested = false
): string {
  const parts = [
    ...rule.conditions.map((condition) =>
      describeGroupAccessCondition(condition, t, locale)
    ),
    ...rule.rules.map((child) =>
      describeGroupAccessRule(child, t, locale, true)
    ),
  ]
  if (parts.length === 0) return '—'
  const text = parts.join(rule.logic === 'or' ? ' OR ' : ' AND ')
  return nested && parts.length > 1 ? `(${text})` : text
}
