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
*/
import { useMemo, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { JsonCodeEditor } from '@/components/json-code-editor'
import { Field, FieldLabel } from '@/components/ui/field'
import {
  Select,
  SelectContent,
  SelectGroup,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select'
import { toIntlLocale } from '@/i18n/languages'

import { SettingsPageFormActions } from '../components/settings-page-context'
import { useUpdateOption } from '../hooks/use-update-option'
import { normalizeJsonString, validateJsonString } from '../models/utils'
import {
  GroupAccessPreview,
  GroupAccessThresholdEditor,
} from './group-access-rule-editor'
import {
  groupAccessIssues,
  parseGroupAccessRules,
  serializeGroupAccessRules,
  type GroupAccessThreshold,
} from './group-access-rules'

const DEFAULT_RULES = `[
  {
    "group": "free",
    "logic": "or",
    "rules": [
      { "logic": "and", "conditions": [{ "type": "oauth", "providers": ["linuxdo"] }] },
      { "logic": "and", "conditions": [{ "type": "oauth", "providers": ["github"] }, { "type": "github_registration_days", "days": 90 }] }
    ]
  }
]`

type EditorMode = 'visual' | 'json'

function formatThresholds(thresholds: GroupAccessThreshold[]): string {
  return JSON.stringify(serializeGroupAccessRules(thresholds), null, 2)
}

export function GroupAccessRulesSection(props: { defaultValue: string }) {
  const { t, i18n } = useTranslation()
  const updateOption = useUpdateOption()
  const initialValue = useMemo(
    () => normalizeJsonString(props.defaultValue || '[]'),
    [props.defaultValue]
  )
  const [loadedValue, setLoadedValue] = useState(initialValue)
  const [value, setValue] = useState(initialValue)
  const [thresholds, setThresholds] = useState(() =>
    parseGroupAccessRules(initialValue)
  )
  const [mode, setMode] = useState<EditorMode>(() =>
    parseGroupAccessRules(initialValue) ? 'visual' : 'json'
  )

  const load = (source: string) => {
    const parsed = parseGroupAccessRules(source)
    setValue(source)
    setThresholds(parsed)
    setMode(parsed ? 'visual' : 'json')
  }

  // A saved value that matches the draft keeps the editor as it is; anything
  // else (the backend normalized it, or another admin changed it) reloads.
  if (loadedValue !== initialValue) {
    setLoadedValue(initialValue)
    if (normalizeJsonString(value) !== initialValue) load(initialValue)
  }

  const validation = validateJsonString(value, {
    predicate: (parsed) =>
      Array.isArray(parsed) &&
      parsed.every(
        (rule) =>
          typeof rule === 'object' &&
          rule !== null &&
          typeof (rule as { group?: unknown }).group === 'string'
      ),
    predicateMessage: t('JSON structure is invalid'),
  })
  const visual = mode === 'visual' && thresholds !== null
  const issues = visual
    ? groupAccessIssues(
        thresholds,
        toIntlLocale(i18n.resolvedLanguage || i18n.language)
      )
    : []
  const preview = visual ? thresholds : parseGroupAccessRules(value)

  const changeThresholds = (next: GroupAccessThreshold[]) => {
    setThresholds(next)
    setValue(formatThresholds(next))
  }

  const changeMode = (next: EditorMode) => {
    if (next === mode) return
    if (next === 'visual') {
      // Keep the open cards when the JSON was not edited in between.
      const unchanged = thresholds && formatThresholds(thresholds) === value
      const parsed = unchanged ? thresholds : parseGroupAccessRules(value)
      if (!parsed) {
        toast.error(
          t(
            'This expression cannot be edited visually without losing information.'
          )
        )
        return
      }
      setThresholds(parsed)
    }
    setMode(next)
  }

  const save = async () => {
    if (!validation.valid || issues.length > 0) return
    await updateOption.mutateAsync({
      key: 'console_setting.group_access_rules',
      value: normalizeJsonString(value),
    })
  }

  return (
    <>
      <SettingsPageFormActions
        onSave={save}
        onReset={() => load(initialValue)}
        isSaving={updateOption.isPending}
        isSaveDisabled={!validation.valid || issues.length > 0}
        saveLabel='Save access rules'
      />
      {/* The settings page scrolls; this section keeps its full height in that
          flex column instead of shrinking and clipping the rules. */}
      <section
        aria-label={t('Group Access Thresholds')}
        className='@container/group-access flex shrink-0 flex-col gap-4'
      >
        <div className='grid gap-3 sm:grid-cols-[minmax(0,1fr)_auto] sm:items-end'>
          <p className='text-muted-foreground text-sm'>
            {t(
              'Set per-group access rules with nested AND/OR expressions, OAuth providers, GitHub account age, minimum balance, or user spend amount.'
            )}
          </p>
          <Field className='gap-2'>
            <FieldLabel>{t('Editor mode')}</FieldLabel>
            <Select
              items={[
                { value: 'visual', label: t('Visual editor') },
                { value: 'json', label: t('Raw JSON') },
              ]}
              value={mode}
              onValueChange={(next) => next && changeMode(next as EditorMode)}
            >
              <SelectTrigger
                aria-label={t('Editor mode')}
                className='w-full sm:w-56'
                size='sm'
              >
                <SelectValue />
              </SelectTrigger>
              <SelectContent>
                <SelectGroup>
                  <SelectItem value='visual'>{t('Visual editor')}</SelectItem>
                  <SelectItem value='json'>{t('Raw JSON')}</SelectItem>
                </SelectGroup>
              </SelectContent>
            </Select>
          </Field>
        </div>
        <div className='grid min-w-0 items-start gap-4 @min-[960px]/group-access:grid-cols-[minmax(0,1fr)_320px]'>
          <div className='bg-muted/30 min-w-0 space-y-3 rounded-md border p-3'>
            {visual ? (
              <GroupAccessThresholdEditor
                thresholds={thresholds}
                issues={issues}
                onChange={changeThresholds}
              />
            ) : (
              <>
                <JsonCodeEditor
                  value={value}
                  onChange={setValue}
                  name='group-access-rules'
                  ariaLabel={t('Raw JSON')}
                />
                {!validation.valid && (
                  <p role='alert' className='text-destructive text-sm'>
                    {validation.message || t('JSON structure is invalid')}
                  </p>
                )}
                <p className='text-muted-foreground text-sm'>
                  {t('Example rule')}:
                </p>
                <pre className='bg-background overflow-x-auto rounded-md border p-3 text-xs whitespace-pre-wrap'>
                  {DEFAULT_RULES}
                </pre>
              </>
            )}
          </div>
          <GroupAccessPreview
            thresholds={preview}
            className='@min-[960px]/group-access:sticky @min-[960px]/group-access:top-0'
          />
        </div>
      </section>
    </>
  )
}
