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

var (
	ErrTrialUnavailable   = errors.New("trial quota unavailable")
	ErrTrialBalance       = errors.New("trial quota exceeds balance limit")
	ErrTrialRevokeBalance = errors.New("trial quota has already been spent")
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
			return ErrTicketProcessed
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
		claim.Status = TicketPending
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
	if created && claim.Status == TicketApproved {
		claim.afterGrant()
	}
	return claim, created, nil
}

func DecideTrialQuota(id, version, adminID int, decision, reason string) error {
	reason = strings.TrimSpace(reason)
	if adminID <= 0 || (decision != TicketApproved && decision != TicketRejected) || (decision == TicketRejected && reason == "") {
		return ErrTrialUnavailable
	}
	var claim TrialQuotaClaim
	err := DB.Transaction(func(tx *gorm.DB) error {
		if err := lockForUpdate(tx).First(&claim, id).Error; err != nil {
			return err
		}
		if claim.Status != TicketPending || claim.Version != version {
			return ErrTicketProcessed
		}
		claim.Version++
		claim.ReviewerID = adminID
		if decision == TicketRejected {
			claim.Status, claim.Reason, claim.ReviewedAt = TicketRejected, reason, common.GetTimestamp()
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
	if err == nil && claim.Status == TicketApproved {
		claim.afterGrant()
	}
	return err
}

func RevokeTrialQuota(id, version, adminID int) error {
	if adminID <= 0 {
		return ErrTicketRevokeUnavailable
	}
	if common.BatchUpdateEnabled {
		batchFlushMu.Lock()
		defer batchFlushMu.Unlock()
	}
	var queuedDebit int
	var claim TrialQuotaClaim
	err := DB.Transaction(func(tx *gorm.DB) error {
		if err := lockForUpdate(tx).First(&claim, id).Error; err != nil {
			return err
		}
		if claim.Status != TicketApproved || claim.Version != version || claim.ReviewerID == 0 || claim.Amount <= 0 {
			return ErrTicketRevokeUnavailable
		}
		var user User
		if err := lockForUpdate(tx).Select("id", "quota").First(&user, claim.UserID).Error; err != nil {
			return err
		}
		var grant TrialQuotaGrant
		if err := lockForUpdate(tx).Where("claim_id = ? AND user_id = ?", claim.ID, claim.UserID).First(&grant).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrTicketRevokeUnavailable
			}
			return err
		}
		if grant.Amount != claim.Amount || grant.Amount <= 0 {
			return ErrTicketRevokeUnavailable
		}
		if user.Quota < grant.Amount {
			return ErrTrialRevokeBalance
		}
		if common.BatchUpdateEnabled {
			batchUpdateLocks[BatchUpdateTypeUserQuota].Lock()
			delta := batchUpdateStores[BatchUpdateTypeUserQuota][user.Id]
			batchUpdateLocks[BatchUpdateTypeUserQuota].Unlock()
			if delta < grant.Amount-user.Quota {
				return ErrTrialRevokeBalance
			}
			// Settle outstanding debits before invalidating the cached balance.
			queuedDebit = -min(delta, 0)
		}
		if err := tx.Model(&user).UpdateColumn("quota", gorm.Expr("quota - ?", grant.Amount+queuedDebit)).Error; err != nil {
			return err
		}
		if err := tx.Delete(&grant).Error; err != nil {
			return err
		}
		claim.Status = TicketPending
		claim.Version++
		claim.ReviewerID = 0
		claim.ReviewedAt = 0
		claim.Reason = ""
		return tx.Save(&claim).Error
	})
	if err != nil {
		return err
	}
	if queuedDebit > 0 {
		// Remove only the settled amount. New charges can arrive during commit.
		addNewRecord(BatchUpdateTypeUserQuota, claim.UserID, queuedDebit)
	}
	if err := InvalidateUserCache(claim.UserID); err != nil {
		common.SysError("trial quota cache: " + err.Error())
	}
	RecordLog(claim.UserID, LogTypeSystem, fmt.Sprintf("新用户体验额度审批已撤销，扣回 %s (#%d)", logger.LogQuota(claim.Amount), claim.ID))
	return nil
}

// The caller holds both the claim and user row locks until the decision commits.
func (claim *TrialQuotaClaim) grant(tx *gorm.DB, user *User) error {
	if claim.Amount <= 0 || claim.Amount > math.MaxInt32 || user.Quota > math.MaxInt32-claim.Amount {
		return ErrTrialBalance
	}
	claim.ReviewedAt, claim.Status = common.GetTimestamp(), TicketApproved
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
