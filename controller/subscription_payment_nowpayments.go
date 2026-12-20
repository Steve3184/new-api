package controller

import (
	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/service"
	"github.com/gin-gonic/gin"
)

type SubscriptionNowPaymentsPayRequest struct {
	PlanID              int    `json:"plan_id"`
	Multiplier          int    `json:"multiplier"`
	PayCurrency         string `json:"pay_currency"`
	RenewSubscriptionId int    `json:"renew_subscription_id"`
	PromoCode           string `json:"promo_code"`
}

func SubscriptionRequestNowPaymentsPay(c *gin.Context) {
	if !requirePaymentCompliance(c) {
		return
	}
	var request SubscriptionNowPaymentsPayRequest
	if err := c.ShouldBindJSON(&request); err != nil || request.PlanID <= 0 {
		common.ApiErrorMsg(c, "invalid NOWPayments subscription request")
		return
	}
	checkout, err := prepareSubscriptionCheckout(c.GetInt("id"), request.PlanID, request.Multiplier, request.RenewSubscriptionId, request.PromoCode, model.PaymentMethodNowPayments)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	invoice, err := service.CreateNowPaymentsSubscriptionWithOptions(c.Request.Context(), c.GetInt("id"), request.PlanID, request.Multiplier, request.PayCurrency, checkout.opts)
	if err != nil {
		if model.IsPromoCodeError(err) {
			common.ApiError(c, err)
			return
		}
		common.ApiErrorMsg(c, err.Error())
		return
	}
	common.ApiSuccess(c, invoice)
}
