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
import { cleanup, render, screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, describe, expect, it } from 'vitest'

import type { UserRanking } from '../../types'
import { UserLeaderboard } from '../user-leaderboard'

afterEach(cleanup)

const heavy: UserRanking = {
  rank: 1,
  username: 'heavy',
  total_tokens: 9_000_000_000,
  total_quota: 1_000_000,
  top_group: 'default',
}
const spender: UserRanking = {
  rank: 2,
  username: 'spender',
  display_name: 'Big Spender',
  total_tokens: 3_000_000_000,
  total_quota: 9_000_000,
}

function renderLeaderboard() {
  render(
    <UserLeaderboard
      byTokens={[heavy, spender]}
      byQuota={[
        { ...spender, rank: 1 },
        { ...heavy, rank: 2 },
      ]}
      period='week'
    />
  )
}

function rowNames(): (string | null)[] {
  return screen
    .getAllByRole('listitem')
    .map((row) => row.querySelector('p')?.textContent ?? null)
}

describe('UserLeaderboard', () => {
  it('ranks users by tokens first and shows both figures in one row', () => {
    renderLeaderboard()

    expect(rowNames()).toEqual(['heavy', 'Big Spender'])
    const row = screen.getAllByRole('listitem')[0]
    expect(within(row).getByText('9.00B')).toBeInTheDocument()
    expect(within(row).getByText('Top group: default')).toBeVisible()
  })

  it('re-ranks the table by quota when quota usage is picked', async () => {
    renderLeaderboard()

    await userEvent.click(screen.getByRole('button', { name: 'Quota Usage' }))

    expect(rowNames()).toEqual(['Big Spender', 'heavy'])
    expect(screen.getByRole('button', { name: 'Quota Usage' })).toHaveAttribute(
      'aria-pressed',
      'true'
    )
    expect(screen.getByRole('button', { name: 'Token Usage' })).toHaveAttribute(
      'aria-pressed',
      'false'
    )
  })

  it('shows the username under a display name and leaves out a missing group', () => {
    renderLeaderboard()

    const row = screen.getAllByRole('listitem')[1]
    expect(within(row).getByText('spender')).toBeVisible()
    expect(within(row).queryByText(/Top group/)).toBeNull()
  })

  it('shows the empty state when the period has no usage', () => {
    render(<UserLeaderboard byTokens={[]} byQuota={[]} period='week' />)

    expect(screen.getByText('No user usage data available')).toBeVisible()
    expect(screen.queryByRole('listitem')).toBeNull()
  })
})
