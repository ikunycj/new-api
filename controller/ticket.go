package controller

import (
	"errors"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/i18n"
	"github.com/QuantumNous/new-api/model"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

func agentApplicationError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, model.ErrAffiliateDomainInvalid):
		common.ApiErrorI18n(c, "user.agent_domain_invalid")
	case errors.Is(err, model.ErrAffiliateDomainTaken):
		common.ApiErrorI18n(c, "user.agent_domain_taken")
	case errors.Is(err, model.ErrAgentDomainUnchanged):
		common.ApiErrorI18n(c, "user.agent_domain_unchanged")
	case errors.Is(err, model.ErrAgentSiteDomainChanged):
		common.ApiErrorI18n(c, "user.agent_domain_changed")
	case errors.Is(err, model.ErrAgentPending):
		common.ApiErrorI18n(c, "user.agent_pending")
	case errors.Is(err, model.ErrTicketRevokeUnavailable):
		common.ApiErrorI18n(c, "user.ticket_revoke_unavailable")
	case errors.Is(err, model.ErrTicketProcessed):
		common.ApiErrorI18n(c, "user.trial_processed")
	case errors.Is(err, model.ErrAgentIneligible), errors.Is(err, gorm.ErrRecordNotFound):
		common.ApiErrorI18n(c, "user.agent_ineligible")
	default:
		common.SysError("agent application: " + err.Error())
		common.ApiErrorI18n(c, i18n.MsgDatabaseError)
	}
}

func GetAgentApplication(c *gin.Context) {
	state, err := model.GetAgentApplication(c.GetInt("id"))
	if err != nil {
		agentApplicationError(c, err)
		return
	}
	common.ApiSuccess(c, state)
}

func CheckAgentSubdomain(c *gin.Context) {
	if err := model.CheckAgentSubdomain(c.Query("subdomain")); err != nil {
		agentApplicationError(c, err)
		return
	}
	common.ApiSuccess(c, gin.H{"available": true})
}

func SubmitAgentApplication(c *gin.Context) {
	var req struct {
		Subdomain string `json:"subdomain"`
	}
	if err := common.DecodeJson(c.Request.Body, &req); err != nil {
		common.ApiErrorI18n(c, i18n.MsgInvalidParams)
		return
	}
	application, err := model.SubmitAgentApplication(c.GetInt("id"), req.Subdomain, c.ClientIP())
	if err != nil {
		agentApplicationError(c, err)
		return
	}
	common.ApiSuccess(c, application)
}

func ListTickets(c *gin.Context) {
	page := common.GetPageQuery(c)
	status, kind := c.Query("status"), c.Query("type")
	from, errFrom := strconv.ParseInt(c.DefaultQuery("from", "0"), 10, 64)
	to, errTo := strconv.ParseInt(c.DefaultQuery("to", "0"), 10, 64)
	if page.Page < 1 || page.PageSize < 1 || errFrom != nil || errTo != nil ||
		(status != "" && status != model.TicketPending && status != model.TicketApproved && status != model.TicketRejected) ||
		(kind != "" && kind != model.TicketTrialQuota && kind != model.TicketAgentApplication) {
		common.ApiErrorI18n(c, i18n.MsgInvalidParams)
		return
	}
	if c.Query("count_only") == "true" {
		page = nil
	}
	pending, err := model.ListTickets(page, kind, status, strings.TrimSpace(c.Query("q")), from, to)
	if err != nil {
		common.SysError("list tickets: " + err.Error())
		common.ApiErrorI18n(c, i18n.MsgDatabaseError)
		return
	}
	common.ApiSuccess(c, gin.H{"pending": pending, "records": page, "domain_suffix": model.AgentDomainSuffix()})
}

func DecideTicket(c *gin.Context) {
	var req struct {
		Type      string  `json:"type"`
		Decision  string  `json:"decision"`
		Version   int     `json:"version"`
		Reason    string  `json:"reason"`
		Subdomain *string `json:"subdomain"`
	}
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil || id <= 0 || common.DecodeJson(c.Request.Body, &req) != nil || req.Version < 1 || utf8.RuneCountInString(req.Reason) > 500 ||
		(req.Decision != model.TicketApproved && req.Decision != model.TicketRejected) || (req.Decision == model.TicketRejected && strings.TrimSpace(req.Reason) == "") ||
		(req.Subdomain != nil && (req.Type != model.TicketAgentApplication || req.Decision != model.TicketApproved)) {
		common.ApiErrorI18n(c, i18n.MsgInvalidParams)
		return
	}
	switch req.Type {
	case model.TicketTrialQuota:
		if err := model.DecideTrialQuota(id, req.Version, c.GetInt("id"), req.Decision, req.Reason); err != nil {
			trialError(c, err)
			return
		}
	case model.TicketAgentApplication:
		if err := model.DecideAgentApplication(id, req.Version, c.GetInt("id"), req.Decision, req.Reason, req.Subdomain); err != nil {
			agentApplicationError(c, err)
			return
		}
	default:
		common.ApiErrorI18n(c, i18n.MsgInvalidParams)
		return
	}
	common.ApiSuccess(c, gin.H{"type": req.Type, "id": id})
}

func RevokeTicket(c *gin.Context) {
	var req struct {
		Type    string `json:"type"`
		Version int    `json:"version"`
	}
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil || id <= 0 || common.DecodeJson(c.Request.Body, &req) != nil || req.Version < 1 {
		common.ApiErrorI18n(c, i18n.MsgInvalidParams)
		return
	}
	switch req.Type {
	case model.TicketTrialQuota:
		if err := model.RevokeTrialQuota(id, req.Version, c.GetInt("id")); err != nil {
			trialError(c, err)
			return
		}
	case model.TicketAgentApplication:
		if err := model.RevokeAgentApplication(id, req.Version, c.GetInt("id")); err != nil {
			agentApplicationError(c, err)
			return
		}
	default:
		common.ApiErrorI18n(c, i18n.MsgInvalidParams)
		return
	}
	common.ApiSuccess(c, gin.H{"type": req.Type, "id": id})
}
