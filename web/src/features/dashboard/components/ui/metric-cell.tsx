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

import { IconBadge, type IconBadgeTone } from '@/components/ui/icon-badge'
import { Skeleton } from '@/components/ui/skeleton'
import { cn } from '@/lib/utils'

/**
 * A compact labelled figure for the overview panels: an icon, a label, one
 * value and an optional line or visual under it.
 */
export function MetricCell(props: {
  icon: React.ComponentType<{ className?: string }>
  label: string
  value: string
  loading: boolean
  valueClassName?: string
  /** Full value shown on hover when `value` is abbreviated. */
  valueTitle?: string
  description?: ReactNode
  footer?: ReactNode
  tone: IconBadgeTone
}) {
  const Icon = props.icon
  return (
    <div
      role='group'
      aria-label={props.label}
      aria-busy={props.loading}
      className='bg-muted/40 min-w-0 rounded-xl px-3 py-2.5'
    >
      <div className='text-muted-foreground flex items-center gap-1.5 text-[11px] font-medium'>
        <IconBadge tone={props.tone} size='xs'>
          <Icon />
        </IconBadge>
        <span className='truncate'>{props.label}</span>
      </div>
      {props.loading ? (
        <Skeleton className='mt-1.5 h-5 w-16' />
      ) : (
        <div
          className={cn(
            'mt-1.5 truncate font-mono text-sm font-semibold tabular-nums',
            props.valueClassName
          )}
          title={props.valueTitle}
        >
          {props.value}
        </div>
      )}
      {props.description != null && (
        <div className='text-muted-foreground/70 mt-0.5 line-clamp-2 text-[11px]'>
          {props.description}
        </div>
      )}
      {props.footer}
    </div>
  )
}
