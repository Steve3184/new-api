package controller

import (
	"context"
	"fmt"
	"io"
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/logger"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/service"
	"github.com/QuantumNous/new-api/setting"
	"github.com/QuantumNous/new-api/setting/operation_setting"
	"github.com/gin-gonic/gin"
	"github.com/shopspring/decimal"
	"github.com/thanhpk/randstr"
)

type WaffoPancakePayRequest struct {
	Amount    int64  `json:"amount"`
	PromoCode string `json:"promo_code"`
}

type waffoPancakeCheckoutPrice struct {
	Money         float64
	Currency      string
	PriceSnapshot *service.WaffoPancakePriceSnapshot
}

func getWaffoPancakeMinTopUp() int64 {
	minimum := int64(setting.WaffoPancakeMinTopUp)
	configured := operation_setting.GetGlobalPayMethod(model.PaymentMethodWaffoPancake)
	if configured == nil {
		return minimum
	}
	value, err := decimal.NewFromString(strings.TrimSpace(configured["min_topup"]))
	if err != nil || !value.IsPositive() {
		return minimum
	}
	value = value.Ceil()
	if value.GreaterThan(decimal.NewFromInt(math.MaxInt64)) {
		return minimum
	}
	return value.IntPart()
}

func finalizeWaffoPancakeCheckoutPrice(price *waffoPancakeCheckoutPrice) (*waffoPancakeCheckoutPrice, error) {
	if price == nil || price.PriceSnapshot == nil {
		return nil, fmt.Errorf("Waffo Pancake checkout price is incomplete")
	}
	if price.Money <= 0 || math.IsNaN(price.Money) || math.IsInf(price.Money, 0) {
		return nil, fmt.Errorf("Waffo Pancake checkout price must be positive and finite")
	}
	amount := decimal.NewFromFloat(price.Money)
	configured := operation_setting.GetGlobalPayMethod(model.PaymentMethodWaffoPancake)
	if configured != nil {
		fixedFee, fixedErr := decimal.NewFromString(strings.TrimSpace(configured["fee"]))
		feeRate, rateErr := decimal.NewFromString(strings.TrimSpace(configured["fee_rate"]))
		if rateErr == nil && !feeRate.IsNegative() {
			amount = amount.Mul(decimal.NewFromInt(100).Add(feeRate)).Div(decimal.NewFromInt(100))
		}
		if fixedErr == nil && !fixedFee.IsNegative() {
			amount = amount.Add(fixedFee)
		}
	}
	amount = amount.Round(2)
	if !amount.IsPositive() {
		return nil, fmt.Errorf("Waffo Pancake checkout price must be positive")
	}
	chargedMoney := amount.InexactFloat64()
	if math.IsNaN(chargedMoney) || math.IsInf(chargedMoney, 0) {
		return nil, fmt.Errorf("Waffo Pancake checkout price is outside the supported range")
	}
	price.Money = chargedMoney
	price.PriceSnapshot.Amount = amount.StringFixed(2)
	return price, nil
}

func RequestWaffoPancakeAmount(c *gin.Context) {
	var req WaffoPancakePayRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		paymentError(c, common.NewMessage("Invalid parameters"))
		return
	}

	minimum := getWaffoPancakeMinTopUp()
	if req.Amount < minimum {
		c.JSON(http.StatusOK, gin.H{"message": "error", "data": fmt.Sprintf("充值数量不能小于 %d", minimum)})
		return
	}
	id := c.GetInt("id")
	if rejectInvalidTopUpQuota(c, id, req.Amount) {
		return
	}

	group, err := model.GetUserGroup(id, true)
	if err != nil {
		paymentError(c, common.NewMessage("Failed to get the user group"))
		return
	}

	price, err := getWaffoPancakeCheckoutPrice(c.Request.Context(), req.Amount, group, nil)
	if err != nil {
		logger.LogError(c.Request.Context(), fmt.Sprintf("Waffo Pancake 获取商品价格失败 amount=%d error=%q", req.Amount, err.Error()))
		c.JSON(http.StatusOK, gin.H{"message": "error", "data": "获取 Waffo Pancake 商品价格失败"})
		return
	}
	if price.Money <= 0.01 {
		c.JSON(http.StatusOK, gin.H{"message": "error", "data": "充值金额过低"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "success", "data": fmt.Sprintf("%.2f", price.Money)})
}

func getWaffoPancakePayMoney(amount int64, group string, adjust *model.PromoPriceAdjustment) float64 {
	dAmount := decimal.NewFromInt(amount)
	if operation_setting.GetQuotaDisplayType() == operation_setting.QuotaDisplayTypeTokens {
		dAmount = dAmount.
			Div(decimal.NewFromFloat(common.QuotaPerUnit)).
			Mul(decimal.NewFromFloat(setting.WaffoPancakeUnitPrice))
	} else {
		currencyRate := setting.WaffoPancakeUSDToCurrencyRate
		if currencyRate > 0 && !math.IsNaN(currencyRate) && !math.IsInf(currencyRate, 0) {
			dAmount = dAmount.Div(decimal.NewFromFloat(currencyRate))
		} else {
			// Keep the previous unit-price behavior until an operator explicitly
			// configures the USD-to-system-currency rate.
			dAmount = dAmount.Mul(decimal.NewFromFloat(setting.WaffoPancakeUnitPrice))
		}
	}

	topupGroupRatio := common.GetTopupGroupRatio(group)
	if topupGroupRatio == 0 {
		topupGroupRatio = 1
	}

	discount := 1.0
	if ds, ok := operation_setting.GetPaymentSetting().AmountDiscount[int(amount)]; ok && ds > 0 && !adjust.SkipsAmountDiscount() {
		discount = ds
	}

	payMoney := dAmount.
		Mul(decimal.NewFromFloat(topupGroupRatio)).
		Mul(decimal.NewFromFloat(discount))

	return adjust.ApplyRatio(payMoney).InexactFloat64()
}

// getWaffoPancakeCheckoutPrice prices a top-up. A configured product price is
// fixed, so a promo adjustment only reaches the price-snapshot mode.
func getWaffoPancakeCheckoutPrice(ctx context.Context, amount int64, group string, adjust *model.PromoPriceAdjustment) (*waffoPancakeCheckoutPrice, error) {
	if !setting.WaffoPancakeUseConfiguredProductPrice {
		payMoney := getWaffoPancakePayMoney(amount, group, adjust)
		return finalizeWaffoPancakeCheckoutPrice(&waffoPancakeCheckoutPrice{
			Money:    payMoney,
			Currency: "USD",
			PriceSnapshot: &service.WaffoPancakePriceSnapshot{
				Amount:      formatWaffoPancakeAmount(payMoney),
				TaxCategory: "saas",
			},
		})
	}

	configuredPrice, err := service.GetWaffoPancakeConfiguredProductPrice(ctx, setting.WaffoPancakeProductID)
	if err != nil {
		return nil, err
	}
	price, err := getConfiguredWaffoPancakeProductCheckoutPrice(configuredPrice, normalizeWaffoPancakeTopUpAmount(amount))
	if err != nil {
		return nil, err
	}
	return finalizeWaffoPancakeCheckoutPrice(price)
}

func getConfiguredWaffoPancakeProductCheckoutPrice(configuredPrice *service.WaffoPancakeConfiguredProductPrice, quantity int64) (*waffoPancakeCheckoutPrice, error) {
	if configuredPrice == nil || quantity < 1 {
		return nil, fmt.Errorf("configured Waffo Pancake product price and positive quantity are required")
	}
	unitPrice, err := decimal.NewFromString(configuredPrice.Amount)
	if err != nil || !unitPrice.IsPositive() {
		return nil, fmt.Errorf("configured Waffo Pancake product price must be positive")
	}
	currency := strings.ToUpper(strings.TrimSpace(configuredPrice.Currency))
	taxCategory := strings.TrimSpace(configuredPrice.TaxCategory)
	if currency == "" || taxCategory == "" {
		return nil, fmt.Errorf("configured Waffo Pancake product currency and tax category are required")
	}
	total := unitPrice.Mul(decimal.NewFromInt(quantity))
	return &waffoPancakeCheckoutPrice{
		Money:    total.InexactFloat64(),
		Currency: currency,
		PriceSnapshot: &service.WaffoPancakePriceSnapshot{
			Amount:      total.StringFixed(2),
			TaxCategory: taxCategory,
		},
	}, nil
}

func normalizeWaffoPancakeTopUpAmount(amount int64) int64 {
	if operation_setting.GetQuotaDisplayType() != operation_setting.QuotaDisplayTypeTokens {
		return amount
	}

	normalized := decimal.NewFromInt(amount).
		Div(decimal.NewFromFloat(common.QuotaPerUnit)).
		IntPart()
	if normalized < 1 {
		return 1
	}
	return normalized
}

func formatWaffoPancakeAmount(payMoney float64) string {
	return decimal.NewFromFloat(payMoney).StringFixed(2)
}

func getWaffoPancakeBuyerEmail(user *model.User) string {
	if user != nil && strings.TrimSpace(user.Email) != "" {
		return user.Email
	}
	return ""
}

// The admin config endpoints below accept typed-but-not-yet-saved creds in
// the body and fall back to persisted creds when the body is blank (see
// resolveWaffoPancakeAdminCreds). Only SaveWaffoPancake writes to OptionMap.

type saveWaffoPancakeRequest struct {
	MerchantID string `json:"merchant_id"`
	PrivateKey string `json:"private_key"`
	ReturnURL  string `json:"return_url"`
	StoreID    string `json:"store_id"`
	ProductID  string `json:"product_id"`
}

type createWaffoPancakePairRequest struct {
	MerchantID string `json:"merchant_id"`
	PrivateKey string `json:"private_key"`
	ReturnURL  string `json:"return_url"`
}

// SaveWaffoPancake atomically persists all five operator-controlled fields.
// Catalog / pair endpoints are transient — only this one writes the OptionMap.
func SaveWaffoPancake(c *gin.Context) {
	var req saveWaffoPancakeRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		paymentError(c, common.NewMessage("Invalid parameters"))
		return
	}
	if err := service.SaveWaffoPancakeConfig(
		c.Request.Context(),
		req.MerchantID,
		req.PrivateKey,
		req.ReturnURL,
		req.StoreID,
		req.ProductID,
	); err != nil {
		logger.LogError(c.Request.Context(), common.LogText(
			"Waffo Pancake failed to save config store_id=%q product_id=%q error=%q",
			req.StoreID, req.ProductID, err.Error(),
		))
		paymentError(c, common.NewMessage("Failed to save configuration"))
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"message": "success",
		"data": gin.H{
			"product_id": setting.WaffoPancakeProductID,
			"store_id":   setting.WaffoPancakeStoreID,
		},
	})
}

// resolveWaffoPancakeAdminCreds prefers body creds (typed-but-not-yet-saved
// values, for verification) and falls back to persisted creds when the body
// is blank (so returning admins don't have to re-paste the private key,
// which is stripped from GET /api/option/).
func resolveWaffoPancakeAdminCreds(bodyMerchantID, bodyPrivateKey string) (string, string) {
	m := strings.TrimSpace(bodyMerchantID)
	k := strings.TrimSpace(bodyPrivateKey)
	if m == "" && k == "" {
		return setting.WaffoPancakeMerchantID, setting.WaffoPancakePrivateKey
	}
	return m, k
}

// CreateWaffoPancakePair mints a Store + OnetimeProduct pair in one round-
// trip. Surfaces an orphan-store flag when the product half fails so the
// frontend can preselect / retry without losing context.
func CreateWaffoPancakePair(c *gin.Context) {
	var req createWaffoPancakePairRequest
	if c.Request.ContentLength > 0 {
		if err := c.ShouldBindJSON(&req); err != nil {
			paymentError(c, common.NewMessage("Invalid parameters"))
			return
		}
	}
	merchantID, privateKey := resolveWaffoPancakeAdminCreds(req.MerchantID, req.PrivateKey)
	if merchantID == "" || privateKey == "" {
		paymentError(c, common.NewMessage("Waffo Pancake credentials are not configured"))
		return
	}
	result, err := service.CreateWaffoPancakePrimaryPair(
		c.Request.Context(), merchantID, privateKey, req.ReturnURL,
	)
	if err != nil {
		orphan := result != nil && result.OrphanStore
		logger.LogError(c.Request.Context(), common.LogText(
			"Waffo Pancake failed to create store and product orphan_store=%t store_id=%q error=%q",
			orphan, func() string {
				if result == nil {
					return ""
				}
				return result.StoreID
			}(), err.Error(),
		))
		data := gin.H{"error": common.PublicError(err).Error()}
		if orphan {
			data["store_id"] = result.StoreID
			data["store_name"] = result.StoreName
			data["orphan_store"] = true
		}
		c.JSON(http.StatusOK, gin.H{"message": "error", "data": data})
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"message": "success",
		"data": gin.H{
			"store_id":     result.StoreID,
			"store_name":   result.StoreName,
			"product_id":   result.ProductID,
			"product_name": result.ProductName,
		},
	})
}

// ListWaffoPancakeCatalog returns the merchant's Stores + OnetimeProducts.
// Doubles as a credential probe (a successful 200 proves the resolved creds
// authenticate). See resolveWaffoPancakeAdminCreds for credential resolution.
func ListWaffoPancakeCatalog(c *gin.Context) {
	// Missing query creds mean "use persisted creds".
	merchantID, privateKey := resolveWaffoPancakeAdminCreds(
		strings.TrimSpace(c.Query("merchant_id")),
		strings.TrimSpace(c.Query("private_key")),
	)
	if merchantID == "" || privateKey == "" {
		paymentError(c, common.NewMessage("Waffo Pancake credentials are not configured"))
		return
	}
	catalog, err := service.ListWaffoPancakeCatalog(c.Request.Context(), merchantID, privateKey)
	if err != nil {
		logger.LogError(c.Request.Context(), common.LogText(
			"Waffo Pancake failed to fetch store and product catalog error=%q", err.Error(),
		))
		paymentError(c, common.NewMessage("Failed to fetch the catalog"))
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "success", "data": catalog})
}

type createWaffoPancakeSubscriptionProductRequest struct {
	Name   string `json:"name"`
	Amount string `json:"amount"`
}

// CreateWaffoPancakeSubscriptionProduct mints an OnetimeProduct (not
// SubscriptionProduct — see service.CreateWaffoPancakeProductForPlan)
// sized to a plan's `name` + `amount`, using persisted Pancake credentials
// + StoreID. Reads from the form, not the plan row, so newly-typed unsaved
// plans can mint a product too.
func CreateWaffoPancakeSubscriptionProduct(c *gin.Context) {
	var req createWaffoPancakeSubscriptionProductRequest
	if c.Request.ContentLength > 0 {
		if err := c.ShouldBindJSON(&req); err != nil {
			paymentError(c, common.NewMessage("Invalid parameters"))
			return
		}
	}
	if strings.TrimSpace(req.Name) == "" {
		paymentError(c, common.NewMessage("Plan name cannot be empty"))
		return
	}
	if strings.TrimSpace(req.Amount) == "" {
		paymentError(c, common.NewMessage("Plan price cannot be empty"))
		return
	}
	merchantID, privateKey := resolveWaffoPancakeAdminCreds("", "")
	storeID := strings.TrimSpace(setting.WaffoPancakeStoreID)
	if merchantID == "" || privateKey == "" || storeID == "" {
		paymentError(c, common.NewMessage("Waffo Pancake is not fully configured. Complete the gateway binding in payment settings first."))
		return
	}
	productID, err := service.CreateWaffoPancakeProductForPlan(
		c.Request.Context(),
		merchantID,
		privateKey,
		storeID,
		req.Name,
		req.Amount,
		setting.WaffoPancakeReturnURL,
	)
	if err != nil {
		logger.LogError(c.Request.Context(), common.LogText(
			"Waffo Pancake failed to create plan product store_id=%q name=%q amount=%q error=%q",
			storeID, req.Name, req.Amount, err.Error(),
		))
		paymentError(c, common.NewMessage("Failed to create the plan product"))
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"message": "success",
		"data": gin.H{
			"product_id":   productID,
			"product_name": req.Name,
			"store_id":     storeID,
		},
	})
}

// ListWaffoPancakeSubscriptionProductOptions returns the OnetimeProducts
// in the saved Pancake store, for the subscription-plan dropdown. The name
// reflects new-api's plan concept; under the hood it's still OnetimeProducts.
func ListWaffoPancakeSubscriptionProductOptions(c *gin.Context) {
	merchantID, privateKey := resolveWaffoPancakeAdminCreds("", "")
	storeID := strings.TrimSpace(setting.WaffoPancakeStoreID)
	if merchantID == "" || privateKey == "" || storeID == "" {
		paymentError(c, common.NewMessage("Waffo Pancake is not fully configured. Complete the gateway binding in payment settings first."))
		return
	}
	catalog, err := service.ListWaffoPancakeCatalog(c.Request.Context(), merchantID, privateKey)
	if err != nil {
		logger.LogError(c.Request.Context(), common.LogText(
			"Waffo Pancake failed to fetch subscription product list store_id=%q error=%q", storeID, err.Error(),
		))
		paymentError(c, common.NewMessage("Failed to fetch the product list"))
		return
	}
	products := []service.WaffoPancakeCatalogProduct{}
	for _, store := range catalog.Stores {
		if store.ID == storeID {
			products = store.OnetimeProducts
			break
		}
	}
	c.JSON(http.StatusOK, gin.H{
		"message": "success",
		"data": gin.H{
			"store_id": storeID,
			"products": products,
		},
	})
}

func getWaffoPancakeBuyerIdentity(user *model.User) string {
	if user == nil {
		return ""
	}
	return service.WaffoPancakeBuyerIdentityFromUserID(user.Id)
}

func RequestWaffoPancakePay(c *gin.Context) {
	if !isWaffoPancakeTopUpEnabled() {
		paymentError(c, common.NewMessage("Waffo Pancake configuration is incomplete"))
		return
	}

	var req WaffoPancakePayRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		paymentError(c, common.NewMessage("Invalid parameters"))
		return
	}
	minimum := getWaffoPancakeMinTopUp()
	if req.Amount < minimum {
		c.JSON(http.StatusOK, gin.H{"message": "error", "data": fmt.Sprintf("充值数量不能小于 %d", minimum)})
		return
	}
	id := c.GetInt("id")
	if rejectInvalidTopUpQuota(c, id, req.Amount) {
		return
	}

	user, err := model.GetUserById(id, false)
	if err != nil || user == nil {
		paymentError(c, common.NewMessage("User does not exist"))
		return
	}

	group, err := model.GetUserGroup(id, true)
	if err != nil {
		paymentError(c, common.NewMessage("Failed to get the user group"))
		return
	}

	promo, err := resolveTopUpPromo(id, req.PromoCode, req.Amount, model.PaymentMethodWaffoPancake)
	if err != nil {
		paymentError(c, err)
		return
	}
	adjust := promo.PriceAdjustment()
	price, err := getWaffoPancakeCheckoutPrice(c.Request.Context(), req.Amount, group, adjust)
	if err != nil {
		logger.LogError(c.Request.Context(), fmt.Sprintf("Waffo Pancake 获取商品价格失败 user_id=%d amount=%d error=%q", id, req.Amount, err.Error()))
		c.JSON(http.StatusOK, gin.H{"message": "error", "data": "获取 Waffo Pancake 商品价格失败"})
		return
	}
	if price.Money < 0.01 {
		c.JSON(http.StatusOK, gin.H{"message": "error", "data": "充值金额过低"})
		return
	}
	originalMoney := price.Money
	if adjust != nil {
		original, err := getWaffoPancakeCheckoutPrice(c.Request.Context(), req.Amount, group, nil)
		if err != nil {
			c.JSON(http.StatusOK, gin.H{"message": "error", "data": "获取 Waffo Pancake 商品价格失败"})
			return
		}
		originalMoney = original.Money
	}
	creditQuota, _ := getTopUpQuota(req.Amount)

	tradeNo := fmt.Sprintf("WAFFO_PANCAKE-%d-%d-%s", id, time.Now().UnixMilli(), randstr.String(6))
	topUp := &model.TopUp{
		UserId:          id,
		Amount:          normalizeWaffoPancakeTopUpAmount(req.Amount),
		Money:           price.Money,
		PaymentCurrency: price.Currency,
		TradeNo:         tradeNo,
		PaymentMethod:   model.PaymentMethodWaffoPancake,
		PaymentProvider: model.PaymentProviderWaffoPancake,
		CreateTime:      time.Now().Unix(),
		Status:          common.TopUpStatusPending,
	}
	if err := topUp.InsertWithPromo(promo.Reserve(int64(creditQuota), originalMoney, price.Money, price.Currency)); err != nil {
		logger.LogError(c.Request.Context(), common.LogText("Waffo Pancake failed to create top-up order user_id=%d trade_no=%s amount=%d error=%q", id, tradeNo, req.Amount, err.Error()))
		paymentError(c, promoOrderError(err, "Failed to create order"))
		return
	}

	expiresInSeconds := 45 * 60
	session, err := service.CreateWaffoPancakeCheckoutSession(c.Request.Context(), &service.WaffoPancakeCreateSessionParams{
		ProductID:               setting.WaffoPancakeProductID,
		Currency:                price.Currency,
		BuyerIdentity:           getWaffoPancakeBuyerIdentity(user),
		PriceSnapshot:           price.PriceSnapshot,
		BuyerEmail:              getWaffoPancakeBuyerEmail(user),
		ExpiresInSeconds:        &expiresInSeconds,
		OrderMerchantExternalID: tradeNo,
	})
	if err != nil {
		logger.LogError(c.Request.Context(), common.LogText("Waffo Pancake failed to create checkout session user_id=%d trade_no=%s error=%q", id, tradeNo, err.Error()))
		_ = model.FailPendingTopUp(topUp)
		paymentError(c, common.NewMessage("Failed to start payment"))
		return
	}
	_ = model.SaveTopUpPayURL(tradeNo, session.CheckoutURL, time.Now().Unix()+int64(expiresInSeconds)-60)
	logger.LogInfo(c.Request.Context(), common.LogText("Waffo Pancake top-up order created user_id=%d trade_no=%s session_id=%s amount=%d money=%.2f", id, tradeNo, session.SessionID, req.Amount, price.Money))

	c.JSON(http.StatusOK, gin.H{
		"message": "success",
		"data": gin.H{
			"checkout_url":     session.CheckoutURL,
			"session_id":       session.SessionID,
			"expires_at":       session.ExpiresAt,
			"order_id":         tradeNo,
			"token":            session.Token,
			"token_expires_at": session.TokenExpiresAt,
		},
	})
}

func WaffoPancakeWebhook(c *gin.Context) {
	if !isWaffoPancakeWebhookEnabled() {
		logger.LogWarn(c.Request.Context(), common.LogText("Waffo Pancake webhook rejected reason=webhook_disabled path=%q client_ip=%s", c.Request.RequestURI, c.ClientIP()))
		c.String(http.StatusForbidden, "webhook disabled")
		return
	}

	// :env splits test vs prod traffic at the routing layer — operator
	// registers each URL in the matching webhook slot in Pancake's dashboard.
	// We then enforce event.mode == expectedEnv to catch mis-registrations.
	expectedEnv := strings.TrimSpace(c.Param("env"))
	if expectedEnv != "test" && expectedEnv != "prod" {
		logger.LogWarn(c.Request.Context(), common.LogText(
			"Waffo Pancake webhook invalid env path segment env=%q path=%q client_ip=%s",
			expectedEnv, c.Request.RequestURI, c.ClientIP(),
		))
		c.String(http.StatusNotFound, "unknown env")
		return
	}

	bodyBytes, err := io.ReadAll(c.Request.Body)
	if err != nil {
		logger.LogError(c.Request.Context(), common.LogText("Waffo Pancake webhook failed to read request body path=%q client_ip=%s error=%q", c.Request.RequestURI, c.ClientIP(), err.Error()))
		c.String(http.StatusBadRequest, "bad request")
		return
	}

	signature := c.GetHeader("X-Waffo-Signature")
	logger.LogInfo(c.Request.Context(), common.LogText("Waffo Pancake webhook received request path=%q client_ip=%s signature=%q body=%q", c.Request.RequestURI, c.ClientIP(), signature, string(bodyBytes)))

	event, err := service.VerifyConfiguredWaffoPancakeWebhook(string(bodyBytes), signature)
	if err != nil {
		logger.LogWarn(c.Request.Context(), common.LogText("Waffo Pancake webhook signature verification failed path=%q client_ip=%s signature=%q body=%q error=%q", c.Request.RequestURI, c.ClientIP(), signature, string(bodyBytes), err.Error()))
		c.String(http.StatusUnauthorized, "invalid signature")
		return
	}

	if !strings.EqualFold(strings.TrimSpace(event.Mode), expectedEnv) {
		logger.LogError(c.Request.Context(), common.LogText(
			"Waffo Pancake webhook env mismatch expected=%q actual_mode=%q event_id=%s order_id=%s client_ip=%s",
			expectedEnv, event.Mode, event.ID, event.Data.OrderID, c.ClientIP(),
		))
		c.String(http.StatusOK, "OK")
		return
	}

	logger.LogInfo(c.Request.Context(), common.LogText("Waffo Pancake webhook signature verified event_type=%s event_id=%s order_id=%s client_ip=%s", event.NormalizedEventType(), event.ID, event.Data.OrderID, c.ClientIP()))
	if event.NormalizedEventType() != "order.completed" {
		c.String(http.StatusOK, "OK")
		return
	}

	// Dispatch by trade_no prefix. OrderMerchantExternalID = our trade_no;
	// OrderID is Pancake's internal ORD_* (logs only).
	rawTradeNo := strings.TrimSpace(event.Data.OrderMerchantExternalID)
	isSubscription := strings.HasPrefix(rawTradeNo, "WAFFO_PANCAKE_SUB-")

	if isSubscription {
		tradeNo, err := service.ResolveWaffoPancakeSubscriptionTradeNo(event)
		if err != nil {
			logger.LogError(c.Request.Context(), common.LogText(
				"Waffo Pancake webhook failed to resolve subscription order event_id=%s order_id=%s buyer_identity=%q client_ip=%s error=%q",
				event.ID, event.Data.OrderID, event.Data.MerchantProvidedBuyerIdentity, c.ClientIP(), err.Error(),
			))
			c.String(http.StatusInternalServerError, "retry")
			return
		}
		LockOrder(tradeNo)
		defer UnlockOrder(tradeNo)
		paymentAmount, err := decimal.NewFromString(strings.TrimSpace(event.Data.Amount))
		if err != nil || !paymentAmount.IsPositive() {
			logger.LogError(c.Request.Context(), fmt.Sprintf("Waffo Pancake 订阅回调金额无效 trade_no=%s event_id=%s order_id=%s amount=%q", tradeNo, event.ID, event.Data.OrderID, event.Data.Amount))
			c.String(http.StatusInternalServerError, "retry")
			return
		}
		settledMoney := paymentAmount.InexactFloat64()
		if math.IsNaN(settledMoney) || math.IsInf(settledMoney, 0) {
			logger.LogError(c.Request.Context(), fmt.Sprintf("Waffo Pancake 订阅回调金额超出范围 trade_no=%s event_id=%s order_id=%s amount=%q", tradeNo, event.ID, event.Data.OrderID, event.Data.Amount))
			c.String(http.StatusInternalServerError, "retry")
			return
		}
		if err := model.CompleteSubscriptionOrderWithPaymentAmount(tradeNo, string(bodyBytes), model.PaymentProviderWaffoPancake, "", settledMoney, event.Data.Currency); err != nil {
			logger.LogError(c.Request.Context(), common.LogText("Waffo Pancake subscription completion failed trade_no=%s event_id=%s order_id=%s client_ip=%s error=%q", tradeNo, event.ID, event.Data.OrderID, c.ClientIP(), err.Error()))
			c.String(http.StatusInternalServerError, "retry")
			return
		}
		logger.LogInfo(c.Request.Context(), common.LogText("Waffo Pancake subscription completed trade_no=%s event_id=%s order_id=%s client_ip=%s", tradeNo, event.ID, event.Data.OrderID, c.ClientIP()))
		c.String(http.StatusOK, "OK")
		return
	}

	tradeNo, err := service.ResolveWaffoPancakeTradeNo(event)
	if err != nil {
		// LogError (not LogWarn): covers order-not-found and buyer-identity
		// mismatch — both warrant human attention. 200 OK so Waffo doesn't
		// retry a permanently-unresolvable webhook.
		logger.LogError(c.Request.Context(), common.LogText(
			"Waffo Pancake webhook failed to resolve order event_id=%s order_id=%s buyer_identity=%q client_ip=%s error=%q",
			event.ID, event.Data.OrderID, event.Data.MerchantProvidedBuyerIdentity, c.ClientIP(), err.Error(),
		))
		c.String(http.StatusOK, "OK")
		return
	}

	LockOrder(tradeNo)
	defer UnlockOrder(tradeNo)

	paid, _ := strconv.ParseFloat(event.Data.Amount, 64)
	if err := model.RechargeWaffoPancake(tradeNo, model.PaidFiat{Amount: paid, Currency: event.Data.Currency}); err != nil {
		logger.LogError(c.Request.Context(), common.LogText("Waffo Pancake top-up processing failed trade_no=%s event_id=%s order_id=%s client_ip=%s error=%q", tradeNo, event.ID, event.Data.OrderID, c.ClientIP(), err.Error()))
		c.String(http.StatusInternalServerError, "retry")
		return
	}

	logger.LogInfo(c.Request.Context(), common.LogText("Waffo Pancake top-up succeeded trade_no=%s event_id=%s order_id=%s client_ip=%s", tradeNo, event.ID, event.Data.OrderID, c.ClientIP()))
	c.String(http.StatusOK, "OK")
}
