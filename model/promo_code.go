package model

import (
	"errors"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/logger"
	"github.com/QuantumNous/new-api/setting/operation_setting"

	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

const (
	PromoCodeStatusEnabled  = 1
	PromoCodeStatusDisabled = 2

	// PromoModeDiscount lowers the money charged; PromoModeBonus charges the
	// full price and credits extra wallet quota on top of the order.
	PromoModeDiscount = "discount"
	PromoModeBonus    = "bonus"

	PromoValuePercent = "percent"
	PromoValueFixed   = "fixed"

	PromoScopeTopUp        = "topup"
	PromoScopeSubscription = "subscription"

	PromoUsageReserved = "reserved"
	PromoUsageUsed     = "used"
	PromoUsageReleased = "released"

	// PromoReservationTTL is how long an unpaid checkout holds a slot of a
	// limited promo code. Settlement honors a reservation whatever its age.
	PromoReservationTTL int64 = 2 * 60 * 60

	maxPromoBonusPercent = 1000
)

var promoCodePattern = regexp.MustCompile(`^[A-Z0-9_-]{4,32}$`)

var (
	// ErrPromoCodeUnavailable is the one answer for codes that do not exist,
	// are switched off, are outside their window or do not apply to the
	// user, so guessing a code reveals nothing about which ones exist.
	ErrPromoCodeUnavailable    error = common.NewMessage("This promo code is invalid or not available to you")
	ErrPromoCodeExhausted      error = common.NewMessage("This promo code has been fully used")
	ErrPromoCodeUserLimit      error = common.NewMessage("You have already used this promo code")
	ErrPromoCodeMethod         error = common.NewMessage("This promo code cannot be used with this payment method")
	ErrPromoCodeRedemptionBuy  error = common.NewMessage("Promo codes cannot be used to purchase redemption codes")
	errPromoTierDiscountBetter       = common.NewMessage("The amount discount for this order is better than this promo code, so the code is not applied")
)

// IsPromoCodeError reports whether err is a promo code refusal the user can
// act on, as opposed to an internal failure.
func IsPromoCodeError(err error) bool {
	return errors.Is(err, ErrPromoCodeUnavailable) || errors.Is(err, ErrPromoCodeExhausted) ||
		errors.Is(err, ErrPromoCodeUserLimit) || errors.Is(err, ErrPromoCodeMethod) || errors.Is(err, ErrPromoCodeRedemptionBuy)
}

// PromoCode is an administrator-created code a user enters at checkout. In
// discount mode it lowers the price; in bonus mode it credits extra quota.
// Quota fields are in internal quota units; Percent is a percentage.
type PromoCode struct {
	Id            int     `json:"id"`
	Code          string  `json:"code" gorm:"type:varchar(32);uniqueIndex"`
	Name          string  `json:"name" gorm:"type:varchar(64)"`
	Status        int     `json:"status" gorm:"default:1"`
	Mode          string  `json:"mode" gorm:"type:varchar(16)"`
	ValueType     string  `json:"value_type" gorm:"type:varchar(16)"`
	Percent       float64 `json:"percent"`
	FixedQuota    int64   `json:"fixed_quota"`
	MaxQuota      int64   `json:"max_quota"`
	MinOrderQuota int64   `json:"min_order_quota"`
	// Scopes is a comma-separated list of topup and subscription.
	Scopes string `json:"scopes" gorm:"type:varchar(64)"`
	// PlanIds limits a subscription code to these plans; empty allows all.
	PlanIds string `json:"plan_ids" gorm:"type:text"`
	// AllowedGroups limits the code to users of these groups; empty allows all.
	AllowedGroups           string         `json:"allowed_groups" gorm:"type:text"`
	NewPayerOnly            bool           `json:"new_payer_only"`
	StackWithAmountDiscount bool           `json:"stack_with_amount_discount"`
	TotalLimit              int            `json:"total_limit"`
	PerUserLimit            int            `json:"per_user_limit"`
	UsedCount               int            `json:"used_count"`
	StartsAt                int64          `json:"starts_at"`
	EndsAt                  int64          `json:"ends_at"`
	CreatedBy               int            `json:"created_by"`
	CreatedAt               int64          `json:"created_at"`
	UpdatedAt               int64          `json:"updated_at"`
	DeletedAt               gorm.DeletedAt `json:"-" gorm:"index"`
}

// PromoCodeUsage records one order that carries a promo code. A reserved row
// holds a slot of a limited code while the order is unpaid.
type PromoCodeUsage struct {
	Id          int    `json:"id"`
	PromoCodeId int    `json:"promo_code_id" gorm:"index"`
	UserId      int    `json:"user_id" gorm:"index"`
	TradeNo     string `json:"trade_no" gorm:"type:varchar(255);uniqueIndex"`
	Code        string `json:"code" gorm:"type:varchar(32)"`
	OrderKind   string `json:"order_kind" gorm:"type:varchar(16)"`
	Mode        string `json:"mode" gorm:"type:varchar(16)"`
	Status      string `json:"status" gorm:"type:varchar(16)"`
	// OrderValueQuota is the nominal order value the code was measured on.
	OrderValueQuota int64 `json:"order_value_quota"`
	// DiscountQuota is the part of OrderValueQuota the discount took off.
	DiscountQuota int64 `json:"discount_quota"`
	// CreditQuota is the quota the fully paid order credits; the bonus of a
	// partially paid order scales by the share of it actually credited.
	CreditQuota         int64   `json:"credit_quota"`
	OriginalMoney       float64 `json:"original_money"`
	PayableMoney        float64 `json:"payable_money"`
	Currency            string  `json:"currency" gorm:"type:varchar(8)"`
	EstimatedBonusQuota int64   `json:"estimated_bonus_quota"`
	CreditedBaseQuota   int64   `json:"credited_base_quota"`
	CreditedBonusQuota  int64   `json:"credited_bonus_quota"`
	CreatedAt           int64   `json:"created_at"`
	UsedAt              int64   `json:"used_at"`
}

// NormalizePromoCode upper-cases a code as entered by a user or an admin.
func NormalizePromoCode(code string) string {
	return strings.ToUpper(strings.TrimSpace(code))
}

func splitPromoList(raw string) []string {
	var values []string
	for value := range strings.SplitSeq(raw, ",") {
		value = strings.TrimSpace(value)
		if value != "" && !slices.Contains(values, value) {
			values = append(values, value)
		}
	}
	return values
}

func (p *PromoCode) hasScope(scope string) bool {
	return slices.Contains(splitPromoList(p.Scopes), scope)
}

func (p *PromoCode) allowsPlan(planId int) bool {
	plans := splitPromoList(p.PlanIds)
	return len(plans) == 0 || slices.Contains(plans, strconv.Itoa(planId))
}

func (p *PromoCode) allowsGroup(group string) bool {
	groups := splitPromoList(p.AllowedGroups)
	return len(groups) == 0 || slices.Contains(groups, group)
}

func (p *PromoCode) activeAt(now int64) bool {
	return p.Status == PromoCodeStatusEnabled && (p.StartsAt == 0 || now >= p.StartsAt) && (p.EndsAt == 0 || now < p.EndsAt)
}

// Normalize validates an admin-supplied code and rewrites its list fields in
// canonical form.
func (p *PromoCode) Normalize() error {
	p.Code = NormalizePromoCode(p.Code)
	if !promoCodePattern.MatchString(p.Code) {
		return common.NewMessage("Promo code must be 4-32 characters of letters, digits, _ or -")
	}
	p.Name = strings.TrimSpace(p.Name)
	if utf8.RuneCountInString(p.Name) > 64 {
		return common.NewMessage("Promo code name cannot exceed 64 characters")
	}
	if p.Status != PromoCodeStatusEnabled && p.Status != PromoCodeStatusDisabled {
		p.Status = PromoCodeStatusEnabled
	}
	if p.Mode != PromoModeDiscount && p.Mode != PromoModeBonus {
		return common.NewMessage("Invalid promo code mode")
	}
	switch p.ValueType {
	case PromoValuePercent:
		limit := 100.0
		if p.Mode == PromoModeBonus {
			limit = maxPromoBonusPercent
		}
		if math.IsNaN(p.Percent) || p.Percent <= 0 || p.Percent > limit || (p.Mode == PromoModeDiscount && p.Percent >= 100) {
			return common.NewMessage("Promo code percentage is out of range")
		}
		p.FixedQuota = 0
	case PromoValueFixed:
		if p.FixedQuota <= 0 || p.FixedQuota > common.MaxWalletQuota {
			return common.NewMessage("Promo code amount must be greater than 0")
		}
		p.Percent = 0
		p.MaxQuota = 0
	default:
		return common.NewMessage("Invalid promo code value type")
	}
	if p.MaxQuota < 0 || p.MaxQuota > common.MaxWalletQuota || p.MinOrderQuota < 0 || p.MinOrderQuota > common.MaxWalletQuota {
		return common.NewMessage("Promo code amounts cannot be negative")
	}
	if p.Mode == PromoModeDiscount && p.ValueType == PromoValueFixed && p.MinOrderQuota <= p.FixedQuota {
		return common.NewMessage("The minimum order of a fixed discount must be greater than the discount")
	}
	var scopes []string
	for _, scope := range splitPromoList(p.Scopes) {
		if scope != PromoScopeTopUp && scope != PromoScopeSubscription {
			return common.NewMessage("Invalid promo code scope")
		}
		scopes = append(scopes, scope)
	}
	if len(scopes) == 0 {
		return common.NewMessage("Choose at least one order type for the promo code")
	}
	slices.Sort(scopes)
	p.Scopes = strings.Join(scopes, ",")
	var plans []string
	for _, value := range splitPromoList(p.PlanIds) {
		id, err := strconv.Atoi(value)
		if err != nil || id <= 0 {
			return common.NewMessage("Invalid subscription plan")
		}
		plans = append(plans, strconv.Itoa(id))
	}
	if !p.hasScope(PromoScopeSubscription) {
		plans = nil
	}
	p.PlanIds = strings.Join(plans, ",")
	p.AllowedGroups = strings.Join(splitPromoList(p.AllowedGroups), ",")
	if p.TotalLimit < 0 || p.PerUserLimit < 0 {
		return common.NewMessage("Usage limits cannot be negative")
	}
	if p.StartsAt < 0 || p.EndsAt < 0 || (p.StartsAt > 0 && p.EndsAt > 0 && p.EndsAt <= p.StartsAt) {
		return common.NewMessage("The end time must be later than the start time")
	}
	return nil
}

// promoCodeExistsTx also sees deleted codes: a deleted code keeps its usage
// history, so its text cannot be handed to a new code.
func promoCodeExistsTx(tx *gorm.DB, code string, excludeId int) (bool, error) {
	var count int64
	err := tx.Unscoped().Model(&PromoCode{}).Where("code = ? AND id <> ?", code, excludeId).Count(&count).Error
	return count > 0, err
}

func CreatePromoCode(promo *PromoCode) error {
	if err := promo.Normalize(); err != nil {
		return err
	}
	return DB.Transaction(func(tx *gorm.DB) error {
		exists, err := promoCodeExistsTx(tx, promo.Code, 0)
		if err != nil {
			return err
		}
		if exists {
			return common.NewMessage("Promo code already exists")
		}
		promo.Id = 0
		promo.UsedCount = 0
		return tx.Create(promo).Error
	})
}

// UpdatePromoCode saves the editable fields of promo. Usage counters and the
// creator are kept.
func UpdatePromoCode(promo *PromoCode) error {
	if err := promo.Normalize(); err != nil {
		return err
	}
	return DB.Transaction(func(tx *gorm.DB) error {
		var current PromoCode
		if err := lockForUpdate(tx).First(&current, promo.Id).Error; err != nil {
			return err
		}
		exists, err := promoCodeExistsTx(tx, promo.Code, promo.Id)
		if err != nil {
			return err
		}
		if exists {
			return common.NewMessage("Promo code already exists")
		}
		return tx.Model(&current).Select(
			"code", "name", "status", "mode", "value_type", "percent", "fixed_quota", "max_quota", "min_order_quota",
			"scopes", "plan_ids", "allowed_groups", "new_payer_only", "stack_with_amount_discount",
			"total_limit", "per_user_limit", "starts_at", "ends_at", "updated_at",
		).Updates(promo).Error
	})
}

func UpdatePromoCodeStatus(id int, status int) error {
	if status != PromoCodeStatusEnabled && status != PromoCodeStatusDisabled {
		return common.NewMessage("Invalid parameters")
	}
	result := DB.Model(&PromoCode{}).Where("id = ?", id).Updates(map[string]any{"status": status, "updated_at": common.GetTimestamp()})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}
	return nil
}

// DeletePromoCode removes a code that was never used and soft-deletes one
// with orders, so their history keeps pointing at it.
func DeletePromoCode(id int) (*PromoCode, error) {
	var promo PromoCode
	err := DB.Transaction(func(tx *gorm.DB) error {
		if err := lockForUpdate(tx).First(&promo, id).Error; err != nil {
			return err
		}
		var usages int64
		if err := tx.Model(&PromoCodeUsage{}).Where("promo_code_id = ?", id).Count(&usages).Error; err != nil {
			return err
		}
		if usages == 0 {
			return tx.Unscoped().Delete(&promo).Error
		}
		return tx.Delete(&promo).Error
	})
	if err != nil {
		return nil, err
	}
	return &promo, nil
}

func GetPromoCodeById(id int) (*PromoCode, error) {
	var promo PromoCode
	if err := DB.First(&promo, id).Error; err != nil {
		return nil, err
	}
	return &promo, nil
}

// SearchPromoCodes lists codes newest first. keyword matches an exact id or a
// code or name prefix; status 1 or 2 filters the stored switch.
func SearchPromoCodes(keyword string, status int, pageInfo *common.PageInfo) ([]*PromoCode, int64, error) {
	query := DB.Model(&PromoCode{})
	if keyword = strings.TrimSpace(keyword); keyword != "" {
		escaped := strings.NewReplacer("!", "!!", "%", "!%", "_", "!_").Replace(keyword)
		condition := DB.Where("code LIKE ? ESCAPE '!'", strings.ToUpper(escaped)+"%").Or("name LIKE ? ESCAPE '!'", escaped+"%")
		if id, err := strconv.Atoi(keyword); err == nil {
			condition = condition.Or("id = ?", id)
		}
		query = query.Where(condition)
	}
	if status == PromoCodeStatusEnabled || status == PromoCodeStatusDisabled {
		query = query.Where("status = ?", status)
	}
	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var promos []*PromoCode
	err := query.Order("id desc").Limit(pageInfo.GetPageSize()).Offset(pageInfo.GetStartIdx()).Find(&promos).Error
	return promos, total, err
}

// PromoCodeUsageSummary totals the paid orders of a code.
type PromoCodeUsageSummary struct {
	UsedCount          int64 `json:"used_count"`
	ReservedCount      int64 `json:"reserved_count"`
	DiscountQuota      int64 `json:"discount_quota"`
	CreditedBonusQuota int64 `json:"credited_bonus_quota"`
}

func GetPromoCodeUsages(promoId int, pageInfo *common.PageInfo) ([]*PromoCodeUsage, int64, *PromoCodeUsageSummary, error) {
	query := DB.Model(&PromoCodeUsage{}).Where("promo_code_id = ?", promoId)
	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, nil, err
	}
	var usages []*PromoCodeUsage
	if err := query.Order("id desc").Limit(pageInfo.GetPageSize()).Offset(pageInfo.GetStartIdx()).Find(&usages).Error; err != nil {
		return nil, 0, nil, err
	}
	summary := &PromoCodeUsageSummary{}
	var totals struct {
		Count    int64
		Discount int64
		Bonus    int64
	}
	if err := DB.Model(&PromoCodeUsage{}).
		Select("COUNT(*) AS count, COALESCE(SUM(discount_quota), 0) AS discount, COALESCE(SUM(credited_bonus_quota), 0) AS bonus").
		Where("promo_code_id = ? AND status = ?", promoId, PromoUsageUsed).
		Scan(&totals).Error; err != nil {
		return nil, 0, nil, err
	}
	summary.UsedCount = totals.Count
	summary.DiscountQuota = totals.Discount
	summary.CreditedBonusQuota = totals.Bonus
	if err := DB.Model(&PromoCodeUsage{}).
		Where("promo_code_id = ? AND status = ? AND created_at > ?", promoId, PromoUsageReserved, common.GetTimestamp()-PromoReservationTTL).
		Count(&summary.ReservedCount).Error; err != nil {
		return nil, 0, nil, err
	}
	return usages, total, summary, nil
}

// AmountTierDiscount is the configured price factor of a top-up amount; 1
// means the amount has no tier discount.
func AmountTierDiscount(amount int64) float64 {
	if discount, ok := operation_setting.GetPaymentSetting().AmountDiscount[int(amount)]; ok && discount > 0 && !math.IsInf(discount, 0) {
		return discount
	}
	return 1
}

// PromoPriceAdjustment is a promo code's effect on how a top-up price is
// computed. A nil adjustment leaves the price unchanged.
type PromoPriceAdjustment struct {
	SkipAmountDiscount bool
	Ratio              decimal.Decimal
}

// SkipsAmountDiscount reports whether the price ignores the amount-tier
// discount because the promo code replaces it.
func (a *PromoPriceAdjustment) SkipsAmountDiscount() bool {
	return a != nil && a.SkipAmountDiscount
}

// ApplyRatio applies a discount-mode price ratio to a price before fees.
func (a *PromoPriceAdjustment) ApplyRatio(price decimal.Decimal) decimal.Decimal {
	if a == nil || a.Ratio.IsZero() {
		return price
	}
	return price.Mul(a.Ratio)
}

func (a *PromoPriceAdjustment) ApplyRatioFloat(price float64) float64 {
	if a == nil || a.Ratio.IsZero() {
		return price
	}
	return a.ApplyRatio(decimal.NewFromFloat(price)).InexactFloat64()
}

// PromoCheckoutInput describes the order a promo code is evaluated against.
type PromoCheckoutInput struct {
	UserId int
	Code   string
	Scope  string
	// OrderValueQuota is the nominal value of the order in quota units: the
	// quota a top-up buys, or the plan price of a subscription.
	OrderValueQuota int64
	// TierDiscount is the amount-tier price factor of a top-up, 1 for none.
	TierDiscount float64
	PlanId       int
}

// PromoCheckout is the outcome of a promo code for one checkout.
type PromoCheckout struct {
	Promo *PromoCode
	// Applied is false when the amount-tier discount is the better deal and
	// the order goes ahead without the code; Reason says so.
	Applied             bool
	Reason              *common.Message
	SkipAmountDiscount  bool
	PriceRatio          decimal.Decimal
	OrderValueQuota     int64
	DiscountQuota       int64
	EstimatedBonusQuota int64
}

// PriceAdjustment is how the checkout changes the price; nil when it does not.
func (p *PromoCheckout) PriceAdjustment() *PromoPriceAdjustment {
	if p == nil || !p.Applied {
		return nil
	}
	adjustment := &PromoPriceAdjustment{SkipAmountDiscount: p.SkipAmountDiscount}
	if p.Promo.Mode == PromoModeDiscount {
		adjustment.Ratio = p.PriceRatio
	}
	return adjustment
}

// IsDiscount reports whether the applied code lowers the price.
func (p *PromoCheckout) IsDiscount() bool {
	return p != nil && p.Applied && p.Promo.Mode == PromoModeDiscount
}

// DiscountedPrice applies the discount ratio to a list price.
func (p *PromoCheckout) DiscountedPrice(price float64) float64 {
	if !p.IsDiscount() {
		return price
	}
	return decimal.NewFromFloat(price).Mul(p.PriceRatio).InexactFloat64()
}

// PromoReservation is the order data stored with a reserved promo code.
type PromoReservation struct {
	Checkout      *PromoCheckout
	CreditQuota   int64
	OriginalMoney float64
	PayableMoney  float64
	Currency      string
}

// Reserve prepares the reservation an order insert stores with the order;
// nil when no code applies.
func (p *PromoCheckout) Reserve(creditQuota int64, originalMoney float64, payableMoney float64, currency string) *PromoReservation {
	if p == nil || !p.Applied {
		return nil
	}
	return &PromoReservation{Checkout: p, CreditQuota: creditQuota, OriginalMoney: originalMoney, PayableMoney: payableMoney, Currency: currency}
}

func userHasSuccessfulPayment(tx *gorm.DB, userId int) (bool, error) {
	var ids []int
	err := tx.Model(&TopUp{}).Where("user_id = ? AND status = ?", userId, common.TopUpStatusSuccess).Limit(1).Pluck("id", &ids).Error
	return len(ids) > 0, err
}

// countPromoUsagesTx counts the slots a code has taken. The user's own
// unpaid reservations are left out, because reserving again releases them.
func countPromoUsagesTx(tx *gorm.DB, promoId int, userId int) (total int64, mine int64, err error) {
	cutoff := common.GetTimestamp() - PromoReservationTTL
	if err = tx.Model(&PromoCodeUsage{}).
		Where("promo_code_id = ? AND (status = ? OR (status = ? AND created_at > ? AND user_id <> ?))", promoId, PromoUsageUsed, PromoUsageReserved, cutoff, userId).
		Count(&total).Error; err != nil {
		return
	}
	err = tx.Model(&PromoCodeUsage{}).Where("promo_code_id = ? AND user_id = ? AND status = ?", promoId, userId, PromoUsageUsed).Count(&mine).Error
	return
}

func checkPromoLimits(promo *PromoCode, total int64, mine int64) error {
	if promo.TotalLimit > 0 && total >= int64(promo.TotalLimit) {
		return ErrPromoCodeExhausted
	}
	if promo.PerUserLimit > 0 && mine >= int64(promo.PerUserLimit) {
		return ErrPromoCodeUserLimit
	}
	return nil
}

// EvaluatePromoCode checks a code against an order and works out its effect.
// It returns an error when the code cannot be used; a usable code whose deal
// is worse than the amount-tier discount comes back with Applied false.
func EvaluatePromoCode(input PromoCheckoutInput) (*PromoCheckout, error) {
	code := NormalizePromoCode(input.Code)
	if !promoCodePattern.MatchString(code) || input.UserId <= 0 || input.OrderValueQuota <= 0 {
		return nil, ErrPromoCodeUnavailable
	}
	var promo PromoCode
	if err := DB.Where("code = ?", code).First(&promo).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrPromoCodeUnavailable
		}
		return nil, err
	}
	if !promo.activeAt(common.GetTimestamp()) || !promo.hasScope(input.Scope) {
		return nil, ErrPromoCodeUnavailable
	}
	if input.Scope == PromoScopeSubscription && !promo.allowsPlan(input.PlanId) {
		return nil, ErrPromoCodeUnavailable
	}
	if promo.AllowedGroups != "" {
		group, err := GetUserGroup(input.UserId, true)
		if err != nil {
			return nil, err
		}
		if !promo.allowsGroup(group) {
			return nil, ErrPromoCodeUnavailable
		}
	}
	if promo.NewPayerOnly {
		paid, err := userHasSuccessfulPayment(DB, input.UserId)
		if err != nil {
			return nil, err
		}
		if paid {
			return nil, ErrPromoCodeUnavailable
		}
	}
	if promo.MinOrderQuota > 0 && input.OrderValueQuota < promo.MinOrderQuota {
		return nil, common.NewMessage("This promo code requires an order of at least {{amount}}", map[string]any{"amount": logger.FormatQuota(int(min(promo.MinOrderQuota, int64(common.MaxWalletQuota))))})
	}
	total, mine, err := countPromoUsagesTx(DB, promo.Id, input.UserId)
	if err != nil {
		return nil, err
	}
	if err := checkPromoLimits(&promo, total, mine); err != nil {
		return nil, err
	}
	return promo.checkout(input.OrderValueQuota, input.TierDiscount)
}

// checkout computes the effect of the code on an order of value quota whose
// amount tier carries tierDiscount.
func (p *PromoCode) checkout(value int64, tierDiscount float64) (*PromoCheckout, error) {
	result := &PromoCheckout{Promo: p, Applied: true, PriceRatio: decimal.NewFromInt(1), OrderValueQuota: value}
	orderValue := decimal.NewFromInt(value)
	var amount decimal.Decimal
	if p.ValueType == PromoValuePercent {
		amount = orderValue.Mul(decimal.NewFromFloat(p.Percent)).Div(decimal.NewFromInt(100))
		if p.MaxQuota > 0 {
			amount = decimal.Min(amount, decimal.NewFromInt(p.MaxQuota))
		}
	} else {
		amount = decimal.NewFromInt(p.FixedQuota)
	}
	amount = amount.Floor()
	tier := decimal.NewFromFloat(tierDiscount)
	hasTier := tierDiscount > 0 && tierDiscount < 1
	if p.Mode == PromoModeDiscount {
		if amount.GreaterThanOrEqual(orderValue) {
			return nil, common.NewMessage("This promo code requires an order of at least {{amount}}", map[string]any{"amount": logger.FormatQuota(int(min(amount.IntPart()+1, int64(common.MaxWalletQuota))))})
		}
		result.DiscountQuota = amount.IntPart()
		result.PriceRatio = decimal.NewFromInt(1).Sub(amount.Div(orderValue))
		// Best of: the code replaces the tier discount only when it charges less.
		if hasTier && !p.StackWithAmountDiscount {
			if result.PriceRatio.LessThan(tier) {
				result.SkipAmountDiscount = true
			} else {
				result.Applied = false
				result.Reason = errPromoTierDiscountBetter
			}
		}
		return result, nil
	}
	result.EstimatedBonusQuota = amount.IntPart()
	// Best of: compare quota per money paid, 1 + bonus/value against 1/tier.
	if hasTier && !p.StackWithAmountDiscount {
		bonusValue := decimal.NewFromInt(1).Add(amount.Div(orderValue))
		if bonusValue.GreaterThan(decimal.NewFromInt(1).Div(tier)) {
			result.SkipAmountDiscount = true
		} else {
			result.Applied = false
			result.Reason = errPromoTierDiscountBetter
		}
	}
	return result, nil
}

// reservePromoUsageTx stores the reservation of an order inside the
// transaction that inserts the order. It re-checks the limits under the code's
// row lock and releases the user's earlier unpaid reservations of the code.
func reservePromoUsageTx(tx *gorm.DB, reservation *PromoReservation, userId int, tradeNo string, orderKind string) error {
	checkout := reservation.Checkout
	var promo PromoCode
	if err := lockForUpdate(tx).First(&promo, checkout.Promo.Id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrPromoCodeUnavailable
		}
		return err
	}
	if !promo.activeAt(common.GetTimestamp()) {
		return ErrPromoCodeUnavailable
	}
	if err := tx.Model(&PromoCodeUsage{}).
		Where("promo_code_id = ? AND user_id = ? AND status = ?", promo.Id, userId, PromoUsageReserved).
		Update("status", PromoUsageReleased).Error; err != nil {
		return err
	}
	total, mine, err := countPromoUsagesTx(tx, promo.Id, userId)
	if err != nil {
		return err
	}
	if err := checkPromoLimits(&promo, total, mine); err != nil {
		return err
	}
	return tx.Create(&PromoCodeUsage{
		PromoCodeId:         promo.Id,
		UserId:              userId,
		TradeNo:             tradeNo,
		Code:                promo.Code,
		OrderKind:           orderKind,
		Mode:                promo.Mode,
		Status:              PromoUsageReserved,
		OrderValueQuota:     checkout.OrderValueQuota,
		DiscountQuota:       checkout.DiscountQuota,
		CreditQuota:         reservation.CreditQuota,
		OriginalMoney:       reservation.OriginalMoney,
		PayableMoney:        reservation.PayableMoney,
		Currency:            reservation.Currency,
		EstimatedBonusQuota: checkout.EstimatedBonusQuota,
	}).Error
}

// ReleasePromoReservation frees the slot of an order that will not be paid.
func ReleasePromoReservation(tradeNo string) error {
	return releasePromoReservationTx(DB, tradeNo)
}

func releasePromoReservationTx(tx *gorm.DB, tradeNo string) error {
	if tradeNo == "" {
		return nil
	}
	return tx.Model(&PromoCodeUsage{}).Where("trade_no = ? AND status = ?", tradeNo, PromoUsageReserved).Update("status", PromoUsageReleased).Error
}

// claimPromoUsageTx locks the usage of a paid order and marks it used. A
// usage the user replaced with a newer checkout is still honored when the
// code's limits allow it; otherwise honored is false and the order gets no
// bonus.
func claimPromoUsageTx(tx *gorm.DB, tradeNo string) (usage *PromoCodeUsage, honored bool, err error) {
	var ref PromoCodeUsage
	if err := tx.Select("promo_code_id").Where("trade_no = ?", tradeNo).First(&ref).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, false, nil
		}
		return nil, false, err
	}
	// Lock the code before its usage, the order a checkout takes them in, so
	// a payment settling while the same user checks out again cannot deadlock.
	var promo PromoCode
	if err := lockForUpdate(tx.Unscoped()).First(&promo, ref.PromoCodeId).Error; err != nil {
		return nil, false, err
	}
	usage = &PromoCodeUsage{}
	if err := lockForUpdate(tx).Where("trade_no = ?", tradeNo).First(usage).Error; err != nil {
		return nil, false, err
	}
	if usage.Status == PromoUsageUsed {
		return usage, true, nil
	}
	if usage.Status == PromoUsageReleased && usage.Mode == PromoModeBonus {
		total, mine, err := countPromoUsagesTx(tx, promo.Id, usage.UserId)
		if err != nil {
			return nil, false, err
		}
		if checkPromoLimits(&promo, total, mine) != nil {
			return usage, false, nil
		}
	}
	// A discount was already granted in the price, so it is always recorded.
	usage.Status = PromoUsageUsed
	usage.UsedAt = common.GetTimestamp()
	if err := tx.Model(usage).Updates(map[string]any{"status": usage.Status, "used_at": usage.UsedAt}).Error; err != nil {
		return nil, false, err
	}
	if err := tx.Model(&PromoCode{}).Unscoped().Where("id = ?", usage.PromoCodeId).
		Update("used_count", gorm.Expr("used_count + ?", 1)).Error; err != nil {
		return nil, false, err
	}
	return usage, true, nil
}

// promoBonus describes the bonus credited by one settlement, for the log.
type promoBonus struct {
	code  string
	quota int
}

// settleTopUpPromoTx returns the bonus quota a wallet top-up earns with the
// base quota credited by this settlement. A partially paid order earns the
// same share of its bonus, and repeated settlements of one order only add the
// difference.
func settleTopUpPromoTx(tx *gorm.DB, topUp *TopUp, creditedQuota int) (int, error) {
	usage, honored, err := claimPromoUsageTx(tx, topUp.TradeNo)
	if err != nil || usage == nil || !honored || usage.Mode != PromoModeBonus {
		return 0, err
	}
	creditedBase := usage.CreditedBaseQuota + int64(max(creditedQuota, 0))
	target := usage.EstimatedBonusQuota
	if usage.CreditQuota > 0 && creditedBase < usage.CreditQuota {
		target = decimal.NewFromInt(usage.EstimatedBonusQuota).
			Mul(decimal.NewFromInt(creditedBase)).
			Div(decimal.NewFromInt(usage.CreditQuota)).
			Floor().IntPart()
	}
	delta := max(target-usage.CreditedBonusQuota, 0)
	if err := tx.Model(usage).Updates(map[string]any{
		"credited_base_quota":  creditedBase,
		"credited_bonus_quota": usage.CreditedBonusQuota + delta,
	}).Error; err != nil {
		return 0, err
	}
	if delta > int64(common.MaxWalletQuota) {
		return 0, ErrWalletQuotaLimitExceeded
	}
	if delta > 0 {
		topUp.promoBonus = &promoBonus{code: usage.Code, quota: int(delta)}
	}
	return int(delta), nil
}

// settleSubscriptionPromoTx claims the code of a paid subscription order. It
// returns the usage (nil without a code) and the bonus quota to credit.
func settleSubscriptionPromoTx(tx *gorm.DB, tradeNo string) (*PromoCodeUsage, int, error) {
	usage, honored, err := claimPromoUsageTx(tx, tradeNo)
	if err != nil || usage == nil || !honored {
		return usage, 0, err
	}
	if usage.Mode != PromoModeBonus || usage.CreditedBonusQuota > 0 || usage.EstimatedBonusQuota <= 0 {
		return usage, 0, nil
	}
	if usage.EstimatedBonusQuota > int64(common.MaxWalletQuota) {
		return nil, 0, ErrWalletQuotaLimitExceeded
	}
	if err := tx.Model(usage).Updates(map[string]any{
		"credited_base_quota":  usage.OrderValueQuota,
		"credited_bonus_quota": usage.EstimatedBonusQuota,
	}).Error; err != nil {
		return nil, 0, err
	}
	return usage, int(usage.EstimatedBonusQuota), nil
}

// paidPriceRatio is the share of the list price a discount-mode order paid.
func (u *PromoCodeUsage) paidPriceRatio() decimal.Decimal {
	if u == nil || u.Mode != PromoModeDiscount || u.OrderValueQuota <= 0 || u.DiscountQuota <= 0 {
		return decimal.NewFromInt(1)
	}
	return decimal.NewFromInt(1).Sub(decimal.NewFromInt(u.DiscountQuota).Div(decimal.NewFromInt(u.OrderValueQuota)))
}

func recordPromoBonusLog(userId int, bonus *promoBonus) {
	if bonus == nil || bonus.quota <= 0 {
		return
	}
	RecordLog(userId, LogTypeTopup, common.NewMessage("Promo code {{code}} bonus added: {{quota}}", map[string]any{"code": bonus.code, "quota": logger.FormatQuota(bonus.quota)}))
}

// TopUpPromo is the promo code summary shown with an order.
type TopUpPromo struct {
	Code                string  `json:"code"`
	Mode                string  `json:"mode"`
	Status              string  `json:"status"`
	DiscountQuota       int64   `json:"discount_quota"`
	OriginalMoney       float64 `json:"original_money"`
	EstimatedBonusQuota int64   `json:"estimated_bonus_quota"`
	CreditedBonusQuota  int64   `json:"credited_bonus_quota"`
}

func loadTopUpPromos(tradeNos []string) (map[string]*TopUpPromo, error) {
	promos := make(map[string]*TopUpPromo, len(tradeNos))
	if len(tradeNos) == 0 {
		return promos, nil
	}
	var usages []PromoCodeUsage
	if err := DB.Where("trade_no IN ?", tradeNos).Find(&usages).Error; err != nil {
		return nil, err
	}
	for _, usage := range usages {
		promos[usage.TradeNo] = &TopUpPromo{
			Code:                usage.Code,
			Mode:                usage.Mode,
			Status:              usage.Status,
			DiscountQuota:       usage.DiscountQuota,
			OriginalMoney:       usage.OriginalMoney,
			EstimatedBonusQuota: usage.EstimatedBonusQuota,
			CreditedBonusQuota:  usage.CreditedBonusQuota,
		}
	}
	return promos, nil
}
