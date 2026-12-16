package model

import (
	"errors"
	"fmt"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/mysql"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/schema"
)

func TestSearchRedemptionsFiltersAndPaginates(t *testing.T) {
	require.NoError(t, DB.AutoMigrate(&Redemption{}))
	require.NoError(t, DB.Session(&gorm.Session{AllowGlobalUpdate: true}).Unscoped().Delete(&Redemption{}).Error)
	t.Cleanup(func() {
		require.NoError(t, DB.Session(&gorm.Session{AllowGlobalUpdate: true}).Unscoped().Delete(&Redemption{}).Error)
	})

	now := common.GetTimestamp()
	redemptions := []Redemption{
		{Id: 1, Name: "alpha-active", Key: "00000000000000000000000000000001", Status: common.RedemptionCodeStatusEnabled, ExpiredTime: 0},
		{Id: 2, Name: "alpha-future", Key: "00000000000000000000000000000002", Status: common.RedemptionCodeStatusEnabled, ExpiredTime: now + 3600},
		{Id: 3, Name: "alpha-expired", Key: "00000000000000000000000000000003", Status: common.RedemptionCodeStatusEnabled, ExpiredTime: now - 10},
		{Id: 4, Name: "beta-disabled", Key: "00000000000000000000000000000004", Status: common.RedemptionCodeStatusDisabled, ExpiredTime: 0},
		{Id: 5, Name: "beta-used", Key: "00000000000000000000000000000005", Status: common.RedemptionCodeStatusUsed, ExpiredTime: 0},
	}
	require.NoError(t, DB.Create(&redemptions).Error)

	tests := []struct {
		name      string
		keyword   string
		status    string
		startIdx  int
		num       int
		wantTotal int64
		wantIds   []int
	}{
		{
			name:      "no filters returns all rows",
			num:       10,
			wantTotal: 5,
			wantIds:   []int{5, 4, 3, 2, 1},
		},
		{
			name:      "keyword filters by name prefix",
			keyword:   "alpha",
			num:       10,
			wantTotal: 3,
			wantIds:   []int{3, 2, 1},
		},
		{
			name:      "enabled status excludes expired rows",
			status:    "1",
			num:       10,
			wantTotal: 2,
			wantIds:   []int{2, 1},
		},
		{
			name:      "expired status returns enabled expired rows",
			status:    "expired",
			num:       10,
			wantTotal: 1,
			wantIds:   []int{3},
		},
		{
			name:      "disabled status",
			status:    "2",
			num:       10,
			wantTotal: 1,
			wantIds:   []int{4},
		},
		{
			name:      "used status",
			status:    "3",
			num:       10,
			wantTotal: 1,
			wantIds:   []int{5},
		},
		{
			name:      "pagination keeps unpaged total",
			startIdx:  1,
			num:       2,
			wantTotal: 5,
			wantIds:   []int{4, 3},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rows, total, err := SearchRedemptions(tt.keyword, tt.status, tt.startIdx, tt.num)
			require.NoError(t, err)
			assert.Equal(t, tt.wantTotal, total)
			gotIds := make([]int, 0, len(rows))
			for _, row := range rows {
				gotIds = append(gotIds, row.Id)
			}
			assert.Equal(t, tt.wantIds, gotIds)
		})
	}
}

func TestBatchDeleteRedemptionsDeletesOnlyRequestedCodes(t *testing.T) {
	require.NoError(t, DB.AutoMigrate(&Redemption{}))
	require.NoError(t, DB.Session(&gorm.Session{AllowGlobalUpdate: true}).Unscoped().Delete(&Redemption{}).Error)
	t.Cleanup(func() {
		require.NoError(t, DB.Session(&gorm.Session{AllowGlobalUpdate: true}).Unscoped().Delete(&Redemption{}).Error)
	})

	redemptions := []Redemption{
		{Id: 101, Name: "batch-one", Key: "00000000000000000000000000000101", Status: common.RedemptionCodeStatusEnabled},
		{Id: 102, Name: "batch-two", Key: "00000000000000000000000000000102", Status: common.RedemptionCodeStatusEnabled},
		{Id: 103, Name: "batch-keep", Key: "00000000000000000000000000000103", Status: common.RedemptionCodeStatusEnabled},
	}
	require.NoError(t, DB.Create(&redemptions).Error)

	deletedCount, err := BatchDeleteRedemptions([]int{101, 102, 102})
	require.NoError(t, err)
	assert.Equal(t, int64(2), deletedCount)

	var remaining []Redemption
	require.NoError(t, DB.Order("id asc").Find(&remaining).Error)
	require.Len(t, remaining, 1)
	assert.Equal(t, 103, remaining[0].Id)
}

func setupRedeemFixture(t *testing.T, quota int) (userId int, key string) {
	t.Helper()
	require.NoError(t, DB.AutoMigrate(&Redemption{}))
	require.NoError(t, DB.Session(&gorm.Session{AllowGlobalUpdate: true}).Unscoped().Delete(&Redemption{}).Error)
	t.Cleanup(func() {
		require.NoError(t, DB.Session(&gorm.Session{AllowGlobalUpdate: true}).Unscoped().Delete(&Redemption{}).Error)
		DB.Exec("DELETE FROM users")
		DB.Exec("DELETE FROM logs")
	})

	user := &User{Username: "redeem-user", Password: "password", Status: common.UserStatusEnabled, Quota: 0}
	require.NoError(t, DB.Create(user).Error)

	key = "10000000000000000000000000000001"
	redemption := &Redemption{
		Name:        "redeem-test",
		Key:         key,
		Status:      common.RedemptionCodeStatusEnabled,
		Quota:       quota,
		CreatedTime: common.GetTimestamp(),
	}
	require.NoError(t, DB.Create(redemption).Error)
	return user.Id, key
}

func TestRedemptionRetriesOnlyLockedDatabaseErrors(t *testing.T) {
	// Driver errors reach callers wrapped with a public text; the retry check
	// reads the driver's.
	for _, tc := range []struct {
		err   error
		retry bool
	}{
		{protectDatabaseError(errors.New("database is locked (5) (SQLITE_BUSY)")), true},
		{protectDatabaseError(errors.New("database table is locked")), true},
		{protectDatabaseError(errors.New("UNIQUE constraint failed: redemptions.key")), false},
		{ErrRedeemFailed, false},
		{nil, false},
	} {
		assert.Equal(t, tc.retry, isRetryableRedemptionError(tc.err), "%v", tc.err)
	}
}

func TestRedeemCreditsQuotaExactlyOnce(t *testing.T) {
	userId, key := setupRedeemFixture(t, 500)

	quota, err := Redeem(key, userId)
	require.NoError(t, err)
	assert.Equal(t, 500, quota)

	var user User
	require.NoError(t, DB.First(&user, "id = ?", userId).Error)
	assert.Equal(t, 500, user.Quota)

	var redemption Redemption
	require.NoError(t, DB.First(&redemption, "name = ?", "redeem-test").Error)
	assert.Equal(t, common.RedemptionCodeStatusUsed, redemption.Status)
	assert.Equal(t, userId, redemption.UsedUserId)

	// Redeeming the same code again must fail and must not credit quota.
	_, err = Redeem(key, userId)
	require.Error(t, err)
	require.NoError(t, DB.First(&user, "id = ?", userId).Error)
	assert.Equal(t, 500, user.Quota)
}

func TestRedeemTrimsSubmittedKey(t *testing.T) {
	userId, key := setupRedeemFixture(t, 500)

	quota, err := Redeem(" \t"+key+"\n", userId)
	require.NoError(t, err)
	assert.Equal(t, 500, quota)

	var user User
	require.NoError(t, DB.First(&user, "id = ?", userId).Error)
	assert.Equal(t, 500, user.Quota)
}

func TestRedeemRejectsWalletOverflow(t *testing.T) {
	userId, key := setupRedeemFixture(t, 11)
	require.NoError(t, DB.Model(&User{}).Where("id = ?", userId).Update("quota", common.MaxWalletQuota-10).Error)

	_, err := Redeem(key, userId)
	require.ErrorIs(t, err, ErrRedeemFailed)

	var user User
	require.NoError(t, DB.First(&user, "id = ?", userId).Error)
	assert.Equal(t, common.MaxWalletQuota-10, user.Quota)

	var redemption Redemption
	require.NoError(t, DB.First(&redemption, "key = ?", key).Error)
	assert.Equal(t, common.RedemptionCodeStatusEnabled, redemption.Status)
}

func TestRedemptionQuotaRejectsWalletOverflow(t *testing.T) {
	setupRedeemFixture(t, 500)

	redemption := &Redemption{
		Name:        "overflow-redemption",
		Key:         "10000000000000000000000000000002",
		Status:      common.RedemptionCodeStatusEnabled,
		Quota:       common.MaxWalletQuota + 1,
		CreatedTime: common.GetTimestamp(),
	}
	require.Error(t, redemption.Insert())
}

// Exactly one of several concurrent redeems of the same code may win, and
// quota must be credited exactly once.
func TestRedeemConcurrentSingleSuccess(t *testing.T) {
	userId, key := setupRedeemFixture(t, 300)

	const goroutines = 5
	successes := make([]bool, goroutines)
	var wg sync.WaitGroup
	wg.Add(goroutines)
	for i := range goroutines {
		go func(idx int) {
			defer wg.Done()
			if _, err := Redeem(key, userId); err == nil {
				successes[idx] = true
			}
		}(i)
	}
	wg.Wait()

	successCount := 0
	for _, ok := range successes {
		if ok {
			successCount++
		}
	}
	assert.Equal(t, 1, successCount, "exactly one concurrent redeem should succeed")

	var user User
	require.NoError(t, DB.First(&user, "id = ?", userId).Error)
	assert.Equal(t, 300, user.Quota, "quota must be credited exactly once")
}

func TestRedeemGrantsSubscriptionPlan(t *testing.T) {
	truncateTables(t)
	require.NoError(t, DB.AutoMigrate(&Redemption{}))
	require.NoError(t, DB.Session(&gorm.Session{AllowGlobalUpdate: true}).Unscoped().Delete(&Redemption{}).Error)
	t.Cleanup(func() {
		require.NoError(t, DB.Session(&gorm.Session{AllowGlobalUpdate: true}).Unscoped().Delete(&Redemption{}).Error)
	})

	user := &User{
		Username: "subscription-redeem-user",
		Password: "password",
		Status:   common.UserStatusEnabled,
		Quota:    0,
	}
	require.NoError(t, DB.Create(user).Error)
	plan := &SubscriptionPlan{
		Id:               9801,
		Title:            "Redeemed Pro",
		Enabled:          true,
		DurationUnit:     SubscriptionDurationMonth,
		DurationValue:    1,
		TotalAmount:      5000,
		QuotaResetPeriod: SubscriptionResetNever,
		UpgradeGroup:     "vip",
	}
	require.NoError(t, DB.Create(plan).Error)
	redemption := &Redemption{
		Name:               "subscription-redeem",
		Key:                "20000000000000000000000000000001",
		Status:             common.RedemptionCodeStatusEnabled,
		SubscriptionPlanId: plan.Id,
		CreatedTime:        common.GetTimestamp(),
	}
	require.NoError(t, DB.Create(redemption).Error)

	result, err := RedeemWithResult(redemption.Key, user.Id)
	require.NoError(t, err)
	assert.Zero(t, result.Quota)
	assert.Equal(t, plan.Id, result.SubscriptionPlanId)
	assert.Equal(t, plan.Title, result.SubscriptionPlanTitle)

	var sub UserSubscription
	require.NoError(t, DB.Where("user_id = ? AND plan_id = ?", user.Id, plan.Id).First(&sub).Error)
	assert.Equal(t, "active", sub.Status)
	assert.Equal(t, "redemption", sub.Source)
	assert.Equal(t, plan.TotalAmount, sub.AmountTotal)

	require.NoError(t, DB.First(user, user.Id).Error)
	assert.Zero(t, user.Quota)
	assert.Equal(t, "vip", user.Group)

	var redeemed Redemption
	require.NoError(t, DB.First(&redeemed, redemption.Id).Error)
	assert.Zero(t, redeemed.Quota)
}

func TestSubscriptionRedemptionGrantsSelectedTier(t *testing.T) {
	truncateTables(t)
	require.NoError(t, DB.AutoMigrate(&Redemption{}))
	user := &User{Username: "tier-code-user", AffCode: "tier-code", Quota: 500}
	require.NoError(t, DB.Create(user).Error)
	plan := &SubscriptionPlan{Id: 9803, Title: "Tier code", TotalAmount: 200, UsageTiers: `[{"multiplier":3,"price_amount":12}]`}
	require.NoError(t, DB.Create(plan).Error)
	InvalidateSubscriptionPlanCache(plan.Id)
	var code Redemption
	require.NoError(t, common.UnmarshalJsonStr(`{"subscription_multiplier":3}`, &code))
	code.Name, code.Key, code.SubscriptionPlanId = "Tier code", "50000000000000000000000000000001", plan.Id
	require.NoError(t, code.Insert())
	_, err := RedeemWithResult(code.Key, user.Id)
	require.NoError(t, err)
	var sub UserSubscription
	require.NoError(t, DB.Where("user_id = ?", user.Id).First(&sub).Error)
	assert.Equal(t, 3, sub.Multiplier)
	assert.EqualValues(t, 600, sub.AmountTotal)
	require.NoError(t, DB.First(user, user.Id).Error)
	assert.Equal(t, 500, user.Quota)
}

func TestSubscriptionRedemptionPersistsZeroWalletQuota(t *testing.T) {
	truncateTables(t)
	plan := &SubscriptionPlan{
		Id:            9802,
		Title:         "Subscription only",
		Enabled:       true,
		DurationUnit:  SubscriptionDurationMonth,
		DurationValue: 1,
	}
	require.NoError(t, DB.Create(plan).Error)

	redemption := &Redemption{
		Name:               "subscription-redemption",
		Key:                "30000000000000000000000000000001",
		SubscriptionPlanId: plan.Id,
		Quota:              100,
		CreatedTime:        common.GetTimestamp(),
	}
	require.NoError(t, redemption.Insert())

	var persisted Redemption
	require.NoError(t, DB.Where("key = ?", redemption.Key).First(&persisted).Error)
	assert.Zero(t, persisted.Quota)

	legacy := &Redemption{
		Name:               "legacy-subscription-redemption",
		Key:                "40000000000000000000000000000001",
		SubscriptionPlanId: plan.Id,
		Quota:              100,
		CreatedTime:        common.GetTimestamp(),
	}
	require.NoError(t, DB.Create(legacy).Error)
	require.NoError(t, normalizeSubscriptionRedemptionQuotas())
	persisted = Redemption{}
	require.NoError(t, DB.Where("key = ?", legacy.Key).First(&persisted).Error)
	assert.Zero(t, persisted.Quota)
}

// TestSubscriptionRedemptionRenewsActiveSubscription redeems plan codes for
// users who already hold the plan on every supported database: the active
// subscription is extended in place, converted to its own usage tier, instead
// of adding a second subscription that the plan limits would reject.
func TestSubscriptionRedemptionRenewsActiveSubscription(t *testing.T) {
	const day = int64(24 * 3600)
	tiers := `[{"multiplier":2,"price_amount":20}]`
	cases := []struct {
		name string
		plan SubscriptionPlan
		sub  UserSubscription
		// codeMultiplier is the usage tier the code was issued for.
		codeMultiplier int
		renewed        bool
		wantAdded      func(oldEnd int64) int64
		wantTotal      int64
		wantNextReset  func(sub UserSubscription) int64
	}{
		{
			name:           "same tier adds the whole period and its quota",
			plan:           SubscriptionPlan{DurationUnit: SubscriptionDurationMonth, DurationValue: 1, TotalAmount: 1000, QuotaResetPeriod: SubscriptionResetNever, MaxPurchasePerUser: 1, MaxActivePerUser: 1},
			sub:            UserSubscription{Multiplier: 1, AmountTotal: 1000, AmountUsed: 400},
			codeMultiplier: 1,
			renewed:        true,
			wantAdded:      func(oldEnd int64) int64 { return time.Unix(oldEnd, 0).AddDate(0, 1, 0).Unix() - oldEnd },
			wantTotal:      2000,
		},
		{
			name:           "lower tier adds its share of the period and its quota",
			plan:           SubscriptionPlan{DurationUnit: SubscriptionDurationDay, DurationValue: 30, TotalAmount: 1000, QuotaResetPeriod: SubscriptionResetNever, UsageTiers: tiers, MaxActivePerUser: 1},
			sub:            UserSubscription{Multiplier: 2, AmountTotal: 2000, AmountUsed: 1500},
			codeMultiplier: 1,
			renewed:        true,
			wantAdded:      func(int64) int64 { return 15 * day },
			wantTotal:      3000,
		},
		{
			name:           "resetting quota keeps its window and schedules resets past the old end",
			plan:           SubscriptionPlan{DurationUnit: SubscriptionDurationDay, DurationValue: 1, TotalAmount: 500, QuotaResetPeriod: SubscriptionResetCustom, QuotaResetCustomSeconds: 3600},
			sub:            UserSubscription{Multiplier: 1, AmountTotal: 500, AmountUsed: 200},
			codeMultiplier: 1,
			renewed:        true,
			wantAdded:      func(int64) int64 { return day },
			wantTotal:      500,
			wantNextReset:  func(sub UserSubscription) int64 { return sub.StartTime + 3600 },
		},
		{
			name:           "expired subscription is left alone and a new one starts",
			plan:           SubscriptionPlan{DurationUnit: SubscriptionDurationDay, DurationValue: 30, TotalAmount: 1000, QuotaResetPeriod: SubscriptionResetNever},
			sub:            UserSubscription{Multiplier: 1, AmountTotal: 1000, AmountUsed: 1000},
			codeMultiplier: 1,
			wantAdded:      func(int64) int64 { return 0 },
			wantTotal:      1000,
		},
	}
	for _, engine := range []string{"sqlite", "mysql", "postgres"} {
		t.Run(engine, func(t *testing.T) {
			var driver gorm.Dialector
			switch engine {
			case "sqlite":
				driver = sqlite.Open(":memory:")
			case "mysql":
				dsn := os.Getenv("TEST_MYSQL_DSN")
				if dsn == "" {
					t.Skip("TEST_MYSQL_DSN not configured")
				}
				driver = mysql.Open(dsn)
			case "postgres":
				dsn := os.Getenv("TEST_POSTGRES_DSN")
				if dsn == "" {
					t.Skip("TEST_POSTGRES_DSN not configured")
				}
				driver = postgres.New(postgres.Config{DSN: dsn, PreferSimpleProtocol: true})
			}
			prefix := fmt.Sprintf("redeem_renew_%d_", time.Now().UnixNano())
			db, err := gorm.Open(driver, &gorm.Config{NamingStrategy: schema.NamingStrategy{TablePrefix: prefix}})
			require.NoError(t, err)
			sqlDB, err := db.DB()
			require.NoError(t, err)
			if engine == "sqlite" {
				sqlDB.SetMaxOpenConns(1)
			}
			var version string
			versionQuery := "SELECT version()"
			if engine == "sqlite" {
				versionQuery = "SELECT sqlite_version()"
			}
			require.NoError(t, db.Raw(versionQuery).Scan(&version).Error)
			t.Logf("database version: %s", version)
			oldDB, oldLogDB, oldType, oldLogType := DB, LOG_DB, common.MainDatabaseType(), common.LogDatabaseType()
			DB, LOG_DB = db, db
			common.SetDatabaseTypes(common.DatabaseType(engine), common.DatabaseType(engine))
			initCol()
			tables := []any{&Redemption{}, &UserSubscription{}, &SubscriptionPlan{}, &User{}, &Log{}, &SystemTask{}}
			t.Cleanup(func() {
				DB, LOG_DB = oldDB, oldLogDB
				common.SetDatabaseTypes(oldType, oldLogType)
				initCol()
				require.NoError(t, db.Migrator().DropTable(tables...))
				require.NoError(t, sqlDB.Close())
			})
			require.NoError(t, db.AutoMigrate(tables...))

			for i, tc := range cases {
				t.Run(tc.name, func(t *testing.T) {
					name := fmt.Sprintf("renew-%d", i)
					user := &User{Username: name, AffCode: name, Group: "default"}
					require.NoError(t, db.Create(user).Error)
					plan := tc.plan
					plan.Title, plan.Enabled = name, true
					require.NoError(t, db.Create(&plan).Error)
					InvalidateSubscriptionPlanCache(plan.Id)
					now := getDBTimestamp(db)
					sub := tc.sub
					sub.UserId, sub.PlanId, sub.Status, sub.Source = user.Id, plan.Id, "active", "order"
					sub.StartTime, sub.EndTime = now-3000, now+300
					if !tc.renewed {
						sub.StartTime, sub.EndTime = now-31*day, now-day
					}
					require.NoError(t, db.Create(&sub).Error)
					code := &Redemption{Name: name, Key: fmt.Sprintf("6%031d", i), SubscriptionPlanId: plan.Id, SubscriptionMultiplier: tc.codeMultiplier, CreatedTime: now}
					require.NoError(t, code.Insert())

					result, err := RedeemWithResult(code.Key, user.Id)
					require.NoError(t, err)
					assert.Equal(t, tc.renewed, result.SubscriptionRenewed)
					assert.Equal(t, plan.Id, result.SubscriptionPlanId)

					var subs []UserSubscription
					require.NoError(t, db.Where("user_id = ?", user.Id).Order("id").Find(&subs).Error)
					extended := subs[0]
					assert.Equal(t, sub.EndTime+tc.wantAdded(sub.EndTime), extended.EndTime)
					assert.Equal(t, tc.wantTotal, extended.AmountTotal)
					assert.Equal(t, sub.AmountUsed, extended.AmountUsed)
					assert.Equal(t, sub.Multiplier, extended.Multiplier)
					if tc.wantNextReset != nil {
						assert.Equal(t, tc.wantNextReset(sub), extended.NextResetTime)
					}
					if tc.renewed {
						require.Len(t, subs, 1)
						assert.Equal(t, extended.EndTime, result.SubscriptionEndTime)
					} else {
						require.Len(t, subs, 2)
						assert.Equal(t, subs[1].EndTime, result.SubscriptionEndTime)
						assert.Equal(t, "redemption", subs[1].Source)
					}

					var redeemed Redemption
					require.NoError(t, db.Where(commonKeyCol+" = ?", code.Key).First(&redeemed).Error)
					assert.Equal(t, common.RedemptionCodeStatusUsed, redeemed.Status)
				})
			}
		})
	}
}
