package service

import (
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
)

const referralWorkerBatch = 100

// Every instance may run this worker: the ledger status and wallet credit are
// committed together. Restarting also picks up overdue pending rewards.
// Rewards of held inviters stay pending until an administrator releases or
// rejects them.
func StartReferralRewardTask() {
	go func() {
		for {
			now := common.GetTimestamp()
			creditDueReferralRewards(now)
			creditDueInviteRewards(now)
			time.Sleep(time.Minute)
		}
	}()
}

func creditDueReferralRewards(now int64) {
	lastID := 0
	for {
		var rewards []model.ReferralReward
		err := model.DB.Where("status = ? AND available_at <= ? AND id > ? AND inviter_id NOT IN (?)", "pending", now, lastID, model.HeldInviterIDs(model.DB)).
			Order("id").Limit(referralWorkerBatch).Find(&rewards).Error
		if err != nil {
			common.SysError("referral worker: " + err.Error())
			return
		}
		for _, reward := range rewards {
			if err := model.CreditReferralReward(reward.ID, now); err != nil {
				common.SysError("referral credit: " + err.Error())
			}
			lastID = reward.ID
		}
		if len(rewards) < referralWorkerBatch {
			return
		}
	}
}

func creditDueInviteRewards(now int64) {
	lastID := 0
	for {
		var rewards []model.InviteReward
		err := model.DB.Where("status = ? AND available_at <= ? AND id > ? AND inviter_id NOT IN (?)", "pending", now, lastID, model.HeldInviterIDs(model.DB)).
			Order("id").Limit(referralWorkerBatch).Find(&rewards).Error
		if err != nil {
			common.SysError("invitation reward worker: " + err.Error())
			return
		}
		for _, reward := range rewards {
			if err := model.CreditInviteReward(reward.ID, now); err != nil {
				common.SysError("invitation reward credit: " + err.Error())
			}
			lastID = reward.ID
		}
		if len(rewards) < referralWorkerBatch {
			return
		}
	}
}
