package controller

import (
	"bytes"
	"io"
	"net/http"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/logger"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/setting"
	"github.com/gin-gonic/gin"
	"github.com/thanhpk/randstr"
)

type SubscriptionCreemPayRequest struct {
	Multiplier          int    `json:"multiplier"`
	PlanId              int    `json:"plan_id"`
	RenewSubscriptionId int    `json:"renew_subscription_id"`
	PromoCode           string `json:"promo_code"`
}

func SubscriptionRequestCreemPay(c *gin.Context) {
	if !requirePaymentCompliance(c) {
		return
	}

	var req SubscriptionCreemPayRequest

	// Keep body for debugging consistency (like RequestCreemPay)
	bodyBytes, err := io.ReadAll(c.Request.Body)
	if err != nil {
		logger.LogError(c.Request.Context(), common.LogText("Creem failed to read subscription payment request error=%q", err.Error()))
		c.JSON(http.StatusOK, gin.H{"message": "error", "data": "read query error"})
		return
	}
	c.Request.Body = io.NopCloser(bytes.NewReader(bodyBytes))

	if err := c.ShouldBindJSON(&req); err != nil || req.PlanId <= 0 {
		paymentError(c, common.NewMessage("Invalid parameters"))
		return
	}

	userId := c.GetInt("id")
	// Creem sells fixed products, so only bonus codes get through here.
	checkout, err := prepareSubscriptionCheckout(userId, req.PlanId, req.Multiplier, req.RenewSubscriptionId, req.PromoCode, model.PaymentMethodCreem)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	plan := checkout.plan
	product, err := resolveSubscriptionCreemCheckout(c.Request.Context(), plan)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	if err := validateSubscriptionPaymentMinimum(product.Price, product.Currency, model.PaymentMethodCreem, ""); err != nil {
		common.ApiError(c, err)
		return
	}
	if setting.CreemWebhookSecret == "" && !setting.CreemTestMode {
		common.ApiErrorT(c, "Creem webhook is not configured")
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

	reference := "sub-creem-ref-" + randstr.String(6)
	referenceId := "sub_ref_" + common.Sha1([]byte(reference+time.Now().String()+user.Username))

	// create pending order first
	order := &model.SubscriptionOrder{
		UserId:          userId,
		PlanId:          plan.Id,
		Multiplier:      plan.UsageMultiplier,
		Money:           product.Price,
		PaymentCurrency: product.Currency,
		TradeNo:         referenceId,
		PaymentMethod:   model.PaymentMethodCreem,
		PaymentProvider: model.PaymentProviderCreem,
		CreateTime:      time.Now().Unix(),
		Status:          common.TopUpStatusPending,
	}
	checkout.opts.Apply(order)
	if err := order.InsertWithPromo(checkout.reserve(product.Price, product.Price, product.Currency)); err != nil {
		common.ApiError(c, err)
		return
	}

	// Reuse Creem checkout generator by building a lightweight product reference.
	checkoutUrl, err := genCreemLink(c.Request.Context(), referenceId, product, user.Email, user.Username)
	if err != nil {
		_ = model.FailPendingSubscriptionOrder(order)
		logger.LogError(c.Request.Context(), common.LogText("Creem failed to create subscription payment link trade_no=%s product_id=%s error=%q", referenceId, product.ProductId, err.Error()))
		paymentError(c, common.NewMessage("Failed to start payment"))
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"message": "success",
		"data": gin.H{
			"checkout_url": checkoutUrl,
			"order_id":     referenceId,
		},
	})
}
