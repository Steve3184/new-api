/*
Copyright (C) 2023-2026 QuantumNous

This program is free software: you can redistribute it and/or modify
it under the terms of the GNU Affero General Public License as published by
the Free Software Foundation, either version 3 of the License, or
(at your option) any later version.
*/

import { useMutation } from '@tanstack/react-query'
import { useEffect, useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'

import { Dialog } from '@/components/dialog'
import { Alert, AlertDescription, AlertTitle } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { ComboboxInput } from '@/components/ui/combobox-input'
import { Label } from '@/components/ui/label'
import { DEGRADATION_STATUS } from '@/features/status-check/constants'
import { DegradationControls } from '@/features/status-check/degradation-controls'
import {
  degradationConfig,
  type DegradationModelConfig,
} from '@/features/status-check/lib/degradation'
import { toIntlLocale } from '@/i18n/languages'
import { formatNumber } from '@/lib/format'
import { handleServerError } from '@/lib/handle-server-error'

import { testChannelDegradation } from '../../api'
import { parseModelsList } from '../../lib/channel-utils'
import type { Channel } from '../../types'

export function ChannelDegradationDialog(props: {
  channel: Channel
  onClose: () => void
}) {
  const { t, i18n } = useTranslation()
  const models = [...new Set(parseModelsList(props.channel.models))]
  const [entry, setEntry] = useState(() => {
    const preferred = props.channel.test_model?.trim()
    const model =
      preferred && models.includes(preferred) ? preferred : models[0]
    return degradationConfig(model ?? '')
  })
  const pending = useRef<AbortController | null>(null)
  useEffect(() => () => pending.current?.abort(), [])
  const check = useMutation({
    mutationFn: (config: DegradationModelConfig) => {
      const controller = new AbortController()
      pending.current = controller
      return testChannelDegradation(props.channel.id, config, controller.signal)
    },
    retry: false,
    onError: (error) => handleServerError(error, t('Check failed')),
  })
  const update = (value: DegradationModelConfig) => {
    check.reset()
    setEntry(value)
  }
  const result = check.data
  const fingerprint = entry.method === 'fingerprint'
  let hint = t('The candy test expects the answer 21.')
  if (entry.method === 'astra') {
    hint = t(
      'Checks whether the Responses API accepts reasoning.effort = disabled.'
    )
  } else if (fingerprint) {
    hint = t(
      'Dubias compares three samples with its reference models. Each failed sample is retried once. Matches are estimates.'
    )
  }

  return (
    <Dialog
      open
      onOpenChange={(open) => {
        if (!open) props.onClose()
      }}
      title={t('Model degradation detection')}
      description={props.channel.name}
      contentClassName='sm:max-w-lg'
      bodyClassName='space-y-4'
      initialFocus={false}
      footer={
        <>
          <Button variant='outline' onClick={props.onClose}>
            {check.isPending ? t('Cancel') : t('Close')}
          </Button>
          <Button
            disabled={!entry.model || check.isPending}
            onClick={() => check.mutate(entry)}
          >
            {check.isPending ? t('Testing...') : t('Run check')}
          </Button>
        </>
      }
    >
      <div className='space-y-1.5'>
        <Label htmlFor='degradation-model'>{t('Model')}</Label>
        <ComboboxInput
          id='degradation-model'
          value={entry.model}
          options={models.map((model) => ({ label: model, value: model }))}
          onValueChange={(model) => update(degradationConfig(model))}
          disabled={check.isPending || !models.length}
          placeholder={t('No models available')}
          emptyText={t('No matching models')}
        />
      </div>
      {entry.model && (
        <>
          <DegradationControls
            value={entry}
            onChange={update}
            disabled={check.isPending}
          />
          <p className='text-muted-foreground text-xs'>{hint}</p>
        </>
      )}
      {result && (
        <Alert
          role='status'
          variant={result.status === 'passed' ? 'default' : 'destructive'}
        >
          <AlertTitle>
            {t(DEGRADATION_STATUS[result.status].labelKey)}
          </AlertTitle>
          <AlertDescription className='break-words'>
            {result.reason === 'reference_unavailable' &&
              t('Could not load the Dubias reference data.')}
            {result.reason === 'sampling_failed' &&
              t('Fingerprint sampling failed after retry.')}
            {result.reason === 'unscorable' &&
              t('Dubias could not score these samples.')}
            {result.reason === 'unknown_model' &&
              t('The requested model is not in the reference set.')}
            {entry.method === 'astra' &&
              result.status === 'degraded' &&
              t('The upstream rejected reasoning.effort = disabled.')}
            {result.answer && entry.method !== 'astra' && (
              <div>
                {fingerprint ? t('Closest match') : t('Answer')}:{' '}
                {result.answer}
              </div>
            )}
            {result.confidence != null && (
              <div>
                {t('Confidence')}:{' '}
                {formatNumber(
                  result.confidence * 100,
                  toIntlLocale(i18n.resolvedLanguage || i18n.language)
                )}
                %
              </div>
            )}
          </AlertDescription>
        </Alert>
      )}
    </Dialog>
  )
}
