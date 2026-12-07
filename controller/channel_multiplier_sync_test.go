package controller

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/QuantumNous/new-api/model"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestFetchChannelMultiplier(t *testing.T) {
	for _, tt := range []struct {
		name, logs, sub string
		want            float64
		wantErr         string
	}{
		{"latest consumption after error", `{"success":true,"data":[{"type":5},{"type":2,"other":"{\"group_ratio\":0.75,\"user_group_ratio\":-1}"},{"type":2,"other":"{\"group_ratio\":1}"}]}`, "", 0.75, ""},
		{"user rate", `{"success":true,"data":[{"type":2,"other":"{\"group_ratio\":1,\"user_group_ratio\":0.5}"}]}`, "", 0.5, ""},
		{"no consumption", `{"success":true,"data":[]}`, "", 0, "尚无"},
		{"invalid latest consumption", `{"success":true,"data":[{"type":2,"other":"{}"},{"type":2,"other":"{\"group_ratio\":1}"}]}`, "", 0, "可保存范围"},
		{"sub2api current rate", "<html></html>", `{"object":"sub2api.key_billing","group_rate_multiplier":2,"effective_rate_multiplier":1.25}`, 1.25, ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				assert.Equal(t, "Bearer test-key", r.Header.Get("Authorization"))
				switch r.URL.Path {
				case "/prefix/api/log/token":
					_, _ = w.Write([]byte(tt.logs))
				case "/prefix/v1/sub2api/billing":
					assert.NotEmpty(t, tt.sub)
					_, _ = w.Write([]byte(tt.sub))
				default:
					t.Errorf("unexpected path %s", r.URL.Path)
					http.NotFound(w, r)
				}
			}))
			defer server.Close()
			base := server.URL + "/prefix/v1/"
			got, err := fetchChannelMultiplier(context.Background(), &model.Channel{Key: "test-key", BaseURL: &base})
			if tt.wantErr != "" {
				require.ErrorContains(t, err, tt.wantErr)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}
