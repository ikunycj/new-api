package console_setting

import (
	"strings"
	"testing"

	"github.com/QuantumNous/new-api/common"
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
		{"content":"current","publishDate":"2021-01-01T00:00:00Z","expiresAt":"2200-02-01T00:00:00Z","withdrawn":false,"silent":true,"pinned":true,"importance":5}
	]`
	require.NoError(t, ValidateConsoleSettings(config.Announcements, "Announcements"))
	items := GetAnnouncements()
	require.Len(t, items, 2)
	assert.Equal(t, "current", items[0]["content"])
	assert.Equal(t, true, items[0]["pinned"])
	assert.Equal(t, true, items[0]["silent"])
	assert.EqualValues(t, 5, items[0]["importance"])
	assert.Equal(t, "permanent", items[1]["content"])
	assert.EqualValues(t, 1, items[1]["importance"])
}

func TestLegacyAnnouncementImportance(t *testing.T) {
	config := GetConsoleSetting()
	previous := config.Announcements
	t.Cleanup(func() { config.Announcements = previous })
	config.Announcements = `[
		{"content":"legacy ongoing","publishDate":"2020-01-01T00:00:00Z","type":"ongoing"},
		{"content":"legacy success","publishDate":"2020-01-01T00:00:00Z","type":"success"},
		{"content":"legacy warning","publishDate":"2020-01-01T00:00:00Z","type":"warning"},
		{"content":"legacy error","publishDate":"2020-01-01T00:00:00Z","type":"error"},
		{"content":"explicit","publishDate":"2020-01-01T00:00:00Z","type":"error","importance":1}
	]`
	require.NoError(t, ValidateConsoleSettings(config.Announcements, "Announcements"))
	items := GetAnnouncements()
	require.Len(t, items, 5)
	for index, legacyType := range []string{"ongoing", "success", "warning", "error"} {
		assert.Equal(t, legacyType, items[index]["type"])
		assert.EqualValues(t, index+2, items[index]["importance"])
	}
	assert.EqualValues(t, 1, items[4]["importance"])
}

func TestAnnouncementInvalidSettings(t *testing.T) {
	for _, field := range []string{`"expiresAt":"yesterday"`, `"expiresAt":"2020-01-01T00:00:00Z"`, `"silent":"false"`, `"pinned":1`, `"withdrawn":"false"`, `"extra":{}`, `"extra":null`} {
		assert.Error(t, ValidateConsoleSettings(`[{"content":"news","publishDate":"2020-01-01T00:00:00Z",`+field+`}]`, "Announcements"), field)
	}
}

func TestAnnouncementMultilineBody(t *testing.T) {
	config := GetConsoleSetting()
	previous := config.Announcements
	t.Cleanup(func() { config.Announcements = previous })
	for _, test := range []struct {
		name string
		body string
	}{
		{name: "Chinese text", body: strings.Repeat("这是公告正文的完整内容。\n", 40)},
		{name: "HTML", body: "<section>\n" + strings.Repeat("<p>更多内容 <strong>请查看详情</strong></p>\n", 20) + "</section>"},
		{name: "empty body", body: ""},
	} {
		t.Run(test.name, func(t *testing.T) {
			raw, err := common.Marshal([]map[string]string{{
				"content": "公告标题", "publishDate": "2020-01-01T00:00:00Z", "extra": test.body,
			}})
			require.NoError(t, err)
			require.NoError(t, ValidateConsoleSettings(string(raw), "Announcements"))
			config.Announcements = string(raw)
			items := GetAnnouncements()
			require.Len(t, items, 1)
			assert.Equal(t, test.body, items[0]["extra"])
		})
	}
}

func TestAnnouncementInvalidImportance(t *testing.T) {
	for _, value := range []string{`0`, `6`, `3.5`, `"4"`, `true`, `null`} {
		err := ValidateConsoleSettings(`[{"content":"news","publishDate":"2020-01-01T00:00:00Z","importance":`+value+`}]`, "Announcements")
		assert.ErrorContains(t, err, "重要程度必须是1到5之间的整数", value)
	}
}

func TestAnnouncementLocaleSelection(t *testing.T) {
	config := GetConsoleSetting()
	previous := config.Announcements
	t.Cleanup(func() { config.Announcements = previous })
	source := map[string]interface{}{"locale": "zh-CN", "content": "原文标题", "extra": "原文正文"}
	hash := announcementSourceHash(source)
	config.Announcements = `[{"id":"translated","locale":"zh-CN","content":"原文标题","extra":"原文正文","publishDate":"2020-01-01T00:00:00Z","translations":{"en":{"content":"Translated title","extra":"Translated body","source_hash":"` + hash + `"} }},{"id":"stale","locale":"zh-CN","content":"更新后的原文","publishDate":"2020-01-02T00:00:00Z","translations":{"en":{"content":"Old title","source_hash":"old"}}}]`
	items := GetAnnouncementsForLocale("en")
	require.Len(t, items, 2)
	assert.Equal(t, "更新后的原文", items[0]["content"])
	assert.Equal(t, "Translated title", items[1]["content"])
	assert.Equal(t, "Translated body", items[1]["extra"])
	assert.Equal(t, "en", items[1]["locale"])
	assert.NotContains(t, items[1], "translations")
}
