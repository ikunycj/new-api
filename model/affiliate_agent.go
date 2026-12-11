package model

import (
	"strconv"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type AgentInvitedUser struct {
	ID          int    `json:"id"`
	Username    string `json:"username"`
	DisplayName string `json:"display_name"`
	CreatedAt   int64  `json:"created_at"`
}

func GetAgentInvitedUsers(agentID int, keyword string, offset, limit int) ([]AgentInvitedUser, int64, error) {
	query := DB.Model(&User{}).
		Joins("LEFT JOIN affiliate_referrals AS referral ON referral.invitee_user_id = users.id").
		Where("COALESCE(NULLIF(referral.inviter_user_id, 0), users.inviter_id) = ?", agentID)
	if keyword = strings.TrimSpace(keyword); keyword != "" {
		pattern, err := sanitizeLikePattern(strings.ToLower(keyword))
		if err != nil {
			return nil, 0, err
		}
		pattern = "%" + pattern + "%"
		filter := "LOWER(users.username) LIKE ? ESCAPE '!' OR LOWER(users.display_name) LIKE ? ESCAPE '!'"
		args := []any{pattern, pattern}
		if id, err := strconv.Atoi(keyword); err == nil {
			filter += " OR users.id = ?"
			args = append(args, id)
		}
		query = query.Where("("+filter+")", args...)
	}
	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	items := make([]AgentInvitedUser, 0)
	err := query.Select("users.id, users.username, users.display_name, users.created_at").
		Order("users.id DESC").Offset(offset).Limit(limit).Scan(&items).Error
	return items, total, err
}

// SetUserRoleWithTx serializes role changes with edits in the affiliate agent list.
func SetUserRoleWithTx(tx *gorm.DB, user *User, role int, operatorID int) error {
	priorRole := user.Role
	result := tx.Model(user).Where("role = ?", priorRole).Update("role", role)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected != 1 {
		return gorm.ErrRecordNotFound
	}
	if role == common.RoleAgent {
		override := AffiliateUserOverride{UserID: user.Id, UpdatedBy: operatorID}
		return tx.Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "user_id"}}, DoNothing: true}).Create(&override).Error
	}
	if priorRole == common.RoleAgent || role == common.RoleCommonUser {
		return removeAffiliateMembershipWithTx(tx, user.Id)
	}
	return nil
}

func removeAffiliateMembershipWithTx(tx *gorm.DB, userID int) error {
	if err := tx.Where("child_user_id = ? OR parent_user_id = ?", userID, userID).
		Delete(&AffiliateSubAgent{}).Error; err != nil {
		return err
	}
	return tx.Where("user_id = ?", userID).Delete(&AffiliateUserOverride{}).Error
}

func backfillAffiliateAgentRoles() error {
	return DB.Model(&User{}).Where("role = ? AND id IN (?)", common.RoleCommonUser,
		DB.Model(&AffiliateUserOverride{}).Select("user_id")).Update("role", common.RoleAgent).Error
}
