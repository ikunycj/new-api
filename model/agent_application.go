package model

import (
	"errors"
	"fmt"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var (
	ErrAgentIneligible      = errors.New("agent applicant unavailable")
	ErrAgentDomainUnchanged = errors.New("the requested subdomain is already bound to this account")
	ErrAgentPending         = errors.New("agent application already pending")
)

type AgentApplication struct {
	ID                     int    `json:"id"`
	UserID                 int    `gorm:"not null;index;uniqueIndex:idx_agent_pending_user,where:status = 'pending'" json:"-"`
	Username               string `json:"-"`
	Email                  string `json:"-"`
	IP                     string `json:"-"`
	SubmittedAt            int64  `gorm:"index" json:"submitted_at"`
	PreviousDomain         string `json:"previous_domain"`
	PreviousRole           int    `gorm:"not null;default:0" json:"-"`
	PreviousOverrideExists bool   `gorm:"not null;default:false" json:"-"`
	Subdomain              string `gorm:"type:varchar(63);not null;uniqueIndex:idx_agent_pending_domain,where:status = 'pending'" json:"subdomain"`
	ApprovedDomain         string `json:"approved_domain"`
	Status                 string `gorm:"index;not null" json:"status"`
	Version                int    `json:"-"`
	ReviewerID             int    `json:"-"`
	ReviewedAt             int64  `json:"reviewed_at"`
	Reason                 string `json:"reason"`
}

type AgentApplicationState struct {
	Role         int               `json:"role"`
	Domain       string            `json:"domain"`
	DomainSuffix string            `json:"domain_suffix"`
	Application  *AgentApplication `gorm:"-" json:"application"`
}

func AgentDomainSuffix() string {
	return affiliateServerBaseDomain()
}

func GetAgentApplication(userID int) (AgentApplicationState, error) {
	state := AgentApplicationState{DomainSuffix: affiliateServerBaseDomain()}
	err := DB.Model(&User{}).Select("users.role, o.affiliate_domain AS domain").
		Joins("LEFT JOIN affiliate_user_overrides o ON o.user_id = users.id").
		Where("users.id = ? AND users.status = ?", userID, common.UserStatusEnabled).Take(&state).Error
	if err != nil {
		return state, err
	}
	state.Domain = affiliateSiteDomain(state.Domain)
	var latest AgentApplication
	if err := DB.Where("user_id = ?", userID).Order("id DESC").Limit(1).Find(&latest).Error; err != nil {
		return state, err
	}
	if latest.ID != 0 {
		state.Application = &latest
	}
	return state, nil
}

func agentApplicationDomain(label string) (string, error) {
	label = strings.TrimSpace(label)
	if label == "" || strings.ContainsAny(label, ".:") {
		return "", ErrAffiliateDomainInvalid
	}
	return normalizeAffiliateDomain(label)
}

func checkAffiliateDomain(tx *gorm.DB, domain string, userID int) error {
	conflict, err := hasConflictingAffiliateDomain(tx, domain, userID)
	if err != nil {
		return err
	}
	if conflict {
		return ErrAffiliateDomainTaken
	}
	label, _, _ := strings.Cut(domain, ".")
	var pending int64
	if err := tx.Model(&AgentApplication{}).Where("status = ? AND subdomain = ? AND user_id <> ?", TicketPending, label, userID).Count(&pending).Error; err != nil {
		return err
	}
	if pending != 0 {
		return ErrAffiliateDomainTaken
	}
	return nil
}

// Pending applications and live sites use separate unique indexes. Serialize
// all writers on the same label before checking both tables.
func reserveAffiliateDomain(tx *gorm.DB, domain string, userID int) error {
	const domainNamespace = 0x444f4d41
	label, _, _ := strings.Cut(domain, ".")
	if err := tx.Exec("SELECT pg_advisory_xact_lock(?, hashtext(?))", domainNamespace, label).Error; err != nil {
		return err
	}
	return checkAffiliateDomain(tx, domain, userID)
}

func CheckAgentSubdomain(label string) error {
	domain, err := agentApplicationDomain(label)
	if err != nil {
		return err
	}
	return checkAffiliateDomain(DB, domain, 0)
}

func lockAgentApplicant(tx *gorm.DB, userID int) (User, AffiliateUserOverride, error) {
	var user User
	var binding AffiliateUserOverride
	if err := lockForUpdate(tx).Select("id", "role", "status", "username", "email").First(&user, userID).Error; err != nil {
		return user, binding, err
	}
	if user.Status != common.UserStatusEnabled {
		return user, binding, ErrAgentIneligible
	}
	err := lockForUpdate(tx).Where("user_id = ?", userID).Limit(1).Find(&binding).Error
	return user, binding, err
}

func (binding *AffiliateUserOverride) siteDomain() string {
	if binding.AffiliateDomain == nil {
		return ""
	}
	return affiliateSiteDomain(*binding.AffiliateDomain)
}

func SubmitAgentApplication(userID int, label, ip string) (AgentApplication, error) {
	var application AgentApplication
	domain, err := agentApplicationDomain(label)
	if err != nil {
		return application, err
	}
	err = DB.Transaction(func(tx *gorm.DB) error {
		user, binding, err := lockAgentApplicant(tx, userID)
		if err != nil {
			return err
		}
		currentDomain := binding.siteDomain()
		if domain == currentDomain {
			return ErrAgentDomainUnchanged
		}
		var count int64
		if err := tx.Model(&AgentApplication{}).Where("user_id = ? AND status = ?", userID, TicketPending).Count(&count).Error; err != nil {
			return err
		}
		if count != 0 {
			return ErrAgentPending
		}
		if err := reserveAffiliateDomain(tx, domain, 0); err != nil {
			return err
		}
		prefix, _, _ := strings.Cut(domain, ".")
		application = AgentApplication{
			UserID: userID, Username: user.Username, Email: common.MaskEmail(user.Email), IP: ip,
			SubmittedAt: common.GetTimestamp(), PreviousDomain: currentDomain,
			Subdomain: prefix, Status: TicketPending, Version: 1,
		}
		return tx.Create(&application).Error
	})
	return application, err
}

func DecideAgentApplication(id, version, adminID int, decision, reason string, subdomain *string) error {
	reason = strings.TrimSpace(reason)
	if adminID <= 0 || (decision != TicketApproved && decision != TicketRejected) || (decision == TicketRejected && (reason == "" || subdomain != nil)) {
		return ErrAgentIneligible
	}
	var application AgentApplication
	err := DB.Transaction(func(tx *gorm.DB) error {
		if err := lockForUpdate(tx).First(&application, id).Error; err != nil {
			return err
		}
		if application.Status != TicketPending || application.Version != version {
			return ErrTicketProcessed
		}
		if decision == TicketApproved {
			user, binding, err := lockAgentApplicant(tx, application.UserID)
			if err != nil {
				return err
			}
			currentDomain := binding.siteDomain()
			if currentDomain != application.PreviousDomain {
				return ErrAgentSiteDomainChanged
			}
			label := application.Subdomain
			if subdomain != nil {
				label = *subdomain
			}
			domain, err := agentApplicationDomain(label)
			if err != nil {
				return err
			}
			if domain == currentDomain {
				return ErrAgentDomainUnchanged
			}
			if err := reserveAffiliateDomain(tx, domain, user.Id); err != nil {
				return err
			}
			application.PreviousRole = user.Role
			application.PreviousOverrideExists = binding.ID != 0
			if user.Role == common.RoleCommonUser {
				if err := tx.Model(&user).Update("role", common.RoleAgent).Error; err != nil {
					return err
				}
			}
			// A domain change keeps the applicant's existing site and reward settings.
			result := tx.Clauses(clause.OnConflict{
				Columns:   []clause.Column{{Name: "user_id"}},
				DoUpdates: clause.AssignmentColumns([]string{"affiliate_domain", "updated_by", "updated_at", "change_reason"}),
			}).Create(&AffiliateUserOverride{
				UserID: user.Id, AffiliateDomain: &domain, UpdatedBy: adminID, ChangeReason: fmt.Sprintf("agent application #%d", id),
			})
			if result.Error != nil {
				return result.Error
			}
			application.ApprovedDomain = domain
		} else {
			application.Reason = reason
		}
		application.Status, application.ReviewerID, application.ReviewedAt = decision, adminID, common.GetTimestamp()
		application.Version++
		return tx.Save(&application).Error
	})
	if err == nil && decision == TicketApproved {
		if err := InvalidateUserCache(application.UserID); err != nil {
			common.SysError("agent application cache: " + err.Error())
		}
	}
	return err
}

func RevokeAgentApplication(id, version, adminID int) error {
	if adminID <= 0 {
		return ErrTicketRevokeUnavailable
	}
	var application AgentApplication
	err := DB.Transaction(func(tx *gorm.DB) error {
		if err := lockForUpdate(tx).First(&application, id).Error; err != nil {
			return err
		}
		// Earlier approvals have no role snapshot. The current agent role alone
		// cannot tell us whether this approval promoted the applicant.
		if application.Status != TicketApproved || application.Version != version || application.ReviewerID <= 0 ||
			application.PreviousRole <= 0 || application.ApprovedDomain == "" {
			return ErrTicketRevokeUnavailable
		}
		user, binding, err := lockAgentApplicant(tx, application.UserID)
		if err != nil {
			return err
		}
		expectedRole := application.PreviousRole
		if expectedRole == common.RoleCommonUser {
			expectedRole = common.RoleAgent
		}
		if user.Role != expectedRole || binding.siteDomain() != application.ApprovedDomain {
			return ErrTicketRevokeUnavailable
		}
		var newer int64
		if err := tx.Model(&AgentApplication{}).Where("user_id = ? AND id > ?", user.Id, id).Count(&newer).Error; err != nil {
			return err
		}
		if newer != 0 {
			return ErrTicketRevokeUnavailable
		}

		// A reviewer may have replaced the requested label. Only the approved
		// label is still reserved for this applicant.
		if err := reserveAffiliateDomain(tx, application.ApprovedDomain, user.Id); err != nil {
			return err
		}
		var priorDomain *string
		if application.PreviousDomain != "" {
			if err := reserveAffiliateDomain(tx, application.PreviousDomain, user.Id); err != nil {
				return err
			}
			priorDomain = &application.PreviousDomain
		}
		if !application.PreviousOverrideExists && binding.SiteInfo == "" &&
			!hasAffiliateRewardOverrideValues(&binding) && !hasAffiliateUserOverrideDisallowedValues(&binding) {
			if err := tx.Delete(&binding).Error; err != nil {
				return err
			}
		} else if err := tx.Model(&binding).Updates(map[string]any{
			"affiliate_domain": priorDomain,
			"updated_by":       adminID,
			"change_reason":    fmt.Sprintf("revoked agent application #%d", id),
		}).Error; err != nil {
			return err
		}
		if user.Role != application.PreviousRole {
			if err := tx.Model(&user).Update("role", application.PreviousRole).Error; err != nil {
				return err
			}
		}
		application.Subdomain, _, _ = strings.Cut(application.ApprovedDomain, ".")
		application.Status = TicketPending
		application.Version++
		application.ReviewerID = 0
		application.ReviewedAt = 0
		application.Reason = ""
		application.ApprovedDomain = ""
		application.PreviousRole = 0
		application.PreviousOverrideExists = false
		return tx.Save(&application).Error
	})
	if err == nil {
		if err := InvalidateUserCache(application.UserID); err != nil {
			common.SysError("agent application cache: " + err.Error())
		}
	}
	return err
}
