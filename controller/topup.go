package controller

import (
	"crypto/subtle"
	"errors"
	"fmt"
	"maps"
	"math"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/logger"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/service"
	"github.com/QuantumNous/new-api/setting"
	"github.com/QuantumNous/new-api/setting/operation_setting"

	"github.com/Calcium-Ion/go-epay/epay"
	"github.com/gin-gonic/gin"
	"github.com/samber/lo"
	"github.com/shopspring/decimal"
)

func GetTopUpInfo(c *gin.Context) {
	complianceConfirmed := operation_setting.IsPaymentComplianceConfirmed()

	// 获取支付方式
	payMethods := make([]map[string]string, 0, len(operation_setting.PayMethods)+4)
	for _, gateway := range operation_setting.GetEpayGateways() {
		for _, method := range gateway.PayMethods {
			if method["type"] == model.PaymentMethodWaffoPancake || method["type"] == model.PaymentMethodNowPayments {
				continue
			}
			copy := make(map[string]string, len(method)+1)
			for key, value := range method {
				copy[key] = value
			}
			if strings.TrimSpace(copy["name"]) == "" {
				copy["name"] = copy["type"]
			}
			copy["gateway"] = gateway.ID
			payMethods = append(payMethods, copy)
		}
	}
	if !complianceConfirmed {
		payMethods = []map[string]string{}
	}

	// 如果启用了 Stripe 支付，添加到支付方法列表
	if isStripeTopUpEnabled() {
		// 检查是否已经包含 Stripe
		hasStripe := false
		for _, method := range payMethods {
			if method["type"] == "stripe" {
				hasStripe = true
				break
			}
		}

		if !hasStripe {
			stripeMethod := map[string]string{
				"name":      "Stripe",
				"type":      "stripe",
				"color":     "#635BFF",
				"min_topup": strconv.Itoa(setting.StripeMinTopUp),
			}
			payMethods = append(payMethods, stripeMethod)
		}
	}

	// Waffo Pancake is displayed above the standard Waffo gateway.
	enableWaffoPancake := isWaffoPancakeTopUpEnabled()
	if enableWaffoPancake {
		waffoPancakeMethod := map[string]string{
			"name":  "Waffo Pancake",
			"type":  model.PaymentMethodWaffoPancake,
			"color": "#F97316",
		}
		if configured := operation_setting.GetGlobalPayMethod(model.PaymentMethodWaffoPancake); configured != nil {
			maps.Copy(waffoPancakeMethod, configured)
		}
		waffoPancakeMethod["type"] = model.PaymentMethodWaffoPancake
		waffoPancakeMethod["min_topup"] = strconv.FormatInt(getWaffoPancakeMinTopUp(), 10)
		waffoPancakeMethod["price_excludes_tax"] = strconv.FormatBool(setting.WaffoPancakePriceExcludesTax)
		delete(waffoPancakeMethod, "gateway")
		payMethods = append(payMethods, waffoPancakeMethod)
	}

	// 如果启用了 Waffo 支付，添加到支付方法列表
	enableWaffo := isWaffoTopUpEnabled()
	if enableWaffo {
		hasWaffo := false
		for _, method := range payMethods {
			if method["type"] == model.PaymentMethodWaffo {
				hasWaffo = true
				break
			}
		}

		if !hasWaffo {
			waffoMethod := map[string]string{
				"name":      "Waffo (Global Payment)",
				"type":      model.PaymentMethodWaffo,
				"color":     "#3B82F6",
				"min_topup": strconv.Itoa(setting.WaffoMinTopUp),
			}
			payMethods = append(payMethods, waffoMethod)
		}
	}

	enableMonero := service.IsMoneroTopUpEnabled()
	if enableMonero {
		hasMonero := false
		for _, method := range payMethods {
			if method["type"] == model.PaymentMethodMonero {
				hasMonero = true
				break
			}
		}
		if !hasMonero {
			payMethods = append(payMethods, map[string]string{
				"name":      "Monero",
				"type":      model.PaymentMethodMonero,
				"color":     "#FF6600",
				"min_topup": strconv.Itoa(operation_setting.MinTopUp),
			})
		}
	}

	enableNowPayments := isNowPaymentsTopUpEnabled()
	if enableNowPayments {
		nowPaymentsMethod := map[string]string{
			"name":  "NOWPayments",
			"type":  model.PaymentMethodNowPayments,
			"color": "#111827",
		}
		if configured := operation_setting.GetGlobalPayMethod(model.PaymentMethodNowPayments); configured != nil {
			maps.Copy(nowPaymentsMethod, configured)
		}
		if strings.TrimSpace(nowPaymentsMethod["name"]) == "" {
			nowPaymentsMethod["name"] = "NOWPayments"
		}
		nowPaymentsMethod["type"] = model.PaymentMethodNowPayments
		nowPaymentsMethod["min_topup"] = strconv.Itoa(setting.NowPaymentsMinTopUp)
		delete(nowPaymentsMethod, "gateway")
		payMethods = append(payMethods, nowPaymentsMethod)
	}

	data := gin.H{
		"enable_online_topup":        isEpayTopUpEnabled(),
		"enable_stripe_topup":        isStripeTopUpEnabled(),
		"enable_creem_topup":         isCreemTopUpEnabled(),
		"enable_waffo_topup":         enableWaffo,
		"enable_waffo_pancake_topup": enableWaffoPancake,
		"enable_monero_topup":        enableMonero,
		"enable_nowpayments_topup":   enableNowPayments,
		"nowpayments_min_topup":      setting.NowPaymentsMinTopUp,
		"nowpayments_pay_currencies": func() interface{} {
			if enableNowPayments {
				return setting.GetNowPaymentsPayCurrencies()
			}
			return nil
		}(),
		"enable_redemption":                complianceConfirmed,
		"enable_redemption_purchase":       complianceConfirmed && operation_setting.GetPaymentSetting().RedemptionPurchaseEnabled,
		"payment_compliance_confirmed":     complianceConfirmed,
		"payment_compliance_terms_version": operation_setting.CurrentComplianceTermsVersion,
		"waffo_pay_methods": func() any {
			if enableWaffo {
				return setting.GetWaffoPayMethods()
			}
			return nil
		}(),
		"creem_products":              setting.CreemProducts,
		"pay_methods":                 payMethods,
		"min_topup":                   operation_setting.MinTopUp,
		"stripe_min_topup":            setting.StripeMinTopUp,
		"waffo_min_topup":             setting.WaffoMinTopUp,
		"waffo_pancake_min_topup":     getWaffoPancakeMinTopUp(),
		"amount_options":              operation_setting.GetPaymentSetting().AmountOptions,
		"discount":                    operation_setting.GetPaymentSetting().AmountDiscount,
		"redemption_purchase_methods": redemptionPurchasePaymentMethods(),
		"topup_link":                  common.TopUpLink,
		"payment_announcement":        common.PaymentAnnouncement,
	}
	common.ApiSuccess(c, data)
}

type EpayRequest struct {
	Amount        int64  `json:"amount"`
	PaymentMethod string `json:"payment_method"`
	EpayGatewayID string `json:"epay_gateway"`
	PromoCode     string `json:"promo_code"`
}

type AmountRequest struct {
	Amount        int64  `json:"amount"`
	PaymentMethod string `json:"payment_method"`
	EpayGatewayID string `json:"epay_gateway"`
}

func GetEpayClient() *epay.Client {
	return getEpayClientForGateway("")
}

func getEpayClientForGateway(gatewayID string) *epay.Client {
	gateway := operation_setting.GetEpayGateway(gatewayID)
	if gateway == nil || gateway.Address == "" || gateway.MerchantID == "" {
		return nil
	}
	config := &epay.Config{
		PartnerID: gateway.MerchantID,
		Key:       gateway.Key,
	}
	if paymentSetting := operation_setting.GetPaymentSetting(); paymentSetting.EpaySignType == operation_setting.EpaySignTypeRSA {
		config.SignType = epay.SignTypeRSA
		config.MerchantPrivateKey = paymentSetting.EpayMerchantPrivateKey
		config.PlatformPublicKey = paymentSetting.EpayPlatformPublicKey
	} else if gateway.Key == "" {
		return nil
	}
	withUrl, err := epay.NewClient(config, gateway.Address)
	if err != nil {
		return nil
	}
	return withUrl
}

func verifyEpayCallback(client *epay.Client, gateway *operation_setting.EpayGateway, params map[string]string) (*epay.VerifyRes, error) {
	if client == nil || gateway == nil || len(params) == 0 {
		return nil, errors.New("invalid Epay callback verifier")
	}
	if params["pid"] != gateway.MerchantID {
		return nil, errors.New("Epay callback merchant does not match the order gateway")
	}
	paymentSetting := operation_setting.GetPaymentSetting()
	if !strings.EqualFold(strings.TrimSpace(params["sign_type"]), paymentSetting.EpaySignType) {
		return nil, errors.New("unsupported Epay callback signature type")
	}
	if paymentSetting.EpaySignType == operation_setting.EpaySignTypeMD5 {
		providedSignature := strings.ToLower(strings.TrimSpace(params["sign"]))
		signedParams := maps.Clone(params)
		expectedSignature := epay.GenerateParams(signedParams, gateway.Key)["sign"]
		if len(providedSignature) != len(expectedSignature) || subtle.ConstantTimeCompare([]byte(providedSignature), []byte(expectedSignature)) != 1 {
			return nil, errors.New("invalid Epay callback signature")
		}
	}
	verifyInfo, err := client.Verify(maps.Clone(params))
	if err != nil || !verifyInfo.VerifyStatus {
		if err != nil {
			return nil, err
		}
		return nil, errors.New("invalid Epay callback signature")
	}
	return verifyInfo, nil
}

func validateEpayCallbackOrder(gateway *operation_setting.EpayGateway, verifyInfo *epay.VerifyRes, expectedTradeNo, expectedMethod string, expectedMoney float64, storedGatewayID string) error {
	if gateway == nil || verifyInfo == nil || expectedTradeNo == "" || verifyInfo.ServiceTradeNo != expectedTradeNo {
		return errors.New("Epay callback order does not match")
	}
	if strings.TrimSpace(verifyInfo.TradeNo) == "" {
		return errors.New("Epay callback provider trade number is missing")
	}
	expectedGatewayID := storedGatewayID
	if expectedGatewayID == "" {
		expectedGatewayID = "default"
	}
	if gateway.ID != expectedGatewayID {
		return errors.New("Epay callback gateway does not match the order")
	}
	if verifyInfo.Type == "" || verifyInfo.Type != expectedMethod {
		return errors.New("Epay callback payment method does not match the order")
	}
	if expectedMoney <= 0 || math.IsNaN(expectedMoney) || math.IsInf(expectedMoney, 0) {
		return errors.New("Epay order amount is invalid")
	}
	callbackMoney, err := decimal.NewFromString(strings.TrimSpace(verifyInfo.Money))
	if err != nil || !callbackMoney.IsPositive() {
		return errors.New("Epay callback amount is invalid")
	}
	expectedMoneyText := strconv.FormatFloat(expectedMoney, 'f', 2, 64)
	expectedMoneyDecimal, err := decimal.NewFromString(expectedMoneyText)
	if err != nil || !callbackMoney.Equal(expectedMoneyDecimal) {
		return errors.New("Epay callback amount does not match the order")
	}
	return nil
}

func epayGatewayForMethod(method, gatewayID string) *operation_setting.EpayGateway {
	configured := operation_setting.GetPayMethodForGateway(method, gatewayID)
	if configured == nil {
		return nil
	}
	if configured["gateway"] != "" {
		return operation_setting.GetEpayGateway(configured["gateway"])
	}
	return operation_setting.GetEpayGateway("")
}

func epayGatewayForTradeNo(tradeNo string) *operation_setting.EpayGateway {
	if tradeNo == "" {
		return nil
	}
	if topUp := model.GetTopUpByTradeNo(tradeNo); topUp != nil && topUp.PaymentProvider == model.PaymentProviderEpay {
		if topUp.EpayGatewayID != "" {
			return operation_setting.GetEpayGateway(topUp.EpayGatewayID)
		}
		return operation_setting.GetEpayGateway("default")
	}
	if order := model.GetSubscriptionOrderByTradeNo(tradeNo); order != nil && order.PaymentProvider == model.PaymentProviderEpay {
		if order.EpayGatewayID != "" {
			return operation_setting.GetEpayGateway(order.EpayGatewayID)
		}
		return operation_setting.GetEpayGateway("default")
	}
	return nil
}

func epayFee(method, gatewayID string) (fixed, rate float64) {
	configured := operation_setting.GetPayMethodForGateway(method, gatewayID)
	if configured == nil {
		return 0, 0
	}
	fixed, _ = strconv.ParseFloat(configured["fee"], 64)
	rate, _ = strconv.ParseFloat(configured["fee_rate"], 64)
	if fixed < 0 || rate < 0 {
		return 0, 0
	}
	return fixed, rate
}

func getEpayPayMoney(amount int64, group, method, gatewayID string, adjust *model.PromoPriceAdjustment) float64 {
	return applyEpayFee(getPayMoney(amount, group, adjust), method, gatewayID)
}

func applyEpayFee(payMoney float64, method, gatewayID string) float64 {
	base := decimal.NewFromFloat(payMoney)
	fixed, rate := epayFee(method, gatewayID)
	if rate > 0 {
		multiplier := decimal.NewFromInt(100).Add(decimal.NewFromFloat(rate))
		base = base.Mul(multiplier).Div(decimal.NewFromInt(100))
	}
	if fixed > 0 {
		base = base.Add(decimal.NewFromFloat(fixed))
	}
	return base.InexactFloat64()
}

// getPayMoney is the price of a top-up before gateway fees. adjust carries a
// promo code, which may replace the amount-tier discount or lower the price.
func getPayMoney(amount int64, group string, adjust *model.PromoPriceAdjustment) float64 {
	dAmount := decimal.NewFromInt(amount)
	// 充值金额以“展示类型”为准：
	// - USD/CNY: 前端传 amount 为金额单位；TOKENS: 前端传 tokens，需要换成 USD 金额
	if operation_setting.GetQuotaDisplayType() == operation_setting.QuotaDisplayTypeTokens {
		dQuotaPerUnit := decimal.NewFromFloat(common.QuotaPerUnit)
		dAmount = dAmount.Div(dQuotaPerUnit)
	}

	topupGroupRatio := common.GetTopupGroupRatio(group)
	if topupGroupRatio == 0 {
		topupGroupRatio = 1
	}

	dTopupGroupRatio := decimal.NewFromFloat(topupGroupRatio)
	dPrice := decimal.NewFromFloat(operation_setting.Price)
	// apply optional preset discount by the original request amount (if configured), default 1.0
	discount := 1.0
	if ds, ok := operation_setting.GetPaymentSetting().AmountDiscount[int(amount)]; ok && !adjust.SkipsAmountDiscount() {
		if ds > 0 {
			discount = ds
		}
	}
	dDiscount := decimal.NewFromFloat(discount)

	payMoney := dAmount.Mul(dPrice).Mul(dTopupGroupRatio).Mul(dDiscount)

	return adjust.ApplyRatio(payMoney).InexactFloat64()
}

func getMinTopup() int64 {
	minTopup := operation_setting.MinTopUp
	if operation_setting.GetQuotaDisplayType() == operation_setting.QuotaDisplayTypeTokens {
		dMinTopup := decimal.NewFromInt(int64(minTopup))
		dQuotaPerUnit := decimal.NewFromFloat(common.QuotaPerUnit)
		quota, err := common.WalletQuotaFromDecimalStrict(dMinTopup.Mul(dQuotaPerUnit))
		if err != nil {
			return common.MaxWalletQuota
		}
		minTopup = quota
	}
	return int64(minTopup)
}

func getTopUpQuota(amount int64) (int, error) {
	quota := decimal.NewFromInt(amount)
	if operation_setting.GetQuotaDisplayType() == operation_setting.QuotaDisplayTypeTokens {
		quotaPerUnit := decimal.NewFromFloat(common.QuotaPerUnit)
		quota = decimal.NewFromInt(quota.Div(quotaPerUnit).IntPart()).Mul(quotaPerUnit)
	} else {
		quota = quota.Mul(decimal.NewFromFloat(common.QuotaPerUnit))
	}
	return common.WalletQuotaFromDecimalStrict(quota)
}

func getMaxTopUpAmount() int64 {
	if common.QuotaPerUnit <= 0 {
		return 0
	}
	quotaPerUnit := decimal.NewFromFloat(common.QuotaPerUnit)
	maxStoredAmount := decimal.NewFromInt(common.MaxWalletQuota).
		Div(quotaPerUnit).
		Floor()
	if operation_setting.GetQuotaDisplayType() == operation_setting.QuotaDisplayTypeTokens {
		return maxStoredAmount.Add(decimal.NewFromInt(1)).
			Mul(quotaPerUnit).
			Ceil().
			Sub(decimal.NewFromInt(1)).
			IntPart()
	}
	return maxStoredAmount.IntPart()
}

func validateCreditedQuota(quota decimal.Decimal) (int, error) {
	value, err := common.WalletQuotaFromDecimalStrict(quota)
	if err != nil {
		return 0, common.NewMessage("Top-up quota exceeds the range the system can represent")
	}
	if value <= 0 {
		return 0, common.NewMessage("Top-up quota must be greater than 0")
	}
	return value, nil
}

func validateTopUpQuota(amount int64) (int, error) {
	quota, err := getTopUpQuota(amount)
	if err == nil && quota > 0 {
		return quota, nil
	}
	maxAmount := getMaxTopUpAmount()
	if maxAmount > 0 && amount > maxAmount {
		return 0, common.NewMessage("Top-up amount cannot exceed {{max}}", map[string]any{"max": maxAmount})
	}
	return 0, common.NewMessage("Invalid top-up amount")
}

// paymentError answers payment endpoints in their {"message": "error",
// "data": text} shape. When err is or wraps a *common.Message, the response
// also carries message_key and message_params for the web console.
func paymentError(c *gin.Context, err error) {
	err = common.PublicError(err)
	body := gin.H{"message": "error", "data": err.Error()}
	var message *common.Message
	if errors.As(err, &message) {
		maps.Copy(body, message.Fields())
	}
	c.JSON(http.StatusOK, body)
}

func rejectInvalidCreditedQuota(c *gin.Context, userId int, quota decimal.Decimal) bool {
	creditedQuota, err := validateCreditedQuota(quota)
	if err == nil {
		err = model.ValidateTopUpQuotaCapacity(userId, creditedQuota)
	}
	if err != nil {
		paymentError(c, err)
		return true
	}
	return false
}

func rejectInvalidTopUpQuota(c *gin.Context, userId int, amount int64) bool {
	creditedQuota, err := validateTopUpQuota(amount)
	if err == nil {
		err = model.ValidateTopUpQuotaCapacity(userId, creditedQuota)
	}
	if err != nil {
		paymentError(c, err)
		return true
	}
	return false
}

func RequestEpay(c *gin.Context) {
	var req EpayRequest
	err := c.ShouldBindJSON(&req)
	if err != nil {
		paymentError(c, common.NewMessage("Invalid parameters"))
		return
	}
	if req.Amount < getMinTopup() {
		paymentError(c, common.NewMessage("Top-up amount cannot be less than {{min}}", map[string]any{"min": getMinTopup()}))
		return
	}
	id := c.GetInt("id")
	if rejectInvalidTopUpQuota(c, id, req.Amount) {
		return
	}
	if operation_setting.GetPayMethodForGateway(req.PaymentMethod, req.EpayGatewayID) == nil {
		c.JSON(http.StatusOK, gin.H{"message": "error", "data": "支付方式不存在"})
		return
	}

	group, err := model.GetUserGroup(id, true)
	if err != nil {
		paymentError(c, common.NewMessage("Failed to get the user group"))
		return
	}
	promo, err := resolveTopUpPromo(id, req.PromoCode, req.Amount, req.PaymentMethod)
	if err != nil {
		paymentError(c, err)
		return
	}
	adjust := promo.PriceAdjustment()
	payMoney := getEpayPayMoney(req.Amount, group, req.PaymentMethod, req.EpayGatewayID, adjust)
	if payMoney < 0.01 || math.IsNaN(payMoney) || math.IsInf(payMoney, 0) {
		c.JSON(http.StatusOK, gin.H{"message": "error", "data": "充值金额过低"})
		return
	}
	originalMoney := payMoney
	if adjust != nil {
		originalMoney = getEpayPayMoney(req.Amount, group, req.PaymentMethod, req.EpayGatewayID, nil)
	}
	creditQuota, _ := getTopUpQuota(req.Amount)

	callBackAddress := service.GetCallbackAddress()
	returnUrl, _ := url.Parse(paymentReturnPath("/usage-logs"))
	notifyUrl, _ := url.Parse(callBackAddress + "/api/user/epay/notify")
	tradeNo := fmt.Sprintf("%s%d", common.GetRandomString(6), time.Now().Unix())
	tradeNo = fmt.Sprintf("USR%dNO%s", id, tradeNo)
	gateway := epayGatewayForMethod(req.PaymentMethod, req.EpayGatewayID)
	if gateway == nil {
		c.JSON(http.StatusOK, gin.H{"message": "error", "data": "支付方式不存在"})
		return
	}
	client := getEpayClientForGateway(gateway.ID)
	if client == nil {
		paymentError(c, common.NewMessage("Payment information has not been configured by administrator"))
		return
	}
	uri, params, err := client.Purchase(&epay.PurchaseArgs{
		Type:           req.PaymentMethod,
		ServiceTradeNo: tradeNo,
		Name:           fmt.Sprintf("TUC%d", req.Amount),
		Money:          strconv.FormatFloat(payMoney, 'f', 2, 64),
		Device:         epay.PC,
		NotifyUrl:      notifyUrl,
		ReturnUrl:      returnUrl,
	})
	if err != nil {
		logger.LogError(c.Request.Context(), common.LogText("Epay failed to start payment user_id=%d trade_no=%s payment_method=%s amount=%d error=%q", id, tradeNo, req.PaymentMethod, req.Amount, err.Error()))
		paymentError(c, common.NewMessage("Failed to start payment"))
		return
	}
	amount := req.Amount
	if operation_setting.GetQuotaDisplayType() == operation_setting.QuotaDisplayTypeTokens {
		dAmount := decimal.NewFromInt(int64(amount))
		dQuotaPerUnit := decimal.NewFromFloat(common.QuotaPerUnit)
		amount = dAmount.Div(dQuotaPerUnit).IntPart()
	}
	topUp := &model.TopUp{
		UserId:          id,
		Amount:          amount,
		Money:           payMoney,
		TradeNo:         tradeNo,
		PaymentMethod:   req.PaymentMethod,
		PaymentProvider: model.PaymentProviderEpay,
		EpayGatewayID:   gateway.ID,
		CreateTime:      time.Now().Unix(),
		Status:          common.TopUpStatusPending,
	}
	err = topUp.InsertWithPromo(promo.Reserve(int64(creditQuota), originalMoney, payMoney, "CNY"))
	if err != nil {
		logger.LogError(c.Request.Context(), common.LogText("Epay failed to create top-up order user_id=%d trade_no=%s payment_method=%s amount=%d error=%q", id, tradeNo, req.PaymentMethod, req.Amount, err.Error()))
		paymentError(c, promoOrderError(err, "Failed to create order"))
		return
	}
	logger.LogInfo(c.Request.Context(), common.LogText("Epay top-up order created user_id=%d trade_no=%s payment_method=%s amount=%d money=%.2f uri=%q params=%q", id, tradeNo, req.PaymentMethod, req.Amount, payMoney, uri, common.GetJsonString(params)))
	c.JSON(http.StatusOK, gin.H{"message": "success", "data": params, "url": uri})
}

// tradeNo lock
var orderLocks sync.Map
var createLock sync.Mutex

// refCountedMutex 带引用计数的互斥锁，确保最后一个使用者才从 map 中删除
type refCountedMutex struct {
	mu       sync.Mutex
	refCount int
}

// LockOrder 尝试对给定订单号加锁
func LockOrder(tradeNo string) {
	createLock.Lock()
	var rcm *refCountedMutex
	if v, ok := orderLocks.Load(tradeNo); ok {
		rcm = v.(*refCountedMutex)
	} else {
		rcm = &refCountedMutex{}
		orderLocks.Store(tradeNo, rcm)
	}
	rcm.refCount++
	createLock.Unlock()
	rcm.mu.Lock()
}

// UnlockOrder 释放给定订单号的锁
func UnlockOrder(tradeNo string) {
	v, ok := orderLocks.Load(tradeNo)
	if !ok {
		return
	}
	rcm := v.(*refCountedMutex)
	rcm.mu.Unlock()

	createLock.Lock()
	rcm.refCount--
	if rcm.refCount == 0 {
		orderLocks.Delete(tradeNo)
	}
	createLock.Unlock()
}

func EpayNotify(c *gin.Context) {
	if !isEpayWebhookEnabled() {
		logger.LogWarn(c.Request.Context(), common.LogText("Epay webhook rejected reason=webhook_disabled path=%q client_ip=%s", c.Request.RequestURI, c.ClientIP()))
		_, _ = c.Writer.Write([]byte("fail"))
		return
	}

	var params map[string]string

	if c.Request.Method == "POST" {
		// POST 请求：从 POST body 解析参数
		if err := c.Request.ParseForm(); err != nil {
			logger.LogError(c.Request.Context(), common.LogText("Epay webhook failed to parse POST form path=%q client_ip=%s error=%q", c.Request.RequestURI, c.ClientIP(), err.Error()))
			_, _ = c.Writer.Write([]byte("fail"))
			return
		}
		params = lo.Reduce(lo.Keys(c.Request.PostForm), func(r map[string]string, t string, i int) map[string]string {
			r[t] = c.Request.PostForm.Get(t)
			return r
		}, map[string]string{})
	} else {
		// GET 请求：从 URL Query 解析参数
		params = lo.Reduce(lo.Keys(c.Request.URL.Query()), func(r map[string]string, t string, i int) map[string]string {
			r[t] = c.Request.URL.Query().Get(t)
			return r
		}, map[string]string{})
	}
	logger.LogInfo(c.Request.Context(), common.LogText("Epay webhook received request path=%q client_ip=%s method=%s params=%q", c.Request.RequestURI, c.ClientIP(), c.Request.Method, common.GetJsonString(params)))

	if len(params) == 0 {
		logger.LogWarn(c.Request.Context(), common.LogText("Epay webhook params are empty path=%q client_ip=%s", c.Request.RequestURI, c.ClientIP()))
		_, _ = c.Writer.Write([]byte("fail"))
		return
	}
	gateway := epayGatewayForTradeNo(params["out_trade_no"])
	if gateway == nil {
		logger.LogWarn(c.Request.Context(), fmt.Sprintf("易支付 webhook 订单或网关不存在 trade_no=%s client_ip=%s", params["out_trade_no"], c.ClientIP()))
		_, _ = c.Writer.Write([]byte("fail"))
		return
	}
	client := getEpayClientForGateway(gateway.ID)
	if client == nil {
		logger.LogError(c.Request.Context(), common.LogText("Epay client is not initialized path=%q client_ip=%s", c.Request.RequestURI, c.ClientIP()))
		_, err := c.Writer.Write([]byte("fail"))
		if err != nil {
			logger.LogError(c.Request.Context(), common.LogText("Epay webhook failed to write response path=%q client_ip=%s error=%q", c.Request.RequestURI, c.ClientIP(), err.Error()))
		}
		return
	}
	verifyInfo, err := verifyEpayCallback(client, gateway, params)
	if err != nil {
		if _, writeErr := c.Writer.Write([]byte("fail")); writeErr != nil {
			logger.LogError(c.Request.Context(), common.LogText("Epay webhook failed to write response path=%q client_ip=%s error=%q", c.Request.RequestURI, c.ClientIP(), writeErr.Error()))
		}
		if err != nil {
			logger.LogWarn(c.Request.Context(), common.LogText("Epay webhook signature verification failed path=%q client_ip=%s verify_error=%q", c.Request.RequestURI, c.ClientIP(), err.Error()))
		} else {
			logger.LogWarn(c.Request.Context(), common.LogText("Epay webhook signature verification failed path=%q client_ip=%s verify_status=false", c.Request.RequestURI, c.ClientIP()))
		}
		return
	}
	logger.LogInfo(c.Request.Context(), common.LogText("Epay webhook signature verified trade_no=%s callback_type=%s trade_status=%s client_ip=%s verify_info=%q", verifyInfo.ServiceTradeNo, verifyInfo.Type, verifyInfo.TradeStatus, c.ClientIP(), common.GetJsonString(verifyInfo)))

	if verifyInfo.TradeStatus == epay.StatusTradeSuccess {
		topUp := model.GetTopUpByTradeNo(verifyInfo.ServiceTradeNo)
		if topUp == nil {
			// 订阅订单在下单时不预写充值记录；若易支付网关忽略订单级 notify_url、
			// 只回调全局地址，就在这里按订阅订单兜底完成，避免已付款未到账。
			order := model.GetSubscriptionOrderByTradeNo(verifyInfo.ServiceTradeNo)
			if order != nil && order.PaymentProvider == model.PaymentProviderEpay {
				if err := validateEpayCallbackOrder(gateway, verifyInfo, order.TradeNo, order.PaymentMethod, order.Money, order.EpayGatewayID); err != nil {
					logger.LogWarn(c.Request.Context(), common.LogText("Epay subscription callback does not match the order trade_no=%s callback_type=%s money=%s client_ip=%s error=%q", verifyInfo.ServiceTradeNo, verifyInfo.Type, verifyInfo.Money, c.ClientIP(), err.Error()))
					_, _ = c.Writer.Write([]byte("fail"))
					return
				}
				LockOrder(verifyInfo.ServiceTradeNo)
				defer UnlockOrder(verifyInfo.ServiceTradeNo)
				// 幂等由事务内的状态校验保证：已成功的订单重复回调返回 nil。
				if err := model.CompleteSubscriptionOrder(verifyInfo.ServiceTradeNo, common.GetJsonString(verifyInfo), model.PaymentProviderEpay, verifyInfo.Type); err != nil {
					logger.LogError(c.Request.Context(), common.LogText("Epay subscription order processing failed trade_no=%s client_ip=%s error=%q", verifyInfo.ServiceTradeNo, c.ClientIP(), err.Error()))
					_, _ = c.Writer.Write([]byte("fail"))
					return
				}
				logger.LogInfo(c.Request.Context(), common.LogText("Epay subscription order processed trade_no=%s callback_type=%s client_ip=%s", verifyInfo.ServiceTradeNo, verifyInfo.Type, c.ClientIP()))
				_, _ = c.Writer.Write([]byte("success"))
				return
			}
			logger.LogWarn(c.Request.Context(), fmt.Sprintf("易支付 回调订单不存在或支付网关不匹配 trade_no=%s client_ip=%s", verifyInfo.ServiceTradeNo, c.ClientIP()))
			_, _ = c.Writer.Write([]byte("fail"))
			return
		}
		if topUp.PaymentProvider != model.PaymentProviderEpay {
			logger.LogWarn(c.Request.Context(), fmt.Sprintf("易支付 回调订单不存在或支付网关不匹配 trade_no=%s client_ip=%s", verifyInfo.ServiceTradeNo, c.ClientIP()))
			_, _ = c.Writer.Write([]byte("fail"))
			return
		}
		if err := validateEpayCallbackOrder(gateway, verifyInfo, topUp.TradeNo, topUp.PaymentMethod, topUp.Money, topUp.EpayGatewayID); err != nil {
			logger.LogWarn(c.Request.Context(), fmt.Sprintf("易支付 回调订单校验失败 trade_no=%s client_ip=%s error=%q", verifyInfo.ServiceTradeNo, c.ClientIP(), err.Error()))
			_, _ = c.Writer.Write([]byte("fail"))
			return
		}
		// 进程内锁只是优化；重复/并发回调的正确性由 RechargeEpay 的
		// 数据库行锁 + 事务内状态校验保证（多实例部署下同样安全）。
		LockOrder(verifyInfo.ServiceTradeNo)
		defer UnlockOrder(verifyInfo.ServiceTradeNo)
		paid, _ := strconv.ParseFloat(verifyInfo.Money, 64) // already validated above
		alreadyDone, err := model.RechargeEpay(verifyInfo.ServiceTradeNo, verifyInfo.Type, c.ClientIP(), model.PaidFiat{Amount: paid, Currency: "CNY"})
		if err != nil {
			switch {
			case errors.Is(err, model.ErrTopUpNotFound):
				logger.LogWarn(c.Request.Context(), common.LogText("Epay callback order not found trade_no=%s callback_type=%s client_ip=%s verify_info=%q", verifyInfo.ServiceTradeNo, verifyInfo.Type, c.ClientIP(), common.GetJsonString(verifyInfo)))
			case errors.Is(err, model.ErrPaymentMethodMismatch):
				logger.LogWarn(c.Request.Context(), common.LogText("Epay order payment gateway mismatch trade_no=%s callback_type=%s client_ip=%s", verifyInfo.ServiceTradeNo, verifyInfo.Type, c.ClientIP()))
			case errors.Is(err, model.ErrTopUpStatusInvalid):
				logger.LogWarn(c.Request.Context(), common.LogText("Epay order status invalid trade_no=%s callback_type=%s client_ip=%s", verifyInfo.ServiceTradeNo, verifyInfo.Type, c.ClientIP()))
			default:
				logger.LogError(c.Request.Context(), common.LogText("Epay top-up processing failed trade_no=%s client_ip=%s error=%q", verifyInfo.ServiceTradeNo, c.ClientIP(), err.Error()))
			}
			if _, writeErr := c.Writer.Write([]byte("fail")); writeErr != nil {
				logger.LogError(c.Request.Context(), common.LogText("Epay webhook failed to write response trade_no=%s client_ip=%s error=%q", verifyInfo.ServiceTradeNo, c.ClientIP(), writeErr.Error()))
			}
			return
		}
		if alreadyDone {
			logger.LogInfo(c.Request.Context(), common.LogText("Epay duplicate callback ignored trade_no=%s callback_type=%s client_ip=%s", verifyInfo.ServiceTradeNo, verifyInfo.Type, c.ClientIP()))
		} else {
			logger.LogInfo(c.Request.Context(), common.LogText("Epay top-up succeeded trade_no=%s callback_type=%s client_ip=%s", verifyInfo.ServiceTradeNo, verifyInfo.Type, c.ClientIP()))
		}
	} else {
		logger.LogInfo(c.Request.Context(), common.LogText("Epay webhook ignored event trade_no=%s callback_type=%s trade_status=%s client_ip=%s verify_info=%q", verifyInfo.ServiceTradeNo, verifyInfo.Type, verifyInfo.TradeStatus, c.ClientIP(), common.GetJsonString(verifyInfo)))
	}
	if _, writeErr := c.Writer.Write([]byte("success")); writeErr != nil {
		logger.LogError(c.Request.Context(), common.LogText("Epay webhook failed to write response trade_no=%s client_ip=%s error=%q", verifyInfo.ServiceTradeNo, c.ClientIP(), writeErr.Error()))
	}
}

func RequestAmount(c *gin.Context) {
	var req AmountRequest
	err := c.ShouldBindJSON(&req)
	if err != nil {
		paymentError(c, common.NewMessage("Invalid parameters"))
		return
	}

	if req.Amount < getMinTopup() {
		paymentError(c, common.NewMessage("Top-up amount cannot be less than {{min}}", map[string]any{"min": getMinTopup()}))
		return
	}
	id := c.GetInt("id")
	if rejectInvalidTopUpQuota(c, id, req.Amount) {
		return
	}
	if req.PaymentMethod != "" && operation_setting.GetPayMethodForGateway(req.PaymentMethod, req.EpayGatewayID) == nil {
		c.JSON(http.StatusOK, gin.H{"message": "error", "data": "支付方式不存在"})
		return
	}
	group, err := model.GetUserGroup(id, true)
	if err != nil {
		paymentError(c, common.NewMessage("Failed to get the user group"))
		return
	}
	payMoney := getEpayPayMoney(req.Amount, group, req.PaymentMethod, req.EpayGatewayID, nil)
	if payMoney <= 0.01 || math.IsNaN(payMoney) || math.IsInf(payMoney, 0) {
		c.JSON(http.StatusOK, gin.H{"message": "error", "data": "充值金额过低"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "success", "data": strconv.FormatFloat(payMoney, 'f', 2, 64)})
}

func GetUserTopUps(c *gin.Context) {
	userId := c.GetInt("id")
	pageInfo := common.GetPageQuery(c)
	keyword := c.Query("keyword")

	var (
		topups []*model.TopUp
		total  int64
		err    error
	)
	if keyword != "" {
		topups, total, err = model.SearchUserTopUps(userId, keyword, pageInfo)
	} else {
		topups, total, err = model.GetUserTopUps(userId, pageInfo)
	}
	if err != nil {
		common.ApiError(c, err)
		return
	}

	records, err := model.BuildTopUpRecords(topups)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	pageInfo.SetTotal(int(total))
	pageInfo.SetItems(records)
	common.ApiSuccess(c, pageInfo)
}

// GetAllTopUps 管理员获取全平台充值记录
func GetAllTopUps(c *gin.Context) {
	pageInfo := common.GetPageQuery(c)
	keyword := c.Query("keyword")

	var (
		topups []*model.TopUp
		total  int64
		err    error
	)
	if keyword != "" {
		topups, total, err = model.SearchAllTopUps(keyword, pageInfo)
	} else {
		topups, total, err = model.GetAllTopUps(pageInfo)
	}
	if err != nil {
		common.ApiError(c, err)
		return
	}

	records, err := model.BuildTopUpRecords(topups)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	pageInfo.SetTotal(int(total))
	pageInfo.SetItems(records)
	common.ApiSuccess(c, pageInfo)
}

type AdminCompleteTopupRequest struct {
	TradeNo        string `json:"trade_no"`
	ReceivedAmount string `json:"received_amount"`
}

// AdminCompleteTopUp 管理员补单接口
func AdminCompleteTopUp(c *gin.Context) {
	var req AdminCompleteTopupRequest
	if err := c.ShouldBindJSON(&req); err != nil || req.TradeNo == "" {
		common.ApiErrorT(c, "Invalid parameters")
		return
	}

	// 订单级互斥，防止并发补单
	LockOrder(req.TradeNo)
	defer UnlockOrder(req.TradeNo)

	var err error
	topUp := model.GetTopUpByTradeNo(req.TradeNo)
	switch {
	case topUp != nil && topUp.PaymentProvider == model.PaymentProviderNowPayments:
		err = service.CompleteNowPaymentsTopUpByAdmin(c.Request.Context(), topUp, req.ReceivedAmount, c.ClientIP())
	case topUp != nil && topUp.PaymentProvider == model.PaymentProviderMonero:
		err = service.CompleteMoneroTopUpByAdmin(c.Request.Context(), topUp, req.ReceivedAmount, c.ClientIP())
	default:
		err = model.ManualCompleteTopUp(req.TradeNo, c.ClientIP())
	}
	if err != nil {
		common.ApiError(c, err)
		return
	}
	common.ApiSuccess(c, nil)
}
