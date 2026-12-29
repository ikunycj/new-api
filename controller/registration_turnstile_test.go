package controller

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/middleware"
	"github.com/QuantumNous/new-api/model"
	"github.com/gin-contrib/sessions"
	"github.com/gin-contrib/sessions/cookie"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type registrationTurnstileTransport struct{}

func (registrationTurnstileTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	if err := r.ParseForm(); err != nil {
		return nil, err
	}
	valid := r.URL.Host == "challenges.cloudflare.com" && r.PostForm.Get("secret") == "test-secret" &&
		r.PostForm.Get("response") == "verified" && r.PostForm.Get("remoteip") == "192.0.2.1"
	body, err := common.Marshal(gin.H{"success": valid})
	if err != nil {
		return nil, err
	}
	return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(string(body)))}, nil
}

func TestRepeatRegistrationTurnstilePostgres(t *testing.T) {
	previousWindow := common.OptionMap["NewUserQuotaIPWindowMinutes"]
	if previousWindow == "" {
		previousWindow = "0"
	}
	tx := setupRegistrationPostgres(t)
	constant.GenerateDefaultToken = false
	prevEnabled, prevRepeat := common.TurnstileCheckEnabled, common.TurnstileRepeatRegistrationEnabled
	prevSite, prevSecret := common.TurnstileSiteKey, common.TurnstileSecretKey
	prevTransport := http.DefaultTransport
	t.Cleanup(func() {
		http.DefaultTransport = prevTransport
		common.TurnstileCheckEnabled, common.TurnstileRepeatRegistrationEnabled = prevEnabled, prevRepeat
		common.TurnstileSiteKey, common.TurnstileSecretKey = prevSite, prevSecret
		require.NoError(t, model.UpdateOption("NewUserQuotaIPWindowMinutes", previousWindow))
	})
	http.DefaultTransport = registrationTurnstileTransport{}
	common.TurnstileSiteKey, common.TurnstileSecretKey = "test-site", "test-secret"
	require.NoError(t, model.UpdateOption("TurnstileCheckEnabled", "true"))
	require.NoError(t, model.UpdateOption("TurnstileRepeatRegistrationEnabled", "true"))
	require.NoError(t, model.UpdateOption("NewUserQuotaIPWindowMinutes", "600"))

	router := gin.New()
	router.Use(sessions.Sessions("test", cookie.NewStore([]byte("test-registration"))))
	router.POST("/register", middleware.RegistrationTurnstileCheck(), Register)
	ok := func(c *gin.Context) { common.ApiSuccess(c, nil) }
	router.GET("/verification", middleware.RegistrationTurnstileCheck(), ok)
	router.GET("/other", middleware.TurnstileCheck(), ok)
	request := func(method, path, name string, wantSuccess, wantChallenge bool) {
		t.Helper()
		payload, err := common.Marshal(gin.H{"username": name, "password": "example-password"})
		require.NoError(t, err)
		req := httptest.NewRequest(method, "http://127.0.0.1"+path, strings.NewReader(string(payload)))
		req.RemoteAddr = "192.0.2.1:1200"
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		require.Equal(t, http.StatusOK, w.Code)
		var result struct {
			Success bool   `json:"success"`
			SiteKey string `json:"turnstile_site_key"`
		}
		require.NoError(t, common.Unmarshal(w.Body.Bytes(), &result))
		require.Equal(t, wantSuccess, result.Success, w.Body.String())
		assert.Equal(t, wantChallenge, result.SiteKey == "test-site")
	}

	request("GET", "/verification", "", true, false)
	request("POST", "/register", "first", true, false)
	// A zero signup bonus must not disable protection.
	request("GET", "/other", "", true, false)
	request("GET", "/verification", "", false, true)
	request("GET", "/verification?turnstile=verified", "", true, false)
	request("POST", "/register", "missing", false, true)
	request("POST", "/register?turnstile=invalid", "invalid", false, true)
	// A second registration may commit after the middleware's initial IP check.
	stale := model.User{Username: "stale", Password: "example-password", CreatedIP: "::ffff:192.0.2.1", OnboardingVersion: model.NewUserOnboardingVersion()}
	require.ErrorIs(t, stale.Insert(0), model.ErrRegistrationTurnstileRequired)

	common.QuotaForNewUser = 10000
	request("POST", "/register?turnstile=verified", "second", true, false)
	var users []model.User
	require.NoError(t, tx.Order("id").Find(&users).Error)
	require.Len(t, users, 2)
	assert.Equal(t, "second", users[1].Username)
	assert.Zero(t, users[1].Quota)

	require.NoError(t, model.UpdateOption("NewUserQuotaIPWindowMinutes", "0"))
	request("GET", "/verification", "", true, false)
	request("POST", "/register", "unrestricted", true, false)
	require.NoError(t, model.UpdateOption("TurnstileRepeatRegistrationEnabled", "false"))
	request("GET", "/other", "", false, false)
	request("GET", "/verification", "", false, false)
	request("POST", "/register", "global", false, false)
	require.NoError(t, model.UpdateOption("TurnstileCheckEnabled", "false"))
	request("GET", "/other", "", true, false)
}

func TestBindingAndRegistrationCodesAreSeparatePostgres(t *testing.T) {
	tx := setupRegistrationPostgres(t)
	common.EmailVerificationEnabled = true
	constant.GenerateDefaultToken = false
	user := model.User{Username: "binding-user"}
	require.NoError(t, tx.Create(&user).Error)
	const email = "binding-test@example.org"
	for purpose, code := range map[string]string{
		common.EmailVerificationPurpose:  "111111",
		emailBindingPurpose(user.Id):     "222222",
		emailBindingPurpose(user.Id + 1): "333333",
	} {
		require.NoError(t, common.RegisterVerificationCodeWithKey(email, code, purpose))
		t.Cleanup(func() { common.DeleteKey(email, purpose) })
	}

	router := gin.New()
	router.POST("/register", Register)
	router.POST("/bind", func(c *gin.Context) { c.Set("id", user.Id) }, EmailBind)
	for _, tc := range []struct {
		path string
		code string
		want bool
	}{
		{"/register", "222222", false},
		{"/bind", "111111", false},
		{"/bind", "333333", false},
		{"/bind", "222222", true},
	} {
		payload, err := common.Marshal(gin.H{
			"username": "other", "password": "example-password", "email": email,
			"code": tc.code, "verification_code": tc.code,
		})
		require.NoError(t, err)
		w := httptest.NewRecorder()
		router.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "http://127.0.0.1"+tc.path, strings.NewReader(string(payload))))
		var result struct{ Success bool }
		require.NoError(t, common.Unmarshal(w.Body.Bytes(), &result))
		require.Equal(t, tc.want, result.Success, w.Body.String())
	}
	require.NoError(t, tx.First(&user, user.Id).Error)
	assert.Equal(t, email, user.Email)
}
