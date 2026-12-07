package console_setting

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/stretchr/testify/require"
)

func TestValidateChannelErrorWhitelist(t *testing.T) {
	require.NoError(t, ValidateConsoleSettings(`[{"match_type":"status","match_value":"429","response_mode":"custom","custom_code":"rate_limited","custom_type":"rate_limit_error","custom_message":"请稍后重试"},{"match_type":"error","match_value":"quota","response_mode":"passthrough"}]`, "ChannelErrorWhitelist"))
	require.Error(t, ValidateConsoleSettings(`[{"match_type":"status","match_value":"200","response_mode":"passthrough"}]`, "ChannelErrorWhitelist"))
	require.Error(t, ValidateConsoleSettings(`[{"match_type":"error","match_value":"quota","response_mode":"unknown"}]`, "ChannelErrorWhitelist"))
	require.Error(t, ValidateConsoleSettings(`[{"match_type":"error","match_value":"quota","response_mode":"passthrough","custom_code":"bad"}]`, "ChannelErrorWhitelist"))
	require.Error(t, ValidateConsoleSettings(`[{"match_type":"error","match_value":"quota","response_mode":"passthrough"},{"match_type":"error","match_value":"quota","response_mode":"custom","custom_code":"duplicate","custom_type":"server_error","custom_message":"duplicate"}]`, "ChannelErrorWhitelist"))
}

func TestAnnouncementPublication(t *testing.T) {
	config := GetConsoleSetting()
	previous := config.Announcements
	t.Cleanup(func() { config.Announcements = previous })
	config.Announcements = `[
		{"content":"permanent","publishDate":"2020-01-01T00:00:00Z"},
		{"content":"expired","publishDate":"2020-01-01T00:00:00Z","expiresAt":"2020-02-01T00:00:00Z","withdrawn":false,"pinned":true},
		{"content":"withdrawn permanent","publishDate":"2020-01-01T00:00:00Z","withdrawn":true},
		{"content":"withdrawn before expiry","publishDate":"2020-01-01T00:00:00Z","expiresAt":"2200-02-01T00:00:00Z","withdrawn":true,"pinned":true},
		{"content":"scheduled","publishDate":"2200-01-01T00:00:00Z"},
		{"content":"current","publishDate":"2021-01-01T00:00:00Z","expiresAt":"2200-02-01T00:00:00Z","withdrawn":false,"silent":true,"pinned":true}
	]`
	require.NoError(t, ValidateConsoleSettings(config.Announcements, "Announcements"))
	items := GetAnnouncements()
	require.Len(t, items, 2)
	assert.Equal(t, "current", items[0]["content"])
	assert.Equal(t, true, items[0]["pinned"])
	assert.Equal(t, true, items[0]["silent"])
	assert.Equal(t, "permanent", items[1]["content"])
}

func TestAnnouncementInvalidSettings(t *testing.T) {
	for _, field := range []string{`"expiresAt":"yesterday"`, `"expiresAt":"2020-01-01T00:00:00Z"`, `"silent":"false"`, `"pinned":1`, `"withdrawn":"false"`} {
		assert.Error(t, ValidateConsoleSettings(`[{"content":"news","publishDate":"2020-01-01T00:00:00Z",`+field+`}]`, "Announcements"), field)
	}
}
