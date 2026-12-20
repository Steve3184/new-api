package controller

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Calcium-Ion/go-epay/epay"
	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/setting"
	"github.com/QuantumNous/new-api/setting/operation_setting"
	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func TestReferralRewardUserIsolation(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&model.ReferralReward{}, &model.User{}, &model.ReferralHold{}, &model.InviteReward{}))
	original := model.DB
	model.DB = db
	t.Cleanup(func() {
		model.DB = original
		sqlDB, err := db.DB()
		require.NoError(t, err)
		require.NoError(t, sqlDB.Close())
	})
	for _, reward := range []model.ReferralReward{
		{TopUpID: 1, InviterID: 10, InviteeID: 11, Status: "pending", Quota: 50, TradeNo: "private-order", Reason: "admin-note", OperatorID: 1},
		{TopUpID: 2, InviterID: 20, InviteeID: 21, Status: "pending", Quota: 99},
	} {
		require.NoError(t, db.Create(&reward).Error)
	}
	for _, inviter := range []int{10, 20} {
		require.NoError(t, db.Create(&model.ReferralHold{InviterID: inviter, Status: model.ReferralHoldHeld}).Error)
	}
	recorder := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(recorder)
	ctx.Set("id", 10)
	ctx.Request = httptest.NewRequest(http.MethodGet, "/api/user/self/referral-rewards?inviter_id=20&invitee_id=21", nil)
	GetReferralRewards(ctx)
	var response struct {
		Success bool `json:"success"`
		Data    struct {
			Items   []model.ReferralReward `json:"items"`
			Total   int                    `json:"total"`
			Summary []struct {
				Quota int `json:"quota"`
			} `json:"summary"`
			HeldInviterIDs []int `json:"held_inviter_ids"`
		} `json:"data"`
	}
	require.NoError(t, common.Unmarshal(recorder.Body.Bytes(), &response))
	require.True(t, response.Success, recorder.Body.String())
	require.Len(t, response.Data.Items, 1)
	assert.Equal(t, 10, response.Data.Items[0].InviterID)
	assert.Empty(t, response.Data.Items[0].TradeNo)
	assert.Empty(t, response.Data.Items[0].Reason)
	assert.Zero(t, response.Data.Items[0].OperatorID)
	assert.Zero(t, response.Data.Items[0].TopUpID)
	assert.Equal(t, 1, response.Data.Total)
	require.Len(t, response.Data.Summary, 1)
	assert.Equal(t, 50, response.Data.Summary[0].Quota)
	assert.Equal(t, []int{10}, response.Data.HeldInviterIDs, "only holds of inviters on the page are reported")

	// Invitation bonuses are listed by beneficiary, without administrator notes.
	for _, reward := range []model.InviteReward{
		{InviterID: 10, InviteeID: 11, BeneficiaryID: 10, Kind: model.InviteRewardKindInviter, Quota: 3, Status: "pending", Reason: "admin-note", OperatorID: 1},
		{InviterID: 20, InviteeID: 21, BeneficiaryID: 21, Kind: model.InviteRewardKindInvitee, Quota: 2, Status: "pending"},
	} {
		require.NoError(t, db.Create(&reward).Error)
	}
	recorder = httptest.NewRecorder()
	ctx, _ = gin.CreateTestContext(recorder)
	ctx.Set("id", 10)
	ctx.Request = httptest.NewRequest(http.MethodGet, "/api/user/self/invite-rewards?inviter_id=20", nil)
	GetInviteRewards(ctx)
	var invites struct {
		Success bool `json:"success"`
		Data    struct {
			Items []model.InviteReward `json:"items"`
			Total int                  `json:"total"`
		} `json:"data"`
	}
	require.NoError(t, common.Unmarshal(recorder.Body.Bytes(), &invites))
	require.True(t, invites.Success, recorder.Body.String())
	require.Len(t, invites.Data.Items, 1)
	assert.Equal(t, 10, invites.Data.Items[0].BeneficiaryID)
	assert.Empty(t, invites.Data.Items[0].Reason)
	assert.Zero(t, invites.Data.Items[0].OperatorID)
	recorder = httptest.NewRecorder()
	ctx, _ = gin.CreateTestContext(recorder)
	ctx.Set("id", 999)
	ctx.Request = httptest.NewRequest(http.MethodGet, "/api/user/self/referral-rewards", nil)
	GetReferralRewards(ctx)
	assert.Contains(t, recorder.Body.String(), `"summary":[]`)
}

func TestTopUpQuotaValidation(t *testing.T) {
	oldQuotaPerUnit := common.QuotaPerUnit
	oldDisplayType := operation_setting.GetGeneralSetting().QuotaDisplayType
	common.QuotaPerUnit = 500000
	t.Cleanup(func() {
		common.QuotaPerUnit = oldQuotaPerUnit
		operation_setting.GetGeneralSetting().QuotaDisplayType = oldDisplayType
	})

	testCases := []struct {
		name        string
		displayType string
		amount      int64
		wantQuota   int
		wantErr     bool
	}{
		{
			name:        "currency amount below limit",
			displayType: operation_setting.QuotaDisplayTypeUSD,
			amount:      4294,
			wantQuota:   2_147_000_000,
		},
		{
			name:        "currency amount above limit",
			displayType: operation_setting.QuotaDisplayTypeUSD,
			amount:      4295,
			wantQuota:   2_147_500_000,
		},
		{
			name:        "token amount preserves settlement truncation",
			displayType: operation_setting.QuotaDisplayTypeTokens,
			amount:      2_147_500_000,
			wantQuota:   2_147_500_000,
		},
		{
			name:        "token amount above legacy int32 range",
			displayType: operation_setting.QuotaDisplayTypeTokens,
			amount:      4_294_500_000,
			wantQuota:   4_294_500_000,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			operation_setting.GetGeneralSetting().QuotaDisplayType = tc.displayType
			quota, err := getTopUpQuota(tc.amount)
			if tc.wantErr {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tc.wantQuota, quota)
		})
	}
}

func TestValidateTopUpQuotaReturnsMaximumAmount(t *testing.T) {
	oldQuotaPerUnit := common.QuotaPerUnit
	oldDisplayType := operation_setting.GetGeneralSetting().QuotaDisplayType
	common.QuotaPerUnit = 500000
	operation_setting.GetGeneralSetting().QuotaDisplayType = operation_setting.QuotaDisplayTypeUSD
	t.Cleanup(func() {
		common.QuotaPerUnit = oldQuotaPerUnit
		operation_setting.GetGeneralSetting().QuotaDisplayType = oldDisplayType
	})

	maxAmount := decimal.NewFromInt(common.MaxWalletQuota).
		Div(decimal.NewFromFloat(common.QuotaPerUnit)).
		Floor().IntPart()

	_, err := validateTopUpQuota(maxAmount)
	require.NoError(t, err)
	_, err = validateTopUpQuota(maxAmount + 1)
	require.EqualError(t, err, fmt.Sprintf("Top-up amount cannot exceed %d", maxAmount))
}

func TestRequestAmountRejectsTopUpThatCannotBeSettled(t *testing.T) {
	oldQuotaPerUnit := common.QuotaPerUnit
	oldDisplayType := operation_setting.GetGeneralSetting().QuotaDisplayType
	common.QuotaPerUnit = 500000
	operation_setting.GetGeneralSetting().QuotaDisplayType = operation_setting.QuotaDisplayTypeUSD
	t.Cleanup(func() {
		common.QuotaPerUnit = oldQuotaPerUnit
		operation_setting.GetGeneralSetting().QuotaDisplayType = oldDisplayType
	})

	gin.SetMode(gin.TestMode)
	recorder := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(recorder)
	maxAmount := decimal.NewFromInt(common.MaxWalletQuota).
		Div(decimal.NewFromFloat(common.QuotaPerUnit)).
		Floor().IntPart()
	ctx.Request = httptest.NewRequest(
		http.MethodPost,
		"/api/user/amount",
		strings.NewReader(fmt.Sprintf(`{"amount":%d}`, maxAmount+1)),
	)
	ctx.Request.Header.Set("Content-Type", "application/json")

	RequestAmount(ctx)

	assert.Equal(t, http.StatusOK, recorder.Code)
	assert.JSONEq(t, fmt.Sprintf(`{"message":"error","data":"Top-up amount cannot exceed %d","message_key":"Top-up amount cannot exceed {{max}}","message_params":{"max":%d}}`, maxAmount, maxAmount), recorder.Body.String())
}

func TestRequestAmountRejectsTopUpThatWouldOverflowWallet(t *testing.T) {
	oldQuotaPerUnit := common.QuotaPerUnit
	oldDisplayType := operation_setting.GetGeneralSetting().QuotaDisplayType
	oldDB := model.DB
	common.QuotaPerUnit = 500000
	operation_setting.GetGeneralSetting().QuotaDisplayType = operation_setting.QuotaDisplayTypeUSD

	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&model.User{}))
	model.DB = db
	t.Cleanup(func() {
		common.QuotaPerUnit = oldQuotaPerUnit
		operation_setting.GetGeneralSetting().QuotaDisplayType = oldDisplayType
		model.DB = oldDB
		sqlDB, dbErr := db.DB()
		if dbErr == nil {
			require.NoError(t, sqlDB.Close())
		}
	})

	require.NoError(t, model.DB.Create(&model.User{
		Id:       42,
		Username: "topup_capacity_user",
		Quota:    common.MaxWalletQuota - 100_000,
		Status:   common.UserStatusEnabled,
	}).Error)

	gin.SetMode(gin.TestMode)
	recorder := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(recorder)
	ctx.Set("id", 42)
	ctx.Request = httptest.NewRequest(
		http.MethodPost,
		"/api/user/amount",
		strings.NewReader(`{"amount":1}`),
	)
	ctx.Request.Header.Set("Content-Type", "application/json")

	RequestAmount(ctx)

	assert.Equal(t, http.StatusOK, recorder.Code)
	assert.JSONEq(t, `{"message":"error","data":"Top-up quota limit exceeded","message_key":"Top-up quota limit exceeded"}`, recorder.Body.String())
}

func TestValidateCreditedQuotaRejectsOverflow(t *testing.T) {
	_, err := validateCreditedQuota(decimal.NewFromInt(int64(common.MaxWalletQuota / 2)))
	require.NoError(t, err)
	_, err = validateCreditedQuota(decimal.Zero)
	require.EqualError(t, err, "Top-up quota must be greater than 0")
	_, err = validateCreditedQuota(decimal.NewFromInt(common.MaxWalletQuota + 1))
	require.EqualError(
		t,
		err,
		"Top-up quota exceeds the range the system can represent",
	)
}

func TestStripeCreditedQuotaIncludesGroupRatio(t *testing.T) {
	oldQuotaPerUnit := common.QuotaPerUnit
	oldTopupGroupRatio := common.TopupGroupRatio2JSONString()
	common.QuotaPerUnit = 500000
	require.NoError(t, common.UpdateTopupGroupRatioByJSONString(`{"vip":2}`))
	t.Cleanup(func() {
		common.QuotaPerUnit = oldQuotaPerUnit
		require.NoError(t, common.UpdateTopupGroupRatioByJSONString(oldTopupGroupRatio))
	})

	_, err := validateCreditedQuota(getStripeCreditedQuota(2147, "vip"))
	require.NoError(t, err)
	_, err = validateCreditedQuota(getStripeCreditedQuota(2148, "vip"))
	require.NoError(t, err)
	_, err = validateCreditedQuota(getStripeCreditedQuota(int64(common.MaxWalletQuota), "vip"))
	require.Error(t, err)

	require.NoError(t, common.UpdateTopupGroupRatioByJSONString(`{"free":0}`))
	assert.True(t, decimal.NewFromInt(500000).Equal(getStripeCreditedQuota(1, "free")))
}

func TestPromoCodePricingAndPaymentMethods(t *testing.T) {
	payment := operation_setting.GetPaymentSetting()
	originalDiscount, originalPrice, originalPancake := payment.AmountDiscount, operation_setting.Price, setting.WaffoPancakeUseConfiguredProductPrice
	t.Cleanup(func() {
		payment.AmountDiscount = originalDiscount
		operation_setting.Price = originalPrice
		setting.WaffoPancakeUseConfiguredProductPrice = originalPancake
	})
	payment.AmountDiscount = map[int]float64{100: 0.9}
	operation_setting.Price = 1

	ratio := decimal.RequireFromString("0.8")
	assert.InDelta(t, 90, getPayMoney(100, "default", nil), 1e-9)
	assert.InDelta(t, 80, getPayMoney(100, "default", &model.PromoPriceAdjustment{SkipAmountDiscount: true, Ratio: ratio}), 1e-9, "a winning code replaces the tier discount")
	assert.InDelta(t, 72, getPayMoney(100, "default", &model.PromoPriceAdjustment{Ratio: ratio}), 1e-9, "a stacked code applies after the tier discount")

	// An epay order stores the discounted money, and the callback must match it.
	gateway := &operation_setting.EpayGateway{ID: "promo"}
	discounted := &epay.VerifyRes{ServiceTradeNo: "order-1", TradeNo: "provider-1", Type: "alipay", Money: "72.00"}
	require.NoError(t, validateEpayCallbackOrder(gateway, discounted, "order-1", "alipay", 72, "promo"))
	listPrice := &epay.VerifyRes{ServiceTradeNo: "order-1", TradeNo: "provider-1", Type: "alipay", Money: "90.00"}
	require.ErrorContains(t, validateEpayCallbackOrder(gateway, listPrice, "order-1", "alipay", 72, "promo"), "amount does not match")

	setting.WaffoPancakeUseConfiguredProductPrice = false
	for method, supported := range map[string]bool{
		"alipay":                        true,
		model.PaymentMethodWaffo:        true,
		model.PaymentMethodWaffoPancake: true,
		model.PaymentMethodMonero:       true,
		model.PaymentMethodNowPayments:  true,
		model.PaymentMethodStripe:       false,
		model.PaymentMethodCreem:        false,
	} {
		assert.Equal(t, supported, promoMethodSupported(model.PromoModeDiscount, model.PromoScopeTopUp, method, nil), method)
		assert.True(t, promoMethodSupported(model.PromoModeBonus, model.PromoScopeTopUp, method, nil), method)
	}
	setting.WaffoPancakeUseConfiguredProductPrice = true
	assert.False(t, promoMethodSupported(model.PromoModeDiscount, model.PromoScopeTopUp, model.PaymentMethodWaffoPancake, nil))

	gatewayPriced := &model.SubscriptionPlan{}
	productPriced := &model.SubscriptionPlan{StripePriceId: "price_1", WaffoPancakeProductId: "product_1"}
	for _, method := range []string{model.PaymentMethodStripe, model.PaymentMethodWaffoPancake} {
		assert.True(t, promoMethodSupported(model.PromoModeDiscount, model.PromoScopeSubscription, method, gatewayPriced), method)
		assert.False(t, promoMethodSupported(model.PromoModeDiscount, model.PromoScopeSubscription, method, productPriced), method)
		assert.True(t, promoMethodSupported(model.PromoModeBonus, model.PromoScopeSubscription, method, productPriced), method)
	}
	assert.False(t, promoMethodSupported(model.PromoModeDiscount, model.PromoScopeSubscription, model.PaymentMethodCreem, gatewayPriced))
	assert.True(t, promoMethodSupported(model.PromoModeDiscount, model.PromoScopeSubscription, model.PaymentMethodBalance, productPriced))
}
