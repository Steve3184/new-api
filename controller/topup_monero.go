package controller

import (
	"net/http"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/service"
	"github.com/gin-gonic/gin"
)

type MoneroPayRequest struct {
	Amount    int64  `json:"amount"`
	PromoCode string `json:"promo_code"`
}

// RequestMoneroPay creates a unique wallet-RPC subaddress and freezes both the
// XMR/USD quote and USD/quota conversion for this invoice. The background
// monitor credits the account after the configured on-chain confirmations.
func RequestMoneroPay(c *gin.Context) {
	var req MoneroPayRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusOK, gin.H{"message": "error", "data": "参数错误"})
		return
	}
	promo, err := resolveTopUpPromo(c.GetInt("id"), req.PromoCode, req.Amount, model.PaymentMethodMonero)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	invoice, err := service.CreateMoneroInvoiceWithPromo(c.Request.Context(), c.GetInt("id"), req.Amount, promo)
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

// RequestMoneroAmount quotes the USD price shown before a Monero invoice is
// created, in the same response shape as the other top-up amount endpoints.
func RequestMoneroAmount(c *gin.Context) {
	var req MoneroPayRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		paymentError(c, common.NewMessage("Invalid parameters"))
		return
	}
	group, err := model.GetUserGroup(c.GetInt("id"), true)
	if err != nil {
		paymentError(c, common.NewMessage("Failed to get the user group"))
		return
	}
	quote, err := service.QuoteMoneroPayMoney(req.Amount, group)
	if err != nil {
		common.ApiErrorMsg(c, err.Error())
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "success", "data": quote.StringFixed(2)})
}

func GetMoneroPaymentStatus(c *gin.Context) {
	address := strings.TrimSpace(c.Query("address"))
	if address == "" {
		common.ApiErrorMsg(c, "monero payment address is required")
		return
	}
	status, err := service.GetMoneroInvoicePaymentStatus(c.Request.Context(), c.GetInt("id"), address)
	if err != nil {
		common.ApiErrorMsg(c, err.Error())
		return
	}
	common.ApiSuccess(c, status)
}
