package model

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/pkg/cachex"
	"github.com/samber/hot"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// Subscription duration units
const (
	SubscriptionDurationYear   = "year"
	SubscriptionDurationMonth  = "month"
	SubscriptionDurationDay    = "day"
	SubscriptionDurationHour   = "hour"
	SubscriptionDurationCustom = "custom"
)

// Subscription quota reset period
const (
	SubscriptionResetNever    = "never"
	SubscriptionResetDaily    = "daily"
	SubscriptionResetWeekly   = "weekly"
	SubscriptionResetMonthly  = "monthly"
	SubscriptionResetCustom   = "custom"
	SubscriptionResetFiveHour = "five_hour"
)

var (
	ErrSubscriptionOrderNotFound      = errors.New("subscription order not found")
	ErrSubscriptionOrderStatusInvalid = errors.New("subscription order status invalid")
)

const (
	subscriptionPlanCacheNamespace      = "new-api:subscription_plan:v2"
	subscriptionPlanInfoCacheNamespace  = "new-api:subscription_plan_info:v1"
	subscriptionRateLimitCacheNamespace = "new-api:subscription_rate_limit:v1"
)

var (
	subscriptionPlanCacheOnce      sync.Once
	subscriptionPlanInfoCacheOnce  sync.Once
	subscriptionRateLimitCacheOnce sync.Once

	subscriptionPlanCache      *cachex.HybridCache[SubscriptionPlan]
	subscriptionPlanInfoCache  *cachex.HybridCache[SubscriptionPlanInfo]
	subscriptionRateLimitCache *cachex.HybridCache[subscriptionRateLimitEntitlements]
)

func subscriptionPlanCacheTTL() time.Duration {
	ttlSeconds := common.GetEnvOrDefault("SUBSCRIPTION_PLAN_CACHE_TTL", 300)
	if ttlSeconds <= 0 {
		ttlSeconds = 300
	}
	return time.Duration(ttlSeconds) * time.Second
}

func subscriptionPlanInfoCacheTTL() time.Duration {
	ttlSeconds := common.GetEnvOrDefault("SUBSCRIPTION_PLAN_INFO_CACHE_TTL", 120)
	if ttlSeconds <= 0 {
		ttlSeconds = 120
	}
	return time.Duration(ttlSeconds) * time.Second
}

func subscriptionRateLimitCacheTTL() time.Duration {
	ttlSeconds := common.GetEnvOrDefault("SUBSCRIPTION_RATE_LIMIT_CACHE_TTL", 300)
	if ttlSeconds <= 0 {
		ttlSeconds = 300
	}
	return time.Duration(ttlSeconds) * time.Second
}

func subscriptionPlanCacheCapacity() int {
	capacity := common.GetEnvOrDefault("SUBSCRIPTION_PLAN_CACHE_CAP", 5000)
	if capacity <= 0 {
		capacity = 5000
	}
	return capacity
}

func subscriptionPlanInfoCacheCapacity() int {
	capacity := common.GetEnvOrDefault("SUBSCRIPTION_PLAN_INFO_CACHE_CAP", 10000)
	if capacity <= 0 {
		capacity = 10000
	}
	return capacity
}

func getSubscriptionPlanCache() *cachex.HybridCache[SubscriptionPlan] {
	subscriptionPlanCacheOnce.Do(func() {
		ttl := subscriptionPlanCacheTTL()
		subscriptionPlanCache = cachex.NewHybridCache[SubscriptionPlan](cachex.HybridCacheConfig[SubscriptionPlan]{
			Namespace: cachex.Namespace(subscriptionPlanCacheNamespace),
			Redis:     common.RDB,
			RedisEnabled: func() bool {
				return common.RedisEnabled && common.RDB != nil
			},
			RedisCodec: cachex.JSONCodec[SubscriptionPlan]{},
			Memory: func() *hot.HotCache[string, SubscriptionPlan] {
				return hot.NewHotCache[string, SubscriptionPlan](hot.LRU, subscriptionPlanCacheCapacity()).
					WithTTL(ttl).
					WithJanitor().
					Build()
			},
		})
	})
	return subscriptionPlanCache
}

func getSubscriptionPlanInfoCache() *cachex.HybridCache[SubscriptionPlanInfo] {
	subscriptionPlanInfoCacheOnce.Do(func() {
		ttl := subscriptionPlanInfoCacheTTL()
		subscriptionPlanInfoCache = cachex.NewHybridCache[SubscriptionPlanInfo](cachex.HybridCacheConfig[SubscriptionPlanInfo]{
			Namespace: cachex.Namespace(subscriptionPlanInfoCacheNamespace),
			Redis:     common.RDB,
			RedisEnabled: func() bool {
				return common.RedisEnabled && common.RDB != nil
			},
			RedisCodec: cachex.JSONCodec[SubscriptionPlanInfo]{},
			Memory: func() *hot.HotCache[string, SubscriptionPlanInfo] {
				return hot.NewHotCache[string, SubscriptionPlanInfo](hot.LRU, subscriptionPlanInfoCacheCapacity()).
					WithTTL(ttl).
					WithJanitor().
					Build()
			},
		})
	})
	return subscriptionPlanInfoCache
}

const MaxSubscriptionRateLimitRPM = 2147483647

type SubscriptionRateLimitGroup struct {
	Group string `json:"group"`
	RPM   int    `json:"rpm"`
}

func NormalizeSubscriptionRateLimitGroups(raw string) (string, []SubscriptionRateLimitGroup, error) {
	if strings.TrimSpace(raw) == "" {
		return "[]", []SubscriptionRateLimitGroup{}, nil
	}
	var values []SubscriptionRateLimitGroup
	if err := common.UnmarshalJsonStr(raw, &values); err != nil {
		return "", nil, fmt.Errorf("RPM 权益分组必须为 JSON 数组")
	}
	seen := make(map[string]struct{}, len(values))
	normalized := make([]SubscriptionRateLimitGroup, 0, len(values))
	for _, value := range values {
		value.Group = strings.TrimSpace(value.Group)
		if value.Group == "" {
			return "", nil, fmt.Errorf("RPM 权益分组不能为空")
		}
		if value.RPM <= 0 || value.RPM > MaxSubscriptionRateLimitRPM {
			return "", nil, fmt.Errorf("分组 %s 的 RPM 必须介于 1 和 %d 之间", value.Group, MaxSubscriptionRateLimitRPM)
		}
		if _, exists := seen[value.Group]; exists {
			return "", nil, fmt.Errorf("RPM 权益分组不能重复: %s", value.Group)
		}
		seen[value.Group] = struct{}{}
		normalized = append(normalized, value)
	}
	sort.Slice(normalized, func(i, j int) bool { return normalized[i].Group < normalized[j].Group })
	data, err := common.Marshal(normalized)
	if err != nil {
		return "", nil, err
	}
	return string(data), normalized, nil
}

type subscriptionRateLimitOverride struct {
	RPM     int   `json:"rpm"`
	EndTime int64 `json:"end_time"`
}

type subscriptionRateLimitEntitlements struct {
	Overrides map[string]subscriptionRateLimitOverride `json:"overrides"`
}

func getSubscriptionRateLimitCache() *cachex.HybridCache[subscriptionRateLimitEntitlements] {
	subscriptionRateLimitCacheOnce.Do(func() {
		ttl := subscriptionRateLimitCacheTTL()
		subscriptionRateLimitCache = cachex.NewHybridCache[subscriptionRateLimitEntitlements](cachex.HybridCacheConfig[subscriptionRateLimitEntitlements]{
			Namespace: cachex.Namespace(subscriptionRateLimitCacheNamespace),
			Redis:     common.RDB,
			RedisEnabled: func() bool {
				return common.RedisEnabled && common.RDB != nil
			},
			RedisCodec: cachex.JSONCodec[subscriptionRateLimitEntitlements]{},
			Memory: func() *hot.HotCache[string, subscriptionRateLimitEntitlements] {
				return hot.NewHotCache[string, subscriptionRateLimitEntitlements](hot.LRU, subscriptionPlanInfoCacheCapacity()).
					WithTTL(ttl).
					WithJanitor().
					Build()
			},
		})
	})
	return subscriptionRateLimitCache
}

func subscriptionPlanCacheKey(id int) string {
	if id <= 0 {
		return ""
	}
	return strconv.Itoa(id)
}

// InvalidateSubscriptionPlanCache drops a plan written on this node from the
// cache and tells the other nodes to drop their copies.
func InvalidateSubscriptionPlanCache(planId int) {
	if planId <= 0 {
		return
	}
	cache := getSubscriptionPlanCache()
	_, _ = cache.DeleteMany([]string{subscriptionPlanCacheKey(planId)})
	infoCache := getSubscriptionPlanInfoCache()
	_ = infoCache.Purge()
	_ = getSubscriptionRateLimitCache().Purge()
	invalidateSubscriptionBindingCache()
	BumpSyncTopic(SyncTopicSubscriptionPlans)
}

func InvalidateUserSubscriptionRateLimitCache(userId int) {
	if userId <= 0 {
		return
	}
	_, _ = getSubscriptionRateLimitCache().DeleteMany([]string{strconv.Itoa(userId)})
}

// DeleteSubscriptionPlan removes a plan only when no user currently has an
// active subscription for it. Expired and cancelled history remains intact.
func DeleteSubscriptionPlan(planId int) error {
	if planId <= 0 {
		return errors.New("invalid plan id")
	}
	err := DB.Transaction(func(tx *gorm.DB) error {
		var plan SubscriptionPlan
		if err := lockForUpdate(tx).Where("id = ?", planId).First(&plan).Error; err != nil {
			return err
		}
		if err := checkSubscriptionPlanRetainEntitlementsTx(tx, planId); err != nil {
			return err
		}
		return tx.Delete(&plan).Error
	})
	if err != nil {
		return err
	}
	InvalidateSubscriptionPlanCache(planId)
	return nil
}

// PurgeSubscriptionPlanCache drops every cached plan, so the next reads load
// them from the database.
func PurgeSubscriptionPlanCache() error {
	invalidateSubscriptionBindingCache()
	if err := getSubscriptionPlanCache().Purge(); err != nil {
		return err
	}
	return getSubscriptionPlanInfoCache().Purge()
}

// Subscription plan
type SubscriptionPlan struct {
	Id int `json:"id"`

	Title    string `json:"title" gorm:"type:varchar(128);not null"`
	Subtitle string `json:"subtitle" gorm:"type:varchar(255);default:''"`

	// Display money amount (follow existing code style: float64 for money)
	PriceAmount float64 `json:"price_amount" gorm:"type:decimal(10,6);not null;default:0"`
	Currency    string  `json:"currency" gorm:"type:varchar(8);not null;default:'USD'"`

	DurationUnit  string `json:"duration_unit" gorm:"type:varchar(16);not null;default:'month'"`
	DurationValue int    `json:"duration_value" gorm:"type:int;not null;default:1"`
	CustomSeconds int64  `json:"custom_seconds" gorm:"type:bigint;not null;default:0"`

	Enabled   bool `json:"enabled" gorm:"default:true"`
	SortOrder int  `json:"sort_order" gorm:"type:int;default:0"`

	AllowBalancePay *bool `json:"allow_balance_pay"`

	// Allow falling back to wallet balance after subscription quota is exhausted (empty = true)
	AllowWalletOverflow *bool   `json:"allow_wallet_overflow"`
	AllowExtraCredits   bool    `json:"allow_extra_credits" gorm:"not null;default:false"`
	ExtraCreditsRate    float64 `json:"extra_credits_rate" gorm:"type:decimal(18,6);not null;default:0"`

	StripePriceId         string `json:"stripe_price_id" gorm:"type:varchar(128);default:''"`
	CreemProductId        string `json:"creem_product_id" gorm:"type:varchar(128);default:''"`
	WaffoPancakeProductId string `json:"waffo_pancake_product_id" gorm:"type:varchar(128);default:''"`

	// Max purchases per user (0 = unlimited)
	MaxPurchasePerUser int `json:"max_purchase_per_user" gorm:"type:int;default:0"`
	MaxActivePerUser   int `json:"max_active_per_user" gorm:"type:int;default:0"`

	// Upgrade user group after purchase (empty = no change)
	UpgradeGroup string `json:"upgrade_group" gorm:"type:varchar(64);default:''"`

	// Downgrade user group on expiry (empty = revert to the group held before purchase)
	DowngradeGroup string `json:"downgrade_group" gorm:"type:varchar(64);default:''"`

	// SubscriptionGroup opts the plan into scoped billing; empty preserves legacy billing.
	SubscriptionGroup string `json:"subscription_group" gorm:"type:varchar(64);not null;default:''"`
	AutoCreateKey     bool   `json:"auto_create_key" gorm:"not null;default:false"`

	// Wallet-only group routing. In blacklist mode, listed groups bypass this
	// subscription; in whitelist mode, only listed groups may use it.
	WalletOnlyGroupsEnabled bool   `json:"wallet_only_groups_enabled"`
	WalletOnlyGroupsMode    string `json:"wallet_only_groups_mode" gorm:"type:varchar(16);default:'blacklist'"`
	WalletOnlyGroups        string `json:"wallet_only_groups" gorm:"type:text"`

	// RateLimitGroups stores JSON RPM entitlements for active subscribers.
	RateLimitGroups string `json:"rate_limit_groups" gorm:"type:text"`

	// Total quota (amount in quota units, 0 = unlimited)
	TotalAmount int64 `json:"total_amount" gorm:"type:bigint;not null;default:0"`

	// Additional independent usage caps. A zero value disables the cap.
	FiveHourLimit int64 `json:"five_hour_limit" gorm:"type:bigint;not null;default:0"`
	WeeklyLimit   int64 `json:"weekly_limit" gorm:"type:bigint;not null;default:0"`
	MonthlyLimit  int64 `json:"monthly_limit" gorm:"type:bigint;not null;default:0"`

	// Quota reset period for plan
	QuotaResetPeriod        string `json:"quota_reset_period" gorm:"type:varchar(16);default:'never'"`
	QuotaResetCustomSeconds int64  `json:"quota_reset_custom_seconds" gorm:"type:bigint;default:0"`

	// UsageTiers stores JSON usage multipliers sold beside the base 1x tier.
	UsageTiers string `json:"usage_tiers" gorm:"type:text"`
	// AllowTierSwitch lets subscribers move to a higher tier immediately and
	// pick another tier for their next renewal.
	AllowTierSwitch bool `json:"allow_tier_switch"`
	// UpgradePlanIds lists the plans (comma separated ids) a subscriber may upgrade to.
	UpgradePlanIds string `json:"upgrade_plan_ids" gorm:"type:text"`
	// AllowAutoRenew lets subscribers renew from wallet balance; it requires AllowBalancePay.
	AllowAutoRenew bool `json:"allow_auto_renew"`

	// UsageMultiplier is set on plan views returned by ForUsageTier.
	UsageMultiplier int `json:"-" gorm:"-"`

	CreatedAt int64 `json:"created_at" gorm:"bigint"`
	UpdatedAt int64 `json:"updated_at" gorm:"bigint"`
}

func (p *SubscriptionPlan) BeforeCreate(tx *gorm.DB) error {
	now := common.GetTimestamp()
	p.CreatedAt = now
	p.UpdatedAt = now
	return nil
}

func (p *SubscriptionPlan) BeforeUpdate(tx *gorm.DB) error {
	p.UpdatedAt = common.GetTimestamp()
	return nil
}

func (p *SubscriptionPlan) NormalizeDefaults() {
	if p.TotalAmount < 0 {
		// Benefits-only subscriptions do not consume quota, so independent
		// usage caps must not accidentally turn them into quota-limited plans.
		p.TotalAmount = -1
		p.FiveHourLimit = 0
		p.WeeklyLimit = 0
		p.MonthlyLimit = 0
	}
	if p.AllowBalancePay == nil {
		p.AllowBalancePay = common.GetPointer(true)
	}
	if p.AllowWalletOverflow == nil {
		p.AllowWalletOverflow = common.GetPointer(true)
	}
	p.WalletOnlyGroupsMode = NormalizeWalletOnlyGroupsMode(p.WalletOnlyGroupsMode)
	p.WalletOnlyGroups = NormalizeWalletOnlyGroups(p.WalletOnlyGroups)
	if strings.TrimSpace(p.UsageTiers) == "" {
		p.UsageTiers = "[]"
	}
	if !*p.AllowBalancePay {
		p.AllowAutoRenew = false
	}
}

func NormalizeWalletOnlyGroupsMode(mode string) string {
	if strings.EqualFold(strings.TrimSpace(mode), "whitelist") {
		return "whitelist"
	}
	return "blacklist"
}

func NormalizeWalletOnlyGroups(groups string) string {
	seen := make(map[string]struct{})
	values := make([]string, 0)
	for _, value := range strings.Split(groups, ",") {
		value = strings.TrimSpace(value)
		if value == "" {
			continue
		}
		if _, ok := seen[value]; ok {
			continue
		}
		seen[value] = struct{}{}
		values = append(values, value)
	}
	return strings.Join(values, ",")
}

func (p *SubscriptionPlan) IsWalletOnlyForGroup(group string, subscriptionOnly bool) bool {
	if p == nil {
		return false
	}
	if p.SubscriptionGroup != "" {
		return !subscriptionOnly || p.SubscriptionGroup != group
	}
	group = strings.TrimSpace(group)
	if subscriptionOnly {
		return true
	}
	if !p.WalletOnlyGroupsEnabled {
		return false
	}
	listed := false
	for _, value := range strings.Split(p.WalletOnlyGroups, ",") {
		if strings.TrimSpace(value) == group {
			listed = true
			break
		}
	}
	if p.WalletOnlyGroupsMode == "whitelist" {
		return !listed
	}
	return listed
}

// GetActiveSubscriptionRateLimit returns the highest RPM entitlement from the
// user's active subscriptions for the effective request group.
func GetActiveSubscriptionRateLimit(userId int, group string) (int, bool, error) {
	if userId <= 0 || strings.TrimSpace(group) == "" {
		return 0, false, nil
	}
	cacheKey := strconv.Itoa(userId)
	now := common.GetTimestamp()
	cache := getSubscriptionRateLimitCache()
	if cached, found, err := cache.Get(cacheKey); err == nil && found {
		if override, ok := cached.Overrides[group]; ok && override.EndTime > now {
			return override.RPM, true, nil
		}
		if _, ok := cached.Overrides[group]; !ok {
			return 0, false, nil
		}
	}

	type rateLimitRow struct {
		Groups  string `gorm:"column:rate_limit_groups"`
		EndTime int64  `gorm:"column:end_time"`
	}
	var rows []rateLimitRow
	if err := DB.Table("user_subscriptions AS subscriptions").
		Select("plans.rate_limit_groups AS rate_limit_groups, subscriptions.end_time AS end_time").
		Joins("JOIN subscription_plans AS plans ON plans.id = subscriptions.plan_id").
		Where("subscriptions.user_id = ? AND subscriptions.status = ? AND subscriptions.end_time > ?", userId, "active", now).
		Find(&rows).Error; err != nil {
		return 0, false, err
	}
	cacheValue := subscriptionRateLimitEntitlements{Overrides: make(map[string]subscriptionRateLimitOverride)}
	for _, row := range rows {
		_, groups, err := NormalizeSubscriptionRateLimitGroups(row.Groups)
		if err != nil {
			continue
		}
		for _, rateLimit := range groups {
			current, exists := cacheValue.Overrides[rateLimit.Group]
			if !exists || rateLimit.RPM > current.RPM || (rateLimit.RPM == current.RPM && row.EndTime > current.EndTime) {
				cacheValue.Overrides[rateLimit.Group] = subscriptionRateLimitOverride{RPM: rateLimit.RPM, EndTime: row.EndTime}
			}
		}
	}
	_ = cache.SetWithTTL(cacheKey, cacheValue, subscriptionRateLimitCacheTTL())
	override, found := cacheValue.Overrides[group]
	return override.RPM, found, nil
}

// Subscription order (payment -> webhook -> create UserSubscription)
type SubscriptionOrder struct {
	Id     int     `json:"id"`
	UserId int     `json:"user_id" gorm:"index"`
	PlanId int     `json:"plan_id" gorm:"index"`
	Money  float64 `json:"money"`

	PaymentCurrency string `json:"payment_currency" gorm:"type:varchar(3)"`
	TradeNo         string `json:"trade_no" gorm:"unique;type:varchar(255);index"`
	PaymentMethod   string `json:"payment_method" gorm:"type:varchar(50)"`
	PaymentProvider string `json:"payment_provider" gorm:"type:varchar(50);default:''"`
	EpayGatewayID   string `json:"epay_gateway_id" gorm:"type:varchar(100);index"`
	Status          string `json:"status"`
	CreateTime      int64  `json:"create_time"`
	CompleteTime    int64  `json:"complete_time"`

	// Multiplier is the usage tier bought by this order.
	Multiplier int `json:"multiplier" gorm:"type:int;not null;default:1"`
	// OrderType is purchase, renew or upgrade.
	OrderType string `json:"order_type" gorm:"type:varchar(16);default:'purchase'"`

	ProviderPayload   string `json:"provider_payload" gorm:"type:text"`
	LegacyCycleGroups string `json:"-" gorm:"type:text"`

	// RenewSubscriptionId is the subscription a renew order extends.
	RenewSubscriptionId int `json:"renew_subscription_id" gorm:"default:0"`
	// PromoCodeId marks an order placed with a promo code.
	PromoCodeId int `json:"promo_code_id" gorm:"default:0"`
}

func (o *SubscriptionOrder) Insert() error {
	return o.InsertWithPromo(nil)
}

// InsertWithPromo inserts a pending order and, in the same transaction, the
// reservation of its promo code. A nil reservation inserts the order alone.
func (o *SubscriptionOrder) InsertWithPromo(reservation *PromoReservation) error {
	return DB.Transaction(func(tx *gorm.DB) error {
		return o.insertTx(tx, reservation)
	})
}

func (o *SubscriptionOrder) insertTx(tx *gorm.DB, reservation *PromoReservation) error {
	if o.CreateTime == 0 {
		o.CreateTime = common.GetTimestamp()
	}
	var user User
	if err := lockForUpdate(tx).Select("id").Where("id = ?", o.UserId).First(&user).Error; err != nil {
		return err
	}
	plan, err := syncSubscriptionPlanEntitlementTx(tx, o.PlanId)
	if err != nil {
		return err
	}
	if err := o.prepareLegacyCheckoutTx(tx, plan); err != nil {
		return err
	}
	if o.RenewSubscriptionId > 0 {
		o.OrderType = SubscriptionOrderTypeRenew
		if err := checkSubscriptionRenewalTx(tx, o.UserId, o.RenewSubscriptionId, plan, o.Multiplier); err != nil {
			return err
		}
	} else if err := CheckSubscriptionPurchaseCapacity(tx, o.UserId, plan); err != nil {
		return err
	}
	if reservation != nil {
		if err := reservePromoUsageTx(tx, reservation, o.UserId, o.TradeNo, PromoScopeSubscription); err != nil {
			return err
		}
		o.PromoCodeId = reservation.Checkout.Promo.Id
	}
	return tx.Create(o).Error
}

func (o *SubscriptionOrder) Update() error {
	return DB.Save(o).Error
}

func GetSubscriptionOrderByTradeNo(tradeNo string) *SubscriptionOrder {
	if tradeNo == "" {
		return nil
	}
	var order SubscriptionOrder
	if err := DB.Where("trade_no = ?", tradeNo).First(&order).Error; err != nil {
		return nil
	}
	return &order
}

// User subscription instance
type UserSubscription struct {
	Id     int `json:"id"`
	UserId int `json:"user_id" gorm:"index;index:idx_user_sub_active,priority:1"`
	PlanId int `json:"plan_id" gorm:"index"`

	AmountTotal              int64  `json:"amount_total" gorm:"type:bigint;not null;default:0"`
	AmountUsed               int64  `json:"amount_used" gorm:"type:bigint;not null;default:0"`
	ExtraCreditsTotal        int64  `json:"extra_credits_total" gorm:"type:bigint;not null;default:0"`
	ExtraCreditsUsed         int64  `json:"extra_credits_used" gorm:"type:bigint;not null;default:0"`
	ExtraCreditsGroups       string `json:"-" gorm:"type:text"`
	ExtraCreditsScopedGroups string `json:"-" gorm:"type:text"`
	FundingReserved          int64  `json:"-" gorm:"type:bigint;not null;default:0"`
	ExtraCreditsCanPurchase  bool   `json:"extra_credits_can_purchase" gorm:"-"`
	UsageResetVersion        int64  `json:"-" gorm:"type:bigint;not null;default:0"`
	FiveHourResetVersion     int64  `json:"-" gorm:"type:bigint;not null;default:0"`
	WeeklyResetVersion       int64  `json:"-" gorm:"type:bigint;not null;default:0"`
	MonthlyResetVersion      int64  `json:"-" gorm:"type:bigint;not null;default:0"`

	StartTime int64  `json:"start_time" gorm:"bigint"`
	EndTime   int64  `json:"end_time" gorm:"bigint;index;index:idx_user_sub_active,priority:3"`
	Status    string `json:"status" gorm:"type:varchar(32);index;index:idx_user_sub_active,priority:2"` // active/expired/cancelled

	Source string `json:"source" gorm:"type:varchar(32);default:'order'"` // order/admin/redemption

	// Groups from the old billing policy retained for this period only.
	LegacyCycleGroups string `json:"-" gorm:"type:text"`

	LastResetTime int64 `json:"last_reset_time" gorm:"type:bigint;default:0"`
	NextResetTime int64 `json:"next_reset_time" gorm:"type:bigint;default:0;index"`

	// Independent subscription usage caps are snapshotted from the plan so
	// changing a plan only affects subscriptions created after the change.
	FiveHourLimit         int64 `json:"five_hour_limit" gorm:"type:bigint;not null;default:0"`
	FiveHourUsed          int64 `json:"five_hour_used" gorm:"type:bigint;not null;default:0"`
	FiveHourLastResetTime int64 `json:"five_hour_last_reset_time" gorm:"type:bigint;default:0"`
	FiveHourNextResetTime int64 `json:"five_hour_next_reset_time" gorm:"type:bigint;default:0;index"`
	WeeklyLimit           int64 `json:"weekly_limit" gorm:"type:bigint;not null;default:0"`
	WeeklyUsed            int64 `json:"weekly_used" gorm:"type:bigint;not null;default:0"`
	WeeklyLastResetTime   int64 `json:"weekly_last_reset_time" gorm:"type:bigint;default:0"`
	WeeklyNextResetTime   int64 `json:"weekly_next_reset_time" gorm:"type:bigint;default:0;index"`
	MonthlyLimit          int64 `json:"monthly_limit" gorm:"type:bigint;not null;default:0"`
	MonthlyUsed           int64 `json:"monthly_used" gorm:"type:bigint;not null;default:0"`
	MonthlyLastResetTime  int64 `json:"monthly_last_reset_time" gorm:"type:bigint;default:0"`
	MonthlyNextResetTime  int64 `json:"monthly_next_reset_time" gorm:"type:bigint;default:0;index"`

	UpgradeGroup  string `json:"upgrade_group" gorm:"type:varchar(64);default:''"`
	PrevUserGroup string `json:"prev_user_group" gorm:"type:varchar(64);default:''"`

	// Downgrade target group on expiry (snapshot from plan; empty = revert to PrevUserGroup)
	DowngradeGroup string `json:"downgrade_group" gorm:"type:varchar(64);default:''"`

	// Whether wallet fallback is allowed after this subscription's quota is exhausted (snapshot from plan)
	AllowWalletOverflow bool `json:"allow_wallet_overflow"`

	// Multiplier is the usage tier of the current billing period.
	Multiplier int `json:"multiplier" gorm:"type:int;not null;default:1"`
	// PriceAmount is the list price paid for the current billing period and
	// values the upgrade credit. Nil marks rows created before it existed.
	PriceAmount *float64 `json:"price_amount" gorm:"type:decimal(10,6)"`
	// AutoRenew renews the subscription from wallet balance when it ends.
	AutoRenew bool `json:"auto_renew"`
	// RenewMultiplier is the usage tier for the next renewal (0 = keep Multiplier).
	RenewMultiplier int `json:"renew_multiplier" gorm:"type:int;not null;default:0"`

	CreatedAt int64 `json:"created_at" gorm:"bigint"`
	UpdatedAt int64 `json:"updated_at" gorm:"bigint"`
}

func (s *UserSubscription) BeforeCreate(tx *gorm.DB) error {
	now := common.GetTimestamp()
	s.CreatedAt = now
	s.UpdatedAt = now
	return nil
}

func (s *UserSubscription) BeforeUpdate(tx *gorm.DB) error {
	s.UpdatedAt = common.GetTimestamp()
	return nil
}

type SubscriptionSummary struct {
	Subscription *UserSubscription `json:"subscription"`
}

type SubscriptionResetResult struct {
	PlanId           int    `json:"plan_id"`
	MatchedCount     int    `json:"matched_count"`
	ResetCount       int    `json:"reset_count"`
	UserCount        int    `json:"user_count"`
	AdvanceResetTime bool   `json:"advance_reset_time"`
	PlanTitle        string `json:"-"`
	AffectedUserIds  []int  `json:"-"`
}

// SubscriptionResetOptions controls which usage buckets an administrator
// clears. ResetMonthly is kept internal to the compatibility wrapper and is
// also selected when the total quota option is requested, because the monthly
// cap is an independent view of the same billing-cycle usage.
type SubscriptionResetOptions struct {
	ResetTotal    bool
	ResetFiveHour bool
	ResetWeekly   bool
	ResetMonthly  bool
}

func allSubscriptionResetOptions() SubscriptionResetOptions {
	return SubscriptionResetOptions{
		ResetTotal:    true,
		ResetFiveHour: true,
		ResetWeekly:   true,
		ResetMonthly:  true,
	}
}

func calcPlanEndTime(start time.Time, plan *SubscriptionPlan) (int64, error) {
	if plan == nil {
		return 0, errors.New("plan is nil")
	}
	if plan.DurationValue <= 0 && plan.DurationUnit != SubscriptionDurationCustom {
		return 0, errors.New("duration_value must be > 0")
	}
	switch plan.DurationUnit {
	case SubscriptionDurationYear:
		return start.AddDate(plan.DurationValue, 0, 0).Unix(), nil
	case SubscriptionDurationMonth:
		return start.AddDate(0, plan.DurationValue, 0).Unix(), nil
	case SubscriptionDurationDay:
		return start.Add(time.Duration(plan.DurationValue) * 24 * time.Hour).Unix(), nil
	case SubscriptionDurationHour:
		return start.Add(time.Duration(plan.DurationValue) * time.Hour).Unix(), nil
	case SubscriptionDurationCustom:
		if plan.CustomSeconds <= 0 {
			return 0, errors.New("custom_seconds must be > 0")
		}
		return start.Add(time.Duration(plan.CustomSeconds) * time.Second).Unix(), nil
	default:
		return 0, fmt.Errorf("invalid duration_unit: %s", plan.DurationUnit)
	}
}

func NormalizeResetPeriod(period string) string {
	switch strings.TrimSpace(period) {
	case SubscriptionResetDaily, SubscriptionResetWeekly, SubscriptionResetMonthly, SubscriptionResetCustom:
		return strings.TrimSpace(period)
	default:
		return SubscriptionResetNever
	}
}

func calcNextResetTime(base time.Time, plan *SubscriptionPlan, endUnix int64) int64 {
	if plan == nil {
		return 0
	}
	period := NormalizeResetPeriod(plan.QuotaResetPeriod)
	return calcSubscriptionResetTime(base, period, plan.QuotaResetCustomSeconds, endUnix)
}

func calcSubscriptionUsageLimitNextResetTime(base time.Time, period string, endUnix int64) int64 {
	return calcSubscriptionResetTime(base, period, 0, endUnix)
}

func calcSubscriptionResetTime(base time.Time, period string, customSeconds int64, endUnix int64) int64 {
	if period == SubscriptionResetNever {
		return 0
	}
	var next time.Time
	switch period {
	case SubscriptionResetFiveHour:
		next = base.Add(5 * time.Hour)
	case SubscriptionResetDaily:
		next = time.Date(base.Year(), base.Month(), base.Day(), 0, 0, 0, 0, base.Location()).
			AddDate(0, 0, 1)
	case SubscriptionResetWeekly:
		// Align to next Monday 00:00
		weekday := int(base.Weekday()) // Sunday=0
		// Convert to Monday=1..Sunday=7
		if weekday == 0 {
			weekday = 7
		}
		daysUntil := 8 - weekday
		next = time.Date(base.Year(), base.Month(), base.Day(), 0, 0, 0, 0, base.Location()).
			AddDate(0, 0, daysUntil)
	case SubscriptionResetMonthly:
		// Align to first day of next month 00:00
		next = time.Date(base.Year(), base.Month(), 1, 0, 0, 0, 0, base.Location()).
			AddDate(0, 1, 0)
	case SubscriptionResetCustom:
		if customSeconds <= 0 {
			return 0
		}
		next = base.Add(time.Duration(customSeconds) * time.Second)
	default:
		return 0
	}
	if endUnix > 0 && next.Unix() > endUnix {
		return 0
	}
	return next.Unix()
}

func GetSubscriptionPlanById(id int) (*SubscriptionPlan, error) {
	return getSubscriptionPlanByIdTx(nil, id)
}

func getSubscriptionPlanByIdTx(tx *gorm.DB, id int) (*SubscriptionPlan, error) {
	if id <= 0 {
		return nil, errors.New("invalid plan id")
	}
	key := subscriptionPlanCacheKey(id)
	if key != "" {
		if cached, found, err := getSubscriptionPlanCache().Get(key); err == nil && found {
			cached.NormalizeDefaults()
			return &cached, nil
		}
	}
	var plan SubscriptionPlan
	query := DB
	if tx != nil {
		query = tx
	}
	if err := query.Where("id = ?", id).First(&plan).Error; err != nil {
		return nil, err
	}
	plan.NormalizeDefaults()
	_ = getSubscriptionPlanCache().SetWithTTL(key, plan, subscriptionPlanCacheTTL())
	return &plan, nil
}

func CountUserSubscriptionsByPlan(userId int, planId int) (int64, error) {
	if userId <= 0 || planId <= 0 {
		return 0, errors.New("invalid userId or planId")
	}
	var count int64
	if err := DB.Model(&UserSubscription{}).
		Where("user_id = ? AND plan_id = ?", userId, planId).
		Count(&count).Error; err != nil {
		return 0, err
	}
	return count, nil
}

// CheckSubscriptionPurchaseCapacity checks lifetime and currently active limits.
// Callers creating a subscription hold the user's row lock in the same transaction.
func CheckSubscriptionPurchaseCapacity(tx *gorm.DB, userId int, plan *SubscriptionPlan) error {
	if tx == nil {
		tx = DB
		if err := checkNewLegacySubscriptionPurchaseTx(tx, plan, userId); err != nil {
			return err
		}
	}
	if plan.MaxPurchasePerUser > 0 {
		var ids []int
		if err := lockForUpdate(tx).Model(&UserSubscription{}).Where("user_id = ? AND plan_id = ?", userId, plan.Id).Limit(plan.MaxPurchasePerUser).Pluck("id", &ids).Error; err != nil {
			return err
		}
		if len(ids) >= plan.MaxPurchasePerUser {
			return errors.New("已达到该套餐购买上限")
		}
	}
	if plan.MaxActivePerUser > 0 {
		var ids []int
		if err := lockForUpdate(tx).Model(&UserSubscription{}).Where("user_id = ? AND plan_id = ? AND status = ? AND end_time > ?", userId, plan.Id, "active", getDBTimestamp(tx)).Limit(plan.MaxActivePerUser).Pluck("id", &ids).Error; err != nil {
			return err
		}
		if len(ids) >= plan.MaxActivePerUser {
			return errors.New("已达到该套餐同时生效数量上限")
		}
	}
	return nil
}

func getUserGroupByIdTx(tx *gorm.DB, userId int) (string, error) {
	if userId <= 0 {
		return "", errors.New("invalid userId")
	}
	if tx == nil {
		tx = DB
	}
	var user User
	if err := lockForUpdate(tx).Select("group").First(&user, userId).Error; err != nil {
		return "", err
	}
	return user.Group, nil
}

func downgradeUserGroupForSubscriptionTx(tx *gorm.DB, sub *UserSubscription, now int64) (string, error) {
	if tx == nil || sub == nil {
		return "", errors.New("invalid downgrade args")
	}
	downgradeGroup := strings.TrimSpace(sub.DowngradeGroup)
	upgradeGroup := strings.TrimSpace(sub.UpgradeGroup)
	// Nothing to do if neither an explicit downgrade target nor an upgrade snapshot exists.
	if downgradeGroup == "" && upgradeGroup == "" {
		return "", nil
	}
	currentGroup, err := getUserGroupByIdTx(tx, sub.UserId)
	if err != nil {
		return "", err
	}
	// If another active upgraded subscription exists, keep the current group.
	var activeSub UserSubscription
	activeQuery := lockForUpdate(tx).Where("user_id = ? AND status = ? AND end_time > ? AND id <> ? AND upgrade_group <> ''",
		sub.UserId, "active", now, sub.Id).
		Order("end_time desc, id desc").
		Limit(1).
		Find(&activeSub)
	if activeQuery.Error != nil {
		return "", activeQuery.Error
	}
	if activeQuery.RowsAffected > 0 {
		return "", nil
	}
	// Determine the downgrade target: an explicit downgrade group takes precedence,
	// otherwise revert to the group held before purchase (legacy behavior).
	target := downgradeGroup
	if target == "" {
		// Legacy behavior: only revert when the subscription actually elevated the user.
		if currentGroup != upgradeGroup {
			return "", nil
		}
		target = strings.TrimSpace(sub.PrevUserGroup)
	}
	if target == "" || target == currentGroup {
		return "", nil
	}
	if err := tx.Model(&User{}).Where("id = ?", sub.UserId).
		Update("group", target).Error; err != nil {
		return "", err
	}
	return target, nil
}

func CreateUserSubscriptionFromPlanTx(tx *gorm.DB, userId int, plan *SubscriptionPlan, source string) (*UserSubscription, error) {
	return createUserSubscriptionTx(tx, userId, plan, source, true)
}

// createUserSubscriptionTx creates a subscription from plan, which may be a
// usage tier view. checkCapacity is false only when the new subscription
// replaces one of the same plan.
func createUserSubscriptionTx(tx *gorm.DB, userId int, plan *SubscriptionPlan, source string, checkCapacity bool) (*UserSubscription, error) {
	if tx == nil {
		return nil, errors.New("tx is nil")
	}
	if plan == nil || plan.Id == 0 {
		return nil, errors.New("invalid plan")
	}
	if userId <= 0 {
		return nil, errors.New("invalid user id")
	}
	var user User
	if err := lockForUpdate(tx).Select("id").Where("id = ?", userId).First(&user).Error; err != nil {
		return nil, err
	}
	// Serialize with plan rebind/delete and use the saved binding and key
	// policy even when the rest of this purchase uses a cached tier view.
	currentBinding, err := syncSubscriptionPlanEntitlementTx(tx, plan.Id)
	if err != nil {
		return nil, err
	}
	currentPlan := *plan
	currentPlan.SubscriptionGroup = currentBinding.SubscriptionGroup
	currentPlan.AutoCreateKey = currentBinding.AutoCreateKey
	plan = &currentPlan
	if checkCapacity {
		if err := CheckSubscriptionPurchaseCapacity(tx, userId, plan); err != nil {
			return nil, err
		}
	}
	// Admin, redemption and support grants were not paid for, so they carry
	// no upgrade credit.
	paidPrice := 0.0
	switch source {
	case "order", PaymentMethodBalance, SubscriptionSourceUpgrade:
		paidPrice = plan.PriceAmount
	}
	sub := &UserSubscription{
		UserId:         userId,
		PlanId:         plan.Id,
		Status:         "active",
		Source:         source,
		DowngradeGroup: strings.TrimSpace(plan.DowngradeGroup),
	}
	if err := sub.startBillingPeriod(plan, time.Unix(getDBTimestamp(tx), 0), paidPrice); err != nil {
		return nil, err
	}
	upgradeGroup := strings.TrimSpace(plan.UpgradeGroup)
	if plan.SubscriptionGroup != "" {
		// Scoped subscriptions grant access to the bound group without
		// changing the user's ordinary group or any legacy upgrade chain.
		upgradeGroup = ""
		sub.DowngradeGroup = ""
	}
	if upgradeGroup != "" {
		currentGroup, err := getUserGroupByIdTx(tx, userId)
		if err != nil {
			return nil, err
		}
		if currentGroup != upgradeGroup {
			sub.PrevUserGroup = currentGroup
			if err := tx.Model(&User{}).Where("id = ?", userId).
				Update("group", upgradeGroup).Error; err != nil {
				return nil, err
			}
		}
	}
	sub.UpgradeGroup = upgradeGroup
	if err := tx.Create(sub).Error; err != nil {
		return nil, err
	}
	if source == "order" || source == PaymentMethodBalance || source == SubscriptionSourceUpgrade {
		if err := ensureSubscriptionGroupKeyTx(tx, userId, plan); err != nil {
			return nil, err
		}
	}
	return sub, nil
}

// startBillingPeriod begins a fresh billing period at start: it snapshots the
// limits of plan (a usage tier view), clears usage and anchors every reset
// window. Changing a plan later only affects periods started after the change.
func (s *UserSubscription) startBillingPeriod(plan *SubscriptionPlan, start time.Time, paidPrice float64) error {
	endUnix, err := calcPlanEndTime(start, plan)
	if err != nil {
		return err
	}
	for _, version := range []int64{s.UsageResetVersion, s.FiveHourResetVersion, s.WeeklyResetVersion, s.MonthlyResetVersion} {
		if version == math.MaxInt64 {
			return errors.New("subscription reset version exhausted")
		}
	}
	s.UsageResetVersion++
	s.FiveHourResetVersion++
	s.WeeklyResetVersion++
	s.MonthlyResetVersion++
	s.Multiplier = max(plan.UsageMultiplier, 1)
	s.PriceAmount = &paidPrice
	s.LegacyCycleGroups = "{}"
	s.AmountTotal = plan.TotalAmount
	s.AmountUsed = 0
	s.StartTime = start.Unix()
	s.EndTime = endUnix
	s.NextResetTime = calcNextResetTime(start, plan, endUnix)
	s.LastResetTime = 0
	if s.NextResetTime > 0 {
		s.LastResetTime = start.Unix()
	}
	// A 5-hour window starts with the first successful consumption, not when
	// the period starts. Keep both timestamps empty until then.
	s.FiveHourLimit = plan.FiveHourLimit
	s.FiveHourUsed = 0
	s.FiveHourLastResetTime = 0
	s.FiveHourNextResetTime = 0
	s.WeeklyLimit = plan.WeeklyLimit
	s.WeeklyUsed = 0
	s.WeeklyLastResetTime = 0
	s.WeeklyNextResetTime = 0
	if plan.WeeklyLimit > 0 {
		s.WeeklyLastResetTime = start.Unix()
		s.WeeklyNextResetTime = calcSubscriptionUsageLimitNextResetTime(start, SubscriptionResetWeekly, endUnix)
	}
	s.MonthlyLimit = plan.MonthlyLimit
	s.MonthlyUsed = 0
	s.MonthlyLastResetTime = 0
	s.MonthlyNextResetTime = 0
	if plan.MonthlyLimit > 0 {
		s.MonthlyLastResetTime = start.Unix()
		s.MonthlyNextResetTime = calcSubscriptionUsageLimitNextResetTime(start, SubscriptionResetMonthly, endUnix)
	}
	s.AllowWalletOverflow = plan.AllowWalletOverflow == nil || *plan.AllowWalletOverflow
	return nil
}

func refreshSubscriptionUserGroupCache(userId int, operation string) {
	if err := RefreshUserGroupCache(userId); err != nil {
		common.SysError(common.LogText("failed to refresh user group cache after %s for user %d: %v", operation, userId, err))
	}
}

// Complete a subscription order (idempotent). Creates a UserSubscription snapshot from the plan.
// expectedPaymentProvider guards against cross-gateway callback attacks (empty skips the check).
// actualPaymentMethod updates the order's PaymentMethod to reflect the real payment type used (empty skips update).
func CompleteSubscriptionOrder(tradeNo string, providerPayload string, expectedPaymentProvider string, actualPaymentMethod string) error {
	return completeSubscriptionOrder(tradeNo, providerPayload, expectedPaymentProvider, actualPaymentMethod, nil)
}

// CompleteSubscriptionOrderWithPaymentAmount completes an order using the
// amount verified by its payment provider.
func CompleteSubscriptionOrderWithPaymentAmount(tradeNo string, providerPayload string, expectedPaymentProvider string, actualPaymentMethod string, paymentAmount float64, paymentCurrency string) error {
	if paymentAmount < 0 || math.IsNaN(paymentAmount) || math.IsInf(paymentAmount, 0) {
		return errors.New("payment amount is invalid")
	}
	paymentCurrency = strings.ToUpper(strings.TrimSpace(paymentCurrency))
	if len(paymentCurrency) != 3 || strings.IndexFunc(paymentCurrency, func(r rune) bool { return r < 'A' || r > 'Z' }) >= 0 {
		return errors.New("payment currency is invalid")
	}
	return completeSubscriptionOrder(tradeNo, providerPayload, expectedPaymentProvider, actualPaymentMethod, &PaidFiat{Amount: paymentAmount, Currency: paymentCurrency})
}

type subscriptionCompletionResult struct {
	userID        int
	planTitle     string
	money         float64
	paymentMethod string
	upgradeGroup  string
	renewed       bool
	promoBonus    *promoBonus
}

func completeSubscriptionOrder(tradeNo string, providerPayload string, expectedPaymentProvider string, actualPaymentMethod string, payment *PaidFiat) error {
	if tradeNo == "" {
		return errors.New("tradeNo is empty")
	}
	var result subscriptionCompletionResult
	err := DB.Transaction(func(tx *gorm.DB) error {
		var err error
		result, err = completeSubscriptionOrderTx(tx, tradeNo, providerPayload, expectedPaymentProvider, actualPaymentMethod, payment)
		return err
	})
	if err != nil {
		return err
	}
	finalizeSubscriptionCompletion(result)
	return nil
}

func completeSubscriptionOrderTx(tx *gorm.DB, tradeNo string, providerPayload string, expectedPaymentProvider string, actualPaymentMethod string, payment *PaidFiat) (subscriptionCompletionResult, error) {
	var result subscriptionCompletionResult
	if tx == nil || tradeNo == "" {
		return result, errors.New("invalid subscription completion transaction")
	}
	refCol := "`trade_no`"
	if common.UsingMainDatabase(common.DatabaseTypePostgreSQL) {
		refCol = `"trade_no"`
	}
	var initial SubscriptionOrder
	if err := tx.Select("id", "user_id", "plan_id", "status", "payment_provider").Where(refCol+" = ?", tradeNo).First(&initial).Error; err != nil {
		return result, ErrSubscriptionOrderNotFound
	}
	if expectedPaymentProvider != "" && initial.PaymentProvider != expectedPaymentProvider {
		return result, ErrPaymentMethodMismatch
	}
	if initial.Status == common.TopUpStatusSuccess {
		return result, nil
	}
	if initial.Status != common.TopUpStatusPending {
		return result, ErrSubscriptionOrderStatusInvalid
	}
	var userRow User
	if err := lockForUpdate(tx).Select("id").First(&userRow, initial.UserId).Error; err != nil {
		return result, err
	}
	plan, err := syncSubscriptionPlanEntitlementTx(tx, initial.PlanId)
	if err != nil {
		return result, err
	}
	var order SubscriptionOrder
	if err := lockForUpdate(tx).First(&order, initial.Id).Error; err != nil {
		return result, err
	}
	if order.UserId != initial.UserId || order.PlanId != initial.PlanId || order.TradeNo != tradeNo {
		return result, ErrSubscriptionOrderStatusInvalid
	}
	if expectedPaymentProvider != "" && order.PaymentProvider != expectedPaymentProvider {
		return result, ErrPaymentMethodMismatch
	}
	if order.Status == common.TopUpStatusSuccess {
		return result, nil
	}
	if order.Status != common.TopUpStatusPending {
		return result, ErrSubscriptionOrderStatusInvalid
	}
	tierPlan, err := plan.ForUsageTier(order.Multiplier)
	if err != nil {
		// The tier may have been removed after the order was placed; the
		// buyer still receives the usage multiplier that was paid for.
		tierPlan = plan.withUsageMultiplier(order.Multiplier)
	}
	listPrice := tierPlan.PriceAmount
	if order.PromoCodeId > 0 {
		usage, bonus, err := settleSubscriptionPromoTx(tx, order.TradeNo)
		if err != nil {
			return result, err
		}
		tierPlan = tierPlan.paidWithPromo(usage)
		if bonus > 0 {
			if err := creditTopUpQuota(tx, order.UserId, bonus, nil); err != nil {
				return result, err
			}
			result.promoBonus = &promoBonus{code: usage.Code, quota: bonus}
		}
	}
	var subscription *UserSubscription
	if order.OrderType == SubscriptionOrderTypeRenew && order.RenewSubscriptionId > 0 {
		subscription, result.renewed, err = renewSubscriptionForOrderTx(tx, order.UserId, order.RenewSubscriptionId, tierPlan, listPrice)
	} else {
		subscription, err = CreateUserSubscriptionFromPlanTx(tx, order.UserId, tierPlan, "order")
	}
	if err != nil {
		return result, err
	}
	if !result.renewed && order.LegacyCycleGroups != "" && tierPlan.SubscriptionGroup == "" {
		grant := decodeLegacyCycleGrant(order.LegacyCycleGroups)
		grant.Checkout = nil
		encoded, err := common.Marshal(grant)
		if err != nil {
			return result, err
		}
		if err := tx.Model(subscription).UpdateColumn("legacy_cycle_groups", string(encoded)).Error; err != nil {
			return result, err
		}
	}
	if subscription.PrevUserGroup != "" {
		result.upgradeGroup = strings.TrimSpace(subscription.UpgradeGroup)
	}
	if payment != nil {
		order.Money = payment.Amount
		order.PaymentCurrency = payment.Currency
	}
	if err := upsertSubscriptionTopUpTx(tx, &order); err != nil {
		return result, err
	}
	order.Status = common.TopUpStatusSuccess
	order.CompleteTime = common.GetTimestamp()
	if providerPayload != "" {
		order.ProviderPayload = providerPayload
	}
	if actualPaymentMethod != "" && order.PaymentMethod != actualPaymentMethod {
		order.PaymentMethod = actualPaymentMethod
	}
	if err := tx.Save(&order).Error; err != nil {
		return result, err
	}
	result.userID = order.UserId
	result.planTitle = plan.Title
	result.money = order.Money
	result.paymentMethod = order.PaymentMethod
	return result, nil
}

func finalizeSubscriptionCompletion(result subscriptionCompletionResult) {
	if result.upgradeGroup != "" && result.userID > 0 {
		refreshSubscriptionUserGroupCache(result.userID, "subscription payment completion")
	}
	if result.userID <= 0 {
		return
	}
	InvalidateUserSubscriptionRateLimitCache(result.userID)
	msgKey := "Subscription purchased, plan: {{plan}}, payment amount: {{amount}}, payment method: {{method}}"
	if result.renewed {
		msgKey = "Subscription renewed, plan: {{plan}}, payment amount: {{amount}}, payment method: {{method}}"
	}
	msg := common.NewMessage(msgKey, map[string]any{"plan": result.planTitle, "amount": fmt.Sprintf("%.2f", result.money), "method": result.paymentMethod})
	RecordLog(result.userID, LogTypeTopup, msg)
	if result.promoBonus != nil {
		syncCreditUserQuotaCache(result.userID, result.promoBonus.quota, common.LogText("subscription promo bonus"))
		recordPromoBonusLog(result.userID, result.promoBonus)
	}
}

func upsertSubscriptionTopUpTx(tx *gorm.DB, order *SubscriptionOrder) error {
	if tx == nil || order == nil {
		return errors.New("invalid subscription order")
	}
	now := common.GetTimestamp()
	var topup TopUp
	if err := tx.Where("trade_no = ?", order.TradeNo).First(&topup).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			topup = TopUp{
				UserId:          order.UserId,
				Amount:          0,
				Money:           order.Money,
				PaymentCurrency: order.PaymentCurrency,
				TradeNo:         order.TradeNo,
				PaymentMethod:   order.PaymentMethod,
				PaymentProvider: order.PaymentProvider,
				EpayGatewayID:   order.EpayGatewayID,
				CreateTime:      order.CreateTime,
				CompleteTime:    now,
				Status:          common.TopUpStatusSuccess,
				OrderType:       OrderTypeSubscription,
				PromoCodeId:     order.PromoCodeId,
			}
			return tx.Create(&topup).Error
		}
		return err
	}
	topup.Money = order.Money
	if order.PaymentCurrency != "" {
		topup.PaymentCurrency = order.PaymentCurrency
	}
	if topup.PaymentMethod == "" {
		topup.PaymentMethod = order.PaymentMethod
	} else if topup.PaymentMethod != order.PaymentMethod {
		return ErrPaymentMethodMismatch
	}
	if topup.PaymentProvider == "" {
		topup.PaymentProvider = order.PaymentProvider
	} else if order.PaymentProvider != "" && topup.PaymentProvider != order.PaymentProvider {
		return ErrPaymentMethodMismatch
	}
	if topup.EpayGatewayID == "" {
		topup.EpayGatewayID = order.EpayGatewayID
	} else if order.EpayGatewayID != "" && topup.EpayGatewayID != order.EpayGatewayID {
		return ErrPaymentMethodMismatch
	}
	if topup.CreateTime == 0 {
		topup.CreateTime = order.CreateTime
	}
	topup.CompleteTime = now
	topup.Status = common.TopUpStatusSuccess
	topup.OrderType = OrderTypeSubscription
	if order.PromoCodeId > 0 {
		topup.PromoCodeId = order.PromoCodeId
	}
	return tx.Save(&topup).Error
}

func ExpireSubscriptionOrder(tradeNo string, expectedPaymentProvider string) error {
	if tradeNo == "" {
		return errors.New("tradeNo is empty")
	}
	refCol := "`trade_no`"
	if common.UsingMainDatabase(common.DatabaseTypePostgreSQL) {
		refCol = `"trade_no"`
	}
	return DB.Transaction(func(tx *gorm.DB) error {
		var order SubscriptionOrder
		if err := lockForUpdate(tx).Where(refCol+" = ?", tradeNo).First(&order).Error; err != nil {
			return ErrSubscriptionOrderNotFound
		}
		if expectedPaymentProvider != "" && order.PaymentProvider != expectedPaymentProvider {
			return ErrPaymentMethodMismatch
		}
		if order.Status != common.TopUpStatusPending {
			return nil
		}
		order.Status = common.TopUpStatusExpired
		order.CompleteTime = common.GetTimestamp()
		if err := tx.Save(&order).Error; err != nil {
			return err
		}
		if order.PromoCodeId > 0 {
			return releasePromoReservationTx(tx, order.TradeNo)
		}
		return nil
	})
}

// FailPendingSubscriptionOrder marks an order whose checkout could not be
// started as failed and frees its promo code reservation.
func FailPendingSubscriptionOrder(order *SubscriptionOrder) error {
	if order == nil {
		return nil
	}
	order.Status = common.TopUpStatusFailed
	return DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Save(order).Error; err != nil {
			return err
		}
		if order.PromoCodeId > 0 {
			return releasePromoReservationTx(tx, order.TradeNo)
		}
		return nil
	})
}

// Admin bind (no payment). Creates a UserSubscription from a plan.
func AdminBindSubscription(userId int, planId int, multiplier int, sourceNote string, autoRenew ...bool) (*common.Message, error) {
	if userId <= 0 || planId <= 0 {
		return nil, errors.New("invalid userId or planId")
	}
	basePlan, err := GetSubscriptionPlanById(planId)
	if err != nil {
		return nil, err
	}
	plan, err := basePlan.ForUsageTier(multiplier)
	if err != nil {
		return nil, err
	}
	groupChanged := false
	err = DB.Transaction(func(tx *gorm.DB) error {
		// 与 CompleteSubscriptionOrder 一致：先锁用户行，再做购买次数检查。
		var userRow User
		if err := lockForUpdate(tx).Select("id").Where("id = ?", userId).First(&userRow).Error; err != nil {
			return err
		}
		subscription, err := CreateUserSubscriptionFromPlanTx(tx, userId, plan, "admin")
		if err != nil {
			return err
		}
		groupChanged = subscription.PrevUserGroup != ""
		if plan.Enabled && plan.AllowAutoRenew && (len(autoRenew) == 0 || autoRenew[0]) {
			return tx.Model(subscription).Update("auto_renew", true).Error
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	InvalidateUserSubscriptionRateLimitCache(userId)
	if groupChanged {
		refreshSubscriptionUserGroupCache(userId, common.LogText("admin subscription creation"))
		return common.NewMessage("User group will be upgraded to {{group}}", map[string]any{"group": plan.UpgradeGroup}), nil
	}
	return nil, nil
}

func SubscriptionPriceQuota(priceAmount float64) (int, error) {
	if priceAmount <= 0 {
		return 0, nil
	}
	if common.QuotaPerUnit <= 0 {
		return 0, common.NewMessage("Quota unit is misconfigured")
	}
	quota := decimal.NewFromFloat(priceAmount).
		Mul(decimal.NewFromFloat(common.QuotaPerUnit)).
		Ceil()
	return common.WalletQuotaFromDecimalStrict(quota)
}

// PurchaseSubscriptionWithBalance creates a subscription to the usage tier
// multiplier of a plan by deducting the user's wallet quota. autoRenew turns
// on balance auto-renewal for the new subscription.
func PurchaseSubscriptionWithBalance(userId int, planId int, multiplier int, autoRenew bool) error {
	return PurchaseSubscriptionWithBalanceCheckout(userId, planId, multiplier, autoRenew, SubscriptionCheckoutOptions{})
}

// PurchaseSubscriptionWithBalanceCheckout pays a purchase, or a renewal of
// opts.RenewSubscriptionId, from the wallet, with an optional promo code. A
// discount code lowers the quota deducted; a bonus code credits its bonus back
// to the wallet in the same transaction.
func PurchaseSubscriptionWithBalanceCheckout(userId int, planId int, multiplier int, autoRenew bool, opts SubscriptionCheckoutOptions) error {
	if userId <= 0 || planId <= 0 {
		return errors.New("invalid userId or planId")
	}
	renewing := opts.RenewSubscriptionId > 0

	var logPlanTitle string
	var logMoney float64
	var logMultiplier int
	var chargedQuota int
	var upgradeGroup string
	var bonus *promoBonus
	err := DB.Transaction(func(tx *gorm.DB) error {
		var user User
		if err := lockForUpdate(tx).First(&user, userId).Error; err != nil {
			return err
		}
		basePlan, err := syncSubscriptionPlanEntitlementTx(tx, planId)
		if err != nil {
			return err
		}
		if err := checkNewLegacySubscriptionPurchaseTx(tx, basePlan, userId); err != nil {
			return err
		}
		if !basePlan.Enabled {
			return common.NewMessage("Subscription plan is not enabled")
		}
		if basePlan.AllowBalancePay != nil && !*basePlan.AllowBalancePay {
			return common.NewMessage("This plan does not allow balance redemption")
		}
		if autoRenew && !renewing && !basePlan.AllowAutoRenew {
			return common.NewMessage("This plan does not support auto-renewal")
		}
		plan, err := basePlan.ForUsageTier(multiplier)
		if err != nil {
			return err
		}
		if plan.PriceAmount < 0 {
			return common.NewMessage("Price cannot be negative")
		}
		listPrice := plan.PriceAmount
		paidPlan := opts.PricedPlan(plan)

		requiredQuota, err := SubscriptionPriceQuota(paidPlan.PriceAmount)
		if err != nil {
			return err
		}

		if requiredQuota > 0 && user.Quota < requiredQuota {
			return common.NewMessage("Insufficient balance")
		}
		if renewing {
			if err := checkSubscriptionRenewalTx(tx, userId, opts.RenewSubscriptionId, basePlan, multiplier); err != nil {
				return err
			}
		} else if err := CheckSubscriptionPurchaseCapacity(tx, userId, plan); err != nil {
			return err
		}
		if requiredQuota > 0 {
			if err := tx.Model(&User{}).Where("id = ?", userId).
				Update("quota", gorm.Expr("quota - ?", requiredQuota)).Error; err != nil {
				return err
			}
		}

		orderType := SubscriptionOrderTypePurchase
		if renewing {
			orderType = SubscriptionOrderTypeRenew
		}
		order := newBalanceSubscriptionOrder(userId, paidPlan, orderType, paidPlan.PriceAmount, fmt.Sprintf("charged_quota=%d", requiredQuota))
		order.RenewSubscriptionId = opts.RenewSubscriptionId
		if reservation := opts.Promo.Reserve(int64(requiredQuota), listPrice, paidPlan.PriceAmount, basePlan.Currency); reservation != nil {
			if err := reservePromoUsageTx(tx, reservation, userId, order.TradeNo, PromoScopeSubscription); err != nil {
				return err
			}
			order.PromoCodeId = reservation.Checkout.Promo.Id
		}
		if err := tx.Create(order).Error; err != nil {
			return err
		}
		if order.PromoCodeId > 0 {
			usage, bonusQuota, err := settleSubscriptionPromoTx(tx, order.TradeNo)
			if err != nil {
				return err
			}
			if bonusQuota > 0 {
				if err := creditTopUpQuota(tx, userId, bonusQuota, nil); err != nil {
					return err
				}
				bonus = &promoBonus{code: usage.Code, quota: bonusQuota}
			}
		}

		var subscription *UserSubscription
		if renewing {
			subscription, _, err = renewSubscriptionForOrderTx(tx, userId, opts.RenewSubscriptionId, paidPlan, listPrice)
		} else {
			subscription, err = CreateUserSubscriptionFromPlanTx(tx, userId, paidPlan, PaymentMethodBalance)
		}
		if err != nil {
			return err
		}
		if autoRenew && !renewing {
			if err := tx.Model(subscription).Update("auto_renew", true).Error; err != nil {
				return err
			}
		}

		logPlanTitle = plan.Title
		logMoney = paidPlan.PriceAmount
		logMultiplier = plan.UsageMultiplier
		chargedQuota = requiredQuota
		if subscription.PrevUserGroup != "" {
			upgradeGroup = strings.TrimSpace(subscription.UpgradeGroup)
		}
		return nil
	})
	if err != nil {
		return err
	}

	if chargedQuota > 0 {
		if err := cacheDecrUserQuota(userId, int64(chargedQuota)); err != nil {
			common.SysLog(common.LogText("failed to decrease user quota cache after subscription balance purchase: %s", err.Error()))
		}
	}
	InvalidateUserSubscriptionRateLimitCache(userId)
	if upgradeGroup != "" {
		refreshSubscriptionUserGroupCache(userId, common.LogText("subscription balance purchase"))
	}
	msgKey := "Subscription purchased with balance, plan: {{plan}} ({{multiplier}}x), payment amount: {{amount}}, quota deducted: {{quota}}"
	if renewing {
		msgKey = "Subscription renewed with balance, plan: {{plan}} ({{multiplier}}x), payment amount: {{amount}}, quota deducted: {{quota}}"
	}
	RecordLog(userId, LogTypeTopup, common.NewMessage(msgKey, map[string]any{
		"plan":       logPlanTitle,
		"multiplier": logMultiplier,
		"amount":     fmt.Sprintf("%.2f", logMoney),
		"quota":      chargedQuota,
	}))
	if bonus != nil {
		syncCreditUserQuotaCache(userId, bonus.quota, common.LogText("subscription promo bonus"))
		recordPromoBonusLog(userId, bonus)
	}
	return nil
}

// newBalanceSubscriptionOrder builds a completed wallet-paid order.
func newBalanceSubscriptionOrder(userId int, plan *SubscriptionPlan, orderType string, money float64, payload string) *SubscriptionOrder {
	now := common.GetTimestamp()
	return &SubscriptionOrder{
		UserId:          userId,
		PlanId:          plan.Id,
		Money:           money,
		TradeNo:         fmt.Sprintf("SUBBALUSR%dNO%s%d", userId, common.GetRandomString(6), time.Now().UnixNano()),
		PaymentMethod:   PaymentMethodBalance,
		PaymentProvider: PaymentProviderBalance,
		Status:          common.TopUpStatusSuccess,
		CreateTime:      now,
		CompleteTime:    now,
		Multiplier:      max(plan.UsageMultiplier, 1),
		OrderType:       orderType,
		ProviderPayload: payload,
	}
}

// createBalanceSubscriptionOrderTx records a completed wallet-paid order.
func createBalanceSubscriptionOrderTx(tx *gorm.DB, userId int, plan *SubscriptionPlan, orderType string, money float64, payload string) error {
	return tx.Create(newBalanceSubscriptionOrder(userId, plan, orderType, money, payload)).Error
}

// GetAllActiveUserSubscriptions returns all active subscriptions for a user.
func GetAllActiveUserSubscriptions(userId int) ([]SubscriptionSummary, error) {
	if userId <= 0 {
		return nil, errors.New("invalid userId")
	}
	now := common.GetTimestamp()
	var subs []UserSubscription
	err := DB.Where("user_id = ? AND status = ? AND end_time > ?", userId, "active", now).
		Order("end_time desc, id desc").
		Find(&subs).Error
	if err != nil {
		return nil, err
	}
	return buildSubscriptionSummaries(subs), nil
}

// GetActiveSubscriptionAvailability reports whether the user has any active
// subscription and whether at least one can be used by the current group.
func GetActiveSubscriptionAvailability(userId int) (bool, bool, error) {
	return GetActiveSubscriptionAvailabilityForGroup(userId, "")
}

// GetActiveSubscriptionAvailabilityForGroup reports subscription availability
// for the effective request group. An empty group falls back to the user's
// persisted group for callers that do not route requests across groups.
func GetActiveSubscriptionAvailabilityForGroup(userId int, group string) (bool, bool, error) {
	if userId <= 0 {
		return false, false, errors.New("invalid userId")
	}
	if group == "" {
		var err error
		group, err = GetUserGroup(userId, false)
		if err != nil {
			return false, false, err
		}
	}
	now := common.GetTimestamp()
	var subs []UserSubscription
	if err := DB.Where("user_id = ? AND status = ? AND end_time > ?", userId, "active", now).
		Find(&subs).Error; err != nil {
		return false, false, err
	}
	if len(subs) == 0 {
		extraGroups, err := GetUserExtraCreditGroups(userId)
		return len(extraGroups) > 0, slices.Contains(extraGroups, group), err
	}
	subscriptionOnly, err := IsSubscriptionGroup(group)
	if err != nil {
		return true, false, err
	}
	checkLegacyAccess := newLegacyCycleAccessCheck(DB, userId, group)
	for _, sub := range subs {
		if sub.AmountTotal < 0 {
			continue
		}
		plan, err := GetSubscriptionPlanById(sub.PlanId)
		if err != nil {
			return true, false, err
		}
		if !sub.isWalletOnlyForGroup(plan, group, subscriptionOnly) {
			if subscriptionOnly && plan.SubscriptionGroup == "" {
				allowed, err := checkLegacyAccess()
				if err != nil {
					return true, false, err
				}
				if !allowed {
					continue
				}
			}
			return true, true, nil
		}
	}
	extraGroups, err := GetUserExtraCreditGroups(userId)
	return true, slices.Contains(extraGroups, group), err
}

// HasActiveUserSubscription returns whether the user has an active
// subscription that is eligible for the user's current group.
func HasActiveUserSubscription(userId int) (bool, error) {
	_, hasEligible, err := GetActiveSubscriptionAvailability(userId)
	return hasEligible, err
}

// UserActiveSubscriptionsAllowWalletOverflow returns whether wallet balance may be used
// after the user's subscription quota is exhausted. A single active subscription that
// disallows wallet overflow (allow_wallet_overflow = false) blocks the fallback.
func UserActiveSubscriptionsAllowWalletOverflow(userId int) (bool, error) {
	return UserActiveSubscriptionsAllowWalletOverflowForGroup(userId, "")
}

// UserActiveSubscriptionsAllowWalletOverflowForGroup checks wallet fallback
// only against subscriptions eligible for the effective request group.
func UserActiveSubscriptionsAllowWalletOverflowForGroup(userId int, group string) (bool, error) {
	if userId <= 0 {
		return false, errors.New("invalid userId")
	}
	if group == "" {
		var err error
		group, err = GetUserGroup(userId, false)
		if err != nil {
			return false, err
		}
	}
	now := common.GetTimestamp()
	var subs []UserSubscription
	if err := DB.Where("user_id = ? AND status = ? AND end_time > ?", userId, "active", now).
		Find(&subs).Error; err != nil {
		return false, err
	}
	subscriptionOnly, err := IsSubscriptionGroup(group)
	if err != nil {
		return false, err
	}
	checkLegacyAccess := newLegacyCycleAccessCheck(DB, userId, group)
	eligible := false
	for _, sub := range subs {
		if sub.AmountTotal < 0 && !subscriptionOnly {
			continue
		}
		plan, err := GetSubscriptionPlanById(sub.PlanId)
		if err != nil {
			return false, err
		}
		walletOnly := sub.isWalletOnlyForGroup(plan, group, subscriptionOnly)
		if subscriptionOnly && plan.SubscriptionGroup == "" {
			if !slices.Contains(sub.legacyCycleGrant().Access, group) {
				continue
			}
			allowed, err := checkLegacyAccess()
			if err != nil {
				return false, err
			}
			if !allowed {
				continue
			}
			if walletOnly {
				eligible = true
			}
		}
		if walletOnly {
			continue
		}
		eligible = true
		allowOverflow := sub.AllowWalletOverflow
		if subscriptionOnly && plan.SubscriptionGroup != "" {
			allowOverflow = plan.AllowWalletOverflow != nil && *plan.AllowWalletOverflow
		}
		if !allowOverflow {
			return false, nil
		}
	}
	return !subscriptionOnly || eligible, nil
}

// GetAllUserSubscriptions returns all subscriptions (active and expired) for a user.
func GetAllUserSubscriptions(userId int) ([]SubscriptionSummary, error) {
	if userId <= 0 {
		return nil, errors.New("invalid userId")
	}
	var subs []UserSubscription
	err := DB.Where("user_id = ?", userId).
		Order("end_time desc, id desc").
		Find(&subs).Error
	if err != nil {
		return nil, err
	}
	return buildSubscriptionSummaries(subs), nil
}

func buildSubscriptionSummaries(subs []UserSubscription) []SubscriptionSummary {
	if len(subs) == 0 {
		return []SubscriptionSummary{}
	}
	result := make([]SubscriptionSummary, 0, len(subs))
	for _, sub := range subs {
		subCopy := sub
		result = append(result, SubscriptionSummary{
			Subscription: &subCopy,
		})
	}
	return result
}

// AdminInvalidateUserSubscription marks a user subscription as cancelled and ends it immediately.
func AdminInvalidateUserSubscription(userSubscriptionId int) (*common.Message, error) {
	if userSubscriptionId <= 0 {
		return nil, errors.New("invalid userSubscriptionId")
	}
	now := common.GetTimestamp()
	cacheGroup := ""
	downgradeGroup := ""
	var userId int
	err := DB.Transaction(func(tx *gorm.DB) error {
		var owner UserSubscription
		if err := tx.Select("id", "user_id").First(&owner, userSubscriptionId).Error; err != nil {
			return err
		}
		var account User
		if err := lockForUpdate(tx.Unscoped()).Select("id").Where("id = ?", owner.UserId).Find(&account).Error; err != nil {
			return err
		}
		var sub UserSubscription
		if err := lockForUpdate(tx).
			Where("id = ? AND user_id = ?", userSubscriptionId, owner.UserId).First(&sub).Error; err != nil {
			return err
		}
		userId = sub.UserId
		if err := checkSubscriptionExtraCreditsTx(tx, &sub); err != nil {
			return err
		}
		if err := tx.Model(&sub).Updates(map[string]interface{}{
			"status":     "cancelled",
			"end_time":   now,
			"updated_at": now,
		}).Error; err != nil {
			return err
		}
		target, err := downgradeUserGroupForSubscriptionTx(tx, &sub, now)
		if err != nil {
			return err
		}
		if target != "" {
			cacheGroup = target
			downgradeGroup = target
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	if cacheGroup != "" && userId > 0 {
		refreshSubscriptionUserGroupCache(userId, common.LogText("admin subscription update"))
	}
	InvalidateUserSubscriptionRateLimitCache(userId)
	if downgradeGroup != "" {
		return common.NewMessage("User group will be reverted to {{group}}", map[string]any{"group": downgradeGroup}), nil
	}
	return nil, nil
}

// AdminDeleteUserSubscription hard-deletes a user subscription.
func AdminDeleteUserSubscription(userSubscriptionId int) (*common.Message, error) {
	if userSubscriptionId <= 0 {
		return nil, errors.New("invalid userSubscriptionId")
	}
	now := common.GetTimestamp()
	cacheGroup := ""
	downgradeGroup := ""
	var userId int
	err := DB.Transaction(func(tx *gorm.DB) error {
		var owner UserSubscription
		if err := tx.Select("id", "user_id").First(&owner, userSubscriptionId).Error; err != nil {
			return err
		}
		var account User
		if err := lockForUpdate(tx.Unscoped()).Select("id").Where("id = ?", owner.UserId).Find(&account).Error; err != nil {
			return err
		}
		var sub UserSubscription
		if err := lockForUpdate(tx).
			Where("id = ? AND user_id = ?", userSubscriptionId, owner.UserId).First(&sub).Error; err != nil {
			return err
		}
		userId = sub.UserId
		if err := checkSubscriptionExtraCreditsTx(tx, &sub); err != nil {
			return err
		}
		target, err := downgradeUserGroupForSubscriptionTx(tx, &sub, now)
		if err != nil {
			return err
		}
		if target != "" {
			cacheGroup = target
			downgradeGroup = target
		}
		if err := tx.Where("id = ?", userSubscriptionId).Delete(&UserSubscription{}).Error; err != nil {
			return err
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	if cacheGroup != "" && userId > 0 {
		refreshSubscriptionUserGroupCache(userId, common.LogText("admin subscription deletion"))
	}
	InvalidateUserSubscriptionRateLimitCache(userId)
	if downgradeGroup != "" {
		return common.NewMessage("User group will be reverted to {{group}}", map[string]any{"group": downgradeGroup}), nil
	}
	return nil, nil
}

func resetUserSubscriptionTx(tx *gorm.DB, sub *UserSubscription, plan *SubscriptionPlan, now int64, advanceResetTime bool, options SubscriptionResetOptions) error {
	if tx == nil || sub == nil || plan == nil {
		return errors.New("invalid reset args")
	}
	if options.ResetTotal {
		sub.AmountUsed = 0
		if sub.UsageResetVersion == math.MaxInt64 {
			return errors.New("subscription reset version exhausted")
		}
		sub.UsageResetVersion++
	}
	if options.ResetFiveHour {
		sub.FiveHourUsed = 0
		if sub.FiveHourResetVersion == math.MaxInt64 {
			return errors.New("subscription reset version exhausted")
		}
		sub.FiveHourResetVersion++
	}
	if options.ResetWeekly {
		sub.WeeklyUsed = 0
		if sub.WeeklyResetVersion == math.MaxInt64 {
			return errors.New("subscription reset version exhausted")
		}
		sub.WeeklyResetVersion++
	}
	if options.ResetMonthly {
		sub.MonthlyUsed = 0
		if sub.MonthlyResetVersion == math.MaxInt64 {
			return errors.New("subscription reset version exhausted")
		}
		sub.MonthlyResetVersion++
	}
	if advanceResetTime && options.ResetTotal {
		nextReset := calcNextResetTime(time.Unix(now, 0), plan, sub.EndTime)
		sub.NextResetTime = nextReset
		if nextReset > 0 {
			sub.LastResetTime = now
		} else {
			sub.LastResetTime = 0
		}
	}
	if advanceResetTime && options.ResetFiveHour && sub.FiveHourLimit > 0 {
		sub.FiveHourLastResetTime = now
		sub.FiveHourNextResetTime = calcSubscriptionUsageLimitNextResetTime(time.Unix(now, 0), SubscriptionResetFiveHour, sub.EndTime)
	}
	if advanceResetTime && options.ResetWeekly && sub.WeeklyLimit > 0 {
		sub.WeeklyLastResetTime = now
		sub.WeeklyNextResetTime = calcSubscriptionUsageLimitNextResetTime(time.Unix(now, 0), SubscriptionResetWeekly, sub.EndTime)
	}
	if advanceResetTime && options.ResetMonthly && sub.MonthlyLimit > 0 {
		sub.MonthlyLastResetTime = now
		sub.MonthlyNextResetTime = calcSubscriptionUsageLimitNextResetTime(time.Unix(now, 0), SubscriptionResetMonthly, sub.EndTime)
	}
	return tx.Save(sub).Error
}

func buildSubscriptionResetResult(plan *SubscriptionPlan, subs []UserSubscription, advanceResetTime bool) *SubscriptionResetResult {
	userIds := make([]int, 0, len(subs))
	seenUsers := make(map[int]struct{}, len(subs))
	for _, sub := range subs {
		if _, ok := seenUsers[sub.UserId]; ok {
			continue
		}
		seenUsers[sub.UserId] = struct{}{}
		userIds = append(userIds, sub.UserId)
	}
	return &SubscriptionResetResult{
		PlanId:           plan.Id,
		MatchedCount:     len(subs),
		ResetCount:       len(subs),
		UserCount:        len(userIds),
		AdvanceResetTime: advanceResetTime,
		PlanTitle:        plan.Title,
		AffectedUserIds:  userIds,
	}
}

func adminResetUserSubscriptionsByPlanTx(tx *gorm.DB, userId int, plan *SubscriptionPlan, now int64, advanceResetTime bool, options SubscriptionResetOptions) (*SubscriptionResetResult, error) {
	if tx == nil || plan == nil {
		return nil, errors.New("invalid reset args")
	}
	var account User
	if err := lockForUpdate(tx.Unscoped()).Select("id").Where("id = ?", userId).Find(&account).Error; err != nil {
		return nil, err
	}
	var subs []UserSubscription
	if err := lockForUpdate(tx).
		Where("user_id = ? AND plan_id = ? AND status = ? AND end_time > ?", userId, plan.Id, "active", now).
		Order("end_time asc, id asc").
		Find(&subs).Error; err != nil {
		return nil, err
	}
	if len(subs) == 0 {
		return nil, common.NewMessage("This user has no active subscription to this plan")
	}
	for i := range subs {
		if err := resetUserSubscriptionTx(tx, &subs[i], plan, now, advanceResetTime, options); err != nil {
			return nil, err
		}
	}
	return buildSubscriptionResetResult(plan, subs, advanceResetTime), nil
}

func adminResetPlanSubscriptionsTx(tx *gorm.DB, plan *SubscriptionPlan, now int64, advanceResetTime bool, options SubscriptionResetOptions) (*SubscriptionResetResult, error) {
	if tx == nil || plan == nil {
		return nil, errors.New("invalid reset args")
	}
	var owners []int
	if err := tx.Model(&UserSubscription{}).Where("plan_id = ? AND status = ? AND end_time > ?", plan.Id, "active", now).Distinct("user_id").Order("user_id").Pluck("user_id", &owners).Error; err != nil {
		return nil, err
	}
	var subs []UserSubscription
	for _, owner := range owners {
		var account User
		if err := lockForUpdate(tx.Unscoped()).Select("id").Where("id = ?", owner).Find(&account).Error; err != nil {
			return nil, err
		}
		var rows []UserSubscription
		if err := lockForUpdate(tx).Where("user_id = ? AND plan_id = ? AND status = ? AND end_time > ?", owner, plan.Id, "active", now).Order("end_time asc,id asc").Find(&rows).Error; err != nil {
			return nil, err
		}
		for i := range rows {
			if err := resetUserSubscriptionTx(tx, &rows[i], plan, now, advanceResetTime, options); err != nil {
				return nil, err
			}
		}
		subs = append(subs, rows...)
	}
	return buildSubscriptionResetResult(plan, subs, advanceResetTime), nil
}

func AdminResetUserSubscriptionsByPlan(userId int, planId int, advanceResetTime bool) (*SubscriptionResetResult, error) {
	return AdminResetUserSubscriptionsByPlanWithOptions(userId, planId, advanceResetTime, allSubscriptionResetOptions())
}

func AdminResetUserSubscriptionsByPlanWithOptions(userId int, planId int, advanceResetTime bool, options SubscriptionResetOptions) (*SubscriptionResetResult, error) {
	if userId <= 0 || planId <= 0 {
		return nil, errors.New("invalid userId or planId")
	}
	var result *SubscriptionResetResult
	now := GetDBTimestamp()
	err := DB.Transaction(func(tx *gorm.DB) error {
		plan, err := getSubscriptionPlanByIdTx(tx, planId)
		if err != nil {
			return err
		}
		result, err = adminResetUserSubscriptionsByPlanTx(tx, userId, plan, now, advanceResetTime, options)
		return err
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

func AdminResetPlanSubscriptions(planId int, advanceResetTime bool) (*SubscriptionResetResult, error) {
	return AdminResetPlanSubscriptionsWithOptions(planId, advanceResetTime, allSubscriptionResetOptions())
}

func AdminResetPlanSubscriptionsWithOptions(planId int, advanceResetTime bool, options SubscriptionResetOptions) (*SubscriptionResetResult, error) {
	if planId <= 0 {
		return nil, errors.New("invalid planId")
	}
	var result *SubscriptionResetResult
	now := GetDBTimestamp()
	err := DB.Transaction(func(tx *gorm.DB) error {
		plan, err := getSubscriptionPlanByIdTx(tx, planId)
		if err != nil {
			return err
		}
		result, err = adminResetPlanSubscriptionsTx(tx, plan, now, advanceResetTime, options)
		return err
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

type SubscriptionPreConsumeResult struct {
	ReceiptId          int
	UserSubscriptionId int
	PreConsumed        int64
	Reused             bool
	AmountTotal        int64
	AmountUsedBefore   int64
	AmountUsedAfter    int64
}

// ExpireDueSubscriptions marks expired subscriptions and handles group downgrade.
func ExpireDueSubscriptions(limit int) (int, error) {
	if limit <= 0 {
		limit = 200
	}
	now := GetDBTimestamp()
	var subs []UserSubscription
	if err := DB.Where("status = ? AND end_time > 0 AND end_time <= ?", "active", now).
		Order("end_time asc, id asc").
		Limit(limit).
		Find(&subs).Error; err != nil {
		return 0, err
	}
	if len(subs) == 0 {
		return 0, nil
	}
	expiredCount := 0
	userIds := make(map[int]struct{}, len(subs))
	for _, sub := range subs {
		if sub.UserId > 0 {
			userIds[sub.UserId] = struct{}{}
		}
	}
	for userId := range userIds {
		cacheGroup := ""
		err := DB.Transaction(func(tx *gorm.DB) error {
			var account User
			if err := lockForUpdate(tx.Unscoped()).Select("id").Where("id = ?", userId).Find(&account).Error; err != nil {
				return err
			}
			res := tx.Model(&UserSubscription{}).
				Where("user_id = ? AND status = ? AND end_time > 0 AND end_time <= ?", userId, "active", now).
				Updates(map[string]interface{}{
					"status":     "expired",
					"updated_at": common.GetTimestamp(),
				})
			if res.Error != nil {
				return res.Error
			}
			expiredCount += int(res.RowsAffected)

			// If there's an active upgraded subscription, keep current group.
			var activeSub UserSubscription
			activeQuery := tx.Where("user_id = ? AND status = ? AND end_time > ? AND upgrade_group <> ''",
				userId, "active", now).
				Order("end_time desc, id desc").
				Limit(1).
				Find(&activeSub)
			if activeQuery.Error == nil && activeQuery.RowsAffected > 0 {
				return nil
			}

			// Find the most recently expired subscription that defines a group transition
			// (an explicit downgrade target or an upgrade snapshot to revert).
			var lastExpired UserSubscription
			expiredQuery := tx.Where("user_id = ? AND status = ? AND (downgrade_group <> '' OR upgrade_group <> '')",
				userId, "expired").
				Order("end_time desc, id desc").
				Limit(1).
				Find(&lastExpired)
			if expiredQuery.Error != nil || expiredQuery.RowsAffected == 0 {
				return nil
			}
			currentGroup, err := getUserGroupByIdTx(tx, userId)
			if err != nil {
				return err
			}
			// An explicit downgrade group takes precedence; otherwise revert to the
			// group held before purchase (legacy behavior, only when the subscription
			// actually elevated the user).
			target := strings.TrimSpace(lastExpired.DowngradeGroup)
			if target == "" {
				upgradeGroup := strings.TrimSpace(lastExpired.UpgradeGroup)
				prevGroup := strings.TrimSpace(lastExpired.PrevUserGroup)
				if upgradeGroup == "" || prevGroup == "" {
					return nil
				}
				if currentGroup != upgradeGroup {
					return nil
				}
				target = prevGroup
			}
			if target == "" || target == currentGroup {
				return nil
			}
			if err := tx.Model(&User{}).Where("id = ?", userId).
				Update("group", target).Error; err != nil {
				return err
			}
			cacheGroup = target
			return nil
		})
		if err != nil {
			return expiredCount, err
		}
		if cacheGroup != "" {
			refreshSubscriptionUserGroupCache(userId, common.LogText("subscription expiration"))
		}
	}
	return expiredCount, nil
}

// SubscriptionPreConsumeRecord stores idempotent pre-consume operations per request.
type SubscriptionPreConsumeRecord struct {
	Id                 int    `json:"id"`
	RequestId          string `json:"request_id" gorm:"type:varchar(64);uniqueIndex"`
	UserId             int    `json:"user_id" gorm:"index"`
	UserSubscriptionId int    `json:"user_subscription_id" gorm:"index"`
	PreConsumed        int64  `json:"pre_consumed" gorm:"type:bigint;not null;default:0"`
	Allocations        string `json:"-"`
	ReservedTotal      int64  `json:"reserved_total" gorm:"type:bigint;not null;default:0"`
	RequestGroup       string `json:"-" gorm:"type:varchar(64)"`
	FundingMode        string `json:"-" gorm:"type:varchar(16)"`
	Durable            bool   `json:"-" gorm:"not null;default:false"`
	BillingLog         string `json:"-"`
	BillingLogPending  bool   `json:"-" gorm:"not null;default:false;index"`
	Status             string `json:"status" gorm:"type:varchar(32);index"` // consumed/refunded
	CreatedAt          int64  `json:"created_at" gorm:"bigint"`
	UpdatedAt          int64  `json:"updated_at" gorm:"bigint;index"`
	// Uncovered is the part of a final amount that the subscription funding could
	// not cover when the receipt closed. It is forgiven, not charged, and
	// ReservedTotal plus Uncovered is the final amount a settlement retry matches.
	Uncovered int64 `json:"-" gorm:"type:bigint;not null;default:0"`
}

func (r *SubscriptionPreConsumeRecord) BeforeCreate(tx *gorm.DB) error {
	now := common.GetTimestamp()
	r.CreatedAt = now
	r.UpdatedAt = now
	return nil
}

func (r *SubscriptionPreConsumeRecord) BeforeUpdate(tx *gorm.DB) error {
	r.UpdatedAt = common.GetTimestamp()
	return nil
}

func maybeResetSubscriptionUsageLimit(used *int64, lastResetTime *int64, nextResetTime *int64, limit int64, period string, startTime int64, endTime int64, now int64) bool {
	if limit <= 0 {
		return false
	}

	changed := false
	// An untouched 5-hour window has no reset anchor yet. Do not silently
	// anchor it to subscription creation; the first consumption sets the
	// window in initializeSubscriptionUsageWindow.
	if *used == 0 && *lastResetTime == 0 && *nextResetTime == 0 && period == SubscriptionResetFiveHour {
		return false
	}
	baseUnix := *lastResetTime
	if baseUnix <= 0 {
		baseUnix = startTime
		if baseUnix <= 0 {
			baseUnix = now
		}
		*lastResetTime = baseUnix
		changed = true
	}

	nextUnix := *nextResetTime
	if nextUnix <= 0 {
		nextUnix = calcSubscriptionUsageLimitNextResetTime(time.Unix(baseUnix, 0), period, endTime)
		if nextUnix > 0 {
			*nextResetTime = nextUnix
			changed = true
		}
	}
	if nextUnix <= 0 || nextUnix > now {
		return changed
	}

	for nextUnix > 0 && nextUnix <= now {
		baseUnix = nextUnix
		nextUnix = calcSubscriptionUsageLimitNextResetTime(time.Unix(baseUnix, 0), period, endTime)
	}
	*used = 0
	*lastResetTime = baseUnix
	*nextResetTime = nextUnix
	return true
}

func initializeSubscriptionUsageWindow(usedBefore int64, usedAfter int64, lastResetTime *int64, nextResetTime *int64, limit int64, period string, endTime int64, now int64) bool {
	if limit <= 0 || usedBefore != 0 || usedAfter <= 0 || *lastResetTime != 0 || *nextResetTime != 0 {
		return false
	}
	base := time.Unix(now, 0)
	*lastResetTime = now
	*nextResetTime = calcSubscriptionUsageLimitNextResetTime(base, period, endTime)
	return true
}

func maybeResetUserSubscriptionWithPlanTx(tx *gorm.DB, sub *UserSubscription, plan *SubscriptionPlan, now int64) error {
	if tx == nil || sub == nil || plan == nil {
		return errors.New("invalid reset args")
	}

	changed := false
	if sub.NextResetTime <= now && NormalizeResetPeriod(plan.QuotaResetPeriod) != SubscriptionResetNever {
		baseUnix := sub.LastResetTime
		if baseUnix <= 0 {
			baseUnix = sub.StartTime
		}
		base := time.Unix(baseUnix, 0)
		next := calcNextResetTime(base, plan, sub.EndTime)
		advanced := false
		for next > 0 && next <= now {
			advanced = true
			base = time.Unix(next, 0)
			next = calcNextResetTime(base, plan, sub.EndTime)
		}
		if advanced {
			if sub.UsageResetVersion == math.MaxInt64 {
				return errors.New("subscription reset version overflow")
			}
			sub.UsageResetVersion++
			sub.AmountUsed = 0
			sub.LastResetTime = base.Unix()
			sub.NextResetTime = next
			changed = true
		} else if sub.NextResetTime == 0 && next > 0 {
			sub.NextResetTime = next
			sub.LastResetTime = base.Unix()
			changed = true
		}
	}
	if maybeResetSubscriptionUsageLimit(
		&sub.FiveHourUsed,
		&sub.FiveHourLastResetTime,
		&sub.FiveHourNextResetTime,
		sub.FiveHourLimit,
		SubscriptionResetFiveHour,
		sub.StartTime,
		sub.EndTime,
		now,
	) {
		changed = true
	}
	if maybeResetSubscriptionUsageLimit(
		&sub.WeeklyUsed,
		&sub.WeeklyLastResetTime,
		&sub.WeeklyNextResetTime,
		sub.WeeklyLimit,
		SubscriptionResetWeekly,
		sub.StartTime,
		sub.EndTime,
		now,
	) {
		changed = true
	}
	if maybeResetSubscriptionUsageLimit(
		&sub.MonthlyUsed,
		&sub.MonthlyLastResetTime,
		&sub.MonthlyNextResetTime,
		sub.MonthlyLimit,
		SubscriptionResetMonthly,
		sub.StartTime,
		sub.EndTime,
		now,
	) {
		changed = true
	}
	if !changed {
		return nil
	}
	return tx.Save(sub).Error
}

func canIncreaseSubscriptionUsage(used int64, limit int64, delta int64) bool {
	if used < 0 || delta <= 0 || delta > math.MaxInt64-used {
		return false
	}
	return limit <= 0 || used <= limit-delta
}

// usageHeadroom is the largest usage increase that the billing period and every
// configured usage window still admit, which applyUsageDelta accepts as is.
func (sub *UserSubscription) usageHeadroom() int64 {
	if sub.AmountUsed < 0 {
		return 0
	}
	headroom := math.MaxInt64 - sub.AmountUsed
	for _, window := range [][2]int64{{sub.AmountTotal, sub.AmountUsed}, {sub.FiveHourLimit, sub.FiveHourUsed}, {sub.WeeklyLimit, sub.WeeklyUsed}, {sub.MonthlyLimit, sub.MonthlyUsed}} {
		limit, used := window[0], window[1]
		if limit <= 0 {
			continue
		}
		if used < 0 {
			return 0
		}
		headroom = min(headroom, max(limit-used, 0))
	}
	return headroom
}

func decreaseSubscriptionUsage(used int64, delta int64) int64 {
	if used <= 0 || delta >= 0 || delta < -used {
		return 0
	}
	return used + delta
}

func (sub *UserSubscription) applyUsageDelta(delta int64) error {
	if sub == nil || delta == 0 {
		return nil
	}
	if delta < 0 {
		sub.AmountUsed = decreaseSubscriptionUsage(sub.AmountUsed, delta)
		if sub.FiveHourLimit > 0 {
			sub.FiveHourUsed = decreaseSubscriptionUsage(sub.FiveHourUsed, delta)
		}
		if sub.WeeklyLimit > 0 {
			sub.WeeklyUsed = decreaseSubscriptionUsage(sub.WeeklyUsed, delta)
		}
		if sub.MonthlyLimit > 0 {
			sub.MonthlyUsed = decreaseSubscriptionUsage(sub.MonthlyUsed, delta)
		}
		return nil
	}

	if !canIncreaseSubscriptionUsage(sub.AmountUsed, sub.AmountTotal, delta) {
		return fmt.Errorf("subscription quota insufficient: billing-period quota limit")
	}
	if sub.FiveHourLimit > 0 && !canIncreaseSubscriptionUsage(sub.FiveHourUsed, sub.FiveHourLimit, delta) {
		return fmt.Errorf("subscription quota insufficient: 5-hour quota limit")
	}
	if sub.WeeklyLimit > 0 && !canIncreaseSubscriptionUsage(sub.WeeklyUsed, sub.WeeklyLimit, delta) {
		return fmt.Errorf("subscription quota insufficient: weekly quota limit")
	}
	if sub.MonthlyLimit > 0 && !canIncreaseSubscriptionUsage(sub.MonthlyUsed, sub.MonthlyLimit, delta) {
		return fmt.Errorf("subscription quota insufficient: monthly quota limit")
	}

	sub.AmountUsed += delta
	if sub.FiveHourLimit > 0 {
		sub.FiveHourUsed += delta
	}
	if sub.WeeklyLimit > 0 {
		sub.WeeklyUsed += delta
	}
	if sub.MonthlyLimit > 0 {
		sub.MonthlyUsed += delta
	}
	return nil
}

// PreConsumeUserSubscription pre-consumes from any active subscription total quota.
func PreConsumeUserSubscription(requestId string, userId int, modelName string, quotaType int, amount int64) (*SubscriptionPreConsumeResult, error) {
	return preConsumeUserSubscriptionForGroup(requestId, userId, modelName, quotaType, amount, "")
}

// PreConsumeUserSubscriptionForGroup pre-consumes from an active subscription
// that is eligible for the effective request group.
func PreConsumeUserSubscriptionForGroup(requestId string, userId int, modelName string, quotaType int, amount int64, group string) (*SubscriptionPreConsumeResult, error) {
	return preConsumeUserSubscriptionForGroup(requestId, userId, modelName, quotaType, amount, group)
}

func preConsumeUserSubscriptionForGroup(requestId string, userId int, modelName string, quotaType int, amount int64, group string) (*SubscriptionPreConsumeResult, error) {
	if userId <= 0 {
		return nil, errors.New("invalid userId")
	}
	if strings.TrimSpace(requestId) == "" {
		return nil, errors.New("requestId is empty")
	}
	if amount <= 0 {
		return nil, errors.New("amount must be > 0")
	}
	extraGroups, err := GetUserExtraCreditGroups(userId)
	if err != nil {
		return nil, err
	}
	effectiveExtraGroup := group
	if effectiveExtraGroup == "" {
		effectiveExtraGroup, err = GetUserGroup(userId, false)
		if err != nil {
			return nil, err
		}
	}
	if slices.Contains(extraGroups, effectiveExtraGroup) {
		return preConsumeSubscriptionCredits(requestId, userId, amount, group)
	}
	now := GetDBTimestamp()

	returnValue := &SubscriptionPreConsumeResult{}

	err = DB.Transaction(func(tx *gorm.DB) error {
		var account User
		if err := lockForUpdate(tx).First(&account, userId).Error; err != nil {
			return err
		}
		if group == "" {
			effectiveExtraGroup = account.Group
		}
		var existing SubscriptionPreConsumeRecord
		query := tx.Where("request_id = ?", requestId).Limit(1).Find(&existing)
		if query.Error != nil {
			return query.Error
		}
		if query.RowsAffected > 0 {
			if existing.RequestId != requestId || existing.UserId != userId || existing.PreConsumed != amount || existing.RequestGroup != "" && group != "" && existing.RequestGroup != group || existing.Allocations != "" && existing.ReservedTotal != existing.PreConsumed || existing.Status == "settled" {
				return errors.New("subscription pre-consume request conflicts")
			}
			if existing.Status == "refunded" {
				return errors.New("subscription pre-consume already refunded")
			}
			var sub UserSubscription
			if err := tx.Where("id = ?", existing.UserSubscriptionId).First(&sub).Error; err != nil {
				return err
			}
			returnValue.ReceiptId = existing.Id
			returnValue.UserSubscriptionId = sub.Id
			returnValue.PreConsumed = existing.PreConsumed
			returnValue.Reused = true
			returnValue.AmountTotal = sub.AmountTotal
			returnValue.AmountUsedBefore = sub.AmountUsed
			returnValue.AmountUsedAfter = sub.AmountUsed
			return nil
		}

		var subs []UserSubscription
		effectiveGroup := effectiveExtraGroup
		if err := lockForUpdate(tx).
			Where("user_id = ? AND status = ? AND end_time > ?", userId, "active", now).
			Order("end_time asc, id asc").
			Find(&subs).Error; err != nil {
			return err
		}
		if len(subs) == 0 {
			return errors.New("no active subscription")
		}
		subscriptionOnly, err := isSubscriptionGroupTx(tx, effectiveGroup)
		if err != nil {
			return err
		}
		checkLegacyAccess := newLegacyCycleAccessCheck(tx, userId, effectiveGroup)
		for _, candidate := range subs {
			sub := candidate
			if sub.AmountTotal < 0 {
				continue
			}
			plan, err := getSubscriptionPlanByIdTx(tx, sub.PlanId)
			if err != nil {
				return err
			}
			if sub.isWalletOnlyForGroup(plan, effectiveGroup, subscriptionOnly) {
				continue
			}
			if subscriptionOnly && plan.SubscriptionGroup == "" {
				allowed, err := checkLegacyAccess()
				if err != nil {
					return err
				}
				if !allowed {
					continue
				}
			}
			if err := maybeResetUserSubscriptionWithPlanTx(tx, &sub, plan, now); err != nil {
				return err
			}
			if sub.FundingReserved < 0 || amount > math.MaxInt64-sub.FundingReserved {
				continue
			}
			usedBefore := sub.AmountUsed
			fiveHourUsedBefore := sub.FiveHourUsed
			if err := sub.applyUsageDelta(amount); err != nil {
				continue
			}
			initializeSubscriptionUsageWindow(
				fiveHourUsedBefore,
				sub.FiveHourUsed,
				&sub.FiveHourLastResetTime,
				&sub.FiveHourNextResetTime,
				sub.FiveHourLimit,
				SubscriptionResetFiveHour,
				sub.EndTime,
				now,
			)
			allocationJSON, err := common.Marshal([]subscriptionQuotaAllocation{{SubscriptionId: sub.Id, Regular: amount, PeriodReset: sub.LastResetTime, FiveHourReset: sub.FiveHourLastResetTime, WeeklyReset: sub.WeeklyLastResetTime, MonthlyReset: sub.MonthlyLastResetTime, RegularEligible: true, PeriodVersion: sub.UsageResetVersion, FiveHourVersion: sub.FiveHourResetVersion, WeeklyVersion: sub.WeeklyResetVersion, MonthlyVersion: sub.MonthlyResetVersion}})
			if err != nil {
				return err
			}
			record := &SubscriptionPreConsumeRecord{
				Allocations: string(allocationJSON), ReservedTotal: amount, FundingMode: "legacy", Durable: true,
				RequestId:          requestId,
				RequestGroup:       effectiveGroup,
				UserId:             userId,
				UserSubscriptionId: sub.Id,
				PreConsumed:        amount,
				Status:             "consumed",
			}
			created := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(record)
			if created.Error != nil {
				return created.Error
			}
			var saved SubscriptionPreConsumeRecord
			if err := lockForUpdate(tx).Where("request_id = ?", requestId).First(&saved).Error; err != nil {
				return err
			}
			if saved.RequestId != requestId || saved.UserId != userId || saved.UserSubscriptionId != sub.Id || saved.PreConsumed != amount || saved.Status != "consumed" || saved.RequestGroup != "" && saved.RequestGroup != effectiveGroup || saved.Allocations != "" && saved.ReservedTotal != amount {
				return errors.New("subscription pre-consume request conflicts")
			}
			if created.RowsAffected == 0 || saved.Id != record.Id {
				var dup SubscriptionPreConsumeRecord
				if err2 := lockForUpdate(tx).Where("request_id = ?", requestId).First(&dup).Error; err2 == nil {
					if dup.Status == "refunded" {
						return errors.New("subscription pre-consume already refunded")
					}
					if dup.RequestId != requestId || dup.UserId != userId || dup.UserSubscriptionId != sub.Id || dup.PreConsumed != amount || dup.RequestGroup != "" && dup.RequestGroup != effectiveGroup || dup.Status != "consumed" {
						return errors.New("subscription pre-consume request conflicts")
					}
					returnValue.ReceiptId = dup.Id
					returnValue.UserSubscriptionId = dup.UserSubscriptionId
					returnValue.PreConsumed = dup.PreConsumed
					returnValue.Reused = true
					returnValue.AmountTotal = sub.AmountTotal
					returnValue.AmountUsedBefore = sub.AmountUsed
					returnValue.AmountUsedAfter = sub.AmountUsed
					return nil
				}
				return errors.New("subscription pre-consume receipt missing")
			}
			sub.FundingReserved += amount
			if err := tx.Save(&sub).Error; err != nil {
				return err
			}
			returnValue.ReceiptId = record.Id
			returnValue.UserSubscriptionId = sub.Id
			returnValue.PreConsumed = amount
			returnValue.AmountTotal = sub.AmountTotal
			returnValue.AmountUsedBefore = usedBefore
			returnValue.AmountUsedAfter = sub.AmountUsed
			return nil
		}
		return fmt.Errorf("subscription quota insufficient, need=%d", amount)
	})
	if err != nil {
		if strings.HasPrefix(err.Error(), "subscription quota insufficient") || err.Error() == "no active subscription" {
			current, lookupErr := GetUserExtraCreditGroups(userId)
			if lookupErr != nil {
				return nil, lookupErr
			}
			if slices.Contains(current, effectiveExtraGroup) {
				return preConsumeSubscriptionCredits(requestId, userId, amount, group)
			}
		}
		return nil, err
	}
	return returnValue, nil
}

// RefundSubscriptionPreConsume is idempotent and refunds pre-consumed subscription quota by requestId.
func RefundSubscriptionPreConsume(requestId string) error {
	if strings.TrimSpace(requestId) == "" {
		return errors.New("requestId is empty")
	}
	return DB.Transaction(func(tx *gorm.DB) error {
		var record SubscriptionPreConsumeRecord
		if err := lockForUpdate(tx).
			Where("request_id = ?", requestId).First(&record).Error; err != nil {
			return err
		}
		if record.RequestId != requestId {
			return errors.New("subscription request id conflicts")
		}
		if record.Status == "refunded" {
			return nil
		}
		if record.Status == "settled" {
			return errors.New("subscription pre-consume already completed")
		}
		if err := adjustSubscriptionCreditsTx(tx, &record, -subscriptionReservedTotal(&record), false); err != nil {
			return err
		}
		record.Status = "refunded"
		record.Durable = false
		return tx.Save(&record).Error
	})
}

// ResetDueSubscriptions resets subscriptions whose billing-period or independent
// usage-limit reset time has passed.
func ResetDueSubscriptions(limit int) (int, error) {
	if limit <= 0 {
		limit = 200
	}
	now := GetDBTimestamp()
	var subs []UserSubscription
	if err := DB.Where(
		"status = ? AND ((next_reset_time > 0 AND next_reset_time <= ?) OR (five_hour_next_reset_time > 0 AND five_hour_next_reset_time <= ?) OR (weekly_next_reset_time > 0 AND weekly_next_reset_time <= ?) OR (monthly_next_reset_time > 0 AND monthly_next_reset_time <= ?))",
		"active", now, now, now, now,
	).
		Order("id asc").
		Limit(limit).
		Find(&subs).Error; err != nil {
		return 0, err
	}
	if len(subs) == 0 {
		return 0, nil
	}
	resetCount := 0
	for _, sub := range subs {
		subCopy := sub
		plan, err := getSubscriptionPlanByIdTx(nil, sub.PlanId)
		if err != nil || plan == nil {
			continue
		}
		err = DB.Transaction(func(tx *gorm.DB) error {
			var locked UserSubscription
			if err := lockForUpdate(tx).
				Where(
					"id = ? AND status = ? AND ((next_reset_time > 0 AND next_reset_time <= ?) OR (five_hour_next_reset_time > 0 AND five_hour_next_reset_time <= ?) OR (weekly_next_reset_time > 0 AND weekly_next_reset_time <= ?) OR (monthly_next_reset_time > 0 AND monthly_next_reset_time <= ?))",
					subCopy.Id, "active", now, now, now, now,
				).
				First(&locked).Error; err != nil {
				return nil
			}
			if err := maybeResetUserSubscriptionWithPlanTx(tx, &locked, plan, now); err != nil {
				return err
			}
			resetCount++
			return nil
		})
		if err != nil {
			return resetCount, err
		}
	}
	return resetCount, nil
}

// CleanupSubscriptionPreConsumeRecords removes old idempotency records to keep table small.
func CleanupSubscriptionPreConsumeRecords(olderThanSeconds int64) (int64, error) {
	if olderThanSeconds <= 0 {
		olderThanSeconds = 7 * 24 * 3600
	}
	cutoff := GetDBTimestamp() - olderThanSeconds
	// Keep receipts referenced by persisted tasks, including a terminal task
	// whose final funding adjustment has not yet succeeded. A crashed ordinary
	// request retains its charged amount but must not lock its funding forever.
	var abandoned []SubscriptionPreConsumeRecord
	if err := DB.Where("updated_at < ? AND durable = ? AND status = ? AND billing_log_pending = ?", cutoff, true, "consumed", false).Order("id").Limit(300).Find(&abandoned).Error; err != nil {
		return 0, err
	}
	var removed int64
	for _, candidate := range abandoned {
		err := DB.Transaction(func(tx *gorm.DB) error {
			var record SubscriptionPreConsumeRecord
			if err := lockForUpdate(tx).Where("id = ? AND updated_at < ? AND durable = ? AND status = ? AND billing_log_pending = ?", candidate.Id, cutoff, true, "consumed", false).First(&record).Error; err != nil {
				if errors.Is(err, gorm.ErrRecordNotFound) {
					return nil
				}
				return err
			}
			var tasks []Task
			if err := tx.Select("private_data").Where("user_id = ?", record.UserId).Find(&tasks).Error; err != nil {
				return err
			}
			if slices.ContainsFunc(tasks, func(task Task) bool {
				return !task.PrivateData.SubscriptionFinancialComplete && task.PrivateData.SubscriptionRequestID == record.RequestId && (task.PrivateData.SubscriptionReceiptId == 0 || task.PrivateData.SubscriptionReceiptId == record.Id)
			}) {
				return tx.Model(&record).UpdateColumn("updated_at", getDBTimestamp(tx)).Error
			}
			if err := releaseSubscriptionFundingTx(tx, &record); err != nil {
				return err
			}
			result := tx.Delete(&record)
			if result.Error != nil {
				return result.Error
			}
			removed += result.RowsAffected
			return nil
		})
		if err != nil {
			return removed, err
		}
	}
	res := DB.Where("updated_at < ? AND billing_log_pending = ? AND (durable = ? OR status = ?)", cutoff, false, false, "refunded").Delete(&SubscriptionPreConsumeRecord{})
	return removed + res.RowsAffected, res.Error
}

type SubscriptionPlanInfo struct {
	PlanId    int
	PlanTitle string
}

func GetSubscriptionPlanInfoByUserSubscriptionId(userSubscriptionId int) (*SubscriptionPlanInfo, error) {
	if userSubscriptionId <= 0 {
		return nil, errors.New("invalid userSubscriptionId")
	}
	cacheKey := fmt.Sprintf("sub:%d", userSubscriptionId)
	if cached, found, err := getSubscriptionPlanInfoCache().Get(cacheKey); err == nil && found {
		return &cached, nil
	}
	var sub UserSubscription
	if err := DB.Where("id = ?", userSubscriptionId).First(&sub).Error; err != nil {
		return nil, err
	}
	plan, err := getSubscriptionPlanByIdTx(nil, sub.PlanId)
	if err != nil {
		return nil, err
	}
	info := &SubscriptionPlanInfo{
		PlanId:    sub.PlanId,
		PlanTitle: plan.Title,
	}
	_ = getSubscriptionPlanInfoCache().SetWithTTL(cacheKey, *info, subscriptionPlanInfoCacheTTL())
	return info, nil
}

// Update subscription used amounts by delta (positive consume more, negative refund).
// All configured usage windows move together so settlement and refunds preserve
// the same caps enforced during pre-consume.
func PostConsumeUserSubscriptionDelta(userSubscriptionId int, delta int64) error {
	_, err := consumeUserSubscriptionDelta(userSubscriptionId, delta, false)
	return err
}

// SettleUserSubscriptionDelta settles a historical task that has no request
// receipt. Unlike PostConsumeUserSubscriptionDelta, which refuses an overrun, a
// final charge that the billing period or a usage window cannot fully admit
// fills the binding limit and logs the uncovered part, so the plan cannot keep
// accepting small reservations after its usage was exceeded.
func SettleUserSubscriptionDelta(userSubscriptionId int, delta int64) error {
	charged, err := consumeUserSubscriptionDelta(userSubscriptionId, delta, true)
	if err != nil {
		return err
	}
	if delta > 0 && charged < delta {
		common.SysLog(common.LogText("subscription %d exhausted at settlement, %d quota of the final delta uncovered", userSubscriptionId, delta-charged))
	}
	return nil
}

// consumeUserSubscriptionDelta moves every configured usage window by delta and
// returns the delta applied. With capOverrun, a charge larger than the usage
// headroom is reduced to that headroom instead of failing.
func consumeUserSubscriptionDelta(userSubscriptionId int, delta int64, capOverrun bool) (int64, error) {
	if userSubscriptionId <= 0 {
		return 0, errors.New("invalid userSubscriptionId")
	}
	if delta == 0 {
		return 0, nil
	}
	now := GetDBTimestamp()
	charge := delta
	err := DB.Transaction(func(tx *gorm.DB) error {
		var sub UserSubscription
		if err := lockForUpdate(tx).
			Where("id = ?", userSubscriptionId).
			First(&sub).Error; err != nil {
			return err
		}
		if capOverrun && charge > 0 {
			charge = min(charge, sub.usageHeadroom())
			if charge == 0 {
				return nil
			}
		}
		fiveHourUsedBefore := sub.FiveHourUsed
		if err := sub.applyUsageDelta(charge); err != nil {
			return err
		}
		if charge > 0 {
			initializeSubscriptionUsageWindow(
				fiveHourUsedBefore,
				sub.FiveHourUsed,
				&sub.FiveHourLastResetTime,
				&sub.FiveHourNextResetTime,
				sub.FiveHourLimit,
				SubscriptionResetFiveHour,
				sub.EndTime,
				now,
			)
		}
		return tx.Save(&sub).Error
	})
	if err != nil {
		return 0, err
	}
	return charge, nil
}
