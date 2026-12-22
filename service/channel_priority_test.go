package service

import (
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/setting/ratio_setting"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCalculateChannelPriorityScoresUsesMultiplierAndFullReference(t *testing.T) {
	channels := []*model.Channel{
		{
			Id:                      95001,
			Status:                  common.ChannelStatusEnabled,
			Group:                   "priority-test",
			PriceMultiplier:         0.10,
			Last24hProbeSuccessRate: 95,
			Last24hProbeSampleCount: 100,
		},
		{
			Id:                      95002,
			Status:                  common.ChannelStatusEnabled,
			Group:                   "priority-test",
			PriceMultiplier:         0.11,
			Last24hProbeSuccessRate: 95,
			Last24hProbeSampleCount: 100,
		},
		{
			Id:                      95003,
			Status:                  common.ChannelStatusEnabled,
			Group:                   "priority-test",
			PriceMultiplier:         0.14,
			Last24hProbeSuccessRate: 95,
			Last24hProbeSampleCount: 100,
		},
	}

	// Simulate a paginated response: the cheapest channel is only in the
	// reference set, so the page's scores must still use its multiplier.
	page := []*model.Channel{channels[1], channels[2]}
	CalculateChannelPriorityScores(page, channels, "priority-test")

	require.NotNil(t, page[0].PriorityScore)
	require.NotNil(t, page[1].PriorityScore)
	assert.InDelta(t, 94.3636, *page[0].PriorityScore, 0.0001)
	assert.InDelta(t, 86.5714, *page[1].PriorityScore, 0.0001)
}

func TestSortChannelsByPriorityOrdersScoresInRequestedDirection(t *testing.T) {
	channels := []*model.Channel{
		{
			Id:                      95011,
			Status:                  common.ChannelStatusEnabled,
			Group:                   "priority-sort-test",
			PriceMultiplier:         0.10,
			Last24hProbeSuccessRate: 95,
			Last24hProbeSampleCount: 100,
		},
		{
			Id:                      95012,
			Status:                  common.ChannelStatusEnabled,
			Group:                   "priority-sort-test",
			PriceMultiplier:         0.14,
			Last24hProbeSuccessRate: 95,
			Last24hProbeSampleCount: 100,
		},
	}

	descending := []*model.Channel{channels[1], channels[0]}
	SortChannelsByPriority(descending, channels, "priority-sort-test", true)
	assert.Equal(t, 95011, descending[0].Id)
	assert.Equal(t, 95012, descending[1].Id)

	ascending := []*model.Channel{channels[0], channels[1]}
	SortChannelsByPriority(ascending, channels, "priority-sort-test", false)
	assert.Equal(t, 95012, ascending[0].Id)
	assert.Equal(t, 95011, ascending[1].Id)
}

func TestChannelPriorityUsesRecentTestTTFTFromFullReferenceSet(t *testing.T) {
	const group = "priority-recent-ttft-test"
	previousRatios := ratio_setting.GroupRatio2JSONString()
	previousStrategies := ratio_setting.PricingGroupRoutingStrategy2JSONString()
	t.Cleanup(func() {
		require.NoError(t, ratio_setting.UpdateGroupRatioByJSONString(previousRatios))
		require.NoError(t, ratio_setting.UpdatePricingGroupRoutingStrategyByJSONString(previousStrategies))
	})
	require.NoError(t, ratio_setting.UpdateGroupRatioByJSONString(`{"`+group+`":1}`))
	require.NoError(t, ratio_setting.UpdatePricingGroupRoutingStrategyByJSONString(`{
		"strategies":{"recent":{"name":"最近测试 TTFT","price_weight":0,"availability_weight":0,"load_weight":0,"ttft_weight":0,"recent_test_ttft_weight":100}},
		"group_bindings":{"`+group+`":"recent"}
	}`))

	fast := &model.Channel{
		Id:             95021,
		Status:         common.ChannelStatusEnabled,
		Group:          group,
		LastTestTTFTMs: 100,
	}
	medium := &model.Channel{
		Id:             95022,
		Status:         common.ChannelStatusEnabled,
		Group:          group,
		LastTestTTFTMs: 200,
	}
	slow := &model.Channel{
		Id:             95023,
		Status:         common.ChannelStatusEnabled,
		Group:          group,
		LastTestTTFTMs: 400,
	}
	reference := []*model.Channel{fast, medium, slow}
	page := []*model.Channel{slow, medium}

	CalculateChannelPriorityScores(page, reference, group)
	require.NotNil(t, page[0].PriorityScore)
	require.NotNil(t, page[1].PriorityScore)
	// The omitted fast channel establishes the 100ms baseline. If scoring used
	// only the paginated page, the medium channel would incorrectly score 100.
	assert.InDelta(t, 25, *page[0].PriorityScore, 0.0001)
	assert.InDelta(t, 50, *page[1].PriorityScore, 0.0001)

	SortChannelsByPriority(page, reference, group, true)
	assert.Equal(t, medium.Id, page[0].Id)
	assert.Equal(t, slow.Id, page[1].Id)
	assert.InDelta(t, 50, *page[0].PriorityScore, 0.0001)
	assert.InDelta(t, 25, *page[1].PriorityScore, 0.0001)
}

func TestPriorityScoreIgnoresExcludedPriceAndTTFTBaselines(t *testing.T) {
	const group = "bounded"
	previousRatios := ratio_setting.GroupRatio2JSONString()
	previousStrategies := ratio_setting.PricingGroupRoutingStrategy2JSONString()
	t.Cleanup(func() {
		require.NoError(t, ratio_setting.UpdateGroupRatioByJSONString(previousRatios))
		require.NoError(t, ratio_setting.UpdatePricingGroupRoutingStrategyByJSONString(previousStrategies))
	})
	require.NoError(t, ratio_setting.UpdateGroupRatioByJSONString(`{"bounded":1}`))
	require.NoError(t, ratio_setting.UpdatePricingGroupRoutingStrategyByJSONString(`{
		"strategies":{"bounded":{"name":"限定倍率","price_weight":1,"availability_weight":0,"load_weight":0,"ttft_weight":1,"recent_test_ttft_weight":1,"min_price_multiplier":0.5,"max_price_multiplier":1}},
		"group_bindings":{"bounded":"bounded"}
	}`))
	reference := []*model.Channel{
		{Id: 96101, Status: common.ChannelStatusEnabled, Group: group, PriceMultiplier: 0.49, Last24hAverageTTFTMs: 1, LastTestTTFTMs: 1},
		{Id: 96102, Status: common.ChannelStatusEnabled, Group: group, PriceMultiplier: 0.5, Last24hAverageTTFTMs: 50, LastTestTTFTMs: 50},
		{Id: 96103, Status: common.ChannelStatusEnabled, Group: group, PriceMultiplier: 1, Last24hAverageTTFTMs: 100, LastTestTTFTMs: 100},
		{Id: 96104, Status: common.ChannelStatusEnabled, Group: group, PriceMultiplier: 1.01, Last24hAverageTTFTMs: 1, LastTestTTFTMs: 1},
	}
	CalculateChannelPriorityScores(reference, reference, group)
	for index, expected := range []float64{0, 100, 50, 0} {
		require.NotNil(t, reference[index].PriorityScore)
		assert.InDelta(t, expected, *reference[index].PriorityScore, 0.0001)
	}
}

func TestChannelPriorityUsesDailyCacheAndExcludesOutOfRangeChannels(t *testing.T) {
	const group = "cache-routing"
	previousRatios := ratio_setting.GroupRatio2JSONString()
	previousStrategies := ratio_setting.PricingGroupRoutingStrategy2JSONString()
	t.Cleanup(func() {
		require.NoError(t, ratio_setting.UpdateGroupRatioByJSONString(previousRatios))
		require.NoError(t, ratio_setting.UpdatePricingGroupRoutingStrategyByJSONString(previousStrategies))
	})
	require.NoError(t, ratio_setting.UpdateGroupRatioByJSONString(`{"cache-routing":1}`))
	require.NoError(t, ratio_setting.UpdatePricingGroupRoutingStrategyByJSONString(`{
		"strategies":{"cache":{"name":"缓存优先","price_weight":1,"availability_weight":0,"load_weight":0,
			"daily_cache_hit_rate_weight":1,"min_daily_cache_hit_rate":60,"max_price_multiplier":1,"max_recent_test_ttft_ms":1000}},
		"group_bindings":{"cache-routing":"cache"}
	}`))
	var channels []*model.Channel
	for i, tc := range []struct {
		read  int64
		price float64
		ttft  float64
		mode  string
	}{
		{5999, 0.1, 100, ""}, // The displayed rate rounds to 60%, but the sample falls short.
		{0, 0.1, 100, ""},
		{6000, 1, 1000, ""},
		{9000, 0.1, 1001, ""},
		{9000, 2, 100, model.ChannelPriceMultiplierModeCount},
		{9000, 2, 100, model.ChannelPriceMultiplierModeCNY},
	} {
		channels = append(channels, &model.Channel{
			Id: i + 1, Status: common.ChannelStatusEnabled, PriceMultiplier: tc.price,
			PriceMultiplierMode: tc.mode, LastTestTTFTMs: tc.ttft,
			DailyCacheInputTokens: common.GetPointer(int64(10000)), DailyCacheReadTokens: common.GetPointer(tc.read),
		})
	}
	channels = append(channels, &model.Channel{Id: 7, Status: common.ChannelStatusEnabled})
	channels[0].ForcePriority = common.GetPointer(true)
	CalculateChannelPriorityScores(channels, channels, group)
	for i, expected := range []float64{0, 0, 80, 0, 70, 0, 75} {
		require.NotNil(t, channels[i].PriorityScore)
		assert.InDelta(t, expected, *channels[i].PriorityScore, 1e-9, "channel %d", channels[i].Id)
	}
	SortChannelsByPriority(channels, channels, group, true)
	assert.Equal(t, 3, channels[0].Id)
}
