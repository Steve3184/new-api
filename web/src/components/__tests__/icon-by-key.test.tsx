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
import { render, screen, waitFor } from '@testing-library/react'
import { expect, test } from 'vitest'

import { IconByKey } from '../icon-by-key'

test('a LobeHub key that looks like a react-icons name keeps its LobeHub icon', async () => {
  render(<IconByKey iconKey='AiStudio' size={16} />)

  expect(await screen.findByTitle('Google AI Studio')).toBeInTheDocument()
})

test('a react-icons component name renders that icon instead of the placeholder', async () => {
  render(
    <span data-testid='icon'>
      <IconByKey iconKey='SiAlipay' size={16} />
    </span>
  )

  const icon = screen.getByTestId('icon')
  await waitFor(() => expect(icon.querySelector('svg')).not.toBeNull())
  expect(icon).toHaveTextContent('')
})

test('a key that names no icon shows the placeholder letter', async () => {
  render(
    <span data-testid='icon'>
      <IconByKey iconKey='SiNoSuchIconAnywhere' size={16} />
    </span>
  )

  await waitFor(() => expect(screen.getByTestId('icon')).toHaveTextContent('S'))
  expect(screen.getByTestId('icon').querySelector('svg')).toBeNull()
})
