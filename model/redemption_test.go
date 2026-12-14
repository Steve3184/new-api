package model

import (
	"errors"
	"sync"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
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
