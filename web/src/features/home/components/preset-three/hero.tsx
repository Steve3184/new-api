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
import { useInView } from 'motion/react'
import { type CSSProperties, type ReactNode, useRef } from 'react'
import { useTranslation } from 'react-i18next'

import { CopyButton } from '@/components/copy-button'
import { cn } from '@/lib/utils'

import { PresetThreeActions } from './actions'
import { LINE_CLASSES, TRACK_CLASS } from './lines'

type PresetThreeHeroProps = {
  titleMode: 'i18n' | 'english'
  isAuthenticated: boolean
  docsUrl: string
  slaText: string
  /** Address clients send their requests to, without a trailing slash. */
  endpoint: string
  /** Lines leaving the endpoint; none until the catalog is known. */
  lineCount: number
  /** What the lines pass on their way down to the catalog. */
  children: ReactNode
}

const TITLE_LEAD = 'One endpoint.'
const TITLE_ACCENT = 'Every frontier model.'
// CJK has no capitals to space out and reads poorly at this size in mono.
const LABEL_CLASS =
  'text-muted-foreground in-data-[script=cjk]:font-public-sans font-mono text-[11px] tracking-[0.18em] uppercase in-data-[script=cjk]:text-xs in-data-[script=cjk]:tracking-[0.14em]'
// The endpoint is drawn as a station that spans every line leaving it.
const DOCK_SPANS = [
  '[--lines:1]',
  '[--lines:1]',
  '[--lines:2]',
  '[--lines:3]',
  '[--lines:4]',
  '[--lines:5]',
  '[--lines:6]',
] as const

/**
 * Opens the page as the top of a line diagram: the request leaves the
 * visitor's app, runs down the margin past the pitch and arrives at the
 * endpoint, where one line per provider sets off toward the catalog.
 */
export function PresetThreeHero(props: PresetThreeHeroProps) {
  const { t } = useTranslation()
  const ref = useRef<HTMLDivElement>(null)
  const live = useInView(ref)
  const english = props.titleMode === 'english'
  const schemeEnd = props.endpoint.indexOf('://')
  const protocol = schemeEnd < 0 ? '' : props.endpoint.slice(0, schemeEnd + 3)
  const address = props.endpoint.slice(protocol.length)

  return (
    <div className='mx-auto max-w-7xl px-4 pt-28 md:px-6 md:pt-36'>
      <div
        ref={ref}
        data-live={live}
        className='grid grid-cols-[var(--p3-gutter)_minmax(0,1fr)] grid-rows-[auto_calc(var(--p3-dock)_*_2)_auto] [--p3-dock:2rem] md:[--p3-dock:3rem]'
      >
        <div
          aria-hidden='true'
          className='relative col-start-1 row-span-2 row-start-1 mt-3 mb-(--p3-dock)'
        >
          <span className='p3-draw-down bg-foreground/20 absolute inset-y-0 left-(--p3-x) w-(--p3-track) overflow-hidden [--p3-delay:0.1s]'>
            <span className='p3-pulse via-foreground absolute inset-0 bg-linear-to-b from-transparent from-60% via-90% to-transparent' />
          </span>
          <span className='p3-pop border-foreground bg-background absolute top-0 left-[calc(var(--p3-x)_+_var(--p3-track)_/_2)] size-2.5 -translate-x-1/2 -translate-y-1/2 rounded-full border-2' />
        </div>
        <div
          aria-hidden='true'
          className={cn(
            'relative col-start-1 row-span-2 row-start-2 mt-(--p3-dock)',
            DOCK_SPANS[props.lineCount]
          )}
        >
          {LINE_CLASSES.slice(0, props.lineCount).map((line) => (
            <span
              key={line}
              className={cn(TRACK_CLASS, line, 'p3-draw-down inset-y-0')}
            />
          ))}
          <span className='p3-pop border-foreground bg-background absolute top-0 right-[calc(100%_-_var(--p3-x)_-_var(--p3-track)_-_5px)] h-[calc(var(--p3-track)_+_10px)] w-[calc((var(--lines)_-_1)_*_var(--p3-pitch)_+_var(--p3-track)_+_10px)] -translate-y-1/2 rounded-full border-2 transition-[width] duration-500 ease-out [--p3-delay:0.8s]' />
        </div>

        <div className='col-start-2 row-start-1'>
          <p className={cn(LABEL_CLASS, 'p3-rise flex h-6 items-center')}>
            {t('Your app')}
          </p>
          <h1 className='p3-rise mt-8 text-[clamp(2.5rem,6.4vw,5.25rem)] leading-[1.03] font-[650] tracking-[-0.035em] [--p3-delay:0.1s] in-data-[script=cjk]:leading-[1.14] in-data-[script=cjk]:tracking-[-0.01em] sm:break-keep'>
            <span
              lang={english ? 'en' : undefined}
              className='block text-balance'
            >
              {english ? TITLE_LEAD : t(TITLE_LEAD)}
            </span>
            <span
              lang={english ? 'en' : undefined}
              className='text-foreground/55 block font-normal text-balance'
            >
              {english ? TITLE_ACCENT : t(TITLE_ACCENT)}
            </span>
          </h1>
          <p className='p3-rise text-muted-foreground mt-7 max-w-xl text-base leading-relaxed text-pretty [--p3-delay:0.2s] md:text-lg'>
            {t(
              'Route, meter, and govern every AI request through one gateway that speaks the OpenAI, Claude, and Gemini protocols natively.'
            )}
          </p>
          <PresetThreeActions
            className='p3-rise mt-9 [--p3-delay:0.3s]'
            isAuthenticated={props.isAuthenticated}
            docsUrl={props.docsUrl}
          />
          {props.slaText && (
            <p className='p3-rise text-muted-foreground mt-5 flex items-center gap-2 text-[13px] [--p3-delay:0.4s]'>
              <span
                aria-hidden='true'
                className='bg-success size-1.5 rounded-full'
              />
              {props.slaText}
            </p>
          )}
          <p className={cn(LABEL_CLASS, 'p3-rise mt-14 [--p3-delay:0.85s]')}>
            {t('Base URL')}
          </p>
        </div>

        <div className='p3-rise @container col-start-2 row-start-2 flex min-w-0 items-center gap-2 [--p3-delay:0.85s]'>
          <code
            style={
              {
                '--chars': address.length,
                '--chars-full': props.endpoint.length,
              } as CSSProperties
            }
            className='min-w-0 font-mono text-[length:min(3rem,calc((100cqw_-_3rem)_/_(var(--chars)_*_0.62)))] font-medium tracking-[-0.02em] whitespace-nowrap sm:text-[length:min(3rem,calc((100cqw_-_3rem)_/_(var(--chars-full)_*_0.62)))]'
          >
            <span className='text-muted-foreground/70 hidden sm:inline'>
              {protocol}
            </span>
            {address}
          </code>
          <CopyButton
            value={props.endpoint}
            variant='outline'
            className='text-muted-foreground ml-1 size-9'
          />
        </div>

        <div className='col-start-2 row-start-3'>{props.children}</div>
      </div>
    </div>
  )
}
