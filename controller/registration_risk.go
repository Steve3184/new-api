package controller

import (
	"context"
	"errors"
	"net/netip"
	"strconv"
	"strings"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/service"
	"github.com/gin-gonic/gin"
)

// AdminGetUserRegistrationRisk returns the stored registration assessment of
// a user and whether they are held as an inviter.
func AdminGetUserRegistrationRisk(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil || id <= 0 {
		common.ApiErrorT(c, "Invalid user ID")
		return
	}
	user, err := model.GetUserById(id, false)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	if !canManageTargetRole(c.GetInt("role"), user.Role) {
		common.ApiErrorT(c, "No permission to access users of same or higher level")
		return
	}
	risk, err := model.GetRegistrationRisk(id)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	signals := []model.RiskSignal{}
	if risk != nil && risk.Signals != "" {
		if err := common.UnmarshalJsonStr(risk.Signals, &signals); err != nil {
			common.SysError("registration risk signals: " + err.Error())
		}
	}
	held, err := model.IsInviterHeld(id)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	common.ApiSuccess(c, gin.H{"risk": risk, "signals": signals, "inviter_held": held})
}

func GetRegistrationRiskStatus(c *gin.Context) {
	common.ApiSuccess(c, service.GetRegistrationRiskStatus())
}

// UpdateRegistrationRiskASN downloads the IP2Location ASN database now and
// returns the refreshed status.
func UpdateRegistrationRiskASN(c *gin.Context) {
	ctx, cancel := context.WithTimeout(c.Request.Context(), 3*time.Minute)
	defer cancel()
	if err := service.UpdateIP2LocationASN(ctx); err != nil {
		var message *common.Message
		if errors.As(err, &message) {
			common.ApiError(c, err)
			return
		}
		common.ApiError(c, common.NewMessage("IP2Location update failed: {{error}}", map[string]any{"error": err.Error()}))
		return
	}
	recordManageAudit(c, "option.ip2location_update", nil)
	common.ApiSuccess(c, service.GetRegistrationRiskStatus())
}

// TestRegistrationRiskIP scores an IP with the current settings so the
// operator can see the signals before enforcing them.
func TestRegistrationRiskIP(c *gin.Context) {
	var request struct {
		IP string `json:"ip"`
	}
	if err := c.ShouldBindJSON(&request); err != nil {
		common.ApiErrorT(c, "Invalid parameters")
		return
	}
	addr, err := netip.ParseAddr(strings.TrimSpace(request.IP))
	if err != nil {
		common.ApiErrorT(c, "Enter a valid IPv4 or IPv6 address")
		return
	}
	risk, signals := service.PreviewRegistrationIP(c.Request.Context(), addr.Unmap().String())
	common.ApiSuccess(c, gin.H{"risk": risk, "signals": signals})
}
