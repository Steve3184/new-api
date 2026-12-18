package model

import (
	"fmt"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/setting/config"
	"github.com/QuantumNous/new-api/setting/operation_setting"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/mysql"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/schema"
)

// The top-up schema shipped before referral rewards, including fork fields.
type preReferralTopUp struct {
	Id               int
	UserId           int `gorm:"index"`
	Amount           int64
	Money            float64
	TradeNo          string `gorm:"unique;type:varchar(255);index"`
	PaymentMethod    string `gorm:"type:varchar(50)"`
	PaymentProvider  string `gorm:"type:varchar(50);default:''"`
	EpayGatewayID    string `gorm:"type:varchar(100);index"`
	CreateTime       int64
	CompleteTime     int64
	Status           string
	OrderType        string `gorm:"type:varchar(32);index"`
	RedemptionQuota  int
	RedemptionCount  int
	RedemptionAmount int64
	RedemptionName   string `gorm:"type:varchar(20)"`
}

func TestReferralRewards(t *testing.T) {
	for _, engine := range []string{"sqlite", "mysql", "postgres"} {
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
				dialector = postgres.New(postgres.Config{DSN: dsn, PreferSimpleProtocol: true})
			}
			db, err := gorm.Open(dialector, &gorm.Config{NamingStrategy: schema.NamingStrategy{TablePrefix: fmt.Sprintf("ref_%d_", time.Now().UnixNano())}})
			require.NoError(t, err)
			sqlDB, err := db.DB()
			require.NoError(t, err)
			if engine == "sqlite" {
				sqlDB.SetMaxOpenConns(1)
			}
			oldDB, oldType := DB, common.MainDatabaseType()
			DB = db
			common.SetMainDatabaseType(common.DatabaseType(engine))
			payment := operation_setting.GetPaymentSetting()
			oldPayment := *payment
			payment.ComplianceConfirmed = true
			payment.ComplianceTermsVersion = operation_setting.CurrentComplianceTermsVersion
			settings := config.GlobalConfig.Get("referral_setting")
			originalSettings, err := config.ConfigToMap(settings)
			require.NoError(t, err)
			require.NoError(t, config.UpdateConfigFromMap(settings, map[string]string{"enabled": "true", "percent": "5", "min_paid_cny": "20", "max_orders": "10", "delay_hours": "24", "currency_rates": `{"CNY":1,"USD":5}`}))
			t.Cleanup(func() {
				DB = oldDB
				common.SetMainDatabaseType(oldType)
				*payment = oldPayment
				require.NoError(t, config.UpdateConfigFromMap(settings, originalSettings))
				require.NoError(t, db.Migrator().DropTable(&ReferralReward{}, &TopUp{}, &User{}, &SubscriptionOrder{}, &ReferralHold{}))
				require.NoError(t, sqlDB.Close())
			})
			// Upgrade a representative pre-referral order table, then migrate twice.
			stmt := &gorm.Statement{DB: db}
			require.NoError(t, stmt.Parse(&TopUp{}))
			require.NoError(t, db.Table(stmt.Schema.Table).AutoMigrate(&preReferralTopUp{}))
			require.NoError(t, db.Table(stmt.Schema.Table).Create(&preReferralTopUp{TradeNo: "legacy-paid", UserId: 999, Money: 100, Status: common.TopUpStatusSuccess, EpayGatewayID: "retained-gateway", OrderType: OrderTypeRedemption, RedemptionQuota: 12345, RedemptionCount: 2}).Error)
			for range 2 {
				require.NoError(t, db.AutoMigrate(&TopUp{}, &ReferralReward{}, &User{}, &SubscriptionOrder{}, &ReferralHold{}))
			}
			var legacy TopUp
			require.NoError(t, db.Where("trade_no = ?", "legacy-paid").First(&legacy).Error)
			assert.Equal(t, 100.0, legacy.Money)
			assert.Empty(t, legacy.ReferralSnapshot)
			assert.Equal(t, "retained-gateway", legacy.EpayGatewayID)
			assert.Equal(t, 12345, legacy.RedemptionQuota)
			assert.Equal(t, 2, legacy.RedemptionCount)
			assert.True(t, db.Migrator().HasIndex(&ReferralReward{}, "TopUpID"))
			assert.True(t, db.Migrator().HasIndex(&TopUp{}, "TradeNo"))

			inviter := User{Username: "ref-inviter", AffCode: "inviter", Status: common.UserStatusEnabled}
			require.NoError(t, db.Create(&inviter).Error)
			invitee := User{Username: "ref-invitee", AffCode: "invitee", InviterId: inviter.Id, Status: common.UserStatusEnabled}
			require.NoError(t, db.Create(&invitee).Error)
			newOrder := func(trade string, money float64) *TopUp {
				order := &TopUp{UserId: invitee.Id, Amount: 100, Money: money, PaymentProvider: PaymentProviderEpay, PaymentMethod: "alipay", TradeNo: trade, Status: common.TopUpStatusPending, CreateTime: common.GetTimestamp()}
				require.NoError(t, order.Insert())
				return order
			}
			for i, money := range []float64{19.99, 20} {
				order := newOrder(fmt.Sprintf("below-%d", i), money)
				_, err := RechargeEpay(order.TradeNo, "alipay", "")
				require.NoError(t, err)
			}
			var count int64
			require.NoError(t, db.Model(&ReferralReward{}).Count(&count).Error)
			assert.Zero(t, count)
			// Qualifying slots use the verified paid amount, not the checkout price.
			discounted := newOrder("discounted", 100)
			_, err = RechargeEpay(discounted.TradeNo, "alipay", "", PaidFiat{Amount: 20, Currency: "CNY"})
			require.NoError(t, err)
			manual := newOrder("manual", 100)
			require.NoError(t, ManualCompleteTopUp(manual.TradeNo, ""))
			require.NoError(t, config.UpdateConfigFromMap(settings, map[string]string{"enabled": "false"}))
			disabled := newOrder("disabled", 100)
			_, err = RechargeEpay(disabled.TradeNo, "alipay", "")
			require.NoError(t, err)
			require.NoError(t, config.UpdateConfigFromMap(settings, map[string]string{"enabled": "true"}))
			require.NoError(t, db.Model(&ReferralReward{}).Count(&count).Error)
			assert.Zero(t, count)
			first := newOrder("first-eligible", 100)
			// Changing configuration must not alter this already-created order.
			require.NoError(t, config.UpdateConfigFromMap(settings, map[string]string{"percent": "10", "delay_hours": "48"}))
			_, err = RechargeEpay(first.TradeNo, "alipay", "")
			require.NoError(t, err)
			already, err := RechargeEpay(first.TradeNo, "alipay", "")
			require.NoError(t, err)
			assert.True(t, already)
			var reward ReferralReward
			require.NoError(t, db.Where("top_up_id = ?", first.Id).First(&reward).Error)
			assert.Equal(t, 5.0, reward.Percent)
			assert.Equal(t, int(common.QuotaPerUnit), reward.Quota)
			assert.Equal(t, int64(86400), reward.AvailableAt-reward.CreatedAt)
			require.NoError(t, CreditReferralReward(reward.ID, reward.AvailableAt-1))
			var actual User
			require.NoError(t, db.First(&actual, inviter.Id).Error)
			assert.Zero(t, actual.Quota)
			// A full inviter wallet must leave the reward pending, without partial credit.
			require.NoError(t, db.Model(&User{}).Where("id = ?", inviter.Id).Update("quota", common.MaxWalletQuota).Error)
			assert.ErrorIs(t, CreditReferralReward(reward.ID, reward.AvailableAt), ErrTopUpQuotaLimitExceeded)
			var unchanged ReferralReward
			require.NoError(t, db.First(&unchanged, reward.ID).Error)
			assert.Equal(t, "pending", unchanged.Status)
			require.NoError(t, db.Model(&User{}).Where("id = ?", inviter.Id).Update("quota", 0).Error)
			// Concurrent workers must credit exactly once on all three engines.
			errors := make(chan error, 2)
			var workers sync.WaitGroup
			for range 2 {
				workers.Go(func() { errors <- CreditReferralReward(reward.ID, reward.AvailableAt) })
			}
			workers.Wait()
			close(errors)
			for err := range errors {
				require.NoError(t, err)
			}
			require.NoError(t, db.First(&actual, inviter.Id).Error)
			assert.Equal(t, reward.Quota, actual.Quota)
			require.NoError(t, ReverseReferralReward(reward.ID, inviter.Id, "refunded"))
			require.NoError(t, ReverseReferralReward(reward.ID, inviter.Id, "duplicate"))
			require.NoError(t, db.First(&actual, inviter.Id).Error)
			assert.Zero(t, actual.Quota)
			for i := range 8 {
				order := newOrder(fmt.Sprintf("qualifying-%d", i), 21)
				_, err := RechargeEpay(order.TradeNo, "alipay", "")
				require.NoError(t, err)
			}
			// Two different paid orders race for the last remaining slot.
			orders := []*TopUp{newOrder("slot-ten", 30), newOrder("slot-eleven", 40)}
			errors = make(chan error, 2)
			for _, order := range orders {
				workers.Go(func() { _, err := RechargeEpay(order.TradeNo, "alipay", ""); errors <- err })
			}
			workers.Wait()
			close(errors)
			for err := range errors {
				require.NoError(t, err)
			}
			require.NoError(t, db.Model(&ReferralReward{}).Count(&count).Error)
			assert.Equal(t, int64(10), count)
			var pending ReferralReward
			require.NoError(t, db.Where("status = ?", "pending").First(&pending).Error)
			require.NoError(t, ReverseReferralReward(pending.ID, inviter.Id, "cancel"))
			require.NoError(t, CreditReferralReward(pending.ID, pending.AvailableAt))
			require.NoError(t, db.First(&actual, inviter.Id).Error)
			assert.Zero(t, actual.Quota)
			// A duplicate ledger cannot be inserted, even outside callback code.
			duplicate := reward
			duplicate.ID = 0
			assert.Error(t, db.Create(&duplicate).Error)
			// Fresh schema creation is independently repeatable too.
			require.NoError(t, db.Migrator().DropTable(&ReferralReward{}, &TopUp{}, &User{}))
			for range 2 {
				require.NoError(t, db.AutoMigrate(&ReferralReward{}, &TopUp{}, &User{}))
			}
		})
	}
}

func TestReferralEligibility(t *testing.T) {
	for _, tc := range []struct {
		code  string
		minor int64
		major float64
	}{{"usd", 2500, 25}, {"CNY", 2001, 20.01}, {"JPY", 2500, 2500}, {"KWD", 1234, 1.234}, {"ZZZ", 100, 0}, {"USD", -1, 0}} {
		assert.Equal(t, tc.major, PaidFiatFromMinorUnits(tc.minor, tc.code).Amount, tc.code)
	}
	truncateTables(t)
	require.NoError(t, DB.AutoMigrate(&ReferralReward{}))
	t.Cleanup(func() { DB.Exec("DELETE FROM referral_rewards") })
	payment := operation_setting.GetPaymentSetting()
	original := *payment
	payment.ComplianceConfirmed = true
	payment.ComplianceTermsVersion = operation_setting.CurrentComplianceTermsVersion
	t.Cleanup(func() { *payment = original })
	for _, tc := range []struct {
		provider, method, currency string
		redemption                 bool
		eligible                   bool
	}{
		{PaymentProviderEpay, "alipay", "CNY", false, true},
		{PaymentProviderEpay, "usdt", "CNY", false, false},
		{PaymentProviderNowPayments, "usd", "USD", false, false},
		{PaymentProviderMonero, "monero", "USD", false, false},
		{PaymentProviderBalance, "balance", "USD", false, false},
		{PaymentProviderStripe, "stripe", "USD", true, false},
		{PaymentProviderCreem, "creem", "ZZZ", false, false},
	} {
		order := TopUp{PaymentProvider: tc.provider, PaymentMethod: tc.method, Money: 100}
		if tc.redemption {
			order.OrderType = OrderTypeRedemption
		}
		require.NoError(t, order.SnapshotReferral(tc.currency))
		assert.Equal(t, tc.eligible, order.ReferralSnapshot != "", tc.provider+tc.method)
	}
	order := TopUp{PaymentProvider: PaymentProviderStripe, Money: 100}
	require.NoError(t, order.SnapshotReferral("USD"))
	require.NoError(t, applyReferralPaid(&order, []PaidFiat{{Amount: 4, Currency: "USD"}}))
	var snapshot referralSnapshot
	require.NoError(t, common.UnmarshalJsonStr(order.ReferralSnapshot, &snapshot))
	assert.Equal(t, 4.0, snapshot.Paid)
	require.NoError(t, applyReferralPaid(&order, []PaidFiat{{Amount: 10, Currency: "EUR"}}))
	assert.Empty(t, order.ReferralSnapshot)
	for _, tc := range []struct{ key, value string }{{"percent", "NaN"}, {"percent", "101"}, {"delay_hours", "0"}, {"max_orders", "1.5"}, {"min_paid_cny", "-1"}, {"currency_rates", `{"CNY":2,"USD":7}`}} {
		assert.Error(t, operation_setting.ValidateReferralOption(tc.key, tc.value))
	}
}

func TestInviteRewardsAndReferralHolds(t *testing.T) {
	for _, engine := range []string{"sqlite", "mysql", "postgres"} {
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
				// PostgreSQL index names are unique per schema, so the named
				// indexes need a schema of their own next to other matrix tests.
				pgSchema := fmt.Sprintf("inv_%d", time.Now().UnixNano())
				admin, err := gorm.Open(postgres.New(postgres.Config{DSN: dsn, PreferSimpleProtocol: true}), &gorm.Config{})
				require.NoError(t, err)
				require.NoError(t, admin.Exec("CREATE SCHEMA "+pgSchema).Error)
				t.Cleanup(func() {
					assert.NoError(t, admin.Exec("DROP SCHEMA "+pgSchema+" CASCADE").Error)
					if adminSQL, err := admin.DB(); err == nil {
						_ = adminSQL.Close()
					}
				})
				separator := "?"
				if strings.Contains(dsn, "?") {
					separator = "&"
				}
				dialector = postgres.New(postgres.Config{DSN: dsn + separator + "search_path=" + pgSchema, PreferSimpleProtocol: true})
			}
			db, err := gorm.Open(dialector, &gorm.Config{NamingStrategy: schema.NamingStrategy{TablePrefix: fmt.Sprintf("inv_%d_", time.Now().UnixNano())}})
			require.NoError(t, err)
			sqlDB, err := db.DB()
			require.NoError(t, err)
			if engine == "sqlite" {
				sqlDB.SetMaxOpenConns(1)
			}
			tables := []any{&User{}, &RegistrationEmail{}, &RegistrationRisk{}, &InviteReward{}, &ReferralHold{}, &ReferralReward{}, &TopUp{}, &OAuthBindReward{}, &UserSession{}}
			oldDB, oldType := DB, common.MainDatabaseType()
			DB = db
			common.SetMainDatabaseType(common.DatabaseType(engine))
			payment := operation_setting.GetPaymentSetting()
			oldPayment := *payment
			payment.ComplianceConfirmed = true
			payment.ComplianceTermsVersion = operation_setting.CurrentComplianceTermsVersion
			oldNewUser, oldInvitee, oldInviter := common.QuotaForNewUser, common.QuotaForInvitee, common.QuotaForInviter
			common.QuotaForNewUser, common.QuotaForInvitee, common.QuotaForInviter = 10, 2, 3
			referral := config.GlobalConfig.Get("referral_setting")
			originalReferral, err := config.ConfigToMap(referral)
			require.NoError(t, err)
			require.NoError(t, config.UpdateConfigFromMap(referral, map[string]string{"delay_hours": "24"}))
			risk := config.GlobalConfig.Get("registration_risk")
			originalRisk, err := config.ConfigToMap(risk)
			require.NoError(t, err)
			require.NoError(t, config.UpdateConfigFromMap(risk, map[string]string{"inviter_risky_invitees": "2", "inviter_window_hours": "168"}))
			bindReward := config.GlobalConfig.Get("oauth_bind_reward")
			originalBindReward, err := config.ConfigToMap(bindReward)
			require.NoError(t, err)
			require.NoError(t, config.UpdateConfigFromMap(bindReward, map[string]string{"rewards": `{"github":5}`}))
			t.Cleanup(func() {
				DB = oldDB
				common.SetMainDatabaseType(oldType)
				*payment = oldPayment
				common.QuotaForNewUser, common.QuotaForInvitee, common.QuotaForInviter = oldNewUser, oldInvitee, oldInviter
				require.NoError(t, config.UpdateConfigFromMap(referral, originalReferral))
				require.NoError(t, config.UpdateConfigFromMap(risk, originalRisk))
				require.NoError(t, config.UpdateConfigFromMap(bindReward, originalBindReward))
				require.NoError(t, db.Migrator().DropTable(tables...))
				require.NoError(t, sqlDB.Close())
			})
			for range 2 {
				require.NoError(t, db.AutoMigrate(tables...))
			}
			assert.True(t, db.Migrator().HasIndex(&InviteReward{}, "idx_invite_reward_invitee_kind"))
			assert.True(t, db.Migrator().HasIndex(&RegistrationRisk{}, "idx_registration_risk_subnet"))

			register := func(name string, inviterID int, decision string) User {
				user := User{Username: name, Status: common.UserStatusEnabled, InviterId: inviterID}
				if decision != "" {
					user.RegistrationRisk = &RegistrationRisk{Mode: operation_setting.RegistrationRiskModeEnforce, Decision: decision, Score: 70, Ip: "198.51.100.7", Subnet: "198.51.100.0/24"}
				}
				require.NoError(t, user.Insert(inviterID))
				return user
			}
			pendingRewards := func(inviteeID int) []InviteReward {
				var rewards []InviteReward
				require.NoError(t, db.Where("invitee_id = ?", inviteeID).Order("kind").Find(&rewards).Error)
				return rewards
			}
			reload := func(id int) User {
				var user User
				require.NoError(t, db.First(&user, id).Error)
				return user
			}

			inviter := register("inv-owner", 0, "")
			assert.Equal(t, 10, reload(inviter.Id).Quota)

			// An accepted invitee gets the sign-up bonus now and both invitation
			// bonuses after the referral delay.
			granted := register("inv-granted", inviter.Id, RegistrationRiskGranted)
			assert.Equal(t, 10, reload(granted.Id).Quota)
			rewards := pendingRewards(granted.Id)
			require.Len(t, rewards, 2)
			assert.Equal(t, InviteRewardKindInvitee, rewards[0].Kind)
			assert.Equal(t, granted.Id, rewards[0].BeneficiaryID)
			assert.Equal(t, InviteRewardKindInviter, rewards[1].Kind)
			assert.Equal(t, inviter.Id, rewards[1].BeneficiaryID)
			assert.Equal(t, int64(86400), rewards[0].AvailableAt-rewards[0].CreatedAt)
			var stored RegistrationRisk
			require.NoError(t, db.Where("user_id = ?", granted.Id).First(&stored).Error)
			assert.Equal(t, inviter.Id, stored.InviterId)
			duplicate := rewards[0]
			duplicate.ID = 0
			assert.Error(t, db.Create(&duplicate).Error, "an invitee can earn each invitation bonus only once")

			due := rewards[0].AvailableAt
			require.NoError(t, CreditInviteReward(rewards[0].ID, due-1))
			assert.Equal(t, 10, reload(granted.Id).Quota, "nothing is paid before the delay ends")
			errs := make(chan error, 2)
			var workers sync.WaitGroup
			for range 2 {
				workers.Go(func() { errs <- CreditInviteReward(rewards[0].ID, due) })
			}
			workers.Wait()
			close(errs)
			for err := range errs {
				require.NoError(t, err)
			}
			require.NoError(t, CreditInviteReward(rewards[1].ID, due))
			assert.Equal(t, 12, reload(granted.Id).Quota)
			owner := reload(inviter.Id)
			assert.Equal(t, 3, owner.AffQuota)
			assert.Equal(t, 1, owner.AffCount)

			// A withheld invitee gets no bonus at all; the second one within the
			// window puts the inviter on hold.
			withheld := register("inv-withheld-1", inviter.Id, RegistrationRiskWithheld)
			assert.Zero(t, reload(withheld.Id).Quota)
			assert.Empty(t, pendingRewards(withheld.Id))
			held, err := IsInviterHeld(inviter.Id)
			require.NoError(t, err)
			assert.False(t, held)
			register("inv-withheld-2", inviter.Id, RegistrationRiskWithheld)
			var hold ReferralHold
			require.NoError(t, db.Where("inviter_id = ?", inviter.Id).First(&hold).Error)
			assert.Equal(t, ReferralHoldHeld, hold.Status)
			assert.Equal(t, 2, hold.RiskyInvitees)

			// While held, due rewards stay pending, the worker query skips them
			// and the affiliate balance cannot be transferred.
			later := register("inv-during-hold", inviter.Id, RegistrationRiskGranted)
			frozen := pendingRewards(later.Id)
			require.Len(t, frozen, 2)
			for _, reward := range frozen {
				require.NoError(t, CreditInviteReward(reward.ID, reward.AvailableAt))
			}
			assert.Len(t, pendingRewards(later.Id), 2)
			assert.Equal(t, "pending", pendingRewards(later.Id)[0].Status)
			var workerDue int64
			require.NoError(t, db.Model(&InviteReward{}).Where("status = ? AND inviter_id NOT IN (?)", "pending", HeldInviterIDs(db)).Count(&workerDue).Error)
			assert.Zero(t, workerDue)
			ownerRow := reload(inviter.Id)
			ownerRow.AffQuota = int(common.QuotaPerUnit)
			require.NoError(t, db.Model(&User{}).Where("id = ?", inviter.Id).Update("aff_quota", ownerRow.AffQuota).Error)
			assert.ErrorIs(t, ownerRow.TransferAffQuotaToQuota(int(common.QuotaPerUnit)), ErrReferralHeld)

			// Releasing pays what is due; invitees reviewed before the release do
			// not count towards a new hold.
			require.NoError(t, ReleaseInviter(inviter.Id, 1))
			assert.ErrorIs(t, ReleaseInviter(inviter.Id, 1), ErrInviterNotHeld)
			for _, reward := range frozen {
				require.NoError(t, CreditInviteReward(reward.ID, reward.AvailableAt))
			}
			assert.Equal(t, 12, reload(later.Id).Quota)
			register("inv-after-release", inviter.Id, RegistrationRiskWithheld)
			held, err = IsInviterHeld(inviter.Id)
			require.NoError(t, err)
			assert.False(t, held)

			// Disabling a farmed invitee before the delay cancels both bonuses.
			banned := register("inv-banned", inviter.Id, RegistrationRiskGranted)
			require.NoError(t, db.Model(&User{}).Where("id = ?", banned.Id).Update("status", common.UserStatusDisabled).Error)
			for _, reward := range pendingRewards(banned.Id) {
				require.NoError(t, CreditInviteReward(reward.ID, reward.AvailableAt))
			}
			for _, reward := range pendingRewards(banned.Id) {
				assert.Equal(t, "reversed", reward.Status)
			}

			// Rejecting a held inviter reverses every pending rebate and bonus.
			assert.ErrorIs(t, HoldInviter(inviter.Id, 1, " "), ErrReferralReasonRequired)
			require.NoError(t, HoldInviter(inviter.Id, 1, "manual review"))
			rejected := register("inv-rejected", inviter.Id, RegistrationRiskGranted)
			require.NoError(t, db.Create(&ReferralReward{TopUpID: 9001, InviterID: inviter.Id, InviteeID: rejected.Id, Quota: 7, Status: "pending", AvailableAt: 1}).Error)
			reversed, err := RejectInviterRewards(inviter.Id, 1, "farmed accounts")
			require.NoError(t, err)
			assert.Equal(t, int64(3), reversed)
			for _, reward := range pendingRewards(rejected.Id) {
				assert.Equal(t, "reversed", reward.Status)
			}
			require.NoError(t, ReleaseInviter(inviter.Id, 1))
			_, err = RejectInviterRewards(inviter.Id, 1, "again")
			assert.ErrorIs(t, err, ErrInviterNotHeld)

			// A credited inviter bonus can be taken back from the affiliate balance.
			before := reload(inviter.Id)
			require.NoError(t, ReverseInviteReward(rewards[1].ID, 1, "farmed"))
			require.NoError(t, ReverseInviteReward(rewards[1].ID, 1, "duplicate"))
			after := reload(inviter.Id)
			assert.Equal(t, before.AffQuota-3, after.AffQuota)
			assert.Equal(t, before.AffCount-1, after.AffCount)

			// A withheld OAuth sign-up records the link without paying, so the
			// external account cannot claim the bonus later on another user.
			oauthUser := register("inv-oauth", 0, RegistrationRiskWithheld)
			require.NoError(t, db.Transaction(func(tx *gorm.DB) error {
				quota, err := oauthUser.ClaimSignupOAuthBindRewardWithTx(tx, "github", "gh-1")
				assert.Zero(t, quota)
				return err
			}))
			require.NoError(t, db.Transaction(func(tx *gorm.DB) error {
				quota, err := ClaimOAuthBindRewardWithTx(tx, "github", "gh-1", granted.Id)
				assert.Zero(t, quota)
				return err
			}))
			assert.Zero(t, reload(oauthUser.Id).Quota)
		})
	}
}
