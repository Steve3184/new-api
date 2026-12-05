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
import { memo, type ReactNode } from 'react'

import {
  Tooltip,
  TooltipContent,
  TooltipProvider,
  TooltipTrigger,
} from '@/components/ui/tooltip'
import { cn } from '@/lib/utils'

export type HeartbeatBeat = {
  key: string
  /** Background color class of the beat, e.g. `bg-emerald-500`. */
  colorClassName: string
  /**
   * Extra classes of the beat mark. A mark shorter than the bar, e.g.
   * `h-2 self-center`, keeps the full bar height as its hover target.
   */
  className?: string
  /** Accessible name of the beat. */
  label: string
  /** Tooltip body; defaults to the label. */
  detail?: ReactNode
}

type HeartbeatBarProps = {
  beats: HeartbeatBeat[]
  /** Accessible name of the whole bar. */
  label: string
  /**
   * Fixed number of slots. Older beats are dropped and missing slots are
   * padded on the left, so bars of different rows stay aligned.
   */
  slots?: number
  /** Overrides the bar height and the gap between beats. */
  className?: string
}

const DEFAULT_EMPTY_SLOTS = 30
const BEAT_CLASS = 'min-w-0 flex-1 rounded-[1px]'

/**
 * Uptime-style row of status beats that share the width, newest on the right.
 */
export const HeartbeatBar = memo(function HeartbeatBar(
  props: HeartbeatBarProps
) {
  let slots = props.slots
  if (slots === undefined && props.beats.length === 0) {
    slots = DEFAULT_EMPTY_SLOTS
  }
  const beats = slots === undefined ? props.beats : props.beats.slice(-slots)
  const emptyCount = slots === undefined ? 0 : slots - beats.length

  return (
    <TooltipProvider delay={100}>
      <div
        role='img'
        aria-label={props.label}
        className={cn(
          'flex h-3 w-full min-w-0 gap-0.5 overflow-hidden',
          props.className
        )}
      >
        {Array.from({ length: emptyCount }, (_, index) => (
          <span
            key={`empty-${index}`}
            aria-hidden='true'
            className={cn(BEAT_CLASS, 'bg-muted-foreground/15')}
          />
        ))}
        {beats.map((beat) => (
          <Tooltip key={beat.key}>
            <TooltipTrigger
              render={
                // The pseudo-element stretches the hover target over the gap
                // and the full bar height; the bar clips what sticks out.
                <span
                  aria-label={beat.label}
                  className={cn(
                    BEAT_CLASS,
                    'hover:after:bg-foreground/15 relative after:absolute after:-inset-x-px after:-inset-y-8',
                    beat.colorClassName,
                    beat.className
                  )}
                />
              }
            />
            <TooltipContent>{beat.detail ?? beat.label}</TooltipContent>
          </Tooltip>
        ))}
      </div>
    </TooltipProvider>
  )
})
