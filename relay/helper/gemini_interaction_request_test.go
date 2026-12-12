package helper

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Only synchronous model interactions can be relayed and billed; agent and
// background runs complete after the response and are rejected up front.
func TestGetAndValidateGeminiInteractionRequest(t *testing.T) {
	gin.SetMode(gin.TestMode)
	tests := []struct {
		name    string
		body    string
		wantErr string
	}{
		{name: "model with text input", body: `{"model":"gemini-3.8-flash","input":"hi","stream":true}`},
		{name: "chained turn", body: `{"model":"gemini-3.8-flash","input":"again","previous_interaction_id":"v1_abc"}`},
		{name: "agent rejected", body: `{"agent":"deep-research-preview-04-2026","input":"hi"}`, wantErr: "agent interactions are not supported"},
		{name: "model required", body: `{"input":"hi"}`, wantErr: "model is required"},
		{name: "input required", body: `{"model":"gemini-3.8-flash"}`, wantErr: "input is required"},
		{name: "background rejected", body: `{"model":"gemini-3.8-flash","input":"hi","background":true}`, wantErr: "background interactions are not supported"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c, _ := gin.CreateTestContext(httptest.NewRecorder())
			c.Request = httptest.NewRequest(http.MethodPost, "/v1beta/interactions", bytes.NewBufferString(tt.body))
			c.Request.Header.Set("Content-Type", "application/json")

			request, err := GetAndValidateGeminiInteractionRequest(c)
			if tt.wantErr != "" {
				require.Error(t, err)
				assert.Contains(t, err.Error(), tt.wantErr)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, "gemini-3.8-flash", request.Model)
		})
	}
}
