package service

import (
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/setting"
	"github.com/QuantumNous/new-api/setting/console_setting"
	"github.com/QuantumNous/new-api/setting/ratio_setting"
	"github.com/QuantumNous/new-api/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func withOrdinaryGroupSettings(t *testing.T, usable, ratios, rules string, special map[string]map[string]string) {
	t.Helper()
	previousUsable := setting.UserUsableGroups2JSONString()
	previousRatios := ratio_setting.GroupRatio2JSONString()
	console := console_setting.GetConsoleSetting()
	previousRules := console.GroupAccessRules
	groupSettings := ratio_setting.GetGroupRatioSetting()
	previousSpecial := groupSettings.GroupSpecialUsableGroup
	t.Cleanup(func() {
		require.NoError(t, setting.UpdateUserUsableGroupsByJSONString(previousUsable))
		require.NoError(t, ratio_setting.UpdateGroupRatioByJSONString(previousRatios))
		console.GroupAccessRules = previousRules
		groupSettings.GroupSpecialUsableGroup = previousSpecial
	})
	require.NoError(t, setting.UpdateUserUsableGroupsByJSONString(usable))
	require.NoError(t, ratio_setting.UpdateGroupRatioByJSONString(ratios))
	console.GroupAccessRules = rules
	groupSettings.GroupSpecialUsableGroup = types.NewRWMap[string, map[string]string]()
	groupSettings.GroupSpecialUsableGroup.AddAll(special)
}

func TestOrdinaryUsableGroupsConflictingSpecialRulesAreDeterministic(t *testing.T) {
	withOrdinaryGroupSettings(t, `{"default":"Default","vip":"VIP"}`, `{"default":1,"vip":1,"x":1,"self":1}`, `[]`, map[string]map[string]string{
		"self": {"-:x": "", "+:x": "Plus", "x": "Plain", "-:self": "", "-:default": "", "+:default": "Back"},
	})
	for i := 0; i < 50; i++ {
		groups := model.OrdinaryUserUsableGroups("self")
		assert.NotContains(t, groups, "x", "removal wins over conflicting additions")
		assert.NotContains(t, groups, "default")
		assert.Contains(t, groups, "self", "a user's own group stays usable")
		assert.Equal(t, "VIP", groups["vip"])
	}
	assert.Equal(t, GetUserUsableGroups("vip"), model.OrdinaryUserUsableGroups("vip"))
}

func TestOrdinaryGroupAccessCheckUsesTransactionRatiosAndRules(t *testing.T) {
	truncate(t)
	require.NoError(t, model.DB.AutoMigrate(&model.CustomOAuthProvider{}, &model.UserOAuthBinding{}))
	t.Cleanup(func() {
		model.DB.Exec("DELETE FROM user_oauth_bindings")
		model.DB.Exec("DELETE FROM custom_oauth_providers")
	})
	withOrdinaryGroupSettings(t, `{"default":"Default","vip":"VIP","noratio":"N","gated":"G"}`, `{"default":1,"vip":1,"gated":1}`,
		`[{"group":"gated","conditions":[{"type":"oauth","providers":["acme"]}]},{"group":"default","conditions":[{"type":"balance","min_quota":1000000}]}]`, nil)

	user := &model.User{Username: "ga", Password: "x", Group: "default", Quota: 10}
	require.NoError(t, model.DB.Create(user).Error)
	tx := model.DB.Begin()
	defer tx.Rollback()
	check := model.NewOrdinaryGroupAccessCheck(tx)

	ok, err := check(user.Id, user.Group, "vip")
	require.NoError(t, err)
	assert.True(t, ok)
	ok, err = check(user.Id, user.Group, "noratio")
	require.NoError(t, err)
	assert.False(t, ok, "missing group ratio denies")
	ok, err = check(user.Id, user.Group, "unlisted")
	require.NoError(t, err)
	assert.False(t, ok)
	ok, _ = check(user.Id, user.Group, "auto")
	assert.False(t, ok)
	ok, err = check(user.Id, user.Group, "default")
	require.NoError(t, err)
	assert.False(t, ok, "access rules also apply to the user's own group")
	ok, err = check(user.Id, user.Group, "gated")
	require.NoError(t, err)
	assert.False(t, ok)

	provider := &model.CustomOAuthProvider{Name: "Acme", Slug: " ACME ", ClientId: "c", AuthorizationEndpoint: "https://a", TokenEndpoint: "https://a", UserInfoEndpoint: "https://a"}
	require.NoError(t, tx.Create(provider).Error)
	require.NoError(t, tx.Create(&model.UserOAuthBinding{UserId: user.Id, ProviderId: provider.Id, ProviderUserId: "1"}).Error)
	check = model.NewOrdinaryGroupAccessCheck(tx)
	ok, err = check(user.Id, user.Group, "gated")
	require.NoError(t, err)
	assert.True(t, ok, "uncommitted binding is visible through the supplied transaction")

	_, err = check(user.Id+999, user.Group, "gated")
	assert.Error(t, err, "missing user is an error for rule-gated groups")
}

func TestUserGroupOverrideGrantsExclusiveGroupsPastRules(t *testing.T) {
	truncate(t)
	require.NoError(t, model.DB.AutoMigrate(&model.CustomOAuthProvider{}, &model.UserOAuthBinding{}))
	withOrdinaryGroupSettings(t, `{"default":"Default","hidden":"Hidden"}`, `{"default":1,"hidden":1,"private":2,"gated":1,"vip":3}`,
		`[{"group":"gated","conditions":[{"type":"oauth","providers":["acme"]}]}]`,
		map[string]map[string]string{"default": {"-:hidden": ""}})
	plan := &model.SubscriptionPlan{Title: "VIP", TotalAmount: 100}
	require.NoError(t, common.UnmarshalJsonStr(`{"subscription_group":"vip"}`, plan))
	require.NoError(t, model.DB.Create(plan).Error)
	model.InvalidateSubscriptionPlanCache(plan.Id)

	granted := &model.User{Username: "granted", Password: "x", Group: "default", AffCode: "granted"}
	other := &model.User{Username: "other", Password: "x", Group: "default", AffCode: "other"}
	require.NoError(t, model.DB.Create(granted).Error)
	require.NoError(t, model.DB.Create(other).Error)
	_, err := model.ReplaceUserGroupOverrides(granted.Id, []model.UserGroupOverride{
		{Group: "private"}, {Group: "gated"}, {Group: "hidden"}, {Group: "retired"}, {Group: "auto"}, {Group: "vip"},
	})
	require.NoError(t, err)

	groups := GetUserUsableGroupsForUser(granted.Id, granted.Group)
	assert.Contains(t, groups, "private", "a grant adds a group the user group does not allow")
	assert.Contains(t, groups, "gated", "a grant bypasses the access rules")
	assert.Contains(t, groups, "hidden", "a grant bypasses a special -: removal")
	assert.Contains(t, groups, "default")
	assert.NotContains(t, groups, "retired", "a group missing from the ratio table is not granted")
	assert.NotContains(t, groups, "auto")
	assert.NotContains(t, groups, "vip", "a subscription group stays tied to its plan")
	assert.True(t, ResolveUserGroupAccessForUser(granted.Id, granted.Group).Allows("private"))

	others := GetUserUsableGroupsForUser(other.Id, other.Group)
	assert.NotContains(t, others, "private")
	assert.NotContains(t, others, "gated")
	assert.NotContains(t, others, "hidden")

	for group, want := range map[string]bool{"private": true, "hidden": true, "retired": false, "auto": false, "vip": false, "": false} {
		grantable, err := IsGrantableUserGroup(group)
		require.NoError(t, err)
		assert.Equal(t, want, grantable, group)
	}
}

func TestUserGroupRatioPrefersExclusiveRatio(t *testing.T) {
	truncate(t)
	withOrdinaryGroupSettings(t, `{"default":"Default"}`, `{"default":1,"private":2,"vip":3}`, `[]`, nil)
	previousSpecial := ratio_setting.GroupGroupRatio2JSONString()
	groupSettings := ratio_setting.GetGroupRatioSetting()
	previousGroupModelRatios := groupSettings.GroupModelRatio
	t.Cleanup(func() {
		require.NoError(t, ratio_setting.UpdateGroupGroupRatioByJSONString(previousSpecial))
		groupSettings.GroupModelRatio = previousGroupModelRatios
	})
	require.NoError(t, ratio_setting.UpdateGroupGroupRatioByJSONString(`{"default":{"private":1.5}}`))
	groupSettings.GroupModelRatio = types.NewRWMap[string, map[string]float64]()
	groupSettings.GroupModelRatio.Set("private", map[string]float64{"gpt-*": 0.5})
	plan := &model.SubscriptionPlan{Title: "VIP", TotalAmount: 100}
	require.NoError(t, common.UnmarshalJsonStr(`{"subscription_group":"vip"}`, plan))
	require.NoError(t, model.DB.Create(plan).Error)
	model.InvalidateSubscriptionPlanCache(plan.Id)

	exclusive := &model.User{Username: "exclusive", Password: "x", Group: "default", AffCode: "exclusive"}
	grantOnly := &model.User{Username: "grant-only", Password: "x", Group: "default", AffCode: "grant-only"}
	plain := &model.User{Username: "plain", Password: "x", Group: "default", AffCode: "plain"}
	for _, user := range []*model.User{exclusive, grantOnly, plain} {
		require.NoError(t, model.DB.Create(user).Error)
	}
	_, err := model.ReplaceUserGroupOverrides(exclusive.Id, []model.UserGroupOverride{
		{Group: "private", Ratio: common.GetPointer(0.4)},
		{Group: "default", Ratio: common.GetPointer(0.0)},
		{Group: "vip", Ratio: common.GetPointer(0.1)},
	})
	require.NoError(t, err)
	_, err = model.ReplaceUserGroupOverrides(grantOnly.Id, []model.UserGroupOverride{{Group: "private"}})
	require.NoError(t, err)

	tests := []struct {
		name   string
		userID int
		group  string
		model  string
		want   types.GroupRatioInfo
	}{
		{"exclusive ratio replaces the special ratio", exclusive.Id, "private", "claude-sonnet", types.GroupRatioInfo{GroupRatio: 0.4, GroupSpecialRatio: 0.4, HasSpecialRatio: true}},
		{"group model rule multiplies the exclusive ratio", exclusive.Id, "private", "gpt-4o", types.GroupRatioInfo{GroupRatio: 0.2, GroupSpecialRatio: 0.2, HasSpecialRatio: true, GroupModelRatio: 0.5, HasGroupModelRatio: true}},
		{"exclusive ratio 0 bills nothing", exclusive.Id, "default", "claude-sonnet", types.GroupRatioInfo{GroupRatio: 0, GroupSpecialRatio: 0, HasSpecialRatio: true}},
		{"subscription group ignores an exclusive ratio", exclusive.Id, "vip", "claude-sonnet", types.GroupRatioInfo{GroupRatio: 1, GroupSpecialRatio: -1}},
		{"grant without ratio keeps the special ratio", grantOnly.Id, "private", "claude-sonnet", types.GroupRatioInfo{GroupRatio: 1.5, GroupSpecialRatio: 1.5, HasSpecialRatio: true}},
		{"other users keep the special ratio", plain.Id, "private", "claude-sonnet", types.GroupRatioInfo{GroupRatio: 1.5, GroupSpecialRatio: 1.5, HasSpecialRatio: true}},
		{"other users keep the group ratio", plain.Id, "default", "claude-sonnet", types.GroupRatioInfo{GroupRatio: 1, GroupSpecialRatio: -1}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			info, err := GetUserGroupModelRatio(tt.userID, "default", tt.group, tt.model, tt.model)
			require.NoError(t, err)
			assert.Equal(t, tt.want, info)
		})
	}

	ratios, err := GetUserGroupRatios(exclusive.Id, "default", []string{"private", "default", "vip"})
	require.NoError(t, err)
	assert.Equal(t, map[string]float64{"private": 0.4, "default": 0, "vip": 1}, ratios)
	guest, err := GetUserGroupRatios(0, "", []string{"private", "default"})
	require.NoError(t, err)
	assert.Equal(t, map[string]float64{"private": 2, "default": 1}, guest)

	previousModelRatios := ratio_setting.ModelRatio2JSONString()
	t.Cleanup(func() { require.NoError(t, ratio_setting.UpdateModelRatioByJSONString(previousModelRatios)) })
	require.NoError(t, ratio_setting.UpdateModelRatioByJSONString(`{"task-model":1}`))
	task := &model.Task{UserId: plain.Id, Group: "private", Properties: model.Properties{OriginModelName: "task-model"}}
	_, groupRatio, err := taskTokenRatios(task)
	require.NoError(t, err)
	assert.Equal(t, 1.5, groupRatio, "a task re-priced from tokens keys the special ratio on the user's own group")
	task.UserId = exclusive.Id
	_, groupRatio, err = taskTokenRatios(task)
	require.NoError(t, err)
	assert.Equal(t, 0.4, groupRatio)
}
