package model

import (
	"errors"
	"strings"
	"unicode/utf8"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/logger"
	"github.com/QuantumNous/new-api/setting/operation_setting"
	"gorm.io/gorm"
)

// Invitation bonus kinds: the invitee bonus lands in the invitee's wallet,
// the inviter bonus in the inviter's affiliate balance (aff_quota).
const (
	InviteRewardKindInvitee = "invitee"
	InviteRewardKindInviter = "inviter"
)

// Referral holds. A held inviter receives nothing pending (top-up rebates,
// invitation bonuses, and the invitee bonuses of the people they invited)
// and cannot transfer aff_quota until an administrator releases them.
const (
	ReferralHoldHeld     = "held"
	ReferralHoldReleased = "released"
)

// InviteReward is the ledger of one-time invitation bonuses. They are paid
// after the referral delay, so an administrator can disable farmed accounts
// or hold their inviter before anything is credited.
type InviteReward struct {
	ID            int    `json:"id"`
	InviterID     int    `json:"inviter_id" gorm:"index"`
	InviteeID     int    `json:"invitee_id" gorm:"uniqueIndex:idx_invite_reward_invitee_kind,priority:1"`
	BeneficiaryID int    `json:"beneficiary_id" gorm:"index"`
	Kind          string `json:"kind" gorm:"type:varchar(20);uniqueIndex:idx_invite_reward_invitee_kind,priority:2"`
	Quota         int    `json:"quota"`
	Status        string `json:"status" gorm:"type:varchar(20);index:idx_invite_reward_due,priority:1"`
	CreatedAt     int64  `json:"created_at"`
	AvailableAt   int64  `json:"available_at" gorm:"index:idx_invite_reward_due,priority:2"`
	CreditedAt    int64  `json:"credited_at"`
	ReversedAt    int64  `json:"reversed_at"`
	Reason        string `json:"reason" gorm:"type:varchar(500)"`
	OperatorID    int    `json:"operator_id"`
}

type ReferralHold struct {
	ID            int    `json:"id"`
	InviterID     int    `json:"inviter_id" gorm:"uniqueIndex"`
	Status        string `json:"status" gorm:"type:varchar(20);index"`
	RiskyInvitees int    `json:"risky_invitees"`
	Reason        string `json:"reason" gorm:"type:varchar(500)"`
	CreatedAt     int64  `json:"created_at"`
	UpdatedAt     int64  `json:"updated_at"`
	ReviewedAt    int64  `json:"reviewed_at"`
	OperatorID    int    `json:"operator_id"`
}

var ErrReferralHeld = common.NewMessage("Invitation rewards are under review, affiliate transfers are paused")
var ErrReferralReasonRequired = common.NewMessage("A reason of at most 500 characters is required")
var ErrInviterNotHeld = common.NewMessage("This inviter is not on hold")

// HeldInviterIDs is a subquery of every inviter currently held.
func HeldInviterIDs(db *gorm.DB) *gorm.DB {
	return db.Model(&ReferralHold{}).Select("inviter_id").Where("status = ?", ReferralHoldHeld)
}

func isInviterHeldWithTx(tx *gorm.DB, inviterID int) (bool, error) {
	var count int64
	err := tx.Model(&ReferralHold{}).Where("inviter_id = ? AND status = ?", inviterID, ReferralHoldHeld).Count(&count).Error
	return count > 0, err
}

func IsInviterHeld(inviterID int) (bool, error) {
	return isInviterHeldWithTx(DB, inviterID)
}

// createInviteRewardsWithTx records the pending invitation bonuses of a new
// account. Accounts that are not eligible for registration bonuses get none.
func (user *User) createInviteRewardsWithTx(tx *gorm.DB, inviterID int) error {
	if inviterID == 0 || !user.RegistrationRewardEligible || !operation_setting.IsPaymentComplianceConfirmed() {
		return nil
	}
	now := common.GetTimestamp()
	availableAt := now + int64(max(operation_setting.GetReferralSetting().DelayHours, 0))*3600
	rewards := make([]InviteReward, 0, 2)
	if quota := common.QuotaForInvitee; quota > 0 {
		rewards = append(rewards, InviteReward{InviterID: inviterID, InviteeID: user.Id, BeneficiaryID: user.Id, Kind: InviteRewardKindInvitee, Quota: quota})
	}
	if quota := common.QuotaForInviter; quota > 0 {
		rewards = append(rewards, InviteReward{InviterID: inviterID, InviteeID: user.Id, BeneficiaryID: inviterID, Kind: InviteRewardKindInviter, Quota: quota})
	}
	if len(rewards) == 0 {
		return nil
	}
	for i := range rewards {
		rewards[i].Status, rewards[i].CreatedAt, rewards[i].AvailableAt = "pending", now, availableAt
	}
	return tx.Create(&rewards).Error
}

// holdRiskyInviterWithTx holds an inviter once enough invitees withheld by
// enforced risk control registered inside the window. Invitees reviewed
// before the last release do not count again.
func holdRiskyInviterWithTx(tx *gorm.DB, inviterID int, now int64) error {
	setting := operation_setting.GetRegistrationRiskSetting()
	if setting.InviterRiskyInvitees <= 0 {
		return nil
	}
	var hold ReferralHold
	found := true
	if err := tx.Where("inviter_id = ?", inviterID).First(&hold).Error; err != nil {
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}
		found = false
	}
	since := now - int64(setting.InviterWindowHours)*3600
	if found && hold.Status == ReferralHoldReleased && hold.ReviewedAt >= since {
		since = hold.ReviewedAt + 1
	}
	var risky int64
	if err := tx.Model(&RegistrationRisk{}).
		Where("inviter_id = ? AND user_id > 0 AND mode = ? AND decision IN ? AND created_at >= ?",
			inviterID, operation_setting.RegistrationRiskModeEnforce, []string{RegistrationRiskWithheld, RegistrationRiskBlocked}, since).
		Count(&risky).Error; err != nil {
		return err
	}
	if risky < int64(setting.InviterRiskyInvitees) {
		return nil
	}
	reason := "high-risk invitees within the review window"
	if !found {
		return tx.Create(&ReferralHold{InviterID: inviterID, Status: ReferralHoldHeld, RiskyInvitees: int(risky), Reason: reason, CreatedAt: now, UpdatedAt: now}).Error
	}
	return tx.Model(&hold).Updates(map[string]any{"status": ReferralHoldHeld, "risky_invitees": risky, "reason": reason, "updated_at": now}).Error
}

// HoldInviter puts an inviter on hold by hand.
func HoldInviter(inviterID, operatorID int, reason string) error {
	reason = strings.TrimSpace(reason)
	if reason == "" || utf8.RuneCountInString(reason) > 500 {
		return ErrReferralReasonRequired
	}
	now := common.GetTimestamp()
	return DB.Transaction(func(tx *gorm.DB) error {
		var count int64
		if err := tx.Model(&User{}).Where("id = ?", inviterID).Count(&count).Error; err != nil {
			return err
		}
		if count == 0 {
			return common.NewMessage("User does not exist")
		}
		var hold ReferralHold
		err := tx.Where("inviter_id = ?", inviterID).First(&hold).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return tx.Create(&ReferralHold{InviterID: inviterID, Status: ReferralHoldHeld, Reason: reason, CreatedAt: now, UpdatedAt: now, OperatorID: operatorID}).Error
		}
		if err != nil {
			return err
		}
		return tx.Model(&hold).Updates(map[string]any{"status": ReferralHoldHeld, "reason": reason, "updated_at": now, "operator_id": operatorID}).Error
	})
}

// ReleaseInviter ends a hold; the worker then pays every reward that is due.
func ReleaseInviter(inviterID, operatorID int) error {
	now := common.GetTimestamp()
	result := DB.Model(&ReferralHold{}).Where("inviter_id = ? AND status = ?", inviterID, ReferralHoldHeld).
		Updates(map[string]any{"status": ReferralHoldReleased, "reviewed_at": now, "updated_at": now, "operator_id": operatorID})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return ErrInviterNotHeld
	}
	return nil
}

// RejectInviterRewards reverses every pending top-up rebate and invitation
// bonus of a held inviter, including the invitee bonuses of their invitees.
// The hold stays in place.
func RejectInviterRewards(inviterID, operatorID int, reason string) (int64, error) {
	reason = strings.TrimSpace(reason)
	if reason == "" || utf8.RuneCountInString(reason) > 500 {
		return 0, ErrReferralReasonRequired
	}
	now := common.GetTimestamp()
	var reversed int64
	err := DB.Transaction(func(tx *gorm.DB) error {
		held, err := isInviterHeldWithTx(tx, inviterID)
		if err != nil {
			return err
		}
		if !held {
			return ErrInviterNotHeld
		}
		updates := map[string]any{"status": "reversed", "reversed_at": now, "reason": reason, "operator_id": operatorID}
		invites := tx.Model(&InviteReward{}).Where("inviter_id = ? AND status = ?", inviterID, "pending").Updates(updates)
		if invites.Error != nil {
			return invites.Error
		}
		rebates := tx.Model(&ReferralReward{}).Where("inviter_id = ? AND status = ?", inviterID, "pending").Updates(updates)
		if rebates.Error != nil {
			return rebates.Error
		}
		reversed = invites.RowsAffected + rebates.RowsAffected
		return tx.Model(&ReferralHold{}).Where("inviter_id = ?", inviterID).Updates(map[string]any{"reviewed_at": now, "updated_at": now, "operator_id": operatorID}).Error
	})
	return reversed, err
}

// CreditInviteReward pays one due invitation bonus. It skips held inviters
// and reverses the bonus when the invitee or the beneficiary was disabled or
// deleted, so banning a farmed invitee before the delay ends cancels both.
func CreditInviteReward(id int, now int64) error {
	var reward InviteReward
	credited := false
	err := DB.Transaction(func(tx *gorm.DB) error {
		if err := lockForUpdate(tx).First(&reward, id).Error; err != nil {
			return err
		}
		if reward.Status != "pending" || reward.AvailableAt > now {
			return nil
		}
		held, err := isInviterHeldWithTx(tx, reward.InviterID)
		if err != nil || held {
			return err
		}
		// The invitee bonus depends only on the invitee; the inviter bonus also
		// needs the invitee to still be a live account.
		var enabled int64
		accounts := []int{reward.InviteeID}
		if reward.BeneficiaryID != reward.InviteeID {
			accounts = append(accounts, reward.BeneficiaryID)
		}
		if err := tx.Model(&User{}).Where("id IN ? AND status = ?", accounts, common.UserStatusEnabled).Count(&enabled).Error; err != nil {
			return err
		}
		if enabled != int64(len(accounts)) {
			return tx.Model(&reward).Where("status = ?", "pending").
				Updates(map[string]any{"status": "reversed", "reversed_at": now, "reason": "account disabled or deleted"}).Error
		}
		result := tx.Model(&reward).Where("status = ?", "pending").Updates(map[string]any{"status": "credited", "credited_at": now})
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected != 1 {
			return nil
		}
		if reward.Kind == InviteRewardKindInvitee {
			if err := creditTopUpQuota(tx, reward.BeneficiaryID, reward.Quota, nil); err != nil {
				return err
			}
		} else {
			affected := tx.Model(&User{}).Where("id = ? AND aff_quota <= ?", reward.BeneficiaryID, common.MaxWalletQuota-reward.Quota).Updates(map[string]any{
				"aff_count":   gorm.Expr("aff_count + ?", 1),
				"aff_quota":   gorm.Expr("aff_quota + ?", reward.Quota),
				"aff_history": gorm.Expr("aff_history + ?", reward.Quota),
			})
			if affected.Error != nil {
				return affected.Error
			}
			if affected.RowsAffected != 1 {
				return ErrWalletQuotaLimitExceeded
			}
		}
		credited = true
		return nil
	})
	if err != nil || !credited {
		return err
	}
	quota := logger.FormatQuota(reward.Quota)
	if reward.Kind == InviteRewardKindInvitee {
		syncCreditUserQuotaCache(reward.BeneficiaryID, reward.Quota, "invitation bonus")
		RecordLog(reward.BeneficiaryID, LogTypeSystem, common.NewMessage("Invitation code bonus {{quota}}", map[string]any{"quota": quota}))
	} else {
		RecordLog(reward.BeneficiaryID, LogTypeSystem, common.NewMessage("Bonus for inviting a user {{quota}}", map[string]any{"quota": quota}))
	}
	return nil
}

// ReverseInviteReward cancels a pending bonus, or takes back a credited one.
// A spent invitee bonus becomes wallet debt and a transferred inviter bonus
// becomes negative aff_quota, so it cannot escape reversal by being spent.
func ReverseInviteReward(id, operatorID int, reason string) error {
	reason = strings.TrimSpace(reason)
	if reason == "" || utf8.RuneCountInString(reason) > 500 {
		return ErrReferralReasonRequired
	}
	var reward InviteReward
	debited := false
	err := DB.Transaction(func(tx *gorm.DB) error {
		if err := lockForUpdate(tx).First(&reward, id).Error; err != nil {
			return err
		}
		if reward.Status == "reversed" {
			return nil
		}
		wasCredited := reward.Status == "credited"
		result := tx.Model(&reward).Where("status = ?", reward.Status).
			Updates(map[string]any{"status": "reversed", "reversed_at": common.GetTimestamp(), "reason": reason, "operator_id": operatorID})
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected != 1 || !wasCredited {
			return nil
		}
		if reward.Kind == InviteRewardKindInvitee {
			result = tx.Model(&User{}).Where("id = ? AND quota >= ?", reward.BeneficiaryID, -common.MaxWalletQuota+reward.Quota).
				Update("quota", gorm.Expr("quota - ?", reward.Quota))
		} else {
			result = tx.Model(&User{}).Where("id = ? AND aff_quota >= ?", reward.BeneficiaryID, -common.MaxWalletQuota+reward.Quota).Updates(map[string]any{
				"aff_count":   gorm.Expr("aff_count - ?", 1),
				"aff_quota":   gorm.Expr("aff_quota - ?", reward.Quota),
				"aff_history": gorm.Expr("aff_history - ?", reward.Quota),
			})
		}
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected != 1 {
			return ErrWalletQuotaLimitExceeded
		}
		debited = reward.Kind == InviteRewardKindInvitee
		return nil
	})
	if err == nil && debited {
		if cacheErr := cacheIncrUserQuota(reward.BeneficiaryID, -int64(reward.Quota)); cacheErr != nil {
			common.SysError("invitation reversal cache: " + cacheErr.Error())
		}
	}
	return err
}

// ReferralHoldView is one row of the held-inviter review list.
type ReferralHoldView struct {
	ReferralHold
	Username       string `json:"username"`
	PendingQuota   int64  `json:"pending_quota"`
	PendingRewards int64  `json:"pending_rewards"`
}

// ListReferralHolds returns holds with what each inviter has pending, across
// top-up rebates and invitation bonuses (including their invitees' bonuses).
func ListReferralHolds(status string, startIdx, num int) ([]ReferralHoldView, int64, error) {
	query := DB.Model(&ReferralHold{})
	if status != "" {
		query = query.Where("status = ?", status)
	}
	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var holds []ReferralHold
	if err := query.Order("updated_at desc, id desc").Offset(startIdx).Limit(num).Find(&holds).Error; err != nil {
		return nil, 0, err
	}
	views := make([]ReferralHoldView, len(holds))
	if len(holds) == 0 {
		return views, total, nil
	}
	inviterIDs := make([]int, len(holds))
	for i, hold := range holds {
		inviterIDs[i] = hold.InviterID
	}
	type pendingRow struct {
		InviterID int   `gorm:"column:inviter_id"`
		Quota     int64 `gorm:"column:quota"`
		Count     int64 `gorm:"column:count"`
	}
	pending := make(map[int]pendingRow, len(holds))
	for _, ledger := range []any{&ReferralReward{}, &InviteReward{}} {
		var rows []pendingRow
		if err := DB.Model(ledger).Select("inviter_id, COALESCE(SUM(quota), 0) AS quota, COUNT(*) AS count").
			Where("inviter_id IN ? AND status = ?", inviterIDs, "pending").Group("inviter_id").Scan(&rows).Error; err != nil {
			return nil, 0, err
		}
		for _, row := range rows {
			sum := pending[row.InviterID]
			sum.Quota += row.Quota
			sum.Count += row.Count
			pending[row.InviterID] = sum
		}
	}
	var users []User
	if err := DB.Unscoped().Select("id", "username").Where("id IN ?", inviterIDs).Find(&users).Error; err != nil {
		return nil, 0, err
	}
	usernames := make(map[int]string, len(users))
	for _, user := range users {
		usernames[user.Id] = user.Username
	}
	for i, hold := range holds {
		views[i] = ReferralHoldView{
			ReferralHold:   hold,
			Username:       usernames[hold.InviterID],
			PendingQuota:   pending[hold.InviterID].Quota,
			PendingRewards: pending[hold.InviterID].Count,
		}
	}
	return views, total, nil
}

// HeldInviterIDsAmong returns which of the given inviters are held, so a
// ledger page can mark their pending rows as frozen.
func HeldInviterIDsAmong(inviterIDs []int) ([]int, error) {
	held := []int{}
	if len(inviterIDs) == 0 {
		return held, nil
	}
	err := DB.Model(&ReferralHold{}).Where("inviter_id IN ? AND status = ?", inviterIDs, ReferralHoldHeld).Pluck("inviter_id", &held).Error
	return held, err
}
