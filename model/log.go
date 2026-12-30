package model

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/logger"
	"github.com/QuantumNous/new-api/relaykit/types"
	"github.com/QuantumNous/new-api/setting/ratio_setting"
	"github.com/shopspring/decimal"

	"github.com/gin-gonic/gin"

	"gorm.io/gorm"
)

func applyExplicitLogTextFilter(tx *gorm.DB, column string, value string) (*gorm.DB, error) {
	if value == "" {
		return tx, nil
	}
	if strings.Contains(value, "%") {
		condition, pattern, err := buildLogLikeCondition(column, value)
		if err != nil {
			return nil, err
		}
		return tx.Where(condition, pattern), nil
	}
	return tx.Where(column+" = ?", value), nil
}

func buildLogLikeCondition(column string, value string) (string, string, error) {

	pattern, err := sanitizeLikePattern(value)
	if err != nil {
		return "", "", err
	}
	return column + " LIKE ? ESCAPE '!'", pattern, nil
}

func getLogSearchUserIDs(tx *gorm.DB, keyword string) ([]int, error) {
	pattern := "%" + escapeLikeLiteral(strings.TrimSpace(keyword)) + "%"

	var userIDs []int
	// Keep the snapshot connection but discard the calling log query's clauses.
	query := mainForUsageRead(tx).Session(&gorm.Session{NewDB: true}).Unscoped().Model(&User{}).
		Where("(username ILIKE ? ESCAPE '!' OR display_name ILIKE ? ESCAPE '!' OR email ILIKE ? ESCAPE '!' OR remark ILIKE ? ESCAPE '!')", pattern, pattern, pattern, pattern).
		Select("id")
	if userID, err := strconv.Atoi(strings.TrimSpace(keyword)); err == nil {
		query = query.Or("id = ?", userID)
	}
	err := query.Pluck("id", &userIDs).Error
	return userIDs, err
}

func escapeLikeLiteral(input string) string {
	input = strings.ReplaceAll(input, "!", "!!")
	input = strings.ReplaceAll(input, "%", "!%")
	return strings.ReplaceAll(input, "_", "!_")
}

func buildLogContainsCondition(column string, value string) (string, string) {
	return column + " ILIKE ? ESCAPE '!'", "%" + escapeLikeLiteral(value) + "%"
}

func applyLogKeywordFilter(tx *gorm.DB, keyword string) (*gorm.DB, error) {
	return applyLogKeywordFilterForAudience(tx, keyword, false)
}

func applyLogKeywordFilterForAudience(tx *gorm.DB, keyword string, public bool) (*gorm.DB, error) {
	keyword = strings.TrimSpace(keyword)
	if keyword == "" {
		return tx, nil
	}

	searchValue := keyword
	columns := []string{
		"logs.model_name",
		"logs.token_name",
		"logs.username",
		"logs." + commonGroupCol,
		"logs.request_id",
	}
	if !public {
		columns = append(columns, "logs.upstream_request_id")
	}
	conditions := make([]string, 0, len(columns)+2)
	args := make([]interface{}, 0, len(columns)+2)
	for _, column := range columns {
		condition, pattern := buildLogContainsCondition(column, searchValue)
		conditions = append(conditions, condition)
		args = append(args, pattern)
	}

	if channelID, err := strconv.Atoi(keyword); err == nil && !public {
		conditions = append(conditions, "logs.channel_id = ?")
		args = append(args, channelID)
	}

	userIDs, err := getLogSearchUserIDs(tx, keyword)
	if err != nil {
		return nil, err
	}
	if len(userIDs) > 0 {
		conditions = append(conditions, "logs.user_id IN ?")
		args = append(args, userIDs)
	}

	return tx.Where("("+strings.Join(conditions, " OR ")+")", args...), nil
}

type Log struct {
	costPrice           ChannelCostPrice
	EventID             string           `json:"-" gorm:"index:idx_logs_event_id,unique,where:event_id <> ''"`
	Origin              UsageOrigin      `json:"-" gorm:"not null;default:'customer'"`
	NodeName            string           `json:"-" gorm:"not null;default:''"`
	TTFTMS              *float64         `json:"-" gorm:"column:ttft_ms"`
	GroupRatio          decimal.Decimal  `json:"-" gorm:"type:numeric"`
	CostQuota           *decimal.Decimal `json:"-" gorm:"type:numeric;check:cost_quota >= 0"`
	CostBackfilled      bool             `json:"-" gorm:"not null;default:false"`
	PriceError          string           `json:"-" gorm:"not null;default:''"`
	RequestPath         string           `json:"-" gorm:"not null;default:''"`
	UpstreamPath        string           `json:"-" gorm:"not null;default:''"`
	TaskID              string           `json:"-" gorm:"not null;default:''"`
	IngestXID           int64            `json:"-" gorm:"column:ingest_xid;type:bigint;not null;default:txid_current();index;->"`
	Id                  int              `json:"id" gorm:"index:idx_created_at_id,priority:2;index:idx_user_id_id,priority:2"`
	UserId              int              `json:"user_id" gorm:"index;index:idx_user_id_id,priority:1"`
	CreatedAt           int64            `json:"created_at" gorm:"bigint;index:idx_created_at_id,priority:1;index:idx_created_at_type"`
	Type                int              `json:"type" gorm:"index:idx_created_at_type"`
	Content             string           `json:"content"`
	Username            string           `json:"username" gorm:"index;index:index_username_model_name,priority:2;default:''"`
	TokenName           string           `json:"token_name" gorm:"index;default:''"`
	ModelName           string           `json:"model_name" gorm:"index;index:index_username_model_name,priority:1;default:''"`
	Quota               int              `json:"quota" gorm:"not null;default:0;check:quota >= 0"`
	PromptTokens        int              `json:"prompt_tokens" gorm:"default:0"`
	CompletionTokens    int              `json:"completion_tokens" gorm:"default:0"`
	InputTokensTotal    int              `json:"input_tokens_total" gorm:"default:0"`
	CacheReadTokens     int              `json:"cache_read_tokens" gorm:"default:0"`
	CacheWriteTokens    int              `json:"cache_write_tokens" gorm:"default:0"`
	CacheStatsAvailable bool             `json:"cache_stats_available"`
	UseTime             int              `json:"use_time" gorm:"default:0"`
	IsStream            bool             `json:"is_stream"`
	ChannelId           int              `json:"channel" gorm:"index"`
	ChannelName         string           `json:"channel_name" gorm:"->"`
	TokenId             int              `json:"token_id" gorm:"default:0;index"`
	Group               string           `json:"group" gorm:"index"`
	PricingGroupID      *int             `json:"pricing_group_id,omitempty"`
	Ip                  string           `json:"ip" gorm:"index;default:''"` // 请求来源 IP，用于审计和滥用检测
	RequestId           string           `json:"request_id,omitempty" gorm:"type:varchar(64);index:idx_logs_request_id;default:''"`
	UpstreamRequestId   string           `json:"upstream_request_id,omitempty" gorm:"type:text;index:idx_logs_upstream_request_id;default:''"`
	Other               string           `json:"other"`
	Email               string           `json:"email" gorm:"-"`
	Remark              string           `json:"remark" gorm:"-"`
}

// don't use iota, avoid change log type value
const (
	LogTypeUnknown = 0
	LogTypeTopup   = 1
	LogTypeConsume = 2
	LogTypeManage  = 3
	LogTypeSystem  = 4
	LogTypeError   = 5
	LogTypeRefund  = 6
	LogTypeLogin   = 7
)

func ensureLogRequestId(log *Log) {
	if log != nil && log.PricingGroupID == nil {
		if id := ratio_setting.PricingGroupID(log.Group); id > 0 {
			log.PricingGroupID = &id
		}
	}
	if log != nil && log.RequestId == "" {
		log.RequestId = common.NewRequestId()
	}
}

func createLog(log *Log) error {
	ensureLogRequestId(log)
	return LOG_DB.Create(log).Error
}

func assignDisplayLogIds(logs []*Log, startIdx int) {
	for i := range logs {
		logs[i].Id = startIdx + i + 1
	}
}

func formatUserLogs(logs []*Log, startIdx int) {
	for i, original := range logs {
		view := *original
		view.ChannelId = common.PublicChannelID
		view.ChannelName = common.PublicChannelName
		view.UpstreamRequestId = ""
		other := map[string]interface{}{}
		if original.Other != "" {
			if err := common.UnmarshalJsonStr(original.Other, &other); err != nil {
				common.SysError(fmt.Sprintf("cannot project log metadata for request %s: %v", original.RequestId, err))
				other = nil
			}
		}
		// Public accounting fields are selected explicitly: adding an internal
		// diagnostic field must not automatically expose it to log owners.
		publicOther := make(map[string]interface{})
		for _, key := range publicLogOtherFields {
			if value, ok := other[key]; ok {
				publicOther[key] = value
			}
		}
		if original.Type == LogTypeError || (original.Type == LogTypeRefund && original.ChannelId > 0) {
			// Match recorded error fields before projecting the public view; do
			// not infer missing status or codes from historical log prose.
			statusCode, _ := other["status_code"].(float64)
			errorCode := common.Interface2String(other["error_code"])
			errorType, _ := other["error_type"].(string)
			fields, _ := common.PublicChannelErrorFields(int(statusCode), errorCode, errorType, original.Content)
			view.Content = fields.Message
			publicOther["error_code"] = fields.Code
			if _, ok := other["reason"]; ok {
				reason, _ := other["reason"].(string)
				reasonFields, _ := common.PublicChannelErrorFields(int(statusCode), errorCode, errorType, reason)
				publicOther["reason"] = reasonFields.Message
			}
		}
		view.Other = common.MapToJsonStr(publicOther)
		logs[i] = &view
	}
	assignDisplayLogIds(logs, startIdx)
}

var publicLogOtherFields = []string{
	"model_ratio", "group_ratio", "completion_ratio", "cache_tokens", "cache_ratio", "model_price",
	"user_group_ratio", "billing_usd_to_cny_rate", "frt", "reasoning_effort", "request_path",
	"ws", "audio", "audio_input", "audio_output", "text_input", "text_output", "audio_ratio", "audio_completion_ratio",
	"cache_creation_tokens", "cache_creation_ratio", "cache_creation_tokens_5m", "cache_creation_ratio_5m",
	"cache_creation_tokens_1h", "cache_creation_ratio_1h", "cache_creation_tokens_12h", "cache_creation_ratio_12h",
	"billing_source", "subscription_id", "subscription_pre_consumed", "subscription_post_delta",
	"subscription_plan_id", "subscription_plan_title", "subscription_total", "subscription_used", "subscription_remain",
	"subscription_consumed", "wallet_quota_deducted", "billing_mode", "billing_unit", "expr_b64", "matched_tier",
	"fixed_price", "image_count", "image", "image_ratio", "image_output", "web_search", "web_search_call_count", "web_search_price",
	"file_search", "file_search_call_count", "file_search_price", "audio_input_seperate_price", "audio_input_token_count",
	"audio_input_price", "image_generation_call", "image_generation_call_price", "is_task", "task_id",
	"pre_consumed_quota", "actual_quota", "login_method", "user_agent", "op",
}

func GetLogByTokenId(tokenId int) (logs []*Log, err error) {
	order := "id desc"
	err = LOG_DB.Model(&Log{}).Where("token_id = ?", tokenId).Order(order).Limit(common.MaxRecentItems).Find(&logs).Error
	if err != nil {
		return nil, err
	}
	formatUserLogs(logs, 0)
	return logs, err
}

func RecordLog(userId int, logType int, content string) {
	if logType == LogTypeConsume && !common.LogConsumeEnabled {
		return
	}
	username, _ := GetUsernameById(userId, false)
	log := &Log{
		UserId:    userId,
		Username:  username,
		CreatedAt: common.GetTimestamp(),
		Type:      logType,
		Content:   content,
	}
	err := createLog(log)
	if err != nil {
		common.SysLog("failed to record log: " + err.Error())
	}
}

// RecordLogWithAdminInfo 记录操作日志，并将管理员相关信息存入 Other.admin_info，
func RecordLogWithAdminInfo(userId int, logType int, content string, adminInfo map[string]interface{}) {
	if logType == LogTypeConsume && !common.LogConsumeEnabled {
		return
	}
	username, _ := GetUsernameById(userId, false)
	log := &Log{
		UserId:    userId,
		Username:  username,
		CreatedAt: common.GetTimestamp(),
		Type:      logType,
		Content:   content,
	}
	if len(adminInfo) > 0 {
		other := map[string]interface{}{
			"admin_info": adminInfo,
		}
		log.Other = common.MapToJsonStr(other)
	}
	if err := createLog(log); err != nil {
		common.SysLog("failed to record log: " + err.Error())
	}
}

// buildOpField 构建语言无关的操作描述（写入 Other.op）。
// 前端依据 action(稳定操作标识) + params(结构化参数) 在渲染期用 i18n 本地化展示，
// 因此不在数据库中存储自然语言句子。
func buildOpField(action string, params map[string]interface{}) map[string]interface{} {
	op := map[string]interface{}{
		"action": action,
	}
	if len(params) > 0 {
		op["params"] = params
	}
	return op
}

// RecordLoginLog 记录用户登录成功的审计日志（type=LogTypeLogin）。
// username 由调用方传入（登录流程已持有用户对象），避免额外的数据库查询。
// content 为英文兜底文本，供导出等非本地化消费者使用；action+params 供前端本地化渲染。
// extra 可携带 login_method、user_agent 等附加信息（普通用户可见）。
func RecordLoginLog(userId int, username string, content string, ip string, action string, params map[string]interface{}, extra map[string]interface{}) {
	other := map[string]interface{}{}
	for k, v := range extra {
		other[k] = v
	}
	other["op"] = buildOpField(action, params)
	log := &Log{
		UserId:    userId,
		Username:  username,
		CreatedAt: common.GetTimestamp(),
		Type:      LogTypeLogin,
		Content:   content,
		Ip:        ip,
		Other:     common.MapToJsonStr(other),
	}
	if err := createLog(log); err != nil {
		common.SysLog("failed to record login log: " + err.Error())
	}
}

// RecordOperationAuditLog 记录管理/高危操作审计日志（type=LogTypeManage）。
// logUserId 为日志归属者，管理审计日志应归属实际操作者；目标资源/用户放入
// action params。username 内部按 logUserId 查询。content 为英文兜底文本，供导出等非本地化消费者使用。
// action+params 写入 Other.op，供前端本地化渲染（普通用户可见，不含敏感信息）。
// adminInfo 存放操作者身份（写入 Other.admin_info，普通用户查询时剥离）；
// auditInfo 存放路由/方法/结果等中间件兜底信息（写入 Other.audit_info，普通用户查询时剥离）。
func RecordOperationAuditLog(logUserId int, content string, ip string, action string, params map[string]interface{}, adminInfo map[string]interface{}, auditInfo map[string]interface{}) {
	username, _ := GetUsernameById(logUserId, false)
	other := map[string]interface{}{
		"op": buildOpField(action, params),
	}
	if len(adminInfo) > 0 {
		other["admin_info"] = adminInfo
	}
	if len(auditInfo) > 0 {
		other["audit_info"] = auditInfo
	}
	log := &Log{
		UserId:    logUserId,
		Username:  username,
		CreatedAt: common.GetTimestamp(),
		Type:      LogTypeManage,
		Content:   content,
		Ip:        ip,
		Other:     common.MapToJsonStr(other),
	}
	if err := createLog(log); err != nil {
		common.SysLog("failed to record operation audit log: " + err.Error())
	}
}

func RecordTopupLog(userId int, content string, callerIp string, paymentMethod string, callbackPaymentMethod string) {
	username, _ := GetUsernameById(userId, false)
	adminInfo := map[string]interface{}{
		"server_ip":               common.GetIp(),
		"node_name":               common.NodeName,
		"caller_ip":               callerIp,
		"payment_method":          paymentMethod,
		"callback_payment_method": callbackPaymentMethod,
		"version":                 common.Version,
	}
	other := map[string]interface{}{
		"admin_info": adminInfo,
	}
	log := &Log{
		UserId:    userId,
		Username:  username,
		CreatedAt: common.GetTimestamp(),
		Type:      LogTypeTopup,
		Content:   content,
		Ip:        callerIp,
		Other:     common.MapToJsonStr(other),
	}
	err := createLog(log)
	if err != nil {
		common.SysLog("failed to record topup log: " + err.Error())
	}
}

func RecordErrorLog(c *gin.Context, userId int, channelId int, modelName string, tokenName string, content string, tokenId int, useTimeSeconds int,
	isStream bool, group string, other map[string]interface{}) {
	logger.LogInfo(c, fmt.Sprintf("record error log: userId=%d, channelId=%d, modelName=%s, tokenName=%s, content=%s", userId, channelId, modelName, tokenName, common.LocalLogPreview(content)))
	username := c.GetString("username")
	requestId := c.GetString(common.RequestIdKey)
	upstreamRequestId := c.GetString(common.UpstreamRequestIdKey)
	log := &Log{
		UserId:            userId,
		Username:          username,
		CreatedAt:         common.GetTimestamp(),
		Type:              LogTypeError,
		Content:           content,
		PromptTokens:      0,
		CompletionTokens:  0,
		TokenName:         tokenName,
		ModelName:         modelName,
		Quota:             0,
		ChannelId:         channelId,
		TokenId:           tokenId,
		UseTime:           useTimeSeconds,
		IsStream:          isStream,
		Group:             group,
		Ip:                c.ClientIP(),
		RequestId:         requestId,
		UpstreamRequestId: upstreamRequestId,
		UpstreamPath:      c.GetString(common.UpstreamPathKey),
	}
	err := recordUsage(log, UsageCustomer, common.NodeName, other)
	if err != nil {
		logger.LogError(c, "failed to record log: "+err.Error())
	}
}

type RecordConsumeLogParams struct {
	Origin              UsageOrigin
	EventID             string
	ChannelId           int                    `json:"channel_id"`
	PromptTokens        int                    `json:"prompt_tokens"`
	CompletionTokens    int                    `json:"completion_tokens"`
	InputTokensTotal    int                    `json:"input_tokens_total"`
	CacheReadTokens     int                    `json:"cache_read_tokens"`
	CacheWriteTokens    int                    `json:"cache_write_tokens"`
	CacheStatsAvailable bool                   `json:"cache_stats_available"`
	ModelName           string                 `json:"model_name"`
	TokenName           string                 `json:"token_name"`
	Quota               int                    `json:"quota"`
	Content             string                 `json:"content"`
	TokenId             int                    `json:"token_id"`
	UseTimeSeconds      int                    `json:"use_time_seconds"`
	IsStream            bool                   `json:"is_stream"`
	Group               string                 `json:"group"`
	Other               map[string]interface{} `json:"other"`
}

func RecordConsumeLog(c *gin.Context, userId int, params RecordConsumeLogParams) {
	if c != nil {
		UpdateUserLastUsedIP(userId, c.ClientIP())
	}
	if !common.LogConsumeEnabled {
		markUsageCaptureDisabled()
		return
	}
	logger.LogInfo(c, fmt.Sprintf("record consume log: userId=%d, params=%s", userId, common.GetJsonString(params)))
	username := c.GetString("username")
	requestId := c.GetString(common.RequestIdKey)
	upstreamRequestId := c.GetString(common.UpstreamRequestIdKey)
	createdAt := common.GetTimestamp()
	log := &Log{
		EventID:             params.EventID,
		UserId:              userId,
		Username:            username,
		CreatedAt:           createdAt,
		Type:                LogTypeConsume,
		Content:             params.Content,
		PromptTokens:        params.PromptTokens,
		CompletionTokens:    params.CompletionTokens,
		InputTokensTotal:    params.InputTokensTotal,
		CacheReadTokens:     params.CacheReadTokens,
		CacheWriteTokens:    params.CacheWriteTokens,
		CacheStatsAvailable: params.CacheStatsAvailable,
		TokenName:           params.TokenName,
		ModelName:           params.ModelName,
		Quota:               params.Quota,
		ChannelId:           params.ChannelId,
		TokenId:             params.TokenId,
		UseTime:             params.UseTimeSeconds,
		IsStream:            params.IsStream,
		Group:               params.Group,
		Ip:                  c.ClientIP(),
		RequestId:           requestId,
		UpstreamRequestId:   upstreamRequestId,
		UpstreamPath:        c.GetString(common.UpstreamPathKey),
	}
	log.costPrice, _ = common.GetContextKeyType[ChannelCostPrice](c, constant.ContextKeyChannelCostPrice)
	err := recordUsage(log, params.Origin, common.NodeName, params.Other)
	if err != nil {
		logger.LogError(c, "failed to record log: "+err.Error())
	}
}

type RecordTaskBillingLogParams struct {
	CostPrice ChannelCostPrice
	EventID   string
	UserId    int
	LogType   int
	Content   string
	ChannelId int
	ModelName string
	Quota     int
	TokenId   int
	Group     string
	Other     map[string]interface{}
	NodeName  string // 任务发起节点；为空时回退当前节点
}

func RecordTaskBillingLog(params RecordTaskBillingLogParams) {
	if params.LogType == LogTypeConsume && !common.LogConsumeEnabled {
		markUsageCaptureDisabled()
		return
	}
	username, _ := GetUsernameById(params.UserId, false)
	tokenName := ""
	if params.TokenId > 0 {
		if token, err := GetTokenById(params.TokenId); err == nil {
			tokenName = token.Name
		}
	}
	createdAt := common.GetTimestamp()
	log := &Log{
		costPrice: params.CostPrice,
		EventID:   params.EventID,
		UserId:    params.UserId,
		Username:  username,
		CreatedAt: createdAt,
		Type:      params.LogType,
		Content:   params.Content,
		TokenName: tokenName,
		ModelName: params.ModelName,
		Quota:     params.Quota,
		ChannelId: params.ChannelId,
		TokenId:   params.TokenId,
		Group:     params.Group,
	}
	err := recordUsage(log, UsageCustomer, params.NodeName, params.Other)
	if err != nil {
		common.SysLog("failed to record task billing log: " + err.Error())
	}
}

func GetAllLogs(logType int, startTimestamp int64, endTimestamp int64, modelName string, keyword string, tokenName string, startIdx int, num int, channel int, group string, requestId string, upstreamRequestId string) (logs []*Log, total int64, err error) {
	var tx *gorm.DB
	if logType == LogTypeUnknown {
		tx = LOG_DB
	} else {
		tx = LOG_DB.Where("logs.type = ?", logType)
	}

	if tx, err = applyExplicitLogTextFilter(tx, "logs.model_name", modelName); err != nil {
		return nil, 0, err
	}
	if tx, err = applyLogKeywordFilter(tx, keyword); err != nil {
		return nil, 0, err
	}
	if tokenName != "" {
		tx = tx.Where("logs.token_name = ?", tokenName)
	}
	if requestId != "" {
		tx = tx.Where("logs.request_id = ?", requestId)
	}
	if upstreamRequestId != "" {
		tx = tx.Where("logs.upstream_request_id = ?", upstreamRequestId)
	}
	if startTimestamp != 0 {
		tx = tx.Where("logs.created_at >= ?", startTimestamp)
	}
	if endTimestamp != 0 {
		tx = tx.Where("logs.created_at <= ?", endTimestamp)
	}
	if channel != 0 {
		tx = tx.Where("logs.channel_id = ?", channel)
	}
	if group != "" {
		tx = tx.Where("logs."+commonGroupCol+" = ?", group)
	}
	err = tx.Model(&Log{}).Count(&total).Error
	if err != nil {
		return nil, 0, err
	}
	order := "logs.created_at desc, logs.id desc"
	err = tx.Order(order).Limit(num).Offset(startIdx).Find(&logs).Error
	if err != nil {
		return nil, 0, err
	}
	if err = populateLogUserDetails(logs); err != nil {
		return logs, total, err
	}

	channelIds := types.NewSet[int]()
	for _, log := range logs {
		if log.ChannelId != 0 {
			channelIds.Add(log.ChannelId)
		}
	}

	if channelIds.Len() > 0 {
		var channels []struct {
			Id   int    `gorm:"column:id"`
			Name string `gorm:"column:name"`
		}
		if common.MemoryCacheEnabled {
			// Cache get channel
			for _, channelId := range channelIds.Items() {
				if cacheChannel, err := CacheGetChannel(channelId); err == nil {
					channels = append(channels, struct {
						Id   int    `gorm:"column:id"`
						Name string `gorm:"column:name"`
					}{
						Id:   channelId,
						Name: cacheChannel.Name,
					})
				}
			}
		} else {
			// Bulk query channels from DB
			if err = DB.Table("channels").Select("id, name").Where("id IN ?", channelIds.Items()).Find(&channels).Error; err != nil {
				return logs, total, err
			}
		}
		channelMap := make(map[int]string, len(channels))
		for _, channel := range channels {
			channelMap[channel.Id] = channel.Name
		}
		for i := range logs {
			logs[i].ChannelName = channelMap[logs[i].ChannelId]
		}
	}

	return logs, total, err
}

const logSearchCountLimit = 10000

func GetUserLogs(userId int, logType int, startTimestamp int64, endTimestamp int64, modelName string, keyword string, tokenName string, startIdx int, num int, group string, requestId string, upstreamRequestId string) (logs []*Log, total int64, err error) {
	if upstreamRequestId != "" {
		return nil, 0, errors.New("不支持按上游请求 ID 查询")
	}
	var tx *gorm.DB
	if logType == LogTypeUnknown {
		tx = LOG_DB.Where("logs.user_id = ?", userId)
	} else {
		tx = LOG_DB.Where("logs.user_id = ? and logs.type = ?", userId, logType)
	}

	if tx, err = applyExplicitLogTextFilter(tx, "logs.model_name", modelName); err != nil {
		return nil, 0, err
	}
	if tx, err = applyLogKeywordFilterForAudience(tx, keyword, true); err != nil {
		return nil, 0, err
	}
	if tokenName != "" {
		tx = tx.Where("logs.token_name = ?", tokenName)
	}
	if requestId != "" {
		tx = tx.Where("logs.request_id = ?", requestId)
	}
	if startTimestamp != 0 {
		tx = tx.Where("logs.created_at >= ?", startTimestamp)
	}
	if endTimestamp != 0 {
		tx = tx.Where("logs.created_at <= ?", endTimestamp)
	}
	if group != "" {
		tx = tx.Where("logs."+commonGroupCol+" = ?", group)
	}
	err = tx.Model(&Log{}).Limit(logSearchCountLimit).Count(&total).Error
	if err != nil {
		common.SysError("failed to count user logs: " + err.Error())
		return nil, 0, errors.New("查询日志失败")
	}
	order := "logs.id desc"
	err = tx.Order(order).Limit(num).Offset(startIdx).Find(&logs).Error
	if err != nil {
		common.SysError("failed to search user logs: " + err.Error())
		return nil, 0, errors.New("查询日志失败")
	}

	formatUserLogs(logs, startIdx)
	return logs, total, err
}

type Stat struct {
	Coverage              LogAnalyticsCoverage `json:"coverage" gorm:"-"`
	Quota                 int                  `json:"quota"`
	Rpm                   int                  `json:"rpm"`
	Tpm                   int                  `json:"tpm"`
	CacheInputTokens      int64                `json:"cache_input_tokens"`
	CacheReadTokens       int64                `json:"cache_read_tokens"`
	CacheWriteTokens      int64                `json:"cache_write_tokens"`
	CacheHitRequests      int64                `json:"cache_hit_requests"`
	CacheEligibleRequests int64                `json:"cache_eligible_requests"`
	CacheHitRate          float64              `json:"cache_hit_rate"`
}

type LogStatFilters struct {
	UserID                              int
	StartTimestamp, EndTimestamp        int64
	ModelName, Keyword, TokenName       string
	Channel                             int
	Group, RequestID, UpstreamRequestID string
}

// Settlements and violation fees change the amount consumed without a new call.
const logRequestCondition = "logs.event_id NOT LIKE '" + TaskSettlementEventPrefix + "%' AND logs.event_id NOT LIKE '" + violationFeeEventPrefix + "%'"

type LogRates struct {
	RPM int `json:"rpm" gorm:"column:rpm"`
	TPM int `json:"tpm" gorm:"column:tpm"`
}

func recentLogRates(consumption *gorm.DB) (LogRates, error) {
	var rates LogRates
	now := time.Now().Unix()
	err := consumption.Where("created_at >= ? AND created_at < ?", now-59, now+1).
		Where(logRequestCondition).
		Select("COUNT(*) AS rpm, COALESCE(SUM(prompt_tokens), 0) + COALESCE(SUM(completion_tokens), 0) AS tpm").
		Scan(&rates).Error
	return rates, err
}

func GetUserLogRates(ctx context.Context, userID int) (LogRates, error) {
	return recentLogRates(LOG_DB.WithContext(ctx).Table("logs").Where("type = ? AND user_id = ?", LogTypeConsume, userID))
}

// Consumption cards use the selected range for charges and cache samples.
// RPM and TPM always describe the latest 60 seconds with the same dimensions.
func SumUsedQuota(ctx context.Context, filters LogStatFilters) (Stat, error) {
	var stat Stat
	if filters.UserID != 0 && (filters.Channel != 0 || filters.UpstreamRequestID != "") {
		return stat, errors.New("不支持按内部渠道或上游请求 ID 查询")
	}
	err := consoleReadSnapshot(ctx, LOG_DB, func(tx *gorm.DB) error {
		base, err := applyExplicitLogTextFilter(tx.Table("logs").Where("type = ?", LogTypeConsume), "model_name", filters.ModelName)
		if err != nil {
			return err
		}
		base, err = applyLogKeywordFilterForAudience(base, filters.Keyword, filters.UserID != 0)
		if err != nil {
			return err
		}
		if filters.UserID != 0 {
			base = base.Where("user_id = ?", filters.UserID)
		}
		if filters.TokenName != "" {
			base = base.Where("token_name = ?", filters.TokenName)
		}
		if filters.Channel != 0 {
			base = base.Where("channel_id = ?", filters.Channel)
		}
		if filters.Group != "" {
			base = base.Where(commonGroupCol+" = ?", filters.Group)
		}
		if filters.RequestID != "" {
			base = base.Where("request_id = ?", filters.RequestID)
		}
		if filters.UpstreamRequestID != "" {
			base = base.Where("upstream_request_id = ?", filters.UpstreamRequestID)
		}

		stat.Coverage, err = readLogCoverage(tx, filters.StartTimestamp, filters.EndTimestamp, filters.Channel)
		if err != nil {
			return err
		}
		selected := base.Session(&gorm.Session{})
		if filters.StartTimestamp != 0 {
			selected = selected.Where("created_at >= ?", filters.StartTimestamp)
		}
		if filters.EndTimestamp != 0 {
			selected = selected.Where("created_at <= ?", filters.EndTimestamp)
		}
		if err := selected.Select(`COALESCE(SUM(quota), 0) AS quota,
			COALESCE(SUM(input_tokens_total) FILTER (WHERE cache_stats_available), 0) AS cache_input_tokens,
			COALESCE(SUM(cache_read_tokens) FILTER (WHERE cache_stats_available), 0) AS cache_read_tokens,
			COALESCE(SUM(cache_write_tokens) FILTER (WHERE cache_stats_available), 0) AS cache_write_tokens,
			COUNT(*) FILTER (WHERE cache_stats_available AND cache_read_tokens > 0) AS cache_hit_requests,
			COUNT(*) FILTER (WHERE cache_stats_available) AS cache_eligible_requests`).Scan(&stat).Error; err != nil {
			common.SysError("failed to query log stat: " + err.Error())
			return errors.New("查询统计数据失败")
		}
		if stat.CacheInputTokens > 0 {
			stat.CacheHitRate = float64(stat.CacheReadTokens) / float64(stat.CacheInputTokens) * 100
		}
		rates, err := recentLogRates(base)
		if err != nil {
			common.SysError("failed to query rpm/tpm stat: " + err.Error())
			return errors.New("查询统计数据失败")
		}
		stat.Rpm, stat.Tpm = rates.RPM, rates.TPM
		return nil
	})
	return stat, err
}

func SumUsedToken(logType int, startTimestamp int64, endTimestamp int64, modelName string, username string, tokenName string) (token int) {
	tx := LOG_DB.Table("logs").Select("COALESCE(sum(prompt_tokens), 0) + COALESCE(sum(completion_tokens), 0)")
	if username != "" {
		tx = tx.Where("username = ?", username)
	}
	if tokenName != "" {
		tx = tx.Where("token_name = ?", tokenName)
	}
	if startTimestamp != 0 {
		tx = tx.Where("created_at >= ?", startTimestamp)
	}
	if endTimestamp != 0 {
		tx = tx.Where("created_at <= ?", endTimestamp)
	}
	if modelName != "" {
		tx = tx.Where("model_name = ?", modelName)
	}
	tx.Where("type = ?", LogTypeConsume).Scan(&token)
	return token
}

func CountOldLog(ctx context.Context, targetTimestamp int64) (int64, error) {
	var total int64
	if err := LOG_DB.WithContext(ctx).Model(&Log{}).Where("created_at < ?", targetTimestamp).Count(&total).Error; err != nil {
		return 0, err
	}
	return total, nil
}

func DeleteOldLogBatch(ctx context.Context, targetTimestamp int64, limit int) (int64, error) {
	if limit <= 0 {
		limit = 100
	}
	if nil != ctx.Err() {
		return 0, ctx.Err()
	}

	return deletePublishedLogBatch(ctx, targetTimestamp, limit)
}
