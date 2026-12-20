package controller

import (
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/logger"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/service"
	"github.com/QuantumNous/new-api/setting"
	"github.com/gin-gonic/gin"
	"github.com/thanhpk/randstr"
)

type SubscriptionWaffoPancakePayRequest struct {
	Multiplier          int    `json:"multiplier"`
	PlanId              int    `json:"plan_id"`
	RenewSubscriptionId int    `json:"renew_subscription_id"`
	PromoCode           string `json:"promo_code"`
}

func SubscriptionRequestWaffoPancakePay(c *gin.Context) {
	if !requirePaymentCompliance(c) {
		return
	}

	var req SubscriptionWaffoPancakePayRequest
	if err := c.ShouldBindJSON(&req); err != nil || req.PlanId <= 0 {
		common.ApiErrorT(c, "Invalid parameters")
		return
	}

	userId := c.GetInt("id")
	checkout, err := prepareSubscriptionCheckout(userId, req.PlanId, req.Multiplier, req.RenewSubscriptionId, req.PromoCode, model.PaymentMethodWaffoPancake)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	plan := checkout.plan
	// A plan with its own Pancake product charges that product's price, so a
	// discount only reaches plans priced through the gateway product.
	price, err := resolveSubscriptionPancakePrice(c.Request.Context(), checkout.priced)
	if err != nil {
		common.ApiErrorMsg(c, "获取 Waffo Pancake 商品价格失败")
		return
	}
	originalPrice := price
	if checkout.opts.Promo.IsDiscount() {
		if originalPrice, err = resolveSubscriptionPancakePrice(c.Request.Context(), plan); err != nil {
			common.ApiErrorMsg(c, "获取 Waffo Pancake 商品价格失败")
			return
		}
	}
	if err := validateSubscriptionPaymentMinimum(price.Amount, price.Currency, model.PaymentMethodWaffoPancake, ""); err != nil {
		common.ApiError(c, err)
		return
	}
	// Plan targets its own Pancake product, so we only require credentials
	// here — not the gateway-level WaffoPancakeProductID.
	if strings.TrimSpace(setting.WaffoPancakeMerchantID) == "" ||
		strings.TrimSpace(setting.WaffoPancakePrivateKey) == "" {
		common.ApiErrorT(c, "Waffo Pancake is not configured or key is invalid")
		return
	}
	user, err := model.GetUserById(userId, false)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	if user == nil {
		common.ApiErrorT(c, "User does not exist")
		return
	}

	// WAFFO_PANCAKE_SUB- prefix (vs. wallet's WAFFO_PANCAKE-) drives webhook
	// dispatch in WaffoPancakeWebhook.
	tradeNo := fmt.Sprintf("WAFFO_PANCAKE_SUB-%d-%d-%s", userId, time.Now().UnixMilli(), randstr.String(6))

	order := &model.SubscriptionOrder{
		UserId:          userId,
		PlanId:          plan.Id,
		Multiplier:      plan.UsageMultiplier,
		Money:           price.Amount,
		PaymentCurrency: price.Currency,
		TradeNo:         tradeNo,
		PaymentMethod:   model.PaymentMethodWaffoPancake,
		PaymentProvider: model.PaymentProviderWaffoPancake,
		CreateTime:      time.Now().Unix(),
		Status:          common.TopUpStatusPending,
	}
	checkout.opts.Apply(order)
	if err := order.InsertWithPromo(checkout.reserve(originalPrice.Amount, price.Amount, price.Currency)); err != nil {
		logger.LogError(c.Request.Context(), common.LogText("Waffo Pancake failed to create subscription order user_id=%d plan_id=%d trade_no=%s error=%q", userId, plan.Id, tradeNo, err.Error()))
		paymentError(c, promoOrderError(err, "Failed to create order"))
		return
	}

	expiresInSeconds := 45 * 60
	session, err := service.CreateWaffoPancakeCheckoutSession(c.Request.Context(), &service.WaffoPancakeCreateSessionParams{
		ProductID:               price.ProductID,
		PriceSnapshot:           price.Snapshot,
		Currency:                price.Currency,
		BuyerIdentity:           service.WaffoPancakeBuyerIdentityFromUserID(user.Id),
		BuyerEmail:              getWaffoPancakeBuyerEmail(user),
		ExpiresInSeconds:        &expiresInSeconds,
		OrderMerchantExternalID: tradeNo,
	})
	if err != nil {
		logger.LogError(c.Request.Context(), common.LogText("Waffo Pancake failed to create subscription checkout session user_id=%d plan_id=%d trade_no=%s error=%q", userId, plan.Id, tradeNo, err.Error()))
		_ = model.FailPendingSubscriptionOrder(order)
		paymentError(c, common.NewMessage("Failed to start payment"))
		return
	}
	logger.LogInfo(c.Request.Context(), common.LogText("Waffo Pancake subscription order created user_id=%d plan_id=%d trade_no=%s session_id=%s money=%.2f", userId, plan.Id, tradeNo, session.SessionID, price.Amount))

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
