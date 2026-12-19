package controller

import (
	"maps"
	"net/http"
	"slices"
	"strconv"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/service"
	"github.com/QuantumNous/new-api/setting"
	"github.com/QuantumNous/new-api/setting/console_setting"
	"github.com/QuantumNous/new-api/setting/operation_setting"
	"github.com/QuantumNous/new-api/setting/ratio_setting"

	"github.com/gin-gonic/gin"
)

func filterPricingByUsableGroups(pricing []model.Pricing, usableGroup map[string]string) []model.Pricing {
	if len(pricing) == 0 {
		return pricing
	}
	if len(usableGroup) == 0 {
		return []model.Pricing{}
	}

	filtered := make([]model.Pricing, 0, len(pricing))
	for _, item := range pricing {
		// The pricing cache is shared by all viewers.
		groups := make([]string, 0, len(item.EnableGroup))
		for _, group := range item.EnableGroup {
			if _, ok := usableGroup[group]; ok || group == "all" {
				groups = append(groups, group)
			}
		}
		if len(groups) > 0 {
			item.EnableGroup = groups
			filtered = append(filtered, item)
		}
	}
	return filtered
}

// modelSquareGroups are the groups the model square shows one viewer: the
// groups that viewer can use, the groups an administrator made visible to
// everyone, and the subscription groups on sale. Pricing and performance
// metrics read the same set, so neither exposes a group the other hides.
type modelSquareGroups struct {
	usable       map[string]string
	visible      []string
	subscription []string
	descriptions map[string]string
	// shown maps every group above to the description the viewer sees.
	shown map[string]string
}

func resolveModelSquareGroups(userID int, userGroup string) (modelSquareGroups, error) {
	usable, subscription, err := service.GetUserGroupAccessSnapshot(userID, userGroup)
	if err != nil {
		return modelSquareGroups{}, err
	}
	visible := slices.Clone(console_setting.GetModelSquareVisibleGroups())
	subscription = slices.DeleteFunc(subscription, func(name string) bool {
		return !ratio_setting.ContainsGroupRatio(name)
	})
	for _, name := range subscription {
		if !slices.Contains(visible, name) {
			visible = append(visible, name)
		}
	}
	shown := make(map[string]string, len(usable)+len(visible))
	maps.Copy(shown, usable)
	descriptions := console_setting.GetModelSquareVisibleGroupDescriptions()
	for _, name := range visible {
		if _, exists := shown[name]; exists {
			continue
		}
		if description := descriptions[name]; description != "" {
			shown[name] = description
		} else {
			shown[name] = setting.GetUsableGroupDescription(name)
		}
	}
	return modelSquareGroups{
		usable:       usable,
		visible:      visible,
		subscription: subscription,
		descriptions: descriptions,
		shown:        shown,
	}, nil
}

func GetPricing(c *gin.Context) {
	userID := c.GetInt("id")
	userGroup := common.GetContextKeyString(c, constant.ContextKeyUserGroup)
	groups, err := resolveModelSquareGroups(userID, userGroup)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	pricing := filterPricingByUsableGroups(model.GetPricing(), groups.shown)
	groupCategories := console_setting.GetModelSquareGroupCategories()
	maps.DeleteFunc(groupCategories, func(name, _ string) bool {
		_, ok := groups.shown[name]
		return !ok
	})
	groupCategoryOrder := console_setting.GetModelSquareGroupCategoryOrder(groupCategories)
	groupCategoryIcons := console_setting.GetModelSquareGroupCategoryIcons()
	maps.DeleteFunc(groupCategoryIcons, func(category, _ string) bool {
		for _, shownCategory := range groupCategories {
			if shownCategory == category {
				return false
			}
		}
		return true
	})
	pricedGroups := make([]string, 0, len(groups.shown))
	for group := range groups.shown {
		if ratio_setting.ContainsGroupRatio(group) {
			pricedGroups = append(pricedGroups, group)
		}
	}
	// The ratio this viewer pays: subscription groups bill 1 (the plan pays),
	// and exclusive or user group special ratios replace the group ratio.
	groupRatio, err := service.GetUserGroupRatios(userID, userGroup, pricedGroups)
	if err != nil {
		common.ApiError(c, err)
		return
	}

	ruleGroups := make([]string, 0)
	for group := range groups.shown {
		if ratio_setting.HasGroupModelRatio(group) {
			ruleGroups = append(ruleGroups, group)
		}
	}
	if len(ruleGroups) > 0 {
		vendorNames := make(map[int]string)
		for _, vendor := range model.GetVendors() {
			vendorNames[vendor.ID] = vendor.Name
		}
		// pricing holds copies of the shared cache entries; the map is new.
		for i := range pricing {
			item := &pricing[i]
			for _, group := range ruleGroups {
				ratio, ok := ratio_setting.GetGroupModelRatio(group, item.ModelName, vendorNames[item.VendorID])
				if !ok {
					continue
				}
				if item.GroupModelRatio == nil {
					item.GroupModelRatio = make(map[string]float64, len(ruleGroups))
				}
				item.GroupModelRatio[group] = ratio
			}
		}
	}

	subscriptionGroupPlans, err := buildSubscriptionGroupPlans(groups.subscription)
	if err != nil {
		common.ApiError(c, err)
		return
	}

	c.JSON(200, gin.H{
		"success":                           true,
		"data":                              pricing,
		"vendors":                           model.GetVendors(),
		"group_ratio":                       groupRatio,
		"usable_group":                      groups.usable,
		"model_square_groups":               groups.visible,
		"subscription_groups":               groups.subscription,
		"subscription_group_plans":          subscriptionGroupPlans,
		"model_square_group_descriptions":   groups.descriptions,
		"model_square_group_categories":     groupCategories,
		"model_square_group_category_icons": groupCategoryIcons,
		"model_square_group_category_order": groupCategoryOrder,
		"supported_endpoint":                model.GetSupportedEndpointMap(),
		"auto_groups":                       service.GetUserAutoGroupForUser(userID, userGroup),
		"model_order":                       service.BuildModelSquareOrder(pricing),
		"pricing_version":                   "a42d372ccf0b5dd13ecf71203521f9d2",
	})
}

type subscriptionGroupPlanTier struct {
	Multiplier  int     `json:"multiplier"`
	PriceAmount float64 `json:"price_amount"`
}

type subscriptionGroupPlan struct {
	Id               int                         `json:"id"`
	Title            string                      `json:"title"`
	PriceAmount      float64                     `json:"price_amount"`
	Currency         string                      `json:"currency"`
	TotalAmount      int64                       `json:"total_amount"`
	QuotaResetPeriod string                      `json:"quota_reset_period"`
	Tiers            []subscriptionGroupPlanTier `json:"tiers"`
}

// buildSubscriptionGroupPlans lists the enabled plans bound to each shown
// subscription group, with the 1x tier first and no payment gateway ids.
// Like GetSubscriptionPlans, nothing is listed before payment compliance is
// confirmed.
func buildSubscriptionGroupPlans(subscriptionGroups []string) (map[string][]subscriptionGroupPlan, error) {
	result := make(map[string][]subscriptionGroupPlan)
	if len(subscriptionGroups) == 0 || !operation_setting.IsPaymentComplianceConfirmed() {
		return result, nil
	}
	plans, err := model.EnabledSubscriptionGroupPlans()
	if err != nil {
		return nil, err
	}
	for _, plan := range plans {
		// Only the exact name is bound, whatever the database collation.
		if !slices.Contains(subscriptionGroups, plan.SubscriptionGroup) {
			continue
		}
		options := plan.UsageTierOptions()
		tiers := make([]subscriptionGroupPlanTier, 0, len(options))
		for _, option := range options {
			tiers = append(tiers, subscriptionGroupPlanTier{Multiplier: option.Multiplier, PriceAmount: option.PriceAmount})
		}
		result[plan.SubscriptionGroup] = append(result[plan.SubscriptionGroup], subscriptionGroupPlan{
			Id:               plan.Id,
			Title:            plan.Title,
			PriceAmount:      plan.PriceAmount,
			Currency:         plan.Currency,
			TotalAmount:      plan.TotalAmount,
			QuotaResetPeriod: plan.QuotaResetPeriod,
			Tiers:            tiers,
		})
	}
	return result, nil
}

type modelSquareUsage struct {
	ModelName  string `json:"model_name"`
	Icon       string `json:"icon,omitempty"`
	VendorName string `json:"vendor_name,omitempty"`
	VendorIcon string `json:"vendor_icon,omitempty"`
	Requests   int64  `json:"requests"`
	Tokens     int64  `json:"tokens"`
}

// GetModelSquareUsage lists every model of the model square, whichever group
// can see it, with its usage for the order preview.
func GetModelSquareUsage(c *gin.Context) {
	days := c.DefaultQuery("days", "7")
	if err := operation_setting.ValidateModelSquareOption("model_square_setting.sort_days", days); err != nil {
		common.ApiErrorStatus(c, http.StatusBadRequest, err)
		return
	}
	dayCount, _ := strconv.Atoi(days)
	totals, err := service.GetModelUsageTotals(dayCount)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	usage := make(map[string]model.ModelUsageTotal, len(totals))
	for _, total := range totals {
		usage[total.ModelName] = total
	}
	pricing := model.GetPricing()
	vendors := make(map[int]model.PricingVendor)
	for _, vendor := range model.GetVendors() {
		vendors[vendor.ID] = vendor
	}
	rows := make([]modelSquareUsage, 0, len(pricing))
	for _, item := range pricing {
		vendor := vendors[item.VendorID]
		total := usage[item.ModelName]
		rows = append(rows, modelSquareUsage{
			ModelName:  item.ModelName,
			Icon:       item.Icon,
			VendorName: vendor.Name,
			VendorIcon: vendor.Icon,
			Requests:   total.Requests,
			Tokens:     total.Tokens,
		})
	}
	common.ApiSuccess(c, rows)
}

func ResetModelRatio(c *gin.Context) {
	defaultStr := ratio_setting.DefaultModelRatio2JSONString()
	err := model.UpdateOption("ModelRatio", defaultStr)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	err = ratio_setting.UpdateModelRatioByJSONString(defaultStr)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	common.ApiSuccessT(c, "Model ratios reset", nil)
}
