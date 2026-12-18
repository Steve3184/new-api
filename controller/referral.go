package controller

import (
	"strconv"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/setting/operation_setting"
	"github.com/gin-gonic/gin"
)

func GetReferralRewards(c *gin.Context)      { listReferralRewards(c, false) }
func AdminGetReferralRewards(c *gin.Context) { listReferralRewards(c, true) }

func listReferralRewards(c *gin.Context, admin bool) {
	page := common.GetPageQuery(c)
	query := model.DB.Model(&model.ReferralReward{})
	if !admin {
		query = query.Where("inviter_id = ?", c.GetInt("id"))
	}
	if status := c.Query("status"); status != "" {
		query = query.Where("status = ?", status)
	}
	if admin {
		for _, field := range []string{"inviter_id", "invitee_id"} {
			if value := c.Query(field); value != "" {
				id, err := strconv.Atoi(value)
				if err != nil || id <= 0 {
					common.ApiErrorMsg(c, "invalid user ID")
					return
				}
				query = query.Where(field+" = ?", id)
			}
		}
		if tradeNo := c.Query("trade_no"); tradeNo != "" {
			query = query.Where("trade_no = ?", tradeNo)
		}
	}
	var total int64
	if err := query.Count(&total).Error; err != nil {
		common.ApiError(c, err)
		return
	}
	var records []model.ReferralReward
	if err := query.Order("id desc").Offset(page.GetStartIdx()).Limit(page.GetPageSize()).Find(&records).Error; err != nil {
		common.ApiError(c, err)
		return
	}
	// Users receive only their own ledger, without payment identifiers or admin notes.
	if !admin {
		for i := range records {
			records[i].TradeNo = ""
			records[i].Reason = ""
			records[i].OperatorID = 0
			records[i].TopUpID = 0
		}
	}
	totals := []struct {
		Status string `json:"status"`
		Quota  int64  `json:"quota"`
		Count  int64  `json:"count"`
	}{}
	summary := model.DB.Model(&model.ReferralReward{})
	if !admin {
		summary = summary.Where("inviter_id = ?", c.GetInt("id"))
	}
	if err := summary.Select("status, COALESCE(SUM(quota), 0) AS quota, COUNT(*) AS count").Group("status").Scan(&totals).Error; err != nil {
		common.ApiError(c, err)
		return
	}
	inviterIDs := make([]int, len(records))
	for i, record := range records {
		inviterIDs[i] = record.InviterID
	}
	heldInviterIDs, err := model.HeldInviterIDsAmong(inviterIDs)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	rules := operation_setting.GetReferralSetting()
	var invitedUsers int64
	if !admin {
		if err := model.DB.Model(&model.User{}).Where("inviter_id = ?", c.GetInt("id")).Count(&invitedUsers).Error; err != nil {
			common.ApiError(c, err)
			return
		}
	}
	common.ApiSuccess(c, gin.H{"items": records, "total": total, "summary": totals, "rules": rules, "invited_users": invitedUsers, "held_inviter_ids": heldInviterIDs})
}

func AdminReverseReferralReward(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil || id <= 0 {
		common.ApiErrorMsg(c, "invalid reward ID")
		return
	}
	var request struct {
		Reason string `json:"reason"`
	}
	if err := c.ShouldBindJSON(&request); err != nil {
		common.ApiError(c, err)
		return
	}
	if err := model.ReverseReferralReward(id, c.GetInt("id"), request.Reason); err != nil {
		common.ApiError(c, err)
		return
	}
	common.ApiSuccess(c, nil)
}

func GetInviteRewards(c *gin.Context)      { listInviteRewards(c, false) }
func AdminGetInviteRewards(c *gin.Context) { listInviteRewards(c, true) }

// listInviteRewards lists one-time invitation bonuses. Users see the bonuses
// paid to them, without administrator notes.
func listInviteRewards(c *gin.Context, admin bool) {
	page := common.GetPageQuery(c)
	query := model.DB.Model(&model.InviteReward{})
	if !admin {
		query = query.Where("beneficiary_id = ?", c.GetInt("id"))
	}
	if status := c.Query("status"); status != "" {
		query = query.Where("status = ?", status)
	}
	if kind := c.Query("kind"); kind != "" {
		if kind != model.InviteRewardKindInvitee && kind != model.InviteRewardKindInviter {
			common.ApiErrorT(c, "Invalid parameters")
			return
		}
		query = query.Where("kind = ?", kind)
	}
	if admin {
		for _, field := range []string{"inviter_id", "invitee_id"} {
			if value := c.Query(field); value != "" {
				id, err := strconv.Atoi(value)
				if err != nil || id <= 0 {
					common.ApiErrorT(c, "Invalid user ID")
					return
				}
				query = query.Where(field+" = ?", id)
			}
		}
	}
	var total int64
	if err := query.Count(&total).Error; err != nil {
		common.ApiError(c, err)
		return
	}
	var records []model.InviteReward
	if err := query.Order("id desc").Offset(page.GetStartIdx()).Limit(page.GetPageSize()).Find(&records).Error; err != nil {
		common.ApiError(c, err)
		return
	}
	if !admin {
		for i := range records {
			records[i].Reason = ""
			records[i].OperatorID = 0
		}
	}
	totals := []struct {
		Status string `json:"status"`
		Quota  int64  `json:"quota"`
		Count  int64  `json:"count"`
	}{}
	summary := model.DB.Model(&model.InviteReward{})
	if !admin {
		summary = summary.Where("beneficiary_id = ?", c.GetInt("id"))
	}
	if err := summary.Select("status, COALESCE(SUM(quota), 0) AS quota, COUNT(*) AS count").Group("status").Scan(&totals).Error; err != nil {
		common.ApiError(c, err)
		return
	}
	inviterIDs := make([]int, len(records))
	for i, record := range records {
		inviterIDs[i] = record.InviterID
	}
	heldInviterIDs, err := model.HeldInviterIDsAmong(inviterIDs)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	common.ApiSuccess(c, gin.H{"items": records, "total": total, "summary": totals, "held_inviter_ids": heldInviterIDs})
}

func AdminReverseInviteReward(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil || id <= 0 {
		common.ApiErrorT(c, "Invalid parameters")
		return
	}
	var request struct {
		Reason string `json:"reason"`
	}
	if err := c.ShouldBindJSON(&request); err != nil {
		common.ApiErrorT(c, "Invalid parameters")
		return
	}
	if err := model.ReverseInviteReward(id, c.GetInt("id"), request.Reason); err != nil {
		common.ApiError(c, err)
		return
	}
	recordManageAudit(c, "invite_reward.reverse", map[string]any{"id": id})
	common.ApiSuccess(c, nil)
}

func AdminListReferralHolds(c *gin.Context) {
	page := common.GetPageQuery(c)
	status := c.DefaultQuery("status", model.ReferralHoldHeld)
	switch status {
	case model.ReferralHoldHeld, model.ReferralHoldReleased:
	case "all":
		status = ""
	default:
		common.ApiErrorT(c, "Invalid parameters")
		return
	}
	holds, total, err := model.ListReferralHolds(status, page.GetStartIdx(), page.GetPageSize())
	if err != nil {
		common.ApiError(c, err)
		return
	}
	common.ApiSuccess(c, gin.H{"items": holds, "total": total})
}

func AdminHoldInviter(c *gin.Context) {
	var request struct {
		InviterID int    `json:"inviter_id"`
		Reason    string `json:"reason"`
	}
	if err := c.ShouldBindJSON(&request); err != nil || request.InviterID <= 0 {
		common.ApiErrorT(c, "Invalid user ID")
		return
	}
	if err := model.HoldInviter(request.InviterID, c.GetInt("id"), request.Reason); err != nil {
		common.ApiError(c, err)
		return
	}
	recordManageAuditFor(c, request.InviterID, "referral.hold", map[string]any{"inviter_id": request.InviterID})
	common.ApiSuccess(c, nil)
}

func AdminReleaseInviter(c *gin.Context) {
	inviterID, err := strconv.Atoi(c.Param("inviter_id"))
	if err != nil || inviterID <= 0 {
		common.ApiErrorT(c, "Invalid user ID")
		return
	}
	if err := model.ReleaseInviter(inviterID, c.GetInt("id")); err != nil {
		common.ApiError(c, err)
		return
	}
	recordManageAuditFor(c, inviterID, "referral.release", map[string]any{"inviter_id": inviterID})
	common.ApiSuccess(c, nil)
}

func AdminRejectInviterRewards(c *gin.Context) {
	inviterID, err := strconv.Atoi(c.Param("inviter_id"))
	if err != nil || inviterID <= 0 {
		common.ApiErrorT(c, "Invalid user ID")
		return
	}
	var request struct {
		Reason string `json:"reason"`
	}
	if err := c.ShouldBindJSON(&request); err != nil {
		common.ApiErrorT(c, "Invalid parameters")
		return
	}
	reversed, err := model.RejectInviterRewards(inviterID, c.GetInt("id"), request.Reason)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	recordManageAuditFor(c, inviterID, "referral.reject", map[string]any{"inviter_id": inviterID, "count": reversed})
	common.ApiSuccess(c, gin.H{"reversed": reversed})
}
