package console_setting

import (
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/setting/ratio_setting"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNormalizeGroupAccessRulesFiltersUnknownGroups(t *testing.T) {
	previous := ratio_setting.GetGroupRatioCopy()
	t.Cleanup(func() {
		data, err := common.Marshal(previous)
		require.NoError(t, err)
		require.NoError(t, ratio_setting.UpdateGroupRatioByJSONString(string(data)))
	})
	require.NoError(t, ratio_setting.UpdateGroupRatioByJSONString(`{"free":1,"go":1}`))

	normalized, err := NormalizeGroupAccessRules(`[
		{"group":"missing","conditions":[{"type":"balance","min_quota":10}]},
		{"group":"free","logic":"OR","rules":[
			{"conditions":[{"type":"oauth","providers":[" GitHub ","github"]}]},
			{"logic":"and","conditions":[{"type":"github_days","days":90}]}
		]}
	]`)
	require.NoError(t, err)
	assert.JSONEq(t, `[{"group":"free","logic":"or","rules":[{"logic":"and","conditions":[{"type":"oauth","providers":["github"]}]},{"logic":"and","conditions":[{"type":"github_registration_days","days":90}]}]}]`, normalized)
}

func TestNormalizeGroupAccessRulesRejectsInvalidCondition(t *testing.T) {
	_, err := NormalizeGroupAccessRules(`[{"group":"default","conditions":[{"type":"unknown"}]}]`)
	assert.Error(t, err)
}

func TestNormalizeGroupAccessRulesSupportsSpendCondition(t *testing.T) {
	previous := ratio_setting.GetGroupRatioCopy()
	t.Cleanup(func() {
		data, err := common.Marshal(previous)
		require.NoError(t, err)
		require.NoError(t, ratio_setting.UpdateGroupRatioByJSONString(string(data)))
	})
	require.NoError(t, ratio_setting.UpdateGroupRatioByJSONString(`{"default":1}`))
	normalized, err := NormalizeGroupAccessRules(`[{"group":"default","conditions":[{"type":"spend","min_spend":100}]}]`)
	require.NoError(t, err)
	assert.Contains(t, normalized, `"type":"spend"`)
}

func TestNormalizeModelSquareGroupCategoriesKeepsKnownGroups(t *testing.T) {
	previous := ratio_setting.GetGroupRatioCopy()
	t.Cleanup(func() {
		data, err := common.Marshal(previous)
		require.NoError(t, err)
		require.NoError(t, ratio_setting.UpdateGroupRatioByJSONString(string(data)))
	})
	require.NoError(t, ratio_setting.UpdateGroupRatioByJSONString(`{"claude-max":1,"gpt-plus":2}`))

	normalized, err := NormalizeModelSquareGroupCategories(`{" claude-max ":" Claude ","gpt-plus":"   ","missing":"GPT"}`)
	require.NoError(t, err)
	assert.JSONEq(t, `{"claude-max":"Claude"}`, normalized)

	_, err = NormalizeModelSquareGroupCategories(`["claude-max"]`)
	assert.Error(t, err)
	_, err = NormalizeModelSquareGroupCategories(`{"claude-max":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"}`)
	assert.Error(t, err)
}

func TestNormalizeModelSquareGroupCategoryIconsTrimsAndBoundsEntries(t *testing.T) {
	normalized, err := NormalizeModelSquareGroupCategoryIcons(`{" Claude ":" Claude.Color ","GPT":"  ","  ":"OpenAI"}`)
	require.NoError(t, err)
	assert.JSONEq(t, `{"Claude":"Claude.Color"}`, normalized)

	_, err = NormalizeModelSquareGroupCategoryIcons(`["Claude"]`)
	assert.Error(t, err)
	_, err = NormalizeModelSquareGroupCategoryIcons(`{"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa":"Claude"}`)
	assert.Error(t, err)
}

func TestNormalizeModelSquareGroupCategoryOrderKeepsPricedGroupsOnce(t *testing.T) {
	previous := ratio_setting.GetGroupRatioCopy()
	t.Cleanup(func() {
		data, err := common.Marshal(previous)
		require.NoError(t, err)
		require.NoError(t, ratio_setting.UpdateGroupRatioByJSONString(string(data)))
	})
	require.NoError(t, ratio_setting.UpdateGroupRatioByJSONString(`{"claude-max":1,"gpt-plus":2}`))

	normalized, err := NormalizeModelSquareGroupCategoryOrder(`[" gpt-plus ","missing","claude-max","gpt-plus",""]`)
	require.NoError(t, err)
	assert.Equal(t, `["gpt-plus","claude-max"]`, normalized)

	_, err = NormalizeModelSquareGroupCategoryOrder(`{"claude-max":"Claude"}`)
	assert.Error(t, err)
}

func TestGetModelSquareGroupCategoryOrderPlacesUnsavedGroupsByName(t *testing.T) {
	previousRatios := ratio_setting.GetGroupRatioCopy()
	previousOrder := consoleSetting.ModelSquareGroupCategoryOrder
	t.Cleanup(func() {
		data, err := common.Marshal(previousRatios)
		require.NoError(t, err)
		require.NoError(t, ratio_setting.UpdateGroupRatioByJSONString(string(data)))
		consoleSetting.ModelSquareGroupCategoryOrder = previousOrder
	})
	require.NoError(t, ratio_setting.UpdateGroupRatioByJSONString(`{"vip":1,"default":1,"gpt":1,"gemini":1,"removed":1}`))
	categories := map[string]string{"default": "Zeta", "vip": "Zeta", "gpt": "GPT", "gemini": "Gemini"}

	consoleSetting.ModelSquareGroupCategoryOrder = `["removed","vip"]`
	assert.Equal(t, []string{"vip", "gemini", "gpt", "default"}, GetModelSquareGroupCategoryOrder(categories))

	consoleSetting.ModelSquareGroupCategoryOrder = `not json`
	assert.Equal(t, []string{"gemini", "gpt", "default", "vip"}, GetModelSquareGroupCategoryOrder(categories))
}

func TestNormalizeModelSquareVisibleGroupsPreservesDescriptions(t *testing.T) {
	previous := ratio_setting.GetGroupRatioCopy()
	t.Cleanup(func() {
		data, err := common.Marshal(previous)
		require.NoError(t, err)
		require.NoError(t, ratio_setting.UpdateGroupRatioByJSONString(string(data)))
	})
	require.NoError(t, ratio_setting.UpdateGroupRatioByJSONString(`{"default":1,"hidden":2}`))

	normalized, err := NormalizeModelSquareVisibleGroups(`{"hidden":"line one\nline two","missing":"drop me"}`)
	require.NoError(t, err)
	assert.JSONEq(t, `{"hidden":"line one\nline two"}`, normalized)
}
