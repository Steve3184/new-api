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
import { fireEvent, render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { useState } from 'react'
import { afterEach, describe, expect, test, vi } from 'vitest'

import { SortableChipList } from '../sortable-chip-list'

function Fixture(props: {
  initial: string[]
  onReorder?: (items: string[]) => void
}) {
  const [items, setItems] = useState(props.initial)
  return (
    <SortableChipList
      aria-label='Fallback order'
      items={items}
      onReorder={(next) => {
        props.onReorder?.(next)
        setItems(next)
      }}
      onRemove={(item) => setItems(items.filter((value) => value !== item))}
    />
  )
}

function chipNames() {
  return screen
    .getAllByRole('button', { name: /^Drag .* to reorder$/ })
    .map((chip) => chip.textContent)
}

// jsdom has no layout: the chip under the pointer and its box are stubbed.
function placePointerOver(chip: HTMLElement, box: DOMRect) {
  const item = chip.closest('li') as HTMLElement
  vi.spyOn(item, 'getBoundingClientRect').mockReturnValue(box)
  Object.defineProperty(document, 'elementFromPoint', {
    configurable: true,
    value: () => chip,
  })
}

function pressChip(name: string) {
  fireEvent.pointerDown(screen.getByRole('button', { name }), {
    button: 0,
    isPrimary: true,
    pointerId: 1,
    clientX: 5,
    clientY: 5,
  })
}

afterEach(() => {
  Reflect.deleteProperty(document, 'elementFromPoint')
  vi.restoreAllMocks()
})

describe('dragging chips', () => {
  test('dropping on the right half of a chip on the next line places the dragged chip after it', () => {
    const onReorder = vi.fn()
    render(<Fixture initial={['a', 'b', 'c']} onReorder={onReorder} />)
    // c wrapped onto a second line, below a.
    placePointerOver(
      screen.getByRole('button', { name: 'Drag c to reorder' }),
      new DOMRect(0, 40, 60, 24)
    )

    pressChip('Drag a to reorder')
    fireEvent.pointerMove(window, { pointerId: 1, clientX: 45, clientY: 50 })
    fireEvent.pointerUp(window, { pointerId: 1, clientX: 45, clientY: 50 })

    expect(onReorder).toHaveBeenCalledWith(['b', 'c', 'a'])
    expect(chipNames()).toEqual(['b', 'c', 'a'])
  })

  test('marks no drop target when the drop would leave the order unchanged', () => {
    render(<Fixture initial={['a', 'b', 'c']} />)
    const b = screen.getByRole('button', { name: 'Drag b to reorder' })
    placePointerOver(b, new DOMRect(70, 0, 60, 24))

    pressChip('Drag a to reorder')
    fireEvent.pointerMove(window, { pointerId: 1, clientX: 80, clientY: 10 })

    expect(b.closest('li')).not.toHaveAttribute('data-drop')
  })

  test('Escape cancels a drag and keeps the order', () => {
    const onReorder = vi.fn()
    render(<Fixture initial={['a', 'b', 'c']} onReorder={onReorder} />)
    const c = screen.getByRole('button', { name: 'Drag c to reorder' })
    placePointerOver(c, new DOMRect(140, 0, 60, 24))

    pressChip('Drag a to reorder')
    fireEvent.pointerMove(window, { pointerId: 1, clientX: 190, clientY: 10 })
    expect(c.closest('li')).toHaveAttribute('data-drop', 'after')
    fireEvent.keyDown(window, { key: 'Escape' })
    fireEvent.pointerUp(window, { pointerId: 1, clientX: 190, clientY: 10 })

    expect(c.closest('li')).not.toHaveAttribute('data-drop')
    expect(onReorder).not.toHaveBeenCalled()
    expect(chipNames()).toEqual(['a', 'b', 'c'])
  })
})

describe('keyboard reordering', () => {
  test('Home and End move the focused chip to either end', async () => {
    const user = userEvent.setup()
    render(<Fixture initial={['a', 'b', 'c']} />)
    const b = screen.getByRole('button', { name: 'Drag b to reorder' })

    b.focus()
    await user.keyboard('{End}')
    expect(chipNames()).toEqual(['a', 'c', 'b'])
    await user.keyboard('{Home}')

    expect(chipNames()).toEqual(['b', 'a', 'c'])
    expect(b).toHaveFocus()
  })

  test('an arrow key past either end leaves the order unchanged', async () => {
    const user = userEvent.setup()
    const onReorder = vi.fn()
    render(<Fixture initial={['a', 'b']} onReorder={onReorder} />)

    screen.getByRole('button', { name: 'Drag a to reorder' }).focus()
    await user.keyboard('{ArrowLeft}')

    expect(onReorder).not.toHaveBeenCalled()
  })

  test('removing a chip moves focus to the chip that takes its place', async () => {
    const user = userEvent.setup()
    render(<Fixture initial={['a', 'b', 'c']} />)

    await user.click(screen.getByRole('button', { name: 'Remove b' }))

    expect(chipNames()).toEqual(['a', 'c'])
    expect(
      screen.getByRole('button', { name: 'Drag c to reorder' })
    ).toHaveFocus()
  })
})
