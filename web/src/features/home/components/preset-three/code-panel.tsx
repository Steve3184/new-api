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

import { CopyButton } from '@/components/copy-button'
import { cn } from '@/lib/utils'

type CodePanelProps = {
  /** What the panel holds: a file path, a settings screen, or a switcher. */
  heading: ReactNode
  /** What the copy button hands over; without it the panel has no button. */
  copyValue?: string
  className?: string
  children: ReactNode
}

/** Framed block for something the visitor copies into their own setup. */
export function CodePanel(props: CodePanelProps) {
  return (
    <div
      className={cn(
        'bg-card min-w-0 overflow-hidden rounded-xl border',
        props.className
      )}
    >
      <div className='flex min-h-12 items-center justify-between gap-3 border-b px-3 py-2'>
        {props.heading}
        {props.copyValue && (
          <CopyButton
            value={props.copyValue}
            className='text-muted-foreground size-8'
            iconClassName='size-3.5'
          />
        )}
      </div>
      {props.children}
    </div>
  )
}
