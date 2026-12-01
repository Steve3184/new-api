package ratio_setting

import (
	"testing"

	"github.com/QuantumNous/new-api/types"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestGroupModelMaps(t *testing.T) {
	previousDefaultModels := GroupDefaultModel2JSONString()
	t.Cleanup(func() {
		require.NoError(t, UpdateGroupDefaultModelByJSONString(previousDefaultModels))
	})

	require.NoError(t, CheckGroupModelMap(`{"default":"gpt-5.6-sol"}`))
	require.NoError(t, UpdateGroupDefaultModelByJSONString(`{"default":"gpt-5.6-sol"}`))

	assert.Equal(t, "gpt-5.6-sol", GetGroupDefaultModel("default"))
	assert.Empty(t, GetGroupDefaultModel("missing"))
	require.Error(t, CheckGroupModelMap(`{"default":""}`))
}

func TestUpdateGroupDefaultModelIgnoresDeletedGroups(t *testing.T) {
	previousRatios := GroupRatio2JSONString()
	previousDefaultModels := GroupDefaultModel2JSONString()
	t.Cleanup(func() {
		require.NoError(t, UpdateGroupRatioByJSONString(previousRatios))
		require.NoError(t, UpdateGroupDefaultModelByJSONString(previousDefaultModels))
	})

	require.NoError(t, UpdateGroupRatioByJSONString(`{"default":1}`))
	require.NoError(t, UpdateGroupDefaultModelByJSONString(`{"default":"gpt-5.6-sol","deleted":"legacy-model"}`))

	assert.Equal(t, "gpt-5.6-sol", GetGroupDefaultModel("default"))
	assert.Empty(t, GetGroupDefaultModel("deleted"))
}

func TestGetGroupModelRatioPrecedence(t *testing.T) {
	previous := groupRatioSetting.GroupModelRatio
	t.Cleanup(func() { groupRatioSetting.GroupModelRatio = previous })
	groupRatioSetting.GroupModelRatio = types.NewRWMap[string, map[string]float64]()
	groupRatioSetting.GroupModelRatio.AddAll(map[string]map[string]float64{
		"sub": {
			"gpt-4o":        0.2,
			"gpt-*":         0.5,
			"gpt-4*":        0.4,
			"vendor:OpenAI": 0.8,
			"*":             0.9,
		},
		"vendor-only": {"vendor:Anthropic": 0.6},
	})

	for _, tc := range []struct {
		name, group, model, vendor string
		want                       float64
		matched                    bool
	}{
		{"exact name beats prefixes", "sub", "gpt-4o", "OpenAI", 0.2, true},
		{"longest prefix wins", "sub", "gpt-4.1", "OpenAI", 0.4, true},
		{"shorter prefix", "sub", "gpt-3.5", "OpenAI", 0.5, true},
		{"vendor beats catch-all", "sub", "o3", "OpenAI", 0.8, true},
		{"catch-all", "sub", "claude-sonnet", "Anthropic", 0.9, true},
		{"vendor rule", "vendor-only", "claude-sonnet", "Anthropic", 0.6, true},
		{"no match", "vendor-only", "gpt-4o", "OpenAI", 1, false},
		{"group without rules", "default", "gpt-4o", "OpenAI", 1, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ratio, matched := GetGroupModelRatio(tc.group, tc.model, tc.vendor)
			assert.Equal(t, tc.want, ratio)
			assert.Equal(t, tc.matched, matched)
		})
	}
}

func TestCheckGroupModelRatio(t *testing.T) {
	for _, tc := range []struct {
		name, value string
		valid       bool
	}{
		{"valid rules", `{"sub":{"gpt-4o":0.2,"gpt-*":0.5,"vendor:OpenAI":0.8,"*":0,"o3-mini":1.5}}`, true},
		{"empty object", `{}`, true},
		{"not an object", `[1]`, false},
		{"empty group", `{" ":{"*":1}}`, false},
		{"empty rule", `{"sub":{"":1}}`, false},
		{"star not last", `{"sub":{"gpt-*-mini":1}}`, false},
		{"leading star", `{"sub":{"*mini":1}}`, false},
		{"empty vendor", `{"sub":{"vendor:":1}}`, false},
		{"vendor with star", `{"sub":{"vendor:Open*":1}}`, false},
		{"negative ratio", `{"sub":{"*":-0.1}}`, false},
		{"non-numeric ratio", `{"sub":{"*":"1"}}`, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := CheckGroupModelRatio(tc.value)
			if tc.valid {
				assert.NoError(t, err)
			} else {
				assert.Error(t, err)
			}
		})
	}
}
