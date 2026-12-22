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
import {
  Activity,
  BarChart3,
  Coins,
  DatabaseZap,
  Gauge,
  Layers,
  Zap,
} from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { IconBadge } from '@/components/ui/icon-badge'
import { Progress } from '@/components/ui/progress'
import { getLogStats, getUserLogStats } from '@/features/usage-logs/api'
import { toIntlLocale } from '@/i18n/languages'
import {
  formatNumber,
  formatPercent,
  formatQuota,
  formatTokenCount,
} from '@/lib/format'
import { ROLE } from '@/lib/roles'
import { requireServerSuccess } from '@/lib/server-error-message'
import { useAuthStore } from '@/stores/auth-store'

import { MetricCell } from '../ui/metric-cell'

const USAGE_WINDOW_MINUTES = 24 * 60

/**
 * Request, token and cache figures for the last 24 hours, read from the
 * consume-log stat the usage logs page uses. Administrators see the whole
 * site, other users their own requests. RPM and TPM describe the last minute.
 */
export function UsageMetricsPanel() {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  const role = useAuthStore((state) => state.auth.user?.role)
  const isAdmin = Boolean(role && role >= ROLE.ADMIN)

  const statsQuery = useQuery({
    queryKey: ['dashboard', 'overview', 'usage-metrics', isAdmin],
    queryFn: async () => {
      // The window ends when the request is made, so a refetch slides it.
      const end = Math.floor(Date.now() / 1000)
      const params = {
        start_timestamp: end - USAGE_WINDOW_MINUTES * 60,
        end_timestamp: end,
      }
      return requireServerSuccess(
        isAdmin ? await getLogStats(params) : await getUserLogStats(params)
      )
    },
    staleTime: 60 * 1000,
  })

  const stats = statsQuery.data?.data
  const loading = statsQuery.isLoading
  const requests = stats?.request_count ?? 0
  const totalTokens = stats?.total_tokens ?? 0
  const inputTokens = stats?.input_tokens ?? 0
  const outputTokens = Math.max(0, totalTokens - inputTokens)
  const cacheReadTokens = stats?.cache_read_tokens ?? 0
  const quota = stats?.quota ?? 0
  // Input counts cached input too; a provider that reports more cache reads
  // than input must not show a rate above 100%.
  const cacheHitRate =
    inputTokens > 0 ? Math.min(1, cacheReadTokens / inputTokens) : null
  const tokensPerRequest = requests > 0 ? totalTokens / requests : 0
  const quotaPerRequest = requests > 0 ? quota / requests : 0

  return (
    <section className='bg-card @container h-full overflow-hidden rounded-2xl border shadow-xs'>
      <div className='flex items-center gap-2 border-b px-4 py-3 sm:px-5'>
        <IconBadge tone='chart-2' size='sm'>
          <BarChart3 />
        </IconBadge>
        <h3 className='shrink-0 text-sm font-semibold'>{t('Usage metrics')}</h3>
        <span className='text-muted-foreground ml-auto min-w-0 truncate text-xs'>
          {isAdmin
            ? t('Site-wide usage in the last 24 hours')
            : t('Your usage in the last 24 hours')}
        </span>
      </div>

      <div className='grid grid-cols-2 gap-2 p-4 sm:p-5 @md:grid-cols-3'>
        <MetricCell
          icon={Layers}
          label={t('Tokens')}
          value={formatTokenCount(totalTokens, locale)}
          valueTitle={formatNumber(totalTokens, locale)}
          description={t('Input {{input}} · Output {{output}}', {
            input: formatTokenCount(inputTokens, locale),
            output: formatTokenCount(outputTokens, locale),
          })}
          loading={loading}
          tone='chart-4'
        />
        <MetricCell
          icon={Activity}
          label={t('Requests')}
          value={formatNumber(requests, locale)}
          description={t('Avg {{value}} tokens per request', {
            value: formatTokenCount(tokensPerRequest, locale),
          })}
          loading={loading}
          tone='info'
        />
        <MetricCell
          icon={DatabaseZap}
          label={t('Cache hit rate')}
          value={
            cacheHitRate === null ? '—' : formatPercent(cacheHitRate * 100)
          }
          description={t('Cache read {{value}}', {
            value: formatTokenCount(cacheReadTokens, locale),
          })}
          footer={
            <Progress
              value={(cacheHitRate ?? 0) * 100}
              aria-label={t('Cache hit rate')}
              className='mt-2'
            />
          }
          loading={loading}
          tone='chart-3'
        />
        <MetricCell
          icon={Coins}
          label={t('Used Quota')}
          value={formatQuota(quota)}
          description={t('Avg {{value}} per request', {
            value: formatQuota(quotaPerRequest),
          })}
          loading={loading}
          tone='success'
        />
        <MetricCell
          icon={Gauge}
          label={t('RPM')}
          value={formatNumber(stats?.rpm ?? 0, locale)}
          description={t('Last minute · 24h avg {{value}}', {
            value: formatNumber(requests / USAGE_WINDOW_MINUTES, locale),
          })}
          loading={loading}
          tone='chart-2'
        />
        <MetricCell
          icon={Zap}
          label={t('TPM')}
          value={formatTokenCount(stats?.tpm ?? 0, locale)}
          valueTitle={formatNumber(stats?.tpm ?? 0, locale)}
          description={t('Last minute · 24h avg {{value}}', {
            value: formatTokenCount(totalTokens / USAGE_WINDOW_MINUTES, locale),
          })}
          loading={loading}
          tone='warning'
        />
      </div>
    </section>
  )
}
