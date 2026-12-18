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
import { useQuery } from '@tanstack/react-query'
import type { TFunction } from 'i18next'
import type { ReactNode } from 'react'
import { useTranslation } from 'react-i18next'

import { StaticDataTable } from '@/components/data-table'
import { SideDrawerSection } from '@/components/drawer-layout'
import { EmptyState } from '@/components/empty-state'
import { ErrorState } from '@/components/error-state'
import { LoadingState } from '@/components/loading-state'
import { StatusBadge, type StatusVariant } from '@/components/status-badge'
import { Alert, AlertDescription } from '@/components/ui/alert'
import { toIntlLocale } from '@/i18n/languages'
import { formatNumber, formatTimestampToDate } from '@/lib/format'
import { requireServerSuccess } from '@/lib/server-error-message'
import { cn } from '@/lib/utils'

import { getUserRegistrationRisk } from '../api'
import type {
  RegistrationRisk,
  RegistrationRiskSummary,
  RiskSignal,
} from '../types'

function decisionLabel(
  decision: RegistrationRiskSummary['decision'],
  t: TFunction
) {
  switch (decision) {
    case 'withheld':
      return t('Withheld')
    case 'blocked':
      return t('Blocked')
    default:
      return t('Granted')
  }
}

// In observe mode a withheld decision is only recorded, so it is a warning
// rather than an applied penalty.
function decisionVariant(summary: RegistrationRiskSummary): StatusVariant {
  if (summary.decision === 'granted') return 'neutral'
  return summary.mode === 'enforce' ? 'danger' : 'warning'
}

function modeLabel(mode: RegistrationRiskSummary['mode'], t: TFunction) {
  switch (mode) {
    case 'observe':
      return t('Observe only')
    case 'enforce':
      return t('Enforce')
    default:
      return t('Off')
  }
}

function signalLabel(code: string, t: TFunction) {
  switch (code) {
    case 'ip_hosting':
      return t('Hosting or data center network')
    case 'ip_tor':
      return t('Tor exit node')
    case 'ip_abuse':
      return t('Reported for abuse (AbuseIPDB)')
    case 'ip_reuse':
      return t('IP used for earlier sign-ups')
    case 'subnet_burst':
      return t('Sign-up burst from the same subnet')
    case 'global_burst':
      return t('Site-wide sign-up burst')
    case 'ua_automation':
      return t('Automation tool user agent')
    case 'browser_headers':
      return t('Missing browser headers')
    case 'inviter_network':
      return t('Same network as the inviter')
    case 'inviter_held':
      return t('Inviter is on hold')
    case 'lookup_failed':
      return t('IP lookup failed')
    default:
      return code
  }
}

export function RegistrationRiskBadge(props: {
  summary?: RegistrationRiskSummary
}) {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  if (!props.summary) {
    return <span className='text-muted-foreground text-sm'>—</span>
  }
  return (
    <div className='flex min-w-0 items-center gap-1.5'>
      <StatusBadge
        label={`${formatNumber(props.summary.score, locale)} · ${decisionLabel(props.summary.decision, t)}`}
        variant={decisionVariant(props.summary)}
        copyable={false}
        className='font-normal'
      />
      {props.summary.mode === 'observe' && (
        <span
          className='text-muted-foreground text-xs'
          title={t('Scored in observe mode, bonuses were not withheld')}
        >
          {t('Observe mode')}
        </span>
      )}
    </div>
  )
}

function RiskField(props: {
  label: string
  children: ReactNode
  wide?: boolean
}) {
  return (
    <div className={cn('min-w-0', props.wide && 'sm:col-span-2')}>
      <dt className='text-muted-foreground text-xs'>{props.label}</dt>
      <dd className='mt-0.5 text-sm break-words'>{props.children}</dd>
    </div>
  )
}

// Shows one assessment with its signals. A preview (the settings test) has no
// request context, so it leaves out the sign-up method, user agent and time.
export function RegistrationRiskDetails(props: {
  risk: RegistrationRisk
  signals: RiskSignal[] | null
  preview?: boolean
}) {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  const risk = props.risk
  const asn = risk.asn > 0 ? `AS${risk.asn} ${risk.as_name}`.trim() : '—'
  return (
    <div className='flex min-w-0 flex-col gap-3'>
      <dl className='grid min-w-0 grid-cols-1 gap-x-4 gap-y-3 sm:grid-cols-2'>
        <RiskField label={t('Risk score')}>
          <span className='font-mono tabular-nums'>
            {formatNumber(risk.score, locale)}
          </span>
        </RiskField>
        <RiskField label={t('Decision')}>
          <StatusBadge
            label={decisionLabel(risk.decision, t)}
            variant={decisionVariant(risk)}
            copyable={false}
          />
        </RiskField>
        <RiskField label={t('Risk control mode')}>
          {modeLabel(risk.mode, t)}
        </RiskField>
        {!props.preview && (
          <RiskField label={t('Sign-up method')}>
            <span className='font-mono'>{risk.method || '—'}</span>
          </RiskField>
        )}
        <RiskField label={t('IP address')}>
          <span className='font-mono'>{risk.ip || '—'}</span>
        </RiskField>
        <RiskField label={t('Subnet')}>
          <span className='font-mono'>{risk.subnet || '—'}</span>
        </RiskField>
        <RiskField label={t('ASN')}>{asn}</RiskField>
        <RiskField label={t('Usage type')}>{risk.usage_type || '—'}</RiskField>
        <RiskField label={t('Abuse confidence score')}>
          <span className='font-mono tabular-nums'>
            {formatNumber(risk.abuse_score, locale)}
          </span>
        </RiskField>
        {!props.preview && (
          <RiskField label={t('Assessed at')}>
            <span className='font-mono tabular-nums'>
              {formatTimestampToDate(risk.created_at)}
            </span>
          </RiskField>
        )}
        {!props.preview && (
          <RiskField label={t('User Agent')} wide>
            <span className='font-mono text-xs break-all'>
              {risk.user_agent || '—'}
            </span>
          </RiskField>
        )}
      </dl>
      <StaticDataTable
        columns={[
          {
            id: 'signal',
            header: t('Signal'),
            cell: (signal) => signalLabel(signal.code, t),
          },
          {
            id: 'points',
            header: t('Points'),
            className: 'w-20',
            cell: (signal) => (
              <span className='font-mono tabular-nums'>
                +{formatNumber(signal.points, locale)}
              </span>
            ),
          },
          {
            id: 'detail',
            header: t('Details'),
            cell: (signal) => signal.detail || '—',
          },
        ]}
        data={props.signals ?? []}
        getRowKey={(signal) => signal.code}
        emptyContent={t('No risk signals')}
      />
    </div>
  )
}

export function UserRegistrationRiskSection(props: { userId: number }) {
  const { t } = useTranslation()
  const query = useQuery({
    queryKey: ['user-registration-risk', props.userId],
    queryFn: async () =>
      requireServerSuccess(await getUserRegistrationRisk(props.userId)).data,
  })
  let content: ReactNode
  if (query.isPending) {
    content = <LoadingState inline size='sm' message={t('Loading...')} />
  } else if (query.isError) {
    content = (
      <ErrorState
        className='min-h-0 p-4'
        title={t('Failed to load')}
        onRetry={() => void query.refetch()}
      />
    )
  } else if (!query.data?.risk) {
    content = (
      <EmptyState
        className='min-h-0 p-4'
        title={t('No registration risk assessment')}
        description={t(
          'Accounts created before risk control was turned on, while it was off, or by an administrator have no assessment.'
        )}
      />
    )
  } else {
    content = (
      <RegistrationRiskDetails
        risk={query.data.risk}
        signals={query.data.signals}
      />
    )
  }
  return (
    <SideDrawerSection>
      <h3 className='text-sm font-medium'>{t('Registration risk')}</h3>
      {query.data?.inviter_held && (
        <Alert>
          <AlertDescription>
            {t(
              'This user is on hold as an inviter: their pending referral rewards are frozen and affiliate transfers are paused.'
            )}
          </AlertDescription>
        </Alert>
      )}
      {content}
    </SideDrawerSection>
  )
}
