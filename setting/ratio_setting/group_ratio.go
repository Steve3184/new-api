package ratio_setting

import (
	"encoding/json"
	"errors"
	"math"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/setting/config"
	"github.com/QuantumNous/new-api/types"
)

var defaultGroupRatio = map[string]float64{
	"default": 1,
	"vip":     1,
	"svip":    1,
}

var groupRatioMap = types.NewRWMap[string, float64]()

var defaultGroupGroupRatio = map[string]map[string]float64{
	"vip": {
		"edit_this": 0.9,
	},
}

var groupGroupRatioMap = types.NewRWMap[string, map[string]float64]()

var defaultGroupSpecialUsableGroup = map[string]map[string]string{}

// GroupModelRatioVendorPrefix marks a group model ratio rule that matches the
// vendor of the model metadata instead of the model name.
const GroupModelRatioVendorPrefix = "vendor:"

type GroupRatioSetting struct {
	GroupRatio              *types.RWMap[string, float64]            `json:"group_ratio"`
	GroupGroupRatio         *types.RWMap[string, map[string]float64] `json:"group_group_ratio"`
	GroupSpecialUsableGroup *types.RWMap[string, map[string]string]  `json:"group_special_usable_group"`
	// GroupModelRatio maps group -> rule -> ratio. A rule is an exact model
	// name, a "prefix*" model name prefix ("*" alone is the catch-all), or
	// "vendor:<name>". The ratio multiplies the group ratio of that group.
	GroupModelRatio *types.RWMap[string, map[string]float64] `json:"group_model_ratio"`
}

var groupRatioSetting GroupRatioSetting

func init() {
	groupSpecialUsableGroup := types.NewRWMap[string, map[string]string]()
	groupSpecialUsableGroup.AddAll(defaultGroupSpecialUsableGroup)

	groupRatioMap.AddAll(defaultGroupRatio)
	groupGroupRatioMap.AddAll(defaultGroupGroupRatio)

	groupRatioSetting = GroupRatioSetting{
		GroupSpecialUsableGroup: groupSpecialUsableGroup,
		GroupRatio:              groupRatioMap,
		GroupGroupRatio:         groupGroupRatioMap,
		GroupModelRatio:         types.NewRWMap[string, map[string]float64](),
	}

	config.GlobalConfig.Register("group_ratio_setting", &groupRatioSetting)
}

func GetGroupRatioSetting() *GroupRatioSetting {
	if groupRatioSetting.GroupSpecialUsableGroup == nil {
		groupRatioSetting.GroupSpecialUsableGroup = types.NewRWMap[string, map[string]string]()
		groupRatioSetting.GroupSpecialUsableGroup.AddAll(defaultGroupSpecialUsableGroup)
	}
	return &groupRatioSetting
}

func GetGroupRatioCopy() map[string]float64 {
	return groupRatioMap.ReadAll()
}

func ContainsGroupRatio(name string) bool {
	_, ok := groupRatioMap.Get(name)
	return ok
}

func GroupRatio2JSONString() string {
	return groupRatioMap.MarshalJSONString()
}

func UpdateGroupRatioByJSONString(jsonStr string) error {
	return types.LoadFromJsonString(groupRatioMap, jsonStr)
}

func GetGroupRatio(name string) float64 {
	ratio, ok := groupRatioMap.Get(name)
	if !ok {
		common.SysLog(common.LogText("group ratio not found: %s", name))
		return 1
	}
	return ratio
}

func GetGroupGroupRatio(userGroup, usingGroup string) (float64, bool) {
	gp, ok := groupGroupRatioMap.Get(userGroup)
	if !ok {
		return -1, false
	}
	ratio, ok := gp[usingGroup]
	if !ok {
		return -1, false
	}
	return ratio, true
}

func GroupGroupRatio2JSONString() string {
	return groupGroupRatioMap.MarshalJSONString()
}

func UpdateGroupGroupRatioByJSONString(jsonStr string) error {
	return types.LoadFromJsonString(groupGroupRatioMap, jsonStr)
}

func CheckGroupRatio(jsonStr string) error {
	checkGroupRatio := make(map[string]float64)
	err := json.Unmarshal([]byte(jsonStr), &checkGroupRatio)
	if err != nil {
		return err
	}
	for name, ratio := range checkGroupRatio {
		if ratio < 0 {
			return errors.New("group ratio must be not less than 0: " + name)
		}
	}
	return nil
}

func groupModelRatioRules(group string) map[string]float64 {
	rulesByGroup := groupRatioSetting.GroupModelRatio
	if rulesByGroup == nil {
		return nil
	}
	rules, _ := rulesByGroup.Get(group)
	return rules
}

// HasGroupModelRatio reports whether the group has any model ratio rule, so
// callers can skip resolving the model vendor for groups without rules.
func HasGroupModelRatio(group string) bool {
	return len(groupModelRatioRules(group)) > 0
}

// GetGroupModelRatio returns the ratio of the group's rule that matches the
// model. Precedence: exact model name, then the longest "prefix*" rule, then
// "vendor:<vendorName>", then the bare "*" catch-all. Without a match the
// ratio is 1 and ok is false.
func GetGroupModelRatio(group, modelName, vendorName string) (float64, bool) {
	rules := groupModelRatioRules(group)
	if len(rules) == 0 {
		return 1, false
	}
	if !strings.HasPrefix(modelName, GroupModelRatioVendorPrefix) {
		if ratio, ok := rules[modelName]; ok && !strings.HasSuffix(modelName, "*") {
			return ratio, true
		}
	}
	bestPrefixLen := -1
	var prefixRatio float64
	for rule, ratio := range rules {
		prefix, isPrefix := strings.CutSuffix(rule, "*")
		if !isPrefix || prefix == "" || strings.HasPrefix(rule, GroupModelRatioVendorPrefix) {
			continue
		}
		if len(prefix) > bestPrefixLen && strings.HasPrefix(modelName, prefix) {
			bestPrefixLen = len(prefix)
			prefixRatio = ratio
		}
	}
	if bestPrefixLen >= 0 {
		return prefixRatio, true
	}
	if vendorName != "" {
		if ratio, ok := rules[GroupModelRatioVendorPrefix+vendorName]; ok {
			return ratio, true
		}
	}
	if ratio, ok := rules["*"]; ok {
		return ratio, true
	}
	return 1, false
}

// CheckGroupModelRatio validates the group_ratio_setting.group_model_ratio
// option before it is saved.
func CheckGroupModelRatio(jsonStr string) error {
	var rulesByGroup map[string]map[string]float64
	if err := common.UnmarshalJsonStr(jsonStr, &rulesByGroup); err != nil {
		return common.NewMessage("Group model ratios must be a JSON object mapping groups to rule ratios")
	}
	for group, rules := range rulesByGroup {
		if strings.TrimSpace(group) == "" {
			return common.NewMessage("Group model ratio group name must not be empty")
		}
		for rule, ratio := range rules {
			params := map[string]any{"group": group, "rule": rule}
			if strings.TrimSpace(rule) == "" {
				return common.NewMessage("Group model ratio rule in group {{group}} must not be empty", params)
			}
			if vendor, ok := strings.CutPrefix(rule, GroupModelRatioVendorPrefix); ok {
				if strings.TrimSpace(vendor) == "" {
					return common.NewMessage("Group model ratio rule {{rule}} in group {{group}} needs a vendor name", params)
				}
				if strings.Contains(vendor, "*") {
					return common.NewMessage("Group model ratio vendor rule {{rule}} in group {{group}} must not contain *", params)
				}
			} else if index := strings.Index(rule, "*"); index >= 0 && index != len(rule)-1 {
				return common.NewMessage("Group model ratio rule {{rule}} in group {{group}} may only use * as the last character", params)
			}
			if math.IsNaN(ratio) || math.IsInf(ratio, 0) || ratio < 0 {
				return common.NewMessage("Group model ratio for rule {{rule}} in group {{group}} must be a finite number not less than 0", params)
			}
		}
	}
	return nil
}
