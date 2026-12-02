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
import { Link } from '@tanstack/react-router'
import { ArrowRight } from 'lucide-react'
import { useInView, useReducedMotion } from 'motion/react'
import { type CSSProperties, useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'

import { Skeleton } from '@/components/ui/skeleton'
import { toIntlLocale } from '@/i18n/languages'
import { formatCompactNumber, formatNumber } from '@/lib/format'
import { getLobeIcon } from '@/lib/lobe-icon'
import { cn } from '@/lib/utils'

import type { CatalogVendor, PlatformStats } from '../../hooks'
import { LINE_CLASSES, TRACK_CLASS } from './lines'

// Stops a row can show before the rest is left to the pricing page.
const MAX_STOPS = 8
const SLOT_LEFT = 'left-[calc(var(--p3-x)_-_var(--slot)_*_var(--p3-pitch))]'

/** Heading of the catalog, with what is known about the deployment. */
export function CatalogHeading(props: { platform: PlatformStats }) {
  const { i18n, t } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  const traffic = props.platform.traffic
  // A figure nobody can vouch for, or a minute without traffic, is left out.
  const figures: Array<[value: string, caption: string]> = []
  if (props.platform.models) {
    figures.push([
      formatNumber(props.platform.models, locale),
      'models available',
    ])
  }
  if (props.platform.vendors) {
    figures.push([
      formatNumber(props.platform.vendors, locale),
      'providers connected',
    ])
  }
  if (traffic?.rpm) {
    figures.push([
      formatCompactNumber(traffic.rpm, locale),
      'requests per minute, live',
    ])
  }
  if (traffic?.tpm) {
    figures.push([
      formatCompactNumber(traffic.tpm, locale),
      'tokens per minute, live',
    ])
  }

  return (
    <div className='p3-rise pt-12 pb-10 [--p3-delay:0.9s] md:pt-16 md:pb-12'>
      <h2 className='max-w-2xl text-2xl leading-tight font-semibold tracking-[-0.02em] text-balance in-data-[script=cjk]:tracking-normal sm:text-3xl sm:break-keep'>
        {t('One API key for every leading model')}
      </h2>
      {figures.length > 0 && (
        <dl className='mt-7 flex flex-wrap gap-x-12 gap-y-5'>
          {figures.map(([value, caption]) => (
            <div key={caption} className='flex flex-col-reverse gap-1'>
              <dt className='text-muted-foreground text-[13px]'>
                {t(caption)}
              </dt>
              <dd className='font-mono text-2xl font-medium tracking-tight tabular-nums'>
                {value}
              </dd>
            </div>
          ))}
        </dl>
      )}
    </div>
  )
}

type LineRowProps = {
  vendor: CatalogVendor
  /** Place of this row's line among the drawn ones. */
  index: number
  /** How many lines the diagram carries. */
  lineCount: number
}

function LineRow(props: LineRowProps) {
  const { t } = useTranslation()
  const ref = useRef<HTMLLIElement>(null)
  const inView = useInView(ref, { once: true, amount: 0.5 })
  const reducedMotion = useReducedMotion() ?? false
  // The row fills in once its line has come down into it, so a row in view
  // early waits for its line instead of running ahead of it.
  const [reached, setReached] = useState(false)
  const shown = inView && (reached || reducedMotion)
  const models = props.vendor.models
  const count = t('{{count}} models', { count: models.length })

  return (
    <li
      ref={ref}
      data-shown={shown}
      style={{ '--p3-row': props.index } as CSSProperties}
      className={cn(
        'group/line relative pb-7 pl-(--p3-gutter) md:pb-8',
        LINE_CLASSES[props.index]
      )}
    >
      {LINE_CLASSES.slice(props.index + 1, props.lineCount).map((line) => (
        <span
          key={line}
          aria-hidden='true'
          className={cn(TRACK_CLASS, line, 'p3-pass inset-y-0')}
        />
      ))}
      <span
        aria-hidden='true'
        onAnimationEnd={() => setReached(true)}
        className={cn(
          'p3-bend absolute top-0 h-[calc(var(--p3-rail)_+_var(--p3-track))] w-(--p3-turn) overflow-hidden',
          SLOT_LEFT
        )}
      >
        <span className='p3-bend-line absolute inset-0 rounded-bl-[var(--p3-turn)] border-b-[length:var(--p3-track)] border-l-[length:var(--p3-track)] border-[color:var(--line)]' />
      </span>
      <span
        aria-hidden='true'
        className='p3-rail absolute top-(--p3-rail) right-0 left-[calc(var(--p3-x)_-_var(--slot)_*_var(--p3-pitch)_+_var(--p3-turn))] h-(--p3-track) bg-(--line)'
      />
      <span
        aria-hidden='true'
        className='p3-end absolute top-[calc(var(--p3-rail)_-_4px)] right-0 h-[calc(var(--p3-track)_+_8px)] w-(--p3-track) bg-(--line)'
      />

      <div className='p3-title flex h-9 items-center gap-2.5'>
        <span
          aria-hidden='true'
          className='flex size-5 shrink-0 items-center justify-center'
        >
          {/* The plain mark: brand colors would fight the line colors. */}
          {getLobeIcon(props.vendor.icon?.split('.')[0], 16)}
        </span>
        <h3 className='truncate text-[15px] font-semibold tracking-tight'>
          {props.vendor.name}
        </h3>
        {models.length > 0 &&
          (props.vendor.configured ? (
            <Link
              to='/pricing'
              search={{ vendor: props.vendor.name }}
              className='text-muted-foreground hover:text-foreground ml-auto shrink-0 text-xs tabular-nums transition-colors'
            >
              {count}
            </Link>
          ) : (
            <span className='text-muted-foreground ml-auto shrink-0 text-xs tabular-nums'>
              {count}
            </span>
          ))}
      </div>
      {models.length > 0 && (
        // Only the first row of the grid is laid out, so a line shows as
        // many stops as fit on it and no cut-off names.
        <ul className='grid auto-rows-[0] grid-cols-[repeat(auto-fill,minmax(8rem,1fr))] grid-rows-[auto] gap-x-4 overflow-hidden md:grid-cols-[repeat(auto-fill,minmax(11rem,1fr))]'>
          {models.slice(0, MAX_STOPS).map((model) => (
            <li key={model} className='p3-stop min-w-0 overflow-hidden'>
              <span
                aria-hidden='true'
                className='bg-background relative block size-[calc(var(--p3-track)_+_8px)] rounded-full border-[length:var(--p3-track)] border-[color:var(--line)] transition-colors duration-300 group-hover/line:bg-(--line)'
              />
              <span
                title={model}
                className='text-foreground/80 mt-2 block truncate font-mono text-[12.5px]'
              >
                {model}
              </span>
            </li>
          ))}
        </ul>
      )}
    </li>
  )
}

type LineCatalogProps = {
  /** The vendors drawn as lines, in row order. */
  lines: CatalogVendor[]
  /** Vendors of the catalog that got no line of their own. */
  remaining: number
  /** True until the catalog is known; the rows keep their place meanwhile. */
  pending: boolean
  /** Whether the lines stand for what this deployment serves. */
  browsable: boolean
}

/**
 * The lower half of the line diagram: every line turns out of the margin
 * into a row of its own and runs along the models it serves.
 */
export function LineCatalog(props: LineCatalogProps) {
  const { t } = useTranslation()

  return (
    <div className='mx-auto max-w-7xl px-4 pb-20 md:px-6 md:pb-28'>
      {props.pending ? (
        <div aria-hidden='true' className='pl-(--p3-gutter)'>
          {LINE_CLASSES.map((line) => (
            <div key={line} className='h-[6.5rem] pt-2.5 md:h-[6.75rem]'>
              <Skeleton className='h-4 w-28' />
            </div>
          ))}
        </div>
      ) : (
        // The lines drawn above run on down through the rows, and each row
        // comes in as its line turns into it.
        <ul>
          {props.lines.map((vendor, index) => (
            <LineRow
              key={vendor.name}
              vendor={vendor}
              index={index}
              lineCount={props.lines.length}
            />
          ))}
        </ul>
      )}
      {props.browsable && (
        <div className='flex flex-wrap items-center gap-x-3 gap-y-1 pt-1 pl-(--p3-gutter) text-sm'>
          {props.remaining > 0 && (
            <span className='text-muted-foreground text-xs tabular-nums'>
              {t('+{{count}} more', { count: props.remaining })}
            </span>
          )}
          <Link
            to='/pricing'
            className='group hover:text-foreground/70 inline-flex items-center gap-1.5 font-medium transition-colors'
          >
            {t('Browse available models and pricing')}
            <ArrowRight className='size-4 transition-transform duration-200 group-hover:translate-x-0.5' />
          </Link>
        </div>
      )}
    </div>
  )
}
