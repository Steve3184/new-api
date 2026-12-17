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
*/
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import type { ReactNode } from 'react'
import { afterEach, describe, expect, test, vi } from 'vitest'

import { estimateNowPaymentsPayAmount } from '../../../api'
import { NowPaymentsCurrencyDialog } from '../nowpayments-currency-dialog'

vi.mock('../../../api', async (importOriginal) => ({
  ...(await importOriginal<typeof import('../../../api')>()),
  estimateNowPaymentsPayAmount: vi.fn(),
}))

function renderWithQuery(ui: ReactNode) {
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  })
  return render(<QueryClientProvider client={client}>{ui}</QueryClientProvider>)
}

afterEach(() => {
  vi.mocked(estimateNowPaymentsPayAmount).mockReset()
})

describe('NOWPayments currency dialog', () => {
  test('lets users choose USDT on BSC before starting payment', async () => {
    const user = userEvent.setup()
    const onSelectedCurrencyChange = vi.fn()
    const onConfirm = vi.fn()

    renderWithQuery(
      <NowPaymentsCurrencyDialog
        open
        onOpenChange={vi.fn()}
        currencies={['btc', 'usdtbsc']}
        selectedCurrency='btc'
        onSelectedCurrencyChange={onSelectedCurrencyChange}
        onConfirm={onConfirm}
      />
    )

    const usdtOption = screen.getByRole('button', {
      name: /USDT \(BSC\)/i,
    })
    expect(usdtOption).toHaveAttribute('aria-pressed', 'false')

    await user.click(usdtOption)
    expect(onSelectedCurrencyChange).toHaveBeenCalledWith('usdtbsc')

    await user.click(screen.getByRole('button', { name: 'Pay' }))
    expect(onConfirm).toHaveBeenCalledOnce()
    expect(screen.queryByRole('combobox')).not.toBeInTheDocument()
  })

  test('quotes the USD price in the selected coin at the bottom left', async () => {
    vi.mocked(estimateNowPaymentsPayAmount).mockResolvedValue({
      success: true,
      data: { pay_amount: '0.00012345', pay_currency: 'btc' },
    })

    renderWithQuery(
      <NowPaymentsCurrencyDialog
        open
        onOpenChange={vi.fn()}
        currencies={['btc', 'usdtbsc']}
        selectedCurrency='btc'
        onSelectedCurrencyChange={vi.fn()}
        onConfirm={vi.fn()}
        priceAmount='12.5'
      />
    )

    expect(await screen.findByText('≈ 0.00012345 BTC')).toBeVisible()
    expect(screen.getByText('12.5 USD')).toBeVisible()
    expect(estimateNowPaymentsPayAmount).toHaveBeenCalledWith('12.5', 'btc')
  })

  test('keeps the USD price when the coin estimate fails', async () => {
    vi.mocked(estimateNowPaymentsPayAmount).mockResolvedValue({
      success: false,
      message: 'NOWPayments estimate is unavailable',
    })

    renderWithQuery(
      <NowPaymentsCurrencyDialog
        open
        onOpenChange={vi.fn()}
        currencies={['btc']}
        selectedCurrency='btc'
        onSelectedCurrencyChange={vi.fn()}
        onConfirm={vi.fn()}
        priceAmount='12.5'
      />
    )

    expect(await screen.findByText('Estimate unavailable')).toBeVisible()
    expect(screen.getByText('12.5 USD')).toBeVisible()
  })
})
