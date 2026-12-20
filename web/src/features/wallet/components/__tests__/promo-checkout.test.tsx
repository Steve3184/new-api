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
import { createInstance } from 'i18next'
import { I18nextProvider, initReactI18next } from 'react-i18next'
import { beforeEach, describe, expect, it, vi } from 'vitest'

import en from '@/i18n/locales/en.json'

import type { PromoCodeState } from '../../hooks/use-promo-code'
import type { PromoQuote } from '../../types'
import { PromoCodeField } from '../promo-code-field'
import { RechargeFormCard } from '../recharge-form-card'

const i18n = createInstance()

beforeEach(async () => {
  await i18n.use(initReactI18next).init({
    lng: 'en',
    fallbackLng: false,
    nsSeparator: false,
    resources: { en },
    interpolation: { escapeValue: false },
  })
})

function quote(overrides: Partial<PromoQuote> = {}): PromoQuote {
  return {
    code: 'SPRING10',
    name: '',
    mode: 'discount',
    value_type: 'percent',
    percent: 10,
    fixed_quota: 0,
    max_quota: 0,
    min_order_quota: 0,
    stack_with_amount_discount: false,
    applied: true,
    amount_discount_dropped: false,
    order_value_quota: 50_000_000,
    discount_quota: 5_000_000,
    estimated_bonus_quota: 0,
    method_supported: true,
    unsupported_methods: ['stripe', 'creem'],
    original_amount: '100.00',
    payable_amount: '90.00',
    currency: 'CNY',
    ...overrides,
  }
}

function promoState(overrides: Partial<PromoCodeState> = {}): PromoCodeState {
  return {
    input: '',
    setInput: vi.fn(),
    appliedCode: null,
    quote: null,
    error: null,
    quoting: false,
    apply: vi.fn(async () => {}),
    remove: vi.fn(),
    quoteFor: vi.fn(async () => null),
    ...overrides,
  }
}

function renderField(promo: PromoCodeState) {
  return render(
    <I18nextProvider i18n={i18n}>
      <PromoCodeField id='promo' promo={promo} />
    </I18nextProvider>
  )
}

describe('PromoCodeField', () => {
  it('applies the typed code when Apply is pressed or Enter is typed', () => {
    const promo = promoState({ input: 'spring10' })
    renderField(promo)
    fireEvent.click(screen.getByRole('button', { name: 'Apply' }))
    fireEvent.keyDown(screen.getByLabelText('Promo code'), { key: 'Enter' })
    expect(promo.apply).toHaveBeenCalledTimes(2)
  })

  it('keeps Apply disabled while the field is empty', () => {
    renderField(promoState())
    expect(screen.getByRole('button', { name: 'Apply' })).toBeDisabled()
  })

  it('marks the field invalid and announces a refused code', () => {
    renderField(promoState({ input: 'NOPE', error: 'Promo code not found' }))
    expect(screen.getByRole('alert')).toHaveTextContent('Promo code not found')
    expect(screen.getByLabelText('Promo code')).toHaveAttribute(
      'aria-invalid',
      'true'
    )
  })

  it('summarizes an applied discount code and removes it on request', () => {
    const promo = promoState({ appliedCode: 'SPRING10', quote: quote() })
    renderField(promo)
    const applied = screen.getByTestId('promo-code-applied')
    expect(applied).toHaveTextContent('SPRING10')
    expect(applied).toHaveTextContent('10% off')
    expect(applied).toHaveTextContent(/Saves .* on this order/)
    fireEvent.click(screen.getByRole('button', { name: 'Remove promo code' }))
    expect(promo.remove).toHaveBeenCalled()
  })

  it('describes a bonus code as extra balance', () => {
    renderField(
      promoState({
        appliedCode: 'PLUS10',
        quote: quote({
          code: 'PLUS10',
          mode: 'bonus',
          discount_quota: 0,
          estimated_bonus_quota: 5_000_000,
          payable_amount: '100.00',
        }),
      })
    )
    expect(screen.getByTestId('promo-code-applied')).toHaveTextContent(
      /10% bonus.*Adds .* to your balance/
    )
  })

  it('explains when the selected method cannot take the code', () => {
    renderField(
      promoState({
        appliedCode: 'SPRING10',
        quote: quote({ method_supported: false }),
      })
    )
    expect(
      screen.getByText('Not available with the selected payment method')
    ).toBeVisible()
    expect(screen.queryByText(/Saves/)).toBeNull()
  })
})

function renderCard(promoQuote: PromoQuote | null) {
  return render(
    <I18nextProvider i18n={i18n}>
      <RechargeFormCard
        topupInfo={{
          enable_online_topup: true,
          enable_stripe_topup: true,
          pay_methods: [
            { name: 'Alipay', type: 'alipay' },
            { name: 'Stripe', type: 'stripe' },
          ],
          min_topup: 1,
          stripe_min_topup: 1,
          amount_options: [],
          discount: {},
        }}
        presetAmounts={[]}
        selectedPreset={null}
        topupAmount={100}
        paymentAmount={100}
        calculating={false}
        paymentLoading={null}
        redemptionCode=''
        redeeming={false}
        onSelectPreset={vi.fn()}
        onTopupAmountChange={vi.fn()}
        onPaymentMethodSelect={vi.fn()}
        onRedemptionCodeChange={vi.fn()}
        onRedeem={vi.fn()}
        promoQuote={promoQuote}
      />
    </I18nextProvider>
  )
}

describe('RechargeFormCard with a promo code', () => {
  it('strikes out the price without the discount and shows the discounted one', () => {
    renderCard(quote())
    expect(screen.getByTestId('promo-original-amount')).toHaveTextContent('100')
    expect(screen.getByText('90')).toBeVisible()
  })

  it('shows the bonus next to the unchanged price in bonus mode', () => {
    renderCard(
      quote({
        mode: 'bonus',
        discount_quota: 0,
        estimated_bonus_quota: 5_000_000,
        payable_amount: '100.00',
      })
    )
    expect(screen.queryByTestId('promo-original-amount')).toBeNull()
    expect(screen.getByText(/Credited .* \+ bonus/)).toBeVisible()
  })

  it('labels methods that cannot take a discount code', () => {
    renderCard(quote())
    const stripe = screen.getByRole('button', { name: /Stripe/ })
    expect(within(stripe).getByText('Promo code not supported')).toBeVisible()
    const alipay = screen.getByRole('button', { name: /Alipay/ })
    expect(within(alipay).queryByText('Promo code not supported')).toBeNull()
  })

  it('leaves every method unmarked for a bonus code', () => {
    renderCard(quote({ mode: 'bonus', unsupported_methods: [] }))
    expect(screen.queryByText('Promo code not supported')).toBeNull()
  })
})
