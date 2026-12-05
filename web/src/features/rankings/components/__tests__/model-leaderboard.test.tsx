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
import type { ReactNode } from 'react'
import { afterEach, describe, expect, it, vi } from 'vitest'

import type { ModelRanking } from '../../types'
import { ModelLeaderboard } from '../model-leaderboard'

vi.mock('@tanstack/react-router', () => ({
  Link: (props: { children?: ReactNode }) => <a href='#'>{props.children}</a>,
}))

vi.mock('@/lib/lobe-icon', () => ({ getLobeIcon: () => null }))

afterEach(cleanup)

function buildRow(overrides: Partial<ModelRanking>): ModelRanking {
  return {
    rank: 1,
    previous_rank: 1,
    model_name: 'gpt-6.2-sol',
    vendor: 'OpenAI',
    category: 'all',
    total_tokens: 48_200_000_000,
    share: 0.4,
    growth_pct: 12.4,
    ...overrides,
  }
}

const rows = [
  buildRow({ rank: 1, previous_rank: 3, model_name: 'leader', share: 0.4 }),
  buildRow({ rank: 2, previous_rank: 1, model_name: 'second', share: 0.2 }),
  buildRow({ rank: 3, previous_rank: 3, model_name: 'steady', share: 0.01 }),
  buildRow({
    rank: 4,
    previous_rank: undefined,
    model_name: 'newcomer',
    share: 0,
  }),
]

function getRow(modelName: string): HTMLElement {
  const row = screen.getByText(modelName).closest('li')
  if (!row) throw new Error(`no row for ${modelName}`)
  return row
}

function barWidth(modelName: string): string | undefined {
  return getRow(modelName).querySelector<HTMLElement>(
    '[data-slot=share-bar-fill]'
  )?.style.width
}

describe('ModelLeaderboard', () => {
  it('draws every share bar against the leader so the leader fills the track', () => {
    render(<ModelLeaderboard rows={rows} />)

    expect(barWidth('leader')).toBe('100%')
    expect(barWidth('second')).toBe('50%')
    expect(barWidth('steady')).toBe('2.5%')
    expect(barWidth('newcomer')).toBe('0%')
  })

  it('gives a charted model its series colour and leaves the others neutral', () => {
    render(
      <ModelLeaderboard rows={rows} seriesColours={{ leader: '#2a78d6' }} />
    )

    const charted = getRow('leader').querySelector<HTMLElement>(
      '[data-slot=share-bar-fill]'
    )
    const other = getRow('second').querySelector<HTMLElement>(
      '[data-slot=share-bar-fill]'
    )
    expect(charted?.style.backgroundColor).toBe('rgb(42, 120, 214)')
    expect(other?.style.backgroundColor).toBe('')
  })

  it('says how each model moved against the previous period', () => {
    render(<ModelLeaderboard rows={rows} />)

    expect(within(getRow('leader')).getByText('Rank up 2')).toBeInTheDocument()
    expect(
      within(getRow('second')).getByText('Rank down 1')
    ).toBeInTheDocument()
    expect(
      within(getRow('steady')).getByText('Rank unchanged')
    ).toBeInTheDocument()
    expect(within(getRow('newcomer')).getByText('New entry')).toBeVisible()
  })

  it('shows the vendor name as written, share, tokens and growth of a row', () => {
    render(<ModelLeaderboard rows={rows} />)

    const row = getRow('leader')
    expect(within(row).getByText('OpenAI')).toBeVisible()
    expect(within(row).getByText('40.0%')).toBeInTheDocument()
    expect(within(row).getByText('48.2B')).toBeVisible()
    expect(within(row).getByText('↑12.4%')).toBeVisible()
  })

  it('renders nothing without rows', () => {
    const { container } = render(<ModelLeaderboard rows={[]} />)

    expect(container).toBeEmptyDOMElement()
  })
})
