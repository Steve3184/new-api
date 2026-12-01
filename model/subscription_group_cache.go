package model

import (
	"errors"
	"sync"
	"time"

	"github.com/QuantumNous/new-api/common"
)

// subscriptionBindingCache keeps the set of bound subscription groups and the
// enabled plans bound to them. Every billed request asks whether its group is
// bound and every pricing request lists the plans on sale, yet both change only
// when an administrator edits a plan. Each part lives for the plan cache TTL
// and both are dropped on every plan write; other nodes drop theirs through the
// plan sync topic.
var subscriptionBindingCache struct {
	sync.RWMutex
	names          []string
	set            map[string]struct{}
	expiresAt      time.Time
	plans          []SubscriptionPlan
	plansExpiresAt time.Time
	generation     uint64
}

func loadSubscriptionBindings() ([]string, map[string]struct{}, error) {
	subscriptionBindingCache.RLock()
	if subscriptionBindingCache.set != nil && time.Now().Before(subscriptionBindingCache.expiresAt) {
		names, set := subscriptionBindingCache.names, subscriptionBindingCache.set
		subscriptionBindingCache.RUnlock()
		return names, set, nil
	}
	generation := subscriptionBindingCache.generation
	subscriptionBindingCache.RUnlock()

	names, err := subscriptionGroupNamesTx(DB)
	if err != nil {
		return nil, nil, err
	}
	set := make(map[string]struct{}, len(names))
	for _, name := range names {
		set[name] = struct{}{}
	}
	subscriptionBindingCache.Lock()
	// A plan write that landed during the read must not be overwritten by the older snapshot.
	if subscriptionBindingCache.generation == generation {
		subscriptionBindingCache.names, subscriptionBindingCache.set = names, set
		subscriptionBindingCache.expiresAt = time.Now().Add(subscriptionPlanCacheTTL())
	}
	subscriptionBindingCache.Unlock()
	return names, set, nil
}

// EnabledSubscriptionGroupPlans lists the enabled plans bound to a
// subscription group, normalized and ordered by sort_order desc, id desc. The
// result is the caller's own copy. Groups are matched by the database, so
// callers filtering by name must still compare exact names.
func EnabledSubscriptionGroupPlans() ([]SubscriptionPlan, error) {
	subscriptionBindingCache.RLock()
	plans := subscriptionBindingCache.plans
	fresh := plans != nil && time.Now().Before(subscriptionBindingCache.plansExpiresAt)
	generation := subscriptionBindingCache.generation
	subscriptionBindingCache.RUnlock()

	if !fresh {
		if DB == nil {
			return nil, errors.New("subscription plan database is unavailable")
		}
		plans = make([]SubscriptionPlan, 0)
		if err := DB.Where("enabled = ? AND "+subscriptionGroupByteLength()+" > 0", true).Order("sort_order desc, id desc").Find(&plans).Error; err != nil {
			return nil, err
		}
		if plans == nil {
			plans = []SubscriptionPlan{}
		}
		for i := range plans {
			plans[i].NormalizeDefaults()
		}
		subscriptionBindingCache.Lock()
		// A plan write that landed during the read must not be overwritten by the older snapshot.
		if subscriptionBindingCache.generation == generation {
			subscriptionBindingCache.plans = plans
			subscriptionBindingCache.plansExpiresAt = time.Now().Add(subscriptionPlanCacheTTL())
		}
		subscriptionBindingCache.Unlock()
	}

	// The cached plans are shared; copy them, including their pointer fields.
	result := make([]SubscriptionPlan, len(plans))
	for i, plan := range plans {
		plan.AllowBalancePay = common.GetPointer(*plan.AllowBalancePay)
		plan.AllowWalletOverflow = common.GetPointer(*plan.AllowWalletOverflow)
		result[i] = plan
	}
	return result, nil
}

func invalidateSubscriptionBindingCache() {
	subscriptionBindingCache.Lock()
	subscriptionBindingCache.names = nil
	subscriptionBindingCache.set = nil
	subscriptionBindingCache.plans = nil
	subscriptionBindingCache.generation++
	subscriptionBindingCache.Unlock()
}
