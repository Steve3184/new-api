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
import { ChevronDown } from 'lucide-react'
import type { ReactNode } from 'react'

import { Badge } from '@/components/ui/badge'
import {
  Collapsible,
  CollapsibleContent,
  CollapsibleTrigger,
} from '@/components/ui/collapsible'

/**
 * A numbered rule of a visual expression editor: a summary that toggles its
 * editing fields, with the rule's own actions beside it.
 */
export function VisualRuleCard(props: {
  label: string
  triggerLabel: string
  number: string
  title: ReactNode
  description: ReactNode
  details?: ReactNode
  open: boolean
  onOpenChange: (open: boolean) => void
  actions?: ReactNode
  children: ReactNode
}) {
  return (
    <Collapsible
      open={props.open}
      onOpenChange={props.onOpenChange}
      render={<section role='group' aria-label={props.label} />}
      className='bg-background min-w-0 overflow-hidden rounded-xl border data-open:border-blue-300 dark:data-open:border-blue-800'
    >
      <div className='flex items-start gap-1 p-3'>
        <CollapsibleTrigger
          aria-label={props.triggerLabel}
          className='flex min-w-0 flex-1 items-start gap-3 rounded-md text-left focus-visible:outline-2 focus-visible:outline-offset-2'
        >
          <Badge variant='secondary' className='mt-0.5 shrink-0 tabular-nums'>
            {props.number}
          </Badge>
          <span className='min-w-0 flex-1 space-y-2'>
            <span className='flex flex-wrap items-center gap-2 font-medium'>
              {props.title}
            </span>
            <span className='text-muted-foreground block text-sm break-words'>
              {props.description}
            </span>
            {props.details}
          </span>
          <ChevronDown
            aria-hidden='true'
            className={`mt-1 size-4 shrink-0 transition-transform ${props.open ? 'rotate-180' : ''}`}
          />
        </CollapsibleTrigger>
        {props.actions}
      </div>
      <CollapsibleContent keepMounted className='border-t p-3'>
        {props.children}
      </CollapsibleContent>
    </Collapsible>
  )
}
