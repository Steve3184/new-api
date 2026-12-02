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
import { useReducedMotion } from 'motion/react'
import { type CSSProperties, useEffect, useState } from 'react'

import { LineTurn } from '@/features/home/components/preset-three/line-turn'
import {
  ARRIVAL_MS,
  LINE_CLASSES,
  STOP_CLASS,
  TRACK_CLASS,
} from '@/features/home/components/preset-three/lines'
import { cn } from '@/lib/utils'

// Stops along each line, in the order the lines turn. A narrow panel shows
// as many of them as fit.
const STOPS = [5, 3, 6, 4, 2, 5]
// The request comes down the outermost slot, which the frame below puts
// under the middle of the brand mark's logo.
const REQUEST_LEFT = 'left-[calc(var(--p3-x)_-_5_*_var(--p3-pitch))]'

function DiagramRow(props: { index: number; stops: number }) {
  const reducedMotion = useReducedMotion() ?? false
  // The row fills in once its line has come down into it.
  const [reached, setReached] = useState(false)

  // Rows share the panel's height, so they rarely end on a whole pixel. Each
  // one overlaps the next by a pixel to keep a line that runs through both
  // from showing a seam there.
  return (
    <li
      data-shown={reached || reducedMotion}
      style={{ '--p3-row': props.index } as CSSProperties}
      className={cn(
        'relative -mb-px min-h-10 flex-1 pl-(--p3-gutter) [--p3-rail:calc(var(--spacing)_*_6)]',
        LINE_CLASSES[props.index]
      )}
    >
      <LineTurn
        index={props.index}
        lineCount={STOPS.length}
        onReached={() => setReached(true)}
      />
      {/* Only the first row of the grid is laid out, so a line shows as many
          stops as fit on it. */}
      <ul className='grid auto-rows-[0] grid-cols-[repeat(auto-fill,minmax(7rem,1fr))] grid-rows-[auto] overflow-hidden pt-[calc(var(--p3-rail)_-_4px)]'>
        {Array.from({ length: props.stops }, (_, stop) => (
          <li key={stop} className='p3-stop'>
            <span className={STOP_CLASS} />
          </li>
        ))}
      </ul>
    </li>
  )
}

/**
 * Decorative figure for the split sign-in panel: the line diagram of the
 * preset 3 homepage without its words. A request comes down from the brand
 * mark to the endpoint, and one line per provider leaves it and turns into a
 * row of stops.
 *
 * It is put together from the homepage's own tracks and animation classes,
 * so it follows the site theme and only ever animates on the compositor.
 * The frame is measured in the theme's spacing unit against the padding and
 * logo of the panel's brand mark, and stays clear of the legal links below.
 */
export function AuthLineDiagram(props: { className?: string }) {
  const reducedMotion = useReducedMotion() ?? false
  // No line leaves the endpoint before the request has reached it.
  const [arrived, setArrived] = useState(false)
  useEffect(() => {
    const timer = window.setTimeout(
      () => setArrived(true),
      reducedMotion ? 0 : ARRIVAL_MS
    )
    return () => window.clearTimeout(timer)
  }, [reducedMotion])

  return (
    <div
      aria-hidden='true'
      data-auth-illustration='lines'
      className={cn(
        'preset-three bg-background overflow-hidden',
        props.className
      )}
    >
      <div className='absolute top-19 right-8 bottom-18 left-[calc(var(--spacing)_*_12_-_var(--p3-x)_+_5_*_var(--p3-pitch)_-_var(--p3-track)_/_2)] flex flex-col overflow-hidden xl:top-23 xl:right-12 xl:bottom-22 xl:left-[calc(var(--spacing)_*_16_-_var(--p3-x)_+_5_*_var(--p3-pitch)_-_var(--p3-track)_/_2)]'>
        <div className='relative h-14 shrink-0'>
          <span
            className={cn(
              'p3-draw-down bg-foreground/20 absolute inset-y-0 w-(--p3-track) overflow-hidden [--p3-delay:0.1s]',
              REQUEST_LEFT
            )}
          >
            <span className='p3-pulse via-foreground absolute inset-0 bg-linear-to-b from-transparent from-60% via-90% to-transparent' />
          </span>
        </div>
        <div className='relative h-10 shrink-0'>
          {arrived &&
            LINE_CLASSES.map((line) => (
              <span
                key={line}
                className={cn(TRACK_CLASS, line, 'p3-depart top-0 -bottom-px')}
              />
            ))}
          {/* The endpoint, a station that spans every line leaving it. */}
          <span
            className={cn(
              'p3-pop border-foreground bg-background absolute top-0 -ml-[5px] h-[calc(var(--p3-track)_+_10px)] w-[calc(5_*_var(--p3-pitch)_+_var(--p3-track)_+_10px)] -translate-y-1/2 rounded-full border-2 [--p3-delay:0.8s]',
              REQUEST_LEFT
            )}
          />
        </div>
        {arrived && (
          <ul className='flex min-h-0 flex-1 flex-col'>
            {STOPS.map((stops, index) => (
              <DiagramRow
                key={LINE_CLASSES[index]}
                index={index}
                stops={stops}
              />
            ))}
          </ul>
        )}
      </div>
    </div>
  )
}
