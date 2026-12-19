package controller

import (
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/service"
	"github.com/QuantumNous/new-api/setting"
	"github.com/QuantumNous/new-api/setting/ratio_setting"

	"github.com/gin-gonic/gin"
)

type userGroupOverrideItem struct {
	Group string   `json:"group"`
	Ratio *float64 `json:"ratio"`
}

// userGroupOverrideGroup describes a group an administrator may grant: the
// ratio the user pays there without an exclusive ratio, and whether their
// user group already allows it.
type userGroupOverrideGroup struct {
	Group     string  `json:"group"`
	Desc      string  `json:"desc"`
	BaseRatio float64 `json:"base_ratio"`
	Usable    bool    `json:"usable"`
}

type userGroupOverridesView struct {
	UserGroup string                   `json:"user_group"`
	Groups    []userGroupOverrideGroup `json:"groups"`
	Items     []userGroupOverrideItem  `json:"items"`
}

func GetUserGroupOverrides(c *gin.Context) {
	user, ok := managedUserFromParam(c)
	if !ok {
		return
	}
	view, err := buildUserGroupOverridesView(user)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	common.ApiSuccess(c, view)
}

func UpdateUserGroupOverrides(c *gin.Context) {
	user, ok := managedUserFromParam(c)
	if !ok {
		return
	}
	var request struct {
		Items []userGroupOverrideItem `json:"items"`
	}
	if err := common.DecodeJson(c.Request.Body, &request); err != nil {
		common.ApiErrorT(c, "Invalid parameters")
		return
	}
	if len(request.Items) > model.MaxUserGroupOverrides {
		common.ApiErrorT(c, "At most {{max}} exclusive groups can be set", map[string]any{"max": model.MaxUserGroupOverrides})
		return
	}
	overrides := make([]model.UserGroupOverride, 0, len(request.Items))
	seen := make(map[string]struct{}, len(request.Items))
	for _, item := range request.Items {
		grantable, err := service.IsGrantableUserGroup(item.Group)
		if err != nil {
			common.ApiError(c, err)
			return
		}
		if !grantable {
			common.ApiErrorT(c, "Group {{group}} cannot be an exclusive group", map[string]any{"group": item.Group})
			return
		}
		if _, duplicate := seen[item.Group]; duplicate {
			common.ApiErrorT(c, "Group {{group}} is listed more than once", map[string]any{"group": item.Group})
			return
		}
		seen[item.Group] = struct{}{}
		if item.Ratio != nil && (math.IsNaN(*item.Ratio) || math.IsInf(*item.Ratio, 0) || *item.Ratio < 0) {
			common.ApiErrorT(c, "The exclusive ratio of group {{group}} must be 0 or more", map[string]any{"group": item.Group})
			return
		}
		overrides = append(overrides, model.UserGroupOverride{Group: item.Group, Ratio: item.Ratio})
	}
	previous, err := model.ReplaceUserGroupOverrides(user.Id, overrides)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	recordManageAuditFor(c, user.Id, "user.group_overrides", map[string]any{
		"username": user.Username,
		"id":       user.Id,
		"before":   describeUserGroupOverrides(previous),
		"after":    describeUserGroupOverrides(overrides),
	})
	view, err := buildUserGroupOverridesView(user)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	common.ApiSuccess(c, view)
}

// managedUserFromParam loads the user named by the :id route parameter when
// the operator may manage that user's role, and answers the request otherwise.
func managedUserFromParam(c *gin.Context) (*model.User, bool) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil || id <= 0 {
		common.ApiErrorT(c, "Invalid parameters")
		return nil, false
	}
	user, err := model.GetUserById(id, false)
	if err != nil {
		common.ApiError(c, err)
		return nil, false
	}
	if !canManageTargetRole(c.GetInt("role"), user.Role) {
		common.ApiErrorT(c, "No permission to access users of same or higher level")
		return nil, false
	}
	return user, true
}

func buildUserGroupOverridesView(user *model.User) (userGroupOverridesView, error) {
	overrides, err := model.GetUserGroupOverrides(user.Id)
	if err != nil {
		return userGroupOverridesView{}, err
	}
	names := make([]string, 0)
	for name := range ratio_setting.GetGroupRatioCopy() {
		grantable, err := service.IsGrantableUserGroup(name)
		if err != nil {
			return userGroupOverridesView{}, err
		}
		if grantable {
			names = append(names, name)
		}
	}
	slices.Sort(names)
	// User ID 0 leaves out exclusive ratios: these are the ratios the user
	// pays through their user group alone.
	baseRatios, err := service.GetUserGroupRatios(0, user.Group, names)
	if err != nil {
		return userGroupOverridesView{}, err
	}
	ordinary := model.OrdinaryUserUsableGroups(user.Group)
	view := userGroupOverridesView{
		UserGroup: user.Group,
		Groups:    make([]userGroupOverrideGroup, 0, len(names)),
		Items:     make([]userGroupOverrideItem, 0, len(overrides)),
	}
	for _, name := range names {
		_, usable := ordinary[name]
		view.Groups = append(view.Groups, userGroupOverrideGroup{
			Group:     name,
			Desc:      setting.GetUsableGroupDescription(name),
			BaseRatio: baseRatios[name],
			Usable:    usable,
		})
	}
	for _, override := range overrides {
		view.Items = append(view.Items, userGroupOverrideItem{Group: override.Group, Ratio: override.Ratio})
	}
	return view, nil
}

// describeUserGroupOverrides renders exclusive groups for the audit log, for
// example "vip ×0.8, private".
func describeUserGroupOverrides(overrides []model.UserGroupOverride) string {
	parts := make([]string, 0, len(overrides))
	for _, override := range overrides {
		if override.Ratio == nil {
			parts = append(parts, override.Group)
			continue
		}
		parts = append(parts, override.Group+" ×"+strconv.FormatFloat(*override.Ratio, 'f', -1, 64))
	}
	return strings.Join(parts, ", ")
}
