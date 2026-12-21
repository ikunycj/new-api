package controller

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"

	"github.com/gin-gonic/gin"
)

func parseFlowQuotaTimeRange(c *gin.Context) (int64, int64, bool) {
	startTimestamp, err := strconv.ParseInt(c.Query("start_timestamp"), 10, 64)
	if err != nil || startTimestamp <= 0 {
		common.ApiErrorMsg(c, "invalid start_timestamp")
		return 0, 0, false
	}
	endTimestamp, err := strconv.ParseInt(c.Query("end_timestamp"), 10, 64)
	if err != nil || endTimestamp <= 0 {
		common.ApiErrorMsg(c, "invalid end_timestamp")
		return 0, 0, false
	}
	if endTimestamp < startTimestamp {
		common.ApiErrorMsg(c, "invalid time range")
		return 0, 0, false
	}
	return startTimestamp, endTimestamp, true
}

func usageRevision(c *gin.Context) (int64, bool) {
	value, provided := c.GetQuery("revision")
	if !provided {
		return 0, true
	}
	revision, err := strconv.ParseInt(value, 10, 64)
	if err != nil || revision <= 0 {
		common.ApiErrorMsg(c, "无效的统计版本")
		return 0, false
	}
	return revision, true
}

func writeUsageChart(c *gin.Context, data any, err error) {
	if errors.Is(err, model.ErrUsageRevisionChanged) {
		c.JSON(http.StatusOK, gin.H{"success": false, "code": "usage_revision_changed", "message": err.Error()})
		return
	}
	if err != nil {
		common.ApiError(c, err)
		return
	}
	common.ApiSuccess(c, data)
}

func GetAllQuotaDates(c *gin.Context)    { readQuotaChart(c, false) }
func GetQuotaDatesByUser(c *gin.Context) { readQuotaChart(c, true) }
func readQuotaChart(c *gin.Context, byUser bool) {
	start, end, ok := parseFlowQuotaTimeRange(c)
	if !ok {
		return
	}
	rev, ok := usageRevision(c)
	if !ok {
		return
	}
	var username string
	if !byUser {
		username = c.Query("username")
	}
	dates, err := model.GetConsoleQuotaDates(c.Request.Context(), start, end, byUser, username, rev)
	writeUsageChart(c, dates, err)
}

func GetUserQuotaDates(c *gin.Context) {
	userId := c.GetInt("id")
	includeBalance := c.Query("include_balance_usage") == "true"
	var startTimestamp, endTimestamp int64
	if includeBalance {
		var ok bool
		startTimestamp, endTimestamp, ok = parseFlowQuotaTimeRange(c)
		if !ok {
			return
		}
	} else {
		startTimestamp, _ = strconv.ParseInt(c.Query("start_timestamp"), 10, 64)
		endTimestamp, _ = strconv.ParseInt(c.Query("end_timestamp"), 10, 64)
	}
	// 判断时间跨度是否超过 1 个月
	if endTimestamp-startTimestamp > 2592000 {
		c.JSON(http.StatusOK, gin.H{
			"success": false,
			"message": "时间跨度不能超过 1 个月",
		})
		return
	}
	dates, balance, err := model.GetUserQuotaUsage(c.Request.Context(), userId, startTimestamp, endTimestamp, includeBalance)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	for _, date := range dates {
		date.ChannelID = common.PublicChannelID
		date.ChannelName = common.PublicChannelName
	}
	response := gin.H{
		"success": true,
		"message": "",
		"data":    dates,
	}
	if balance != nil {
		response["balance_usage"] = balance
	}
	c.JSON(http.StatusOK, response)
}

func GetUserQuotaSummary(c *gin.Context) {
	summary, err := model.GetUserQuotaSummary(c.GetInt("id"))
	if err != nil {
		common.ApiError(c, err)
		return
	}
	common.ApiSuccess(c, summary)
}

func GetAllFlowQuotaDates(c *gin.Context) {
	startTimestamp, endTimestamp, ok := parseFlowQuotaTimeRange(c)
	if !ok {
		return
	}
	username := c.Query("username")
	dates, err := model.GetFlowQuotaData(startTimestamp, endTimestamp, username, 0, c.GetInt("role"))
	if err != nil {
		common.ApiError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "",
		"data":    dates,
	})
	return
}

func GetUserFlowQuotaDates(c *gin.Context) {
	userId := c.GetInt("id")
	startTimestamp, endTimestamp, ok := parseFlowQuotaTimeRange(c)
	if !ok {
		return
	}
	if endTimestamp-startTimestamp > 2592000 {
		c.JSON(http.StatusOK, gin.H{
			"success": false,
			"message": "时间跨度不能超过 1 个月",
		})
		return
	}
	dates, err := model.GetFlowQuotaData(startTimestamp, endTimestamp, "", userId, common.RoleCommonUser)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "",
		"data":    dates,
	})
	return
}
