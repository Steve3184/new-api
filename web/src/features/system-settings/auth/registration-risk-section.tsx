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
import { zodResolver } from '@hookform/resolvers/zod'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import i18next from 'i18next'
import { useState } from 'react'
import { useForm, useWatch } from 'react-hook-form'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import * as z from 'zod'

import { ErrorState } from '@/components/error-state'
import { LoadingState } from '@/components/loading-state'
import { StatusBadge } from '@/components/status-badge'
import { Alert, AlertDescription } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import {
  Form,
  FormControl,
  FormDescription,
  FormField,
  FormItem,
  FormLabel,
  FormMessage,
} from '@/components/ui/form'
import { Input } from '@/components/ui/input'
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select'
import { Textarea } from '@/components/ui/textarea'
import { RegistrationRiskDetails } from '@/features/users/components/registration-risk'
import { toIntlLocale } from '@/i18n/languages'
import { formatNumber, formatTimestampToDate } from '@/lib/format'
import { requireServerSuccess } from '@/lib/server-error-message'

import { getRegistrationRiskStatus, testRegistrationRiskIP } from '../api'
import { SettingsForm } from '../components/settings-form-layout'
import { SettingsPageFormActions } from '../components/settings-page-context'
import { SettingsSection } from '../components/settings-section'
import { useResetForm } from '../hooks/use-reset-form'
import { useUpdateOption } from '../hooks/use-update-option'
import type { RegistrationRiskStatus } from '../types'
import { isObjectRecord } from '../utils/json-validators'
import { safeNumberFieldProps } from '../utils/numeric-field'
import { SensitiveInput } from './bot-protection-section'
import { IP2LocationStatus } from './ip2location-status'

function wholeNumberSchema(min: number, max: number) {
  const error = () =>
    i18next.t('Enter a whole number from {{min}} to {{max}}', { min, max })
  return z.number({ error }).int({ error }).min(min, { error }).max(max, {
    error,
  })
}

const registrationRiskSchema = z.object({
  mode: z.enum(['off', 'observe', 'enforce']),
  reward_threshold: wholeNumberSchema(1, 100),
  block_threshold: wholeNumberSchema(0, 100),
  abuseipdb_api_key: z.string(),
  asn_mmdb_path: z.string(),
  ip2location_download_secret: z.string(),
  ip2location_update_days: wholeNumberSchema(1, 90),
  hosting_asns: z.string(),
  weights: z.string().refine(
    (value) => {
      if (!value.trim()) return true
      try {
        const parsed: unknown = JSON.parse(value)
        return (
          isObjectRecord(parsed) &&
          Object.values(parsed).every(
            (points) =>
              typeof points === 'number' &&
              Number.isInteger(points) &&
              points >= 0 &&
              points <= 100
          )
        )
      } catch {
        return false
      }
    },
    {
      error: () =>
        i18next.t(
          'Risk weights must be a JSON object of signal names to points'
        ),
    }
  ),
  ip_window_hours: wholeNumberSchema(1, 8760),
  subnet_max: wholeNumberSchema(0, 100000),
  global_hourly_max: wholeNumberSchema(0, 100000),
  inviter_window_hours: wholeNumberSchema(1, 8760),
  inviter_risky_invitees: wholeNumberSchema(0, 100000),
})

export type RegistrationRiskFormValues = z.infer<typeof registrationRiskSchema>

// The mode goes last so that enabling enforcement applies the thresholds
// saved in the same submit.
const SAVE_ORDER: Array<keyof RegistrationRiskFormValues> = [
  'reward_threshold',
  'block_threshold',
  'abuseipdb_api_key',
  'asn_mmdb_path',
  'ip2location_download_secret',
  'ip2location_update_days',
  'hosting_asns',
  'weights',
  'ip_window_hours',
  'subnet_max',
  'global_hourly_max',
  'inviter_window_hours',
  'inviter_risky_invitees',
  'mode',
]

type NumberFieldName =
  | 'reward_threshold'
  | 'block_threshold'
  | 'ip2location_update_days'
  | 'ip_window_hours'
  | 'subnet_max'
  | 'global_hourly_max'
  | 'inviter_window_hours'
  | 'inviter_risky_invitees'

export function RegistrationRiskSection(props: {
  defaultValues: RegistrationRiskFormValues
}) {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const updateOption = useUpdateOption()
  const form = useForm<RegistrationRiskFormValues>({
    resolver: zodResolver(registrationRiskSchema),
    defaultValues: props.defaultValues,
  })
  useResetForm(form, props.defaultValues)
  const statusQuery = useQuery({
    queryKey: ['registration-risk-status'],
    queryFn: async () =>
      requireServerSuccess(await getRegistrationRiskStatus()).data,
  })
  const mode = useWatch({ control: form.control, name: 'mode' })

  const onSubmit = async (values: RegistrationRiskFormValues) => {
    let saved = 0
    for (const key of SAVE_ORDER) {
      if (values[key] === props.defaultValues[key]) continue
      await updateOption.mutateAsync({
        key: `registration_risk.${key}`,
        value: String(values[key]),
      })
      saved++
    }
    if (saved === 0) {
      toast.info(t('No changes to save'))
      return
    }
    void queryClient.invalidateQueries({
      queryKey: ['registration-risk-status'],
    })
  }

  const modeLabels = {
    off: t('Off'),
    observe: t('Observe only'),
    enforce: t('Enforce'),
  }
  const modeDescriptions = {
    off: t('Sign-ups are not assessed.'),
    observe: t(
      'Every sign-up is scored and recorded, but bonuses are paid as before. Use this to tune the thresholds.'
    ),
    enforce: t(
      'Sign-ups at or above the bonus threshold keep their account without any bonus; sign-ups at or above the block threshold are rejected.'
    ),
  }

  const numberField = (
    name: NumberFieldName,
    label: string,
    description: string,
    range: { min: number; max: number }
  ) => (
    <FormField
      control={form.control}
      name={name}
      render={({ field }) => (
        <FormItem>
          <FormLabel>{label}</FormLabel>
          <FormControl>
            <Input
              type='number'
              min={range.min}
              max={range.max}
              step={1}
              {...safeNumberFieldProps(field)}
            />
          </FormControl>
          <FormDescription>{description}</FormDescription>
          <FormMessage />
        </FormItem>
      )}
    />
  )

  return (
    <SettingsSection title={t('Registration risk control')}>
      <Form {...form}>
        <SettingsForm onSubmit={form.handleSubmit(onSubmit)} autoComplete='off'>
          <SettingsPageFormActions
            onSave={form.handleSubmit(onSubmit)}
            isSaving={updateOption.isPending}
          />
          <Alert>
            <AlertDescription>
              {t(
                'Each sign-up gets a risk score from 0 to 100 based on its IP network, abuse reports, request headers, sign-up velocity and inviter. Behind a CDN or reverse proxy, set TRUSTED_PROXIES correctly before enforcing, otherwise every sign-up is scored by the proxy address.'
              )}
            </AlertDescription>
          </Alert>

          <FormField
            control={form.control}
            name='mode'
            render={({ field }) => (
              <FormItem data-settings-form-span='full'>
                <FormLabel>{t('Risk control mode')}</FormLabel>
                <Select
                  value={field.value}
                  onValueChange={(value) => {
                    if (value !== null) field.onChange(value)
                  }}
                >
                  <FormControl>
                    <SelectTrigger className='w-full md:w-72'>
                      <SelectValue>{modeLabels[field.value]}</SelectValue>
                    </SelectTrigger>
                  </FormControl>
                  <SelectContent>
                    <SelectItem value='off'>{modeLabels.off}</SelectItem>
                    <SelectItem value='observe'>
                      {modeLabels.observe}
                    </SelectItem>
                    <SelectItem value='enforce'>
                      {modeLabels.enforce}
                    </SelectItem>
                  </SelectContent>
                </Select>
                <FormDescription>{modeDescriptions[mode]}</FormDescription>
                <FormMessage />
              </FormItem>
            )}
          />

          {numberField(
            'reward_threshold',
            t('Bonus withholding threshold'),
            t(
              'Sign-ups scoring at or above this value receive no sign-up, invitation or binding bonus.'
            ),
            { min: 1, max: 100 }
          )}
          {numberField(
            'block_threshold',
            t('Block threshold'),
            t(
              'Sign-ups scoring at or above this value are rejected. 0 turns blocking off.'
            ),
            { min: 0, max: 100 }
          )}

          <div className='space-y-1 border-t pt-5'>
            <h3 className='text-sm font-semibold'>{t('IP intelligence')}</h3>
            <p className='text-muted-foreground text-xs'>
              {t(
                'IP2Location ASN LITE data is licensed under CC BY-SA 4.0 and requires attribution on your site.'
              )}
            </p>
          </div>
          <FormField
            control={form.control}
            name='asn_mmdb_path'
            render={({ field }) => (
              <FormItem>
                <FormLabel>{t('ASN database path')}</FormLabel>
                <FormControl>
                  <Input
                    placeholder='/data/IP2LOCATION-LITE-ASN.MMDB'
                    autoComplete='off'
                    {...field}
                  />
                </FormControl>
                <FormDescription>
                  {t(
                    'Server path to an ASN MMDB file: IP2Location ASN LITE, GeoLite2-ASN, DB-IP ASN Lite or IPinfo Lite. Leave it empty to use the database downloaded with the IP2Location token.'
                  )}
                </FormDescription>
                <FormMessage />
              </FormItem>
            )}
          />
          <FormField
            control={form.control}
            name='ip2location_download_secret'
            render={({ field }) => (
              <FormItem>
                <FormLabel>{t('IP2Location download token')}</FormLabel>
                <FormControl>
                  <SensitiveInput
                    type='password'
                    autoComplete='new-password'
                    {...field}
                  />
                </FormControl>
                <FormDescription>
                  {t(
                    'Optional. With a token and no ASN path, the server downloads the IP2Location ASN LITE database itself and keeps it up to date.'
                  )}
                </FormDescription>
                <FormMessage />
              </FormItem>
            )}
          />
          {numberField(
            'ip2location_update_days',
            t('IP2Location update interval (days)'),
            t(
              'How often the downloaded database is refreshed. IP2Location publishes LITE updates monthly and limits how often a token can download.'
            ),
            { min: 1, max: 90 }
          )}
          <FormField
            control={form.control}
            name='abuseipdb_api_key'
            render={({ field }) => (
              <FormItem>
                <FormLabel>{t('AbuseIPDB API key')}</FormLabel>
                <FormControl>
                  <SensitiveInput
                    type='password'
                    autoComplete='new-password'
                    {...field}
                  />
                </FormControl>
                <FormDescription>
                  {t(
                    'Optional. Adds the abuse confidence score, usage type and Tor exit node check for each sign-up IP.'
                  )}
                </FormDescription>
                <FormMessage />
              </FormItem>
            )}
          />
          <FormField
            control={form.control}
            name='hosting_asns'
            render={({ field }) => (
              <FormItem>
                <FormLabel>{t('Hosting networks')}</FormLabel>
                <FormControl>
                  <Textarea
                    rows={6}
                    className='font-mono text-xs'
                    spellCheck={false}
                    placeholder={'AS16509 # Amazon AWS\nAS14061 # DigitalOcean'}
                    {...field}
                  />
                </FormControl>
                <FormDescription>
                  {t(
                    'One ASN per line. The AS prefix is optional and # starts a comment. Sign-ups from these networks count as hosting traffic.'
                  )}
                </FormDescription>
                <FormMessage />
              </FormItem>
            )}
          />
          <FormField
            control={form.control}
            name='weights'
            render={({ field }) => (
              <FormItem>
                <FormLabel>{t('Signal weights')}</FormLabel>
                <FormControl>
                  <Textarea
                    rows={8}
                    className='font-mono text-xs'
                    spellCheck={false}
                    placeholder={
                      statusQuery.data
                        ? JSON.stringify(
                            statusQuery.data.default_weights,
                            null,
                            2
                          )
                        : undefined
                    }
                    {...field}
                  />
                </FormControl>
                <FormDescription>
                  {t(
                    'JSON object of signal names to points from 0 to 100. Signals you leave out keep their default; an empty field uses the defaults shown.'
                  )}
                </FormDescription>
                <FormMessage />
              </FormItem>
            )}
          />

          <div className='space-y-1 border-t pt-5'>
            <h3 className='text-sm font-semibold'>{t('Sign-up velocity')}</h3>
          </div>
          {numberField(
            'ip_window_hours',
            t('IP reuse window (hours)'),
            t(
              'Earlier sign-ups from the same IP within this window add the IP reuse signal.'
            ),
            { min: 1, max: 8760 }
          )}
          {numberField(
            'subnet_max',
            t('Sign-ups per subnet in 24 hours'),
            t(
              'Once this many sign-ups came from the same /24 (IPv4) or /48 (IPv6) network in 24 hours, the next ones add a signal. 0 turns this off.'
            ),
            { min: 0, max: 100000 }
          )}
          {numberField(
            'global_hourly_max',
            t('Site-wide sign-ups per hour'),
            t(
              'Once this many sign-ups happened site-wide in the last hour, the next ones add a signal. 0 turns this off.'
            ),
            { min: 0, max: 100000 }
          )}

          <div className='space-y-1 border-t pt-5'>
            <h3 className='text-sm font-semibold'>{t('Inviter review')}</h3>
          </div>
          {numberField(
            'inviter_window_hours',
            t('Inviter review window (hours)'),
            t('High-risk invitees are counted within this window.'),
            { min: 1, max: 8760 }
          )}
          {numberField(
            'inviter_risky_invitees',
            t('High-risk invitees before a hold'),
            t(
              'An inviter with this many withheld invitees in the window is put on hold and their pending rewards are frozen. 0 never holds automatically.'
            ),
            { min: 0, max: 100000 }
          )}
        </SettingsForm>
      </Form>

      <RiskServiceStatus
        status={statusQuery.data}
        isLoading={statusQuery.isPending}
        isError={statusQuery.isError}
        checkedAt={statusQuery.dataUpdatedAt}
        onRetry={() => void statusQuery.refetch()}
      />
      <RiskIpTest />
    </SettingsSection>
  )
}

function RiskServiceStatus(props: {
  status?: RegistrationRiskStatus
  isLoading: boolean
  isError: boolean
  checkedAt: number
  onRetry: () => void
}) {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  const asn = props.status?.asn_database
  const abuse = props.status?.abuseipdb

  let asnState = (
    <StatusBadge
      label={t('Not configured')}
      variant='neutral'
      copyable={false}
    />
  )
  if (asn?.loaded) {
    asnState = (
      <StatusBadge label={t('Loaded')} variant='success' copyable={false} />
    )
  } else if (asn?.error) {
    asnState = (
      <StatusBadge label={t('Not loaded')} variant='danger' copyable={false} />
    )
  }
  // Judged at the time the status was read, so the render stays pure.
  const pausedUntil =
    abuse && abuse.blocked_until * 1000 > props.checkedAt
      ? abuse.blocked_until
      : 0

  if (props.isLoading || props.isError) {
    return (
      <div className='space-y-3 border-t pt-5'>
        <h3 className='text-sm font-semibold'>{t('Lookup services')}</h3>
        {props.isLoading ? (
          <LoadingState inline size='sm' message={t('Loading...')} />
        ) : (
          <ErrorState
            className='min-h-0 p-4'
            title={t('Failed to load')}
            onRetry={props.onRetry}
          />
        )}
      </div>
    )
  }

  return (
    <div className='space-y-3 border-t pt-5'>
      <h3 className='text-sm font-semibold'>{t('Lookup services')}</h3>
      <dl className='grid gap-4 text-sm md:grid-cols-2'>
        <div className='min-w-0 space-y-1'>
          <dt className='font-medium'>{t('ASN database')}</dt>
          <dd className='flex flex-wrap items-center gap-2'>
            {asnState}
            {asn?.database_type && <span>{asn.database_type}</span>}
          </dd>
          {asn?.loaded && asn.build_time > 0 && (
            <dd className='text-muted-foreground text-xs'>
              {t('Built at {{time}}', {
                time: formatTimestampToDate(asn.build_time),
              })}
            </dd>
          )}
          {asn?.error && (
            <dd className='text-destructive text-xs break-words'>
              {asn.error}
            </dd>
          )}
        </div>
        <div className='min-w-0 space-y-1'>
          <dt className='font-medium'>AbuseIPDB</dt>
          <dd>
            {abuse?.configured ? (
              <StatusBadge
                label={t('Configured')}
                variant='success'
                copyable={false}
              />
            ) : (
              <StatusBadge
                label={t('Not configured')}
                variant='neutral'
                copyable={false}
              />
            )}
          </dd>
          {abuse?.configured && (
            <dd className='text-muted-foreground text-xs'>
              {t('Remaining lookups today: {{count}}', {
                count:
                  abuse.remaining < 0
                    ? t('Unknown')
                    : formatNumber(abuse.remaining, locale),
              })}
            </dd>
          )}
          {pausedUntil > 0 && (
            <dd className='text-warning text-xs'>
              {t('Lookups paused until {{time}}', {
                time: formatTimestampToDate(pausedUntil),
              })}
            </dd>
          )}
          {abuse?.last_error && (
            <dd className='text-destructive text-xs break-words'>
              {abuse.last_error}
            </dd>
          )}
        </div>
        {props.status && (
          <IP2LocationStatus status={props.status.ip2location} />
        )}
      </dl>
    </div>
  )
}

function RiskIpTest() {
  const { t } = useTranslation()
  const [ip, setIp] = useState('')
  const test = useMutation({
    mutationFn: async (address: string) =>
      requireServerSuccess(await testRegistrationRiskIP(address)).data,
  })
  const runTest = () => {
    if (ip.trim()) test.mutate(ip.trim())
  }

  return (
    <div className='space-y-3 border-t pt-5'>
      <div className='space-y-1'>
        <h3 className='text-sm font-semibold'>{t('Test an IP address')}</h3>
        <p className='text-muted-foreground text-xs'>
          {t(
            'Scores the address with the saved settings, including the sign-up history of that IP and its subnet.'
          )}
        </p>
      </div>
      <div className='flex max-w-md gap-2'>
        <Input
          aria-label={t('IP address')}
          placeholder='203.0.113.7'
          autoComplete='off'
          value={ip}
          onChange={(event) => setIp(event.target.value)}
          onKeyDown={(event) => {
            if (event.key === 'Enter') runTest()
          }}
        />
        <Button
          type='button'
          onClick={runTest}
          disabled={!ip.trim() || test.isPending}
        >
          {t('Test IP')}
        </Button>
      </div>
      {test.data && (
        <RegistrationRiskDetails
          risk={test.data.risk}
          signals={test.data.signals}
          preview
        />
      )}
    </div>
  )
}
