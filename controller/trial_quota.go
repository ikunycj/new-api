package controller

import (
	"errors"
	"net/url"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/i18n"
	"github.com/QuantumNous/new-api/middleware"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/setting/system_setting"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

func trialError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, model.ErrTicketProcessed):
		common.ApiErrorI18n(c, "user.trial_processed")
	case errors.Is(err, model.ErrTrialBalance):
		common.ApiErrorI18n(c, "user.trial_balance")
	case errors.Is(err, model.ErrTrialRevokeBalance):
		common.ApiErrorI18n(c, "user.trial_revoke_balance")
	case errors.Is(err, model.ErrTicketRevokeUnavailable):
		common.ApiErrorI18n(c, "user.ticket_revoke_unavailable")
	case errors.Is(err, model.ErrTrialUnavailable), errors.Is(err, gorm.ErrRecordNotFound):
		common.ApiErrorI18n(c, "user.trial_unavailable")
	default:
		common.SysError("trial quota: " + err.Error())
		common.ApiErrorI18n(c, i18n.MsgDatabaseError)
	}
}

func GetTrialQuota(c *gin.Context) {
	claim, verified, err := model.GetTrialQuota(c.GetInt("id"))
	if err != nil {
		trialError(c, err)
		return
	}
	var granted int64
	if claim.Status == model.TicketApproved {
		granted = claim.ReviewedAt
	}
	common.ApiSuccess(c, gin.H{"eligible": claim.ID != 0, "submitted": claim.SubmittedAt > 0, "email_verified": verified, "amount": claim.Amount, "granted_at": granted, "finished": claim.ReviewedAt != 0})
}

func trialTurnstileConfig() (string, string, string) {
	common.OptionMapRWMutex.RLock()
	defer common.OptionMapRWMutex.RUnlock()
	address, err := url.Parse(system_setting.ServerAddress)
	if err != nil {
		return "", "", ""
	}
	return common.TurnstileSiteKey, common.TurnstileSecretKey, address.Hostname()
}

func CreateTrialChallenge(c *gin.Context) {
	site, secret, host := trialTurnstileConfig()
	if site == "" || secret == "" || host == "" {
		common.ApiErrorI18n(c, "user.trial_retry")
		return
	}
	claim, err := model.CreateTrialChallenge(c.GetInt("id"))
	if err != nil {
		trialError(c, err)
		return
	}
	common.ApiSuccess(c, gin.H{"site_key": site, "challenge_id": claim.ChallengeID, "action": middleware.TrialQuotaAction, "expires_at": claim.ExpiresAt})
}

func ClaimTrialQuota(c *gin.Context) {
	var req struct {
		ChallengeID string `json:"challenge_id"`
		Token       string `json:"token"`
	}
	if err := common.DecodeJson(c.Request.Body, &req); err != nil {
		common.ApiErrorI18n(c, i18n.MsgInvalidParams)
		return
	}
	id := c.GetInt("id")
	claim, verified, err := model.GetTrialQuota(id)
	if err != nil {
		trialError(c, err)
		return
	}
	created := false
	if claim.SubmittedAt == 0 {
		_, secret, host := trialTurnstileConfig()
		if !verified || !claim.ValidChallenge(req.ChallengeID) || !middleware.VerifyTrialTurnstile(secret, req.Token, c.ClientIP(), req.ChallengeID, host) {
			common.ApiErrorI18n(c, "user.trial_retry")
			return
		}
		claim, created, err = model.SubmitTrialQuota(id, req.ChallengeID, c.ClientIP())
		if err != nil {
			trialError(c, err)
			return
		}
	}
	common.ApiSuccess(c, gin.H{"id": claim.ID, "created": created, "granted": claim.Status == model.TicketApproved})
}
