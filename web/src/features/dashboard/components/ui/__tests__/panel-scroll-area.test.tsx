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
import { render, screen } from '@testing-library/react'
import { describe, expect, it } from 'vitest'

import { PanelScrollArea } from '../panel-wrapper'

describe('panel scroll area', () => {
  it('takes the list out of the layout with an absolute box no inline style overrides', () => {
    // jsdom applies inline styles but not Tailwind classes, so an element
    // whose `absolute` class is beaten by an inline position shows up here.
    const { container } = render(
      <PanelScrollArea minHeight='min-h-72'>
        <p>Long announcement list</p>
      </PanelScrollArea>
    )

    const absoluteBoxes = [...container.querySelectorAll('.absolute')]
    expect(absoluteBoxes.length).toBeGreaterThan(0)
    for (const box of absoluteBoxes) {
      expect((box as HTMLElement).style.position).toMatch(/^(absolute)?$/)
    }
    const box = screen.getByText('Long announcement list').closest('.absolute')
    expect(box).toHaveClass('inset-0')
    expect(box?.parentElement).toHaveClass('relative', 'min-h-72')
  })

  it('lets a capped body follow its content up to the cap instead of leaving the layout', () => {
    render(
      <PanelScrollArea maxHeight='max-h-[28rem]'>
        <p>Short route list</p>
      </PanelScrollArea>
    )

    const list = screen.getByText('Short route list')
    // The list stays in the layout, so the panel takes its height.
    expect(list.closest('.absolute')).toBeNull()
    const root = list.closest('[data-slot=scroll-area]')
    expect(root).toHaveClass('max-h-[28rem]')
    // The viewport inherits the cap and scrolls only past it.
    expect(root).toHaveClass(
      '[&>[data-slot=scroll-area-viewport]]:max-h-[inherit]'
    )
    expect(list.closest('[data-slot=scroll-area-viewport]')).toBe(
      root?.firstElementChild
    )
  })
})
