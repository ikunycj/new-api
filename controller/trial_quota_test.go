package controller

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/setting/system_setting"
	"github.com/gin-contrib/sessions"
	"github.com/gin-contrib/sessions/cookie"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type trialVerificationTransport struct{ challenge string }

func (transport *trialVerificationTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	if err := r.ParseForm(); err != nil {
		return nil, err
	}
	result := gin.H{"success": r.PostForm.Get("secret") == "test-secret", "hostname": "example.org", "action": "trial_quota", "cdata": transport.challenge}
	switch r.PostForm.Get("response") {
	case "wrong-action":
		result["action"] = "signup"
	case "wrong-site":
		result["hostname"] = "invalid.example.org"
	case "wrong-challenge":
		result["cdata"] = "old"
	case "valid":
	default:
		result["success"] = false
	}
	body, err := common.Marshal(result)
	if err != nil {
		return nil, err
	}
	return &http.Response{StatusCode: 200, Body: io.NopCloser(bytes.NewReader(body))}, nil
}

func TestTrialQuotaIndependentTurnstilePostgres(t *testing.T) {
	tx := setupRegistrationPostgres(t)
	require.NoError(t, tx.AutoMigrate(&model.TrialQuotaClaim{}, &model.TrialQuotaGrant{}))
	prevTransport, prevAddress, prevSecret, prevSite := http.DefaultTransport, system_setting.ServerAddress, common.TurnstileSecretKey, common.TurnstileSiteKey
	t.Cleanup(func() {
		http.DefaultTransport, system_setting.ServerAddress, common.TurnstileSecretKey, common.TurnstileSiteKey = prevTransport, prevAddress, prevSecret, prevSite
		require.NoError(t, model.UpdateOption("TrialQuotaClaimEnabled", "false"))
	})
	transport := &trialVerificationTransport{}
	http.DefaultTransport, system_setting.ServerAddress, common.TurnstileSecretKey, common.TurnstileSiteKey = transport, "https://example.org", "test-secret", "test-site"
	require.NoError(t, model.UpdateOption("TrialQuotaClaimEnabled", "true"))
	common.QuotaForNewUser = 125
	user := model.User{Username: "mobile", Email: "mobile@example.org", OnboardingVersion: model.NewUserOnboardingVersion()}
	require.NoError(t, user.Insert(0))
	router := gin.New()
	router.Use(sessions.Sessions("test", cookie.NewStore([]byte("trial-test"))), func(c *gin.Context) {
		c.Set("id", user.Id)
		sessions.Default(c).Set("turnstile", true)
	})
	router.POST("/challenge", CreateTrialChallenge)
	router.POST("/claim", ClaimTrialQuota)
	type response struct {
		Success bool `json:"success"`
		Data    struct {
			ID      string `json:"challenge_id"`
			Created bool   `json:"created"`
			Granted bool   `json:"granted"`
		} `json:"data"`
	}
	post := func(path, token string) response {
		t.Helper()
		payload, err := common.Marshal(gin.H{"challenge_id": transport.challenge, "token": token})
		require.NoError(t, err)
		req := httptest.NewRequest("POST", path, bytes.NewReader(payload))
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		var result response
		require.NoError(t, common.Unmarshal(w.Body.Bytes(), &result))
		return result
	}
	assert.False(t, post("/challenge", "").Success)
	require.NoError(t, model.BindEmailToUser(&user, user.Email))
	transport.challenge = post("/challenge", "").Data.ID
	require.NotEmpty(t, transport.challenge)
	require.NoError(t, tx.Model(&model.TrialQuotaClaim{}).Where("user_id = ?", user.Id).Update("expires_at", common.GetTimestamp()-1).Error)
	assert.False(t, post("/claim", "valid").Success)
	transport.challenge = post("/challenge", "").Data.ID
	for _, token := range []string{"", "invalid", "wrong-action", "wrong-site", "wrong-challenge"} {
		assert.False(t, post("/claim", token).Success, token)
	}
	claim, _, err := model.GetTrialQuota(user.Id)
	require.NoError(t, err)
	assert.Zero(t, claim.SubmittedAt)
	accepted := post("/claim", "valid")
	require.True(t, accepted.Success)
	assert.True(t, accepted.Data.Created)
	assert.True(t, accepted.Data.Granted)
	repeated := post("/claim", "valid")
	require.True(t, repeated.Success)
	assert.False(t, repeated.Data.Created)
	require.NoError(t, tx.First(&user, user.Id).Error)
	assert.Equal(t, 125, user.Quota)
}
