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
import { fireEvent, render, screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import type { ReactNode } from 'react'
import { describe, expect, it, vi } from 'vitest'

import { AgentSetup } from '../preset-three/agent-setup'

vi.mock('@tanstack/react-router', () => ({
  Link: (props: { children?: ReactNode; to: string; className?: string }) => (
    <a href={props.to} className={props.className}>
      {props.children}
    </a>
  ),
}))

vi.mock('@/lib/lobe-icon', () => ({
  getLobeIcon: () => null,
}))

// jsdom has no IntersectionObserver; the section counts as in view.
vi.mock('motion/react', () => ({
  useInView: () => true,
}))

function renderAgents(isAuthenticated = false) {
  return render(
    <AgentSetup
      origin='https://api.example.com'
      isAuthenticated={isAuthenticated}
    />
  )
}

/** The guide of the agent on show. */
function guide() {
  return within(screen.getByRole('tabpanel'))
}

/**
 * jsdom runs no CSS animations, so the line that carries the tour to the
 * next stop is told it has arrived. Without an AnimationEvent in the
 * environment React listens for the prefixed event instead.
 */
function finishTourLeg(container: HTMLElement) {
  const line = container.querySelector('.p3-tour')
  if (!line) throw new Error('the tour is not running')
  const arrival =
    'AnimationEvent' in window ? 'animationend' : 'webkitAnimationEnd'
  fireEvent(line, new Event(arrival, { bubbles: true }))
}

describe('supported agents on homepage preset three', () => {
  it('lists the supported agents and opens on the first one', () => {
    renderAgents()

    const agents = within(
      screen.getByRole('tablist', { name: 'Supported agents' })
    ).getAllByRole('tab')
    expect(agents.map((agent) => agent.textContent)).toEqual([
      'Claude Code',
      'Codex',
      'Gemini CLI',
      'OpenCode',
      'Cursor',
      'Cline',
      'Roo Code',
      'Kilo Code',
    ])
    expect(agents[0]).toHaveAttribute('aria-selected', 'true')
  })

  it('points Claude Code at the bare gateway address', () => {
    renderAgents()

    expect(guide().getByText('~/.claude/settings.json')).toBeInTheDocument()
    const settings = guide().getByText(/ANTHROPIC_BASE_URL/)
    expect(settings).toHaveTextContent(
      '"ANTHROPIC_BASE_URL": "https://api.example.com/"'
    )
    expect(settings).not.toHaveTextContent('/v1')
  })

  it('points Codex at the OpenAI path once the visitor picks it', async () => {
    const user = userEvent.setup()
    renderAgents()

    await user.click(screen.getByRole('tab', { name: 'Codex' }))

    expect(screen.getByRole('tab', { name: 'Codex' })).toHaveAttribute(
      'aria-selected',
      'true'
    )
    expect(guide().getByText(/base_url/)).toHaveTextContent(
      'base_url = "https://api.example.com/v1"'
    )
    expect(guide().getByText('~/.codex/auth.json')).toBeInTheDocument()
  })

  it('copies the gateway address from an agent that is set up in its own settings', async () => {
    // user-event installs a clipboard the test can read back.
    const user = userEvent.setup()
    renderAgents()

    await user.click(screen.getByRole('tab', { name: 'Cline' }))
    expect(guide().getByText('OpenAI Compatible')).toBeInTheDocument()
    await user.click(guide().getByRole('button', { name: 'Copy to clipboard' }))

    expect(await navigator.clipboard.readText()).toBe(
      'https://api.example.com/v1'
    )
  })

  it('moves on to the next agent each time the tour line reaches its stop', () => {
    const { container } = renderAgents()

    finishTourLeg(container)
    expect(screen.getByRole('tab', { name: 'Codex' })).toHaveAttribute(
      'aria-selected',
      'true'
    )
    expect(guide().getByText('~/.codex/config.toml')).toBeInTheDocument()

    finishTourLeg(container)
    expect(screen.getByRole('tab', { name: 'Gemini CLI' })).toHaveAttribute(
      'aria-selected',
      'true'
    )
  })

  it('returns to the first agent after the last stop of the tour', () => {
    const { container } = renderAgents()

    for (let leg = 0; leg < 7; leg++) finishTourLeg(container)
    expect(screen.getByRole('tab', { name: 'Kilo Code' })).toHaveAttribute(
      'aria-selected',
      'true'
    )

    finishTourLeg(container)
    expect(screen.getByRole('tab', { name: 'Claude Code' })).toHaveAttribute(
      'aria-selected',
      'true'
    )
  })

  it('ends the tour for good once the visitor picks an agent', async () => {
    const user = userEvent.setup()
    const { container } = renderAgents()

    await user.click(screen.getByRole('tab', { name: 'Cursor' }))

    expect(container.querySelector('.p3-tour')).not.toBeInTheDocument()
    expect(screen.getByRole('tab', { name: 'Cursor' })).toHaveAttribute(
      'aria-selected',
      'true'
    )
  })

  it('ends the tour when the visitor reaches into the guide on show', async () => {
    const user = userEvent.setup()
    const { container } = renderAgents()

    await user.click(guide().getByRole('button', { name: 'Copy to clipboard' }))

    expect(container.querySelector('.p3-tour')).not.toBeInTheDocument()
    expect(screen.getByRole('tab', { name: 'Claude Code' })).toHaveAttribute(
      'aria-selected',
      'true'
    )
  })

  it('sends visitors without an account to sign up for a key', () => {
    renderAgents()

    expect(
      guide().getByRole('link', { name: 'Create an API key' })
    ).toHaveAttribute('href', '/sign-up')
  })

  it('sends signed-in visitors to their API keys', () => {
    renderAgents(true)

    expect(
      guide().getByRole('link', { name: 'Create an API key' })
    ).toHaveAttribute('href', '/keys')
  })
})
