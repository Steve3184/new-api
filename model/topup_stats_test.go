package model

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/setting"
	"github.com/QuantumNous/new-api/setting/operation_setting"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/mysql"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/schema"
)

func useRevenueSettings(t *testing.T, displayType string, usdCny float64, waffoCurrency string) {
	t.Helper()
	general := operation_setting.GetGeneralSetting()
	previousType, previousRate, previousCustomRate := general.QuotaDisplayType, operation_setting.USDExchangeRate, general.CustomCurrencyExchangeRate
	previousWaffo := setting.WaffoCurrency
	general.QuotaDisplayType, operation_setting.USDExchangeRate, setting.WaffoCurrency = displayType, usdCny, waffoCurrency
	general.CustomCurrencyExchangeRate = 2
	t.Cleanup(func() {
		general.QuotaDisplayType, operation_setting.USDExchangeRate = previousType, previousRate
		general.CustomCurrencyExchangeRate, setting.WaffoCurrency = previousCustomRate, previousWaffo
	})
}

func TestRevenuePeriodStart(t *testing.T) {
	cst := time.FixedZone("UTC+08:00", 8*60*60)
	at := func(day, hour int) time.Time { return time.Date(2026, 12, day, hour, 0, 0, 0, cst) }
	// 2026-12-15 20:00 UTC is already 2026-12-16 in UTC+8.
	instant := time.Date(2026, 12, 15, 20, 0, 0, 0, time.UTC)
	cases := []struct {
		name        string
		at          time.Time
		granularity string
		want        time.Time
	}{
		{name: "day", at: at(16, 10), granularity: RevenueGranularityDay, want: at(16, 0)},
		{name: "week from wednesday", at: at(16, 10), granularity: RevenueGranularityWeek, want: at(14, 0)},
		{name: "week from sunday night", at: time.Date(2026, 12, 20, 23, 59, 59, 0, cst), granularity: RevenueGranularityWeek, want: at(14, 0)},
		{name: "week from monday midnight", at: at(14, 0), granularity: RevenueGranularityWeek, want: at(14, 0)},
		{name: "month", at: at(16, 10), granularity: RevenueGranularityMonth, want: at(1, 0)},
		{name: "day follows the report zone", at: instant.In(cst), granularity: RevenueGranularityDay, want: at(16, 0)},
		{name: "same instant in UTC", at: instant, granularity: RevenueGranularityDay, want: time.Date(2026, 12, 15, 0, 0, 0, 0, time.UTC)},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			assert.True(t, tc.want.Equal(revenuePeriodStart(tc.at, tc.granularity)), "got %s", revenuePeriodStart(tc.at, tc.granularity))
		})
	}
}

func TestRevenueConverter(t *testing.T) {
	t.Run("order currency", func(t *testing.T) {
		cases := []struct {
			name, waffoCurrency string
			order               revenueOrder
			want                string
		}{
			{name: "stored currency wins", order: revenueOrder{PaymentCurrency: " cny ", PaymentProvider: PaymentProviderStripe}, want: "CNY"},
			{name: "legacy epay method", order: revenueOrder{PaymentMethod: "alipay"}, want: "CNY"},
			{name: "epay provider", order: revenueOrder{PaymentProvider: PaymentProviderEpay, PaymentMethod: "wxpay"}, want: "CNY"},
			{name: "stripe", order: revenueOrder{PaymentProvider: PaymentProviderStripe}, want: "USD"},
			{name: "legacy stripe method", order: revenueOrder{PaymentMethod: PaymentMethodStripe}, want: "USD"},
			{name: "monero quote", order: revenueOrder{PaymentProvider: PaymentProviderMonero}, want: "USD"},
			{name: "nowpayments quote", order: revenueOrder{PaymentProvider: PaymentProviderNowPayments}, want: "USD"},
			{name: "waffo configured currency", waffoCurrency: "idr", order: revenueOrder{PaymentProvider: PaymentProviderWaffo}, want: "IDR"},
			{name: "waffo default currency", order: revenueOrder{PaymentProvider: PaymentProviderWaffo}, want: "USD"},
			{name: "creem without currency", order: revenueOrder{PaymentProvider: PaymentProviderCreem}, want: ""},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				useRevenueSettings(t, operation_setting.QuotaDisplayTypeCNY, 7, tc.waffoCurrency)
				assert.Equal(t, tc.want, tc.order.currency())
			})
		}
	})

	cases := []struct {
		name, displayType, currency string
		usdCny, money, want         float64
		code                        string
		converted                   bool
	}{
		{name: "cny report keeps cny", displayType: operation_setting.QuotaDisplayTypeCNY, usdCny: 7, currency: "CNY", money: 70, want: 70, code: "CNY", converted: true},
		{name: "cny report converts usd", displayType: operation_setting.QuotaDisplayTypeCNY, usdCny: 7, currency: "USD", money: 10, want: 70, code: "CNY", converted: true},
		{name: "usd report converts cny", displayType: operation_setting.QuotaDisplayTypeUSD, usdCny: 7, currency: "CNY", money: 70, want: 10, code: "USD", converted: true},
		{name: "token display reports usd", displayType: operation_setting.QuotaDisplayTypeTokens, usdCny: 7, currency: "USD", money: 10, want: 10, code: "USD", converted: true},
		{name: "custom report converts usd", displayType: operation_setting.QuotaDisplayTypeCustom, usdCny: 7, currency: "USD", money: 10, want: 20, code: "CUSTOM", converted: true},
		{name: "custom report converts cny", displayType: operation_setting.QuotaDisplayTypeCustom, usdCny: 7, currency: "CNY", money: 70, want: 20, code: "CUSTOM", converted: true},
		{name: "unknown currency", displayType: operation_setting.QuotaDisplayTypeCNY, usdCny: 7, currency: "EUR", money: 9, code: "CNY"},
		{name: "missing currency", displayType: operation_setting.QuotaDisplayTypeCNY, usdCny: 7, currency: "", money: 9, code: "CNY"},
		{name: "cny without exchange rate", displayType: operation_setting.QuotaDisplayTypeUSD, usdCny: 0, currency: "CNY", money: 70, code: "USD"},
		{name: "cny report without exchange rate", displayType: operation_setting.QuotaDisplayTypeCNY, usdCny: 0, currency: "USD", money: 10, code: "CNY"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			useRevenueSettings(t, tc.displayType, tc.usdCny, "")
			converter := newRevenueConverter()
			got, ok := converter.convert(tc.currency, tc.money)
			assert.Equal(t, tc.code, converter.Code)
			assert.Equal(t, tc.converted, ok)
			assert.InDelta(t, tc.want, got, 1e-9)
		})
	}

	t.Run("json money is rounded to cents", func(t *testing.T) {
		data, err := common.Marshal(RevenueBucket{Start: 1, RevenueAmount: RevenueAmount{Amount: 12.3456, Count: 2}})
		require.NoError(t, err)
		assert.JSONEq(t, `{"start":1,"amount":12.35,"count":2}`, string(data))
	})
}

func TestRevenueStatsDatabaseMatrix(t *testing.T) {
	for _, dialect := range []string{"sqlite", "mysql", "postgres"} {
		t.Run(dialect, func(t *testing.T) {
			var driver gorm.Dialector
			switch dialect {
			case "sqlite":
				driver = sqlite.Open(filepath.Join(t.TempDir(), "revenue-stats.db"))
			case "mysql":
				dsn := os.Getenv("TEST_MYSQL_DSN")
				if dsn == "" {
					t.Skip("TEST_MYSQL_DSN is not configured")
				}
				driver = mysql.Open(dsn)
			case "postgres":
				dsn := os.Getenv("TEST_POSTGRES_DSN")
				if dsn == "" {
					t.Skip("TEST_POSTGRES_DSN is not configured")
				}
				driver = postgres.Open(dsn)
			}
			db, err := gorm.Open(driver, &gorm.Config{NamingStrategy: schema.NamingStrategy{TablePrefix: "revenue_stats_test_"}})
			require.NoError(t, err)
			sqlDB, err := db.DB()
			require.NoError(t, err)
			sqlDB.SetMaxOpenConns(2)
			previousDB, previousType := DB, common.MainDatabaseType()
			DB = db
			common.SetMainDatabaseType(common.DatabaseType(dialect))
			initCol()
			t.Cleanup(func() {
				DB = previousDB
				common.SetMainDatabaseType(previousType)
				initCol()
				assert.NoError(t, db.Migrator().DropTable(&TopUp{}, &User{}))
				assert.NoError(t, sqlDB.Close())
			})
			require.NoError(t, db.AutoMigrate(&User{}, &TopUp{}))
			var version string
			versionQuery := "SELECT version()"
			if dialect == "sqlite" {
				versionQuery = "SELECT sqlite_version()"
			}
			require.NoError(t, db.Raw(versionQuery).Scan(&version).Error)
			t.Logf("database version: %s", version)
			useRevenueSettings(t, operation_setting.QuotaDisplayTypeCNY, 7, "")

			cst := time.FixedZone("UTC+08:00", 8*60*60)
			at := func(month time.Month, day, hour int) int64 {
				return time.Date(2026, month, day, hour, 0, 0, 0, cst).Unix()
			}
			// Wednesday 2026-12-16 10:00 in UTC+8; the week started on Monday the 14th.
			now := time.Date(2026, 12, 16, 10, 0, 0, 0, cst)

			users := []User{
				{Id: 1, Username: "alice", DisplayName: "Alice", AffCode: "aff-alice", CreatedAt: at(12, 1, 0)},
				{Id: 2, Username: "bob", AffCode: "aff-bob", CreatedAt: at(10, 1, 0)},
				{Id: 3, Username: "carol", AffCode: "aff-carol", CreatedAt: at(9, 1, 0)},
				{Id: 4, Username: "dave", AffCode: "aff-dave", CreatedAt: at(12, 10, 0)},
			}
			require.NoError(t, db.Create(&users).Error)
			// dave registered before registration times were recorded and was deleted since.
			require.NoError(t, db.Model(&User{}).Where("id = ?", 4).UpdateColumn("created_at", 0).Error)
			require.NoError(t, db.Delete(&User{Id: 4}).Error)

			success := common.TopUpStatusSuccess
			orders := []TopUp{
				{TradeNo: "a-today-epay", UserId: 1, Money: 70, PaymentMethod: "alipay", Status: success, CompleteTime: at(12, 16, 9)},
				{TradeNo: "b-yesterday-stripe", UserId: 1, Money: 10, PaymentMethod: PaymentMethodStripe, PaymentProvider: PaymentProviderStripe, Status: success, CompleteTime: at(12, 15, 9)},
				{TradeNo: "c-yesterday-evening", UserId: 2, Money: 20, PaymentCurrency: "USD", PaymentMethod: PaymentMethodNowPayments, PaymentProvider: PaymentProviderNowPayments, Status: success, CompleteTime: at(12, 15, 20)},
				{TradeNo: "d-last-week-create-time", UserId: 2, Money: 100, PaymentCurrency: "CNY", PaymentMethod: "wxpay", PaymentProvider: PaymentProviderEpay, Status: success, CreateTime: at(12, 10, 12)},
				{TradeNo: "e-last-week-early", UserId: 3, Money: 50, PaymentCurrency: "CNY", PaymentMethod: "alipay", PaymentProvider: PaymentProviderEpay, Status: success, CompleteTime: at(12, 8, 9)},
				{TradeNo: "f-last-month-subscription", UserId: 3, Money: 30, PaymentCurrency: "CNY", PaymentMethod: "alipay", PaymentProvider: PaymentProviderEpay, OrderType: OrderTypeSubscription, Status: success, CompleteTime: at(11, 10, 9)},
				{TradeNo: "g-euro", UserId: 3, Money: 9, PaymentCurrency: "EUR", PaymentMethod: PaymentMethodCreem, PaymentProvider: PaymentProviderCreem, Status: success, CompleteTime: at(12, 16, 8)},
				{TradeNo: "h-wallet-subscription", UserId: 1, Money: 999, PaymentCurrency: "CNY", PaymentMethod: PaymentMethodBalance, PaymentProvider: PaymentProviderBalance, OrderType: OrderTypeSubscription, Status: success, CompleteTime: at(12, 16, 9)},
				{TradeNo: "i-pending", UserId: 2, Money: 500, PaymentCurrency: "CNY", PaymentMethod: "alipay", PaymentProvider: PaymentProviderEpay, Status: common.TopUpStatusPending, CreateTime: at(12, 16, 9)},
				{TradeNo: "j-today-code-purchase", UserId: 4, Money: 5, PaymentMethod: PaymentMethodWaffo, PaymentProvider: PaymentProviderWaffo, OrderType: OrderTypeRedemption, Status: success, CompleteTime: at(12, 16, 8)},
				{TradeNo: "k-october", UserId: 3, Money: 40, PaymentCurrency: "CNY", PaymentMethod: "alipay", PaymentProvider: PaymentProviderEpay, Status: success, CompleteTime: at(10, 5, 9)},
				{TradeNo: "l-null-complete-time", UserId: 1, Money: 7, PaymentCurrency: "CNY", PaymentMethod: "alipay", PaymentProvider: PaymentProviderEpay, Status: success, CreateTime: at(12, 16, 7)},
			}
			require.NoError(t, db.Create(&orders).Error)
			require.NoError(t, db.Model(&TopUp{}).Where("trade_no = ?", "l-null-complete-time").UpdateColumn("complete_time", gorm.Expr("NULL")).Error)

			amount := func(value float64, count int) RevenueAmount {
				return RevenueAmount{Amount: RevenueMoney(value), Count: count}
			}
			assertAmount := func(t *testing.T, want RevenueAmount, got RevenueAmount) {
				t.Helper()
				assert.InDelta(t, float64(want.Amount), float64(got.Amount), 1e-6)
				assert.Equal(t, want.Count, got.Count)
			}

			t.Run("overview compares the same elapsed time", func(t *testing.T) {
				overview, err := GetRevenueOverview(now)
				require.NoError(t, err)
				assert.Equal(t, "CNY", overview.Currency.Code)
				assert.Equal(t, at(12, 16, 0), overview.Today.Start)
				assert.Equal(t, at(12, 14, 0), overview.Week.Start)
				assert.Equal(t, at(12, 1, 0), overview.Month.Start)
				for _, tc := range []struct {
					name                        string
					period                      RevenuePeriod
					current, previous, prevFull RevenueAmount
				}{
					// Yesterday's 20:00 order is after 10:00, so only the full day has it.
					{name: "today", period: overview.Today, current: amount(112, 3), previous: amount(70, 1), prevFull: amount(210, 2)},
					{name: "week", period: overview.Week, current: amount(322, 5), previous: amount(50, 1), prevFull: amount(150, 2)},
					{name: "month", period: overview.Month, current: amount(472, 7), previous: amount(30, 1), prevFull: amount(30, 1)},
				} {
					t.Run(tc.name, func(t *testing.T) {
						assertAmount(t, tc.current, tc.period.Current)
						assertAmount(t, tc.previous, tc.period.Previous)
						assertAmount(t, tc.prevFull, tc.period.PreviousFull)
					})
				}
				assert.Equal(t, []RevenueSourceTotal{
					{Currency: "CNY", Amount: 227, Count: 4, Converted: true},
					{Currency: "USD", Amount: 35, Count: 3, Converted: true},
					{Currency: "EUR", Amount: 9, Count: 1, Converted: false},
				}, overview.Sources)
			})

			t.Run("daily trend", func(t *testing.T) {
				trend, err := GetRevenueTrend(now, RevenueGranularityDay, RevenueRanges["7d"])
				require.NoError(t, err)
				require.Len(t, trend.Buckets, 7)
				assert.Equal(t, at(12, 10, 0), trend.Buckets[0].Start)
				assertAmount(t, amount(100, 1), trend.Buckets[0].RevenueAmount)
				assertAmount(t, amount(210, 2), trend.Buckets[5].RevenueAmount)
				assertAmount(t, amount(112, 3), trend.Buckets[6].RevenueAmount)
				assertAmount(t, amount(422, 6), trend.Total)
				methods := map[string]RevenueAmount{}
				for _, item := range trend.ByMethod {
					methods[item.Key] = item.RevenueAmount
				}
				assert.Equal(t, "nowpayments", trend.ByMethod[0].Key)
				assertAmount(t, amount(77, 2), methods["alipay"])
				assertAmount(t, amount(100, 1), methods["wxpay"])
				assertAmount(t, amount(70, 1), methods[PaymentMethodStripe])
				assertAmount(t, amount(35, 1), methods[PaymentMethodWaffo])
				require.Len(t, trend.ByOrderType, 2)
				assert.Equal(t, OrderTypeQuota, trend.ByOrderType[0].Key)
				assertAmount(t, amount(387, 5), trend.ByOrderType[0].RevenueAmount)
				assert.Equal(t, OrderTypeRedemption, trend.ByOrderType[1].Key)
			})

			t.Run("weekly trend starts on a monday", func(t *testing.T) {
				trend, err := GetRevenueTrend(now, RevenueGranularityWeek, RevenueRanges["30d"])
				require.NoError(t, err)
				require.Len(t, trend.Buckets, 5)
				assert.Equal(t, at(11, 16, 0), trend.Start)
				assertAmount(t, amount(150, 2), trend.Buckets[3].RevenueAmount)
				assertAmount(t, amount(322, 5), trend.Buckets[4].RevenueAmount)
				assertAmount(t, amount(472, 7), trend.Total)
			})

			t.Run("payers", func(t *testing.T) {
				payers, err := GetRevenuePayers(now, RevenueRanges["30d"])
				require.NoError(t, err)
				assert.Equal(t, 4, payers.Payers)
				assert.Equal(t, 7, payers.Orders)
				assert.InDelta(t, 472, float64(payers.Revenue), 1e-6)
				assert.InDelta(t, 118, float64(payers.Arppu), 1e-6)
				assert.InDelta(t, 1.75, payers.OrdersPerPayer, 1e-9)
				// carol paid before the range; dave's only order is his first.
				assert.Equal(t, 3, payers.FirstTimePayers)
				assert.Equal(t, 3, payers.RepeatPayers)
				assert.InDelta(t, 0.75, payers.RepeatRate, 1e-9)
				assert.InDelta(t, 437.0/472.0, payers.RepeatRevenueShare, 1e-9)
				assert.InDelta(t, 1, payers.Top5RevenueShare, 1e-9)
				// alice waited 14.375 days and bob 70.5; dave's registration time is unknown.
				require.NotNil(t, payers.AvgDaysToFirstPayment)
				assert.InDelta(t, 42.4375, *payers.AvgDaysToFirstPayment, 1e-9)
			})

			t.Run("monthly summary", func(t *testing.T) {
				monthly, err := GetRevenueMonthly(now, 3)
				require.NoError(t, err)
				require.Len(t, monthly.Months, 3)
				december, november, october := monthly.Months[0], monthly.Months[1], monthly.Months[2]
				assert.Equal(t, at(12, 1, 0), december.Start)
				assertAmount(t, amount(472, 7), december.RevenueAmount)
				assert.InDelta(t, 472.0/7.0, float64(december.AvgOrderValue), 1e-6)
				assert.InDelta(t, 30, float64(december.PreviousAmount), 1e-6)
				assertAmount(t, amount(30, 1), november.RevenueAmount)
				assert.InDelta(t, 40, float64(november.PreviousAmount), 1e-6)
				assert.Equal(t, at(10, 1, 0), october.Start)
				assertAmount(t, amount(40, 1), october.RevenueAmount)
				assert.Zero(t, october.PreviousAmount)
			})

			t.Run("top users include deleted users", func(t *testing.T) {
				ranking, err := GetRevenueTopUsers(now, RevenueRanges["30d"], 10)
				require.NoError(t, err)
				assertAmount(t, amount(472, 7), ranking.Total)
				require.Len(t, ranking.Users, 4)
				assert.Equal(t, "bob", ranking.Users[0].Username)
				assertAmount(t, amount(240, 2), ranking.Users[0].RevenueAmount)
				assert.Equal(t, at(12, 15, 20), ranking.Users[0].LastPaidAt)
				assert.Equal(t, "Alice", ranking.Users[1].DisplayName)
				assert.Equal(t, "dave", ranking.Users[3].Username)

				limited, err := GetRevenueTopUsers(now, RevenueRanges["30d"], 2)
				require.NoError(t, err)
				require.Len(t, limited.Users, 2)
				assertAmount(t, amount(472, 7), limited.Total)
			})
		})
	}
}
