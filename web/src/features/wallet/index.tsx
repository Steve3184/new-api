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
import { useNavigate } from '@tanstack/react-router'
import { useState, useEffect, useCallback, useMemo, useRef } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { Cap } from '@/components/cap'
import { Dialog } from '@/components/dialog'
import { HCaptcha } from '@/components/hcaptcha'
import { SectionPageLayout } from '@/components/layout'
import { Turnstile } from '@/components/turnstile'
import { Button } from '@/components/ui/button'
import {
  captchaProviderName,
  useCaptcha,
} from '@/features/auth/hooks/use-captcha'
import { useStatus } from '@/hooks/use-status'
import { useSystemConfig } from '@/hooks/use-system-config'
import { getSelf } from '@/lib/api'

import { AffiliateRewardsCard } from './components/affiliate-rewards-card'
import { CreemConfirmDialog } from './components/dialogs/creem-confirm-dialog'
import { MoneroPaymentDialog } from './components/dialogs/monero-payment-dialog'
import { NowPaymentsCurrencyDialog } from './components/dialogs/nowpayments-currency-dialog'
import { NowPaymentsPaymentDialog } from './components/dialogs/nowpayments-payment-dialog'
import { PaymentConfirmDialog } from './components/dialogs/payment-confirm-dialog'
import { TransferDialog } from './components/dialogs/transfer-dialog'
import { PromoCodeField } from './components/promo-code-field'
import { RechargeFormCard } from './components/recharge-form-card'
import { RedemptionPurchaseCard } from './components/redemption-purchase-card'
import { SubscriptionSection } from './components/subscription-section'
import { WalletStatsCard } from './components/wallet-stats-card'
import { DEFAULT_DISCOUNT_RATE, PAYMENT_TYPES } from './constants'
import {
  useTopupInfo,
  usePayment,
  useAffiliate,
  useRedemption,
  useCreemPayment,
  useWaffoPayment,
  useWaffoPancakePayment,
  useMoneroPayment,
  useNowPaymentsPayment,
} from './hooks'
import { usePromoCode } from './hooks/use-promo-code'
import {
  getDefaultPaymentType,
  getMinTopupAmount,
  getPaymentMethodMinTopup,
  getPaymentMethodKey,
  dispatchSelectedPayment,
} from './lib'
import {
  isPromoEffective,
  isPromoMethodSupported,
  readPromoCodeParam,
} from './lib/promo'
import type {
  UserWalletData,
  PaymentMethod,
  PresetAmount,
  CreemProduct,
  WaffoPayMethod,
  MoneroInvoice,
  NowPaymentsInvoice,
  PromoCheckoutContext,
  PromoQuote,
} from './types'

interface WalletProps {
  initialShowHistory?: boolean
}

export function Wallet(props: WalletProps) {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const [user, setUser] = useState<UserWalletData | null>(null)
  const [userLoading, setUserLoading] = useState(true)
  const [topupAmount, setTopupAmount] = useState(0)
  const [selectedPreset, setSelectedPreset] = useState<number | null>(null)
  const [selectedPaymentMethod, setSelectedPaymentMethod] =
    useState<PaymentMethod>()
  const [selectedWaffoMethodIndex, setSelectedWaffoMethodIndex] = useState<
    number | null
  >(null)
  const [paymentLoading, setPaymentLoading] = useState<string | null>(null)
  const [confirmDialogOpen, setConfirmDialogOpen] = useState(false)
  const [transferDialogOpen, setTransferDialogOpen] = useState(false)
  const [redemptionCode, setRedemptionCode] = useState('')
  const [redemptionCaptchaOpen, setRedemptionCaptchaOpen] = useState(false)
  const [redemptionCaptchaKey, setRedemptionCaptchaKey] = useState(0)
  const [creemDialogOpen, setCreemDialogOpen] = useState(false)
  const [selectedCreemProduct, setSelectedCreemProduct] =
    useState<CreemProduct | null>(null)
  const [moneroInvoice, setMoneroInvoice] = useState<MoneroInvoice | null>(null)
  const [moneroDialogOpen, setMoneroDialogOpen] = useState(false)
  const [nowPaymentsInvoice, setNowPaymentsInvoice] =
    useState<NowPaymentsInvoice | null>(null)
  const [nowPaymentsDialogOpen, setNowPaymentsDialogOpen] = useState(false)
  const [nowPaymentsCurrencyDialogOpen, setNowPaymentsCurrencyDialogOpen] =
    useState(false)
  const [selectedNowPaymentsCurrency, setSelectedNowPaymentsCurrency] =
    useState('')
  const [confirmPromoQuote, setConfirmPromoQuote] = useState<PromoQuote | null>(
    null
  )

  const { status } = useStatus()
  const { currency } = useSystemConfig()
  const { topupInfo, presetAmounts, loading: topupLoading } = useTopupInfo()
  const {
    isRequired: isRedemptionCaptchaRequired,
    isCaptchaEnabled: isRedemptionCaptchaEnabled,
    skipsCaptcha: redemptionSkipsCaptcha,
    captchaIssue: redemptionCaptchaIssue,
    captchaType: redemptionCaptchaType,
    isTurnstileEnabled,
    isHCaptchaEnabled,
    isCapEnabled,
    turnstileSiteKey,
    hCaptchaSiteKey,
    capApiEndpoint,
    setCaptchaToken,
    tokenQueryParam,
  } = useCaptcha('redemption')

  const closeRedemptionCaptcha = () => {
    setRedemptionCaptchaOpen(false)
    setRedemptionCaptchaKey((value) => value + 1)
    setCaptchaToken('')
  }

  // Calculate effective exchange rate - when display type is USD, use rate of 1
  const effectiveUsdExchangeRate = useMemo(() => {
    return currency?.quotaDisplayType === 'USD'
      ? 1
      : currency?.usdExchangeRate || 1
  }, [currency?.quotaDisplayType, currency?.usdExchangeRate])
  const {
    amount: paymentAmount,
    calculating,
    processing,
    calculatePaymentAmount,
    processPayment,
  } = usePayment()
  const {
    affiliateLink,
    loading: affiliateLoading,
    transferQuota,
    transferring,
  } = useAffiliate()
  const { redeeming, redeemCode } = useRedemption()
  const { processing: creemProcessing, processCreemPayment } = useCreemPayment()
  const { processing: waffoProcessing, processWaffoPayment } = useWaffoPayment()
  const { processing: pancakeProcessing, processWaffoPancakePayment } =
    useWaffoPancakePayment()
  const { processing: moneroProcessing, createInvoice } = useMoneroPayment()
  const {
    processing: nowPaymentsProcessing,
    createInvoice: createNowPaymentsInvoice,
  } = useNowPaymentsPayment()

  // Fetch and refresh user data
  const fetchUser = useCallback(async () => {
    try {
      setUserLoading(true)
      const response = await getSelf()
      if (response.success && response.data) {
        setUser(response.data as UserWalletData)
      }
    } catch (error) {
      // eslint-disable-next-line no-console
      console.error('Failed to fetch user data:', error)
    } finally {
      setUserLoading(false)
    }
  }, [])

  const handleMoneroPaymentSuccess = useCallback(() => {
    void fetchUser()
  }, [fetchUser])

  useEffect(() => {
    fetchUser()
  }, [fetchUser])

  useEffect(() => {
    if (props.initialShowHistory) {
      void navigate({ to: '/wallet/orders', replace: true })
    }
  }, [navigate, props.initialShowHistory])

  // Initialize topup amount when topup info is loaded
  const topupAmountInitializedRef = useRef(false)
  useEffect(() => {
    if (topupInfo && !topupAmountInitializedRef.current) {
      topupAmountInitializedRef.current = true
      const minTopup = getMinTopupAmount(topupInfo)
      setTopupAmount(minTopup)

      // Calculate initial payment amount with default payment type
      const defaultPaymentType = getDefaultPaymentType(topupInfo)
      const defaultPaymentMethod = topupInfo.pay_methods?.find(
        (method) => method.type === defaultPaymentType
      )
      calculatePaymentAmount(
        minTopup,
        defaultPaymentType,
        defaultPaymentMethod?.gateway
      )
    }
  }, [topupInfo, calculatePaymentAmount])

  useEffect(() => {
    const currencies = topupInfo?.nowpayments_pay_currencies || []
    if (
      currencies.length > 0 &&
      !currencies.includes(selectedNowPaymentsCurrency)
    ) {
      setSelectedNowPaymentsCurrency(currencies[0])
    }
  }, [topupInfo?.nowpayments_pay_currencies, selectedNowPaymentsCurrency])

  // Get current payment type (selected or default)
  const getCurrentPaymentType = useCallback(() => {
    return selectedPaymentMethod?.type || getDefaultPaymentType(topupInfo)
  }, [selectedPaymentMethod, topupInfo])

  // A promo code in the page address (?promo=CODE) is filled in and applied
  // once the top-up form can be quoted.
  const [initialPromoCode] = useState(() =>
    readPromoCodeParam(window.location.search)
  )
  const promoContext = useMemo<PromoCheckoutContext | null>(() => {
    if (!topupInfo || topupAmount <= 0) return null
    return {
      scope: 'topup',
      amount: topupAmount,
      payment_method:
        selectedPaymentMethod?.type || getDefaultPaymentType(topupInfo),
      epay_gateway: selectedPaymentMethod?.gateway,
    }
  }, [topupInfo, topupAmount, selectedPaymentMethod])
  const promo = usePromoCode(promoContext, initialPromoCode)
  const promoAutoApplied = useRef(false)
  useEffect(() => {
    if (!initialPromoCode || !promoContext || promoAutoApplied.current) return
    promoAutoApplied.current = true
    void promo.apply()
  }, [initialPromoCode, promoContext, promo])

  /** The applied code to send with a payment of methodType, if it takes it. */
  const promoCodeFor = (methodType: string, quote = promo.quote) => {
    if (!promo.appliedCode || !quote?.applied) return undefined
    return isPromoMethodSupported(quote, methodType)
      ? promo.appliedCode
      : undefined
  }

  // Quote the applied code for the method about to be confirmed, so the
  // confirmation shows what this method charges.
  const quotePromoForMethod = async (method: PaymentMethod) => {
    if (!promo.appliedCode) {
      setConfirmPromoQuote(null)
      return null
    }
    const quote = await promo.quoteFor({
      scope: 'topup',
      amount: topupAmount,
      payment_method: method.type,
      epay_gateway: method.gateway,
    })
    setConfirmPromoQuote(quote)
    return quote
  }

  const getCurrentEpayGateway = useCallback(
    () => selectedPaymentMethod?.gateway,
    [selectedPaymentMethod]
  )

  // Handle preset selection
  const handleSelectPreset = (preset: PresetAmount) => {
    setTopupAmount(preset.value)
    setSelectedPreset(preset.value)
    calculatePaymentAmount(
      preset.value,
      getCurrentPaymentType(),
      getCurrentEpayGateway()
    )
  }

  // Handle topup amount change
  const handleTopupAmountChange = (amount: number) => {
    setTopupAmount(amount)
    setSelectedPreset(null)
    calculatePaymentAmount(
      amount,
      getCurrentPaymentType(),
      getCurrentEpayGateway()
    )
  }

  // Handle payment method selection
  const handlePaymentMethodSelect = async (method: PaymentMethod) => {
    setSelectedPaymentMethod(method)
    setSelectedWaffoMethodIndex(null)
    setPaymentLoading(getPaymentMethodKey(method))

    try {
      // Validate the selected method's minimum, which may differ from the
      // global minimum when multiple gateways are enabled.
      const minTopup = getPaymentMethodMinTopup(method, topupInfo)
      if (topupAmount < minTopup) {
        toast.error(t('Minimum topup amount: {{amount}}', { amount: minTopup }))
        return
      }

      // The currency dialog doubles as the confirmation; it shows the USD
      // price and an estimate in the chosen coin.
      if (method.type === PAYMENT_TYPES.NOWPAYMENTS) {
        void calculatePaymentAmount(topupAmount, method.type)
        void quotePromoForMethod(method)
        setNowPaymentsCurrencyDialogOpen(true)
        return
      }

      // Monero confirms its USD price here like other methods; the XMR amount
      // is fixed only when the invoice is created.
      await Promise.all([
        calculatePaymentAmount(topupAmount, method.type, method.gateway),
        quotePromoForMethod(method),
      ])
      setConfirmDialogOpen(true)
    } finally {
      setPaymentLoading(null)
    }
  }

  const handleNowPaymentsCurrencyConfirm = async () => {
    const currency =
      selectedNowPaymentsCurrency || topupInfo?.nowpayments_pay_currencies?.[0]
    if (!currency) {
      toast.error(t('No cryptocurrency payment currency is enabled'))
      return
    }

    const invoice = await createNowPaymentsInvoice(
      topupAmount,
      currency,
      promoCodeFor(PAYMENT_TYPES.NOWPAYMENTS, confirmPromoQuote)
    )
    if (invoice) {
      setNowPaymentsCurrencyDialogOpen(false)
      setNowPaymentsInvoice(invoice)
      setNowPaymentsDialogOpen(true)
    }
  }

  // Handle payment confirmation
  const handlePaymentConfirm = async () => {
    if (!selectedPaymentMethod) return

    const promoCode = promoCodeFor(
      selectedPaymentMethod.type,
      confirmPromoQuote
    )
    if (selectedPaymentMethod.type === PAYMENT_TYPES.MONERO) {
      const invoice = await createInvoice(topupAmount, promoCode)
      if (invoice) {
        setConfirmDialogOpen(false)
        setMoneroInvoice(invoice)
        setMoneroDialogOpen(true)
      }
      return
    }

    const success = await dispatchSelectedPayment(
      selectedPaymentMethod,
      topupAmount,
      selectedWaffoMethodIndex,
      {
        regular: processPayment,
        waffo: processWaffoPayment,
        waffoPancake: processWaffoPancakePayment,
      },
      promoCode
    )

    if (success) {
      setConfirmDialogOpen(false)
      await fetchUser()
    }
  }

  const redeem = async (captchaToken?: string) => {
    if (captchaToken) {
      setRedemptionCaptchaOpen(false)
      setCaptchaToken('')
    }
    const success = await redeemCode(
      redemptionCode,
      captchaToken,
      captchaToken ? tokenQueryParam : 'turnstile'
    )
    if (success) {
      setRedemptionCode('')
      setCaptchaToken('')
      await fetchUser()
      return
    }
    if (captchaToken) {
      setRedemptionCaptchaKey((value) => value + 1)
      setCaptchaToken('')
    }
  }

  // Handle redemption
  const handleRedeem = async () => {
    if (!redemptionCode) return
    if (!isRedemptionCaptchaRequired || redemptionSkipsCaptcha) {
      await redeem()
      return
    }
    if (!isRedemptionCaptchaEnabled) {
      // Name the provider and the part of its configuration that is missing:
      // the gateway rejects the request either way, and a generic message left
      // the operator guessing which setting to fix.
      const provider = captchaProviderName(redemptionCaptchaType)
      toast.error(
        redemptionCaptchaIssue === 'provider-disabled'
          ? t('Enable {{provider}} in bot protection before redeeming.', {
              provider,
            })
          : t('{{provider}} is missing its site key or endpoint.', {
              provider,
            })
      )
      return
    }
    setRedemptionCaptchaOpen(true)
  }

  // Handle transfer
  const handleTransfer = async (amount: number) => {
    const success = await transferQuota(amount)
    if (success) {
      await fetchUser()
    }
    return success
  }

  // Handle Creem product selection
  const handleCreemProductSelect = (product: CreemProduct) => {
    setSelectedCreemProduct(product)
    setCreemDialogOpen(true)
  }

  // Handle Creem payment confirmation
  const handleCreemConfirm = async () => {
    if (!selectedCreemProduct) return

    const success = await processCreemPayment(
      selectedCreemProduct.productId,
      promoCodeFor(PAYMENT_TYPES.CREEM)
    )
    if (success) {
      setCreemDialogOpen(false)
      setSelectedCreemProduct(null)
      await fetchUser()
    }
  }

  const handleWaffoMethodSelect = async (
    method: WaffoPayMethod,
    index: number
  ) => {
    const loadingKey = `waffo-${index}`
    setSelectedPaymentMethod({
      name: method.name,
      type: PAYMENT_TYPES.WAFFO,
      icon: method.icon,
    })
    setSelectedWaffoMethodIndex(index)
    setPaymentLoading(loadingKey)

    try {
      await Promise.all([
        calculatePaymentAmount(topupAmount, PAYMENT_TYPES.WAFFO),
        quotePromoForMethod({ name: method.name, type: PAYMENT_TYPES.WAFFO }),
      ])
      setConfirmDialogOpen(true)
    } finally {
      setPaymentLoading(null)
    }
  }

  // Get discount rate for current topup amount
  const getDiscountRate = useCallback(() => {
    return topupInfo?.discount?.[topupAmount] || DEFAULT_DISCOUNT_RATE
  }, [topupInfo, topupAmount])

  let nowPaymentsPriceAmount: string | undefined
  if (isPromoEffective(confirmPromoQuote) && confirmPromoQuote.payable_amount) {
    nowPaymentsPriceAmount = confirmPromoQuote.payable_amount
  } else if (!calculating && paymentAmount > 0) {
    nowPaymentsPriceAmount = String(paymentAmount)
  }

  return (
    <>
      <Dialog
        open={redemptionCaptchaOpen}
        onOpenChange={(open) => {
          if (open) {
            setRedemptionCaptchaOpen(true)
            return
          }
          closeRedemptionCaptcha()
        }}
        title={t('Security Check')}
        contentClassName='sm:max-w-md'
        contentHeight='auto'
        bodyClassName='space-y-4'
        footer={
          <Button
            type='button'
            variant='outline'
            onClick={closeRedemptionCaptcha}
          >
            {t('Cancel')}
          </Button>
        }
      >
        <div className='text-muted-foreground text-sm'>
          {t('Please complete the security check to continue.')}
        </div>
        <div className='flex justify-center py-4'>
          {isTurnstileEnabled && (
            <Turnstile
              key={redemptionCaptchaKey}
              siteKey={turnstileSiteKey}
              onVerify={(token) => void redeem(token)}
              onExpire={() => setRedemptionCaptchaKey((value) => value + 1)}
            />
          )}
          {isHCaptchaEnabled && (
            <HCaptcha
              key={redemptionCaptchaKey}
              siteKey={hCaptchaSiteKey}
              onVerify={(token) => void redeem(token)}
              onExpire={() => {
                setRedemptionCaptchaKey((value) => value + 1)
                setCaptchaToken('')
              }}
              onError={() => {
                setRedemptionCaptchaKey((value) => value + 1)
                setCaptchaToken('')
              }}
            />
          )}
          {isCapEnabled && (
            <Cap
              key={redemptionCaptchaKey}
              apiEndpoint={capApiEndpoint}
              onVerify={(token) => void redeem(token)}
              onReset={() => {
                setRedemptionCaptchaKey((value) => value + 1)
                setCaptchaToken('')
              }}
            />
          )}
        </div>
      </Dialog>

      <SectionPageLayout>
        <SectionPageLayout.Title>{t('Wallet')}</SectionPageLayout.Title>
        <SectionPageLayout.Content>
          <div className='mx-auto flex w-full max-w-7xl flex-col gap-4 sm:gap-5'>
            <WalletStatsCard user={user} loading={userLoading} />

            <SubscriptionSection
              topupInfo={topupInfo}
              userQuota={user?.quota}
              onPurchaseSuccess={fetchUser}
              promoCode={promo.appliedCode ?? undefined}
              recharge={
                <div id='wallet-add-funds' className='scroll-mt-4'>
                  <RechargeFormCard
                    topupInfo={topupInfo}
                    presetAmounts={presetAmounts}
                    selectedPreset={selectedPreset}
                    onSelectPreset={handleSelectPreset}
                    topupAmount={topupAmount}
                    onTopupAmountChange={handleTopupAmountChange}
                    paymentAmount={paymentAmount}
                    calculating={calculating}
                    onPaymentMethodSelect={handlePaymentMethodSelect}
                    paymentLoading={paymentLoading}
                    redemptionCode={redemptionCode}
                    onRedemptionCodeChange={setRedemptionCode}
                    onRedeem={handleRedeem}
                    redeeming={redeeming}
                    topupLink={topupInfo?.topup_link}
                    loading={topupLoading}
                    priceRatio={(status?.price as number) || 1}
                    usdExchangeRate={effectiveUsdExchangeRate}
                    onOpenBilling={() =>
                      void navigate({ to: '/wallet/orders' })
                    }
                    creemProducts={topupInfo?.creem_products}
                    enableCreemTopup={topupInfo?.enable_creem_topup}
                    onCreemProductSelect={handleCreemProductSelect}
                    enableWaffoTopup={topupInfo?.enable_waffo_topup}
                    waffoPayMethods={topupInfo?.waffo_pay_methods}
                    waffoMinTopup={topupInfo?.waffo_min_topup}
                    onWaffoMethodSelect={handleWaffoMethodSelect}
                    enableWaffoPancakeTopup={
                      topupInfo?.enable_waffo_pancake_topup
                    }
                    enableMoneroTopup={topupInfo?.enable_monero_topup}
                    enableNowPaymentsTopup={topupInfo?.enable_nowpayments_topup}
                    nowPaymentsCurrencies={
                      topupInfo?.nowpayments_pay_currencies
                    }
                    promoField={
                      <PromoCodeField
                        id='wallet-promo-code'
                        promo={promo}
                        disabled={topupLoading}
                      />
                    }
                    promoQuote={promo.quote}
                  />
                </div>
              }
            />

            <RedemptionPurchaseCard
              topupInfo={topupInfo}
              presetAmounts={presetAmounts}
              priceRatio={(status?.price as number) || 1}
              usdExchangeRate={effectiveUsdExchangeRate}
              onMoneroInvoice={(invoice) => {
                setMoneroInvoice(invoice)
                setMoneroDialogOpen(true)
              }}
              onNowPaymentsInvoice={(invoice) => {
                setNowPaymentsInvoice(invoice)
                setNowPaymentsDialogOpen(true)
              }}
              onRefreshUser={fetchUser}
            />

            <AffiliateRewardsCard
              user={user}
              affiliateLink={affiliateLink}
              onTransfer={() => setTransferDialogOpen(true)}
              complianceConfirmed={
                topupInfo?.payment_compliance_confirmed !== false
              }
              loading={affiliateLoading}
            />
          </div>
        </SectionPageLayout.Content>
      </SectionPageLayout>

      <PaymentConfirmDialog
        open={confirmDialogOpen}
        onOpenChange={setConfirmDialogOpen}
        onConfirm={handlePaymentConfirm}
        topupAmount={topupAmount}
        paymentAmount={paymentAmount}
        paymentMethod={selectedPaymentMethod}
        calculating={calculating}
        processing={
          processing ||
          waffoProcessing ||
          pancakeProcessing ||
          moneroProcessing ||
          nowPaymentsProcessing
        }
        discountRate={getDiscountRate()}
        usdExchangeRate={effectiveUsdExchangeRate}
        promoQuote={confirmPromoQuote}
      />

      <TransferDialog
        open={transferDialogOpen}
        onOpenChange={setTransferDialogOpen}
        onConfirm={handleTransfer}
        availableQuota={user?.aff_quota ?? 0}
        transferring={transferring}
      />

      <CreemConfirmDialog
        open={creemDialogOpen}
        onOpenChange={setCreemDialogOpen}
        onConfirm={handleCreemConfirm}
        product={selectedCreemProduct}
        processing={creemProcessing}
      />

      <MoneroPaymentDialog
        open={moneroDialogOpen}
        onOpenChange={setMoneroDialogOpen}
        invoice={moneroInvoice}
        onPaymentSuccess={handleMoneroPaymentSuccess}
      />
      <NowPaymentsCurrencyDialog
        open={nowPaymentsCurrencyDialogOpen}
        onOpenChange={setNowPaymentsCurrencyDialogOpen}
        currencies={topupInfo?.nowpayments_pay_currencies || []}
        selectedCurrency={selectedNowPaymentsCurrency}
        onSelectedCurrencyChange={setSelectedNowPaymentsCurrency}
        onConfirm={handleNowPaymentsCurrencyConfirm}
        loading={nowPaymentsProcessing}
        priceAmount={nowPaymentsPriceAmount}
        priceLoading={calculating}
      />
      <NowPaymentsPaymentDialog
        open={nowPaymentsDialogOpen}
        onOpenChange={setNowPaymentsDialogOpen}
        invoice={nowPaymentsInvoice}
        onPaymentSuccess={handleMoneroPaymentSuccess}
      />
    </>
  )
}
