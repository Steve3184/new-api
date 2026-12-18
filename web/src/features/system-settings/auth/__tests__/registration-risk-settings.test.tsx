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
import { fireEvent, render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { createInstance, type i18n } from 'i18next'
import { useState } from 'react'
import { I18nextProvider } from 'react-i18next'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

import { api } from '@/lib/api'

import { SettingsPageProvider } from '../../components/settings-page-context'
import type { UpdateOptionRequest } from '../../types'
import {
  RegistrationRiskSection,
  type RegistrationRiskFormValues,
} from '../registration-risk-section'

// The server returns "***" for a configured AbuseIPDB key or IP2Location token.
const defaults: RegistrationRiskFormValues = {
  mode: 'observe',
  reward_threshold: 50,
  block_threshold: 0,
  abuseipdb_api_key: '***',
  asn_mmdb_path: '/data/asn.mmdb',
  ip2location_download_secret: '***',
  ip2location_update_days: 7,
  hosting_asns: 'AS16509 # Amazon AWS',
  weights: '',
  ip_window_hours: 168,
  subnet_max: 3,
  global_hourly_max: 0,
  inviter_window_hours: 168,
  inviter_risky_invitees: 3,
}

const ip2location = {
  configured: true,
  path: '/data/ip2location/IP2LOCATION-LITE-ASN.MMDB',
  file_time: 0,
  last_attempt: 0,
  last_success: 0,
  last_error: '',
  updating: false,
}

let status = {
  ip2location,
  asn_database: {
    path: '/data/asn.mmdb',
    loaded: true,
    database_type: 'IP2LOCATION-LITE-ASN',
    build_time: 1765000000,
    error: '',
  },
  abuseipdb: {
    configured: true,
    remaining: 812,
    blocked_until: 0,
    last_error: '',
  },
  default_weights: { ip_hosting: 40, ip_tor: 60 },
}

let testI18n: i18n

function Fixture() {
  const [container, setContainer] = useState<HTMLDivElement | null>(null)
  const [client] = useState(
    () =>
      new QueryClient({
        defaultOptions: {
          queries: { retry: false },
          mutations: { retry: false },
        },
      })
  )
  return (
    <I18nextProvider i18n={testI18n}>
      <QueryClientProvider client={client}>
        <div ref={setContainer} />
        <SettingsPageProvider actionsContainer={container}>
          <RegistrationRiskSection defaultValues={defaults} />
        </SettingsPageProvider>
      </QueryClientProvider>
    </I18nextProvider>
  )
}

function mockStatus() {
  vi.spyOn(api, 'get').mockResolvedValue({
    data: { success: true, message: '', data: status },
  })
}

beforeEach(async () => {
  status = { ...status, ip2location }
  testI18n = createInstance()
  await testI18n.init({
    lng: 'en',
    resources: { en: { translation: {} } },
    interpolation: { escapeValue: false },
  })
  mockStatus()
})

afterEach(() => {
  vi.restoreAllMocks()
})

describe('Registration risk settings', () => {
  it('saves only the changed keys, the mode last, and never re-sends the masked AbuseIPDB key', async () => {
    const put = vi
      .spyOn(api, 'put')
      .mockResolvedValue({ data: { success: true, message: '' } })
    const user = userEvent.setup()
    render(<Fixture />)

    fireEvent.change(
      screen.getByRole('spinbutton', { name: 'Bonus withholding threshold' }),
      { target: { value: '70' } }
    )
    await user.click(
      screen.getByRole('combobox', { name: 'Risk control mode' })
    )
    await user.click(screen.getByRole('option', { name: 'Enforce' }))
    await user.click(screen.getByRole('button', { name: 'Save Changes' }))

    await waitFor(() => expect(put).toHaveBeenCalledTimes(2))
    expect(
      put.mock.calls.map(([, body]) => body as UpdateOptionRequest)
    ).toEqual([
      { key: 'registration_risk.reward_threshold', value: '70' },
      { key: 'registration_risk.mode', value: 'enforce' },
    ])
  })

  it('updates the IP2Location database on demand and shows the download time', async () => {
    const post = vi.spyOn(api, 'post').mockResolvedValue({
      data: {
        success: true,
        message: '',
        data: {
          ...status,
          ip2location: { ...ip2location, file_time: 1765000000 },
        },
      },
    })
    const user = userEvent.setup()
    render(<Fixture />)

    await user.click(await screen.findByRole('button', { name: 'Update now' }))

    expect(post).toHaveBeenCalledWith(
      '/api/option/registration_risk/asn_update'
    )
    expect(await screen.findByText(/^Downloaded at /)).toBeVisible()
  })

  it('shows the recorded error after a failed IP2Location update', async () => {
    const failed = {
      ...status,
      ip2location: { ...ip2location, last_error: 'NO PERMISSION' },
    }
    vi.spyOn(api, 'get')
      .mockResolvedValueOnce({
        data: { success: true, message: '', data: status },
      })
      .mockResolvedValue({ data: { success: true, message: '', data: failed } })
    vi.spyOn(api, 'post').mockResolvedValue({
      data: { success: false, message: 'IP2Location update failed' },
    })
    const user = userEvent.setup()
    render(<Fixture />)
    await user.click(await screen.findByRole('button', { name: 'Update now' }))

    expect(await screen.findByText('NO PERMISSION')).toBeVisible()
  })

  it('disables the IP2Location update until a token is saved', async () => {
    status = { ...status, ip2location: { ...ip2location, configured: false } }
    mockStatus()
    render(<Fixture />)

    expect(
      await screen.findByRole('button', { name: 'Update now' })
    ).toBeDisabled()
  })

  it('sends a newly typed AbuseIPDB key', async () => {
    const put = vi
      .spyOn(api, 'put')
      .mockResolvedValue({ data: { success: true, message: '' } })
    const user = userEvent.setup()
    render(<Fixture />)

    const key = screen.getByLabelText('AbuseIPDB API key')
    expect(key).toHaveValue('')
    await user.type(key, 'new-abuse-key')
    await user.click(screen.getByRole('button', { name: 'Save Changes' }))

    await waitFor(() => expect(put).toHaveBeenCalledTimes(1))
    expect(
      put.mock.calls.map(([, body]) => body as UpdateOptionRequest)
    ).toEqual([
      { key: 'registration_risk.abuseipdb_api_key', value: 'new-abuse-key' },
    ])
  })

  it('rejects weights that are not a JSON object of points without saving', async () => {
    const put = vi.spyOn(api, 'put')
    const user = userEvent.setup()
    render(<Fixture />)

    fireEvent.change(screen.getByLabelText('Signal weights'), {
      target: { value: '{"ip_hosting": 120}' },
    })
    await user.click(screen.getByRole('button', { name: 'Save Changes' }))

    expect(
      await screen.findByText(
        'Risk weights must be a JSON object of signal names to points'
      )
    ).toBeVisible()
    expect(put).not.toHaveBeenCalled()
  })

  it('shows the default weights as the placeholder and the scored signals of a tested IP', async () => {
    const post = vi.spyOn(api, 'post').mockResolvedValue({
      data: {
        success: true,
        message: '',
        data: {
          risk: {
            id: 0,
            user_id: 0,
            inviter_id: 0,
            method: 'preview',
            ip: '203.0.113.7',
            subnet: '203.0.113.0/24',
            asn: 16509,
            as_name: 'Amazon.com, Inc.',
            usage_type: 'Data Center/Web Hosting/Transit',
            abuse_score: 12,
            user_agent: '',
            score: 45,
            decision: 'granted',
            mode: 'observe',
            created_at: 1765000000,
          },
          signals: [
            {
              code: 'ip_hosting',
              points: 40,
              detail: 'AS16509 Amazon',
            },
            { code: 'ip_abuse', points: 5 },
          ],
        },
      },
    })
    const user = userEvent.setup()
    render(<Fixture />)

    await waitFor(() =>
      expect(screen.getByLabelText('Signal weights')).toHaveAttribute(
        'placeholder',
        JSON.stringify(status.default_weights, null, 2)
      )
    )
    await user.type(
      screen.getByRole('textbox', { name: 'IP address' }),
      '203.0.113.7'
    )
    await user.click(screen.getByRole('button', { name: 'Test IP' }))

    await waitFor(() =>
      expect(post).toHaveBeenCalledWith('/api/option/registration_risk/test', {
        ip: '203.0.113.7',
      })
    )
    expect(
      await screen.findByText('Hosting or data center network')
    ).toBeVisible()
    expect(screen.getByText('+40')).toBeVisible()
    expect(screen.getByText('AS16509 Amazon')).toBeVisible()
    expect(screen.getByText('Reported for abuse (AbuseIPDB)')).toBeVisible()
  })
})
