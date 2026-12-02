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
import { act, fireEvent, render } from '@testing-library/react'
import { afterEach, describe, expect, test, vi } from 'vitest'

import { AuthLineDiagram } from '../components/auth-line-diagram'

const state = vi.hoisted(() => ({ reducedMotion: true }))

// The visitor's motion preference is the boundary; it is set per test.
vi.mock('motion/react', () => ({
  useReducedMotion: () => state.reducedMotion,
}))

/** Lets the request reach the endpoint, which is when the lines set off. */
async function requestArrives() {
  await act(async () => {
    await vi.advanceTimersByTimeAsync(1000)
  })
}

function renderDiagram() {
  vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] })
  const view = render(<AuthLineDiagram />)
  /** The rows of the diagram, one per line, in the order the lines turn. */
  const rows = () => [...view.container.querySelectorAll('li[data-shown]')]
  return { ...view, rows }
}

afterEach(() => {
  vi.useRealTimers()
  state.reducedMotion = true
})

describe('auth line diagram', () => {
  test('holds the lines back until the request has reached the endpoint when motion is allowed', async () => {
    state.reducedMotion = false
    const view = renderDiagram()

    expect(view.rows()).toHaveLength(0)

    await requestArrives()
    expect(view.rows()).toHaveLength(6)
  })

  test('opens a row only once its own line has turned into it when motion is allowed', async () => {
    state.reducedMotion = false
    const view = renderDiagram()
    await requestArrives()
    const [first, second] = view.rows()
    expect(first).toHaveAttribute('data-shown', 'false')

    // jsdom runs no CSS animations, so the turn the stylesheet draws last is
    // told it has finished. Without an AnimationEvent in the environment
    // React listens for the prefixed event instead.
    const turn = first.querySelector('.p3-bend')
    if (!turn) throw new Error('the row has no turn')
    const arrival =
      'AnimationEvent' in window ? 'animationend' : 'webkitAnimationEnd'
    fireEvent(turn, new Event(arrival, { bubbles: true }))

    expect(first).toHaveAttribute('data-shown', 'true')
    expect(second).toHaveAttribute('data-shown', 'false')
  })

  test('shows every row at once when the visitor prefers reduced motion', async () => {
    const view = renderDiagram()
    await requestArrives()

    const rows = view.rows()
    expect(rows).toHaveLength(6)
    for (const row of rows) {
      expect(row).toHaveAttribute('data-shown', 'true')
    }
  })

  test('draws with plain elements, without a canvas or animation frames, when motion is allowed', async () => {
    state.reducedMotion = false
    const animationFrame = vi.spyOn(window, 'requestAnimationFrame')
    const view = renderDiagram()
    await requestArrives()

    expect(view.container.querySelector('canvas')).toBeNull()
    expect(animationFrame).not.toHaveBeenCalled()
  })
})
