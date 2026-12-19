package service

import (
	"slices"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/setting"
	"github.com/QuantumNous/new-api/setting/ratio_setting"
	"github.com/QuantumNous/new-api/types"
	"github.com/gin-gonic/gin"
)

type UserGroupAccess struct {
	UsableGroups map[string]string
	AutoGroups   []string
}

func (access UserGroupAccess) Allows(group string) bool {
	if group == "auto" {
		return len(access.AutoGroups) > 0
	}
	_, ok := access.UsableGroups[group]
	return ok
}

func GetUserUsableGroups(userGroup string) map[string]string {
	return model.OrdinaryUserUsableGroups(userGroup)
}

// GetUserUsableGroupsForUser applies the optional per-group access expressions
// after the existing user-group and special-group rules have been resolved.
func GetUserUsableGroupsForUser(userID int, userGroup string) map[string]string {
	groups, _, err := GetUserGroupAccessSnapshot(userID, userGroup)
	if err != nil {
		common.SysError(common.LogText("failed to resolve user group access: %s", err))
	}
	return groups
}

// GetUserGroupAccessSnapshot returns the authorized groups and their underlying
// binding list together so callers can label groups without querying each one.
func GetUserGroupAccessSnapshot(userID int, userGroup string) (map[string]string, []string, error) {
	groups := GetUserUsableGroups(userGroup)
	scoped, err := model.SubscriptionGroupNames()
	if err != nil {
		return map[string]string{}, nil, err
	}
	legacyGroups := make(map[string]string)
	for _, group := range scoped {
		if description, ok := groups[group]; ok && ratio_setting.ContainsGroupRatio(group) {
			legacyGroups[group] = description
		}
		delete(groups, group)
	}
	retained, err := model.GetRetainedLegacySubscriptionGroups(userID, legacyGroups)
	if err != nil {
		common.SysError(common.LogText("failed to resolve legacy subscription access: %s", err))
	}
	for _, group := range retained {
		groups[group] = legacyGroups[group]
	}
	entitled, err := model.GetActiveUserSubscriptionGroups(userID, scoped)
	if err != nil {
		common.SysError(common.LogText("failed to resolve subscription groups: %s", err))
	}
	for _, group := range entitled {
		if ratio_setting.ContainsGroupRatio(group) {
			groups[group] = setting.GetUsableGroupDescription(group)
		}
	}
	extraGroups, extraErr := model.GetUserExtraCreditGroups(userID)
	if extraErr != nil {
		return map[string]string{}, scoped, extraErr
	}
	for _, group := range extraGroups {
		_, ordinaryAllowed := model.OrdinaryUserUsableGroups(userGroup)[group]
		if (ordinaryAllowed || groups[group] != "") && group != "" && group != "auto" && ratio_setting.ContainsGroupRatio(group) {
			groups[group] = setting.GetUsableGroupDescription(group)
		}
	}
	check := model.NewGroupRuleCheck(model.DB)
	for group := range groups {
		if allowed, err := check(userID, group); err != nil || !allowed {
			delete(groups, group)
		}
	}
	// An administrator's per-user grant is applied last, so neither the access
	// rules nor a special "-:" removal hides an exclusive group.
	overrides, err := model.GetUserGroupOverrides(userID)
	if err != nil {
		return map[string]string{}, scoped, err
	}
	for _, override := range overrides {
		if _, exists := groups[override.Group]; exists || !isGrantableUserGroup(override.Group, scoped) {
			continue
		}
		groups[override.Group] = setting.GetUsableGroupDescription(override.Group)
	}
	return groups, scoped, nil
}

// IsGrantableUserGroup reports whether a group can be an exclusive group of one
// user: a priced group other than Auto that no subscription plan binds. A
// stored grant of a group that stops qualifying grants and prices nothing.
func IsGrantableUserGroup(group string) (bool, error) {
	scoped, err := model.SubscriptionGroupNames()
	if err != nil {
		return false, err
	}
	return isGrantableUserGroup(group, scoped), nil
}

func isGrantableUserGroup(group string, subscriptionGroups []string) bool {
	if group == "" || group == "auto" || !ratio_setting.ContainsGroupRatio(group) {
		return false
	}
	return !slices.Contains(subscriptionGroups, group)
}

func GroupInUserUsableGroups(userGroup, groupName string) bool {
	_, ok := GetUserUsableGroups(userGroup)[groupName]
	return ok
}

func ResolveUserGroupAccess(userGroup string) UserGroupAccess {
	usableGroups := GetUserUsableGroups(userGroup)
	autoGroups := filterAutoGroups(setting.GetAutoGroups(), usableGroups)
	return UserGroupAccess{
		UsableGroups: usableGroups,
		AutoGroups:   autoGroups,
	}
}

func ResolveUserGroupAccessForUser(userID int, userGroup string) UserGroupAccess {
	usableGroups := GetUserUsableGroupsForUser(userID, userGroup)
	autoGroups := filterAutoGroups(setting.GetAutoGroups(), usableGroups)
	return UserGroupAccess{UsableGroups: usableGroups, AutoGroups: autoGroups}
}

func filterAutoGroups(configuredGroups []string, usableGroups map[string]string) []string {
	autoGroups := make([]string, 0, len(configuredGroups))
	seen := make(map[string]struct{}, len(configuredGroups))
	for _, group := range configuredGroups {
		if _, duplicate := seen[group]; duplicate {
			continue
		}
		if _, ok := usableGroups[group]; !ok {
			continue
		}
		seen[group] = struct{}{}
		autoGroups = append(autoGroups, group)
	}
	return autoGroups
}

func IsUserSelectableGroup(userGroup, groupName string) bool {
	if groupName == "" || groupName == "auto" {
		return false
	}
	return GroupInUserUsableGroups(userGroup, groupName) && ratio_setting.ContainsGroupRatio(groupName)
}

func IsUserSelectableGroupForUser(userID int, userGroup, groupName string) bool {
	if groupName == "" || groupName == "auto" {
		return false
	}
	_, ok := GetUserUsableGroupsForUser(userID, userGroup)[groupName]
	return ok && ratio_setting.ContainsGroupRatio(groupName)
}

// GetUserAutoGroup 根据用户分组获取自动分组设置
func GetUserAutoGroup(userGroup string) []string {
	autoGroups := make([]string, 0)
	seen := make(map[string]struct{})
	for _, group := range setting.GetAutoGroups() {
		if !IsUserSelectableGroup(userGroup, group) {
			continue
		}
		if _, ok := seen[group]; ok {
			continue
		}
		seen[group] = struct{}{}
		autoGroups = append(autoGroups, group)
	}
	return autoGroups
}

func GetUserAutoGroupForUser(userID int, userGroup string) []string {
	usableGroups := GetUserUsableGroupsForUser(userID, userGroup)
	autoGroups := make([]string, 0)
	seen := make(map[string]struct{})
	for _, group := range setting.GetAutoGroups() {
		if _, ok := usableGroups[group]; !ok || !ratio_setting.ContainsGroupRatio(group) {
			continue
		}
		if _, ok := seen[group]; ok {
			continue
		}
		seen[group] = struct{}{}
		autoGroups = append(autoGroups, group)
	}
	return autoGroups
}

func GetRequestUserGroupAccess(c *gin.Context) UserGroupAccess {
	if cached, ok := common.GetContextKey(c, constant.ContextKeyUserGroupAccess); ok {
		if access, valid := cached.(UserGroupAccess); valid {
			return access
		}
	}
	access := ResolveUserGroupAccessForUser(c.GetInt("id"), common.GetContextKeyString(c, constant.ContextKeyUserGroup))
	common.SetContextKey(c, constant.ContextKeyUserGroupAccess, access)
	return access
}

// FilterUserTokenAutoGroups applies current permissions before the current
// per-token limit. It intentionally does not fall back to the global Auto list.
func FilterUserTokenAutoGroups(userGroup string, groups []string) []string {
	return FilterUserTokenAutoGroupsForUser(0, userGroup, groups)
}

func FilterUserTokenAutoGroupsForUser(userID int, userGroup string, groups []string) []string {
	maxCount := setting.GetMaxTokenAutoGroups()
	filtered := make([]string, 0, min(len(groups), maxCount))
	seen := make(map[string]struct{})
	for _, group := range groups {
		if !IsUserSelectableGroupForUser(userID, userGroup, group) {
			continue
		}
		if _, ok := seen[group]; ok {
			continue
		}
		seen[group] = struct{}{}
		filtered = append(filtered, group)
		if len(filtered) == maxCount {
			break
		}
	}
	return filtered
}

// GetRequestAutoGroups resolves the ordered Auto groups for the current token.
// The absence of the context value means that the token inherits the complete
// global Auto list; a present (even empty) value is an explicit token snapshot.
func GetRequestAutoGroups(c *gin.Context, userGroup string) []string {
	value, ok := common.GetContextKey(c, constant.ContextKeyTokenAutoGroups)
	if !ok {
		return GetUserAutoGroupForUser(c.GetInt("id"), userGroup)
	}
	groups, ok := value.([]string)
	if !ok {
		return []string{}
	}
	return FilterUserTokenAutoGroupsForUser(c.GetInt("id"), userGroup, groups)
}

// GetRequestAutoRoute returns the token-scoped candidate chain for a virtual
// model. A missing route is intentionally distinguishable from an empty route;
// the latter is treated as invalid and never falls back to a recursive route.
func GetRequestAutoRoute(c *gin.Context, modelName string) ([]string, bool) {
	if !strings.HasPrefix(modelName, "auto/") {
		return nil, false
	}
	value, ok := common.GetContextKey(c, constant.ContextKeyTokenAutoRoutes)
	if !ok {
		return nil, false
	}
	routes, ok := value.(map[string][]string)
	if !ok {
		return nil, false
	}
	chain, ok := routes[modelName]
	if !ok || len(chain) == 0 {
		return nil, false
	}
	return chain, true
}

// GetGroupsEnabledModels 按 groups 顺序获取各分组启用的模型并去重
func GetGroupsEnabledModels(groups []string) []string {
	seen := make(map[string]struct{})
	models := make([]string, 0)
	for _, group := range groups {
		for _, modelName := range model.GetGroupEnabledModels(group) {
			if _, ok := seen[modelName]; !ok {
				seen[modelName] = struct{}{}
				models = append(models, modelName)
			}
		}
	}
	return models
}

// GetUserGroupRatio returns the group ratio a user pays in a group and whether
// it is a special ratio. A subscription group bills 1. Otherwise the user's
// exclusive ratio replaces the special ratio of their user group, which in
// turn replaces the group ratio.
func GetUserGroupRatio(userID int, userGroup, group string) (float64, bool, error) {
	exclusive, err := model.GetUserGroupOverrideRatio(userID, group)
	if err != nil {
		return 0, false, err
	}
	return resolveUserGroupRatio(userGroup, group, exclusive)
}

// GetUserGroupRatios returns the GetUserGroupRatio ratio of each group,
// reading the user's exclusive ratios once.
func GetUserGroupRatios(userID int, userGroup string, groups []string) (map[string]float64, error) {
	overrides, err := model.GetUserGroupOverrides(userID)
	if err != nil {
		return nil, err
	}
	exclusive := make(map[string]*float64, len(overrides))
	for _, override := range overrides {
		exclusive[override.Group] = override.Ratio
	}
	ratios := make(map[string]float64, len(groups))
	for _, group := range groups {
		ratio, _, err := resolveUserGroupRatio(userGroup, group, exclusive[group])
		if err != nil {
			return nil, err
		}
		ratios[group] = ratio
	}
	return ratios, nil
}

func resolveUserGroupRatio(userGroup, group string, exclusive *float64) (float64, bool, error) {
	scoped, err := model.IsSubscriptionGroup(group)
	if err != nil {
		return 0, false, err
	}
	if scoped {
		return 1, false, nil
	}
	// A grant of a group removed from the ratio table prices nothing.
	if exclusive != nil && ratio_setting.ContainsGroupRatio(group) {
		return *exclusive, true, nil
	}
	ratio, ok := ratio_setting.GetGroupGroupRatio(userGroup, group)
	if ok {
		return ratio, true, nil
	}
	return ratio_setting.GetGroupRatio(group), false, nil
}

// GetGroupModelRatio returns the group model ratio rule of the group that
// matches billingModel. The vendor rule looks up billingModel's vendor and
// falls back to originModel's when billingModel has none.
func GetGroupModelRatio(group, billingModel, originModel string) (float64, bool) {
	if !ratio_setting.HasGroupModelRatio(group) {
		return 1, false
	}
	vendor := model.GetModelVendorName(billingModel)
	if vendor == "" && originModel != "" && originModel != billingModel {
		vendor = model.GetModelVendorName(originModel)
	}
	return ratio_setting.GetGroupModelRatio(group, billingModel, vendor)
}

// GetUserGroupModelRatio returns the effective group ratio of a request for a
// model: the GetUserGroupRatio base multiplied by the matching group model
// ratio rule. Subscription groups use base 1, so the rule alone applies.
func GetUserGroupModelRatio(userID int, userGroup, group, billingModel, originModel string) (types.GroupRatioInfo, error) {
	info := types.GroupRatioInfo{GroupRatio: 1, GroupSpecialRatio: -1}
	ratio, special, err := GetUserGroupRatio(userID, userGroup, group)
	if err != nil {
		return info, err
	}
	if ruleRatio, ok := GetGroupModelRatio(group, billingModel, originModel); ok {
		ratio *= ruleRatio
		info.GroupModelRatio = ruleRatio
		info.HasGroupModelRatio = true
	}
	info.GroupRatio = ratio
	if special {
		info.GroupSpecialRatio = ratio
		info.HasSpecialRatio = true
	}
	return info, nil
}
