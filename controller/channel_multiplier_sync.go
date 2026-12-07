package controller

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/service"
	"gorm.io/gorm"
)

type channelMultiplierSyncHandler struct{}

func (channelMultiplierSyncHandler) Type() string            { return "channel_multiplier_sync" }
func (channelMultiplierSyncHandler) Interval() time.Duration { return time.Minute }
func (channelMultiplierSyncHandler) NewPayload() any         { return nil }
func (channelMultiplierSyncHandler) Enabled() bool {
	ids, err := model.DueChannelMultiplierSyncs(context.Background(), 1)
	if err != nil {
		common.SysError("查询待同步渠道倍率失败：" + err.Error())
		return false
	}
	return len(ids) > 0
}

func (channelMultiplierSyncHandler) Run(ctx context.Context, task *model.SystemTask, runnerID string) {
	ids, err := model.DueChannelMultiplierSyncs(ctx, 0)
	updated, failed := 0, 0
	for _, id := range ids {
		var channel *model.Channel
		channel, err = model.GetChannelById(id, true)
		if errors.Is(err, gorm.ErrRecordNotFound) {
			err = nil
			continue
		}
		if err != nil {
			break
		}
		if !channel.PriceMultiplierAutoSync || channel.PriceMultiplierCheckedAt > time.Now().Add(-time.Hour).Unix() {
			continue
		}
		rate, fetchErr := fetchChannelMultiplier(ctx, channel)
		if ctx.Err() != nil {
			err = ctx.Err()
			break
		}
		message := ""
		if fetchErr != nil {
			message = fetchErr.Error()
		}
		var saved bool
		saved, err = channel.SaveMultiplierSync(ctx, rate, message)
		if err != nil {
			break
		}
		if !saved {
			continue
		}
		if fetchErr == nil {
			updated++
		} else {
			failed++
		}
	}
	if updated > 0 {
		model.InitChannelCache()
	}
	result := map[string]int{"synced": updated, "failed": failed}
	if err == nil && failed > 0 {
		err = fmt.Errorf("%d 个渠道倍率同步失败，详情见渠道倍率旁的状态", failed)
	}
	if err != nil {
		finishSystemTaskHandler(task, runnerID, model.SystemTaskStatusFailed, result, err)
		return
	}
	finishSystemTaskHandler(task, runnerID, model.SystemTaskStatusSucceeded, result, nil)
}

func fetchChannelMultiplier(ctx context.Context, channel *model.Channel) (float64, error) {
	root, err := url.Parse(strings.TrimSpace(channel.GetBaseURL()))
	if err != nil || root.Host == "" || (root.Scheme != "https" && root.Scheme != "http") || root.User != nil || root.RawQuery != "" || root.Fragment != "" {
		return 0, errors.New("请配置有效的上游 Base URL")
	}
	base := strings.TrimSuffix(strings.TrimRight(root.String(), "/"), "/v1")
	key, err := channel.MultiplierSyncKey(ctx)
	if err != nil {
		return 0, errors.New("无法读取渠道最近使用的 Key")
	}
	key = strings.TrimSpace(key)
	if key == "" {
		return 0, errors.New("渠道没有可用的 API Key")
	}
	client, err := service.NewProxyHttpClient(channel.GetSetting().Proxy)
	if err != nil {
		return 0, errors.New("渠道代理配置无效")
	}
	// Use the same proxy as the channel and keep its bearer credential on this origin.
	scoped := &http.Client{Transport: client.Transport, Timeout: 12 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	var logs struct {
		Success *bool `json:"success"`
		Data    []struct {
			Type  int    `json:"type"`
			Other string `json:"other"`
		} `json:"data"`
	}
	status, err := readMultiplierEndpoint(ctx, scoped, base+"/api/log/token", key, &logs)
	if err != nil {
		return 0, err
	}
	if status == http.StatusOK && logs.Success != nil {
		if !*logs.Success {
			return 0, errors.New("New API 拒绝读取消费日志")
		}
		for _, log := range logs.Data {
			if log.Type != model.LogTypeConsume {
				continue
			}
			var billing struct {
				GroupRatio     float64  `json:"group_ratio"`
				UserGroupRatio *float64 `json:"user_group_ratio"`
			}
			if common.UnmarshalJsonStr(log.Other, &billing) != nil {
				return 0, errors.New("最近一笔消费的倍率信息无效")
			}
			rate := billing.GroupRatio
			if billing.UserGroupRatio != nil && *billing.UserGroupRatio >= 0 {
				rate = *billing.UserGroupRatio
			}
			return validUpstreamMultiplier(rate)
		}
		return 0, errors.New("New API 尚无可读取的消费记录")
	}
	var billing struct {
		Object string  `json:"object"`
		Rate   float64 `json:"effective_rate_multiplier"`
	}
	billingStatus, err := readMultiplierEndpoint(ctx, scoped, base+"/v1/sub2api/billing", key, &billing)
	if err != nil {
		return 0, err
	}
	if billingStatus != http.StatusOK || billing.Object != "sub2api.key_billing" {
		return 0, fmt.Errorf("未取得上游倍率（New API HTTP %d，Sub2API HTTP %d）", status, billingStatus)
	}
	return validUpstreamMultiplier(billing.Rate)
}

func validUpstreamMultiplier(rate float64) (float64, error) {
	if !(rate > 0 && rate <= model.MaxChannelPriceMultiplier) {
		return 0, fmt.Errorf("上游倍率缺失或超出可保存范围 (0, %d]", model.MaxChannelPriceMultiplier)
	}
	return rate, nil
}

func readMultiplierEndpoint(ctx context.Context, client *http.Client, endpoint, key string, out any) (int, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return 0, errors.New("倍率查询地址无效")
	}
	req.Header.Set("Authorization", "Bearer "+key)
	req.Header.Set("Accept", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		return 0, errors.New("连接上游倍率接口失败")
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusTooManyRequests {
		return resp.StatusCode, errors.New("上游倍率接口限流 (HTTP 429)")
	}
	if resp.StatusCode == http.StatusOK {
		const maxBody = 8 << 20
		body, err := io.ReadAll(io.LimitReader(resp.Body, maxBody+1))
		if err != nil || len(body) > maxBody {
			return resp.StatusCode, errors.New("无法读取完整的上游倍率响应")
		}
		// Some deployments serve the web app for unknown paths.
		if bytes.HasPrefix(bytes.TrimSpace(body), []byte("{")) && common.Unmarshal(body, out) != nil {
			return resp.StatusCode, errors.New("上游倍率响应格式无效")
		}
	}
	return resp.StatusCode, nil
}
