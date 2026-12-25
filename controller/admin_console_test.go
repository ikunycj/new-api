package controller

import (
	"net/http/httptest"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/i18n"
	"github.com/QuantumNous/new-api/model"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestAdminConsoleStatsLanguage(t *testing.T) {
	require.NoError(t, i18n.Init())
	start := time.Date(2026, 12, 1, 12, 30, 0, 0, time.Local)
	for _, tc := range []struct {
		lang, coverage, profit string
	}{
		{"", "Statistics begin at " + start.Format("2006-01-02 15:04 MST") + ".", "Channel costs or pricing details are incomplete."},
		{"zh-CN", "统计起点为 " + start.Format("2006-01-02 15:04 MST"), "渠道成本或计价信息不完整"},
	} {
		c, _ := gin.CreateTestContext(httptest.NewRecorder())
		c.Request = httptest.NewRequest("GET", "/api/admin/console", nil)
		c.Request.Header.Set("Accept-Language", tc.lang)
		stats := model.AdminConsoleStats{
			Coverage: &model.AdminConsoleCoverage{
				Status:          "missing",
				CollectionStart: start.Unix(),
				Reason:          "统计起点为 " + start.Format("2006-01-02 15:04 MST"),
			},
			ProfitUnavailableReason: model.ConsoleProfitPricing,
		}
		localizeAdminConsoleStats(c, &stats)
		assert.Equal(t, tc.coverage, stats.Coverage.Reason, tc.lang)
		assert.Equal(t, tc.profit, stats.ProfitUnavailableReason, tc.lang)
	}
}

func TestAdminConsoleDistinguishesExpiredLogsFromIncidents(t *testing.T) {
	require.NoError(t, i18n.Init())
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest("GET", "/api/admin/console", nil)
	c.Request.Header.Set("Accept-Language", "zh-CN")
	stats := model.AdminConsoleStats{Coverage: &model.AdminConsoleCoverage{
		Status: "partial", Reason: "原始日志已过期",
	}}
	localizeAdminConsoleStats(c, &stats)
	assert.Contains(t, stats.Coverage.Reason, "原始日志已过期")
	assert.NotContains(t, stats.Coverage.Reason, "采集异常")

	stats.Coverage.PerformanceAvailable = true
	stats.Coverage.Incidents = []model.UsageGap{{Reason: "write_failed"}}
	stats.Coverage.Reason = "采集异常"
	localizeAdminConsoleStats(c, &stats)
	assert.Contains(t, stats.Coverage.Reason, "采集异常")
	assert.Contains(t, stats.Coverage.Reason, " 5 分钟区间")
}
