/*
Copyright (C) 2023-2026 QuantumNous

This program is free software: you can redistribute it and/or modify
it under the terms of the GNU Affero General Public License as published by
the Free Software Foundation, either version 3 of the License, or
(at your option) any later version.
*/

import type { TFunction } from 'i18next'

// auto runs the Astra test on 6.3 Astra models, falling back to a
// fingerprint when that check fails, and a fingerprint on other models.
export const DEGRADATION_METHODS = [
  'auto',
  'candy',
  'astra',
  'fingerprint',
] as const
export type DegradationMethod = (typeof DEGRADATION_METHODS)[number]

export type DegradationModelConfig = {
  model: string
  method?: DegradationMethod
  effort: string
}

export function isAstraModel(model: string) {
  return model.toLowerCase().includes('gpt-6.3-astra')
}

export function degradationConfig(
  model: string,
  method?: DegradationMethod,
  effort = ''
): DegradationModelConfig {
  const astra = isAstraModel(model)
  const defaultMethod = astra ? 'astra' : 'candy'
  return {
    model,
    method: method ?? defaultMethod,
    effort: astra ? '' : effort,
  }
}

export function degradationLabel(method: DegradationMethod, t: TFunction) {
  switch (method) {
    case 'auto':
      return t('Auto')
    case 'astra':
      return t('6.3 Astra test')
    case 'fingerprint':
      return t('Model fingerprint detection')
    case 'candy':
      return t('Candy test')
  }
}

// Mirrors perfmetrics.StatusCheckDegradationEfforts; '' keeps the model default.
export const DEGRADATION_EFFORTS = [
  '',
  'none',
  'minimal',
  'low',
  'medium',
  'high',
  'xhigh',
  'max',
] as const
