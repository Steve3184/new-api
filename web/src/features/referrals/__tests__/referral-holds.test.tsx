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
import { afterEach, expect, test, vi } from 'vitest'

import { api } from '@/lib/api'

import type { InviteRewardData, ReferralHold } from '../api'
import { InviteRewardsPanel } from '../invite-rewards-panel'
import { ReferralHoldsPanel } from '../referral-holds-panel'

const heldHold: ReferralHold = {
  id: 1,
  inviter_id: 42,
  username: 'farmer',
  status: 'held',
  risky_invitees: 4,
  reason: 'high-risk invitees within the review window',
  created_at: 1765000000,
  updated_at: 1765000000,
  reviewed_at: 0,
  operator_id: 0,
  pending_quota: 1500000,
  pending_rewards: 6,
}
const releasedHold: ReferralHold = {
  ...heldHold,
  id: 2,
  inviter_id: 43,
  username: 'reviewed',
  status: 'released',
  reviewed_at: 1765003600,
}

const invites: InviteRewardData = {
  total: 2,
  summary: [{ status: 'pending', quota: 1000000, count: 2 }],
  held_inviter_ids: [42],
  items: [
    {
      id: 7,
      inviter_id: 42,
      invitee_id: 100,
      beneficiary_id: 42,
      kind: 'inviter',
      quota: 500000,
      status: 'pending',
      created_at: 1765000000,
      available_at: 1765086400,
      credited_at: 0,
      reversed_at: 0,
      reason: '',
      operator_id: 0,
    },
    {
      id: 8,
      inviter_id: 50,
      invitee_id: 101,
      beneficiary_id: 101,
      kind: 'invitee',
      quota: 500000,
      status: 'pending',
      created_at: 1765000000,
      available_at: 1765086400,
      credited_at: 0,
      reversed_at: 0,
      reason: '',
      operator_id: 0,
    },
  ],
}

afterEach(() => vi.restoreAllMocks())

function renderWithClient(ui: React.ReactNode) {
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false }, mutations: { retry: false } },
  })
  const view = render(
    <QueryClientProvider client={client}>{ui}</QueryClientProvider>
  )
  return { ...view, client }
}

function mockHolds() {
  return vi.spyOn(api, 'get').mockResolvedValue({
    data: {
      success: true,
      data: { items: [heldHold, releasedHold], total: 2 },
    },
  })
}

test('held inviters offer release and reject only while the hold is active', async () => {
  const get = mockHolds()
  const view = renderWithClient(<ReferralHoldsPanel />)

  const heldRow = (await screen.findByText('farmer')).closest('tr')
  const releasedRow = screen.getByText('reviewed').closest('tr')
  expect(heldRow).not.toBeNull()
  expect(releasedRow).not.toBeNull()
  expect(
    within(heldRow as HTMLElement).getByRole('button', { name: 'Release' })
  ).toBeEnabled()
  expect(
    within(heldRow as HTMLElement).getByRole('button', { name: 'Reject' })
  ).toBeEnabled()
  expect(
    within(releasedRow as HTMLElement).getByRole('button', { name: 'Release' })
  ).toBeDisabled()
  expect(
    within(releasedRow as HTMLElement).getByRole('button', { name: 'Reject' })
  ).toBeDisabled()
  expect(get).toHaveBeenCalledWith('/api/user/referral-holds', {
    params: { p: 1, page_size: 20, status: 'held' },
  })
  view.unmount()
  view.client.clear()
})

test('releasing a held inviter posts only after confirmation', async () => {
  mockHolds()
  const post = vi
    .spyOn(api, 'post')
    .mockResolvedValue({ data: { success: true } })
  const user = userEvent.setup()
  const view = renderWithClient(<ReferralHoldsPanel />)

  const heldRow = (await screen.findByText('farmer')).closest('tr')
  await user.click(
    within(heldRow as HTMLElement).getByRole('button', { name: 'Release' })
  )
  expect(post).not.toHaveBeenCalled()
  await user.click(
    within(screen.getByRole('alertdialog')).getByRole('button', {
      name: 'Release',
    })
  )
  await waitFor(() =>
    expect(post).toHaveBeenCalledWith('/api/user/referral-holds/42/release')
  )
  view.unmount()
  view.client.clear()
})

test('rejecting a held inviter requires a reason and sends it', async () => {
  mockHolds()
  const post = vi
    .spyOn(api, 'post')
    .mockResolvedValue({ data: { success: true, data: { reversed: 6 } } })
  const user = userEvent.setup()
  const view = renderWithClient(<ReferralHoldsPanel />)

  const heldRow = (await screen.findByText('farmer')).closest('tr')
  await user.click(
    within(heldRow as HTMLElement).getByRole('button', { name: 'Reject' })
  )
  const dialog = screen.getByRole('alertdialog')
  const confirm = within(dialog).getByRole('button', { name: 'Reject' })
  expect(confirm).toBeDisabled()
  await user.type(within(dialog).getByLabelText('Reason'), 'Bot farm')
  await user.click(confirm)
  await waitFor(() =>
    expect(post).toHaveBeenCalledWith('/api/user/referral-holds/42/reject', {
      reason: 'Bot farm',
    })
  )
  view.unmount()
  view.client.clear()
})

test('holding an inviter by user ID sends the ID and the reason', async () => {
  mockHolds()
  const post = vi
    .spyOn(api, 'post')
    .mockResolvedValue({ data: { success: true } })
  const user = userEvent.setup()
  const view = renderWithClient(<ReferralHoldsPanel />)

  await user.click(
    await screen.findByRole('button', { name: 'Hold an inviter' })
  )
  const dialog = screen.getByRole('alertdialog')
  const confirm = within(dialog).getByRole('button', { name: 'Hold inviter' })
  await user.type(within(dialog).getByLabelText('User ID'), '77')
  expect(confirm).toBeDisabled()
  await user.type(
    within(dialog).getByLabelText('Reason'),
    'Shared payout wallet'
  )
  await user.click(confirm)
  await waitFor(() =>
    expect(post).toHaveBeenCalledWith('/api/user/referral-holds', {
      inviter_id: 77,
      reason: 'Shared payout wallet',
    })
  )
  view.unmount()
  view.client.clear()
})

test.each([
  [true, 'Frozen', '/api/user/invite-rewards'],
  [false, 'Under review', '/api/user/self/invite-rewards'],
])(
  'invite bonuses with admin=%s mark only the pending bonus of a held inviter as %s',
  async (admin, label, url) => {
    const get = vi
      .spyOn(api, 'get')
      .mockResolvedValue({ data: { success: true, data: invites } })
    const view = renderWithClient(<InviteRewardsPanel admin={admin} />)

    expect(await screen.findAllByText(label)).toHaveLength(1)
    expect(screen.getAllByText('Pending').length).toBeGreaterThanOrEqual(2)
    expect(get).toHaveBeenCalledWith(
      url,
      expect.objectContaining({ params: expect.objectContaining({ p: 1 }) })
    )
    view.unmount()
    view.client.clear()
  }
)
