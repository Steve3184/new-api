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
import i18next from 'i18next'
import { useCallback, useEffect, useRef, useState } from 'react'

import { useDebounce } from '@/hooks/use-debounce'
import {
  getServerErrorMessage,
  getServerMessage,
} from '@/lib/server-error-message'

import { isApiSuccess, quotePromoCode } from '../api'
import type { PromoCheckoutContext, PromoQuote } from '../types'

/** Delay before an applied code is checked again after the order changes. */
const PROMO_REQUOTE_DELAY_MS = 300

export interface PromoCodeState {
  /** Text in the promo code field. */
  input: string
  setInput: (value: string) => void
  /** The code the user applied, while it stays applied. */
  appliedCode: string | null
  /** The latest quote of the applied code for the current order. */
  quote: PromoQuote | null
  /** Why the code was refused, translated. */
  error: string | null
  quoting: boolean
  apply: () => Promise<void>
  remove: () => void
  /** Quote the applied code for another order, e.g. a chosen method. */
  quoteFor: (context: PromoCheckoutContext) => Promise<PromoQuote | null>
}

/**
 * Applies a promo code to a checkout and keeps its quote in step with the
 * order. A change of amount or payment method re-quotes the code after a
 * short pause; a response that arrives after a newer request is ignored.
 */
export function usePromoCode(
  context: PromoCheckoutContext | null,
  initialCode = ''
): PromoCodeState {
  const [input, setInput] = useState(initialCode)
  const [appliedCode, setAppliedCode] = useState<string | null>(null)
  const [quote, setQuote] = useState<PromoQuote | null>(null)
  const [error, setError] = useState<string | null>(null)
  const [quoting, setQuoting] = useState(false)
  const requestId = useRef(0)
  const lastQuoted = useRef('')

  const runQuote = useCallback(
    async (code: string, order: PromoCheckoutContext) => {
      const id = ++requestId.current
      lastQuoted.current = `${code}|${JSON.stringify(order)}`
      setQuoting(true)
      try {
        const response = await quotePromoCode({ ...order, code })
        if (id !== requestId.current) return null
        if (!isApiSuccess(response) || !response.data) {
          setQuote(null)
          setError(
            getServerMessage(response) ??
              i18next.t('Failed to apply the promo code')
          )
          return null
        }
        setQuote(response.data)
        setError(null)
        return response.data
      } catch (requestError) {
        if (id !== requestId.current) return null
        setQuote(null)
        setError(
          getServerErrorMessage(
            requestError,
            i18next.t('Failed to apply the promo code')
          )
        )
        return null
      } finally {
        if (id === requestId.current) setQuoting(false)
      }
    },
    []
  )

  const apply = useCallback(async () => {
    const code = input.trim().toUpperCase()
    if (!code || !context) return
    const result = await runQuote(code, context)
    if (result) {
      setAppliedCode(result.code)
      setInput(result.code)
    }
  }, [context, input, runQuote])

  const remove = useCallback(() => {
    requestId.current++
    lastQuoted.current = ''
    setAppliedCode(null)
    setQuote(null)
    setError(null)
    setQuoting(false)
    setInput('')
  }, [])

  const quoteFor = useCallback(
    async (order: PromoCheckoutContext) => {
      if (!appliedCode) return null
      return runQuote(appliedCode, order)
    },
    [appliedCode, runQuote]
  )

  const contextKey = context ? JSON.stringify(context) : ''
  const debouncedKey = useDebounce(contextKey, PROMO_REQUOTE_DELAY_MS)
  useEffect(() => {
    if (!appliedCode || !debouncedKey) return
    if (lastQuoted.current === `${appliedCode}|${debouncedKey}`) return
    void runQuote(appliedCode, JSON.parse(debouncedKey) as PromoCheckoutContext)
  }, [appliedCode, debouncedKey, runQuote])

  return {
    input,
    setInput,
    appliedCode,
    quote,
    error,
    quoting,
    apply,
    remove,
    quoteFor,
  }
}
