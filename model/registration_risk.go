package model

import (
	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/setting/operation_setting"
	"gorm.io/gorm"
)

// Registration risk decisions. Withheld accounts are created without any
// sign-up, invitation or OAuth binding bonus; blocked attempts create no
// account and keep a row with user_id 0 so they still count towards the
// IP and subnet velocity checks.
const (
	RegistrationRiskGranted  = "granted"
	RegistrationRiskWithheld = "withheld"
	RegistrationRiskBlocked  = "blocked"
)

// RegistrationRisk is the assessment of one registration attempt. It is
// computed before the account is created, attached to User.RegistrationRisk,
// and stored in the same transaction as the account.
type RegistrationRisk struct {
	Id         int    `json:"id"`
	UserId     int    `json:"user_id" gorm:"index"`
	InviterId  int    `json:"inviter_id" gorm:"index"`
	Method     string `json:"method" gorm:"type:varchar(64)"`
	Ip         string `json:"ip" gorm:"type:varchar(64);index:idx_registration_risk_ip,priority:1"`
	Subnet     string `json:"subnet" gorm:"type:varchar(64);index:idx_registration_risk_subnet,priority:1"`
	Asn        int64  `json:"asn"`
	AsName     string `json:"as_name" gorm:"type:varchar(255)"`
	UsageType  string `json:"usage_type" gorm:"type:varchar(128)"`
	AbuseScore int    `json:"abuse_score"`
	UserAgent  string `json:"user_agent" gorm:"type:varchar(512)"`
	Score      int    `json:"score"`
	Decision   string `json:"decision" gorm:"type:varchar(20);index"`
	Mode       string `json:"mode" gorm:"type:varchar(20)"`
	Signals    string `json:"signals" gorm:"type:text"`
	CreatedAt  int64  `json:"created_at" gorm:"bigint;index;index:idx_registration_risk_ip,priority:2;index:idx_registration_risk_subnet,priority:2"`
}

// RiskSignal is one scored reason, stored as JSON in RegistrationRisk.Signals.
type RiskSignal struct {
	Code   string `json:"code"`
	Points int    `json:"points"`
	Detail string `json:"detail,omitempty"`
}

// WithholdsReward reports whether the assessment is enforced and keeps the
// account from receiving registration bonuses. A nil assessment (risk control
// off, or an account an administrator created) withholds nothing.
func (r *RegistrationRisk) WithholdsReward() bool {
	return r != nil && r.Mode == operation_setting.RegistrationRiskModeEnforce &&
		(r.Decision == RegistrationRiskWithheld || r.Decision == RegistrationRiskBlocked)
}

// Blocks reports whether the attempt must be rejected without an account.
func (r *RegistrationRisk) Blocks() bool {
	return r != nil && r.Mode == operation_setting.RegistrationRiskModeEnforce && r.Decision == RegistrationRiskBlocked
}

// RecordBlockedRegistration stores a rejected attempt.
func RecordBlockedRegistration(risk *RegistrationRisk) error {
	risk.Id, risk.UserId = 0, 0
	if risk.CreatedAt == 0 {
		risk.CreatedAt = common.GetTimestamp()
	}
	return DB.Create(risk).Error
}

// recordRegistrationRiskWithTx stores the assessment of a new account and
// holds the inviter once enough of their recent invitees were withheld.
func (user *User) recordRegistrationRiskWithTx(tx *gorm.DB, inviterId int) error {
	risk := user.RegistrationRisk
	if risk == nil {
		return nil
	}
	risk.Id, risk.UserId, risk.InviterId = 0, user.Id, inviterId
	if risk.CreatedAt == 0 {
		risk.CreatedAt = common.GetTimestamp()
	}
	if err := tx.Create(risk).Error; err != nil {
		return err
	}
	if inviterId == 0 || !risk.WithholdsReward() {
		return nil
	}
	return holdRiskyInviterWithTx(tx, inviterId, risk.CreatedAt)
}

// CountRegistrationsFromIPSince counts accounts registered from ip, including
// deleted ones, plus blocked attempts from it.
func CountRegistrationsFromIPSince(ip string, since int64) (int64, error) {
	var accounts, blocked int64
	if err := DB.Unscoped().Model(&User{}).Where("register_ip = ? AND created_at >= ?", ip, since).Count(&accounts).Error; err != nil {
		return 0, err
	}
	if err := DB.Model(&RegistrationRisk{}).Where("ip = ? AND created_at >= ? AND user_id = 0", ip, since).Count(&blocked).Error; err != nil {
		return 0, err
	}
	return accounts + blocked, nil
}

func CountRegistrationRisksInSubnetSince(subnet string, since int64) (int64, error) {
	var count int64
	err := DB.Model(&RegistrationRisk{}).Where("subnet = ? AND created_at >= ?", subnet, since).Count(&count).Error
	return count, err
}

func CountRegistrationRisksSince(since int64) (int64, error) {
	var count int64
	err := DB.Model(&RegistrationRisk{}).Where("created_at >= ?", since).Count(&count).Error
	return count, err
}

// InviterNetworkIPs returns the inviter's registration IP and the IPs of
// sessions they opened since the given time.
func InviterNetworkIPs(inviterId int, since int64) ([]string, error) {
	var ips []string
	if err := DB.Unscoped().Model(&User{}).Where("id = ? AND register_ip <> ''", inviterId).Pluck("register_ip", &ips).Error; err != nil {
		return nil, err
	}
	var sessionIPs []string
	if err := DB.Model(&UserSession{}).Where("user_id = ? AND created_at >= ?", inviterId, since).Distinct("ip").Pluck("ip", &sessionIPs).Error; err != nil {
		return nil, err
	}
	return append(ips, sessionIPs...), nil
}

// GetRegistrationRisk returns the assessment stored for a user, or nil.
func GetRegistrationRisk(userId int) (*RegistrationRisk, error) {
	var risks []RegistrationRisk
	if err := DB.Where("user_id = ?", userId).Order("id desc").Limit(1).Find(&risks).Error; err != nil {
		return nil, err
	}
	if len(risks) == 0 {
		return nil, nil
	}
	return &risks[0], nil
}

// RegistrationRiskSummary is what the user list shows per account.
type RegistrationRiskSummary struct {
	Score    int    `json:"score"`
	Decision string `json:"decision"`
	Mode     string `json:"mode"`
}

// AttachRegistrationRiskSummaries fills the latest assessment of each user
// on an admin user list page.
func AttachRegistrationRiskSummaries(users []*User) error {
	if len(users) == 0 {
		return nil
	}
	userIDs := make([]int, len(users))
	for i, user := range users {
		userIDs[i] = user.Id
	}
	var risks []RegistrationRisk
	if err := DB.Select("user_id", "score", "decision", "mode").Where("user_id IN ?", userIDs).Order("id").Find(&risks).Error; err != nil {
		return err
	}
	summaries := make(map[int]*RegistrationRiskSummary, len(risks))
	for _, risk := range risks {
		summaries[risk.UserId] = &RegistrationRiskSummary{Score: risk.Score, Decision: risk.Decision, Mode: risk.Mode}
	}
	for _, user := range users {
		user.RegistrationRiskSummary = summaries[user.Id]
	}
	return nil
}
