package controller

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSystemInstanceRejectsInvalidLimits(t *testing.T) {
	for _, body := range []string{
		`{"node_name":"edge","limits":{"upload_mbps":-1,"download_mbps":1,"traffic_gb":null}}`,
		`{"node_name":"edge","limits":{"upload_mbps":25,"download_mbps":0,"traffic_gb":1}}`,
		`{"node_name":"edge","limits":{"upload_mbps":25,"download_mbps":1,"traffic_gb":"500"}}`,
		`{"node_name":"edge","limits":{"upload_mbps":25,"download_mbps":1}}`,
		`{"node_name":"edge","limits":{"upload_mbps":25,"download_mbps":1,"last_seen_at":0}}`,
		`{"node_name":" ","limits":{"upload_mbps":null,"download_mbps":null,"traffic_gb":null}}`,
	} {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest(http.MethodPut, "/api/system-info/instances/limits", strings.NewReader(body))
		c.Request.Header.Set("Content-Type", "application/json")
		UpdateSystemInstanceLimits(c)
		common.CleanupBodyStorage(c)
		var result struct {
			Success bool   `json:"success"`
			Message string `json:"message"`
		}
		require.NoError(t, common.Unmarshal(w.Body.Bytes(), &result))
		assert.False(t, result.Success, body)
		assert.NotEmpty(t, result.Message)
	}
}

func TestInstanceHealthWithoutSamplesFailsClosed(t *testing.T) {
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/healthz", nil)
	InstanceHealth(c)
	assert.Equal(t, http.StatusServiceUnavailable, w.Code)
	assert.Equal(t, "no-store", w.Header().Get("Cache-Control"))
	assert.Equal(t, "unavailable", w.Body.String())
}
