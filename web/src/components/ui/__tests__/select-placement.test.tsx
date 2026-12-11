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
import userEvent from '@testing-library/user-event'
import { expect, it } from 'vitest'

import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '../select'

it('opens a select without placement props below its trigger, aligned to its start, not over it', async () => {
  render(
    <Select defaultValue='id'>
      <SelectTrigger aria-label='Sort by'>
        <SelectValue />
      </SelectTrigger>
      <SelectContent>
        <SelectItem value='priority'>Priority</SelectItem>
        <SelectItem value='id'>ID</SelectItem>
      </SelectContent>
    </Select>
  )

  await userEvent
    .setup()
    .click(screen.getByRole('combobox', { name: 'Sort by' }))

  const popup = (await screen.findByRole('listbox')).closest(
    '[data-slot=select-content]'
  )
  expect(popup).toHaveAttribute('data-align-trigger', 'false')
  expect(popup).toHaveAttribute('data-side', 'bottom')
  expect(popup).toHaveAttribute('data-align', 'start')
})
