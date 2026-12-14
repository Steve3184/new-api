/*
Copyright (C) 2023-2026 QuantumNous

This program is free software: you can redistribute it and/or modify
it under the terms of the GNU Affero General Public License as published by
the Free Software Foundation, either version 3 of the License, or
(at your option) any later version.
*/
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import {
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
  within,
} from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { useState } from 'react'
import { toast } from 'sonner'
import { afterEach, describe, expect, it, vi } from 'vitest'

import { api } from '@/lib/api'

import { SettingsPageProvider } from '../components/settings-page-context'
import { StatusCheckSection } from '../content/status-check-section'

const mutateAsync = vi.fn(async (_update: { key: string; value: string }) => ({
  success: true,
}))

vi.mock('sonner', () => ({ toast: { error: vi.fn(), success: vi.fn() } }))

vi.mock('../hooks/use-update-option', () => ({
  useUpdateOption: () => ({ mutateAsync, isPending: false }),
}))

afterEach(() => {
  cleanup()
  vi.restoreAllMocks()
  mutateAsync.mockClear()
  vi.mocked(toast.error).mockClear()
})

type SectionProps = {
  groups?: string
  flexibleMode?: string
  degradationMode?: string
}

function Harness(props: SectionProps) {
  const [actions, setActions] = useState<HTMLDivElement | null>(null)
  return (
    <>
      <div ref={setActions} />
      <SettingsPageProvider actionsContainer={actions}>
        <StatusCheckSection
          defaultValue={props.groups ?? '["default"]'}
          cacheExcludedModels='[]'
          announcement=''
          flexibleMode={props.flexibleMode ?? '{"groups":{}}'}
          degradationMode={props.degradationMode ?? '{"groups":{}}'}
          groupRatio='{"default":1,"vip":1}'
          modelRatio='{}'
        />
      </SettingsPageProvider>
    </>
  )
}

function renderSection(props: SectionProps = {}) {
  vi.spyOn(api, 'get').mockResolvedValue({
    data: { success: true, data: ['gpt-5', 'gpt-5-mini'] },
  })
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  })
  render(
    <QueryClientProvider client={client}>
      <Harness {...props} />
    </QueryClientProvider>
  )
}

function savedFlexibleGroups(): Record<string, unknown> {
  const update = mutateAsync.mock.calls
    .map(([call]) => call)
    .find((call) => call.key === 'StatusCheckFlexibleMode')
  if (!update) throw new Error('StatusCheckFlexibleMode was not saved')
  return (JSON.parse(update.value) as { groups: Record<string, unknown> })
    .groups
}

describe('StatusCheckSection save', () => {
  it('keeps saved methods, starts a newly added model on Auto and saves the chosen method per model', async () => {
    const user = userEvent.setup()
    renderSection({
      degradationMode: JSON.stringify({
        groups: {
          default: {
            enabled: true,
            interval_minutes: 60,
            models: [
              { model: 'proxy/gpt-6.3-astra-fast', effort: 'high' },
              { model: 'gpt-5', effort: 'low', method: 'fingerprint' },
            ],
          },
        },
      }),
    })
    await user.click(
      await screen.findByRole('button', { name: 'Edit default' })
    )
    const sheet = within(await screen.findByRole('dialog'))
    const astra = sheet.getByRole('combobox', {
      name: /Detection method for proxy.*gpt-6.3-astra-fast/,
    })
    expect(astra).toHaveTextContent('6.3 Astra test')
    expect(
      sheet.queryByRole('combobox', { name: /Reasoning effort for proxy/ })
    ).toBeNull()
    expect(
      sheet.getByRole('combobox', { name: 'Detection method for gpt-5' })
    ).toHaveTextContent('Model fingerprint detection')
    await user.click(astra)
    await user.click(await screen.findByRole('option', { name: 'Candy test' }))
    expect(
      sheet.queryByRole('combobox', { name: /Reasoning effort for proxy/ })
    ).toBeNull()
    await user.click(
      sheet.getByRole('combobox', { name: 'Detection method for gpt-5' })
    )
    await user.click(await screen.findByRole('option', { name: 'Auto' }))
    expect(
      sheet.getByRole('combobox', { name: 'Reasoning effort for gpt-5' })
    ).toHaveTextContent('low')
    await user.click(
      sheet.getByRole('combobox', { name: 'Select models in this group' })
    )
    await user.click(await screen.findByRole('option', { name: 'gpt-5-mini' }))
    await user.keyboard('{Escape}')
    expect(
      sheet.getByRole('combobox', { name: 'Detection method for gpt-5-mini' })
    ).toHaveTextContent('Auto')
    await user.click(sheet.getByRole('button', { name: 'Apply' }))
    await user.click(screen.getByRole('button', { name: /save/i }))
    await waitFor(() =>
      expect(mutateAsync).toHaveBeenCalledWith({
        key: 'StatusCheckDegradationMode',
        value: expect.any(String),
      })
    )
    const update = mutateAsync.mock.calls.find(
      ([call]) => call.key === 'StatusCheckDegradationMode'
    )
    if (!update) throw new Error('StatusCheckDegradationMode was not saved')
    expect(JSON.parse(update[0].value).groups.default.models).toEqual([
      { model: 'proxy/gpt-6.3-astra-fast', method: 'candy', effort: '' },
      { model: 'gpt-5', method: 'auto', effort: 'low' },
      { model: 'gpt-5-mini', method: 'auto', effort: '' },
    ])
  })

  it('saves a probe toggled in the group table', async () => {
    renderSection()
    fireEvent.click(
      await screen.findByRole('switch', {
        name: 'Availability probe for default',
      })
    )
    fireEvent.click(screen.getByRole('button', { name: /save/i }))

    await waitFor(() =>
      expect(savedFlexibleGroups()).toEqual({
        default: expect.objectContaining({ enabled: true }),
      })
    )
  })

  it('saves continuous monitoring applied from the group sheet as an unlimited probe count', async () => {
    renderSection({
      flexibleMode:
        '{"groups":{"default":{"enabled":true,"idle_minutes":5,"max_consecutive_probes":40}}}',
    })
    fireEvent.click(await screen.findByRole('button', { name: 'Edit default' }))
    const sheet = await screen.findByRole('dialog')
    fireEvent.click(
      within(sheet).getByRole('switch', { name: 'Continuous monitoring' })
    )
    fireEvent.click(within(sheet).getByRole('button', { name: 'Apply' }))
    fireEvent.click(screen.getByRole('button', { name: /save/i }))

    await waitFor(() =>
      expect(savedFlexibleGroups()).toEqual({
        default: {
          enabled: true,
          idle_minutes: 5,
          max_consecutive_probes: 0,
          model: '',
        },
      })
    )
  })

  it('applies a batch edit to every selected group and keeps each probe model', async () => {
    renderSection({
      groups: '["default","vip"]',
      flexibleMode:
        '{"groups":{"vip":{"enabled":false,"idle_minutes":30,"max_consecutive_probes":10,"model":"gpt-5"}}}',
    })
    fireEvent.click(await screen.findByRole('checkbox', { name: 'Select all' }))
    fireEvent.click(screen.getByRole('button', { name: 'Edit selected' }))
    const sheet = await screen.findByRole('dialog')
    fireEvent.click(
      within(sheet).getByRole('switch', { name: 'Enable availability probe' })
    )
    fireEvent.change(within(sheet).getByLabelText('Idle period (minutes)'), {
      target: { value: '5' },
    })
    fireEvent.click(
      within(sheet).getByRole('switch', { name: 'Continuous monitoring' })
    )
    fireEvent.click(within(sheet).getByRole('button', { name: 'Apply' }))
    fireEvent.click(screen.getByRole('button', { name: /save/i }))

    await waitFor(() =>
      expect(savedFlexibleGroups()).toEqual({
        default: {
          enabled: true,
          idle_minutes: 5,
          max_consecutive_probes: 0,
          model: '',
        },
        vip: {
          enabled: true,
          idle_minutes: 5,
          max_consecutive_probes: 0,
          model: 'gpt-5',
        },
      })
    )
  })

  it('saves the visible groups in the order applied from the order dialog', async () => {
    renderSection({ groups: '["default","vip"]' })
    fireEvent.click(await screen.findByRole('button', { name: 'Reorder' }))
    const dialog = await screen.findByRole('dialog')
    fireEvent.click(within(dialog).getByRole('button', { name: 'Move vip up' }))
    fireEvent.click(within(dialog).getByRole('button', { name: 'Apply' }))

    const probes = screen.getAllByRole('switch', {
      name: /^Availability probe for /,
    })
    expect(probes.map((probe) => probe.getAttribute('aria-label'))).toEqual([
      'Availability probe for vip',
      'Availability probe for default',
    ])

    fireEvent.click(screen.getByRole('button', { name: /save/i }))
    await waitFor(() =>
      expect(mutateAsync).toHaveBeenCalledWith({
        key: 'StatusCheckGroups',
        value: '["vip","default"]',
      })
    )
  })

  it('disables reordering when fewer than two groups are visible', async () => {
    renderSection()

    expect(
      await screen.findByRole('button', { name: 'Reorder' })
    ).toBeDisabled()
  })

  it('reports an out-of-range saved value instead of silently ignoring save', async () => {
    renderSection({
      degradationMode:
        '{"groups":{"default":{"enabled":true,"interval_minutes":3,"models":[]}}}',
    })
    fireEvent.click(await screen.findByRole('button', { name: /save/i }))

    await waitFor(() =>
      expect(toast.error).toHaveBeenCalledWith(
        'Please fix the highlighted fields before saving'
      )
    )
    expect(mutateAsync).not.toHaveBeenCalled()
    const row = screen.getByRole('row', { name: /default/ })
    expect(within(row).getByText('Needs fixing')).toBeInTheDocument()
  })
})
