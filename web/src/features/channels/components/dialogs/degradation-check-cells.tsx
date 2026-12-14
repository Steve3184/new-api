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
import { Loader2 } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { StatusBadge, type StatusVariant } from '@/components/status-badge'
import { Progress } from '@/components/ui/progress'
import type { StatusDegradationCheckStatus } from '@/features/performance-metrics/types'
import { DEGRADATION_STATUS } from '@/features/status-check/constants'
import { toIntlLocale } from '@/i18n/languages'
import { formatNumber } from '@/lib/format'
import { cn } from '@/lib/utils'

import type {
  ChannelDegradationResult,
  DegradationSampleProgress,
} from '../../api'
import type { DegradationCheck } from '../../hooks/use-degradation-checks'

const VERDICT_VARIANT: Record<StatusDegradationCheckStatus, StatusVariant> = {
  passed: 'success',
  degraded: 'danger',
  error: 'warning',
}

export function DegradationStatusCell(props: { check?: DegradationCheck }) {
  const { t } = useTranslation()

  if (!props.check) {
    return (
      <StatusBadge label={t('Not tested')} variant='neutral' copyable={false} />
    )
  }
  if (props.check.status === 'checking') {
    return (
      <StatusBadge variant='info' copyable={false}>
        <Loader2 className='size-3.5 shrink-0 animate-spin' />
        <span className='min-w-0 truncate leading-normal'>
          {t('Testing...')}
        </span>
      </StatusBadge>
    )
  }
  if (props.check.status === 'failed') {
    return (
      <StatusBadge
        label={t('Check failed')}
        variant='warning'
        copyable={false}
      />
    )
  }
  const status = props.check.result.status
  return (
    <StatusBadge
      label={t(DEGRADATION_STATUS[status].labelKey)}
      variant={VERDICT_VARIANT[status]}
      copyable={false}
    />
  )
}

export function DegradationResultCell(props: { check?: DegradationCheck }) {
  const { t } = useTranslation()
  const check = props.check

  if (!check) {
    return <span className='text-muted-foreground text-sm'>-</span>
  }
  if (check.status === 'failed') {
    return (
      <p
        className='text-muted-foreground line-clamp-2 text-xs leading-snug wrap-break-word'
        title={check.error}
      >
        {check.error}
      </p>
    )
  }
  if (check.status === 'done') {
    return <DegradationVerdict method={check.method} result={check.result} />
  }
  return (
    <div className='space-y-1.5'>
      {check.fallback && <AstraFallbackNote />}
      {check.samples.length > 0 ? (
        <div className='grid grid-cols-3 gap-3'>
          {check.samples.map((sample) => (
            <FingerprintSampleProgress key={sample.index} sample={sample} />
          ))}
        </div>
      ) : (
        <div className='text-muted-foreground flex min-w-0 items-center gap-2 text-sm'>
          <Loader2 className='size-4 shrink-0 animate-spin' />
          <span className='truncate'>
            {check.loadingReference
              ? t('Loading Dubias reference data...')
              : t('Testing...')}
          </span>
        </div>
      )}
    </div>
  )
}

function AstraFallbackNote() {
  const { t } = useTranslation()
  return (
    <p className='text-xs leading-snug text-amber-600 dark:text-amber-400'>
      {t('The 6.3 Astra test failed. Switched to fingerprint detection.')}
    </p>
  )
}

function FingerprintSampleProgress(props: {
  sample: DegradationSampleProgress
}) {
  const { t } = useTranslation()
  const sample = props.sample
  const label =
    sample.attempt > 1
      ? t('Sample {{index}} · retry', { index: sample.index + 1 })
      : t('Sample {{index}}', { index: sample.index + 1 })

  // The column order gives the sample number; it is kept in the tooltip and
  // the accessible name.
  return (
    <div className='min-w-0 space-y-1.5' title={label}>
      <div className='flex items-center justify-between gap-1 text-xs tabular-nums'>
        <span className='text-muted-foreground truncate'>
          {sample.count}/{sample.expected}
        </span>
        {sample.attempt > 1 && (
          <span className='shrink-0 text-amber-600 dark:text-amber-400'>
            {t('Retrying')}
          </span>
        )}
      </div>
      <Progress
        value={Math.min(100, (sample.count / sample.expected) * 100)}
        aria-label={label}
        className={cn(
          sample.state === 'waiting' && '*:animate-pulse',
          sample.state === 'done' &&
            '**:data-[slot=progress-indicator]:bg-emerald-500',
          sample.state === 'failed' &&
            '**:data-[slot=progress-indicator]:bg-red-500'
        )}
      />
    </div>
  )
}

function DegradationVerdict(props: {
  method: DegradationCheck['method']
  result: ChannelDegradationResult
}) {
  const { t, i18n } = useTranslation()
  const result = props.result
  // An auto check reports the test that decided it.
  const method = result.method ?? props.method
  const lines: string[] = []

  if (result.reason === 'reference_unavailable') {
    lines.push(t('Could not load the Dubias reference data.'))
  } else if (result.reason === 'sampling_failed') {
    lines.push(t('Fingerprint sampling failed after retry.'))
  } else if (result.reason === 'unscorable') {
    lines.push(t('Dubias could not score these samples.'))
  } else if (result.reason === 'unknown_model') {
    lines.push(t('The requested model is not in the reference set.'))
  }
  if (method === 'astra' && result.status === 'degraded') {
    lines.push(t('The upstream rejected reasoning.effort = disabled.'))
  }
  if (result.answer && method !== 'astra') {
    const label = method === 'fingerprint' ? t('Closest match') : t('Answer')
    let line = `${label}: ${result.answer}`
    if (result.confidence != null) {
      const confidence = formatNumber(
        result.confidence * 100,
        toIntlLocale(i18n.resolvedLanguage || i18n.language)
      )
      line += ` · ${t('Confidence')}: ${confidence}%`
    }
    lines.push(line)
  }

  if (!lines.length && !result.fallback) {
    return <span className='text-muted-foreground text-sm'>-</span>
  }
  return (
    <div className='text-muted-foreground space-y-0.5 text-xs leading-snug wrap-break-word'>
      {result.fallback && <AstraFallbackNote />}
      {lines.map((line) => (
        <p key={line}>{line}</p>
      ))}
    </div>
  )
}
