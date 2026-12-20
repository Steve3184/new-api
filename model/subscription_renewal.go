package model

import (
	"errors"
	"time"

	"github.com/QuantumNous/new-api/common"

	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

// SubscriptionCheckoutOptions carries what a checkout adds to a plain plan
// purchase: the subscription a renewal extends and the promo code applied.
type SubscriptionCheckoutOptions struct {
	RenewSubscriptionId int
	Promo               *PromoCheckout
}

// PricedPlan is the plan the checkout charges for: a copy carrying the promo
// discount, or plan itself.
func (o SubscriptionCheckoutOptions) PricedPlan(plan *SubscriptionPlan) *SubscriptionPlan {
	if plan == nil || !o.Promo.IsDiscount() {
		return plan
	}
	priced := *plan
	priced.PriceAmount = o.Promo.DiscountedPrice(plan.PriceAmount)
	return &priced
}

// Apply marks order as a renewal when the checkout renews a subscription.
func (o SubscriptionCheckoutOptions) Apply(order *SubscriptionOrder) {
	if order == nil || o.RenewSubscriptionId <= 0 {
		return
	}
	order.OrderType = SubscriptionOrderTypeRenew
	order.RenewSubscriptionId = o.RenewSubscriptionId
}

// paidWithPromo values the subscription at the price actually paid: a
// discount-mode code lowers the price that later values the upgrade credit.
func (p *SubscriptionPlan) paidWithPromo(usage *PromoCodeUsage) *SubscriptionPlan {
	ratio := usage.paidPriceRatio()
	if ratio.Equal(decimal.NewFromInt(1)) {
		return p
	}
	paid := *p
	paid.PriceAmount = decimal.NewFromFloat(p.PriceAmount).Mul(ratio).InexactFloat64()
	return &paid
}

// CheckSubscriptionCheckout is the pre-payment check of a purchase, or of a
// renewal when renewSubscriptionId is set. plan is a usage tier view.
func CheckSubscriptionCheckout(userId int, plan *SubscriptionPlan, renewSubscriptionId int) error {
	if renewSubscriptionId <= 0 {
		return CheckSubscriptionPurchaseCapacity(nil, userId, plan)
	}
	return DB.Transaction(func(tx *gorm.DB) error {
		basePlan, err := getSubscriptionPlanByIdTx(tx, plan.Id)
		if err != nil {
			return err
		}
		return checkSubscriptionRenewalTx(tx, userId, renewSubscriptionId, basePlan, plan.UsageMultiplier)
	})
}

// checkSubscriptionRenewalTx checks that the user may renew subscriptionId,
// an active subscription of plan, at its current tier. A renewal counts as a
// purchase of the plan: with a per-user purchase limit, the user's
// subscriptions of the plan plus their completed renewals (manual or
// automatic) must stay below it. The active-subscription limit does not apply
// because a renewal extends a subscription instead of adding one.
func checkSubscriptionRenewalTx(tx *gorm.DB, userId int, subscriptionId int, plan *SubscriptionPlan, multiplier int) error {
	if userId <= 0 || subscriptionId <= 0 || plan == nil {
		return common.NewMessage("Invalid parameters")
	}
	var sub UserSubscription
	if err := tx.Where("id = ? AND user_id = ?", subscriptionId, userId).First(&sub).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return common.NewMessage("Subscription not found")
		}
		return err
	}
	if sub.PlanId != plan.Id {
		return common.NewMessage("Subscription not found")
	}
	if sub.Status != "active" || sub.EndTime <= getDBTimestamp(tx) {
		return common.NewMessage("Only active subscriptions can be renewed")
	}
	if !plan.Enabled {
		return common.NewMessage("Subscription plan is not enabled")
	}
	if max(sub.Multiplier, 1) != max(multiplier, 1) {
		return common.NewMessage("A renewal keeps the current usage tier")
	}
	if grant := sub.legacyCycleGrant(); len(grant.Access) > 0 || len(grant.Quota) > 0 {
		return common.NewMessage("This subscription keeps groups from an earlier plan version and cannot be renewed manually")
	}
	if plan.MaxPurchasePerUser > 0 {
		var subscriptions, renewals int64
		if err := tx.Model(&UserSubscription{}).Where("user_id = ? AND plan_id = ?", userId, plan.Id).Count(&subscriptions).Error; err != nil {
			return err
		}
		if err := tx.Model(&SubscriptionOrder{}).
			Where("user_id = ? AND plan_id = ? AND order_type = ? AND status = ?", userId, plan.Id, SubscriptionOrderTypeRenew, common.TopUpStatusSuccess).
			Count(&renewals).Error; err != nil {
			return err
		}
		if subscriptions+renewals >= int64(plan.MaxPurchasePerUser) {
			return common.NewMessage("Purchase limit reached")
		}
	}
	return nil
}

// renewSubscriptionForOrderTx fulfills a paid renewal. A subscription still
// active at the ordered tier is extended by one full period from its end, and
// the price paid is added to the price that values its upgrade credit, which
// now spans the longer period. A subscription that lapsed or changed tier
// meanwhile is replaced by a new one, as a purchase would create; the order is
// paid, so the purchase limits are not checked again. listPrice is the tier
// price before any promo discount, for rows that predate price recording.
func renewSubscriptionForOrderTx(tx *gorm.DB, userId int, subscriptionId int, tierPlan *SubscriptionPlan, listPrice float64) (*UserSubscription, bool, error) {
	now := getDBTimestamp(tx)
	var sub UserSubscription
	found := lockForUpdate(tx).
		Where("id = ? AND user_id = ? AND plan_id = ? AND status = ? AND end_time > ?", subscriptionId, userId, tierPlan.Id, "active", now).
		Limit(1).
		Find(&sub)
	if found.Error != nil {
		return nil, false, found.Error
	}
	extendable := found.RowsAffected > 0 && max(sub.Multiplier, 1) == max(tierPlan.UsageMultiplier, 1)
	if extendable {
		if grant := sub.legacyCycleGrant(); len(grant.Access) > 0 || len(grant.Quota) > 0 {
			extendable = false
		}
	}
	if !extendable {
		created, err := createUserSubscriptionTx(tx, userId, tierPlan, "order", false)
		return created, false, err
	}
	fullEnd, err := calcPlanEndTime(time.Unix(sub.EndTime, 0), tierPlan)
	if err != nil {
		return nil, false, err
	}
	if fullEnd <= sub.EndTime {
		return nil, false, errors.New("subscription renewal period is empty")
	}
	creditPrice := listPrice
	if sub.PriceAmount != nil {
		creditPrice = *sub.PriceAmount
	} else if sub.Source != "order" && sub.Source != PaymentMethodBalance {
		creditPrice = 0
	}
	paidTotal := decimal.NewFromFloat(creditPrice).Add(decimal.NewFromFloat(tierPlan.PriceAmount)).InexactFloat64()
	updates := map[string]any{"end_time": fullEnd, "price_amount": paidTotal}
	if NormalizeResetPeriod(tierPlan.QuotaResetPeriod) == SubscriptionResetNever && sub.AmountTotal > 0 && tierPlan.TotalAmount > 0 {
		// Quota that never resets covers the whole period, so the extra
		// period brings its quota with it.
		updates["amount_total"] = min(sub.AmountTotal+tierPlan.TotalAmount, common.MaxWalletQuota)
	}
	if err := tx.Model(&sub).Updates(updates).Error; err != nil {
		return nil, false, err
	}
	if err := maybeResetUserSubscriptionWithPlanTx(tx, &sub, tierPlan, now); err != nil {
		return nil, false, err
	}
	return &sub, true, nil
}
