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

/**
 * Bar whose length is a value relative to the leader's, so the leader fills
 * the track and every other row reads against it. The figure beside it
 * carries the value for assistive technology.
 */
export function ShareBar(props: {
  value: number
  /** Value of the first-ranked row. */
  max: number
  /** Series colour of the row in the chart above; neutral when it has none. */
  colour?: string
  className?: string
}) {
  const width =
    props.max > 0 ? Math.min(1, Math.max(0, props.value / props.max)) * 100 : 0
  return (
    <div
      aria-hidden='true'
      className={cn(
        'bg-muted/60 h-1.5 overflow-hidden rounded-full',
        props.className
      )}
    >
      <div
        data-slot='share-bar-fill'
        className={cn(
          'h-full rounded-full',
          !props.colour && 'bg-muted-foreground/45'
        )}
        style={{ width: `${width}%`, backgroundColor: props.colour }}
      />
    </div>
  )
}
