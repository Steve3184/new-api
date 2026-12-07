package model

import (
	"os"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/mysql"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

// The probe state upserts read the stored row while inserting. Each database
// resolves those column names by its own rules, so the same statements run on
// all three.
func TestStatusCheckProbeStateDatabaseMatrix(t *testing.T) {
	for _, dialect := range []string{"sqlite", "mysql", "postgres"} {
		t.Run(dialect, func(t *testing.T) {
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
				driver = postgres.Open(dsn)
			}
			db, err := gorm.Open(driver, &gorm.Config{})
			require.NoError(t, err)
			sqlDB, err := db.DB()
			require.NoError(t, err)
			sqlDB.SetMaxOpenConns(1)
			previousDB, previousType := DB, common.MainDatabaseType()
			DB = db
			common.SetMainDatabaseType(common.DatabaseType(dialect))
			initCol()
			t.Cleanup(func() {
				DB = previousDB
				common.SetMainDatabaseType(previousType)
				initCol()
				assert.NoError(t, sqlDB.Close())
			})
			require.NoError(t, db.AutoMigrate(&StatusCheckProbeState{}))
			var version string
			query := "SELECT version()"
			if dialect == "sqlite" {
				query = "SELECT sqlite_version()"
			}
			require.NoError(t, db.Raw(query).Scan(&version).Error)
			t.Logf("database version: %s", version)

			const group = "probe-state-matrix"
			require.NoError(t, db.Where(commonGroupCol+" = ?", group).Delete(&StatusCheckProbeState{}).Error)
			t.Cleanup(func() {
				assert.NoError(t, db.Where(commonGroupCol+" = ?", group).Delete(&StatusCheckProbeState{}).Error)
			})

			require.NoError(t, InitializeStatusCheckProbeState(group, 100))
			require.NoError(t, TouchStatusCheckProbePassiveActivity(group, 120))
			require.NoError(t, RecordStatusCheckProbeResult(group, 130))
			require.NoError(t, RecordStatusCheckProbeResult(group, 140))

			states, err := GetStatusCheckProbeStates([]string{group})
			require.NoError(t, err)
			assert.Equal(t, 2, states[group].ConsecutiveProbeCount)
			assert.Equal(t, int64(140), states[group].LastProbeAt)

			// A real request after the last probe restarts the streak, and an
			// older timestamp from another node does not move the time back.
			require.NoError(t, TouchStatusCheckProbePassiveActivity(group, 150))
			require.NoError(t, TouchStatusCheckProbePassiveActivity(group, 110))
			require.NoError(t, RecordStatusCheckProbeResult(group, 160))

			states, err = GetStatusCheckProbeStates([]string{group})
			require.NoError(t, err)
			assert.Equal(t, 1, states[group].ConsecutiveProbeCount)
			assert.Equal(t, int64(150), states[group].LastPassiveAt)
			assert.Equal(t, int64(160), states[group].LastProbeAt)
		})
	}
}
