/*
Copyright (C) 2023-2026 QuantumNous

This program is free software: you can redistribute it and/or modify
it under the terms of the GNU Affero General Public License as published by
the Free Software Foundation, either version 3 of the License, or
(at your option) any later version.
*/
import { useQuery } from '@tanstack/react-query'
import { useMemo } from 'react'
import { useTranslation } from 'react-i18next'

import { MultiSelect } from '@/components/multi-select'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { getEnabledModels } from '@/features/channels/api'
import { DegradationControls } from '@/features/status-check/degradation-controls'
import { degradationConfig } from '@/features/status-check/lib/degradation'
import { requireServerSuccess } from '@/lib/server-error-message'
import { cn } from '@/lib/utils'

import { SettingsSwitchField } from '../components/settings-form-layout'
import {
  DEGRADATION_INTERVAL_MAX,
  DEGRADATION_INTERVAL_MIN,
  DEGRADATION_MAX_MODELS,
  type DegradationGroupConfig,
} from './status-check-degradation-options'

export function StatusCheckDegradationConfig(props: {
  group: string
  value: DegradationGroupConfig
  onChange: (update: Partial<DegradationGroupConfig>) => void
  /** Shown under the interval when it fails validation. */
  intervalError?: string
  className?: string
}) {
  const { t } = useTranslation()
  const modelsQuery = useQuery({
    queryKey: ['status-check', 'group-models', props.group],
    queryFn: async () =>
      requireServerSuccess(await getEnabledModels(props.group)),
    staleTime: 60 * 1000,
  })
  const selectedModels = props.value.models.map((entry) => entry.model)
  const modelOptions = useMemo(() => {
    // Keep saved models selectable even if the group no longer serves them.
    const names = new Set([
      ...(modelsQuery.data?.data ?? []),
      ...props.value.models.map((entry) => entry.model),
    ])
    return [...names].sort().map((name) => ({ label: name, value: name }))
  }, [modelsQuery.data, props.value.models])
  const controlId = `status-check-degradation-${props.group}`

  return (
    <div className={cn('space-y-4 border-t pt-4', props.className)}>
      <SettingsSwitchField
        controlId={controlId}
        checked={props.value.enabled}
        onCheckedChange={(enabled) => props.onChange({ enabled })}
        label={t('Model degradation detection')}
        description={t(
          'Choose a detection method for each model. New models start on Auto: the Astra test first for gpt-6.3-astra models, fingerprinting for the rest.'
        )}
      />
      <div className='grid gap-4 sm:grid-cols-2'>
        <div className='space-y-2'>
          <Label htmlFor={`${controlId}-interval`}>
            {t('Check interval (minutes)')}
          </Label>
          <Input
            id={`${controlId}-interval`}
            type='number'
            min={DEGRADATION_INTERVAL_MIN}
            max={DEGRADATION_INTERVAL_MAX}
            step={1}
            disabled={!props.value.enabled}
            aria-invalid={!!props.intervalError}
            value={props.value.interval_minutes}
            onChange={(event) => {
              if (Number.isFinite(event.target.valueAsNumber)) {
                props.onChange({
                  interval_minutes: event.target.valueAsNumber,
                })
              }
            }}
          />
          <p className='text-muted-foreground text-xs'>
            {t(
              'Checks use upstream tokens. Fingerprinting takes three samples and retries each failed sample once.'
            )}
          </p>
          {props.intervalError && (
            <p className='text-destructive text-xs' role='alert'>
              {props.intervalError}
            </p>
          )}
        </div>
        <div className='space-y-2'>
          <Label htmlFor={`${controlId}-models`}>{t('Models to check')}</Label>
          <MultiSelect
            id={`${controlId}-models`}
            options={modelOptions}
            selected={selectedModels}
            onChange={(models) => {
              const next = models
                .slice(0, DEGRADATION_MAX_MODELS)
                .map(
                  (model) =>
                    props.value.models.find((entry) => entry.model === model) ??
                    degradationConfig(model, 'auto')
                )
              props.onChange({ models: next })
            }}
            placeholder={t('Select models in this group')}
            emptyText={t('No matching models')}
            disabled={!props.value.enabled}
            maxVisibleChips={6}
          />
        </div>
      </div>
      {props.value.models.length > 0 && (
        <ul className='divide-y rounded-md border'>
          {props.value.models.map((entry, index) => (
            <li key={entry.model} className='space-y-2 px-3 py-3'>
              <span
                className='block truncate font-mono text-sm'
                title={entry.model}
              >
                {entry.model}
              </span>
              <DegradationControls
                value={entry}
                disabled={!props.value.enabled}
                onChange={(value) =>
                  props.onChange({
                    models: props.value.models.map((candidate, i) =>
                      i === index ? value : candidate
                    ),
                  })
                }
              />
            </li>
          ))}
        </ul>
      )}
    </div>
  )
}
