package middleware

import (
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/i18n"
	"github.com/QuantumNous/new-api/model"
	"github.com/gin-contrib/sessions"
	"github.com/gin-gonic/gin"
)

var turnstileClient = &http.Client{Timeout: 10 * time.Second}

func TurnstileCheck() gin.HandlerFunc {
	return turnstileCheck(false)
}

func RegistrationTurnstileCheck() gin.HandlerFunc {
	return turnstileCheck(true)
}

func turnstileCheck(registration bool) gin.HandlerFunc {
	return func(c *gin.Context) {
		common.OptionMapRWMutex.RLock()
		enabled := common.TurnstileCheckEnabled
		repeatOnly := common.TurnstileRepeatRegistrationEnabled
		secret := common.TurnstileSecretKey
		common.OptionMapRWMutex.RUnlock()
		if !enabled || (repeatOnly && !registration) {
			return
		}
		if repeatOnly {
			repeat, err := model.IsRepeatRegistration(c.ClientIP())
			if err != nil {
				common.SysError("failed to check registration IP: " + err.Error())
				common.ApiErrorI18n(c, i18n.MsgDatabaseError)
				c.Abort()
				return
			}
			if !repeat {
				return
			}
		} else if sessions.Default(c).Get("turnstile") != nil {
			return
		}

		response := c.Query("turnstile")
		if response == "" || !verifyTurnstile(secret, response, c.ClientIP()).Success {
			if repeatOnly {
				RequireRegistrationTurnstile(c)
				return
			}
			common.ApiErrorI18n(c, i18n.MsgTurnstileRequired)
			c.Abort()
			return
		}
		if repeatOnly {
			// A completed challenge authorizes one request, never the whole session.
			common.SetContextKey(c, constant.ContextKeyRegistrationTurnstileVerified, true)
			return
		}
		session := sessions.Default(c)
		session.Set("turnstile", true)
		if err := session.Save(); err != nil {
			common.ApiErrorI18n(c, i18n.MsgTurnstileRequired)
			c.Abort()
		}
	}
}

func RequireRegistrationTurnstile(c *gin.Context) {
	common.OptionMapRWMutex.RLock()
	siteKey := common.TurnstileSiteKey
	common.OptionMapRWMutex.RUnlock()
	c.AbortWithStatusJSON(http.StatusOK, gin.H{
		"success":            false,
		"message":            common.TranslateMessage(c, i18n.MsgTurnstileRequired),
		"turnstile_site_key": siteKey,
	})
}

type turnstileResult struct {
	Success  bool   `json:"success"`
	Action   string `json:"action"`
	Data     string `json:"cdata"`
	Hostname string `json:"hostname"`
}

const TrialQuotaAction = "trial_quota"

func VerifyTrialTurnstile(secret, token, ip, challengeID, hostname string) bool {
	if secret == "" || token == "" || len(token) > 2048 || hostname == "" || challengeID == "" {
		return false
	}
	result := verifyTurnstile(secret, token, ip)
	return result.Success && result.Action == TrialQuotaAction && result.Data == challengeID && strings.EqualFold(result.Hostname, hostname)
}

func verifyTurnstile(secret, response, ip string) turnstileResult {
	res, err := turnstileClient.PostForm("https://challenges.cloudflare.com/turnstile/v0/siteverify", url.Values{
		"secret":   {secret},
		"response": {response},
		"remoteip": {ip},
	})
	if err != nil {
		common.SysError("Turnstile verification: " + err.Error())
		return turnstileResult{}
	}
	defer res.Body.Close()
	var result turnstileResult
	if err := common.DecodeJson(res.Body, &result); err != nil {
		common.SysError("Turnstile response: " + err.Error())
		return turnstileResult{}
	}
	result.Success = res.StatusCode == http.StatusOK && result.Success
	return result
}
