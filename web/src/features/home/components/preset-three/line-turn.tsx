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
import { cn } from '@/lib/utils'

import { LINE_CLASSES, TRACK_CLASS } from './lines'

type LineTurnProps = {
  /** Place of this row's line among the drawn ones. */
  index: number
  /** How many lines the diagram carries. */
  lineCount: number
  /** Called when the line has come down its turn into the row. */
  onReached: () => void
}

/**
 * The line work of one row of the diagram: the lines still on their way
 * down pass by, and this row's line turns out of the margin, runs along the
 * row and ends in a mark.
 *
 * Goes straight into the row, which has to be positioned, carry its line's
 * class and its place as --p3-row, and say in data-shown whether it has
 * opened.
 */
export function LineTurn(props: LineTurnProps) {
  return (
    <>
      {LINE_CLASSES.slice(props.index + 1, props.lineCount).map((line) => (
        <span
          key={line}
          aria-hidden='true'
          className={cn(TRACK_CLASS, line, 'p3-pass inset-y-0')}
        />
      ))}
      <span
        aria-hidden='true'
        onAnimationEnd={props.onReached}
        className='p3-bend absolute top-0 left-[calc(var(--p3-x)_-_var(--slot)_*_var(--p3-pitch))] h-[calc(var(--p3-rail)_+_var(--p3-track))] w-(--p3-turn) overflow-hidden'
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
    </>
  )
}
