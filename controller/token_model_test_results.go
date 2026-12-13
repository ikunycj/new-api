package controller

import (
	"errors"
	"io"
	"net/http"
	"strings"

	lmfpd "github.com/Ikaleio/lm-detector/sdk/go"
	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/i18n"
	"github.com/gin-gonic/gin"
)

func GetTokenFingerprintChallenge(c *gin.Context) {
	challenges, err := lmfpd.GenerateChallenges(1)
	if err != nil {
		common.SysError("generate token fingerprint challenge: " + err.Error())
		common.ApiErrorI18n(c, i18n.MsgGenerateFailed)
		return
	}
	challenge := challenges[0]
	common.ApiSuccess(c, gin.H{"prompt": challenge.Prompt, "expected_count": challenge.ExpectedCount})
}

func readTokenTestOutput(c *gin.Context, output any) bool {
	body, err := io.ReadAll(http.MaxBytesReader(c.Writer, c.Request.Body, channelIQTestMaxResponseBytes))
	if err != nil {
		var oversized *http.MaxBytesError
		if errors.As(err, &oversized) {
			c.AbortWithStatus(http.StatusRequestEntityTooLarge)
			return false
		}
		common.ApiErrorI18n(c, i18n.MsgInvalidParams)
		return false
	}
	if err := common.Unmarshal(body, output); err != nil {
		common.ApiErrorI18n(c, i18n.MsgInvalidParams)
		return false
	}
	return true
}

func AnalyzeTokenFingerprint(c *gin.Context) {
	var sample lmfpd.Output
	if !readTokenTestOutput(c, &sample) {
		return
	}
	// The SDK draws its challenge lengths uniformly from 292 through 332.
	if strings.TrimSpace(sample.Text) == "" || sample.ExpectedCount < 292 || sample.ExpectedCount > 332 {
		common.ApiErrorI18n(c, i18n.MsgInvalidParams)
		return
	}
	detector, err := loadFingerprintDetector(c.Request.Context())
	if err != nil {
		common.SysError("load token fingerprint detector: " + err.Error())
		common.ApiErrorI18n(c, i18n.MsgRetryLater)
		return
	}
	analysis, err := analyzeFingerprintSamples(detector, []lmfpd.Output{sample})
	if err != nil {
		common.SysError("analyze token fingerprint: " + err.Error())
		common.ApiErrorI18n(c, i18n.MsgOperationFailed)
		return
	}
	prediction := analysis.PredictionName
	if prediction == "" {
		prediction = analysis.Prediction
	}
	data := gin.H{"prediction": prediction, "decision": analysis.Decision}
	if p := analysis.Probability; analysis.Decision == "scored" && p != nil && *p >= 0 && *p <= 1 {
		data["confidence"] = *p
	}
	common.ApiSuccess(c, data)
}

func ValidateTokenPelican(c *gin.Context) {
	var output struct {
		Text         string `json:"text"`
		FinishReason string `json:"finish_reason"`
	}
	if !readTokenTestOutput(c, &output) {
		return
	}
	document := normalizeChannelIQTestHTML(output.Text)
	if err := validateChannelIQTestHTML(document, output.FinishReason); err != nil {
		common.ApiErrorI18n(c, i18n.MsgTokenPelicanInvalid)
		return
	}
	common.ApiSuccess(c, gin.H{"html": document})
}
