package model

import (
	"context"
	"database/sql/driver"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"math"
	"math/rand"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/logger"
	"github.com/QuantumNous/new-api/relaykit/dto"
	"github.com/QuantumNous/new-api/relaykit/types"

	"github.com/samber/lo"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type Channel struct {
	Id                 int     `json:"id"`
	Type               int     `json:"type" gorm:"default:0"`
	Key                string  `json:"key" gorm:"not null"`
	OpenAIOrganization *string `json:"openai_organization"`
	TestModel          *string `json:"test_model"`
	Status             int     `json:"status" gorm:"default:1"`
	Name               string  `json:"name" gorm:"index"`
	CreatedTime        int64   `json:"created_time" gorm:"bigint"`
	TestTime           int64   `json:"test_time" gorm:"bigint"`
	LastTestTime       int64   `json:"last_test_time" gorm:"-"`
	LastTestIsAuto     bool    `json:"last_test_is_auto" gorm:"-"`
	LastTestTTFTMs     float64 `json:"last_test_ttft_ms" gorm:"-"`
	ResponseTime       int     `json:"response_time"` // in milliseconds
	BaseURL            *string `json:"base_url" gorm:"column:base_url;default:''"`
	Other              string  `json:"other"`
	Balance            float64 `json:"balance"` // in USD
	BalanceUpdatedTime int64   `json:"balance_updated_time" gorm:"bigint"`
	Models             string  `json:"models"`
	Group              string  `json:"group" gorm:"-"`
	UsedQuota          int64   `json:"used_quota" gorm:"bigint;default:0"`
	ModelMapping       *string `json:"model_mapping" gorm:"type:text"`
	//MaxInputTokens     *int    `json:"max_input_tokens" gorm:"default:0"`
	StatusCodeMapping        *string               `json:"status_code_mapping" gorm:"type:varchar(1024);default:''"`
	AutoBan                  *int                  `json:"auto_ban" gorm:"default:0"`
	NotifyOnStatusChange     *bool                 `json:"notify_on_status_change"`
	AutoProbeEnabled         *bool                 `json:"auto_probe_enabled"`
	ProbePeriodMinutes       int                   `json:"probe_period_minutes"`
	ProbeRandomDelayEnabled  bool                  `json:"probe_random_delay_enabled"`
	ProbeStreamEnabled       bool                  `json:"probe_stream_enabled"`
	IQProbeEnabled           bool                  `json:"iq_probe_enabled"`
	IQProbePeriodMinutes     int                   `json:"iq_probe_period_minutes"`
	IQProbeEngine            string                `json:"-" gorm:"type:varchar(16)"`
	IQProbeSampleCount       int                   `json:"iq_probe_sample_count"`
	IQAutoDisableDegraded    bool                  `json:"iq_auto_disable_degraded"`
	IQTestConfidence         *float64              `json:"iq_test_confidence" gorm:"-"`
	IQProbePrediction        string                `json:"iq_probe_prediction" gorm:"-"`
	IQProbeConfidence        *float64              `json:"iq_probe_confidence,omitempty" gorm:"-"`
	IQProbeModelConfidences  map[string]float64    `json:"iq_probe_model_confidences" gorm:"-"`
	IQProbeAt                int64                 `json:"iq_probe_at" gorm:"-"`
	UpstreamMaxRetries       *int                  `json:"upstream_max_retries"`
	MaxConcurrency           *int                  `json:"max_concurrency"`
	CurrentConcurrency       int                   `json:"current_concurrency" gorm:"-"`
	PriceMultiplier          float64               `json:"price_multiplier"`
	PriceMultiplierAutoSync  bool                  `json:"price_multiplier_auto_sync" gorm:"not null;default:false"`
	PriceMultiplierCheckedAt int64                 `json:"price_multiplier_checked_at" gorm:"not null;default:0"`
	PriceMultiplierSyncError string                `json:"price_multiplier_sync_error" gorm:"not null;default:''"`
	PriceMultiplierMode      string                `json:"price_multiplier_mode" gorm:"type:varchar(16)"`
	PricePerRequestCNY       float64               `json:"price_per_request_cny" gorm:"not null;default:0"`
	UsageCoverage            *ChannelUsageCoverage `json:"usage_coverage,omitempty" gorm:"-"`
	DailyTokens              *int64                `json:"daily_tokens" gorm:"-"`
	DailyCacheInputTokens    *int64                `json:"daily_cache_input_tokens" gorm:"-"`
	DailyCacheReadTokens     *int64                `json:"daily_cache_read_tokens" gorm:"-"`
	DailyCostCNY             *float64              `json:"daily_cost_cny" gorm:"-"`
	ForcePriority            *bool                 `json:"force_priority"`
	ForcePriorityScope       string                `json:"force_priority_scope" gorm:"type:varchar(16)"`
	Last24hProbeSuccessRate  float64               `json:"-" gorm:"-"`
	Last24hProbeSampleCount  int                   `json:"-" gorm:"-"`
	Last24hAverageTTFTMs     float64               `json:"-" gorm:"-"`
	PriorityScore            *float64              `json:"priority_score,omitempty" gorm:"-"`
	OtherInfo                string                `json:"other_info"`
	Tag                      *string               `json:"tag" gorm:"index"`
	TagInherited             bool                  `json:"tag_inherited,omitempty" gorm:"-"`
	RemarkInherited          bool                  `json:"remark_inherited,omitempty" gorm:"-"`
	Setting                  *string               `json:"setting" gorm:"type:text"` // 渠道额外设置
	ParamOverride            *string               `json:"param_override" gorm:"type:text"`
	HeaderOverride           *string               `json:"header_override" gorm:"type:text"`
	Remark                   *string               `json:"remark" gorm:"type:varchar(255)" validate:"max=255"`
	// add after v0.8.5
	ChannelInfo ChannelInfo `json:"channel_info" gorm:"type:json"`

	OtherSettings string `json:"settings" gorm:"column:settings"` // 其他设置，存储azure版本等不需要检索的信息，详见dto.ChannelOtherSettings

	// cache info
	Keys []string `json:"-" gorm:"-"`
}

const (
	DefaultChannelProbePeriodMinutes    = 5
	DefaultChannelIQProbePeriodMinutes  = 180
	DefaultChannelIQProbeEngine         = "fingerprint"
	DefaultChannelIQProbeSampleCount    = 3
	DefaultChannelUpstreamMaxRetries    = 0
	DefaultChannelMaxConcurrency        = 1000
	MaxChannelMaxConcurrency            = 10000
	MaxChannelProbePeriodMinutes        = 7 * 24 * 60
	MaxChannelIQProbePeriodMinutes      = 7 * 24 * 60
	MaxChannelIQProbeSampleCount        = 3
	MaxChannelUpstreamRetries           = 100
	MaxChannelPriceMultiplier           = 1000
	ChannelPriceMultiplierModeUSD       = "usd"
	ChannelPriceMultiplierModeCNY       = "cny"
	ChannelPriceMultiplierModeCount     = "count"
	ChannelForcePriorityScopeGroup      = "group"
	ChannelForcePriorityScopeCrossGroup = "cross_group"
)

type ChannelInfo struct {
	IsMultiKey             bool                  `json:"is_multi_key"`                        // 是否多Key模式
	MultiKeySize           int                   `json:"multi_key_size"`                      // 多Key模式下的Key数量
	MultiKeyStatusList     map[int]int           `json:"multi_key_status_list"`               // key状态列表，key index -> status
	MultiKeyDisabledReason map[int]string        `json:"multi_key_disabled_reason,omitempty"` // key禁用原因列表，key index -> reason
	MultiKeyDisabledTime   map[int]int64         `json:"multi_key_disabled_time,omitempty"`   // key禁用时间列表，key index -> time
	MultiKeyPollingIndex   int                   `json:"multi_key_polling_index"`             // 多Key模式下轮询的key索引
	MultiKeyMode           constant.MultiKeyMode `json:"multi_key_mode"`
}

type ChannelSortOptions struct {
	SortBy    string
	SortOrder string
	IDSort    bool
}

var channelSortColumns = map[string]string{
	"id":            "id",
	"name":          "name",
	"balance":       "balance",
	"response_time": "response_time",
	"test_time":     "test_time",
}

func NewChannelSortOptions(sortBy string, sortOrder string, idSort bool) ChannelSortOptions {
	normalizedSortBy := strings.ToLower(strings.TrimSpace(sortBy))
	normalizedSortOrder := strings.ToLower(strings.TrimSpace(sortOrder))
	if normalizedSortBy != "priority" {
		if _, ok := channelSortColumns[normalizedSortBy]; !ok {
			normalizedSortBy = ""
			normalizedSortOrder = ""
		} else if normalizedSortOrder != "asc" {
			normalizedSortOrder = "desc"
		}
	} else if normalizedSortOrder != "asc" {
		normalizedSortOrder = "desc"
	}

	return ChannelSortOptions{
		SortBy:    normalizedSortBy,
		SortOrder: normalizedSortOrder,
		IDSort:    idSort,
	}
}

func (options ChannelSortOptions) Apply(query *gorm.DB) *gorm.DB {
	if options.SortBy == "priority" {
		// Priority is calculated from runtime routing metrics in the controller.
		// Keep the database order deterministic until the in-memory sort runs.
		return query.Order(clause.OrderByColumn{Column: clause.Column{Name: "id"}, Desc: true})
	}
	if columnName, ok := channelSortColumns[options.SortBy]; ok {
		return query.Order(clause.OrderByColumn{
			Column: clause.Column{Name: columnName},
			Desc:   options.SortOrder != "asc",
		})
	}
	if options.IDSort {
		return query.Order(clause.OrderByColumn{
			Column: clause.Column{Name: "id"},
			Desc:   true,
		})
	}
	return query.Order(clause.OrderByColumn{Column: clause.Column{Name: "id"}, Desc: true})
}

func resolveChannelSortOptions(idSort bool, sortOptions []ChannelSortOptions) ChannelSortOptions {
	if len(sortOptions) == 0 {
		return NewChannelSortOptions("", "", idSort)
	}
	options := sortOptions[0]
	options.IDSort = options.IDSort || idSort
	return options
}

func NormalizeChannelGroupFilter(group string) string {
	group = strings.TrimSpace(group)
	if group == "" || strings.EqualFold(group, "all") || strings.EqualFold(group, "null") {
		return ""
	}
	return group
}

func ApplyChannelGroupFilter(query *gorm.DB, group string) *gorm.DB {
	group = NormalizeChannelGroupFilter(group)
	if group == "" {
		return query
	}
	id, err := strconv.Atoi(group)
	if err != nil || id <= 0 || strconv.Itoa(id) != group {
		return query.Where("FALSE")
	}
	return query.Where("channels.id IN (?)", DB.Table("channel_pricing_groups AS membership").
		Select("membership.channel_id").Joins("JOIN pricing_groups pg ON pg.id = membership.pricing_group_id").
		Where("pg.id = ? AND pg.deleted_at IS NULL", id))
}

// Value implements driver.Valuer interface
func (c ChannelInfo) Value() (driver.Value, error) {
	return common.Marshal(&c)
}

// Scan implements sql.Scanner interface
func (c *ChannelInfo) Scan(value interface{}) error {
	bytesValue, _ := value.([]byte)
	return common.Unmarshal(bytesValue, c)
}

func (channel *Channel) GetKeys() []string {
	if channel.Key == "" {
		return []string{}
	}
	if len(channel.Keys) > 0 {
		return channel.Keys
	}
	trimmed := strings.TrimSpace(channel.Key)
	// If the key starts with '[', try to parse it as a JSON array (e.g., for Vertex AI scenarios)
	if strings.HasPrefix(trimmed, "[") {
		var arr []json.RawMessage
		if err := common.Unmarshal([]byte(trimmed), &arr); err == nil {
			res := make([]string, len(arr))
			for i, v := range arr {
				res[i] = string(v)
			}
			return res
		}
	}
	// Otherwise, fall back to splitting by newline
	keys := strings.Split(strings.Trim(channel.Key, "\n"), "\n")
	return keys
}

func (channel *Channel) GetNextEnabledKey() (string, int, *types.NewAPIError) {
	// If not in multi-key mode, return the original key string directly.
	if !channel.ChannelInfo.IsMultiKey {
		return channel.Key, 0, nil
	}

	// Obtain all keys (split by \n)
	keys := channel.GetKeys()
	if len(keys) == 0 {
		// No keys available, return error, should disable the channel
		return "", 0, types.NewError(errors.New("no keys available"), types.ErrorCodeChannelNoAvailableKey)
	}

	lock := GetChannelPollingLock(channel.Id)
	lock.Lock()
	defer lock.Unlock()

	statusList := channel.ChannelInfo.MultiKeyStatusList
	// helper to get key status, default to enabled when missing
	getStatus := func(idx int) int {
		if statusList == nil {
			return common.ChannelStatusEnabled
		}
		if status, ok := statusList[idx]; ok {
			return status
		}
		return common.ChannelStatusEnabled
	}

	// Collect indexes of enabled keys
	enabledIdx := make([]int, 0, len(keys))
	for i := range keys {
		if getStatus(i) == common.ChannelStatusEnabled {
			enabledIdx = append(enabledIdx, i)
		}
	}
	// If no specific status list or none enabled, return an explicit error so caller can
	// properly handle a channel with no available keys (e.g. mark channel disabled).
	// Returning the first key here caused requests to keep using an already-disabled key.
	if len(enabledIdx) == 0 {
		return "", 0, types.NewError(errors.New("no enabled keys"), types.ErrorCodeChannelNoAvailableKey)
	}

	switch channel.ChannelInfo.MultiKeyMode {
	case constant.MultiKeyModeRandom:
		// Randomly pick one enabled key
		selectedIdx := enabledIdx[rand.Intn(len(enabledIdx))]
		return keys[selectedIdx], selectedIdx, nil
	case constant.MultiKeyModePolling:
		// Use channel-specific lock to ensure thread-safe polling

		channelInfo, err := CacheGetChannelInfo(channel.Id)
		if err != nil {
			return "", 0, types.NewError(err, types.ErrorCodeGetChannelFailed, types.ErrOptionWithSkipRetry())
		}
		defer func() {
			if common.DebugEnabled {
				logger.LogDebug(nil, "channel %d polling index: %d", channel.Id, channel.ChannelInfo.MultiKeyPollingIndex)
			}
			if !common.MemoryCacheEnabled {
				_ = channel.saveChannelPollingIndex()
			} else {
				// CacheUpdateChannel(channel)
			}
		}()
		// Start from the saved polling index and look for the next enabled key
		start := channelInfo.MultiKeyPollingIndex
		if start < 0 || start >= len(keys) {
			start = 0
		}
		for i := 0; i < len(keys); i++ {
			idx := (start + i) % len(keys)
			if getStatus(idx) == common.ChannelStatusEnabled {
				// update polling index for next call (point to the next position)
				channel.ChannelInfo.MultiKeyPollingIndex = (idx + 1) % len(keys)
				return keys[idx], idx, nil
			}
		}
		// Fallback – should not happen, but return first enabled key
		return keys[enabledIdx[0]], enabledIdx[0], nil
	default:
		// Unknown mode, default to first enabled key (or original key string)
		return keys[enabledIdx[0]], enabledIdx[0], nil
	}
}

// HasEnabledKey is a read-only availability check used by routing before a
// candidate is scored. It avoids consuming polling state or returning a
// channel that cannot provide credentials for this request.
func (channel *Channel) HasEnabledKey() bool {
	if channel == nil {
		return false
	}
	if !channel.ChannelInfo.IsMultiKey {
		return strings.TrimSpace(channel.Key) != ""
	}
	keys := channel.GetKeys()
	if len(keys) == 0 {
		return false
	}
	for index := range keys {
		status, exists := channel.ChannelInfo.MultiKeyStatusList[index]
		// MultiKeyStatusList stores only explicit disabled states. A missing
		// entry therefore has the same enabled-by-default meaning as
		// GetNextEnabledKey's status lookup.
		if !exists || status == common.ChannelStatusEnabled {
			return true
		}
	}
	return false
}

// 轮询只更新游标，不能用请求开始时的快照覆盖并发禁用的 Key。
func (channel *Channel) saveChannelPollingIndex() error {
	return DB.Transaction(func(tx *gorm.DB) error {
		var current Channel
		if err := lockForUpdate(tx).Where("id = ?", channel.Id).First(&current).Error; err != nil {
			return err
		}
		if !current.ChannelInfo.IsMultiKey {
			return nil
		}
		current.ChannelInfo.MultiKeyPollingIndex = channel.ChannelInfo.MultiKeyPollingIndex
		return tx.Model(&Channel{}).Where("id = ?", channel.Id).Update("channel_info", current.ChannelInfo).Error
	})
}

func (channel *Channel) GetModels() []string {
	if channel.Models == "" {
		return []string{}
	}
	return strings.Split(strings.Trim(channel.Models, ","), ",")
}

func (channel *Channel) GetGroups() []string {
	if channel.Group == "" {
		return []string{}
	}
	groups := make([]string, 0)
	seen := make(map[string]struct{})
	for _, rawGroup := range strings.Split(channel.Group, ",") {
		group := strings.TrimSpace(rawGroup)
		if group == "" {
			continue
		}
		if _, exists := seen[group]; exists {
			continue
		}
		seen[group] = struct{}{}
		groups = append(groups, group)
	}
	return groups
}

func (channel *Channel) NormalizeGroups() {
	if channel == nil {
		return
	}
	channel.Group = strings.Join(channel.GetGroups(), ",")
}

func (channel *Channel) GetOtherInfo() map[string]interface{} {
	var otherInfo map[string]interface{}
	if channel.OtherInfo != "" {
		err := common.Unmarshal([]byte(channel.OtherInfo), &otherInfo)
		if err != nil {
			common.SysLog(fmt.Sprintf("failed to unmarshal other info: channel_id=%d, tag=%s, name=%s, error=%v", channel.Id, channel.GetTag(), channel.Name, err))
		}
	}
	if otherInfo == nil {
		return make(map[string]interface{})
	}
	return otherInfo
}

// Keep untouched JSON values verbatim when changing individual metadata fields.
func channelMetadataForUpdate(raw string) (map[string]any, error) {
	var fields map[string]json.RawMessage
	if raw != "" {
		if err := common.UnmarshalJsonStr(raw, &fields); err != nil {
			return nil, fmt.Errorf("invalid channel other_info: %w", err)
		}
	}
	info := make(map[string]any, len(fields))
	for key, value := range fields {
		info[key] = value
	}
	return info, nil
}

// Fingerprints belong to the channel that was measured, not to its configuration.
// Ordinary configuration edits also retain the reason for the existing status.
func (channel *Channel) retainProbeMetadata(stored string, keepStatus bool) error {
	if channel.OtherInfo == stored {
		return nil
	}
	var measured map[string]any
	if common.GetJsonType(json.RawMessage(stored)) == "object" {
		var err error
		measured, err = channelMetadataForUpdate(stored)
		if err != nil {
			return err
		}
		for key := range measured {
			if !strings.HasPrefix(key, "iq_probe_") && !(keepStatus && (key == "status_reason" || key == "status_time")) {
				delete(measured, key)
			}
		}
	}
	if len(measured) == 0 && common.GetJsonType(json.RawMessage(channel.OtherInfo)) != "object" {
		return nil // Non-object legacy metadata contains no top-level observations to remove.
	}
	info, err := channelMetadataForUpdate(channel.OtherInfo)
	if err != nil {
		return err
	}
	before := len(info)
	for key := range info {
		if strings.HasPrefix(key, "iq_probe_") {
			delete(info, key)
		}
	}
	if len(info) == before && len(measured) == 0 {
		return nil
	}
	maps.Copy(info, measured)
	return channel.SetOtherInfo(info)
}

func (channel *Channel) SetOtherInfo(otherInfo map[string]interface{}) error {
	otherInfoBytes, err := common.Marshal(otherInfo)
	if err != nil {
		common.SysLog(fmt.Sprintf("failed to marshal other info: channel_id=%d, tag=%s, name=%s, error=%v", channel.Id, channel.GetTag(), channel.Name, err))
		return err
	}
	channel.OtherInfo = string(otherInfoBytes)
	return nil
}

func (channel *Channel) GetTag() string {
	if channel.Tag != nil && strings.TrimSpace(*channel.Tag) != "" {
		return *channel.Tag
	}
	return channel.notesBaseURL()
}

func (channel *Channel) notesBaseURL() string {
	if channel.BaseURL != nil && strings.TrimSpace(*channel.BaseURL) != "" {
		return strings.TrimSpace(*channel.BaseURL)
	}
	if channel.Type >= 0 && channel.Type < len(constant.ChannelBaseURLs) {
		return constant.ChannelBaseURLs[channel.Type]
	}
	return ""
}

// ResolveNotesForDisplay projects empty overrides for the admin API only.
func (channel *Channel) ResolveNotesForDisplay() {
	baseURL := channel.notesBaseURL()
	channel.TagInherited = channel.Tag == nil || strings.TrimSpace(*channel.Tag) == ""
	if channel.TagInherited {
		channel.Tag = &baseURL
	}
	channel.RemarkInherited = channel.Remark == nil || strings.TrimSpace(*channel.Remark) == ""
	if channel.RemarkInherited {
		channel.Remark = &baseURL
	}
}

func (channel *Channel) SetTag(tag string) {
	channel.Tag = &tag
}

func (channel *Channel) GetAutoBan() bool {
	if channel.AutoBan == nil {
		return false
	}
	return *channel.AutoBan == 1
}

func (channel *Channel) ShouldNotifyOnStatusChange() bool {
	return channel.NotifyOnStatusChange != nil && *channel.NotifyOnStatusChange
}

func (channel *Channel) GetProbePeriodMinutes() int {
	if channel == nil || channel.ProbePeriodMinutes <= 0 {
		return DefaultChannelProbePeriodMinutes
	}
	return channel.ProbePeriodMinutes
}

func (channel *Channel) GetIQProbePeriodMinutes() int {
	if channel == nil || channel.IQProbePeriodMinutes <= 0 {
		return DefaultChannelIQProbePeriodMinutes
	}
	return channel.IQProbePeriodMinutes
}

func (channel *Channel) ShouldIQProbe() bool {
	return channel != nil && channel.IQProbeEnabled
}

func (channel *Channel) GetIQProbeEngine() string {
	return DefaultChannelIQProbeEngine
}

func (channel *Channel) GetIQProbeSampleCount() int {
	if channel == nil || channel.IQProbeSampleCount <= 0 {
		return DefaultChannelIQProbeSampleCount
	}
	if channel.IQProbeSampleCount > MaxChannelIQProbeSampleCount {
		return MaxChannelIQProbeSampleCount
	}
	return channel.IQProbeSampleCount
}

func (channel *Channel) IQProbeDegraded() bool {
	if channel == nil {
		return false
	}
	return channel.GetOtherInfo()["iq_probe_degraded"] == true
}

func (channel *Channel) ShouldAutoProbe() bool {
	if channel == nil {
		return false
	}
	return channel.AutoProbeEnabled != nil && *channel.AutoProbeEnabled
}

func (channel *Channel) GetTestModel() string {
	if channel == nil {
		return ""
	}
	if channel.TestModel != nil {
		return strings.TrimSpace(*channel.TestModel)
	}
	return ""
}

// GetUpstreamMaxRetries returns retries after the first upstream attempt. A
// nil value uses the product default; an explicit zero means one attempt.
func (channel *Channel) GetUpstreamMaxRetries() int {
	if channel == nil || channel.UpstreamMaxRetries == nil {
		return DefaultChannelUpstreamMaxRetries
	}
	if *channel.UpstreamMaxRetries < 0 {
		return 0
	}
	return *channel.UpstreamMaxRetries
}

// GetMaxConcurrency returns the maximum number of requests that may be
// active on this channel. A missing or non-positive value uses the product
// default of 1000.
func (channel *Channel) GetMaxConcurrency() int {
	if channel == nil || channel.MaxConcurrency == nil || *channel.MaxConcurrency <= 0 {
		return DefaultChannelMaxConcurrency
	}
	return *channel.MaxConcurrency
}

func (channel *Channel) GetPriceMultiplier() float64 {
	if channel == nil || channel.PriceMultiplier <= 0 || math.IsNaN(channel.PriceMultiplier) || math.IsInf(channel.PriceMultiplier, 0) {
		return 1
	}
	return channel.PriceMultiplier
}

func (channel *Channel) GetPriceMultiplierMode() string {
	if channel == nil {
		return ChannelPriceMultiplierModeUSD
	}
	switch strings.ToLower(strings.TrimSpace(channel.PriceMultiplierMode)) {
	case ChannelPriceMultiplierModeCNY:
		return ChannelPriceMultiplierModeCNY
	case ChannelPriceMultiplierModeCount:
		return ChannelPriceMultiplierModeCount
	default:
		return ChannelPriceMultiplierModeUSD
	}
}

// EstimateCostCNY prices upstream usage before the customer group discount.
// USD and CNY modes apply the channel multiplier to their respective pricing bases.
// Count mode uses the configured per-request CNY price and ignores the multiplier.
// The returned cost is always in CNY, independent of the wallet display currency.
func (channel *Channel) EstimateCostCNY(baseUSD, baseCNY float64, requestCount int64) *float64 {
	if channel == nil {
		return nil
	}
	if channel.GetPriceMultiplierMode() == ChannelPriceMultiplierModeCount {
		if requestCount < 0 || channel.PricePerRequestCNY <= 0 || math.IsNaN(channel.PricePerRequestCNY) || math.IsInf(channel.PricePerRequestCNY, 0) {
			return nil
		}
		cost := channel.PricePerRequestCNY * float64(requestCount)
		if cost < 0 || math.IsNaN(cost) || math.IsInf(cost, 0) {
			return nil
		}
		return &cost
	}
	base := baseUSD
	if channel.GetPriceMultiplierMode() == ChannelPriceMultiplierModeCNY {
		base = baseCNY
	}
	cost := base * channel.GetPriceMultiplier()
	if cost < 0 || math.IsNaN(cost) || math.IsInf(cost, 0) {
		return nil
	}
	return &cost
}

func (channel *Channel) IsForcePriority() bool {
	return channel != nil && channel.ForcePriority != nil && *channel.ForcePriority
}

func (channel *Channel) GetForcePriorityScope() string {
	if channel == nil {
		return ChannelForcePriorityScopeGroup
	}
	if strings.EqualFold(strings.TrimSpace(channel.ForcePriorityScope), ChannelForcePriorityScopeCrossGroup) {
		return ChannelForcePriorityScopeCrossGroup
	}
	return ChannelForcePriorityScopeGroup
}

func (channel *Channel) Save() error {
	return DB.Save(channel).Error
}

func (channel *Channel) SaveWithoutKey() error {
	if channel.Id == 0 {
		return errors.New("channel ID is 0")
	}
	return DB.Omit("key").Save(channel).Error
}

func GetAllChannels(startIdx int, num int, selectAll bool, idSort bool, sortOptions ...ChannelSortOptions) ([]*Channel, error) {
	var channels []*Channel
	var err error
	order := resolveChannelSortOptions(idSort, sortOptions)
	if selectAll {
		err = order.Apply(DB).Find(&channels).Error
	} else {
		err = order.Apply(DB).Limit(num).Offset(startIdx).Omit("key").Find(&channels).Error
	}
	return channels, err
}

// Resolve the tag before filtering, counting or paginating, including for rows
// that predate URL inheritance. PostgreSQL arrays start at one; channel types at zero.
func effectiveChannelTag() clause.Expr {
	return gorm.Expr(`COALESCE(CASE WHEN tag ~ '[^[:space:]]' THEN tag END,
		NULLIF(regexp_replace(base_url, '^[[:space:]]+|[[:space:]]+$', '', 'g'), ''),
		NULLIF((string_to_array(?, chr(10)))[type + 1], ''))`, strings.Join(constant.ChannelBaseURLs, "\n"))
}

func ChannelsWithTag(query *gorm.DB, tag string) *gorm.DB {
	return query.Where("(?) = ?", effectiveChannelTag(), tag)
}

func GetChannelsByTag(tag string, idSort bool, selectAll bool, sortOptions ...ChannelSortOptions) ([]*Channel, error) {
	var channels []*Channel
	order := resolveChannelSortOptions(idSort, sortOptions)
	query := order.Apply(ChannelsWithTag(DB, tag))
	if !selectAll {
		query = query.Omit("key")
	}
	err := query.Find(&channels).Error
	return channels, err
}

func SearchChannels(keyword string, group string, model string, idSort bool, sortOptions ...ChannelSortOptions) ([]*Channel, error) {
	var channels []*Channel
	modelsCol := "`models`"

	// 如果是 PostgreSQL，使用双引号
	if common.UsingMainDatabase(common.DatabaseTypePostgreSQL) {
		modelsCol = `"models"`
	}

	baseURLCol := "`base_url`"
	// 如果是 PostgreSQL，使用双引号
	if common.UsingMainDatabase(common.DatabaseTypePostgreSQL) {
		baseURLCol = `"base_url"`
	}

	order := resolveChannelSortOptions(idSort, sortOptions)

	// 构造基础查询
	baseQuery := DB.Model(&Channel{}).Omit("key")

	// 构造WHERE子句
	whereClause := "(id = ? OR name LIKE ? OR " + commonKeyCol + " = ? OR " + baseURLCol + " LIKE ?) AND " + modelsCol + " LIKE ?"
	args := []any{common.String2Int(keyword), "%" + keyword + "%", keyword, "%" + keyword + "%", "%" + model + "%"}
	baseQuery = ApplyChannelGroupFilter(baseQuery.Where(whereClause, args...), group)

	// 执行查询
	err := order.Apply(baseQuery).Find(&channels).Error
	if err != nil {
		return nil, err
	}
	return channels, nil
}

func GetChannelById(id int, selectAll bool) (*Channel, error) {
	channel := &Channel{Id: id}
	var err error = nil
	if selectAll {
		err = DB.First(channel, "id = ?", id).Error
	} else {
		err = DB.Omit("key").First(channel, "id = ?", id).Error
	}
	if err != nil {
		return nil, err
	}
	return channel, nil
}

func BatchInsertChannels(channels []Channel) error {
	if len(channels) == 0 {
		return nil
	}
	for index := range channels {
		channels[index].NormalizeGroups()
		if err := channels[index].retainProbeMetadata("", false); err != nil {
			return err
		}
	}
	tx := DB.Begin()
	if tx.Error != nil {
		return tx.Error
	}
	defer func() {
		if r := recover(); r != nil {
			tx.Rollback()
		}
	}()

	for _, chunk := range lo.Chunk(channels, 50) {
		if err := tx.Create(&chunk).Error; err != nil {
			tx.Rollback()
			return err
		}
		for _, channel_ := range chunk {
			if err := channel_.AddAbilities(tx); err != nil {
				tx.Rollback()
				return err
			}
		}
	}
	return tx.Commit().Error
}

func BatchDeleteChannels(ids []int) error {
	if len(ids) == 0 {
		return nil
	}
	return DB.Transaction(func(tx *gorm.DB) error {
		if err := ensureChannelsCanBeDeleted(tx, ids); err != nil {
			return err
		}
		return deleteChannelRecords(tx, ids)
	})
}

func (channel *Channel) GetBaseURL() string {
	if channel.BaseURL == nil {
		return ""
	}
	url := *channel.BaseURL
	if url == "" {
		url = constant.ChannelBaseURLs[channel.Type]
	}
	return url
}

func (channel *Channel) GetModelMapping() string {
	if channel.ModelMapping == nil {
		return ""
	}
	return *channel.ModelMapping
}

func (channel *Channel) GetStatusCodeMapping() string {
	if channel.StatusCodeMapping == nil {
		return ""
	}
	return *channel.StatusCodeMapping
}

func (channel *Channel) Insert() error {
	channel.NormalizeGroups()
	if err := channel.retainProbeMetadata("", false); err != nil {
		return err
	}
	return DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(channel).Error; err != nil {
			return err
		}
		return channel.AddAbilities(tx)
	})
}

// Update persists a channel. When fields are supplied, explicitly selected
// zero values are written as well; callers without a field list retain the
// legacy full-model update behavior.
func (channel *Channel) Update(fields ...string) error {
	channel.NormalizeGroups()
	// If this is a multi-key channel, recalculate MultiKeySize based on the current key list to avoid inconsistency after editing keys
	if channel.ChannelInfo.IsMultiKey {
		var keyStr string
		if channel.Key != "" {
			keyStr = channel.Key
		} else {
			// If key is not provided, read the existing key from the database
			if existing, err := GetChannelById(channel.Id, true); err == nil {
				keyStr = existing.Key
			}
		}
		// Parse the key list (supports newline separation or JSON array)
		keys := []string{}
		if keyStr != "" {
			trimmed := strings.TrimSpace(keyStr)
			if strings.HasPrefix(trimmed, "[") {
				var arr []json.RawMessage
				if err := common.Unmarshal([]byte(trimmed), &arr); err == nil {
					keys = make([]string, len(arr))
					for i, v := range arr {
						keys[i] = string(v)
					}
				}
			}
			if len(keys) == 0 { // fallback to newline split
				keys = strings.Split(strings.Trim(keyStr, "\n"), "\n")
			}
		}
		channel.ChannelInfo.MultiKeySize = len(keys)
		// Clean up status data that exceeds the new key count to prevent index out of range
		if channel.ChannelInfo.MultiKeyStatusList != nil {
			for idx := range channel.ChannelInfo.MultiKeyStatusList {
				if idx >= channel.ChannelInfo.MultiKeySize {
					delete(channel.ChannelInfo.MultiKeyStatusList, idx)
				}
			}
		}
	}
	return DB.Transaction(func(tx *gorm.DB) error {
		if slices.Contains(fields, "other_info") || (len(fields) == 0 && channel.OtherInfo != "") {
			var current Channel
			if err := lockForUpdate(tx).Select("other_info").First(&current, channel.Id).Error; err != nil {
				return err
			}
			writesStatus := slices.Contains(fields, "status") || (len(fields) == 0 && channel.Status != 0)
			if err := channel.retainProbeMetadata(current.OtherInfo, !writesStatus); err != nil {
				return err
			}
		}
		updateQuery := tx.Model(channel)
		if len(fields) > 0 {
			updateQuery = updateQuery.Select(fields)
		}
		if err := updateQuery.Updates(channel).Error; err != nil {
			return err
		}
		if slices.Contains(fields, "group") || (len(fields) == 0 && channel.Group != "") {
			if err := channel.saveGroupMemberships(tx); err != nil {
				return err
			}
		}
		if err := tx.Model(channel).First(channel, "id = ?", channel.Id).Error; err != nil {
			return err
		}
		return channel.UpdateAbilities(tx)
	})
}

// SaveUpstreamModelSync locks only for the write. Model tests can take minutes,
// during which the administrator may edit the channel or turn off auto-sync.
func (channel *Channel) SaveUpstreamModelSync(ctx context.Context, models string, settings dto.ChannelOtherSettings) error {
	var current Channel
	err := DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := lockForUpdate(tx).First(&current, channel.Id).Error; err != nil {
			return err
		}
		if current.Status != common.ChannelStatusEnabled || current.ProbeStreamEnabled != channel.ProbeStreamEnabled ||
			current.Models != channel.Models || current.OtherSettings != channel.OtherSettings ||
			current.Type != channel.Type || current.GetBaseURL() != channel.GetBaseURL() || current.Key != channel.Key ||
			current.GetModelMapping() != channel.GetModelMapping() || lo.FromPtr(current.Setting) != lo.FromPtr(channel.Setting) ||
			lo.FromPtr(current.ParamOverride) != lo.FromPtr(channel.ParamOverride) || lo.FromPtr(current.HeaderOverride) != lo.FromPtr(channel.HeaderOverride) ||
			lo.FromPtr(current.OpenAIOrganization) != lo.FromPtr(channel.OpenAIOrganization) || current.Other != channel.Other {
			return errors.New("channel configuration changed during upstream model tests")
		}
		current.SetOtherSettings(settings)
		if current.Models == models {
			return tx.Model(&current).Update("settings", current.OtherSettings).Error
		}
		current.Models = models
		if err := tx.Select("models", "settings").Updates(&current).Error; err != nil {
			return err
		}
		return current.UpdateAbilities(tx)
	})
	if err == nil {
		*channel = current
	}
	return err
}

func (channel *Channel) UpdateResponseTime(responseTime int64) {
	if err := channel.updateResponseTime(DB, responseTime, common.GetTimestamp()); err != nil {
		common.SysLog(fmt.Sprintf("failed to update response time: channel_id=%d, error=%v", channel.Id, err))
	}
}

func (channel *Channel) updateResponseTime(tx *gorm.DB, responseTime, testedAt int64) error {
	return tx.Model(channel).Select("response_time", "test_time").Updates(Channel{
		TestTime:     testedAt,
		ResponseTime: int(responseTime),
	}).Error
}

func (channel *Channel) UpdateBalance(balance float64) {
	err := DB.Model(channel).Select("balance_updated_time", "balance").Updates(Channel{
		BalanceUpdatedTime: common.GetTimestamp(),
		Balance:            balance,
	}).Error
	if err != nil {
		common.SysLog(fmt.Sprintf("failed to update balance: channel_id=%d, error=%v", channel.Id, err))
	}
}

func (channel *Channel) Delete() error {
	if channel == nil || channel.Id <= 0 {
		return errors.New("channel id must be positive")
	}
	return DB.Transaction(func(tx *gorm.DB) error {
		ids := []int{channel.Id}
		if err := ensureChannelsCanBeDeleted(tx, ids); err != nil {
			return err
		}
		return deleteChannelRecords(tx, ids)
	})
}

// ensureChannelsCanBeDeleted prevents a raw channel deletion from leaving a
// billing-group route pointing at a missing channel. The routing editor must
// remove the channel from its route first, preserving a valid saved config.
func ensureChannelsCanBeDeleted(db *gorm.DB, ids []int) error {
	if db == nil || len(ids) == 0 {
		return nil
	}
	var routeChannel BillingGroupChannel
	if err := db.Select("channel_id").Where("channel_id IN ?", ids).First(&routeChannel).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil
		}
		return err
	}
	return fmt.Errorf("channel %d is referenced by billing-group routing; remove it from the routing configuration before deleting", routeChannel.ChannelId)
}

// deleteChannelRecords removes a channel and all records owned by it. Routing
// references are intentionally not deleted here; callers must reject those
// channels first so a saved billing-group route cannot be silently changed.
func deleteChannelRecords(tx *gorm.DB, ids []int) error {
	for _, chunk := range lo.Chunk(ids, 200) {
		for _, owned := range []any{&ChannelCostEntry{}, &ChannelIQTestRun{}, &ChannelProbeHistory{}, &ChannelProbeState{}, &ChannelPricingGroup{}, &Ability{}} {
			if err := tx.Where("channel_id IN ?", chunk).Delete(owned).Error; err != nil {
				return err
			}
		}
		if err := tx.Where("id IN ?", chunk).Delete(&Channel{}).Error; err != nil {
			return err
		}
	}
	return nil
}

var channelStatusLock sync.Mutex

// channelPollingLocks stores locks for each channel.id to ensure thread-safe polling
var channelPollingLocks sync.Map

// GetChannelPollingLock returns or creates a mutex for the given channel ID
func GetChannelPollingLock(channelId int) *sync.Mutex {
	if lock, exists := channelPollingLocks.Load(channelId); exists {
		return lock.(*sync.Mutex)
	}
	// Create new lock for this channel
	newLock := &sync.Mutex{}
	actual, _ := channelPollingLocks.LoadOrStore(channelId, newLock)
	return actual.(*sync.Mutex)
}

// CleanupChannelPollingLocks removes locks for channels that no longer exist
// This is optional and can be called periodically to prevent memory leaks
func CleanupChannelPollingLocks() {
	var activeChannelIds []int
	DB.Model(&Channel{}).Pluck("id", &activeChannelIds)

	activeChannelSet := make(map[int]bool)
	for _, id := range activeChannelIds {
		activeChannelSet[id] = true
	}

	channelPollingLocks.Range(func(key, value interface{}) bool {
		channelId := key.(int)
		if !activeChannelSet[channelId] {
			channelPollingLocks.Delete(channelId)
		}
		return true
	})
}

func handlerMultiKeyUpdate(channel *Channel, usingKey string, status int, reason string) {
	keys := channel.GetKeys()
	if len(keys) == 0 {
		channel.Status = status
	} else {
		keyIndex := -1
		for i, key := range keys {
			if key == usingKey {
				keyIndex = i
				break
			}
		}
		if keyIndex < 0 {
			if usingKey != "" {
				common.SysLog(fmt.Sprintf("failed to update multi-key status: channel_id=%d, using key not found", channel.Id))
				return
			}
			if status == common.ChannelStatusEnabled && !hasEnabledMultiKey(keys, channel.ChannelInfo.MultiKeyStatusList) {
				return
			}
			channel.Status = status
			info := channel.GetOtherInfo()
			info["status_reason"] = reason
			info["status_time"] = common.GetTimestamp()
			channel.SetOtherInfo(info)
			return
		}
		if channel.ChannelInfo.MultiKeyStatusList == nil {
			channel.ChannelInfo.MultiKeyStatusList = make(map[int]int)
		}
		if status == common.ChannelStatusEnabled {
			delete(channel.ChannelInfo.MultiKeyStatusList, keyIndex)
			delete(channel.ChannelInfo.MultiKeyDisabledReason, keyIndex)
			delete(channel.ChannelInfo.MultiKeyDisabledTime, keyIndex)
		} else {
			channel.ChannelInfo.MultiKeyStatusList[keyIndex] = status
			if channel.ChannelInfo.MultiKeyDisabledReason == nil {
				channel.ChannelInfo.MultiKeyDisabledReason = make(map[int]string)
			}
			if channel.ChannelInfo.MultiKeyDisabledTime == nil {
				channel.ChannelInfo.MultiKeyDisabledTime = make(map[int]int64)
			}
			channel.ChannelInfo.MultiKeyDisabledReason[keyIndex] = reason
			channel.ChannelInfo.MultiKeyDisabledTime[keyIndex] = common.GetTimestamp()
		}
		channel.ReconcileMultiKeyAvailability(status == common.ChannelStatusEnabled)
	}
}

// ReconcileMultiKeyAvailability keeps the channel status aligned with its key
// availability. Explicit key enable operations may recover an auto-disabled
// channel, while a manually disabled channel always remains disabled.
func (channel *Channel) ReconcileMultiKeyAvailability(allowAutoRecovery bool) {
	if channel == nil || !channel.ChannelInfo.IsMultiKey {
		return
	}
	if hasEnabledMultiKey(channel.GetKeys(), channel.ChannelInfo.MultiKeyStatusList) {
		if allowAutoRecovery && channel.Status == common.ChannelStatusAutoDisabled {
			channel.Status = common.ChannelStatusEnabled
			info := channel.GetOtherInfo()
			delete(info, "status_reason")
			delete(info, "status_time")
			channel.SetOtherInfo(info)
		}
		return
	}
	if channel.Status == common.ChannelStatusManuallyDisabled {
		return
	}
	if channel.Status != common.ChannelStatusAutoDisabled {
		info := channel.GetOtherInfo()
		info["status_reason"] = "All keys are disabled"
		info["status_time"] = common.GetTimestamp()
		channel.SetOtherInfo(info)
	}
	channel.Status = common.ChannelStatusAutoDisabled
}

func hasEnabledMultiKey(keys []string, statusList map[int]int) bool {
	for i := range keys {
		if statusList == nil {
			return true
		}
		status, ok := statusList[i]
		if !ok || status == common.ChannelStatusEnabled {
			return true
		}
	}
	return false
}

func UpdateChannelStatus(channelId int, usingKey string, status int, reason string) bool {
	if channelId <= 0 {
		return false
	}

	channelStatusLock.Lock()
	defer channelStatusLock.Unlock()
	pollingLock := GetChannelPollingLock(channelId)
	pollingLock.Lock()

	var updatedChannel *Channel
	statusChanged := false
	changed := false
	err := DB.Transaction(func(tx *gorm.DB) error {
		var channel Channel
		if err := lockForUpdate(tx).Where("id = ?", channelId).First(&channel).Error; err != nil {
			return err
		}
		beforeStatus := channel.Status
		beforeOtherInfo := channel.OtherInfo
		beforeChannelInfo, err := common.Marshal(channel.ChannelInfo)
		if err != nil {
			return err
		}
		if channel.ChannelInfo.IsMultiKey {
			handlerMultiKeyUpdate(&channel, usingKey, status, reason)
		} else {
			if channel.Status == status {
				updatedChannel = &channel
				return nil
			}
			info := channel.GetOtherInfo()
			info["status_reason"] = reason
			info["status_time"] = common.GetTimestamp()
			channel.SetOtherInfo(info)
			channel.Status = status
		}

		afterChannelInfo, err := common.Marshal(channel.ChannelInfo)
		if err != nil {
			return err
		}
		statusChanged = beforeStatus != channel.Status
		changed = statusChanged || beforeOtherInfo != channel.OtherInfo || string(beforeChannelInfo) != string(afterChannelInfo)
		updatedChannel = &channel
		if !changed {
			return nil
		}
		if err := tx.Model(&Channel{}).Where("id = ?", channelId).Updates(map[string]any{
			"status":       channel.Status,
			"other_info":   channel.OtherInfo,
			"channel_info": channel.ChannelInfo,
		}).Error; err != nil {
			return err
		}
		if statusChanged {
			return tx.Model(&Ability{}).Where("channel_id = ?", channelId).
				Update("enabled", channel.Status == common.ChannelStatusEnabled).Error
		}
		return nil
	})
	pollingLock.Unlock()
	if err != nil {
		common.SysLog(fmt.Sprintf("failed to update channel status: channel_id=%d, status=%d, error=%v", channelId, status, err))
		return false
	}
	if !changed || updatedChannel == nil || !common.MemoryCacheEnabled {
		return changed
	}
	SyncChannelCacheEntry(updatedChannel)
	return changed
}

func EnableChannelByTag(tag string) error {
	err := ChannelsWithTag(DB.Model(&Channel{}), tag).Update("status", common.ChannelStatusEnabled).Error
	if err != nil {
		return err
	}
	err = UpdateAbilityStatusByTag(tag, true)
	return err
}

func DisableChannelByTag(tag string) error {
	err := ChannelsWithTag(DB.Model(&Channel{}), tag).Update("status", common.ChannelStatusManuallyDisabled).Error
	if err != nil {
		return err
	}
	err = UpdateAbilityStatusByTag(tag, false)
	return err
}

func EditChannelByTag(tag string, newTag *string, modelMapping *string, models *string, group *string, paramOverride *string, headerOverride *string) error {
	updateData := Channel{}
	shouldReCreateAbilities := false
	// 如果 newTag 不为空且不等于 tag，则更新 tag
	if newTag != nil && *newTag != tag {
		updateData.Tag = newTag
	}
	if modelMapping != nil {
		updateData.ModelMapping = modelMapping
	}
	if models != nil && *models != "" {
		shouldReCreateAbilities = true
		updateData.Models = *models
	}
	if group != nil && *group != "" {
		shouldReCreateAbilities = true
		updateData.Group = *group
		updateData.NormalizeGroups()
	}
	if paramOverride != nil {
		updateData.ParamOverride = paramOverride
	}
	if headerOverride != nil {
		updateData.HeaderOverride = headerOverride
	}

	return DB.Transaction(func(tx *gorm.DB) error {
		var channelIds []int
		if err := ChannelsWithTag(tx.Model(&Channel{}), tag).Pluck("id", &channelIds).Error; err != nil {
			return err
		}
		if len(channelIds) == 0 {
			return nil
		}
		if err := tx.Model(&Channel{}).Where("id IN ?", channelIds).Updates(updateData).Error; err != nil {
			return err
		}
		if updateData.Group != "" {
			for _, id := range channelIds {
				member := Channel{Id: id, Group: updateData.Group}
				if err := member.saveGroupMemberships(tx); err != nil {
					return err
				}
			}
		}
		if shouldReCreateAbilities {
			var channels []*Channel
			if err := tx.Where("id IN ?", channelIds).Find(&channels).Error; err != nil {
				return err
			}
			for _, channel := range channels {
				if err := channel.UpdateAbilities(tx); err != nil {
					return fmt.Errorf("update abilities for channel %d: %w", channel.Id, err)
				}
			}
			return nil
		}

		if newTag == nil {
			return nil
		}
		return tx.Model(&Ability{}).Where("channel_id IN ?", channelIds).Update("tag", *newTag).Error
	})
}

func UpdateChannelUsedQuota(id int, quota int) {
	if common.BatchUpdateEnabled {
		addNewRecord(BatchUpdateTypeChannelUsedQuota, id, quota)
		return
	}
	updateChannelUsedQuota(id, quota)
}

func updateChannelUsedQuota(id int, quota int) {
	err := DB.Model(&Channel{}).Where("id = ?", id).Update("used_quota", gorm.Expr("used_quota + ?", quota)).Error
	if err != nil {
		common.SysLog(fmt.Sprintf("failed to update channel used quota: channel_id=%d, delta_quota=%d, error=%v", id, quota, err))
	}
}

func DeleteChannelByStatus(status int64) (int64, error) {
	return deleteChannelsByStatuses([]int64{status})
}

func DeleteDisabledChannel() (int64, error) {
	return deleteChannelsByStatuses([]int64{common.ChannelStatusAutoDisabled, common.ChannelStatusManuallyDisabled})
}

func deleteChannelsByStatuses(statuses []int64) (int64, error) {
	var deleted int64
	err := DB.Transaction(func(tx *gorm.DB) error {
		var ids []int
		if err := tx.Model(&Channel{}).Where("status IN ?", statuses).Pluck("id", &ids).Error; err != nil {
			return err
		}
		if len(ids) == 0 {
			return nil
		}
		if err := ensureChannelsCanBeDeleted(tx, ids); err != nil {
			return err
		}
		if err := deleteChannelRecords(tx, ids); err != nil {
			return err
		}
		deleted = int64(len(ids))
		return nil
	})
	return deleted, err
}

func GetPaginatedTags(offset int, limit int) ([]*string, error) {
	return GetPaginatedChannelTags(DB.Model(&Channel{}), offset, limit)
}

func GetPaginatedChannelTags(query *gorm.DB, offset int, limit int) ([]*string, error) {
	var tags []*string
	err := distinctChannelTags(query).
		Order("tag").
		Offset(offset).
		Limit(limit).
		Find(&tags).Error
	return tags, err
}

func SearchTags(keyword string, group string, model string, idSort bool) ([]*string, error) {
	var tags []*string
	modelsCol := "`models`"

	// 如果是 PostgreSQL，使用双引号
	if common.UsingMainDatabase(common.DatabaseTypePostgreSQL) {
		modelsCol = `"models"`
	}

	baseURLCol := "`base_url`"
	// 如果是 PostgreSQL，使用双引号
	if common.UsingMainDatabase(common.DatabaseTypePostgreSQL) {
		baseURLCol = `"base_url"`
	}

	// 构造基础查询
	baseQuery := DB.Model(&Channel{}).Omit("key")

	// 构造WHERE子句
	whereClause := "(id = ? OR name LIKE ? OR " + commonKeyCol + " = ? OR " + baseURLCol + " LIKE ?) AND " + modelsCol + " LIKE ?"
	args := []any{common.String2Int(keyword), "%" + keyword + "%", keyword, "%" + keyword + "%", "%" + model + "%"}
	baseQuery = ApplyChannelGroupFilter(baseQuery.Where(whereClause, args...), group)

	err := distinctChannelTags(baseQuery).Order("tag").Find(&tags).Error

	if err != nil {
		return nil, err
	}

	return tags, nil
}

func (channel *Channel) ValidateSettings() error {
	channelParams := &dto.ChannelSettings{}
	if channel.Setting != nil && *channel.Setting != "" {
		err := common.Unmarshal([]byte(*channel.Setting), channelParams)
		if err != nil {
			return err
		}
	}
	channelOtherSettings := &dto.ChannelOtherSettings{}
	if channel.OtherSettings != "" {
		err := common.UnmarshalJsonStr(channel.OtherSettings, channelOtherSettings)
		if err != nil {
			return err
		}
	}
	if channel.Type == constant.ChannelTypeAdvancedCustom {
		if channelOtherSettings.AdvancedCustom == nil {
			return fmt.Errorf("advanced_custom is required")
		}
	}
	if channelOtherSettings.AdvancedCustom != nil {
		if err := channelOtherSettings.AdvancedCustom.Validate(); err != nil {
			return err
		}
		if channelOtherSettings.UpstreamModelUpdateCheckEnabled {
			if _, ok := channelOtherSettings.AdvancedCustom.ModelListRoute(); !ok {
				return fmt.Errorf("advanced_custom requires a /v1/models route when upstream model update checks are enabled")
			}
		}
	}
	return nil
}

func (channel *Channel) GetSetting() dto.ChannelSettings {
	setting := dto.ChannelSettings{}
	if channel.Setting != nil && *channel.Setting != "" {
		err := common.Unmarshal([]byte(*channel.Setting), &setting)
		if err != nil {
			common.SysLog(fmt.Sprintf("failed to unmarshal setting: channel_id=%d, error=%v", channel.Id, err))
			channel.Setting = nil // 清空设置以避免后续错误
			_ = channel.Save()    // 保存修改
		}
	}
	return setting
}

func (channel *Channel) SetSetting(setting dto.ChannelSettings) {
	settingBytes, err := common.Marshal(setting)
	if err != nil {
		common.SysLog(fmt.Sprintf("failed to marshal setting: channel_id=%d, error=%v", channel.Id, err))
		return
	}
	channel.Setting = common.GetPointer[string](string(settingBytes))
}

func (channel *Channel) GetOtherSettings() dto.ChannelOtherSettings {
	setting := dto.ChannelOtherSettings{}
	if channel.OtherSettings != "" {
		err := common.UnmarshalJsonStr(channel.OtherSettings, &setting)
		if err != nil {
			common.SysLog(fmt.Sprintf("failed to unmarshal setting: channel_id=%d, error=%v", channel.Id, err))
			channel.OtherSettings = "{}" // 清空设置以避免后续错误
			_ = channel.Save()           // 保存修改
		}
	}
	return setting
}

func (channel *Channel) SetOtherSettings(setting dto.ChannelOtherSettings) {
	settingBytes, err := common.Marshal(setting)
	if err != nil {
		common.SysLog(fmt.Sprintf("failed to marshal setting: channel_id=%d, error=%v", channel.Id, err))
		return
	}
	channel.OtherSettings = string(settingBytes)
}

func (channel *Channel) GetParamOverride() map[string]interface{} {
	paramOverride := make(map[string]interface{})
	if channel.ParamOverride != nil && *channel.ParamOverride != "" {
		err := common.Unmarshal([]byte(*channel.ParamOverride), &paramOverride)
		if err != nil {
			common.SysLog(fmt.Sprintf("failed to unmarshal param override: channel_id=%d, error=%v", channel.Id, err))
		}
	}
	return paramOverride
}

func (channel *Channel) GetHeaderOverride() map[string]interface{} {
	headerOverride := make(map[string]interface{})
	if channel.HeaderOverride != nil && *channel.HeaderOverride != "" {
		err := common.Unmarshal([]byte(*channel.HeaderOverride), &headerOverride)
		if err != nil {
			common.SysLog(fmt.Sprintf("failed to unmarshal header override: channel_id=%d, error=%v", channel.Id, err))
		}
	}
	return headerOverride
}

func GetChannelsByIds(ids []int) ([]*Channel, error) {
	var channels []*Channel
	err := DB.Where("id in (?)", ids).Find(&channels).Error
	return channels, err
}

func BatchSetChannelTag(ids []int, tag *string) error {
	if len(ids) == 0 {
		return nil
	}
	return DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Model(&Channel{}).Where("id IN ?", ids).Update("tag", tag).Error; err != nil {
			return err
		}
		return tx.Model(&Ability{}).Where("channel_id IN ?", ids).Update("tag", tag).Error
	})
}

// CountAllChannels returns total channels in DB
func CountAllChannels() (int64, error) {
	var total int64
	err := DB.Model(&Channel{}).Count(&total).Error
	return total, err
}

// CountAllTags returns number of non-empty distinct tags
func CountAllTags() (int64, error) {
	return CountChannelTags(DB.Model(&Channel{}))
}

func CountChannelTags(query *gorm.DB) (int64, error) {
	var total int64
	err := distinctChannelTags(query).Count(&total).Error
	return total, err
}

func distinctChannelTags(query *gorm.DB) *gorm.DB {
	resolved := query.Select("? AS tag", effectiveChannelTag())
	return DB.Table("(?) AS resolved_channels", resolved).Where("tag IS NOT NULL").Distinct("tag")
}

// Get channels of specified type with pagination
func GetChannelsByType(startIdx int, num int, idSort bool, channelType int) ([]*Channel, error) {
	var channels []*Channel
	order := "id desc"
	err := DB.Where("type = ?", channelType).Order(order).Limit(num).Offset(startIdx).Omit("key").Find(&channels).Error
	return channels, err
}

// Count channels of specific type
func CountChannelsByType(channelType int) (int64, error) {
	var count int64
	err := DB.Model(&Channel{}).Where("type = ?", channelType).Count(&count).Error
	return count, err
}

// Return map[type]count for all channels
func CountChannelsGroupByType() (map[int64]int64, error) {
	type result struct {
		Type  int64 `gorm:"column:type"`
		Count int64 `gorm:"column:count"`
	}
	var results []result
	err := DB.Model(&Channel{}).Select("type, count(*) as count").Group("type").Find(&results).Error
	if err != nil {
		return nil, err
	}
	counts := make(map[int64]int64)
	for _, r := range results {
		counts[r.Type] = r.Count
	}
	return counts, nil
}
