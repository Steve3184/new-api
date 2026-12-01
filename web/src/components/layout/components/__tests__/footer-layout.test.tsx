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
import { render, screen, within } from '@testing-library/react'
import { afterEach, describe, expect, it, vi } from 'vitest'

import { Footer } from '../footer'

const state = vi.hoisted(() => ({
  legalPages: true,
}))

vi.mock('@tanstack/react-router', () => ({
  Link: (props: {
    children?: React.ReactNode
    to: string
    className?: string
  }) => (
    <a href={props.to} className={props.className}>
      {props.children}
    </a>
  ),
}))

vi.mock('@/hooks/use-status', () => ({
  useStatus: () => ({
    status: {
      user_agreement_enabled: state.legalPages,
      privacy_policy_enabled: state.legalPages,
    },
  }),
}))

vi.mock('@/hooks/use-system-config', () => ({
  useSystemConfig: () => ({
    systemName: 'Acme Gateway',
    logo: '',
    footerHtml: '<p>Operated by Acme</p>',
    demoSiteEnabled: false,
  }),
}))

/** The framed row that holds the operator's own footer text. */
function customFooterBox() {
  return screen.getByText('Operated by Acme').closest('.custom-footer')
    ?.parentElement as HTMLElement
}

afterEach(() => {
  state.legalPages = true
})

describe('footer with a custom footer text', () => {
  it('keeps the project attribution and its link to the project', () => {
    render(<Footer />)

    const project = screen.getByRole('link', { name: 'New API' })
    expect(project).toHaveAttribute(
      'href',
      'https://github.com/QuantumNous/new-api'
    )
    expect(project.parentElement).toHaveTextContent(
      `© ${new Date().getFullYear()} New API.`
    )
  })

  it('places the project attribution under the box instead of inside it', () => {
    render(<Footer />)

    const box = customFooterBox()
    const project = screen.getByRole('link', { name: 'New API' })
    expect(box).not.toContainElement(project)
    expect(
      box.compareDocumentPosition(project) & Node.DOCUMENT_POSITION_FOLLOWING
    ).toBeTruthy()
  })

  it('leaves the legal links inside the box', () => {
    render(<Footer />)

    const box = within(customFooterBox())
    expect(box.getByRole('link', { name: 'User Agreement' })).toBeVisible()
    expect(box.getByRole('link', { name: 'Privacy Policy' })).toBeVisible()
  })

  it('leaves nothing beside the custom text when no legal page is published', () => {
    state.legalPages = false
    render(<Footer />)

    expect(
      within(customFooterBox()).queryByRole('link')
    ).not.toBeInTheDocument()
    expect(screen.getByRole('link', { name: 'New API' })).toBeVisible()
  })
})
