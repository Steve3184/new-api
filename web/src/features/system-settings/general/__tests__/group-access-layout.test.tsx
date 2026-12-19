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
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { render, screen } from '@testing-library/react'
import { describe, expect, test } from 'vitest'

import { GroupAccessRulesSection } from '../group-access-rules-section'

// jsdom computes no layout, so these pin the class contract. The settings page
// renders sections in a full-height flex column whose parent scrolls; a
// section that shrinks to that height and hides its overflow cuts off the
// rules with nothing left to scroll.
function renderSection() {
  return render(
    <QueryClientProvider client={new QueryClient()}>
      <GroupAccessRulesSection defaultValue='[{"group":"vip","logic":"and","conditions":[{"type":"spend","min_spend":100}]}]' />
    </QueryClientProvider>
  )
}

describe('group access thresholds layout', () => {
  test('the section keeps its content height in the page column and never clips it', () => {
    const { container } = renderSection()
    const section = container.firstElementChild

    expect(section).toHaveClass('shrink-0')
    expect(section).not.toHaveClass('overflow-hidden')
    expect(section).toBe(
      screen.getByRole('region', { name: 'Group Access Thresholds' })
    )
  })

  test('at the wide breakpoint the preview is a second column that stays in view while the rules scroll', () => {
    renderSection()
    const preview = screen.getByRole('complementary', { name: 'Preview' })

    expect(preview.parentElement).toHaveClass(
      '@min-[960px]/group-access:grid-cols-[minmax(0,1fr)_320px]'
    )
    expect(preview).toHaveClass(
      '@min-[960px]/group-access:sticky',
      '@min-[960px]/group-access:top-0'
    )
  })
})
