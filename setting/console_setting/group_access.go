package console_setting

import (
	"cmp"
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/setting/ratio_setting"
)

const (
	maxGroupAccessDays  = 36500 // 100 years; also keeps duration arithmetic bounded.
	maxGroupAccessQuota = math.MaxInt32
)

// GroupAccessCondition is one leaf in a group access expression.
// OAuth providers are matched by their stable slug (github, linuxdo, custom
// provider slug, and so on). Balance is expressed in quota units.
type GroupAccessCondition struct {
	Type      string   `json:"type"`
	Providers []string `json:"providers,omitempty"`
	Days      int      `json:"days,omitempty"`
	MinQuota  int      `json:"min_quota,omitempty"`
	MinSpend  int      `json:"min_spend,omitempty"`
}

// GroupAccessRule supports nested boolean expressions. A rule may contain
// conditions, child rules, or both; Logic controls how those children combine.
type GroupAccessRule struct {
	Group      string                 `json:"group,omitempty"`
	Logic      string                 `json:"logic,omitempty"`
	Conditions []GroupAccessCondition `json:"conditions,omitempty"`
	Rules      []GroupAccessRule      `json:"rules,omitempty"`
}

func normalizeLogic(logic string) (string, error) {
	logic = strings.ToLower(strings.TrimSpace(logic))
	if logic == "" {
		return "and", nil
	}
	if logic != "and" && logic != "or" {
		return "", fmt.Errorf("group access logic must be and or or")
	}
	return logic, nil
}

func normalizeCondition(condition GroupAccessCondition) (GroupAccessCondition, error) {
	condition.Type = strings.ToLower(strings.TrimSpace(condition.Type))
	switch condition.Type {
	case "oauth":
		seen := make(map[string]struct{}, len(condition.Providers))
		providers := make([]string, 0, len(condition.Providers))
		for _, provider := range condition.Providers {
			provider = strings.ToLower(strings.TrimSpace(provider))
			if provider == "" {
				continue
			}
			if _, exists := seen[provider]; exists {
				continue
			}
			seen[provider] = struct{}{}
			providers = append(providers, provider)
		}
		if len(providers) == 0 {
			return GroupAccessCondition{}, errors.New("oauth condition needs at least one provider")
		}
		condition.Providers = providers
	case "github_days", "github_registration_days":
		condition.Type = "github_registration_days"
		if condition.Days < 0 || condition.Days > maxGroupAccessDays {
			return GroupAccessCondition{}, fmt.Errorf("github registration days must be between 0 and %d", maxGroupAccessDays)
		}
	case "balance", "min_quota":
		condition.Type = "balance"
		if condition.MinQuota < 0 || condition.MinQuota > maxGroupAccessQuota {
			return GroupAccessCondition{}, fmt.Errorf("minimum balance must be between 0 and %d", maxGroupAccessQuota)
		}
	case "spend", "min_spend", "user_spend":
		condition.Type = "spend"
		if condition.MinSpend < 0 || condition.MinSpend > maxGroupAccessQuota {
			return GroupAccessCondition{}, fmt.Errorf("minimum spend must be between 0 and %d", maxGroupAccessQuota)
		}
	default:
		return GroupAccessCondition{}, fmt.Errorf("unsupported group access condition %q", condition.Type)
	}
	return condition, nil
}

func normalizeRule(rule GroupAccessRule, validGroups map[string]float64, isRoot bool) (GroupAccessRule, bool, error) {
	logic, err := normalizeLogic(rule.Logic)
	if err != nil {
		return GroupAccessRule{}, false, err
	}
	rule.Logic = logic
	rule.Group = strings.TrimSpace(rule.Group)
	if isRoot {
		if rule.Group == "" {
			return GroupAccessRule{}, false, errors.New("group access rule needs a group")
		}
		if _, exists := validGroups[rule.Group]; !exists {
			return GroupAccessRule{}, false, nil
		}
	}

	conditions := make([]GroupAccessCondition, 0, len(rule.Conditions))
	for _, condition := range rule.Conditions {
		normalized, conditionErr := normalizeCondition(condition)
		if conditionErr != nil {
			return GroupAccessRule{}, false, conditionErr
		}
		conditions = append(conditions, normalized)
	}
	rule.Conditions = conditions

	rules := make([]GroupAccessRule, 0, len(rule.Rules))
	for _, child := range rule.Rules {
		normalized, keep, childErr := normalizeRule(child, validGroups, false)
		if childErr != nil {
			return GroupAccessRule{}, false, childErr
		}
		if keep {
			rules = append(rules, normalized)
		}
	}
	rule.Rules = rules
	return rule, len(rule.Conditions) > 0 || len(rule.Rules) > 0, nil
}

// NormalizeGroupAccessRules validates the expression and drops rules for
// groups that no longer exist in GroupRatio before the option is persisted.
func NormalizeGroupAccessRules(value string) (string, error) {
	var rules []GroupAccessRule
	if err := common.UnmarshalJsonStr(value, &rules); err != nil {
		return "", err
	}
	validGroups := ratio_setting.GetGroupRatioCopy()
	normalized := make([]GroupAccessRule, 0, len(rules))
	for _, rule := range rules {
		clean, keep, err := normalizeRule(rule, validGroups, true)
		if err != nil {
			return "", err
		}
		if keep {
			normalized = append(normalized, clean)
		}
	}
	data, err := common.Marshal(normalized)
	if err != nil {
		return "", err
	}
	return string(data), nil
}

func GetGroupAccessRules() []GroupAccessRule {
	var rules []GroupAccessRule
	if err := common.UnmarshalJsonStr(consoleSetting.GroupAccessRules, &rules); err != nil {
		common.SysLog("failed to parse group access rules: " + err.Error())
		return nil
	}
	return rules
}

// GetModelSquareVisibleGroups returns only configured groups that still have
// a pricing ratio. This keeps deleted groups from leaking into the public plaza.
func GetModelSquareVisibleGroups() []string {
	groups, _, err := parseModelSquareVisibleGroups(consoleSetting.ModelSquareVisibleGroups)
	if err != nil {
		common.SysLog("failed to parse model square visible groups: " + err.Error())
		return nil
	}
	valid := ratio_setting.GetGroupRatioCopy()
	seen := make(map[string]struct{}, len(groups))
	result := make([]string, 0, len(groups))
	for _, group := range groups {
		group = strings.TrimSpace(group)
		if group == "" {
			continue
		}
		if _, exists := valid[group]; !exists {
			continue
		}
		if _, exists := seen[group]; exists {
			continue
		}
		seen[group] = struct{}{}
		result = append(result, group)
	}
	return result
}

// GetModelSquareVisibleGroupDescriptions returns descriptions carried by the
// object form of model_square_visible_groups. The legacy array form has no
// descriptions and remains fully supported.
func GetModelSquareVisibleGroupDescriptions() map[string]string {
	groups, descriptions, err := parseModelSquareVisibleGroups(consoleSetting.ModelSquareVisibleGroups)
	if err != nil {
		common.SysLog("failed to parse model square visible group descriptions: " + err.Error())
		return map[string]string{}
	}
	valid := ratio_setting.GetGroupRatioCopy()
	filtered := make(map[string]string, len(descriptions))
	for _, group := range groups {
		group = strings.TrimSpace(group)
		if _, exists := valid[group]; !exists {
			continue
		}
		if description, exists := descriptions[group]; exists {
			filtered[group] = description
		}
	}
	return filtered
}

func parseModelSquareVisibleGroups(value string) ([]string, map[string]string, error) {
	var raw any
	if err := common.UnmarshalJsonStr(value, &raw); err != nil {
		return nil, nil, err
	}
	groups := make([]string, 0)
	descriptions := make(map[string]string)
	switch parsed := raw.(type) {
	case []any:
		for _, item := range parsed {
			if group, ok := item.(string); ok {
				groups = append(groups, group)
			}
		}
	case map[string]any:
		for group, description := range parsed {
			groups = append(groups, group)
			if text, ok := description.(string); ok {
				descriptions[group] = text
			}
		}
	default:
		return nil, nil, fmt.Errorf("model square visible groups must be a JSON array or object")
	}
	return groups, descriptions, nil
}

const maxModelSquareGroupCategoryRunes = 32

// parseModelSquareGroupCategories reads the group name -> category name object
// and keeps only entries whose group still has a pricing ratio and whose
// category is not blank, so deleted groups never leak into the public plaza.
func parseModelSquareGroupCategories(value string) (map[string]string, error) {
	categories := map[string]string{}
	if strings.TrimSpace(value) == "" {
		return categories, nil
	}
	var raw map[string]string
	if err := common.UnmarshalJsonStr(value, &raw); err != nil {
		return nil, common.NewMessage("Group categories must be a JSON object of group names to category names")
	}
	valid := ratio_setting.GetGroupRatioCopy()
	for group, category := range raw {
		group = strings.TrimSpace(group)
		category = strings.TrimSpace(category)
		if group == "" || category == "" {
			continue
		}
		if _, exists := valid[group]; !exists {
			continue
		}
		if len([]rune(category)) > maxModelSquareGroupCategoryRunes {
			return nil, common.NewMessage("Group category names are limited to {{count}} characters", map[string]any{"count": maxModelSquareGroupCategoryRunes})
		}
		categories[group] = category
	}
	return categories, nil
}

// GetModelSquareGroupCategories returns the model square category of each
// group; groups without a category are absent.
func GetModelSquareGroupCategories() map[string]string {
	categories, err := parseModelSquareGroupCategories(consoleSetting.ModelSquareGroupCategories)
	if err != nil {
		common.SysLog("failed to parse model square group categories: " + err.Error())
		return map[string]string{}
	}
	return categories
}

func NormalizeModelSquareGroupCategories(value string) (string, error) {
	categories, err := parseModelSquareGroupCategories(value)
	if err != nil {
		return "", err
	}
	data, err := common.Marshal(categories)
	if err != nil {
		return "", err
	}
	return string(data), nil
}

const maxModelSquareGroupCategoryIconRunes = 128

// parseModelSquareGroupCategoryIcons reads the category name -> Lobe icon key
// object, dropping blank entries. Icons of categories that no longer exist are
// harmless and are filtered out where categories are served.
func parseModelSquareGroupCategoryIcons(value string) (map[string]string, error) {
	icons := map[string]string{}
	if strings.TrimSpace(value) == "" {
		return icons, nil
	}
	var raw map[string]string
	if err := common.UnmarshalJsonStr(value, &raw); err != nil {
		return nil, common.NewMessage("Category icons must be a JSON object of category names to icon keys")
	}
	for category, icon := range raw {
		category = strings.TrimSpace(category)
		icon = strings.TrimSpace(icon)
		if category == "" || icon == "" {
			continue
		}
		if len([]rune(category)) > maxModelSquareGroupCategoryRunes {
			return nil, common.NewMessage("Group category names are limited to {{count}} characters", map[string]any{"count": maxModelSquareGroupCategoryRunes})
		}
		if len([]rune(icon)) > maxModelSquareGroupCategoryIconRunes {
			return nil, common.NewMessage("Category icon keys are limited to {{count}} characters", map[string]any{"count": maxModelSquareGroupCategoryIconRunes})
		}
		icons[category] = icon
	}
	return icons, nil
}

// GetModelSquareGroupCategoryIcons returns the Lobe icon key of each model
// square category that has one.
func GetModelSquareGroupCategoryIcons() map[string]string {
	icons, err := parseModelSquareGroupCategoryIcons(consoleSetting.ModelSquareGroupCategoryIcons)
	if err != nil {
		common.SysLog("failed to parse model square group category icons: " + err.Error())
		return map[string]string{}
	}
	return icons
}

func NormalizeModelSquareGroupCategoryIcons(value string) (string, error) {
	icons, err := parseModelSquareGroupCategoryIcons(value)
	if err != nil {
		return "", err
	}
	data, err := common.Marshal(icons)
	if err != nil {
		return "", err
	}
	return string(data), nil
}

// parseModelSquareGroupCategoryOrder reads the JSON array of group names that
// orders the model square categories, keeping each priced group once.
func parseModelSquareGroupCategoryOrder(value string) ([]string, error) {
	order := []string{}
	if strings.TrimSpace(value) == "" {
		return order, nil
	}
	var raw []string
	if err := common.UnmarshalJsonStr(value, &raw); err != nil {
		return nil, common.NewMessage("Group category order must be a JSON array of group names")
	}
	valid := ratio_setting.GetGroupRatioCopy()
	for _, group := range raw {
		group = strings.TrimSpace(group)
		if _, exists := valid[group]; !exists || slices.Contains(order, group) {
			continue
		}
		order = append(order, group)
	}
	return order, nil
}

// GetModelSquareGroupCategoryOrder returns the groups of categories in the
// order the model square lists them: the saved order first, then groups
// without a saved position by category name and group name, case-insensitively.
func GetModelSquareGroupCategoryOrder(categories map[string]string) []string {
	saved, err := parseModelSquareGroupCategoryOrder(consoleSetting.ModelSquareGroupCategoryOrder)
	if err != nil {
		common.SysLog("failed to parse model square group category order: " + err.Error())
		saved = nil
	}
	order := make([]string, 0, len(categories))
	for _, group := range saved {
		if _, ok := categories[group]; ok {
			order = append(order, group)
		}
	}
	rest := make([]string, 0, len(categories)-len(order))
	for group := range categories {
		if !slices.Contains(order, group) {
			rest = append(rest, group)
		}
	}
	slices.SortFunc(rest, func(a, b string) int {
		return cmp.Or(
			compareFoldedNames(categories[a], categories[b]),
			compareFoldedNames(a, b),
		)
	})
	return append(order, rest...)
}

// compareFoldedNames orders names case-insensitively, the same way the admin
// editor lists categories that have no saved position.
func compareFoldedNames(a, b string) int {
	return cmp.Or(cmp.Compare(strings.ToLower(a), strings.ToLower(b)), cmp.Compare(a, b))
}

func NormalizeModelSquareGroupCategoryOrder(value string) (string, error) {
	order, err := parseModelSquareGroupCategoryOrder(value)
	if err != nil {
		return "", err
	}
	data, err := common.Marshal(order)
	if err != nil {
		return "", err
	}
	return string(data), nil
}

func NormalizeModelSquareVisibleGroups(value string) (string, error) {
	groups, descriptions, err := parseModelSquareVisibleGroups(value)
	if err != nil {
		return "", err
	}
	valid := ratio_setting.GetGroupRatioCopy()
	seen := make(map[string]struct{}, len(groups))
	filtered := make([]string, 0, len(groups))
	for _, group := range groups {
		group = strings.TrimSpace(group)
		if group == "" {
			continue
		}
		if _, exists := valid[group]; !exists {
			continue
		}
		if _, exists := seen[group]; exists {
			continue
		}
		seen[group] = struct{}{}
		filtered = append(filtered, group)
	}
	var data []byte
	if len(descriptions) > 0 {
		filteredDescriptions := make(map[string]string, len(filtered))
		for _, group := range filtered {
			if description, ok := descriptions[group]; ok {
				filteredDescriptions[group] = description
			} else {
				filteredDescriptions[group] = ""
			}
		}
		data, err = common.Marshal(filteredDescriptions)
	} else {
		data, err = common.Marshal(filtered)
	}
	if err != nil {
		return "", err
	}
	return string(data), nil
}
