package model

import (
	"bytes"
	"encoding/csv"
	"os"
	"testing"

	"github.com/QuantumNous/new-api/common"

	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/mysql"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/schema"
)

// TestFormatUserLogsStripsQuotaSaturation verifies the admin-only quota
// saturation marker (nested under other.admin_info) is removed for non-admin
// log views, since formatUserLogs strips the whole admin_info object.
func TestFormatUserLogsStripsQuotaSaturation(t *testing.T) {
	other := common.MapToJsonStr(map[string]any{
		"model_price": 0.004,
		"admin_info": map[string]any{
			"quota_saturation": map[string]any{
				"op":      "QuotaFromDecimal",
				"kind":    "overflow",
				"clamped": common.MaxQuota,
			},
		},
	})
	logs := []*Log{{Other: other}}

	formatUserLogs(logs, 0)

	parsed, err := common.StrToMap(logs[0].Other)
	require.NoError(t, err)
	_, hasAdminInfo := parsed["admin_info"]
	require.False(t, hasAdminInfo, "admin_info (and nested quota_saturation) must be stripped for non-admin views")
	// Non-admin billing fields remain visible.
	require.Contains(t, parsed, "model_price")
}

func TestUserConsumeLogHidesStoredStreamConnectionErrors(t *testing.T) {
	logs := []*Log{{Type: LogTypeConsume, Other: `{"stream_status":{"status":"error","end_reason":"scanner_error","end_error":"read tcp backend.test:8080: i/o timeout","errors":["dial tcp backend.test:8080: i/o timeout","Overloaded"]}}`}}
	formatUserLogs(logs, 0)
	assert.JSONEq(t, `{"stream_status":{"status":"error","end_reason":"scanner_error","end_error":"Network connection failed or server not responding","errors":["Network connection failed or server not responding","Overloaded"]}}`, logs[0].Other)
}

func TestTaskPluginLogVisibilityIsRoleSeparated(t *testing.T) {
	other := common.MapToJsonStr(map[string]any{
		"model_price": 1.25,
		"admin_info": map[string]any{
			"task_plugin": map[string]any{
				"key":     "document-parser",
				"name":    "Document Parser",
				"version": "1.2.3",
			},
		},
		"root_info": map[string]any{
			"upstream_task_id": "upstream-private",
			"task_plugin": map[string]any{
				"generation": 42,
			},
		},
	})

	t.Run("user", func(t *testing.T) {
		logs := []*Log{{Other: other}}
		formatUserLogs(logs, 0)

		parsed, err := common.StrToMap(logs[0].Other)
		require.NoError(t, err)
		assert.NotContains(t, parsed, "admin_info")
		assert.NotContains(t, parsed, "root_info")
		assert.Equal(t, 1.25, parsed["model_price"])
	})

	t.Run("admin", func(t *testing.T) {
		logs := []*Log{{Other: other}}
		FormatAdminLogs(logs)

		parsed, err := common.StrToMap(logs[0].Other)
		require.NoError(t, err)
		assert.Contains(t, parsed, "admin_info")
		assert.NotContains(t, parsed, "root_info")
	})

	t.Run("root", func(t *testing.T) {
		logs := []*Log{{Other: other}}
		FormatRootLogs(logs)

		parsed, err := common.StrToMap(logs[0].Other)
		require.NoError(t, err)
		assert.Contains(t, parsed, "admin_info")
		assert.Contains(t, parsed, "root_info")
	})
}

func TestPrivilegedLogViewsRestoreOriginalRewrittenError(t *testing.T) {
	other := common.MapToJsonStr(map[string]any{
		"status_code": 503,
		"admin_info": map[string]any{
			"original_error":       "status_code=502, upstream failed",
			"original_status_code": 502,
		},
	})

	adminLogs := []*Log{{Type: LogTypeError, Content: "status_code=503, rewritten", Other: other}}
	FormatAdminLogs(adminLogs)
	assert.Equal(t, "status_code=502, upstream failed", adminLogs[0].Content)
	adminOther, err := common.StrToMap(adminLogs[0].Other)
	require.NoError(t, err)
	assert.Equal(t, float64(502), adminOther["status_code"])

	rootLogs := []*Log{{Type: LogTypeError, Content: "status_code=503, rewritten", Other: other}}
	FormatRootLogs(rootLogs)
	assert.Equal(t, "status_code=502, upstream failed", rootLogs[0].Content)

	userLogs := []*Log{{Type: LogTypeError, Content: "status_code=503, rewritten", Other: other}}
	formatUserLogs(userLogs, 0)
	assert.Equal(t, "status_code=503, rewritten", userLogs[0].Content)
}

func TestLegacyLogOtherVisibilityIsRoleSeparated(t *testing.T) {
	other := common.MapToJsonStr(map[string]any{
		"request_path":  "/v1/chat/completions",
		"channel_id":    202,
		"channel_name":  "legacy-secret-channel",
		"channel_type":  1,
		"reject_reason": "legacy-policy-rejection",
		"admin_info": map[string]any{
			"existing_admin_field": "preserved",
		},
		"root_info": map[string]any{
			"upstream_request_id": "upstream-private",
		},
		"audit_info": map[string]any{
			"method": "POST",
		},
	})

	t.Run("user", func(t *testing.T) {
		logs := []*Log{{
			Id:          99,
			ChannelId:   77,
			ChannelName: "resolved-secret-channel",
			Other:       other,
		}}

		formatUserLogs(logs, 10)

		assert.Equal(t, 11, logs[0].Id)
		assert.Equal(t, 77, logs[0].ChannelId)
		assert.Empty(t, logs[0].ChannelName)
		parsed, err := common.StrToMap(logs[0].Other)
		require.NoError(t, err)
		assert.Equal(t, "/v1/chat/completions", parsed["request_path"])
		for _, key := range []string{
			"channel_id",
			"channel_name",
			"channel_type",
			"reject_reason",
			"admin_info",
			"root_info",
			"audit_info",
		} {
			assert.NotContains(t, parsed, key)
		}
	})

	t.Run("admin", func(t *testing.T) {
		logs := []*Log{{Other: other}}

		FormatAdminLogs(logs)

		parsed, err := common.StrToMap(logs[0].Other)
		require.NoError(t, err)
		assert.Equal(t, "legacy-secret-channel", parsed["channel_name"])
		assert.NotContains(t, parsed, "reject_reason")
		assert.NotContains(t, parsed, "root_info")
		assert.Contains(t, parsed, "audit_info")
		adminInfo, ok := parsed["admin_info"].(map[string]any)
		require.True(t, ok)
		assert.Equal(t, "preserved", adminInfo["existing_admin_field"])
		assert.Equal(t, "legacy-policy-rejection", adminInfo["reject_reason"])
	})

	t.Run("root", func(t *testing.T) {
		logs := []*Log{{Other: other}}

		FormatRootLogs(logs)

		parsed, err := common.StrToMap(logs[0].Other)
		require.NoError(t, err)
		assert.Equal(t, "legacy-secret-channel", parsed["channel_name"])
		assert.NotContains(t, parsed, "reject_reason")
		assert.Contains(t, parsed, "root_info")
		assert.Contains(t, parsed, "audit_info")
		adminInfo, ok := parsed["admin_info"].(map[string]any)
		require.True(t, ok)
		assert.Equal(t, "preserved", adminInfo["existing_admin_field"])
		assert.Equal(t, "legacy-policy-rejection", adminInfo["reject_reason"])
	})
}

func TestLegacyRejectReasonDoesNotOverrideScopedValue(t *testing.T) {
	other := common.MapToJsonStr(map[string]any{
		"reject_reason": "legacy-value",
		"admin_info": map[string]any{
			"reject_reason": "scoped-value",
		},
	})
	logs := []*Log{{Other: other}}

	FormatRootLogs(logs)

	parsed, err := common.StrToMap(logs[0].Other)
	require.NoError(t, err)
	assert.NotContains(t, parsed, "reject_reason")
	adminInfo, ok := parsed["admin_info"].(map[string]any)
	require.True(t, ok)
	assert.Equal(t, "scoped-value", adminInfo["reject_reason"])
}

func TestUserLogOtherVisibilityRedactsNestedSensitiveFields(t *testing.T) {
	other := common.MapToJsonStr(map[string]any{
		"public": map[string]any{
			"channel_id":          12,
			"upstream_request_id": "upstream-secret",
			"keep":                "value",
		},
		"items": []any{
			map[string]any{
				"channel":          "provider-secret",
				"upstream_task_id": "task-secret",
				"keep":             true,
			},
		},
	})
	logs := []*Log{{Other: other}}

	formatUserLogs(logs, 0)

	var parsed map[string]any
	require.NoError(t, common.UnmarshalJsonStr(logs[0].Other, &parsed))
	public, ok := parsed["public"].(map[string]any)
	require.True(t, ok)
	assert.NotContains(t, public, "channel_id")
	assert.NotContains(t, public, "upstream_request_id")
	assert.Equal(t, "value", public["keep"])
	items, ok := parsed["items"].([]any)
	require.True(t, ok)
	item, ok := items[0].(map[string]any)
	require.True(t, ok)
	assert.NotContains(t, item, "channel")
	assert.NotContains(t, item, "upstream_task_id")
	assert.Equal(t, true, item["keep"])
}

func TestUserExportJSONRedactsSensitiveNestedFields(t *testing.T) {
	redacted := sanitizeUserExportJSON([]byte(`{
		"channelID": 12,
		"upstreamRequestID": "upstream-secret",
		"keep": "value",
		"items": [{"channel-name": "provider-secret", "keep": true}]
	}`))

	var parsed map[string]any
	require.NoError(t, common.UnmarshalJsonStr(redacted, &parsed))
	assert.NotContains(t, parsed, "channelID")
	assert.NotContains(t, parsed, "upstreamRequestID")
	assert.Equal(t, "value", parsed["keep"])
	items, ok := parsed["items"].([]any)
	require.True(t, ok)
	item, ok := items[0].(map[string]any)
	require.True(t, ok)
	assert.NotContains(t, item, "channel-name")
	assert.Equal(t, true, item["keep"])
}

func TestUserExportJSONOmitsInvalidHistoricalPayload(t *testing.T) {
	assert.Empty(t, sanitizeUserExportJSON([]byte("provider response with upstream_request_id")))
}

func TestLegacyRejectReasonHandlesNullAdminInfo(t *testing.T) {
	logs := []*Log{{Other: `{"reject_reason":"legacy-value","admin_info":null}`}}

	FormatAdminLogs(logs)

	parsed, err := common.StrToMap(logs[0].Other)
	require.NoError(t, err)
	assert.NotContains(t, parsed, "reject_reason")
	adminInfo, ok := parsed["admin_info"].(map[string]any)
	require.True(t, ok)
	assert.Equal(t, "legacy-value", adminInfo["reject_reason"])
}

func TestUserCSVExportsOmitProviderIdentifiers(t *testing.T) {
	require.NoError(t, DB.AutoMigrate(&Log{}, &Task{}, &Midjourney{}, &AuditLog{}))
	const userID = 70101

	logEntry := &Log{
		UserId:            userID,
		CreatedAt:         1,
		Type:              LogTypeConsume,
		ModelName:         "csv-model",
		ChannelId:         17,
		UpstreamRequestId: "upstream-request-secret",
		Other: common.MapToJsonStr(map[string]any{
			"channel_id":          17,
			"upstream_request_id": "upstream-request-secret",
			"keep":                "log-value",
		}),
	}
	errorLogEntry := &Log{
		UserId:    userID,
		CreatedAt: 2,
		Type:      LogTypeError,
		Content:   "status_code=503, rewritten",
		Other: common.MapToJsonStr(map[string]any{
			"status_code": 503,
			"admin_info": map[string]any{
				"original_error":       "status_code=502, upstream failed",
				"original_status_code": 502,
			},
		}),
	}
	taskEntry := &Task{
		TaskID:    "task_csv_public",
		UserId:    userID,
		CreatedAt: 1,
		UpdatedAt: 1,
		Data:      []byte(`{"channel_id":17,"upstream_task_id":"upstream-task-secret","keep":"task-value"}`),
		PrivateData: TaskPrivateData{
			UpstreamTaskID: "upstream-task-secret",
			NodeName:       "private-node",
		},
	}
	midjourneyEntry := &Midjourney{
		UserId:     userID,
		SubmitTime: 1,
		ChannelId:  17,
		Properties: `{"channel_id":17,"upstream_request_id":"upstream-request-secret","keep":"drawing-value"}`,
	}
	auditEntry := &AuditLog{
		EventId:   "csv-audit-event",
		UserId:    userID,
		ActorRole: 1,
		CreatedAt: 1,
		RequestId: "local-request-id",
		Other: AuditOther{Op: &AuditOperation{Params: AuditFields{
			"channel_id": 17,
			"keep":       "audit-value",
		}}},
	}
	require.NoError(t, DB.Create(logEntry).Error)
	require.NoError(t, DB.Create(errorLogEntry).Error)
	require.NoError(t, DB.Create(taskEntry).Error)
	require.NoError(t, DB.Create(midjourneyEntry).Error)
	require.NoError(t, LOG_DB.Create(auditEntry).Error)
	t.Cleanup(func() {
		DB.Delete(&Log{}, logEntry.Id)
		DB.Delete(&Log{}, errorLogEntry.Id)
		DB.Delete(&Task{}, taskEntry.ID)
		DB.Delete(&Midjourney{}, midjourneyEntry.Id)
		LOG_DB.Delete(&AuditLog{}, auditEntry.Id)
	})

	readCSV := func(write func(*bytes.Buffer) error) []string {
		var buffer bytes.Buffer
		require.NoError(t, write(&buffer))
		records, err := csv.NewReader(&buffer).ReadAll()
		require.NoError(t, err)
		require.NotEmpty(t, records)
		return records[0]
	}

	logHeader := readCSV(func(buffer *bytes.Buffer) error {
		return WriteLogsCSV(buffer, userID, 0, 0, 0, "", "", "", 0, "", "", "", 0, true, "")
	})
	assert.NotContains(t, logHeader, "channel_id")
	assert.NotContains(t, logHeader, "upstream_request_id")
	var logCSV bytes.Buffer
	require.NoError(t, WriteLogsCSV(&logCSV, userID, 0, 0, 0, "", "", "", 0, "", "", "", 0, true, ""))
	assert.NotContains(t, logCSV.String(), "upstream-request-secret")
	assert.Contains(t, logCSV.String(), "status_code=503, rewritten")
	assert.NotContains(t, logCSV.String(), "status_code=502, upstream failed")

	var adminLogCSV bytes.Buffer
	require.NoError(t, WriteLogsCSV(&adminLogCSV, 0, 0, 0, 0, "", "", "", 0, "", "", "", common.RoleAdminUser, false, ""))
	assert.Contains(t, adminLogCSV.String(), "status_code=502, upstream failed")
	assert.NotContains(t, adminLogCSV.String(), "status_code=503, rewritten")

	taskHeader := readCSV(func(buffer *bytes.Buffer) error {
		return WriteTaskCSV(buffer, userID, SyncTaskQueryParams{}, 0, true)
	})
	assert.NotContains(t, taskHeader, "channel_id")
	assert.NotContains(t, taskHeader, "upstream_task_id")
	assert.NotContains(t, taskHeader, "node_name")
	var taskCSV bytes.Buffer
	require.NoError(t, WriteTaskCSV(&taskCSV, userID, SyncTaskQueryParams{}, 0, true))
	assert.Contains(t, taskCSV.String(), "task_csv_public")
	assert.NotContains(t, taskCSV.String(), "upstream-task-secret")

	midjourneyHeader := readCSV(func(buffer *bytes.Buffer) error {
		return WriteMidjourneyCSV(buffer, userID, TaskQueryParams{})
	})
	assert.NotContains(t, midjourneyHeader, "channel_id")
	var midjourneyCSV bytes.Buffer
	require.NoError(t, WriteMidjourneyCSV(&midjourneyCSV, userID, TaskQueryParams{}))
	assert.NotContains(t, midjourneyCSV.String(), "upstream-request-secret")

	var auditCSV bytes.Buffer
	require.NoError(t, WriteAuditLogsCSV(&auditCSV, AuditLogFilter{SelfView: true, UserId: userID}, 1))
	auditRecords, err := csv.NewReader(&auditCSV).ReadAll()
	require.NoError(t, err)
	require.Len(t, auditRecords, 2)
	assert.Contains(t, auditRecords[0], "request_id")
	assert.Contains(t, auditRecords[1], "local-request-id")
	assert.NotContains(t, auditCSV.String(), "channel_id")
	assert.NotContains(t, auditCSV.String(), "upstream-request-secret")

	for _, dialect := range []string{"sqlite", "mysql", "postgres"} {
		t.Run("task rows/"+dialect, func(t *testing.T) {
			var driver gorm.Dialector
			switch dialect {
			case "sqlite":
				driver = sqlite.Open(":memory:")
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
				driver = postgres.New(postgres.Config{DSN: dsn, PreferSimpleProtocol: true})
			}
			db, err := gorm.Open(driver, &gorm.Config{NamingStrategy: schema.NamingStrategy{TablePrefix: "task_csv_test_"}})
			require.NoError(t, err)
			sqlDB, err := db.DB()
			require.NoError(t, err)
			sqlDB.SetMaxOpenConns(1) // Keep the temporary users table on one connection.
			previousDB := DB
			DB = db
			t.Cleanup(func() {
				DB = previousDB
				assert.NoError(t, db.Migrator().DropTable(&Task{}))
				assert.NoError(t, sqlDB.Close())
			})
			versionQuery := "SELECT version()"
			if dialect == "sqlite" {
				versionQuery = "SELECT sqlite_version()"
			}
			var version string
			require.NoError(t, db.Raw(versionQuery).Scan(&version).Error)
			t.Logf("database version: %s", version)
			require.NoError(t, db.AutoMigrate(&Task{}))
			require.NoError(t, db.Exec("CREATE TEMPORARY TABLE users (id integer primary key, username varchar(20))").Error)
			require.NoError(t, db.Exec("INSERT INTO users (id, username) VALUES (2, 'alice'), (3, 'bob')").Error)
			require.NoError(t, db.Create([]*Task{
				{
					TaskID: "task_alice_1", UserId: 2, ChannelId: 17, Platform: "plugin-a", Group: "default", Action: "generate",
					Status: TaskStatusSuccess, Quota: 11, Progress: "100%", CreatedAt: 1, UpdatedAt: 2, SubmitTime: 100, StartTime: 101, FinishTime: 102,
					Properties: Properties{Input: "a cat"},
					Data:       []byte(`{"channel_id":17,"upstream_task_id":"upstream-task-secret","keep":"task-value"}`),
					PrivateData: TaskPrivateData{
						UpstreamTaskID: "upstream-task-secret",
						NodeName:       "private-node",
						ResultURL:      "https://example.test/result.mp4",
					},
				},
				{TaskID: "task_alice_2", UserId: 2, ChannelId: 18, Platform: "plugin-a", Action: "edit", Status: TaskStatusFailure, SubmitTime: 200},
				{TaskID: "task_bob_1", UserId: 3, ChannelId: 17, Platform: "plugin-b", Action: "generate", Status: TaskStatusSuccess, SubmitTime: 300},
				{TaskID: "task_alice_3", UserId: 2, ChannelId: 17, Platform: "plugin-b", Action: "generate", Status: TaskStatusSuccess, SubmitTime: 400},
			}).Error)

			export := func(userID int, params SyncTaskQueryParams) []map[string]string {
				var buffer bytes.Buffer
				require.NoError(t, WriteTaskCSV(&buffer, userID, params, common.RoleRootUser, userID > 0))
				records, err := csv.NewReader(&buffer).ReadAll()
				require.NoError(t, err)
				require.NotEmpty(t, records)
				rows := make([]map[string]string, 0, len(records)-1)
				for _, record := range records[1:] {
					row := make(map[string]string, len(record))
					for i, column := range records[0] {
						row[column] = record[i]
					}
					rows = append(rows, row)
				}
				return rows
			}
			for _, tc := range []struct {
				name   string
				userID int
				params SyncTaskQueryParams
				want   []string
			}{
				{"self", 2, SyncTaskQueryParams{}, []string{"task_alice_3", "task_alice_2", "task_alice_1"}},
				{"self ignores admin filters", 2, SyncTaskQueryParams{ChannelID: "18", UserID: "3", UserIDs: []int{3}}, []string{"task_alice_3", "task_alice_2", "task_alice_1"}},
				{"self platform", 2, SyncTaskQueryParams{Platform: "plugin-a"}, []string{"task_alice_2", "task_alice_1"}},
				{"self action", 2, SyncTaskQueryParams{Action: "generate"}, []string{"task_alice_3", "task_alice_1"}},
				{"self status", 2, SyncTaskQueryParams{Status: string(TaskStatusFailure)}, []string{"task_alice_2"}},
				{"self time range", 2, SyncTaskQueryParams{StartTimestamp: 200, EndTimestamp: 300}, []string{"task_alice_2"}},
				{"self cannot select another user's task", 2, SyncTaskQueryParams{TaskID: "task_bob_1"}, []string{}},
				{"admin", 0, SyncTaskQueryParams{}, []string{"task_alice_3", "task_bob_1", "task_alice_2", "task_alice_1"}},
				{"admin channel", 0, SyncTaskQueryParams{ChannelID: "17"}, []string{"task_alice_3", "task_bob_1", "task_alice_1"}},
				{"admin user", 0, SyncTaskQueryParams{UserID: "3"}, []string{"task_bob_1"}},
				{"admin users", 0, SyncTaskQueryParams{UserIDs: []int{2}}, []string{"task_alice_3", "task_alice_2", "task_alice_1"}},
				{"admin task id", 0, SyncTaskQueryParams{TaskID: "task_alice_2"}, []string{"task_alice_2"}},
				{"admin combined", 0, SyncTaskQueryParams{ChannelID: "17", Platform: "plugin-b", Action: "generate", Status: string(TaskStatusSuccess), StartTimestamp: 300, EndTimestamp: 399}, []string{"task_bob_1"}},
			} {
				taskIDs := []string{}
				for _, row := range export(tc.userID, tc.params) {
					taskIDs = append(taskIDs, row["task_id"])
				}
				assert.Equal(t, tc.want, taskIDs, tc.name)
			}

			want := map[string]string{
				"id": "1", "created_at": "1", "updated_at": "2", "task_id": "task_alice_1", "platform": "plugin-a",
				"user_id": "2", "username": "alice", "group": "default", "quota": "11", "action": "generate",
				"status": "SUCCESS", "fail_reason": "", "result_url": "https://example.test/result.mp4",
				"submit_time": "100", "start_time": "101", "finish_time": "102", "progress": "100%", "properties": `{"input":"a cat"}`,
			}
			selfRows := export(2, SyncTaskQueryParams{TaskID: "task_alice_1"})
			require.Len(t, selfRows, 1)
			assert.JSONEq(t, `{"keep":"task-value"}`, selfRows[0]["data"])
			delete(selfRows[0], "data")
			assert.Equal(t, want, selfRows[0], "the self export must not add upstream task ids, channel ids or node names")

			adminRows := export(0, SyncTaskQueryParams{TaskID: "task_alice_1"})
			require.Len(t, adminRows, 1)
			for column, value := range want {
				assert.Equal(t, value, adminRows[0][column], column)
			}
			assert.Equal(t, "17", adminRows[0]["channel_id"])
			assert.Equal(t, "upstream-task-secret", adminRows[0]["upstream_task_id"])
			assert.Equal(t, "private-node", adminRows[0]["node_name"])
		})
	}
}

func TestLogFormattingPreservesLargeIntegerLexemes(t *testing.T) {
	const other = `{"public_id":9007199254740993,"admin_info":{"admin_id":9007199254740995},"root_info":{"generation":18446744073709551615}}`

	t.Run("user", func(t *testing.T) {
		logs := []*Log{{Other: other}}

		formatUserLogs(logs, 0)

		assert.Contains(t, logs[0].Other, `"public_id":9007199254740993`)
		assert.NotContains(t, logs[0].Other, "admin_id")
		assert.NotContains(t, logs[0].Other, "generation")
	})

	t.Run("admin", func(t *testing.T) {
		logs := []*Log{{Other: other}}

		FormatAdminLogs(logs)

		assert.Contains(t, logs[0].Other, `"public_id":9007199254740993`)
		assert.Contains(t, logs[0].Other, `"admin_id":9007199254740995`)
		assert.NotContains(t, logs[0].Other, "generation")
	})

	t.Run("root", func(t *testing.T) {
		logs := []*Log{{Other: other}}

		FormatRootLogs(logs)

		assert.Equal(t, other, logs[0].Other)
	})

	t.Run("unprivileged", func(t *testing.T) {
		const unprivileged = `{"public_id":9007199254740993,"model_price":0.004}`

		userLogs := []*Log{{Other: unprivileged}}
		formatUserLogs(userLogs, 0)
		assert.Equal(t, unprivileged, userLogs[0].Other)

		adminLogs := []*Log{{Other: unprivileged}}
		FormatAdminLogs(adminLogs)
		assert.Equal(t, unprivileged, adminLogs[0].Other)
	})
}
