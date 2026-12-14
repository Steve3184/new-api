/*
Copyright (C) 2023-2026 QuantumNous

This program is free software: you can redistribute it and/or modify
it under the terms of the GNU Affero General Public License as published by
the Free Software Foundation, either version 3 of the License, or
(at your option) any later version.
*/

import { useId } from 'react'
import { useTranslation } from 'react-i18next'

import { Label } from '@/components/ui/label'
import {
  Select,
  SelectContent,
  SelectGroup,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select'

import {
  DEGRADATION_EFFORTS,
  DEGRADATION_METHODS,
  type DegradationModelConfig,
  degradationConfig,
  degradationLabel,
  isAstraModel,
} from './lib/degradation'

/**
 * The method and effort of a model's check. Without a model it sets them for
 * many models at once; astraAvailable then decides whether the Astra test is
 * offered.
 */
export function DegradationControls(props: {
  value: DegradationModelConfig
  disabled: boolean
  onChange: (value: DegradationModelConfig) => void
  astraAvailable?: boolean
}) {
  const { t } = useTranslation()
  const id = useId()
  const { model, method, effort } = props.value
  const astra = isAstraModel(model)
  const methods = DEGRADATION_METHODS.filter(
    (value) => value !== 'astra' || (props.astraAvailable ?? astra)
  ).map((value) => ({ value, label: degradationLabel(value, t) }))
  const efforts = DEGRADATION_EFFORTS.map((value) => ({
    value: value || 'default',
    label: value || t('Model default'),
  }))

  return (
    <div className='grid gap-3 sm:grid-cols-2'>
      <div className='min-w-0 space-y-1.5'>
        <Label htmlFor={id}>{t('Detection method')}</Label>
        <Select
          items={methods}
          value={method ?? (astra ? 'astra' : 'candy')}
          disabled={props.disabled}
          onValueChange={(value) => {
            if (value) props.onChange(degradationConfig(model, value, effort))
          }}
        >
          <SelectTrigger
            id={id}
            className='w-full'
            aria-label={
              model ? t('Detection method for {{model}}', { model }) : undefined
            }
          >
            <SelectValue />
          </SelectTrigger>
          <SelectContent className='w-max min-w-(--anchor-width)'>
            <SelectGroup>
              {methods.map((item) => (
                <SelectItem key={item.value} value={item.value}>
                  {item.label}
                </SelectItem>
              ))}
            </SelectGroup>
          </SelectContent>
        </Select>
      </div>
      {!astra && (
        <div className='min-w-0 space-y-1.5'>
          <Label htmlFor={`${id}-effort`}>{t('Reasoning effort')}</Label>
          <Select
            items={efforts}
            value={effort || 'default'}
            disabled={props.disabled || method === 'astra'}
            onValueChange={(value) => {
              if (!value) return
              props.onChange({
                ...props.value,
                effort: value === 'default' ? '' : value,
              })
            }}
          >
            <SelectTrigger
              id={`${id}-effort`}
              className='w-full'
              aria-label={
                model
                  ? t('Reasoning effort for {{model}}', { model })
                  : undefined
              }
            >
              <SelectValue />
            </SelectTrigger>
            <SelectContent>
              <SelectGroup>
                {efforts.map((item) => (
                  <SelectItem key={item.value} value={item.value}>
                    {item.label}
                  </SelectItem>
                ))}
              </SelectGroup>
            </SelectContent>
          </Select>
        </div>
      )}
    </div>
  )
}
