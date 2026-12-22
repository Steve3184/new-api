package model

import (
	"math"
	"os"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/clickhouse"
	"gorm.io/driver/mysql"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

func TestLogTokenTotalsDatabaseMatrix(t *testing.T) {
	for _, engine := range []string{"sqlite", "mysql", "postgres", "clickhouse"} {
		t.Run(engine, func(t *testing.T) {
			var dialector gorm.Dialector
			switch engine {
			case "sqlite":
				dialector = sqlite.Open(":memory:")
			case "mysql":
				dsn := os.Getenv("TEST_MYSQL_DSN")
				if dsn == "" {
					t.Skip("TEST_MYSQL_DSN not configured")
				}
				dialector = mysql.Open(dsn)
			case "postgres":
				dsn := os.Getenv("TEST_POSTGRES_DSN")
				if dsn == "" {
					t.Skip("TEST_POSTGRES_DSN not configured")
				}
				dialector = postgres.Open(dsn)
			case "clickhouse":
				dsn := os.Getenv("TEST_CLICKHOUSE_DSN")
				if dsn == "" {
					t.Skip("TEST_CLICKHOUSE_DSN not configured")
				}
				dialector = clickhouse.Open(dsn)
			}
			db, err := gorm.Open(dialector, &gorm.Config{})
			require.NoError(t, err)
			sqlDB, err := db.DB()
			require.NoError(t, err)
			sqlDB.SetMaxOpenConns(1)
			oldDB, oldType, oldStatSelect := LOG_DB, common.LogDatabaseType(), logStatSelect
			LOG_DB = db
			common.SetLogDatabaseType(common.DatabaseType(engine))
			initCol()
			initLogStatAggregation()
			t.Cleanup(func() {
				require.NoError(t, db.Migrator().DropTable(&Log{}))
				LOG_DB = oldDB
				common.SetLogDatabaseType(oldType)
				initCol()
				logStatSelect = oldStatSelect
				require.NoError(t, sqlDB.Close())
			})
			if engine == "clickhouse" {
				require.NoError(t, db.Exec(clickHouseLogCreateTableSQL(0)).Error)
			} else {
				require.NoError(t, db.AutoMigrate(&Log{}))
			}
			var version string
			query := "SELECT version()"
			if engine == "sqlite" {
				query = "SELECT sqlite_version()"
			}
			require.NoError(t, db.Raw(query).Scan(&version).Error)
			t.Logf("Database version: %s", version)
			now := time.Now().Unix()
			entries := []Log{
				{UserId: 11, Username: "alice", Type: LogTypeConsume, CreatedAt: now - 1000, ModelName: "model-a", TokenName: "key-a", ChannelId: 2, Group: "vip", RequestId: "req-a", UpstreamRequestId: "up-a", Quota: 7, PromptTokens: 100, CompletionTokens: 20, Other: `{"cache_tokens":30,"cache_creation_tokens":40}`},
				{UserId: 11, Username: "old-name", Type: LogTypeConsume, CreatedAt: now - 900, ModelName: "model-a", TokenName: "key-a", ChannelId: 2, Group: "vip", RequestId: "req-b", Quota: 8, PromptTokens: 50, CompletionTokens: 10, Other: `{"cache_tokens":5,"cache_creation_tokens":999,"cache_creation_tokens_5m":7,"cache_creation_tokens_1h":8}`},
				{UserId: 22, Username: "bob", Type: LogTypeConsume, CreatedAt: now - 800, ModelName: "model-b", TokenName: "key-b", ChannelId: 3, Group: "default", Quota: 1, PromptTokens: 2, CompletionTokens: 3, Other: `malformed historical data`},
				{UserId: 11, Username: "alice", Type: LogTypeError, CreatedAt: now - 800, PromptTokens: 999, CompletionTokens: 999, Other: `{"cache_tokens":999}`},
				{UserId: 11, Username: "alice", Type: LogTypeConsume, CreatedAt: now - 10, Quota: 2, PromptTokens: 3, CompletionTokens: 4, Other: `null`},
				// One row per upstream token semantic: a cached token is counted once.
				{UserId: 33, Username: "carol", Type: LogTypeConsume, CreatedAt: now - 5000, ModelName: "cache-openai", TokenName: "key-c", ChannelId: 4, Group: "agent", RequestId: "req-openai", PromptTokens: 1000, CompletionTokens: 100, Other: `{"cache_tokens":800}`},
				{UserId: 33, Username: "carol", Type: LogTypeConsume, CreatedAt: now - 5000, ModelName: "cache-claude", TokenName: "key-c", ChannelId: 4, Group: "agent", RequestId: "req-claude", PromptTokens: 200, CompletionTokens: 100, Other: `{"claude":true,"cache_tokens":800,"cache_creation_tokens":100}`},
				// An escaped NUL elsewhere in the metadata must not hide the token keys.
				{UserId: 33, Username: "carol", Type: LogTypeConsume, CreatedAt: now - 5000, ModelName: "cache-nul", TokenName: "key-c", ChannelId: 4, Group: "agent", RequestId: "req-nul", PromptTokens: 200, CompletionTokens: 100, Other: `{"claude":true,"cache_tokens":800,"cache_creation_tokens":100,"note":"a\u0000b"}`},
				{UserId: 33, Username: "carol", Type: LogTypeConsume, CreatedAt: now - 5000, ModelName: "cache-normalized", TokenName: "key-c", ChannelId: 4, Group: "agent", RequestId: "req-normalized", PromptTokens: 200, CompletionTokens: 50, Other: `{"cache_tokens":800,"cache_creation_tokens":100,"input_tokens_total":1100}`},
			}
			// Use the production log insert path, including ClickHouse's schema.
			for i := range entries {
				require.NoError(t, createLog(&entries[i]))
			}
			// Every log database aggregates the stat itself, so a remote log
			// database returns one row; the result must match the row-streaming
			// fallback on the same data.
			require.NotEmpty(t, logStatSelect)
			consumeLogs := LOG_DB.Model(&Log{}).Where("type = ?", LogTypeConsume).Session(&gorm.Session{})
			streamedTotals, err := sumLogTokensStreamed(consumeLogs)
			require.NoError(t, err)
			_, aggregatedTotals, err := sumUsedQuotaAggregated(consumeLogs, logStatSelect)
			require.NoError(t, err)
			assert.Equal(t, logTokenTotals{Requests: 8, Input: 4455, Output: 387, CacheRead: 3235}, streamedTotals)
			assert.Equal(t, streamedTotals, aggregatedTotals)
			// requests, input and cacheRead feed the overview's request count
			// and cache hit rate; input counts cached input exactly once.
			cases := []struct {
				name                     string
				user, kind               int
				start, end               int64
				model, userName, token   string
				channel                  int
				group, request, upstream string
				total                    int64
				quota                    int
				requests, input          int64
				cacheRead                int64
			}{
				{name: "entire selected range", start: now - 1000, end: now - 800, total: 185, quota: 16, requests: 3, input: 152, cacheRead: 35},
				{name: "self includes old username only for owner", user: 11, start: now - 1000, end: now - 800, total: 180, quota: 15, requests: 2, input: 150, cacheRead: 35},
				{name: "all filters", start: now - 1000, end: now - 800, model: "model-a", userName: "alice", token: "key-a", channel: 2, group: "vip", request: "req-a", upstream: "up-a", total: 120, quota: 7, requests: 1, input: 100, cacheRead: 30},
				{name: "exact model", model: "model-b", total: 5, quota: 1, requests: 1, input: 2},
				{name: "wildcard model", model: "model-%", total: 185, quota: 16, requests: 3, input: 152, cacheRead: 35},
				{name: "token filter", token: "key-b", total: 5, quota: 1, requests: 1, input: 2},
				{name: "channel filter", channel: 3, total: 5, quota: 1, requests: 1, input: 2},
				{name: "group filter", group: "vip", total: 180, quota: 15, requests: 2, input: 150, cacheRead: 35},
				{name: "request filter", request: "req-b", total: 60, quota: 8, requests: 1, input: 50, cacheRead: 5},
				{name: "upstream request filter", upstream: "up-a", total: 120, quota: 7, requests: 1, input: 100, cacheRead: 30},
				{name: "openai prompt already contains cache reads", request: "req-openai", total: 1100, requests: 1, input: 1000, cacheRead: 800},
				{name: "claude input adds cache reads and writes", request: "req-claude", total: 1200, requests: 1, input: 1100, cacheRead: 800},
				{name: "normalized input total replaces prompt", request: "req-normalized", total: 1150, requests: 1, input: 1100, cacheRead: 800},
				{name: "escaped NUL keeps claude cache metadata", request: "req-nul", total: 1200, requests: 1, input: 1100, cacheRead: 800},
				{name: "non consumption filter", kind: LogTypeError, total: 0, quota: 0},
				{name: "empty range", start: now + 100, total: 0, quota: 0},
			}
			for _, tc := range cases {
				t.Run(tc.name, func(t *testing.T) {
					stat, err := SumUsedQuota(tc.user, tc.kind, tc.start, tc.end, tc.model, tc.userName, tc.token, tc.channel, tc.group, tc.request, tc.upstream, "")
					require.NoError(t, err)
					assert.Equal(t, tc.total, stat.TotalTokens)
					assert.Equal(t, tc.quota, stat.Quota)
					assert.Equal(t, tc.requests, stat.RequestCount)
					assert.Equal(t, tc.input, stat.InputTokens)
					assert.Equal(t, tc.cacheRead, stat.CacheReadTokens)
				})
			}
			// Recent rates remain independent of the historical time range.
			stat, err := SumUsedQuota(0, 0, now-1000, now-800, "", "", "", 0, "", "", "", "")
			require.NoError(t, err)
			assert.Equal(t, 1, stat.Rpm)
			assert.Equal(t, 7, stat.Tpm)
			large := Log{Type: LogTypeConsume, RequestId: "large", PromptTokens: math.MaxInt32, CompletionTokens: 1, Other: `{"cache_tokens":2,"cache_creation_tokens_1h":3}`}
			require.NoError(t, createLog(&large))
			stat, err = SumUsedQuota(0, 0, 0, 0, "", "", "", 0, "", "large", "", "")
			require.NoError(t, err)
			assert.Equal(t, int64(math.MaxInt32)+1, stat.TotalTokens)

			// The user log count stops at logSearchCountLimit matching rows and
			// reports when more rows match: one token holds exactly the limit,
			// the user as a whole holds one row more.
			if engine == "clickhouse" {
				// The ClickHouse driver cannot run a multi-row GORM insert.
				require.NoError(t, db.Exec("INSERT INTO logs (user_id, username, type, created_at, token_name) SELECT 44, 'dave', ?, ?, if(number = 0, 'cap-b', 'cap-a') FROM numbers(?)",
					LogTypeConsume, now-7000, logSearchCountLimit+1).Error)
			} else {
				capped := make([]Log, logSearchCountLimit+1)
				for i := range capped {
					capped[i] = Log{UserId: 44, Username: "dave", Type: LogTypeConsume, CreatedAt: now - 7000, TokenName: "cap-a"}
				}
				capped[0].TokenName = "cap-b"
				require.NoError(t, db.CreateInBatches(&capped, 1000).Error)
			}
			userLogs, total, totalCapped, err := GetUserLogs(44, LogTypeUnknown, 0, 0, "", "", 0, 10, "", "", "", "")
			require.NoError(t, err)
			assert.Equal(t, int64(logSearchCountLimit), total)
			assert.True(t, totalCapped)
			assert.Len(t, userLogs, 10)
			_, total, totalCapped, err = GetUserLogs(44, LogTypeUnknown, 0, 0, "", "cap-a", 0, 10, "", "", "", "")
			require.NoError(t, err)
			assert.Equal(t, int64(logSearchCountLimit), total)
			assert.False(t, totalCapped)
		})
	}
}
