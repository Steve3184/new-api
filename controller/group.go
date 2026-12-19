package controller

import (
	"net/http"
	"slices"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/service"
	"github.com/QuantumNous/new-api/setting"
	"github.com/QuantumNous/new-api/setting/ratio_setting"

	"github.com/gin-gonic/gin"
)

func GetGroups(c *gin.Context) {
	groupNames := make([]string, 0)
	for groupName := range ratio_setting.GetGroupRatioCopy() {
		groupNames = append(groupNames, groupName)
	}
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "",
		"data":    groupNames,
	})
}

func GetUserGroups(c *gin.Context) {
	usableGroups := make(map[string]map[string]interface{})
	userGroup := ""
	userId := c.GetInt("id")
	// /api/user/groups is public, so anonymous requests have no user id and use the public groups
	if userId > 0 {
		userGroup, _ = model.GetUserGroup(userId, false)
	}
	userUsableGroups, subscriptionGroups, err := service.GetUserGroupAccessSnapshot(userId, userGroup)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	groupNames := make([]string, 0, len(userUsableGroups))
	for groupName := range userUsableGroups {
		if ratio_setting.ContainsGroupRatio(groupName) {
			groupNames = append(groupNames, groupName)
		}
	}
	ratios, err := service.GetUserGroupRatios(userId, userGroup, groupNames)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	for _, groupName := range groupNames {
		_, subscription := slices.BinarySearch(subscriptionGroups, groupName)
		usableGroups[groupName] = map[string]interface{}{
			"ratio":         ratios[groupName],
			"desc":          userUsableGroups[groupName],
			"default_model": ratio_setting.GetGroupDefaultModel(groupName),
			"subscription":  subscription,
		}
	}
	if len(service.GetUserAutoGroupForUser(userId, userGroup)) > 0 {
		autoDescription := strings.TrimSpace(setting.AutoGroupDescription)
		if autoDescription == "" {
			autoDescription = setting.GetUsableGroupDescription("auto")
		}
		usableGroups["auto"] = map[string]any{
			"ratio":         "auto",
			"desc":          autoDescription,
			"default_model": ratio_setting.GetGroupDefaultModel("auto"),
		}
	}
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "",
		"data":    usableGroups,
	})
}
