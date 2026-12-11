package model

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/dto"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/mysql"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

func TestGroupReferenceChannelReusesReferencedGroupsDatabaseMatrix(t *testing.T) {
	for _, dialect := range []string{"sqlite", "mysql", "postgres"} {
		t.Run(dialect, func(t *testing.T) {
			var driver gorm.Dialector
			switch dialect {
			case "sqlite":
				driver = sqlite.Open(filepath.Join(t.TempDir(), "group-reference.db"))
			case "mysql":
				dsn := os.Getenv("TEST_MYSQL_DSN")
				if dsn == "" {
					t.Skip("TEST_MYSQL_DSN is not configured")
				}
				driver = mysql.Open(dsn)
			case "postgres":
				dsn := os.Getenv("TEST_POSTGRES_DSN")
				if dsn == "" {
					t.Skip("TEST_POSTGRES_DSN is not configured")
				}
				driver = postgres.Open(dsn)
			}
			db, err := gorm.Open(driver, &gorm.Config{})
			require.NoError(t, err)
			sqlDB, err := db.DB()
			require.NoError(t, err)
			previousDB, previousType := DB, common.MainDatabaseType()
			originalMemoryCache := common.MemoryCacheEnabled
			DB = db
			common.SetMainDatabaseType(common.DatabaseType(dialect))
			initCol()
			t.Cleanup(func() {
				DB = previousDB
				common.SetMainDatabaseType(previousType)
				initCol()
				common.MemoryCacheEnabled = originalMemoryCache
				InitChannelCache()
				assert.NoError(t, db.Migrator().DropTable(&Ability{}, &Channel{}, &SystemTask{}))
				assert.NoError(t, sqlDB.Close())
			})
			require.NoError(t, db.AutoMigrate(&Channel{}, &Ability{}, &SystemTask{}))
			var version string
			versionQuery := "SELECT version()"
			if dialect == "sqlite" {
				versionQuery = "SELECT sqlite_version()"
			}
			require.NoError(t, db.Raw(versionQuery).Scan(&version).Error)
			t.Logf("Database version: %s", version)

			assertGroupReferenceRouting(t)
		})
	}
}

func assertGroupReferenceRouting(t *testing.T) {
	high, low, top := int64(10), int64(5), int64(20)
	subscriptionMapping := `{"alias":"m1"}`
	subscriptionParams := `{"temperature":0.5}`
	subscriptionHeaders := `{"X-Plan":"subscription"}`
	subscriptionStatusCodes := `{"429":"503"}`
	ownMapping := `{"m1":"m1-upstream"}`
	channels := []Channel{
		{Id: 940001, Type: constant.ChannelTypeOpenAI, Status: common.ChannelStatusEnabled, Name: "default-high", Models: "m1,m2", Group: "default", Priority: &high, ModelMapping: &ownMapping},
		{Id: 940002, Type: constant.ChannelTypeOpenAI, Status: common.ChannelStatusEnabled, Name: "vip-low", Models: "m2,m3", Group: "vip", Priority: &low, OtherSettings: `{"claude_code_only":true}`},
		{Id: 940003, Type: constant.ChannelTypeOpenAI, Status: common.ChannelStatusEnabled, Name: "subscription-own", Models: "m1,m4", Group: "subscription", Priority: &top},
		{Id: 940004, Type: constant.ChannelTypeOpenAI, Status: common.ChannelStatusManuallyDisabled, Name: "default-disabled", Models: "m5", Group: "default"},
		{Id: 940005, Type: constant.ChannelTypeOpenAI, Status: common.ChannelStatusEnabled, Name: "legacy", Models: "m6", Group: "legacy"},
		// An empty model list serves every model of default and vip, plus the
		// alias of its mapping, with its own mappings and overrides.
		{Id: 940006, Type: constant.ChannelTypeGroupReference, Status: common.ChannelStatusEnabled, Name: "subscription-reuse", Group: "subscription",
			ModelMapping: &subscriptionMapping, ParamOverride: &subscriptionParams, HeaderOverride: &subscriptionHeaders, StatusCodeMapping: &subscriptionStatusCodes,
			OtherSettings: `{"reference_groups":["default","vip"]}`},
		// References are not followed: subscription does not reach legacy through vip.
		{Id: 940007, Type: constant.ChannelTypeGroupReference, Status: common.ChannelStatusEnabled, Name: "vip-reuse", Group: "vip", OtherSettings: `{"reference_groups":["legacy"]}`},
		// A model list limits what the reference serves.
		{Id: 940008, Type: constant.ChannelTypeGroupReference, Status: common.ChannelStatusEnabled, Name: "pro-reuse", Models: "m1", Group: "pro", OtherSettings: `{"reference_groups":["default"]}`},
	}
	for i := range channels {
		require.NoError(t, channels[i].Insert())
	}
	var referenceAbilities int64
	require.NoError(t, DB.Model(&Ability{}).Where("channel_id IN ?", []int{940006, 940007, 940008}).Count(&referenceAbilities).Error)
	assert.Zero(t, referenceAbilities)

	// The models a reference serves: every enabled model of its referenced
	// groups plus the routable aliases of its mapping, or only its list.
	served, err := GroupReferenceModels(&channels[5])
	require.NoError(t, err)
	assert.Equal(t, []string{"alias", "m1", "m2", "m3"}, served)
	served, err = GroupReferenceModels(&channels[7])
	require.NoError(t, err)
	assert.Equal(t, []string{"m1"}, served)

	selected := func(group, modelName string, retry int, filters ...dto.ChannelFilter) *Channel {
		channel, err := GetRandomSatisfiedChannel(group, modelName, retry, filters)
		require.NoError(t, err)
		return channel
	}
	name := func(channel *Channel) string {
		if channel == nil {
			return ""
		}
		return channel.Name
	}
	nonClaudeCode := dto.ChannelFilter{Kind: dto.FilterClaudeCodeClient}
	for _, memoryCache := range []bool{false, true} {
		common.MemoryCacheEnabled = memoryCache
		InitChannelCache()
		mode := fmt.Sprintf("memory cache %v", memoryCache)

		// The reference competes with its own priority below subscription-own.
		assert.Equal(t, "subscription-own", name(selected("subscription", "m1", 0)), mode)
		reused := selected("subscription", "m1", 1)
		require.NotNil(t, reused, mode)
		assert.Equal(t, 940001, reused.Id, mode)
		assert.JSONEq(t, `{"alias":"m1","m1":"m1-upstream"}`, reused.GetModelMapping(), mode)
		assert.Equal(t, map[string]any{"temperature": 0.5}, reused.GetParamOverride(), mode)
		assert.Equal(t, map[string]any{"X-Plan": "subscription"}, reused.GetHeaderOverride(), mode)
		assert.JSONEq(t, subscriptionStatusCodes, reused.GetStatusCodeMapping(), mode)
		assert.Equal(t, "default-high", name(selected("subscription", "alias", 0)), mode)
		// Retries past the reference continue through the reused priorities.
		assert.Equal(t, "default-high", name(selected("subscription", "m2", 0)), mode)
		assert.Equal(t, "vip-low", name(selected("subscription", "m2", 1)), mode)
		assert.Equal(t, "vip-low", name(selected("subscription", "m3", 0)), mode)
		assert.Empty(t, name(selected("subscription", "m3", 0, nonClaudeCode)), mode)
		assert.Equal(t, "default-high", name(selected("subscription", "m2", 1, nonClaudeCode)), mode)
		assert.Empty(t, name(selected("subscription", "m5", 0)), mode)
		assert.Empty(t, name(selected("subscription", "m6", 0)), mode)
		assert.Equal(t, "legacy", name(selected("vip", "m6", 0)), mode)
		assert.Empty(t, name(selected("default", "m4", 0)), mode)
		assert.Equal(t, "default-high", name(selected("pro", "m1", 0)), mode)
		assert.Empty(t, name(selected("pro", "m2", 0)), mode)

		served := GetGroupModelChannel("subscription", "m3", 940002)
		require.NotNil(t, served, mode)
		assert.Equal(t, map[string]any{"X-Plan": "subscription"}, served.GetHeaderOverride(), mode)
		assert.Empty(t, GetGroupModelChannel("subscription", "m4", 940003).GetHeaderOverride(), mode)
		assert.Nil(t, GetGroupModelChannel("subscription", "m6", 940005), mode)

		models := GetGroupEnabledModels("subscription")
		slices.Sort(models)
		assert.Equal(t, []string{"alias", "m1", "m2", "m3", "m4"}, models, mode)
		assert.Equal(t, []string{"m1"}, GetGroupEnabledModels("pro"), mode)
		configured, err := IsModelConfiguredForGroups([]string{"subscription"}, "alias")
		require.NoError(t, err)
		assert.True(t, configured, mode)
		configured, err = IsModelConfiguredForGroups([]string{"subscription"}, "m6")
		require.NoError(t, err)
		assert.False(t, configured, mode)

		abilities, err := GetAllEnableAbilityWithChannels()
		require.NoError(t, err)
		assert.True(t, slices.ContainsFunc(abilities, func(ability AbilityWithChannel) bool {
			return ability.Group == "subscription" && ability.Model == "alias" && ability.ChannelId == 940001 && ability.ChannelType == constant.ChannelTypeOpenAI
		}), mode)
	}

	reference := channels[5]
	require.NoError(t, DB.Model(&reference).Update("status", common.ChannelStatusManuallyDisabled).Error)
	for _, memoryCache := range []bool{false, true} {
		common.MemoryCacheEnabled = memoryCache
		InitChannelCache()
		mode := fmt.Sprintf("memory cache %v", memoryCache)
		assert.Equal(t, "subscription-own", name(selected("subscription", "m1", 1)), mode)
		assert.Empty(t, name(selected("subscription", "alias", 0)), mode)
		models := GetGroupEnabledModels("subscription")
		slices.Sort(models)
		assert.Equal(t, []string{"m1", "m4"}, models, mode)
	}
}

func TestGroupReferenceParamOverrideLaysOverChannel(t *testing.T) {
	for _, tc := range []struct {
		name  string
		base  string
		layer string
		want  string
	}{
		{name: "plain keys", base: `{"temperature":1,"top_p":0.9}`, layer: `{"temperature":0.5}`, want: `{"temperature":0.5,"top_p":0.9}`},
		{
			name:  "operations run after the channel's",
			base:  `{"operations":[{"path":"a","mode":"set","value":1}]}`,
			layer: `{"temperature":0.5,"operations":[{"path":"b","mode":"set","value":2}]}`,
			want:  `{"operations":[{"path":"a","mode":"set","value":1},{"path":"temperature","mode":"set","value":0.5},{"path":"b","mode":"set","value":2}]}`,
		},
		{name: "empty layer keeps the channel's", base: `{"top_p":0.9}`, layer: ``, want: `{"top_p":0.9}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			merged := mergeParamOverrides(&tc.base, &tc.layer)
			require.NotNil(t, merged)
			assert.JSONEq(t, tc.want, *merged)
		})
	}
}
