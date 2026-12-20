package model

import (
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/setting/operation_setting"

	"github.com/glebarez/sqlite"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/mysql"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/schema"
)

func TestPromoCodeCheckoutMath(t *testing.T) {
	const value = int64(1000)
	cases := []struct {
		name         string
		promo        PromoCode
		tier         float64
		applied      bool
		skipTier     bool
		ratio        string
		discount     int64
		bonus        int64
		wantRejected bool
	}{
		{name: "percent discount", promo: PromoCode{Mode: PromoModeDiscount, ValueType: PromoValuePercent, Percent: 10}, tier: 1, applied: true, ratio: "0.9", discount: 100},
		{name: "percent discount is capped", promo: PromoCode{Mode: PromoModeDiscount, ValueType: PromoValuePercent, Percent: 20, MaxQuota: 50}, tier: 1, applied: true, ratio: "0.95", discount: 50},
		{name: "fixed discount becomes a ratio", promo: PromoCode{Mode: PromoModeDiscount, ValueType: PromoValueFixed, FixedQuota: 250}, tier: 1, applied: true, ratio: "0.75", discount: 250},
		{name: "fixed discount larger than the order is rejected", promo: PromoCode{Mode: PromoModeDiscount, ValueType: PromoValueFixed, FixedQuota: 1000}, tier: 1, wantRejected: true},
		{name: "discount beats a weaker tier discount", promo: PromoCode{Mode: PromoModeDiscount, ValueType: PromoValuePercent, Percent: 10}, tier: 0.95, applied: true, skipTier: true, ratio: "0.9", discount: 100},
		{name: "stronger tier discount wins", promo: PromoCode{Mode: PromoModeDiscount, ValueType: PromoValuePercent, Percent: 10}, tier: 0.85, applied: false, ratio: "0.9", discount: 100},
		{name: "tie keeps the tier discount", promo: PromoCode{Mode: PromoModeDiscount, ValueType: PromoValuePercent, Percent: 10}, tier: 0.9, applied: false, ratio: "0.9", discount: 100},
		{name: "stacking keeps both discounts", promo: PromoCode{Mode: PromoModeDiscount, ValueType: PromoValuePercent, Percent: 10, StackWithAmountDiscount: true}, tier: 0.85, applied: true, ratio: "0.9", discount: 100},
		{name: "percent bonus", promo: PromoCode{Mode: PromoModeBonus, ValueType: PromoValuePercent, Percent: 10}, tier: 1, applied: true, ratio: "1", bonus: 100},
		{name: "percent bonus is capped", promo: PromoCode{Mode: PromoModeBonus, ValueType: PromoValuePercent, Percent: 50, MaxQuota: 120}, tier: 1, applied: true, ratio: "1", bonus: 120},
		{name: "bonus worth more than the tier discount replaces it", promo: PromoCode{Mode: PromoModeBonus, ValueType: PromoValuePercent, Percent: 10}, tier: 0.95, applied: true, skipTier: true, ratio: "1", bonus: 100},
		{name: "tier discount worth more than the bonus wins", promo: PromoCode{Mode: PromoModeBonus, ValueType: PromoValueFixed, FixedQuota: 100}, tier: 0.8, applied: false, ratio: "1", bonus: 100},
		{name: "stacked bonus keeps the tier discount", promo: PromoCode{Mode: PromoModeBonus, ValueType: PromoValueFixed, FixedQuota: 100, StackWithAmountDiscount: true}, tier: 0.8, applied: true, ratio: "1", bonus: 100},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			checkout, err := tc.promo.checkout(value, tc.tier)
			if tc.wantRejected {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tc.applied, checkout.Applied)
			assert.Equal(t, tc.skipTier, checkout.SkipAmountDiscount)
			assert.Equal(t, tc.ratio, checkout.PriceRatio.String())
			assert.Equal(t, tc.discount, checkout.DiscountQuota)
			assert.Equal(t, tc.bonus, checkout.EstimatedBonusQuota)
			if !tc.applied {
				assert.Nil(t, checkout.PriceAdjustment())
				require.NotNil(t, checkout.Reason)
			}
		})
	}
}

func TestPromoCodeNormalize(t *testing.T) {
	promo := PromoCode{Code: " spring-10 ", Mode: PromoModeDiscount, ValueType: PromoValueFixed, FixedQuota: 5, MinOrderQuota: 6, Scopes: "subscription, topup,topup", PlanIds: "3, 1", AllowedGroups: " vip ,default"}
	require.NoError(t, promo.Normalize())
	assert.Equal(t, "SPRING-10", promo.Code)
	assert.Equal(t, "subscription,topup", promo.Scopes)
	assert.Equal(t, "3,1", promo.PlanIds)
	assert.Equal(t, "vip,default", promo.AllowedGroups)

	for name, invalid := range map[string]PromoCode{
		"short code":                     {Code: "AB", Mode: PromoModeBonus, ValueType: PromoValueFixed, FixedQuota: 1, Scopes: "topup"},
		"discount of 100 percent":        {Code: "FREE", Mode: PromoModeDiscount, ValueType: PromoValuePercent, Percent: 100, Scopes: "topup"},
		"fixed discount without minimum": {Code: "OFF5", Mode: PromoModeDiscount, ValueType: PromoValueFixed, FixedQuota: 5, Scopes: "topup"},
		"no scope":                       {Code: "NONE", Mode: PromoModeBonus, ValueType: PromoValueFixed, FixedQuota: 1},
		"end before start":               {Code: "TIME", Mode: PromoModeBonus, ValueType: PromoValueFixed, FixedQuota: 1, Scopes: "topup", StartsAt: 20, EndsAt: 10},
	} {
		assert.Error(t, invalid.Normalize(), name)
	}
}

// openPromoTestDatabase points the model at a fresh database of engine with
// the tables the promo code flows touch, migrated twice.
func openPromoTestDatabase(t *testing.T, engine string) *gorm.DB {
	t.Helper()
	var dialector gorm.Dialector
	switch engine {
	case "sqlite":
		dialector = sqlite.Open(":memory:")
	case "mysql":
		dsn := os.Getenv("TEST_MYSQL_DSN")
		if dsn == "" {
			t.Skip("TEST_MYSQL_DSN not configured")
		}
		dialector = mysql.Open(dsn)
	case "postgres":
		dsn := os.Getenv("TEST_POSTGRES_DSN")
		if dsn == "" {
			t.Skip("TEST_POSTGRES_DSN not configured")
		}
		// UserSubscription has a named index, and PostgreSQL index names are
		// unique per schema.
		pgSchema := fmt.Sprintf("promo_%d", time.Now().UnixNano())
		admin, err := gorm.Open(postgres.New(postgres.Config{DSN: dsn, PreferSimpleProtocol: true}), &gorm.Config{})
		require.NoError(t, err)
		require.NoError(t, admin.Exec("CREATE SCHEMA "+pgSchema).Error)
		t.Cleanup(func() {
			assert.NoError(t, admin.Exec("DROP SCHEMA "+pgSchema+" CASCADE").Error)
			if adminSQL, err := admin.DB(); err == nil {
				_ = adminSQL.Close()
			}
		})
		separator := "?"
		if strings.Contains(dsn, "?") {
			separator = "&"
		}
		dialector = postgres.New(postgres.Config{DSN: dsn + separator + "search_path=" + pgSchema, PreferSimpleProtocol: true})
	}
	prefix := ""
	if engine != "sqlite" {
		prefix = fmt.Sprintf("promo_%d_", time.Now().UnixNano())
	}
	db, err := gorm.Open(dialector, &gorm.Config{NamingStrategy: schema.NamingStrategy{TablePrefix: prefix}})
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	if engine == "sqlite" {
		sqlDB.SetMaxOpenConns(1)
	}
	oldDB, oldLogDB, oldType, oldLogType := DB, LOG_DB, common.MainDatabaseType(), common.LogDatabaseType()
	DB, LOG_DB = db, db
	common.SetDatabaseTypes(common.DatabaseType(engine), common.DatabaseType(engine))
	initCol()
	payment := operation_setting.GetPaymentSetting()
	oldDiscount := payment.AmountDiscount
	payment.AmountDiscount = map[int]float64{}
	tables := []any{&User{}, &TopUp{}, &SubscriptionPlan{}, &SubscriptionOrder{}, &UserSubscription{}, &Log{}, &PromoCode{}, &PromoCodeUsage{}, &NowPaymentsPayment{}}
	t.Cleanup(func() {
		payment.AmountDiscount = oldDiscount
		DB, LOG_DB = oldDB, oldLogDB
		common.SetDatabaseTypes(oldType, oldLogType)
		initCol()
		require.NoError(t, db.Migrator().DropTable(tables...))
		require.NoError(t, sqlDB.Close())
	})
	for range 2 {
		if engine == "sqlite" {
			require.NoError(t, ensureSubscriptionPlanTableSQLite())
		}
		require.NoError(t, db.AutoMigrate(tables...))
	}
	assert.True(t, db.Migrator().HasColumn(&TopUp{}, "promo_code_id"))
	assert.True(t, db.Migrator().HasColumn(&SubscriptionOrder{}, "renew_subscription_id"))
	return db
}

func newPromoTestUser(t *testing.T, name string, quota int) *User {
	t.Helper()
	user := &User{Username: name, AffCode: name, Group: "default", Status: common.UserStatusEnabled, Quota: quota}
	require.NoError(t, DB.Create(user).Error)
	return user
}

func newPromoTestTopUp(userId int, tradeNo string, provider string, amount int64, money float64) *TopUp {
	method := "alipay"
	if provider != PaymentProviderEpay {
		method = provider
	}
	return &TopUp{UserId: userId, Amount: amount, Money: money, TradeNo: tradeNo, PaymentMethod: method, PaymentProvider: provider, CreateTime: common.GetTimestamp(), Status: common.TopUpStatusPending}
}

func promoUsage(t *testing.T, tradeNo string) PromoCodeUsage {
	t.Helper()
	var usage PromoCodeUsage
	require.NoError(t, DB.Where("trade_no = ?", tradeNo).First(&usage).Error)
	return usage
}

func userQuota(t *testing.T, userId int) int {
	t.Helper()
	var user User
	require.NoError(t, DB.Select("quota").First(&user, userId).Error)
	return user.Quota
}

func TestPromoCodeDatabaseMatrix(t *testing.T) {
	qpu := int64(common.QuotaPerUnit)
	for _, engine := range []string{"sqlite", "mysql", "postgres"} {
		t.Run(engine, func(t *testing.T) {
			openPromoTestDatabase(t, engine)

			t.Run("eligibility and limits", func(t *testing.T) {
				user := newPromoTestUser(t, "promo-elig", 0)
				other := newPromoTestUser(t, "promo-elig-other", 0)
				third := newPromoTestUser(t, "promo-elig-third", 0)
				promo := &PromoCode{Code: "save10", Mode: PromoModeDiscount, ValueType: PromoValuePercent, Percent: 10, Scopes: PromoScopeTopUp, TotalLimit: 2, PerUserLimit: 1, MinOrderQuota: 10 * qpu}
				require.NoError(t, CreatePromoCode(promo))
				require.Error(t, CreatePromoCode(&PromoCode{Code: "SAVE10", Mode: PromoModeBonus, ValueType: PromoValueFixed, FixedQuota: 1, Scopes: PromoScopeTopUp}), "codes are unique case-insensitively")
				input := func(userId int, value int64) PromoCheckoutInput {
					return PromoCheckoutInput{UserId: userId, Code: " save10 ", Scope: PromoScopeTopUp, OrderValueQuota: value, TierDiscount: 1}
				}

				checkout, err := EvaluatePromoCode(input(user.Id, 100*qpu))
				require.NoError(t, err)
				assert.Equal(t, "0.9", checkout.PriceRatio.String())

				_, err = EvaluatePromoCode(PromoCheckoutInput{UserId: user.Id, Code: "NOPE1", Scope: PromoScopeTopUp, OrderValueQuota: 100 * qpu, TierDiscount: 1})
				require.ErrorIs(t, err, ErrPromoCodeUnavailable)
				_, err = EvaluatePromoCode(PromoCheckoutInput{UserId: user.Id, Code: "SAVE10", Scope: PromoScopeSubscription, OrderValueQuota: 100 * qpu, TierDiscount: 1})
				require.ErrorIs(t, err, ErrPromoCodeUnavailable, "the code is not valid for subscriptions")
				_, err = EvaluatePromoCode(input(user.Id, 5*qpu))
				var message *common.Message
				require.ErrorAs(t, err, &message)
				assert.Equal(t, "This promo code requires an order of at least {{amount}}", message.Key)

				require.NoError(t, UpdatePromoCodeStatus(promo.Id, PromoCodeStatusDisabled))
				_, err = EvaluatePromoCode(input(user.Id, 100*qpu))
				require.ErrorIs(t, err, ErrPromoCodeUnavailable)
				require.NoError(t, UpdatePromoCodeStatus(promo.Id, PromoCodeStatusEnabled))
				require.NoError(t, DB.Model(promo).Update("ends_at", common.GetTimestamp()-1).Error)
				_, err = EvaluatePromoCode(input(user.Id, 100*qpu))
				require.ErrorIs(t, err, ErrPromoCodeUnavailable, "an ended code is unavailable")
				require.NoError(t, DB.Model(promo).Update("ends_at", 0).Error)

				// Two unpaid orders hold both slots of the code.
				userOrder := newPromoTestTopUp(user.Id, "promo-elig-user", PaymentProviderEpay, 100, 90)
				require.NoError(t, userOrder.InsertWithPromo(checkout.Reserve(100*qpu, 100, 90, "CNY")))
				assert.Equal(t, promo.Id, userOrder.PromoCodeId)
				otherCheckout, err := EvaluatePromoCode(input(other.Id, 100*qpu))
				require.NoError(t, err)
				otherOrder := newPromoTestTopUp(other.Id, "promo-elig-other", PaymentProviderEpay, 100, 90)
				require.NoError(t, otherOrder.InsertWithPromo(otherCheckout.Reserve(100*qpu, 100, 90, "CNY")))
				_, err = EvaluatePromoCode(input(third.Id, 100*qpu))
				require.ErrorIs(t, err, ErrPromoCodeExhausted)
				_, err = EvaluatePromoCode(input(user.Id, 100*qpu))
				require.NoError(t, err, "the user's own reservation is released when they check out again")

				// A reservation past its TTL frees its slot.
				require.NoError(t, DB.Model(&PromoCodeUsage{}).Where("trade_no = ?", otherOrder.TradeNo).Update("created_at", common.GetTimestamp()-PromoReservationTTL-10).Error)
				_, err = EvaluatePromoCode(input(third.Id, 100*qpu))
				require.NoError(t, err)

				// Paying the order uses the user's single allowance.
				_, err = RechargeEpay(userOrder.TradeNo, "alipay", "127.0.0.1")
				require.NoError(t, err)
				_, err = EvaluatePromoCode(input(user.Id, 100*qpu))
				require.ErrorIs(t, err, ErrPromoCodeUserLimit)

				newPayers := &PromoCode{Code: "WELCOME", Mode: PromoModeBonus, ValueType: PromoValueFixed, FixedQuota: qpu, Scopes: PromoScopeTopUp, NewPayerOnly: true}
				require.NoError(t, CreatePromoCode(newPayers))
				_, err = EvaluatePromoCode(PromoCheckoutInput{UserId: user.Id, Code: "WELCOME", Scope: PromoScopeTopUp, OrderValueQuota: 100 * qpu, TierDiscount: 1})
				require.ErrorIs(t, err, ErrPromoCodeUnavailable, "the user has paid before")
				welcome, err := EvaluatePromoCode(PromoCheckoutInput{UserId: third.Id, Code: "WELCOME", Scope: PromoScopeTopUp, OrderValueQuota: 100 * qpu, TierDiscount: 1})
				require.NoError(t, err)

				redemptionOrder := newPromoTestTopUp(third.Id, "promo-elig-redemption", PaymentProviderEpay, 100, 100)
				redemptionOrder.OrderType = OrderTypeRedemption
				require.ErrorIs(t, redemptionOrder.InsertWithPromo(welcome.Reserve(100*qpu, 100, 100, "CNY")), ErrPromoCodeRedemptionBuy)
			})

			t.Run("discount top-up charges less and credits the full quota", func(t *testing.T) {
				user := newPromoTestUser(t, "promo-discount", 0)
				promo := &PromoCode{Code: "TWENTY", Mode: PromoModeDiscount, ValueType: PromoValuePercent, Percent: 20, Scopes: PromoScopeTopUp}
				require.NoError(t, CreatePromoCode(promo))
				checkout, err := EvaluatePromoCode(PromoCheckoutInput{UserId: user.Id, Code: "TWENTY", Scope: PromoScopeTopUp, OrderValueQuota: 100 * qpu, TierDiscount: 1})
				require.NoError(t, err)
				payable := checkout.PriceAdjustment().ApplyRatio(decimal.NewFromInt(100)).InexactFloat64()
				assert.InDelta(t, 80, payable, 1e-9)

				order := newPromoTestTopUp(user.Id, "promo-discount-paid", PaymentProviderEpay, 100, payable)
				require.NoError(t, order.InsertWithPromo(checkout.Reserve(100*qpu, 100, payable, "CNY")))
				_, err = RechargeEpay(order.TradeNo, "alipay", "127.0.0.1")
				require.NoError(t, err)
				assert.EqualValues(t, 100*qpu, userQuota(t, user.Id), "a discount never lowers the credited quota")
				usage := promoUsage(t, order.TradeNo)
				assert.Equal(t, PromoUsageUsed, usage.Status)
				assert.EqualValues(t, 20*qpu, usage.DiscountQuota)
				require.NoError(t, DB.First(promo, promo.Id).Error)
				assert.Equal(t, 1, promo.UsedCount)

				var stored TopUp
				require.NoError(t, DB.Where("trade_no = ?", order.TradeNo).First(&stored).Error)
				assert.InDelta(t, 80, stored.Money, 1e-9, "the epay callback is checked against the discounted money")
				records, err := BuildTopUpRecords([]*TopUp{&stored})
				require.NoError(t, err)
				require.NotNil(t, records[0].Promo)
				assert.Equal(t, "TWENTY", records[0].Promo.Code)
				assert.InDelta(t, 100, records[0].Promo.OriginalMoney, 1e-9)

				expired := newPromoTestTopUp(user.Id, "promo-discount-expired", PaymentProviderStripe, 100, 80)
				require.NoError(t, expired.InsertWithPromo(checkout.Reserve(100*qpu, 100, 80, "USD")))
				require.NoError(t, UpdatePendingTopUpStatus(expired.TradeNo, PaymentProviderStripe, common.TopUpStatusExpired))
				assert.Equal(t, PromoUsageReleased, promoUsage(t, expired.TradeNo).Status)
			})

			t.Run("bonus top-up settles once and scales partial payments", func(t *testing.T) {
				user := newPromoTestUser(t, "promo-bonus", 0)
				promo := &PromoCode{Code: "PLUS10", Mode: PromoModeBonus, ValueType: PromoValuePercent, Percent: 10, Scopes: PromoScopeTopUp}
				require.NoError(t, CreatePromoCode(promo))
				evaluate := func(value int64) *PromoCheckout {
					checkout, err := EvaluatePromoCode(PromoCheckoutInput{UserId: user.Id, Code: "PLUS10", Scope: PromoScopeTopUp, OrderValueQuota: value, TierDiscount: 1})
					require.NoError(t, err)
					return checkout
				}

				epayOrder := newPromoTestTopUp(user.Id, "promo-bonus-epay", PaymentProviderEpay, 100, 100)
				require.NoError(t, epayOrder.InsertWithPromo(evaluate(100*qpu).Reserve(100*qpu, 100, 100, "CNY")))
				_, err := RechargeEpay(epayOrder.TradeNo, "alipay", "127.0.0.1")
				require.NoError(t, err)
				assert.EqualValues(t, 110*qpu, userQuota(t, user.Id))
				alreadyDone, err := RechargeEpay(epayOrder.TradeNo, "alipay", "127.0.0.1")
				require.NoError(t, err)
				assert.True(t, alreadyDone)
				assert.EqualValues(t, 110*qpu, userQuota(t, user.Id), "a repeated callback adds nothing")

				// Administrator completion pays the bonus too.
				waffoOrder := newPromoTestTopUp(user.Id, "promo-bonus-waffo", PaymentProviderWaffo, 50, 7)
				require.NoError(t, waffoOrder.InsertWithPromo(evaluate(50*qpu).Reserve(50*qpu, 7, 7, "USD")))
				require.NoError(t, ManualCompleteTopUp(waffoOrder.TradeNo, "127.0.0.1"))
				assert.EqualValues(t, 165*qpu, userQuota(t, user.Id))

				// A half-paid crypto invoice earns half the bonus; the rest
				// arrives with the rest of the payment, once.
				cryptoOrder := newPromoTestTopUp(user.Id, "promo-bonus-crypto", PaymentProviderNowPayments, 100, 10)
				payment := &NowPaymentsPayment{PaymentID: "promo-np-1", OrderID: cryptoOrder.TradeNo, PayCurrency: "btc", PriceCurrency: "usd", PriceAmount: "10", PayAmount: "1", CreditedQuota: int(100 * qpu), Status: NowPaymentsPaymentStatusPending, CreateTime: common.GetTimestamp()}
				require.NoError(t, CreateNowPaymentsTopUpWithPromo(cryptoOrder, payment, evaluate(100*qpu).Reserve(100*qpu, 10, 10, "USD")))
				_, err = settleNowPaymentsTopUp(payment.PaymentID, "partially_paid", "0.5", "", "127.0.0.1", false)
				require.NoError(t, err)
				assert.EqualValues(t, 220*qpu, userQuota(t, user.Id))
				_, err = settleNowPaymentsTopUp(payment.PaymentID, "finished", "1", "", "127.0.0.1", false)
				require.NoError(t, err)
				assert.EqualValues(t, 275*qpu, userQuota(t, user.Id))
				_, err = settleNowPaymentsTopUp(payment.PaymentID, "finished", "1", "", "127.0.0.1", false)
				require.NoError(t, err)
				assert.EqualValues(t, 275*qpu, userQuota(t, user.Id))
				usage := promoUsage(t, cryptoOrder.TradeNo)
				assert.EqualValues(t, 10*qpu, usage.CreditedBonusQuota)
				assert.EqualValues(t, 100*qpu, usage.CreditedBaseQuota)
				require.NoError(t, DB.First(promo, promo.Id).Error)
				assert.Equal(t, 3, promo.UsedCount)
			})

			t.Run("a replaced reservation is honored only within the limits", func(t *testing.T) {
				user := newPromoTestUser(t, "promo-replaced", 0)
				promo := &PromoCode{Code: "ONCE5", Mode: PromoModeBonus, ValueType: PromoValueFixed, FixedQuota: 5 * qpu, Scopes: PromoScopeTopUp, PerUserLimit: 1}
				require.NoError(t, CreatePromoCode(promo))
				checkout, err := EvaluatePromoCode(PromoCheckoutInput{UserId: user.Id, Code: "ONCE5", Scope: PromoScopeTopUp, OrderValueQuota: 100 * qpu, TierDiscount: 1})
				require.NoError(t, err)
				first := newPromoTestTopUp(user.Id, "promo-replaced-first", PaymentProviderEpay, 100, 100)
				require.NoError(t, first.InsertWithPromo(checkout.Reserve(100*qpu, 100, 100, "CNY")))
				second := newPromoTestTopUp(user.Id, "promo-replaced-second", PaymentProviderEpay, 100, 100)
				require.NoError(t, second.InsertWithPromo(checkout.Reserve(100*qpu, 100, 100, "CNY")))
				assert.Equal(t, PromoUsageReleased, promoUsage(t, first.TradeNo).Status)

				_, err = RechargeEpay(second.TradeNo, "alipay", "127.0.0.1")
				require.NoError(t, err)
				_, err = RechargeEpay(first.TradeNo, "alipay", "127.0.0.1")
				require.NoError(t, err)
				assert.EqualValues(t, 205*qpu, userQuota(t, user.Id), "only one of the two orders earns the bonus")
				assert.Equal(t, PromoUsageReleased, promoUsage(t, first.TradeNo).Status)
			})

			t.Run("subscriptions value the paid price and credit bonuses", func(t *testing.T) {
				plan := &SubscriptionPlan{Title: "Promo Pro", PriceAmount: 10, TotalAmount: 1000, DurationUnit: SubscriptionDurationMonth, DurationValue: 1, Enabled: true, AllowBalancePay: common.GetPointer(true), QuotaResetPeriod: SubscriptionResetNever}
				require.NoError(t, DB.Create(plan).Error)
				InvalidateSubscriptionPlanCache(plan.Id)
				value, err := SubscriptionPriceQuota(plan.PriceAmount)
				require.NoError(t, err)
				require.NoError(t, CreatePromoCode(&PromoCode{Code: "SUB20", Mode: PromoModeDiscount, ValueType: PromoValuePercent, Percent: 20, Scopes: PromoScopeSubscription}))
				require.NoError(t, CreatePromoCode(&PromoCode{Code: "SUBGIFT", Mode: PromoModeBonus, ValueType: PromoValueFixed, FixedQuota: 3 * qpu, Scopes: PromoScopeSubscription, PlanIds: fmt.Sprint(plan.Id)}))
				evaluate := func(userId int, code string) *PromoCheckout {
					checkout, err := EvaluatePromoCode(PromoCheckoutInput{UserId: userId, Code: code, Scope: PromoScopeSubscription, OrderValueQuota: int64(value), TierDiscount: 1, PlanId: plan.Id})
					require.NoError(t, err)
					return checkout
				}
				activeSub := func(userId int) UserSubscription {
					var sub UserSubscription
					require.NoError(t, DB.Where("user_id = ? AND status = ?", userId, "active").First(&sub).Error)
					return sub
				}

				// A discounted gateway order values the subscription at the paid price.
				gatewayUser := newPromoTestUser(t, "promo-sub-gateway", 0)
				opts := SubscriptionCheckoutOptions{Promo: evaluate(gatewayUser.Id, "SUB20")}
				priced := opts.PricedPlan(plan)
				assert.InDelta(t, 8, priced.PriceAmount, 1e-9)
				order := &SubscriptionOrder{UserId: gatewayUser.Id, PlanId: plan.Id, Money: priced.PriceAmount, TradeNo: "promo-sub-gateway", PaymentMethod: PaymentMethodStripe, PaymentProvider: PaymentProviderStripe, Status: common.TopUpStatusPending, Multiplier: 1}
				require.NoError(t, order.InsertWithPromo(opts.Promo.Reserve(0, 10, priced.PriceAmount, "USD")))
				require.NoError(t, CompleteSubscriptionOrder(order.TradeNo, "", PaymentProviderStripe, ""))
				sub := activeSub(gatewayUser.Id)
				require.NotNil(t, sub.PriceAmount)
				assert.InDelta(t, 8, *sub.PriceAmount, 1e-9, "the upgrade credit is valued at the price paid")
				assert.Equal(t, PromoUsageUsed, promoUsage(t, order.TradeNo).Status)

				// A bonus paid from the balance keeps the list price and refunds the bonus.
				bonusUser := newPromoTestUser(t, "promo-sub-bonus", int(100*qpu))
				require.NoError(t, PurchaseSubscriptionWithBalanceCheckout(bonusUser.Id, plan.Id, 1, false, SubscriptionCheckoutOptions{Promo: evaluate(bonusUser.Id, "SUBGIFT")}))
				assert.EqualValues(t, 93*qpu, userQuota(t, bonusUser.Id))
				sub = activeSub(bonusUser.Id)
				assert.InDelta(t, 10, *sub.PriceAmount, 1e-9)

				discountUser := newPromoTestUser(t, "promo-sub-discount", int(100*qpu))
				require.NoError(t, PurchaseSubscriptionWithBalanceCheckout(discountUser.Id, plan.Id, 1, false, SubscriptionCheckoutOptions{Promo: evaluate(discountUser.Id, "SUB20")}))
				assert.EqualValues(t, 92*qpu, userQuota(t, discountUser.Id))
				sub = activeSub(discountUser.Id)
				assert.InDelta(t, 8, *sub.PriceAmount, 1e-9)
			})

			t.Run("manual renewal extends an active subscription or replaces a lapsed one", func(t *testing.T) {
				plan := &SubscriptionPlan{Title: "Renewable", PriceAmount: 10, TotalAmount: 1000, DurationUnit: SubscriptionDurationMonth, DurationValue: 1, Enabled: true, AllowBalancePay: common.GetPointer(true), QuotaResetPeriod: SubscriptionResetNever, MaxPurchasePerUser: 3}
				require.NoError(t, DB.Create(plan).Error)
				InvalidateSubscriptionPlanCache(plan.Id)
				user := newPromoTestUser(t, "promo-renew", int(100*qpu))
				require.NoError(t, PurchaseSubscriptionWithBalance(user.Id, plan.Id, 1, false))
				var sub UserSubscription
				require.NoError(t, DB.Where("user_id = ?", user.Id).First(&sub).Error)
				firstEnd := sub.EndTime

				// Renewing by gateway adds one period to the end and the paid price to the credit basis.
				order := &SubscriptionOrder{UserId: user.Id, PlanId: plan.Id, Money: 10, TradeNo: "promo-renew-gateway", PaymentMethod: PaymentMethodStripe, PaymentProvider: PaymentProviderStripe, Status: common.TopUpStatusPending, Multiplier: 1, RenewSubscriptionId: sub.Id}
				require.NoError(t, order.Insert())
				assert.Equal(t, SubscriptionOrderTypeRenew, order.OrderType)
				require.NoError(t, CompleteSubscriptionOrder(order.TradeNo, "", PaymentProviderStripe, ""))
				var renewed UserSubscription
				require.NoError(t, DB.First(&renewed, sub.Id).Error)
				expectedEnd, err := calcPlanEndTime(time.Unix(firstEnd, 0), plan)
				require.NoError(t, err)
				assert.Equal(t, expectedEnd, renewed.EndTime)
				assert.InDelta(t, 20, *renewed.PriceAmount, 1e-9)
				assert.EqualValues(t, 2000, renewed.AmountTotal)
				var count int64
				require.NoError(t, DB.Model(&UserSubscription{}).Where("user_id = ?", user.Id).Count(&count).Error)
				assert.EqualValues(t, 1, count, "a renewal extends instead of adding a subscription")

				// The purchase plus one renewal leave room for one more under a limit of three.
				require.NoError(t, PurchaseSubscriptionWithBalanceCheckout(user.Id, plan.Id, 1, false, SubscriptionCheckoutOptions{RenewSubscriptionId: sub.Id}))
				assert.EqualValues(t, 80*qpu, userQuota(t, user.Id))
				err = CheckSubscriptionCheckout(user.Id, plan, sub.Id)
				var message *common.Message
				require.ErrorAs(t, err, &message)
				assert.Equal(t, "Purchase limit reached", message.Key)

				other := newPromoTestUser(t, "promo-renew-other", 0)
				err = CheckSubscriptionCheckout(other.Id, plan, sub.Id)
				require.ErrorAs(t, err, &message)
				assert.Equal(t, "Subscription not found", message.Key)

				// A subscription that lapsed before payment is replaced by a new one.
				lapsedUser := newPromoTestUser(t, "promo-renew-lapsed", int(100*qpu))
				require.NoError(t, PurchaseSubscriptionWithBalance(lapsedUser.Id, plan.Id, 1, false))
				var lapsed UserSubscription
				require.NoError(t, DB.Where("user_id = ?", lapsedUser.Id).First(&lapsed).Error)
				lapsedOrder := &SubscriptionOrder{UserId: lapsedUser.Id, PlanId: plan.Id, Money: 10, TradeNo: "promo-renew-lapsed", PaymentMethod: PaymentMethodStripe, PaymentProvider: PaymentProviderStripe, Status: common.TopUpStatusPending, Multiplier: 1, RenewSubscriptionId: lapsed.Id}
				require.NoError(t, lapsedOrder.Insert())
				require.NoError(t, DB.Model(&lapsed).Updates(map[string]any{"status": "expired", "end_time": common.GetTimestamp() - 10}).Error)
				require.NoError(t, CompleteSubscriptionOrder(lapsedOrder.TradeNo, "", PaymentProviderStripe, ""))
				require.NoError(t, DB.Model(&UserSubscription{}).Where("user_id = ? AND status = ?", lapsedUser.Id, "active").Count(&count).Error)
				assert.EqualValues(t, 1, count)
				require.NoError(t, DB.Model(&UserSubscription{}).Where("user_id = ?", lapsedUser.Id).Count(&count).Error)
				assert.EqualValues(t, 2, count)
			})
		})
	}
}
