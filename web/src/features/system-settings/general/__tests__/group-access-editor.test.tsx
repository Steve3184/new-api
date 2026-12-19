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
import { useState } from 'react'
import { afterEach, beforeEach, describe, expect, test, vi } from 'vitest'

import { api } from '@/lib/api'

import { SettingsPageProvider } from '../../components/settings-page-context'
import { GroupAccessRulesSection } from '../group-access-rules-section'

const STORED_RULES =
  '[{"group":"free","logic":"or","rules":[{"logic":"and","conditions":[{"type":"oauth","providers":["linuxdo"]}]},{"logic":"and","conditions":[{"type":"oauth","providers":["github"]},{"type":"github_registration_days","days":90}]}]},{"group":"pro","logic":"or","conditions":[{"type":"spend","min_spend":5000000}],"rules":[{"logic":"and","conditions":[{"type":"github_registration_days","days":365}],"rules":[{"logic":"or","conditions":[{"type":"balance","min_quota":100}]}]}]}]'

function Fixture(props: { value: string }) {
  const [container, setContainer] = useState<HTMLDivElement | null>(null)
  return (
    <>
      <div ref={setContainer} />
      <SettingsPageProvider actionsContainer={container}>
        <GroupAccessRulesSection defaultValue={props.value} />
      </SettingsPageProvider>
    </>
  )
}

function renderSection(value: string) {
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false }, mutations: { retry: false } },
  })
  render(
    <QueryClientProvider client={client}>
      <Fixture value={value} />
    </QueryClientProvider>
  )
  return userEvent.setup()
}

function saveButton() {
  return screen.getByRole('button', { name: 'Save access rules' })
}

async function expectSaved(value: string) {
  await waitFor(() =>
    expect(api.put).toHaveBeenLastCalledWith('/api/option/', {
      key: 'console_setting.group_access_rules',
      value,
    })
  )
}

beforeEach(() => {
  vi.spyOn(api, 'put').mockResolvedValue({ data: { success: true } })
})

afterEach(() => {
  vi.restoreAllMocks()
})

describe('group access threshold editor', () => {
  test('saving stored rules without edits sends them unchanged, third nesting level included', async () => {
    const user = renderSection(STORED_RULES)

    await user.click(
      screen.getByRole('button', { name: 'Edit threshold for group pro' })
    )

    expect(
      screen.getByRole('group', { name: 'Condition group 2.2.2' })
    ).toBeInTheDocument()
    await user.click(saveButton())
    await expectSaved(STORED_RULES)
  })

  test('typing comma-separated OAuth providers keeps every provider', async () => {
    const user = renderSection(
      '[{"group":"vip","logic":"and","conditions":[{"type":"oauth","providers":["github"]}]}]'
    )
    const providers = screen.getByRole('textbox', { name: 'OAuth providers' })

    await user.clear(providers)
    await user.type(providers, 'github, discord')

    expect(providers).toHaveValue('github, discord')
    await user.click(saveButton())
    await expectSaved(
      '[{"group":"vip","logic":"and","conditions":[{"type":"oauth","providers":["github","discord"]}]}]'
    )
  })

  test('a new group without a name shows an error and cannot be saved until named', async () => {
    const user = renderSection('[]')

    await user.click(screen.getByRole('button', { name: 'Add group' }))

    const name = screen.getByRole('textbox', { name: 'Group name' })
    expect(name).toHaveAttribute('aria-invalid', 'true')
    expect(screen.getByRole('alert')).toHaveTextContent('Enter a group name.')
    expect(saveButton()).toBeDisabled()

    await user.type(name, 'svip')

    expect(screen.queryByRole('alert')).not.toBeInTheDocument()
    await user.click(saveButton())
    await expectSaved(
      '[{"group":"svip","logic":"and","conditions":[{"type":"spend"}]}]'
    )
  })

  test('switching a group to Any condition updates the preview and saves or', async () => {
    const user = renderSection(
      '[{"group":"vip","logic":"and","conditions":[{"type":"balance","min_quota":10},{"type":"spend","min_spend":20}]}]'
    )
    const preview = screen.getByRole('complementary', { name: 'Preview' })
    expect(within(preview).getByText('All conditions')).toBeInTheDocument()

    await user.click(screen.getByRole('combobox', { name: 'Condition group' }))
    await user.click(screen.getByRole('option', { name: 'Any condition' }))

    expect(within(preview).getByText('Any condition')).toBeInTheDocument()
    await user.click(saveButton())
    await expectSaved(
      '[{"group":"vip","logic":"or","conditions":[{"type":"balance","min_quota":10},{"type":"spend","min_spend":20}]}]'
    )
  })

  test('rules the visual editor cannot keep intact open in raw JSON and stay there', async () => {
    const user = renderSection(
      '[{"group":"vip","note":"keep me","conditions":[{"type":"spend"}]}]'
    )
    const mode = screen.getByRole('combobox', { name: 'Editor mode' })
    const preview = screen.getByRole('complementary', { name: 'Preview' })
    expect(mode).toHaveTextContent('Raw JSON')
    expect(within(preview).getByRole('status')).toHaveTextContent(
      'This expression cannot be edited visually without losing information.'
    )

    await user.click(mode)
    await user.click(screen.getByRole('option', { name: 'Visual editor' }))

    expect(mode).toHaveTextContent('Raw JSON')
    expect(
      screen.queryByRole('button', { name: 'Add group' })
    ).not.toBeInTheDocument()
  })
})
