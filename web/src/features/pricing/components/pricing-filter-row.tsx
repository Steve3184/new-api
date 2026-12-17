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

import { Button } from '@/components/ui/button'
import { cn } from '@/lib/utils'

export type PricingFilterRowProps = {
  label: string
  icon?: ReactNode
  /** Right-aligned detail: a group ratio, a tag such as Subscription, or a count. */
  suffix?: string | number
  suffixVariant?: 'ratio' | 'tag' | 'count'
  active: boolean
  onClick: () => void
}

/** One full-width, pressable row of a model square filter list. */
export function PricingFilterRow(props: PricingFilterRowProps) {
  const suffixVariant = props.suffixVariant ?? 'count'
  return (
    <Button
      type='button'
      variant={props.active ? 'secondary' : 'ghost'}
      size='sm'
      onClick={props.onClick}
      aria-pressed={props.active}
      title={props.label}
      className='h-auto w-full justify-between gap-2 px-2 py-1.5 text-xs font-normal'
    >
      <span className='flex min-w-0 items-center gap-1.5'>
        {props.icon && (
          <span className='flex shrink-0' aria-hidden='true'>
            {props.icon}
          </span>
        )}
        <span className='min-w-0 truncate text-left'>{props.label}</span>
      </span>
      {props.suffix != null && props.suffix !== '' && (
        <span
          className={cn(
            'shrink-0 tabular-nums',
            suffixVariant === 'ratio' && 'text-primary font-mono font-medium',
            suffixVariant === 'tag' &&
              'bg-muted text-muted-foreground rounded-md px-1.5 py-0.5',
            suffixVariant === 'count' && 'text-muted-foreground'
          )}
        >
          {props.suffix}
        </span>
      )}
    </Button>
  )
}
