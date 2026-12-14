package controller

import (
	"net/http"
	"strings"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/logger"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/setting"
	"github.com/gin-gonic/gin"
	"github.com/stripe/stripe-go/v81"
)

type SubscriptionStripePayRequest struct {
	Multiplier int `json:"multiplier"`
	PlanId     int `json:"plan_id"`
}

func SubscriptionRequestStripePay(c *gin.Context) {
	if !requirePaymentCompliance(c) {
		return
	}

	var req SubscriptionStripePayRequest
	if err := c.ShouldBindJSON(&req); err != nil || req.PlanId <= 0 {
		common.ApiErrorT(c, "Invalid parameters")
		return
	}

	plan, err := model.GetSubscriptionPlanTier(req.PlanId, req.Multiplier)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	if !plan.Enabled {
		common.ApiErrorT(c, "Subscription plan is not enabled")
		return
	}
	if !strings.HasPrefix(setting.StripeApiSecret, "sk_") && !strings.HasPrefix(setting.StripeApiSecret, "rk_") {
		common.ApiErrorT(c, "Stripe is not configured or key is invalid")
		return
	}
	if setting.StripeWebhookSecret == "" {
		common.ApiErrorT(c, "Stripe webhook is not configured")
		return
	}
	price, err := resolveSubscriptionStripeCheckout(c.Request.Context(), plan)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	if err := validateSubscriptionPaymentMinimum(price.Amount, price.Currency, model.PaymentMethodStripe, ""); err != nil {
		common.ApiError(c, err)
		return
	}

	userId := c.GetInt("id")
	user, err := model.GetUserById(userId, false)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	if user == nil {
		common.ApiErrorT(c, "User does not exist")
		return
	}

	if err := model.CheckSubscriptionPurchaseCapacity(nil, userId, plan); err != nil {
		common.ApiError(c, err)
		return
	}

	// Stripe binds the order to the Checkout Session it creates: the webhook
	// finds the order by the session ID, never by a payer-supplied reference.
	var checkout *stripe.CheckoutSession
	if strings.TrimSpace(plan.StripePriceId) != "" {
		params := &stripe.CheckoutSessionParams{
			SuccessURL: stripe.String(paymentReturnPath("/wallet")),
			CancelURL:  stripe.String(paymentReturnPath("/wallet")),
			LineItems: []*stripe.CheckoutSessionLineItemParams{
				{
					Price:    stripe.String(plan.StripePriceId),
					Quantity: stripe.Int64(1),
				},
			},
			Mode: stripe.String(string(stripe.CheckoutSessionModeSubscription)),
		}
		checkout, err = createStripeCheckoutSession(params, user.StripeCustomer, user.Email)
	} else {
		checkout, err = createStripeAmountSession(user.StripeCustomer, user.Email, price.Amount, plan.Title, "", "")
	}
	if err != nil {
		logger.LogError(c.Request.Context(), common.LogText("Stripe failed to create subscription payment link user_id=%d plan_id=%d error=%q", userId, plan.Id, err.Error()))
		paymentError(c, common.NewMessage("Failed to start payment"))
		return
	}

	order := &model.SubscriptionOrder{
		UserId:          userId,
		PlanId:          plan.Id,
		Multiplier:      plan.UsageMultiplier,
		Money:           price.Amount,
		PaymentCurrency: price.Currency,
		TradeNo:         stripeTradeNo(checkout.ID),
		PaymentMethod:   model.PaymentMethodStripe,
		PaymentProvider: model.PaymentProviderStripe,
		CreateTime:      time.Now().Unix(),
		Status:          common.TopUpStatusPending,
	}
	if err := order.Insert(); err != nil {
		common.ApiError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"message": "success",
		"data": gin.H{
			"pay_link": checkout.URL,
		},
	})
}
