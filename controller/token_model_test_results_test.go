package controller

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestTokenFingerprintChallenge(t *testing.T) {
	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	GetTokenFingerprintChallenge(c)
	var res struct {
		Success bool
		Data    struct {
			Prompt        string
			ExpectedCount int `json:"expected_count"`
		}
	}
	require.NoError(t, common.Unmarshal(rec.Body.Bytes(), &res))
	require.True(t, res.Success)
	assert.NotEmpty(t, res.Data.Prompt)
	assert.GreaterOrEqual(t, res.Data.ExpectedCount, 292)
	assert.LessOrEqual(t, res.Data.ExpectedCount, 332)
}

func TestTokenFingerprintRejectsInvalidSample(t *testing.T) {
	for _, body := range []string{`{"text":"1","expected_count":291}`, `{"text":"1","expected_count":333}`, `{"text":" ","expected_count":300}`} {
		rec := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(rec)
		c.Request = httptest.NewRequest(http.MethodPost, "/", strings.NewReader(body))
		AnalyzeTokenFingerprint(c)
		var response struct{ Success bool }
		require.NoError(t, common.Unmarshal(rec.Body.Bytes(), &response))
		assert.False(t, response.Success)
	}

	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Request = httptest.NewRequest(http.MethodPost, "/", strings.NewReader(strings.Repeat(" ", channelIQTestMaxResponseBytes+1)))
	AnalyzeTokenFingerprint(c)
	assert.Equal(t, http.StatusRequestEntityTooLarge, rec.Code)
}

func TestTokenFingerprintScoresAnswer(t *testing.T) {
	setupFingerprintTestDetector(t)
	for _, tc := range []struct{ text, decision string }{
		{strings.Repeat("27 139 264 75 316 188 43 251 ", 40), "scored"},
		{"no sample", "unscorable"},
	} {
		body, err := common.Marshal(gin.H{"text": tc.text, "expected_count": 300})
		require.NoError(t, err)
		rec := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(rec)
		c.Request = httptest.NewRequest(http.MethodPost, "/", bytes.NewReader(body))
		AnalyzeTokenFingerprint(c)
		var res struct {
			Success bool
			Data    struct {
				Decision, Prediction string
				Confidence           *float64
			}
		}
		require.NoError(t, common.Unmarshal(rec.Body.Bytes(), &res))
		require.True(t, res.Success)
		require.Equal(t, tc.decision, res.Data.Decision)
		if tc.decision == "scored" {
			assert.NotEmpty(t, res.Data.Prediction)
			require.NotNil(t, res.Data.Confidence)
			assert.GreaterOrEqual(t, *res.Data.Confidence, 0.0)
			assert.LessOrEqual(t, *res.Data.Confidence, 1.0)
		} else {
			assert.Nil(t, res.Data.Confidence)
		}
	}
}

func TestValidateTokenPelican(t *testing.T) {
	const document = "<html><body><svg><circle/><animate/></svg></body></html>"
	for _, reason := range []string{"stop", "length"} {
		body, err := common.Marshal(gin.H{"text": "```html\n" + document + "\n```", "finish_reason": reason})
		require.NoError(t, err)
		rec := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(rec)
		c.Request = httptest.NewRequest(http.MethodPost, "/", bytes.NewReader(body))
		ValidateTokenPelican(c)
		var res struct {
			Success bool
			Data    struct{ HTML string }
		}
		require.NoError(t, common.Unmarshal(rec.Body.Bytes(), &res))
		if reason == "stop" {
			assert.True(t, res.Success)
			assert.Equal(t, document, res.Data.HTML)
		} else {
			assert.False(t, res.Success)
			assert.Empty(t, res.Data.HTML)
		}
	}
}
