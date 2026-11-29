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
import { render, screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { useState } from 'react'
import { afterEach, beforeEach, expect, test, vi } from 'vitest'

import type { PlaygroundConfig } from '../../../types'
import { PlaygroundEffortSelector } from '../playground-effort-selector'

// Base UI measures edge-aligned thumbs; jsdom has no layout.
beforeEach(() => {
  vi.spyOn(HTMLElement.prototype, 'getBoundingClientRect').mockImplementation(
    function (this: HTMLElement) {
      return new DOMRect(
        0,
        0,
        this.dataset.slot === 'slider-thumb' ? 28 : 256,
        28
      )
    }
  )
})
afterEach(() => vi.restoreAllMocks())

const EFFORTS = ['none', 'low', 'medium', 'high', 'xhigh', 'max']

function EffortControl() {
  const [value, setValue] =
    useState<PlaygroundConfig['reasoning_effort']>('medium')
  return <PlaygroundEffortSelector value={value} onChange={setValue} />
}

test('keyboard steps through all six levels and reset restores the default', async () => {
  const user = userEvent.setup()
  render(<EffortControl />)
  const trigger = screen.getByRole('button', { name: 'Reasoning effort' })
  await user.click(trigger)
  expect(trigger).toHaveAttribute('aria-expanded', 'true')
  const slider = await screen.findByRole('slider', { name: 'Reasoning effort' })
  // Hidden copies of every level size the trigger; only the shown label counts.
  const shownLabel = () =>
    within(trigger).getByText(/./, { ignore: '[aria-hidden="true"]' })
  expect(shownLabel()).toHaveTextContent('medium')
  slider.focus()
  await user.keyboard('{Home}')
  for (const effort of EFFORTS) {
    expect(shownLabel()).toHaveTextContent(effort)
    expect(slider).toHaveAttribute('aria-valuetext', effort)
    await user.keyboard('{ArrowRight}')
  }
  await user.click(screen.getByRole('button', { name: 'Reset to medium' }))
  expect(shownLabel()).toHaveTextContent('medium')
  expect(slider).toHaveValue('2')
  expect(screen.getByRole('button', { name: 'Reset to medium' })).toBeDisabled()
})

test('keyboard opens the popover and Escape restores trigger focus', async () => {
  const user = userEvent.setup()
  render(<EffortControl />)
  const trigger = screen.getByRole('button', { name: 'Reasoning effort' })
  trigger.focus()
  await user.keyboard('{Enter}')
  expect(
    await screen.findByRole('slider', { name: 'Reasoning effort' })
  ).toBeInTheDocument()
  await user.keyboard('{Escape}')
  await waitFor(() => expect(trigger).toHaveFocus())
  expect(trigger).toHaveAttribute('aria-expanded', 'false')
})

test('disabled control cannot open or change the selection', async () => {
  const user = userEvent.setup()
  const onChange = vi.fn()
  render(<PlaygroundEffortSelector value='high' disabled onChange={onChange} />)
  const trigger = screen.getByRole('button', { name: 'Reasoning effort' })
  expect(trigger).toBeDisabled()
  await user.click(trigger)
  expect(screen.queryByRole('slider')).not.toBeInTheDocument()
  expect(onChange).not.toHaveBeenCalled()
})

test('trigger reserves the width of every level so the centered popover stays put', () => {
  render(<PlaygroundEffortSelector value='low' onChange={vi.fn()} />)
  const trigger = screen.getByRole('button', { name: 'Reasoning effort' })

  const sizers = trigger.querySelectorAll('[aria-hidden="true"].invisible')

  expect([...sizers].map((sizer) => sizer.textContent)).toEqual(EFFORTS)
})

test('thumb glides between levels only after the user changes the level', async () => {
  const user = userEvent.setup()
  render(<EffortControl />)
  const trigger = screen.getByRole('button', { name: 'Reasoning effort' })
  const sliderRoot = async () =>
    (await screen.findByRole('slider', { name: 'Reasoning effort' })).closest(
      '[data-slot="slider"]'
    )

  await user.click(trigger)
  expect(await sliderRoot()).not.toHaveAttribute('data-animate')

  ;(await screen.findByRole('slider', { name: 'Reasoning effort' })).focus()
  await user.keyboard('{ArrowRight}')
  expect(await sliderRoot()).toHaveAttribute('data-animate')

  await user.keyboard('{Escape}')
  await waitFor(() => expect(trigger).toHaveAttribute('aria-expanded', 'false'))
  await user.click(trigger)
  expect(await sliderRoot()).not.toHaveAttribute('data-animate')
})
