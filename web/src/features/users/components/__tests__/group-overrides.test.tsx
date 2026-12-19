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
import { render, screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { toast } from 'sonner'
import { afterEach, describe, expect, it, vi } from 'vitest'

import { api } from '@/lib/api'

import type { UserGroupOverridesData } from '../../types'
import { UserGroupOverridesSheet } from '../user-group-overrides-sheet'

const overrides: UserGroupOverridesData = {
  user_group: 'default',
  groups: [
    { group: 'default', desc: 'Public', base_ratio: 1, usable: true },
    { group: 'premium', desc: 'Premium', base_ratio: 3, usable: false },
    { group: 'private', desc: 'Private', base_ratio: 1.5, usable: false },
  ],
  items: [
    { group: 'private', ratio: 0.4 },
    { group: 'default', ratio: null },
    { group: 'retired', ratio: null },
  ],
}

const clients: QueryClient[] = []

afterEach(() => {
  clients.splice(0).forEach((client) => client.clear())
  vi.restoreAllMocks()
})

function renderSheet() {
  vi.spyOn(api, 'get').mockResolvedValue({
    data: { success: true, data: overrides },
  })
  const put = vi.spyOn(api, 'put')
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  })
  clients.push(client)
  render(
    <QueryClientProvider client={client}>
      <UserGroupOverridesSheet
        open
        onOpenChange={vi.fn()}
        user={{ id: 7, username: 'customer' }}
      />
    </QueryClientProvider>
  )
  return put
}

function rowOf(group: string) {
  const row = screen
    .getAllByRole('row')
    .find((element) => within(element).queryByText(group, { exact: true }))
  if (!row) throw new Error(`no row for ${group}`)
  return row
}

describe('user group overrides sheet', () => {
  it('shows each exclusive group with its access, normal ratio and exclusive ratio when opened', async () => {
    renderSheet()
    const ratio = await screen.findByRole('spinbutton', {
      name: 'Exclusive ratio of private',
    })
    expect(ratio).toHaveValue(0.4)
    expect(
      within(rowOf('private')).getByText('Granted individually')
    ).toBeVisible()
    expect(within(rowOf('private')).getByText('1.5x')).toBeVisible()
    expect(within(rowOf('default')).getByText('Via user group')).toBeVisible()
    expect(
      screen.getByRole('spinbutton', { name: 'Exclusive ratio of default' })
    ).toHaveValue(null)
    expect(
      within(rowOf('retired')).getByText('Not in pricing table')
    ).toBeVisible()
    expect(screen.getByRole('button', { name: 'Save' })).toBeDisabled()
  })

  it('saves an added group with an empty ratio as null and keeps a 0 ratio as 0', async () => {
    const put = renderSheet()
    put.mockResolvedValue({ data: { success: true, data: overrides } })
    const user = userEvent.setup()
    await screen.findByRole('spinbutton', {
      name: 'Exclusive ratio of private',
    })

    await user.click(
      screen.getByRole('combobox', { name: 'Select a group to add' })
    )
    await user.click(await screen.findByRole('option', { name: /^premium/ }))
    await user.click(screen.getByRole('button', { name: 'Add group' }))
    const defaultRatio = screen.getByRole('spinbutton', {
      name: 'Exclusive ratio of default',
    })
    await user.type(defaultRatio, '0')
    await user.click(screen.getByRole('button', { name: 'Save' }))

    await waitFor(() =>
      expect(put).toHaveBeenCalledWith('/api/user/7/group-overrides', {
        items: [
          { group: 'private', ratio: 0.4 },
          { group: 'default', ratio: 0 },
          { group: 'retired', ratio: null },
          { group: 'premium', ratio: null },
        ],
      })
    )
  })

  it('blocks saving and marks the field invalid when a ratio is negative', async () => {
    const put = renderSheet()
    const user = userEvent.setup()
    const ratio = await screen.findByRole('spinbutton', {
      name: 'Exclusive ratio of private',
    })

    await user.clear(ratio)
    await user.type(ratio, '-1')

    expect(ratio).toHaveAttribute('aria-invalid', 'true')
    expect(screen.getByText('Enter a ratio of 0 or more')).toBeVisible()
    expect(screen.getByRole('button', { name: 'Save' })).toBeDisabled()
    expect(put).not.toHaveBeenCalled()
  })

  it('leaves a removed group out of the saved list', async () => {
    const put = renderSheet()
    put.mockResolvedValue({ data: { success: true, data: overrides } })
    const user = userEvent.setup()
    await screen.findByRole('spinbutton', {
      name: 'Exclusive ratio of private',
    })

    await user.click(screen.getByRole('button', { name: 'Remove retired' }))
    await user.click(screen.getByRole('button', { name: 'Save' }))

    await waitFor(() =>
      expect(put).toHaveBeenCalledWith('/api/user/7/group-overrides', {
        items: [
          { group: 'private', ratio: 0.4 },
          { group: 'default', ratio: null },
        ],
      })
    )
  })

  it('keeps the edits and shows the server message when saving fails', async () => {
    const put = renderSheet()
    put.mockResolvedValue({
      data: {
        success: false,
        message: 'Group private cannot be an exclusive group',
      },
    })
    const error = vi.spyOn(toast, 'error')
    const user = userEvent.setup()
    await screen.findByRole('spinbutton', {
      name: 'Exclusive ratio of private',
    })

    await user.click(screen.getByRole('button', { name: 'Remove retired' }))
    await user.click(screen.getByRole('button', { name: 'Save' }))

    await waitFor(() =>
      expect(error).toHaveBeenCalledWith(
        'Group private cannot be an exclusive group'
      )
    )
    expect(screen.queryByRole('button', { name: 'Remove retired' })).toBeNull()
    expect(screen.getByRole('button', { name: 'Save' })).toBeEnabled()
  })
})
