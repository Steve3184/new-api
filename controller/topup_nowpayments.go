package controller

import (
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/logger"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/service"
	"github.com/gin-gonic/gin"
	"github.com/shopspring/decimal"
)

type NowPaymentsPayRequest struct {
	Amount      int64  `json:"amount"`
	PayCurrency string `json:"pay_currency"`
	PromoCode   string `json:"promo_code"`
}

func RequestNowPaymentsPay(c *gin.Context) {
	var request NowPaymentsPayRequest
	if err := c.ShouldBindJSON(&request); err != nil {
		common.ApiErrorMsg(c, "invalid NOWPayments payment request")
		return
	}
	promo, err := resolveTopUpPromo(c.GetInt("id"), request.PromoCode, request.Amount, model.PaymentMethodNowPayments)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	invoice, err := service.CreateNowPaymentsTopUpWithPromo(c.Request.Context(), c.GetInt("id"), request.Amount, request.PayCurrency, promo)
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

// RequestNowPaymentsAmount quotes the USD price of a NOWPayments top-up, in
// the same response shape as the other top-up amount endpoints.
func RequestNowPaymentsAmount(c *gin.Context) {
	var request NowPaymentsPayRequest
	if err := c.ShouldBindJSON(&request); err != nil {
		paymentError(c, common.NewMessage("Invalid parameters"))
		return
	}
	group, err := model.GetUserGroup(c.GetInt("id"), true)
	if err != nil {
		paymentError(c, common.NewMessage("Failed to get the user group"))
		return
	}
	price, err := service.QuoteNowPaymentsTopUpPrice(request.Amount, group)
	if err != nil {
		common.ApiErrorMsg(c, err.Error())
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "success", "data": price.String()})
}

type NowPaymentsEstimateRequest struct {
	PriceAmount string `json:"price_amount"`
	PayCurrency string `json:"pay_currency"`
}

// maxNowPaymentsEstimateUSD bounds estimates to plausible checkout prices.
var maxNowPaymentsEstimateUSD = decimal.NewFromInt(1_000_000)

// RequestNowPaymentsEstimate converts a USD checkout price, as quoted for a
// top-up, code purchase or subscription, into NOWPayments' current estimate of
// the amount to pay in the chosen coin. The payable amount is fixed only when
// the payment is created.
func RequestNowPaymentsEstimate(c *gin.Context) {
	var request NowPaymentsEstimateRequest
	if err := c.ShouldBindJSON(&request); err != nil {
		paymentError(c, common.NewMessage("Invalid parameters"))
		return
	}
	if !service.IsNowPaymentsTopUpEnabled() {
		common.ApiErrorMsg(c, "NOWPayments top-up is not configured")
		return
	}
	price, err := decimal.NewFromString(strings.TrimSpace(request.PriceAmount))
	if err != nil || !price.IsPositive() || price.GreaterThan(maxNowPaymentsEstimateUSD) {
		paymentError(c, common.NewMessage("Invalid parameters"))
		return
	}
	payCurrency := strings.ToLower(strings.TrimSpace(request.PayCurrency))
	payAmount, err := service.EstimateNowPaymentsPayAmount(c.Request.Context(), price, payCurrency)
	if err != nil {
		logger.LogWarn(c.Request.Context(), common.LogText("NOWPayments estimate failed pay_currency=%s error=%q", payCurrency, err.Error()))
		common.ApiErrorMsg(c, "NOWPayments estimate is unavailable")
		return
	}
	common.ApiSuccess(c, gin.H{"pay_amount": payAmount, "pay_currency": payCurrency})
}

func GetNowPaymentsPaymentStatus(c *gin.Context) {
	paymentID := strings.TrimSpace(c.Query("id"))
	if paymentID == "" {
		common.ApiErrorMsg(c, "NOWPayments payment id is required")
		return
	}
	status, err := service.GetNowPaymentsPaymentStatus(c.GetInt("id"), paymentID)
	if err != nil {
		common.ApiErrorMsg(c, err.Error())
		return
	}
	common.ApiSuccess(c, status)
}

func NowPaymentsWebhook(c *gin.Context) {
	if !isNowPaymentsWebhookEnabled() {
		logger.LogWarn(c.Request.Context(), fmt.Sprintf("NOWPayments webhook rejected reason=webhook_disabled path=%q client_ip=%s", c.Request.RequestURI, c.ClientIP()))
		c.AbortWithStatus(http.StatusForbidden)
		return
	}
	payload, err := io.ReadAll(c.Request.Body)
	if err != nil {
		logger.LogError(c.Request.Context(), fmt.Sprintf("NOWPayments webhook body read failed client_ip=%s error=%q", c.ClientIP(), err.Error()))
		c.AbortWithStatus(http.StatusServiceUnavailable)
		return
	}
	signature := c.GetHeader("x-nowpayments-sig")
	if !service.VerifyNowPaymentsSignature(payload, signature) {
		logger.LogWarn(c.Request.Context(), fmt.Sprintf("NOWPayments webhook signature verification failed payment_id=%s client_ip=%s", service.ParseNowPaymentsWebhookPaymentID(payload), c.ClientIP()))
		c.AbortWithStatus(http.StatusBadRequest)
		return
	}
	paymentID := service.ParseNowPaymentsWebhookPaymentID(payload)
	if err := service.HandleNowPaymentsWebhook(payload, c.ClientIP()); err != nil {
		logger.LogError(c.Request.Context(), fmt.Sprintf("NOWPayments webhook processing failed payment_id=%s client_ip=%s error=%q", paymentID, c.ClientIP(), err.Error()))
		c.AbortWithStatus(http.StatusBadRequest)
		return
	}
	logger.LogInfo(c.Request.Context(), fmt.Sprintf("NOWPayments webhook processed payment_id=%s client_ip=%s", paymentID, c.ClientIP()))
	c.Status(http.StatusOK)
}
