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
	if err := model.DB.WithContext(c.Request.Context()).Select("id", "test_time", "price_multiplier", "price_multiplier_mode").Where("id IN ?", input.IDs).Find(&page).Error; err != nil {
		common.ApiError(c, err)
		return
	}
	now := time.Now()
	group := model.NormalizeChannelGroupFilter(input.Group)
	pageIDs := channelListIDs(page)
	rankingIDs := append([]int(nil), pageIDs...)
	var reference []*model.Channel
	if group != "" {
		var err error
		reference, err = model.SearchChannels("", group, input.Model, false)
		if err != nil {
			common.ApiError(c, err)
			return
		}
		rankingIDs = append(rankingIDs, channelListIDs(reference)...)
	}
	ranking, err := model.GetChannelRankingMetrics(rankingIDs, now)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	if len(reference) > 0 {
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
		result[ch.Id] = gin.H{
			"usage_coverage": ch.UsageCoverage,
			"daily_tokens":   ch.DailyTokens, "total_tokens": ch.TotalTokens,
			"daily_cost_cny": ch.DailyCostCNY, "total_cost_cny": ch.TotalCostCNY,
			"last_test_time": ch.LastTestTime, "last_test_is_auto": ch.LastTestIsAuto,
			"last_test_ttft_ms":               ch.LastTestTTFTMs,
			"last_test_ttft_at_ms":            metrics[ch.Id].LastTTFTAtMS,
			"previous_day_ttft_sample_count":  metrics[ch.Id].PreviousDayTTFTSampleCount,
			"previous_day_probe_sample_count": ch.PreviousDayProbeSampleCount,
			"previous_day_probe_success_rate": ch.PreviousDayProbeSuccessRate,
			"previous_day_average_ttft_ms":    ch.PreviousDayAverageTTFTMs,
		}
		if group != "" {
			result[ch.Id]["priority_score"] = ch.PriorityScore
		}
	}
	common.ApiSuccess(c, result)
}
