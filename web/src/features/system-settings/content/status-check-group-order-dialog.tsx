/*
Copyright (C) 2023-2026 QuantumNous

This program is free software: you can redistribute it and/or modify
it under the terms of the GNU Affero General Public License as published by
the Free Software Foundation, either version 3 of the License, or
(at your option) any later version.
*/
import { Reorder } from 'motion/react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'

import { AutoGroupOrderItem } from '@/components/auto-group-order-item'
import { Dialog } from '@/components/dialog'
import { Button } from '@/components/ui/button'

/**
 * Orders the visible groups. The status page and the group table list them
 * in this order; applying only changes the page form, which is saved as usual.
 */
export function StatusCheckGroupOrderDialog(props: {
  open: boolean
  onOpenChange: (open: boolean) => void
  groups: string[]
  onApply: (groups: string[]) => void
}) {
  const { t } = useTranslation()
  // The draft exists only while the dialog is open, so every opening starts
  // from the current order.
  const [draft, setDraft] = useState<string[] | null>(null)
  const order = draft ?? props.groups

  const handleOpenChange = (open: boolean) => {
    if (!open) setDraft(null)
    props.onOpenChange(open)
  }

  const moveGroup = (index: number, direction: 'up' | 'down') => {
    const target = direction === 'up' ? index - 1 : index + 1
    if (target < 0 || target >= order.length) return
    const next = [...order]
    ;[next[index], next[target]] = [next[target], next[index]]
    setDraft(next)
  }

  return (
    <Dialog
      open={props.open}
      onOpenChange={handleOpenChange}
      title={t('Group order')}
      description={t(
        'The status page lists groups in this order. Drag a group or use its arrows to move it.'
      )}
      contentClassName='sm:max-w-md'
      footer={
        <>
          <Button
            type='button'
            variant='outline'
            onClick={() => handleOpenChange(false)}
          >
            {t('Cancel')}
          </Button>
          <Button
            type='button'
            onClick={() => {
              props.onApply(order)
              handleOpenChange(false)
            }}
          >
            {t('Apply')}
          </Button>
        </>
      }
    >
      <Reorder.Group
        axis='y'
        values={order}
        onReorder={setDraft}
        className='flex flex-col gap-2'
      >
        {order.map((group, index) => (
          <AutoGroupOrderItem
            key={group}
            group={group}
            index={index}
            count={order.length}
            onMove={moveGroup}
          />
        ))}
      </Reorder.Group>
    </Dialog>
  )
}
