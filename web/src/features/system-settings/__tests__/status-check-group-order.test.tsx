/*
Copyright (C) 2023-2026 QuantumNous

This program is free software: you can redistribute it and/or modify
it under the terms of the GNU Affero General Public License as published by
the Free Software Foundation, either version 3 of the License, or
(at your option) any later version.
*/
import { cleanup, fireEvent, render, screen } from '@testing-library/react'
import { useState } from 'react'
import { afterEach, describe, expect, it, vi } from 'vitest'

import { StatusCheckGroupOrderDialog } from '../content/status-check-group-order-dialog'

afterEach(() => {
  cleanup()
})

function Harness(props: { onApply: (groups: string[]) => void }) {
  const [open, setOpen] = useState(true)
  return (
    <>
      <button type='button' onClick={() => setOpen(true)}>
        open order
      </button>
      <StatusCheckGroupOrderDialog
        open={open}
        onOpenChange={setOpen}
        groups={['default', 'vip', 'svip']}
        onApply={props.onApply}
      />
    </>
  )
}

describe('StatusCheckGroupOrderDialog', () => {
  it('reports the new order when a group is moved up and the order is applied', () => {
    const onApply = vi.fn()
    render(<Harness onApply={onApply} />)

    fireEvent.click(screen.getByRole('button', { name: 'Move svip up' }))
    fireEvent.click(screen.getByRole('button', { name: 'Move svip up' }))
    fireEvent.click(screen.getByRole('button', { name: 'Apply' }))

    expect(onApply).toHaveBeenCalledWith(['svip', 'default', 'vip'])
  })

  it('starts from the current order again after a change is cancelled', async () => {
    const onApply = vi.fn()
    render(<Harness onApply={onApply} />)

    fireEvent.click(screen.getByRole('button', { name: 'Move vip up' }))
    fireEvent.click(screen.getByRole('button', { name: 'Cancel' }))
    fireEvent.click(screen.getByRole('button', { name: 'open order' }))

    const items = await screen.findAllByRole('listitem')
    expect(items.map((item) => item.textContent)).toEqual([
      'default',
      'vip',
      'svip',
    ])
    expect(onApply).not.toHaveBeenCalled()
  })

  it('offers no remove action, so reordering cannot hide a group', () => {
    render(<Harness onApply={vi.fn()} />)

    expect(
      screen.getByRole('button', { name: 'Move default down' })
    ).toBeInTheDocument()
    expect(
      screen.queryByRole('button', { name: 'Remove default' })
    ).not.toBeInTheDocument()
  })
})
