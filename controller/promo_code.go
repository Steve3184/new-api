package controller

import (
	"context"
	"errors"
	"math"
	"strconv"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/service"
	"github.com/QuantumNous/new-api/setting"
	"github.com/QuantumNous/new-api/setting/operation_setting"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// promoDiscountGateways are the gateways whose price can carry a discount
// only under some configurations; every other gateway computes its price on
// the server and always can.
var promoDiscountGateways = []string{model.PaymentMethodStripe, model.PaymentMethodCreem, model.PaymentMethodWaffoPancake}

// promoMethodSupported reports whether a code of mode can be used with method.
// A bonus leaves the price alone, so every method takes it. A discount needs a
// price computed per order: Creem sells fixed products, a Stripe top-up
// charges a fixed Price ID and credits the stored money, and Pancake can be
// set to charge its configured product price.
func promoMethodSupported(mode string, scope string, method string, plan *model.SubscriptionPlan) bool {
	if mode != model.PromoModeDiscount {
		return true
	}
	switch method {
	case model.PaymentMethodCreem:
		return false
	case model.PaymentMethodStripe:
		return scope == model.PromoScopeSubscription && plan != nil && strings.TrimSpace(plan.StripePriceId) == ""
	case model.PaymentMethodWaffoPancake:
		if scope == model.PromoScopeSubscription {
			return plan != nil && strings.TrimSpace(plan.WaffoPancakeProductId) == ""
		}
		return !setting.WaffoPancakeUseConfiguredProductPrice
	}
	return true
}

// resolvePromoCheckout evaluates a promo code for an order paid with method.
// It returns nil when the amount-tier discount is the better deal, so the
// order goes ahead without the code.
func resolvePromoCheckout(input model.PromoCheckoutInput, method string, plan *model.SubscriptionPlan) (*model.PromoCheckout, error) {
	checkout, err := model.EvaluatePromoCode(input)
	if err != nil {
		return nil, err
	}
	if !checkout.Applied {
		return nil, nil
	}
	if !promoMethodSupported(checkout.Promo.Mode, input.Scope, method, plan) {
		return nil, model.ErrPromoCodeMethod
	}
	return checkout, nil
}

// resolveTopUpPromo evaluates the promo code of a wallet top-up of amount; nil
// without a code.
func resolveTopUpPromo(userId int, code string, amount int64, method string) (*model.PromoCheckout, error) {
	if strings.TrimSpace(code) == "" {
		return nil, nil
	}
	value, err := getTopUpQuota(amount)
	if err != nil {
		return nil, err
	}
	return resolvePromoCheckout(model.PromoCheckoutInput{
		UserId:          userId,
		Code:            code,
		Scope:           model.PromoScopeTopUp,
		OrderValueQuota: int64(value),
		TierDiscount:    model.AmountTierDiscount(amount),
	}, method, nil)
}

// promoOrderError answers an order insert that failed: a promo code refusal
// is shown to the user, anything else is a generic failure.
func promoOrderError(err error, fallback string) error {
	if model.IsPromoCodeError(err) {
		return err
	}
	return common.NewMessage(fallback)
}

func findCreemProduct(productId string) (*CreemProduct, error) {
	var products []CreemProduct
	if err := common.UnmarshalJsonStr(setting.CreemProducts, &products); err != nil {
		return nil, common.NewMessage("Product configuration error")
	}
	for _, product := range products {
		if product.ProductId == productId {
			return &product, nil
		}
	}
	return nil, common.NewMessage("Product does not exist")
}

// subscriptionCheckout is a subscription purchase or renewal ready to price.
type subscriptionCheckout struct {
	// plan is the usage tier at its list price; priced carries the discount.
	plan   *model.SubscriptionPlan
	priced *model.SubscriptionPlan
	opts   model.SubscriptionCheckoutOptions
}

// prepareSubscriptionCheckout loads the tier of a subscription checkout,
// checks that the user may buy it (or renew renewSubscriptionId) and applies
// the promo code for method.
func prepareSubscriptionCheckout(userId, planId, multiplier, renewSubscriptionId int, promoCode, method string) (*subscriptionCheckout, error) {
	plan, err := model.GetSubscriptionPlanTier(planId, multiplier)
	if err != nil {
		return nil, err
	}
	if !plan.Enabled {
		return nil, common.NewMessage("Subscription plan is not enabled")
	}
	if err := model.CheckSubscriptionCheckout(userId, plan, renewSubscriptionId); err != nil {
		return nil, err
	}
	opts := model.SubscriptionCheckoutOptions{RenewSubscriptionId: renewSubscriptionId}
	if strings.TrimSpace(promoCode) != "" {
		value, err := model.SubscriptionPriceQuota(plan.PriceAmount)
		if err != nil {
			return nil, err
		}
		opts.Promo, err = resolvePromoCheckout(model.PromoCheckoutInput{
			UserId:          userId,
			Code:            promoCode,
			Scope:           model.PromoScopeSubscription,
			OrderValueQuota: int64(value),
			TierDiscount:    1,
			PlanId:          plan.Id,
		}, method, plan)
		if err != nil {
			return nil, err
		}
	}
	return &subscriptionCheckout{plan: plan, priced: opts.PricedPlan(plan), opts: opts}, nil
}

// reserve prepares the reservation of the checkout's order, priced at
// payable with original the price without the code.
func (s *subscriptionCheckout) reserve(original float64, payable float64, currency string) *model.PromoReservation {
	return s.opts.Promo.Reserve(0, original, payable, currency)
}

type promoQuoteRequest struct {
	Code                string `json:"code"`
	Scope               string `json:"scope"`
	Amount              int64  `json:"amount"`
	PaymentMethod       string `json:"payment_method"`
	EpayGatewayID       string `json:"epay_gateway"`
	ProductID           string `json:"product_id"`
	PlanID              int    `json:"plan_id"`
	Multiplier          int    `json:"multiplier"`
	RenewSubscriptionID int    `json:"renew_subscription_id"`
}

type promoQuoteResponse struct {
	Code                    string          `json:"code"`
	Name                    string          `json:"name"`
	Mode                    string          `json:"mode"`
	ValueType               string          `json:"value_type"`
	Percent                 float64         `json:"percent"`
	FixedQuota              int64           `json:"fixed_quota"`
	MaxQuota                int64           `json:"max_quota"`
	MinOrderQuota           int64           `json:"min_order_quota"`
	StackWithAmountDiscount bool            `json:"stack_with_amount_discount"`
	Applied                 bool            `json:"applied"`
	Reason                  *common.Message `json:"reason,omitempty"`
	AmountDiscountDropped   bool            `json:"amount_discount_dropped"`
	OrderValueQuota         int64           `json:"order_value_quota"`
	DiscountQuota           int64           `json:"discount_quota"`
	EstimatedBonusQuota     int64           `json:"estimated_bonus_quota"`
	MethodSupported         bool            `json:"method_supported"`
	UnsupportedMethods      []string        `json:"unsupported_methods"`
	OriginalAmount          string          `json:"original_amount,omitempty"`
	PayableAmount           string          `json:"payable_amount,omitempty"`
	Currency                string          `json:"currency,omitempty"`
}

func newPromoQuoteResponse(checkout *model.PromoCheckout, scope string, method string, plan *model.SubscriptionPlan) *promoQuoteResponse {
	promo := checkout.Promo
	response := &promoQuoteResponse{
		Code:                    promo.Code,
		Name:                    promo.Name,
		Mode:                    promo.Mode,
		ValueType:               promo.ValueType,
		Percent:                 promo.Percent,
		FixedQuota:              promo.FixedQuota,
		MaxQuota:                promo.MaxQuota,
		MinOrderQuota:           promo.MinOrderQuota,
		StackWithAmountDiscount: promo.StackWithAmountDiscount,
		Applied:                 checkout.Applied,
		Reason:                  checkout.Reason,
		AmountDiscountDropped:   checkout.Applied && checkout.SkipAmountDiscount,
		OrderValueQuota:         checkout.OrderValueQuota,
		DiscountQuota:           checkout.DiscountQuota,
		EstimatedBonusQuota:     checkout.EstimatedBonusQuota,
		MethodSupported:         method == "" || promoMethodSupported(promo.Mode, scope, method, plan),
		UnsupportedMethods:      []string{},
	}
	for _, gateway := range promoDiscountGateways {
		if !promoMethodSupported(promo.Mode, scope, gateway, plan) {
			response.UnsupportedMethods = append(response.UnsupportedMethods, gateway)
		}
	}
	return response
}

// topUpCheckoutPrice is the price, before order creation, of a wallet top-up
// of amount paid with method, as the matching pay endpoint will charge it.
func topUpCheckoutPrice(ctx context.Context, method string, gatewayID string, amount int64, group string, adjust *model.PromoPriceAdjustment) (float64, string, error) {
	switch method {
	case model.PaymentMethodStripe:
		return getStripePayMoney(float64(amount), group, adjust), "USD", nil
	case model.PaymentMethodWaffo:
		return getWaffoPayMoney(float64(amount), group, adjust), getWaffoCurrency(), nil
	case model.PaymentMethodWaffoPancake:
		price, err := getWaffoPancakeCheckoutPrice(ctx, amount, group, adjust)
		if err != nil {
			return 0, "", common.NewMessage("Failed to load the Waffo Pancake price")
		}
		return price.Money, price.Currency, nil
	case model.PaymentMethodMonero:
		quote, err := service.QuoteMoneroPayMoneyWithPromo(amount, group, adjust)
		if err != nil {
			return 0, "", err
		}
		return quote.InexactFloat64(), "USD", nil
	case model.PaymentMethodNowPayments:
		quote, err := service.QuoteNowPaymentsTopUpPriceWithPromo(amount, group, adjust)
		if err != nil {
			return 0, "", err
		}
		return quote.InexactFloat64(), "USD", nil
	}
	if operation_setting.GetPayMethodForGateway(method, gatewayID) == nil {
		return 0, "", common.NewMessage("Payment method does not exist")
	}
	return getEpayPayMoney(amount, group, method, gatewayID, adjust), "CNY", nil
}

func formatPromoQuoteAmount(amount float64) string {
	if math.IsNaN(amount) || math.IsInf(amount, 0) {
		return ""
	}
	return strconv.FormatFloat(amount, 'f', 2, 64)
}

// QuotePromoCode checks a promo code against the order the user is about to
// place and returns its effect, with the price for payment_method when given.
func QuotePromoCode(c *gin.Context) {
	if !requirePaymentCompliance(c) {
		return
	}
	var req promoQuoteRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		common.ApiErrorT(c, "Invalid parameters")
		return
	}
	userId := c.GetInt("id")
	switch req.Scope {
	case model.PromoScopeTopUp:
		quotePromoTopUp(c, userId, &req)
	case model.PromoScopeSubscription:
		quotePromoSubscription(c, userId, &req)
	default:
		common.ApiErrorT(c, "Invalid parameters")
	}
}

func quotePromoTopUp(c *gin.Context, userId int, req *promoQuoteRequest) {
	input := model.PromoCheckoutInput{UserId: userId, Code: req.Code, Scope: model.PromoScopeTopUp, TierDiscount: 1}
	var creemProduct *CreemProduct
	if req.PaymentMethod == model.PaymentMethodCreem {
		product, err := findCreemProduct(req.ProductID)
		if err != nil {
			common.ApiError(c, err)
			return
		}
		creemProduct = product
		input.OrderValueQuota = product.Quota
	} else {
		if req.Amount <= 0 {
			common.ApiErrorT(c, "Invalid top-up amount")
			return
		}
		value, err := validateTopUpQuota(req.Amount)
		if err != nil {
			common.ApiError(c, err)
			return
		}
		input.OrderValueQuota = int64(value)
		input.TierDiscount = model.AmountTierDiscount(req.Amount)
	}
	checkout, err := model.EvaluatePromoCode(input)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	response := newPromoQuoteResponse(checkout, model.PromoScopeTopUp, req.PaymentMethod, nil)
	if req.PaymentMethod == "" {
		common.ApiSuccess(c, response)
		return
	}
	if creemProduct != nil {
		response.OriginalAmount = formatPromoQuoteAmount(creemProduct.Price)
		response.PayableAmount = response.OriginalAmount
		response.Currency = creemProduct.Currency
		common.ApiSuccess(c, response)
		return
	}
	group, err := model.GetUserGroup(userId, true)
	if err != nil {
		common.ApiErrorT(c, "Failed to get the user group")
		return
	}
	original, currency, err := topUpCheckoutPrice(c.Request.Context(), req.PaymentMethod, req.EpayGatewayID, req.Amount, group, nil)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	payable := original
	if adjust := checkout.PriceAdjustment(); adjust != nil && response.MethodSupported {
		if payable, _, err = topUpCheckoutPrice(c.Request.Context(), req.PaymentMethod, req.EpayGatewayID, req.Amount, group, adjust); err != nil {
			common.ApiError(c, err)
			return
		}
	}
	response.OriginalAmount = formatPromoQuoteAmount(original)
	response.PayableAmount = formatPromoQuoteAmount(payable)
	response.Currency = currency
	common.ApiSuccess(c, response)
}

func quotePromoSubscription(c *gin.Context, userId int, req *promoQuoteRequest) {
	if req.PlanID <= 0 {
		common.ApiErrorT(c, "Invalid parameters")
		return
	}
	plan, err := model.GetSubscriptionPlanTier(req.PlanID, req.Multiplier)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	if !plan.Enabled {
		common.ApiErrorT(c, "Subscription plan is not enabled")
		return
	}
	if err := model.CheckSubscriptionCheckout(userId, plan, req.RenewSubscriptionID); err != nil {
		common.ApiError(c, err)
		return
	}
	value, err := model.SubscriptionPriceQuota(plan.PriceAmount)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	checkout, err := model.EvaluatePromoCode(model.PromoCheckoutInput{
		UserId:          userId,
		Code:            req.Code,
		Scope:           model.PromoScopeSubscription,
		OrderValueQuota: int64(value),
		TierDiscount:    1,
		PlanId:          plan.Id,
	})
	if err != nil {
		common.ApiError(c, err)
		return
	}
	response := newPromoQuoteResponse(checkout, model.PromoScopeSubscription, req.PaymentMethod, plan)
	if req.PaymentMethod == "" {
		common.ApiSuccess(c, response)
		return
	}
	original, err := quoteSubscriptionCheckout(c.Request.Context(), plan, req.PaymentMethod, req.EpayGatewayID)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	payable := original
	if checkout.IsDiscount() && response.MethodSupported {
		opts := model.SubscriptionCheckoutOptions{Promo: checkout}
		if payable, err = quoteSubscriptionCheckout(c.Request.Context(), opts.PricedPlan(plan), req.PaymentMethod, req.EpayGatewayID); err != nil {
			common.ApiError(c, err)
			return
		}
	}
	response.OriginalAmount = formatPromoQuoteAmount(original.Amount)
	response.PayableAmount = formatPromoQuoteAmount(payable.Amount)
	response.Currency = payable.Currency
	common.ApiSuccess(c, response)
}

type promoCodeRequest struct {
	model.PromoCode
	// PerUserLimit is a pointer so a request that leaves it out gets the
	// default of one use per user.
	PerUserLimit *int `json:"per_user_limit"`
}

func promoCodeIdParam(c *gin.Context) (int, bool) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil || id <= 0 {
		common.ApiErrorT(c, "Invalid parameters")
		return 0, false
	}
	return id, true
}

func promoCodeError(c *gin.Context, err error) {
	if errors.Is(err, gorm.ErrRecordNotFound) {
		common.ApiErrorT(c, "Promo code not found")
		return
	}
	common.ApiError(c, err)
}

func GetPromoCodes(c *gin.Context) {
	pageInfo := common.GetPageQuery(c)
	status, _ := strconv.Atoi(c.Query("status"))
	promos, total, err := model.SearchPromoCodes(c.Query("keyword"), status, pageInfo)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	pageInfo.SetTotal(int(total))
	pageInfo.SetItems(promos)
	common.ApiSuccess(c, pageInfo)
}

func GetPromoCode(c *gin.Context) {
	id, ok := promoCodeIdParam(c)
	if !ok {
		return
	}
	promo, err := model.GetPromoCodeById(id)
	if err != nil {
		promoCodeError(c, err)
		return
	}
	common.ApiSuccess(c, promo)
}

func AddPromoCode(c *gin.Context) {
	var req promoCodeRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		common.ApiErrorT(c, "Invalid parameters")
		return
	}
	promo := req.PromoCode
	promo.PerUserLimit = 1
	if req.PerUserLimit != nil {
		promo.PerUserLimit = *req.PerUserLimit
	}
	promo.CreatedBy = c.GetInt("id")
	if err := model.CreatePromoCode(&promo); err != nil {
		promoCodeError(c, err)
		return
	}
	recordManageAudit(c, "promo.create", map[string]any{"id": promo.Id, "code": promo.Code, "mode": promo.Mode})
	common.ApiSuccess(c, promo)
}

func UpdatePromoCode(c *gin.Context) {
	var req promoCodeRequest
	if err := c.ShouldBindJSON(&req); err != nil || req.Id <= 0 {
		common.ApiErrorT(c, "Invalid parameters")
		return
	}
	current, err := model.GetPromoCodeById(req.Id)
	if err != nil {
		promoCodeError(c, err)
		return
	}
	if c.Query("status_only") != "" {
		if err := model.UpdatePromoCodeStatus(req.Id, req.Status); err != nil {
			promoCodeError(c, err)
			return
		}
		recordManageAudit(c, "promo.update", map[string]any{"id": current.Id, "code": current.Code})
		common.ApiSuccess(c, nil)
		return
	}
	promo := req.PromoCode
	promo.PerUserLimit = current.PerUserLimit
	if req.PerUserLimit != nil {
		promo.PerUserLimit = *req.PerUserLimit
	}
	if err := model.UpdatePromoCode(&promo); err != nil {
		promoCodeError(c, err)
		return
	}
	recordManageAudit(c, "promo.update", map[string]any{"id": promo.Id, "code": promo.Code})
	common.ApiSuccess(c, nil)
}

func DeletePromoCode(c *gin.Context) {
	id, ok := promoCodeIdParam(c)
	if !ok {
		return
	}
	promo, err := model.DeletePromoCode(id)
	if err != nil {
		promoCodeError(c, err)
		return
	}
	recordManageAudit(c, "promo.delete", map[string]any{"id": promo.Id, "code": promo.Code})
	common.ApiSuccess(c, nil)
}

func GetPromoCodeUsages(c *gin.Context) {
	id, ok := promoCodeIdParam(c)
	if !ok {
		return
	}
	pageInfo := common.GetPageQuery(c)
	usages, total, summary, err := model.GetPromoCodeUsages(id, pageInfo)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	common.ApiSuccess(c, gin.H{
		"items":     usages,
		"total":     total,
		"page":      pageInfo.GetPage(),
		"page_size": pageInfo.GetPageSize(),
		"summary":   summary,
	})
}
