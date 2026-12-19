package model

import (
	"gorm.io/gorm"
)

// MaxUserGroupOverrides bounds the exclusive groups configured for one user.
const MaxUserGroupOverrides = 200

// UserGroupOverride grants one user a group in addition to the groups their
// user group allows. A non-nil Ratio replaces the group ratio that user pays
// in the group, including any special ratio set for their user group; a nil
// Ratio keeps the ratio the user would otherwise pay.
type UserGroupOverride struct {
	Id int `json:"id" gorm:"primaryKey"`
	// The composite index is named after the table, so prefixed test tables
	// never share an index name in one PostgreSQL schema.
	UserId    int      `json:"user_id" gorm:"not null;uniqueIndex:,composite:user_group,priority:1"`
	Group     string   `json:"group" gorm:"column:group;type:varchar(64);not null;uniqueIndex:,composite:user_group,priority:2"`
	Ratio     *float64 `json:"ratio"`
	CreatedAt int64    `json:"created_at" gorm:"autoCreateTime"`
	UpdatedAt int64    `json:"updated_at" gorm:"autoUpdateTime"`
}

func (UserGroupOverride) TableName() string {
	return "user_group_overrides"
}

// GetUserGroupOverrides returns the exclusive groups of a user in the order
// they were configured.
func GetUserGroupOverrides(userID int) ([]UserGroupOverride, error) {
	if userID <= 0 {
		return nil, nil
	}
	var overrides []UserGroupOverride
	err := DB.Where("user_id = ?", userID).Order("id").Find(&overrides).Error
	return overrides, err
}

// GetUserGroupOverrideRatio returns the exclusive ratio a user has in a group,
// or nil when the user has none there.
func GetUserGroupOverrideRatio(userID int, group string) (*float64, error) {
	if userID <= 0 || group == "" {
		return nil, nil
	}
	var overrides []UserGroupOverride
	// Struct conditions quote the reserved "group" column for every dialect.
	err := DB.Where(&UserGroupOverride{UserId: userID, Group: group}).Limit(1).Find(&overrides).Error
	if err != nil || len(overrides) == 0 {
		return nil, err
	}
	return overrides[0].Ratio, nil
}

// ReplaceUserGroupOverrides atomically replaces the exclusive groups of a user
// and returns the list it replaced. A failed write keeps the previous list.
func ReplaceUserGroupOverrides(userID int, overrides []UserGroupOverride) ([]UserGroupOverride, error) {
	var previous []UserGroupOverride
	err := DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("user_id = ?", userID).Order("id").Find(&previous).Error; err != nil {
			return err
		}
		if err := tx.Where("user_id = ?", userID).Delete(&UserGroupOverride{}).Error; err != nil {
			return err
		}
		if len(overrides) == 0 {
			return nil
		}
		rows := make([]UserGroupOverride, len(overrides))
		for i, override := range overrides {
			rows[i] = UserGroupOverride{UserId: userID, Group: override.Group, Ratio: override.Ratio}
		}
		return tx.Create(&rows).Error
	})
	return previous, err
}
