package model

import (
	"errors"
	"fmt"
	"math"
	"net/netip"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/logger"
	"gorm.io/gorm"
)

const (
	TrialPending  = "pending"
	TrialApproved = "approved"
	TrialRejected = "rejected"
)

var (
	ErrTrialUnavailable = errors.New("trial quota unavailable")
	ErrTrialProcessed   = errors.New("trial quota request already processed")
	ErrTrialBalance     = errors.New("trial quota exceeds balance limit")
)

// An unsubmitted row is the registration-time entitlement, invisible to the queue.
type TrialQuotaClaim struct {
	ID             int    `json:"id"`
	UserID         int    `gorm:"uniqueIndex;not null" json:"user_id"`
	Amount         int    `gorm:"type:int;not null" json:"amount"`
	ChallengeID    string `json:"-"`
	VerificationID string `json:"-"`
	ExpiresAt      int64  `json:"-"`
	Username       string `json:"username"`
	Email          string `json:"email"`
	IP             string `gorm:"index:idx_trial_ip_time,priority:1" json:"ip"`
	SubmittedAt    int64  `gorm:"index:idx_trial_ip_time,priority:2;index" json:"submitted_at"`
	WindowMinutes  int64  `json:"window_minutes"`
	PreviousAt     int64  `json:"previous_at"`
	Status         string `gorm:"index" json:"status"`
	Version        int    `json:"version"`
	ReviewerID     int    `json:"reviewer_id"`
	ReviewedAt     int64  `json:"reviewed_at"`
	Reason         string `json:"reason"`
}

type TrialQuotaGrant struct {
	ID        int
	UserID    int `gorm:"uniqueIndex;not null"`
	ClaimID   int `gorm:"uniqueIndex;not null"`
	Amount    int
	GrantedAt int64
}

func GetTrialQuota(userID int) (TrialQuotaClaim, bool, error) {
	var claim TrialQuotaClaim
	if err := DB.Where("user_id = ?", userID).Limit(1).Find(&claim).Error; err != nil || claim.ID == 0 || claim.SubmittedAt != 0 {
		return claim, false, err
	}
	var user User
	err := DB.Select("email", "email_verification_id").First(&user, userID).Error
	return claim, user.Email != "" && user.EmailVerificationID != "", err
}

func CreateTrialChallenge(userID int) (TrialQuotaClaim, error) {
	var claim TrialQuotaClaim
	err := DB.Transaction(func(tx *gorm.DB) error {
		if err := lockForUpdate(tx).Where("user_id = ?", userID).First(&claim).Error; err != nil {
			return err
		}
		if claim.SubmittedAt != 0 {
			return ErrTrialProcessed
		}
		var user User
		if err := tx.First(&user, userID).Error; err != nil {
			return err
		}
		if user.Status != common.UserStatusEnabled || user.Email == "" || user.EmailVerificationID == "" {
			return ErrTrialUnavailable
		}
		claim.VerificationID = user.EmailVerificationID
		claim.ChallengeID = common.GetUUID()
		claim.ExpiresAt = common.GetTimestamp() + 300
		return tx.Save(&claim).Error
	})
	return claim, err
}

func (claim *TrialQuotaClaim) ValidChallenge(id string) bool {
	return id != "" && claim.ChallengeID == id && claim.ExpiresAt > common.GetTimestamp()
}

func SubmitTrialQuota(userID int, challengeID, ip string) (TrialQuotaClaim, bool, error) {
	var claim TrialQuotaClaim
	var created bool
	err := DB.Transaction(func(tx *gorm.DB) error {
		if err := lockForUpdate(tx).Where("user_id = ?", userID).First(&claim).Error; err != nil {
			return err
		}
		if claim.SubmittedAt != 0 {
			return nil
		}
		addr, err := netip.ParseAddr(ip)
		if err != nil {
			return ErrTrialUnavailable
		}
		claim.IP = addr.WithZone("").Unmap().String()
		// Serialize first submissions from a shared address, separate from registration locks.
		const trialIPNamespace = 0x54524941
		if err := tx.Exec("SELECT pg_advisory_xact_lock(?, hashtext(?))", trialIPNamespace, claim.IP).Error; err != nil {
			return err
		}
		var user User
		if err := lockForUpdate(tx).First(&user, userID).Error; err != nil {
			return err
		}
		if !claim.ValidChallenge(challengeID) || user.EmailVerificationID != claim.VerificationID || user.EmailVerificationID == "" || user.Email == "" || user.Status != common.UserStatusEnabled {
			return ErrTrialUnavailable
		}
		common.OptionMapRWMutex.RLock()
		claim.WindowMinutes = newUserQuotaIPWindowMinutes
		common.OptionMapRWMutex.RUnlock()
		claim.SubmittedAt = common.GetTimestamp()
		claim.Username, claim.Email = user.Username, common.MaskEmail(user.Email)
		claim.ChallengeID, claim.VerificationID, claim.ExpiresAt = "", "", 0
		claim.Version = 1
		claim.Status = TrialPending
		if claim.WindowMinutes > 0 {
			var previous TrialQuotaClaim
			err = tx.Select("submitted_at").Where("ip = ? AND submitted_at > ? AND user_id <> ?", claim.IP, claim.SubmittedAt-claim.WindowMinutes*60, userID).Order("submitted_at DESC").Limit(1).Find(&previous).Error
			if err != nil {
				return err
			}
			claim.PreviousAt = previous.SubmittedAt
		}
		if claim.PreviousAt == 0 {
			if err := claim.grant(tx, &user); err != nil {
				return err
			}
		}
		created = true
		return tx.Save(&claim).Error
	})
	if err != nil {
		return TrialQuotaClaim{}, false, err
	}
	if created && claim.Status == TrialApproved {
		claim.afterGrant()
	}
	return claim, created, nil
}

func DecideTrialQuota(id, version, adminID int, decision, reason string) error {
	reason = strings.TrimSpace(reason)
	if adminID <= 0 || (decision != TrialApproved && decision != TrialRejected) || (decision == TrialRejected && reason == "") {
		return ErrTrialUnavailable
	}
	var claim TrialQuotaClaim
	err := DB.Transaction(func(tx *gorm.DB) error {
		if err := lockForUpdate(tx).First(&claim, id).Error; err != nil {
			return err
		}
		if claim.Status != TrialPending || claim.Version != version {
			return ErrTrialProcessed
		}
		claim.Version++
		claim.ReviewerID = adminID
		if decision == TrialRejected {
			claim.Status, claim.Reason, claim.ReviewedAt = TrialRejected, reason, common.GetTimestamp()
		} else {
			var user User
			if err := lockForUpdate(tx).First(&user, claim.UserID).Error; err != nil {
				return err
			}
			if user.Status != common.UserStatusEnabled || user.Email == "" || user.EmailVerificationID == "" {
				return ErrTrialUnavailable
			}
			if err := claim.grant(tx, &user); err != nil {
				return err
			}
		}
		return tx.Save(&claim).Error
	})
	if err == nil && claim.Status == TrialApproved {
		claim.afterGrant()
	}
	return err
}

// The caller holds both the claim and user row locks until the decision commits.
func (claim *TrialQuotaClaim) grant(tx *gorm.DB, user *User) error {
	if claim.Amount <= 0 || claim.Amount > math.MaxInt32 || user.Quota > math.MaxInt32-claim.Amount {
		return ErrTrialBalance
	}
	claim.ReviewedAt, claim.Status = common.GetTimestamp(), TrialApproved
	if err := tx.Create(&TrialQuotaGrant{UserID: user.Id, ClaimID: claim.ID, Amount: claim.Amount, GrantedAt: claim.ReviewedAt}).Error; err != nil {
		return err
	}
	return tx.Model(user).UpdateColumn("quota", gorm.Expr("quota + ?", claim.Amount)).Error
}

func (claim *TrialQuotaClaim) afterGrant() {
	if err := InvalidateUserCache(claim.UserID); err != nil {
		common.SysError("trial quota cache: " + err.Error())
	}
	RecordLog(claim.UserID, LogTypeSystem, fmt.Sprintf("新用户体验额度到账 %s (#%d)", logger.LogQuota(claim.Amount), claim.ID))
}

func ListTrialTickets(page *common.PageInfo, status, search string, from, to int64) (int64, error) {
	var pending, total int64
	if err := DB.Model(&TrialQuotaClaim{}).Where("status = ?", TrialPending).Count(&pending).Error; err != nil {
		return 0, err
	}
	if page == nil {
		return pending, nil
	}
	query := DB.Model(&TrialQuotaClaim{}).Where("submitted_at > 0")
	if status != "" {
		query = query.Where("status = ?", status)
	}
	if search != "" {
		term := "%" + search + "%"
		query = query.Where("username ILIKE ? OR ip ILIKE ? OR email ILIKE ? OR id::text = ?", term, term, term, strings.TrimPrefix(search, "#"))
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
	var items []TrialQuotaClaim
	if err := query.Order("submitted_at DESC, id DESC").Limit(page.PageSize).Offset(page.GetStartIdx()).Find(&items).Error; err != nil {
		return 0, err
	}
	page.SetTotal(int(total))
	page.SetItems(items)
	return pending, nil
}
