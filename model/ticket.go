package model

import (
	"encoding/json"
	"errors"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"gorm.io/gorm"
)

const (
	TicketTrialQuota       = "trial_quota"
	TicketAgentApplication = "agent_application"

	TicketPending  = "pending"
	TicketApproved = "approved"
	TicketRejected = "rejected"
)

var (
	ErrTicketProcessed         = errors.New("ticket already processed")
	ErrTicketRevokeUnavailable = errors.New("ticket approval cannot be revoked safely")
)

// Type and ID together identify a ticket. Each workflow owns its state and
// exposes only the fields needed by the administrator.
type Ticket struct {
	Type        string          `json:"type"`
	ID          int             `json:"id"`
	UserID      int             `json:"user_id"`
	Username    string          `json:"username"`
	Email       string          `json:"email"`
	IP          string          `json:"ip"`
	SubmittedAt int64           `json:"submitted_at"`
	Status      string          `json:"status"`
	Version     int             `json:"version"`
	ReviewerID  int             `json:"reviewer_id"`
	ReviewedAt  int64           `json:"reviewed_at"`
	Reason      string          `json:"reason"`
	CanRevoke   bool            `json:"can_revoke"`
	Details     json.RawMessage `gorm:"type:json" json:"details"`
}

func ListTickets(page *common.PageInfo, kind, status, search string, from, to int64) (int64, error) {
	const fields = "id, user_id, username, ip, submitted_at, status, version, reviewer_id, reviewed_at, reason, "
	trials := DB.Model(&TrialQuotaClaim{}).Where("submitted_at > 0").
		Select(fields + `(status = 'approved' AND reviewer_id > 0 AND EXISTS (
			SELECT 1 FROM trial_quota_grants g WHERE g.claim_id = trial_quota_claims.id AND g.user_id = trial_quota_claims.user_id AND g.amount = trial_quota_claims.amount
		)) AS can_revoke, 'trial_quota' AS type, '' AS keywords,
			json_build_object('amount', amount, 'window_minutes', window_minutes, 'previous_at', previous_at) AS details`)
	agents := DB.Model(&AgentApplication{}).
		Select(fields + `(status = 'approved' AND reviewer_id > 0 AND previous_role > 0 AND approved_domain <> '' AND NOT EXISTS (
			SELECT 1 FROM agent_applications newer WHERE newer.user_id = agent_applications.user_id AND newer.id > agent_applications.id
		)) AS can_revoke, 'agent_application' AS type, concat_ws(' ', previous_domain, subdomain, approved_domain) AS keywords,
			json_build_object('previous_domain', previous_domain, 'subdomain', subdomain, 'approved_domain', approved_domain) AS details`)
	query := DB.Table("(? UNION ALL ?) AS tickets", trials, agents)
	var pending, total int64
	if err := query.Session(&gorm.Session{}).Where("status = ?", TicketPending).Count(&pending).Error; err != nil || page == nil {
		return pending, err
	}
	// The application snapshots contain masked addresses. Admins see the current account email.
	applicants := DB.Model(&User{}).Select("id AS applicant_id, email")
	query = query.Joins("LEFT JOIN (?) AS applicants ON applicants.applicant_id = tickets.user_id", applicants)
	if kind != "" {
		query = query.Where("type = ?", kind)
	}
	if status != "" {
		query = query.Where("status = ?", status)
	}
	if search != "" {
		term := "%" + search + "%"
		query = query.Where("username ILIKE ? OR ip ILIKE ? OR email ILIKE ? OR id::text = ? OR keywords ILIKE ?", term, term, term, strings.TrimPrefix(search, "#"), term)
	}
	if from > 0 {
		query = query.Where("submitted_at >= ?", from)
	}
	if to > 0 {
		query = query.Where("submitted_at < ?", to)
	}
	if err := query.Count(&total).Error; err != nil {
		return 0, err
	}
	var items []Ticket
	if err := query.Select("tickets.*, applicants.email").Order("submitted_at DESC, id DESC, type").Limit(page.PageSize).Offset(page.GetStartIdx()).Find(&items).Error; err != nil {
		return 0, err
	}
	page.SetTotal(int(total))
	page.SetItems(items)
	return pending, nil
}
