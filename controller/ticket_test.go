package controller

import (
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/setting/system_setting"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestAgentTicketWorkflowPostgres(t *testing.T) {
	tx := setupRegistrationPostgres(t)
	require.NoError(t, tx.AutoMigrate(&model.TrialQuotaClaim{}, &model.TrialQuotaGrant{}, &model.AgentApplication{}, &model.AffiliateUserOverride{}))
	prev := system_setting.ServerAddress
	t.Cleanup(func() { system_setting.ServerAddress = prev })
	system_setting.ServerAddress = "https://example.org"
	user := model.User{Username: "team", AffCode: "team", Email: "private@example.org"}
	require.NoError(t, tx.Create(&user).Error)
	claim := model.TrialQuotaClaim{UserID: user.Id, Email: common.MaskEmail(user.Email), Amount: 125, SubmittedAt: 1, Version: 1, Status: model.TicketPending, ChallengeID: "hidden"}
	require.NoError(t, tx.Create(&claim).Error)
	router := gin.New()
	router.Use(func(c *gin.Context) {
		c.Set("id", user.Id)
		if strings.HasPrefix(c.Request.URL.Path, "/admin") {
			c.Set("id", 99)
		}
	})
	router.GET("/apply", GetAgentApplication)
	router.GET("/check", CheckAgentSubdomain)
	router.POST("/apply", SubmitAgentApplication)
	router.GET("/admin", ListTickets)
	router.POST("/admin/:id", DecideTicket)
	router.POST("/admin/:id/revoke", RevokeTicket)
	request := func(method, path, body string, success bool) string {
		t.Helper()
		w := httptest.NewRecorder()
		router.ServeHTTP(w, httptest.NewRequest(method, path, strings.NewReader(body)))
		require.Equal(t, 200, w.Code)
		var result struct {
			Success bool `json:"success"`
		}
		require.NoError(t, common.Unmarshal(w.Body.Bytes(), &result))
		require.Equal(t, success, result.Success, w.Body.String())
		if !strings.HasPrefix(path, "/admin") {
			assert.NotContains(t, w.Body.String(), user.Email)
		}
		assert.NotContains(t, w.Body.String(), "hidden")
		return w.Body.String()
	}
	request("GET", "/check?subdomain=shop", "", true)
	request("POST", "/apply", `{"subdomain":"SHOP"}`, true)
	request("GET", "/check?subdomain=shop", "", false)
	request("POST", "/apply", `{"subdomain":"other"}`, false)
	list := request("GET", "/admin?status=pending&q=private%40example.org", "", true)
	var response struct {
		Data struct {
			Pending int
			Records struct{ Items []model.Ticket }
		}
	}
	require.NoError(t, common.UnmarshalJsonStr(list, &response))
	assert.Equal(t, 2, response.Data.Pending)
	require.Len(t, response.Data.Records.Items, 2)
	for _, ticket := range response.Data.Records.Items {
		assert.Equal(t, user.Email, ticket.Email)
	}
	assert.Contains(t, list, `"type":"agent_application"`)
	assert.Contains(t, list, `"type":"trial_quota"`)
	assert.Contains(t, list, `"amount":125`)
	assert.Contains(t, list, `"subdomain":"shop"`)
	assert.Contains(t, request("GET", "/admin?count_only=true", "", true), `"records":null`)
	request("POST", "/admin/1", `{"version":1,"decision":"approved"}`, false)
	request("POST", "/admin/1", `{"type":"agent_application","version":1,"decision":"rejected","reason":" "}`, false)
	request("POST", "/admin/1", `{"type":"agent_application","version":1,"decision":"approved","subdomain":"sales"}`, true)
	assert.Contains(t, request("GET", "/apply", "", true), `"domain":"sales.example.org"`)
	filtered := request("GET", "/admin?type=agent_application&q=sales", "", true)
	assert.Contains(t, filtered, `"approved_domain":"sales.example.org"`)
	assert.Contains(t, filtered, `"can_revoke":true`)
	assert.NotContains(t, filtered, `"amount"`)
	assert.Contains(t, filtered, `"pending":1`)
	request("POST", "/admin/1/revoke", `{"type":"agent_application","version":1}`, false)
	request("POST", "/admin/1/revoke", `{"type":"agent_application","version":2}`, true)
	request("POST", "/admin/1/revoke", `{"type":"agent_application","version":2}`, false)
	pending := request("GET", "/admin?type=agent_application&status=pending", "", true)
	assert.Contains(t, pending, `"can_revoke":false`)
	assert.Contains(t, pending, `"subdomain":"sales"`)
	assert.Contains(t, pending, `"version":3`)
	assert.Contains(t, pending, `"pending":2`)
	request("POST", "/admin/1", `{"type":"trial_quota","version":1,"decision":"rejected","reason":"duplicate"}`, true)
	assert.Contains(t, request("GET", "/admin?count_only=true", "", true), `"pending":1`)
	require.NoError(t, tx.Create(&model.AgentApplication{
		UserID: user.Id, Status: model.TicketApproved, ReviewerID: 99, Version: 2,
		Subdomain: "historical", ApprovedDomain: "historical.example.org",
	}).Error)
	historical := request("GET", "/admin?type=agent_application&status=approved", "", true)
	assert.Contains(t, historical, `"can_revoke":false`)
	request("POST", "/admin/2/revoke", `{"type":"agent_application","version":2}`, false)
}
