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
import {
  Alert02Icon,
  ArrowRight01Icon,
  Cancel01Icon,
} from '@hugeicons/core-free-icons'
import { HugeiconsIcon } from '@hugeicons/react'
import { useId } from 'react'
import { useTranslation } from 'react-i18next'

import { Button } from '@/components/ui/button'
import { useDragReorder } from '@/hooks/use-drag-reorder'
import { cn } from '@/lib/utils'

type SortableChipListProps = {
  items: string[]
  onReorder: (items: string[]) => void
  /** Without it the chips only reorder and show no remove button. */
  onRemove?: (item: string) => void
  /**
   * Numbers the chips and joins them with arrows, for an order that is tried
   * from the first item to the last.
   */
  chain?: boolean
  /** A warning for an item, flagged on its chip and read with its name. */
  getWarning?: (item: string) => string | undefined
  'aria-label': string
  className?: string
}

/**
 * Chips that wrap onto as many lines as they need and reorder by dragging a
 * chip, or by focusing it and pressing the arrow keys.
 */
export function SortableChipList(props: SortableChipListProps) {
  const { t } = useTranslation()
  const hintId = useId()
  const reorder = useDragReorder({
    items: props.items,
    axis: 'horizontal',
    onReorder: props.onReorder,
  })

  const remove = (item: string, index: number) => {
    const neighbor = props.items[index + 1] ?? props.items[index - 1] ?? null
    reorder.focusItemAfterChange(neighbor)
    props.onRemove?.(item)
  }

  return (
    <div className={cn('min-w-0', props.className)}>
      {props.items.length > 0 && (
        <ol
          aria-label={props['aria-label']}
          className='flex min-w-0 flex-wrap items-center gap-1.5'
        >
          {props.items.map((item, index) => {
            const warning = props.getWarning?.(item)
            const warningId = `${hintId}-${index}-warning`
            return (
              <li
                key={item}
                {...reorder.getItemProps(item)}
                className={cn(
                  'relative flex min-w-0 items-center gap-1.5',
                  'before:bg-primary after:bg-primary before:absolute before:inset-y-0 before:-left-1 before:hidden before:w-0.5 before:rounded-full after:absolute after:inset-y-0 after:-right-1 after:hidden after:w-0.5 after:rounded-full',
                  'data-[drop=after]:after:block data-[drop=before]:before:block data-[dragging]:opacity-80'
                )}
              >
                {props.chain && index > 0 && (
                  <HugeiconsIcon
                    icon={ArrowRight01Icon}
                    strokeWidth={2}
                    aria-hidden='true'
                    data-slot='sortable-chip-connector'
                    className='text-muted-foreground size-3.5 shrink-0'
                  />
                )}
                <span
                  data-slot='sortable-chip'
                  className={cn(
                    'bg-background flex min-w-0 items-center rounded-md border transition-shadow',
                    warning && 'border-destructive/60',
                    reorder.draggingId === item && 'shadow-md'
                  )}
                >
                  <button
                    type='button'
                    {...reorder.getHandleProps(item)}
                    aria-label={t('Drag {{group}} to reorder', {
                      group: item,
                    })}
                    aria-describedby={
                      warning ? `${hintId} ${warningId}` : hintId
                    }
                    title={t('Drag or use the arrow keys to reorder')}
                    className={cn(
                      'focus-visible:ring-ring/50 flex min-w-0 cursor-grab touch-none items-center gap-1.5 rounded-md py-1 pl-2 text-xs font-medium outline-none select-none focus-visible:ring-3 active:cursor-grabbing',
                      props.onRemove ? 'pr-1' : 'pr-2'
                    )}
                  >
                    {props.chain && (
                      <span
                        aria-hidden='true'
                        className='bg-primary/10 text-primary flex size-4 shrink-0 items-center justify-center rounded-full text-[10px] font-semibold tabular-nums'
                      >
                        {index + 1}
                      </span>
                    )}
                    <span className='max-w-48 truncate' title={item}>
                      {item}
                    </span>
                    {warning && (
                      <HugeiconsIcon
                        icon={Alert02Icon}
                        strokeWidth={2}
                        aria-hidden='true'
                        className='text-destructive size-3.5 shrink-0'
                      />
                    )}
                  </button>
                  {warning && (
                    <span id={warningId} className='sr-only'>
                      {warning}
                    </span>
                  )}
                  {props.onRemove && (
                    <Button
                      type='button'
                      variant='ghost'
                      size='icon-xs'
                      className='text-muted-foreground hover:text-foreground mr-0.5'
                      aria-label={t('Remove {{group}}', { group: item })}
                      onClick={() => remove(item, index)}
                    >
                      <HugeiconsIcon
                        icon={Cancel01Icon}
                        strokeWidth={2}
                        aria-hidden='true'
                      />
                    </Button>
                  )}
                </span>
              </li>
            )
          })}
        </ol>
      )}
      <span id={hintId} className='sr-only'>
        {t('Drag or use the arrow keys to reorder')}
      </span>
      <span role='status' aria-live='polite' className='sr-only'>
        {reorder.announcement}
      </span>
    </div>
  )
}
