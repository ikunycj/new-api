package controller

import (
	"net/http"
	"strconv"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"

	"github.com/gin-gonic/gin"
)

func GetAllLogs(c *gin.Context) {
	pageInfo := common.GetPageQuery(c)
	logType, _ := strconv.Atoi(c.Query("type"))
	startTimestamp, _ := strconv.ParseInt(c.Query("start_timestamp"), 10, 64)
	endTimestamp, _ := strconv.ParseInt(c.Query("end_timestamp"), 10, 64)
	keyword := c.Query("keyword")
	if keyword == "" {
		keyword = c.Query("username")
	}
	tokenName := c.Query("token_name")
	modelName := c.Query("model_name")
	channel, _ := strconv.Atoi(c.Query("channel"))
	group := c.Query("group")
	requestId := c.Query("request_id")
	upstreamRequestId := c.Query("upstream_request_id")
	logs, total, err := model.GetAllLogs(logType, startTimestamp, endTimestamp, modelName, keyword, tokenName, pageInfo.GetStartIdx(), pageInfo.GetPageSize(), channel, group, requestId, upstreamRequestId)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	pageInfo.SetTotal(int(total))
	pageInfo.SetItems(logs)
	common.ApiSuccess(c, pageInfo)
	return
}

func GetUserLogs(c *gin.Context) {
	if c.Query("channel") != "" || c.Query("channel_id") != "" || c.Query("upstream_request_id") != "" {
		common.ApiErrorMsg(c, "不支持按内部渠道或上游请求 ID 查询")
		return
	}
	pageInfo := common.GetPageQuery(c)
	userId := c.GetInt("id")
	logType, _ := strconv.Atoi(c.Query("type"))
	startTimestamp, _ := strconv.ParseInt(c.Query("start_timestamp"), 10, 64)
	endTimestamp, _ := strconv.ParseInt(c.Query("end_timestamp"), 10, 64)
	tokenName := c.Query("token_name")
	modelName := c.Query("model_name")
	keyword := c.Query("keyword")
	group := c.Query("group")
	requestId := c.Query("request_id")
	upstreamRequestId := c.Query("upstream_request_id")
	logs, total, err := model.GetUserLogs(userId, logType, startTimestamp, endTimestamp, modelName, keyword, tokenName, pageInfo.GetStartIdx(), pageInfo.GetPageSize(), group, requestId, upstreamRequestId)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	pageInfo.SetTotal(int(total))
	pageInfo.SetItems(logs)
	common.ApiSuccess(c, pageInfo)
	return
}

// Deprecated: SearchAllLogs 已废弃，前端未使用该接口。
func SearchAllLogs(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{
		"success": false,
		"message": "该接口已废弃",
	})
}

// Deprecated: SearchUserLogs 已废弃，前端未使用该接口。
func SearchUserLogs(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{
		"success": false,
		"message": "该接口已废弃",
	})
}

func GetLogByKey(c *gin.Context) {
	if c.Query("channel") != "" || c.Query("channel_id") != "" || c.Query("upstream_request_id") != "" {
		common.ApiErrorMsg(c, "不支持按内部渠道或上游请求 ID 查询")
		return
	}
	tokenId := c.GetInt("token_id")
	if tokenId == 0 {
		c.JSON(200, gin.H{
			"success": false,
			"message": "无效的令牌",
		})
		return
	}
	logs, err := model.GetLogByTokenId(tokenId)
	if err != nil {
		c.JSON(200, gin.H{
			"success": false,
			"message": err.Error(),
		})
		return
	}
	c.JSON(200, gin.H{
		"success": true,
		"message": "",
		"data":    logs,
	})
}

func GetLogsStat(c *gin.Context) {
	channel, _ := strconv.Atoi(c.Query("channel"))
	keyword := c.Query("keyword")
	if keyword == "" {
		keyword = c.Query("username")
	}
	writeLogStats(c, model.LogStatFilters{
		Channel:           channel,
		Keyword:           keyword,
		UpstreamRequestID: c.Query("upstream_request_id"),
	})
}

func GetLogsSelfStat(c *gin.Context) {
	if c.Query("channel") != "" || c.Query("channel_id") != "" || c.Query("upstream_request_id") != "" {
		common.ApiErrorMsg(c, "不支持按内部渠道或上游请求 ID 查询")
		return
	}
	writeLogStats(c, model.LogStatFilters{UserID: c.GetInt("id"), Keyword: c.Query("keyword")})
}

func writeLogStats(c *gin.Context, filters model.LogStatFilters) {
	filters.StartTimestamp, _ = strconv.ParseInt(c.Query("start_timestamp"), 10, 64)
	filters.EndTimestamp, _ = strconv.ParseInt(c.Query("end_timestamp"), 10, 64)
	filters.TokenName = c.Query("token_name")
	filters.ModelName = c.Query("model_name")
	filters.Group = c.Query("group")
	filters.RequestID = c.Query("request_id")
	stat, err := model.SumUsedQuota(c.Request.Context(), filters)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	common.ApiSuccess(c, stat)
}

func GetLogAnalytics(c *gin.Context) {
	logType, _ := strconv.Atoi(c.Query("type"))
	startTimestamp, _ := strconv.ParseInt(c.Query("start_timestamp"), 10, 64)
	endTimestamp, _ := strconv.ParseInt(c.Query("end_timestamp"), 10, 64)
	channel, _ := strconv.Atoi(c.Query("channel"))
	userLimit, _ := strconv.Atoi(c.Query("user_limit"))
	timezoneOffset, _ := strconv.Atoi(c.Query("timezone_offset"))

	analytics, err := model.GetLogAnalytics(model.LogAnalyticsFilters{
		LogType:        logType,
		StartTimestamp: startTimestamp,
		EndTimestamp:   endTimestamp,
		ModelName:      c.Query("model_name"),
		Keyword:        c.Query("keyword"),
		TokenName:      c.Query("token_name"),
		Channel:        channel,
		Group:          c.Query("group"),
		Granularity:    c.DefaultQuery("granularity", "hour"),
		TimezoneOffset: timezoneOffset,
		UserKeyword:    c.Query("user_keyword"),
		UserLimit:      userLimit,
	})
	if err != nil {
		common.ApiErrorMsg(c, err.Error())
		return
	}
	common.ApiSuccess(c, analytics)
}

func GetLogCacheTrend(c *gin.Context) {
	startTimestamp, _ := strconv.ParseInt(c.Query("start_timestamp"), 10, 64)
	endTimestamp, _ := strconv.ParseInt(c.Query("end_timestamp"), 10, 64)
	timezoneOffset, _ := strconv.Atoi(c.Query("timezone_offset"))

	filters := model.LogCacheTrendFilters{
		Dimension:      model.LogCacheTrendDimension(c.DefaultQuery("dimension", "group")),
		StartTimestamp: startTimestamp,
		EndTimestamp:   endTimestamp,
		Granularity:    c.DefaultQuery("granularity", "hour"),
		TimezoneOffset: timezoneOffset,
	}
	rev, ok := usageRevision(c)
	if !ok {
		return
	}
	filters.Revision = rev
	trend, err := model.GetConsoleCacheTrend(c.Request.Context(), filters)
	writeUsageChart(c, trend, err)
}

func GetLogFilterOptions(c *gin.Context) {
	options, err := model.GetLogFilterOptions()
	if err != nil {
		common.ApiError(c, err)
		return
	}
	common.ApiSuccess(c, options)
}
