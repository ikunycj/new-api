package controller

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/setting"
	"github.com/QuantumNous/new-api/setting/console_setting"
	"github.com/QuantumNous/new-api/setting/model_setting"
	"github.com/QuantumNous/new-api/setting/operation_setting"
	"github.com/QuantumNous/new-api/setting/ratio_setting"
	"github.com/QuantumNous/new-api/setting/system_setting"

	"github.com/gin-gonic/gin"
)

var completionRatioMetaOptionKeys = []string{
	"ModelPrice",
	"ModelRatio",
	"CompletionRatio",
	"CacheRatio",
	"CreateCacheRatio",
	"ImageRatio",
	"AudioRatio",
	"AudioCompletionRatio",
}

func isPaymentComplianceOptionKey(key string) bool {
	return strings.HasPrefix(key, "payment_setting.compliance_")
}

func collectModelNamesFromOptionValue(raw string, modelNames map[string]struct{}) {
	if strings.TrimSpace(raw) == "" {
		return
	}

	var parsed map[string]any
	if err := common.UnmarshalJsonStr(raw, &parsed); err != nil {
		return
	}

	for modelName := range parsed {
		modelNames[modelName] = struct{}{}
	}
}

func buildCompletionRatioMetaValue(optionValues map[string]string) string {
	modelNames := make(map[string]struct{})
	for _, key := range completionRatioMetaOptionKeys {
		collectModelNamesFromOptionValue(optionValues[key], modelNames)
	}

	meta := make(map[string]ratio_setting.CompletionRatioInfo, len(modelNames))
	for modelName := range modelNames {
		meta[modelName] = ratio_setting.GetCompletionRatioInfo(modelName)
	}

	jsonBytes, err := common.Marshal(meta)
	if err != nil {
		return "{}"
	}
	return string(jsonBytes)
}

func GetOptions(c *gin.Context) {
	var options []*model.Option
	optionValues := make(map[string]string)
	common.OptionMapRWMutex.Lock()
	for k, v := range common.OptionMap {
		if model.IsModelLeaderboardOption(k) {
			continue
		}
		value := common.Interface2String(v)
		isSensitiveKey := strings.HasSuffix(k, "Token") ||
			strings.HasSuffix(k, "Secret") ||
			strings.HasSuffix(k, "Key") ||
			strings.HasSuffix(k, "secret") ||
			strings.HasSuffix(k, "api_key")
		if isSensitiveKey {
			continue
		}
		options = append(options, &model.Option{
			Key:   k,
			Value: value,
		})
		for _, optionKey := range completionRatioMetaOptionKeys {
			if optionKey == k {
				optionValues[k] = value
				break
			}
		}
	}
	options = append(options,
		&model.Option{Key: "TurnstileSiteConfigured", Value: strconv.FormatBool(strings.TrimSpace(common.TurnstileSiteKey) != "")},
		&model.Option{Key: "TurnstileSecretConfigured", Value: strconv.FormatBool(strings.TrimSpace(common.TurnstileSecretKey) != "")},
	)
	common.OptionMapRWMutex.Unlock()
	options = append(options, &model.Option{
		Key:   "CompletionRatioMeta",
		Value: buildCompletionRatioMetaValue(optionValues),
	})
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "",
		"data":    options,
	})
}

type OptionUpdateRequest struct {
	Key   string `json:"key"`
	Value any    `json:"value"`
}

func GetPricingGroupConfiguration(c *gin.Context) {
	catalog, err := model.LoadPricingGroupCatalog()
	if err != nil {
		common.ApiError(c, err)
		return
	}
	common.ApiSuccess(c, catalog)
}

func GetPricingGroupAvailableModels(c *gin.Context) {
	models, err := model.GetPricingGroupModels(ratio_setting.GetPricingGroupOrder())
	if err != nil {
		common.ApiError(c, err)
		return
	}
	common.ApiSuccess(c, models)
}

func GetPricingGroupModelAllowlistCandidates(c *gin.Context) {
	group := c.Query("group")
	if group == "" || !ratio_setting.ContainsGroupRatio(group) {
		common.ApiErrorMsg(c, "定价分组不存在")
		return
	}
	models, err := model.GetPricingGroupModelAllowlistCandidates(group)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	common.ApiSuccess(c, models)
}

func finishPricingGroupWrite(c *gin.Context, catalog *model.PricingGroupCatalog, err error) {
	if err != nil {
		common.ApiError(c, err)
		return
	}
	recordManageAudit(c, "option.update", map[string]any{"key": "pricing_groups", "method": c.Request.Method, "path": c.Request.URL.Path})
	common.ApiSuccess(c, catalog)
}

func SavePricingGroup(c *gin.Context) {
	var entry model.PricingGroupEntry
	if err := common.DecodeJson(c.Request.Body, &entry); err != nil {
		common.ApiErrorMsg(c, "定价分组参数无效")
		return
	}
	if c.Request.Method == http.MethodPut {
		id, err := strconv.Atoi(c.Param("id"))
		if err != nil || id <= 0 || (entry.ID != 0 && entry.ID != id) {
			common.ApiErrorMsg(c, "定价分组 ID 无效")
			return
		}
		entry.ID = id
	} else if entry.ID != 0 {
		common.ApiErrorMsg(c, "新建分组不能指定 ID")
		return
	}
	if entry.Monitor != nil {
		entry.Monitor.CreatedBy = c.GetInt("id")
	}
	catalog, err := model.SavePricingGroup(entry)
	finishPricingGroupWrite(c, catalog, err)
}

func DeletePricingGroup(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil || id <= 0 {
		common.ApiErrorMsg(c, "定价分组 ID 无效")
		return
	}
	catalog, err := model.DeletePricingGroup(id)
	finishPricingGroupWrite(c, catalog, err)
}

func ReorderPricingGroups(c *gin.Context) {
	var order struct {
		IDs []int `json:"ids"`
	}
	if err := common.DecodeJson(c.Request.Body, &order); err != nil {
		common.ApiErrorMsg(c, "定价分组顺序无效")
		return
	}
	catalog, err := model.ReorderPricingGroups(order.IDs)
	finishPricingGroupWrite(c, catalog, err)
}

func SavePricingGroupTag(c *gin.Context) {
	var tag ratio_setting.PricingGroupTag
	if err := common.DecodeJson(c.Request.Body, &tag); err != nil {
		common.ApiErrorMsg(c, "分组标签参数无效")
		return
	}
	if c.Request.Method == http.MethodPut {
		id, err := strconv.Atoi(c.Param("tagId"))
		if err != nil || id <= 0 || (tag.ID != 0 && tag.ID != id) {
			common.ApiErrorMsg(c, "分组标签 ID 无效")
			return
		}
		tag.ID = id
	} else if tag.ID != 0 {
		common.ApiErrorMsg(c, "新建分组标签不能指定 ID")
		return
	}
	catalog, err := model.SavePricingGroupTag(tag)
	finishPricingGroupWrite(c, catalog, err)
}

func DeletePricingGroupTag(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("tagId"))
	if err != nil || id <= 0 {
		common.ApiErrorMsg(c, "分组标签 ID 无效")
		return
	}
	catalog, err := model.DeletePricingGroupTag(id)
	finishPricingGroupWrite(c, catalog, err)
}

func SavePricingGroupStrategy(c *gin.Context) {
	var strategy ratio_setting.PricingGroupRoutingStrategy
	if err := common.DecodeJson(c.Request.Body, &strategy); err != nil {
		common.ApiErrorMsg(c, "路由策略参数无效")
		return
	}
	catalog, err := model.SavePricingGroupStrategy(c.Param("strategyId"), strategy)
	finishPricingGroupWrite(c, catalog, err)
}

func DeletePricingGroupStrategy(c *gin.Context) {
	catalog, err := model.DeletePricingGroupStrategy(c.Param("strategyId"))
	finishPricingGroupWrite(c, catalog, err)
}

func UpdateOption(c *gin.Context) {
	var option OptionUpdateRequest
	err := common.DecodeJson(c.Request.Body, &option)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"success": false,
			"message": "无效的参数",
		})
		return
	}
	if option.Key == common.DefaultAPITokenGroupOptionKey {
		groups, ok := option.Value.(string)
		if !ok {
			common.ApiErrorMsg(c, "默认 API 分组必须是字符串")
			return
		}
		if err := applyDefaultAPITokenGroups(&model.Token{}, defaultUserGroup, groups); err != nil {
			common.ApiError(c, err)
			return
		}
	}
	switch option.Value.(type) {
	case bool:
		option.Value = common.Interface2String(option.Value.(bool))
	case float64:
		option.Value = common.Interface2String(option.Value.(float64))
	case int:
		option.Value = common.Interface2String(option.Value.(int))
	default:
		option.Value = fmt.Sprintf("%v", option.Value)
	}
	if isPaymentComplianceOptionKey(option.Key) {
		common.ApiErrorMsg(c, "合规确认字段不允许通过通用设置接口修改")
		return
	}
	if model.IsPricingGroupOptionKey(option.Key) {
		common.ApiErrorMsg(c, "定价分组配置必须统一保存")
		return
	}
	switch option.Key {
	case "GitHubOAuthEnabled":
		if option.Value == "true" && common.GitHubClientId == "" {
			c.JSON(http.StatusOK, gin.H{
				"success": false,
				"message": "无法启用 GitHub OAuth，请先填入 GitHub Client Id 以及 GitHub Client Secret！",
			})
			return
		}
	case "discord.enabled":
		if option.Value == "true" && system_setting.GetDiscordSettings().ClientId == "" {
			c.JSON(http.StatusOK, gin.H{
				"success": false,
				"message": "无法启用 Discord OAuth，请先填入 Discord Client Id 以及 Discord Client Secret！",
			})
			return
		}
	case "oidc.enabled":
		if option.Value == "true" && system_setting.GetOIDCSettings().ClientId == "" {
			c.JSON(http.StatusOK, gin.H{
				"success": false,
				"message": "无法启用 OIDC 登录，请先填入 OIDC Client Id 以及 OIDC Client Secret！",
			})
			return
		}
	case "LinuxDOOAuthEnabled":
		if option.Value == "true" && common.LinuxDOClientId == "" {
			c.JSON(http.StatusOK, gin.H{
				"success": false,
				"message": "无法启用 LinuxDO OAuth，请先填入 LinuxDO Client Id 以及 LinuxDO Client Secret！",
			})
			return
		}
	case "EmailDomainRestrictionEnabled":
		if option.Value == "true" && len(common.EmailDomainWhitelist) == 0 {
			c.JSON(http.StatusOK, gin.H{
				"success": false,
				"message": "无法启用邮箱域名限制，请先填入限制的邮箱域名！",
			})
			return
		}
	case "WeChatAuthEnabled":
		if option.Value == "true" && common.WeChatServerAddress == "" {
			c.JSON(http.StatusOK, gin.H{
				"success": false,
				"message": "无法启用微信登录，请先填入微信登录相关配置信息！",
			})
			return
		}
	case "TurnstileCheckEnabled", "TrialQuotaClaimEnabled":
		common.OptionMapRWMutex.RLock()
		configured := strings.TrimSpace(common.TurnstileSiteKey) != "" && strings.TrimSpace(common.TurnstileSecretKey) != ""
		common.OptionMapRWMutex.RUnlock()
		if option.Value == "true" && !configured {
			c.JSON(http.StatusOK, gin.H{
				"success": false,
				"message": "无法启用 Turnstile 校验，请先填入 Turnstile 校验相关配置信息！",
			})

			return
		}
	case "TelegramOAuthEnabled":
		if option.Value == "true" && common.TelegramBotToken == "" {
			c.JSON(http.StatusOK, gin.H{
				"success": false,
				"message": "无法启用 Telegram OAuth，请先填入 Telegram Bot Token！",
			})
			return
		}
	case "theme.frontend":
		if option.Value != "default" {
			c.JSON(http.StatusOK, gin.H{
				"success": false,
				"message": "Classic 前端已移除，主题只能设置为 default",
			})
			return
		}
	case "gemini.safety_settings":
		err = model_setting.ValidateGeminiSafetySettings(option.Value.(string))
		if err != nil {
			c.JSON(http.StatusOK, gin.H{
				"success": false,
				"message": err.Error(),
			})
			return
		}
	case "claude.default_max_tokens":
		err = model_setting.ValidateClaudeDefaultMaxTokens(option.Value.(string))
		if err != nil {
			c.JSON(http.StatusOK, gin.H{
				"success": false,
				"message": err.Error(),
			})
			return
		}
	case operation_setting.ToolPriceOptionKey:
		err = operation_setting.ValidateToolPricesJSON(option.Value.(string))
		if err != nil {
			c.JSON(http.StatusOK, gin.H{
				"success": false,
				"message": err.Error(),
			})
			return
		}
	case "ImageRatio":
		err = ratio_setting.UpdateImageRatioByJSONString(option.Value.(string))
		if err != nil {
			c.JSON(http.StatusOK, gin.H{
				"success": false,
				"message": "图片倍率设置失败: " + err.Error(),
			})
			return
		}
	case "AudioRatio":
		err = ratio_setting.UpdateAudioRatioByJSONString(option.Value.(string))
		if err != nil {
			c.JSON(http.StatusOK, gin.H{
				"success": false,
				"message": "音频倍率设置失败: " + err.Error(),
			})
			return
		}
	case "AudioCompletionRatio":
		err = ratio_setting.UpdateAudioCompletionRatioByJSONString(option.Value.(string))
		if err != nil {
			c.JSON(http.StatusOK, gin.H{
				"success": false,
				"message": "音频补全倍率设置失败: " + err.Error(),
			})
			return
		}
	case "CreateCacheRatio":
		err = ratio_setting.UpdateCreateCacheRatioByJSONString(option.Value.(string))
		if err != nil {
			c.JSON(http.StatusOK, gin.H{
				"success": false,
				"message": "缓存创建倍率设置失败: " + err.Error(),
			})
			return
		}
	case "ModelRequestRateLimitGroup":
		err = setting.CheckModelRequestRateLimitGroup(option.Value.(string))
		if err != nil {
			c.JSON(http.StatusOK, gin.H{
				"success": false,
				"message": err.Error(),
			})
			return
		}
	case "AutomaticDisableStatusCodes":
		_, err = operation_setting.ParseHTTPStatusCodeRanges(option.Value.(string))
		if err != nil {
			c.JSON(http.StatusOK, gin.H{
				"success": false,
				"message": err.Error(),
			})
			return
		}
	case "AutomaticRetryStatusCodes":
		_, err = operation_setting.ParseHTTPStatusCodeRanges(option.Value.(string))
		if err != nil {
			c.JSON(http.StatusOK, gin.H{
				"success": false,
				"message": err.Error(),
			})
			return
		}
	case "console_setting.api_info":
		err = console_setting.ValidateConsoleSettings(option.Value.(string), "ApiInfo")
		if err != nil {
			c.JSON(http.StatusOK, gin.H{
				"success": false,
				"message": err.Error(),
			})
			return
		}
	case "console_setting.announcements":
		err = console_setting.ValidateConsoleSettings(option.Value.(string), "Announcements")
		if err != nil {
			c.JSON(http.StatusOK, gin.H{
				"success": false,
				"message": err.Error(),
			})
			return
		}
	case "console_setting.uptime_kuma_groups":
		err = console_setting.ValidateConsoleSettings(option.Value.(string), "UptimeKumaGroups")
		if err != nil {
			c.JSON(http.StatusOK, gin.H{
				"success": false,
				"message": err.Error(),
			})
			return
		}
	}
	err = model.UpdateOption(option.Key, option.Value.(string))
	if err != nil {
		common.ApiError(c, err)
		return
	}
	// 出于安全考虑只记录被修改的配置项名称，不记录配置值（可能含密钥等敏感信息）。
	recordManageAudit(c, "option.update", map[string]interface{}{
		"key": option.Key,
	})
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "",
	})
}
