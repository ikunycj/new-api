package service

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/model"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/relaykit/types"
	"github.com/QuantumNous/new-api/setting/model_setting"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestViolationFeeDebitsWalletWithoutCountingRequestPostgres(t *testing.T) {
	setupImageBillingPostgres(t)
	require.NoError(t, model.DB.AutoMigrate(&model.Channel{}, &model.Token{}, &model.UsageIncident{}))
	require.NoError(t, model.CreateLogSchema(model.LOG_DB, time.Now()))
	settings := model_setting.GetGrokSettings()
	previous := *settings
	t.Cleanup(func() { *settings = previous })
	settings.ViolationDeductionEnabled = true
	settings.ViolationDeductionAmount = 0.05

	const initialQuota, fee = 1_000_000, 12_500 // $0.05 x 0.5 x 500,000 quota/USD
	require.NoError(t, model.DB.Create(&model.User{
		Id: 7, Username: "fee-user", Quota: initialQuota, UsedQuota: 300, RequestCount: 9,
	}).Error)
	seedToken(t, 8, 7, "fee-test", initialQuota)
	require.NoError(t, model.DB.Create(&model.Channel{
		Id: 23, Name: "fee-channel", Key: "test", PriceMultiplierMode: model.ChannelPriceMultiplierModeCount, PricePerRequestCNY: 1,
	}).Error)
	ctx, _ := gin.CreateTestContext(httptest.NewRecorder())
	ctx.Request = httptest.NewRequest(http.MethodPost, "/v1/chat/completions", nil)
	info := &relaycommon.RelayInfo{
		UserId: 7, TokenId: 8, TokenKey: "fee-test", UsingGroup: "default", StartTime: time.Now(),
		OriginModelName: "grok", ChannelMeta: &relaycommon.ChannelMeta{ChannelId: 23},
		PriceData: types.PriceData{GroupRatioInfo: types.GroupRatioInfo{GroupRatio: 0.5}},
	}
	apiErr := types.NewErrorWithStatusCode(errors.New("rejected"), types.ErrorCodeViolationFeeGrokCSAM, http.StatusBadRequest)
	require.True(t, ChargeViolationFeeIfNeeded(ctx, info, apiErr))

	var user model.User
	require.NoError(t, model.DB.First(&user, info.UserId).Error)
	assert.Equal(t, initialQuota-fee, user.Quota)
	assert.Equal(t, 300+fee, user.UsedQuota)
	assert.Equal(t, 9, user.RequestCount)
	assert.Equal(t, initialQuota-fee, getTokenRemainQuota(t, info.TokenId))
	var channelQuota int64
	require.NoError(t, model.DB.Model(&model.Channel{}).Where("id = ?", info.ChannelId).Pluck("used_quota", &channelQuota).Error)
	assert.Equal(t, int64(fee), channelQuota)

	stat, err := model.SumUsedQuota(ctx.Request.Context(), model.LogStatFilters{UserID: info.UserId})
	require.NoError(t, err)
	assert.Equal(t, fee, stat.Quota)
	assert.Zero(t, stat.Rpm)
	log := getLastLog(t)
	require.NotNil(t, log)
	require.NotNil(t, log.CostQuota)
	assert.True(t, log.CostQuota.IsZero(), "the fee must not add a per-request upstream charge")
}
