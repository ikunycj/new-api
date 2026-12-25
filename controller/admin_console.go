package controller

import (
	"strconv"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/i18n"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/service"
	"github.com/QuantumNous/new-api/setting/ratio_setting"
	"github.com/gin-gonic/gin"
)

func parseAdminConsoleTimeRange(c *gin.Context) (startTimestamp, endTimestamp int64, provided, ok bool) {
	startValue, endValue := c.Query("start_timestamp"), c.Query("end_timestamp")
	if startValue == "" && endValue == "" {
		return 0, 0, false, true
	}
	if startValue == "" || endValue == "" {
		common.ApiErrorMsg(c, "start_timestamp and end_timestamp are required together")
		return 0, 0, true, false
	}
	startTimestamp, startErr := strconv.ParseInt(startValue, 10, 64)
	endTimestamp, endErr := strconv.ParseInt(endValue, 10, 64)
	if startErr != nil || startTimestamp <= 0 {
		common.ApiErrorMsg(c, "invalid start_timestamp")
		return 0, 0, true, false
	}
	if endErr != nil || endTimestamp <= 0 {
		common.ApiErrorMsg(c, "invalid end_timestamp")
		return 0, 0, true, false
	}
	if endTimestamp < startTimestamp {
		common.ApiErrorMsg(c, "invalid time range")
		return 0, 0, true, false
	}
	return startTimestamp, endTimestamp, true, true
}

func GetAdminConsole(c *gin.Context) {
	startTimestamp, endTimestamp, _, ok := parseAdminConsoleTimeRange(c)
	if !ok {
		return
	}
	stats, err := model.ReadAdminConsoleStats(c.Request.Context(), startTimestamp, endTimestamp)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	localizeAdminConsoleStats(c, &stats)
	common.ApiSuccess(c, stats)
}

func localizeAdminConsoleStats(c *gin.Context, stats *model.AdminConsoleStats) {
	if coverage := stats.Coverage; coverage != nil && coverage.Reason != "" {
		switch coverage.Status {
		case "missing":
			coverage.Reason = i18n.T(c, i18n.MsgConsoleStarts, map[string]any{"Time": time.Unix(coverage.CollectionStart, 0).In(time.Local).Format("2006-01-02 15:04 MST")})
		case "pending":
			coverage.Reason = i18n.T(c, i18n.MsgConsoleNoBuckets)
		case "unavailable":
			coverage.Reason = i18n.T(c, i18n.MsgConsoleUnavailable)
		case "partial":
			if coverage.PerformanceAvailable {
				coverage.Reason = i18n.T(c, i18n.MsgConsolePartial)
			} else {
				coverage.Reason = i18n.T(c, i18n.MsgConsoleExpired)
			}
		}
	}
	switch stats.ProfitUnavailableReason {
	case model.ConsoleProfitGap:
		stats.ProfitUnavailableReason = i18n.T(c, i18n.MsgConsoleProfitGap)
	case model.ConsoleProfitPricing:
		stats.ProfitUnavailableReason = i18n.T(c, i18n.MsgConsoleProfitPricing)
	}
}

func GetAdminConsoleSystemLoad(c *gin.Context) {
	common.ApiSuccess(c, model.GetAdminConsoleSystemLoad())
}

func GetAdminConsoleRealtime(c *gin.Context) {
	startTimestamp, endTimestamp, provided, ok := parseAdminConsoleTimeRange(c)
	if !ok {
		return
	}
	var (
		stats model.AdminConsoleRealtimeStats
		err   error
	)
	if provided {
		stats, err = model.GetAdminConsoleRealtimeStatsForRange(startTimestamp, endTimestamp)
	} else {
		stats, err = model.GetAdminConsoleRealtimeStats()
	}
	if err != nil {
		common.ApiError(c, err)
		return
	}
	stats.CurrentConcurrency = int64(service.GetTotalPricingGroupConnections(ratio_setting.GetPricingGroupOrder()))
	common.ApiSuccess(c, stats)
}
