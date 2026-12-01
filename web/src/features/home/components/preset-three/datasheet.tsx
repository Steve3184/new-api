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
import type { ReactNode } from 'react'
import { useTranslation } from 'react-i18next'

import { AnimateInView } from '@/components/animate-in-view'

const PROTOCOLS = [
  'Chat Completions',
  'Responses',
  'Claude Messages',
  'Gemini',
  'Embeddings',
  'Images',
  'Audio',
  'Realtime',
  'Rerank',
] as const

type SpecRowProps = {
  label: string
  description: string
  /** The particulars behind the description, when there are any to list. */
  children?: ReactNode
}

function SpecRow(props: SpecRowProps) {
  return (
    <div className='grid gap-x-10 gap-y-3 border-b py-7 md:grid-cols-[12rem_minmax(0,1fr)] lg:grid-cols-[14rem_minmax(0,1.1fr)_minmax(0,0.9fr)]'>
      <dt className='text-[15px] font-semibold tracking-tight'>
        {props.label}
      </dt>
      <dd className='text-muted-foreground max-w-xl text-[15px] leading-relaxed'>
        {props.description}
      </dd>
      {props.children && (
        <dd className='text-foreground/75 flex flex-wrap content-start gap-x-5 gap-y-1.5 font-mono text-xs leading-6 md:col-start-2 lg:col-start-3'>
          {props.children}
        </dd>
      )}
    </div>
  )
}

/** What the gateway takes care of, laid out as a spec sheet. */
export function Datasheet() {
  const { t } = useTranslation()

  return (
    <section className='border-t'>
      <div className='mx-auto max-w-7xl px-4 py-20 md:px-6 md:py-28'>
        <div className='md:pl-(--p3-gutter)'>
          <AnimateInView>
            <h2 className='max-w-3xl text-3xl leading-[1.08] font-semibold tracking-[-0.03em] text-balance in-data-[script=cjk]:leading-tight in-data-[script=cjk]:tracking-normal sm:text-4xl sm:break-keep'>
              {t('Everything between your product and the model.')}
            </h2>
            <p className='text-muted-foreground mt-5 max-w-xl text-base leading-relaxed'>
              {t(
                'Protocol translation, routing, metering, and governance, composed into one operational surface.'
              )}
            </p>
          </AnimateInView>

          <AnimateInView delay={100}>
            <dl className='mt-12 border-t'>
              <SpecRow
                label={t('Protocols')}
                description={t(
                  'Serve OpenAI, Claude, and Gemini compatible APIs from the same keys, so clients never need to know which upstream answers.'
                )}
              >
                {PROTOCOLS.map((protocol) => (
                  <span key={protocol}>{protocol}</span>
                ))}
              </SpecRow>
              <SpecRow
                label={t('Routing')}
                description={t(
                  'Automatic retries and failover across upstreams keep your requests flowing when a provider degrades.'
                )}
              />
              <SpecRow
                label={t('Streaming')}
                description={t(
                  'Streaming, tool calls, and multimodal inputs work the way your SDK already expects.'
                )}
              />
              <SpecRow
                label={t('API keys')}
                description={t(
                  'Create a key per project, then limit which models it can call and how much it can spend.'
                )}
              >
                <span>{t('Model access')}</span>
                <span>{t('Quota limits')}</span>
                <span>{t('Expiration')}</span>
              </SpecRow>
              <SpecRow
                label={t('Observability')}
                description={t(
                  'Latency, errors, and spend surface in real time as traffic grows.'
                )}
              />
              <SpecRow
                label={t('Billing')}
                description={t(
                  'Transparent per-model pricing, a live balance, and a detailed log for every call. Top up whenever you need, with no commitment.'
                )}
              >
                <span>{t('Pay as you go')}</span>
                <span>{t('Per-model pricing')}</span>
                <span>{t('Real-time balance')}</span>
                <span>{t('Usage logs')}</span>
              </SpecRow>
            </dl>
          </AnimateInView>
        </div>
      </div>
    </section>
  )
}
