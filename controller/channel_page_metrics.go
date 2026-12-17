package controller

import (
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/service"
	"github.com/gin-gonic/gin"
)

func GetChannelPageMetrics(c *gin.Context) {
	var input struct {
		IDs   []int  `json:"ids" binding:"required,min=1,max=1000,dive,gt=0"`
		Group string `json:"group"`
		Model string `json:"model"`
	}
	if err := c.ShouldBindJSON(&input); err != nil {
		common.ApiError(c, err)
		return
	}
	var page []*model.Channel
	if err := model.DB.WithContext(c.Request.Context()).Select("id", "price_multiplier", "price_multiplier_mode", "price_per_request_cny").Where("id IN ?", input.IDs).Find(&page).Error; err != nil {
		common.ApiError(c, err)
		return
	}
	now := time.Now()
	group := model.NormalizeChannelGroupFilter(input.Group)
	pageIDs := channelListIDs(page)
	var ranking map[int]model.ChannelRuntimeMetrics
	if group != "" {
		reference, err := model.SearchChannels("", group, input.Model, false)
		if err != nil {
			common.ApiError(c, err)
			return
		}
		rankingIDs := append(channelListIDs(reference), pageIDs...)
		ranking, err = model.GetChannelRankingMetrics(rankingIDs, now)
		if err != nil {
			common.ApiError(c, err)
			return
		}
		applyChannelRankingMetrics(reference, ranking)
		service.CalculateChannelPriorityScores(page, reference, group)
	}
	metrics, err := model.CompleteChannelRuntimeMetrics(pageIDs, now, ranking)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	applyChannelRuntimeMetrics(page, metrics)
	result := make(map[int]gin.H, len(page))
	for _, ch := range page {
		m := metrics[ch.Id]
		result[ch.Id] = gin.H{
			"usage_coverage":              ch.UsageCoverage,
			"daily_tokens":                ch.DailyTokens,
			"daily_cache_input_tokens":    ch.DailyCacheInputTokens,
			"daily_cache_read_tokens":     ch.DailyCacheReadTokens,
			"daily_cost_cny":              ch.DailyCostCNY,
			"last_test_time":              ch.LastTestTime,
			"last_test_is_auto":           ch.LastTestIsAuto,
			"last_test_ttft_ms":           ch.LastTestTTFTMs,
			"last_test_ttft_at_ms":        m.LastTTFTAtMS,
			"last_24h_ttft_sample_count":  m.Last24hTTFTSampleCount,
			"last_24h_probe_sample_count": m.Last24hProbeSampleCount,
			"last_24h_probe_success_rate": m.Last24hProbeSuccessRate,
			"last_24h_average_ttft_ms":    m.Last24hAverageTTFTMs,
		}
		if group != "" {
			result[ch.Id]["priority_score"] = ch.PriorityScore
		}
	}
	common.ApiSuccess(c, result)
}
