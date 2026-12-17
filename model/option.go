package model

import (
	"errors"
	"math"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/setting"
	"github.com/QuantumNous/new-api/setting/billing_setting"
	"github.com/QuantumNous/new-api/setting/config"
	"github.com/QuantumNous/new-api/setting/console_setting"
	"github.com/QuantumNous/new-api/setting/operation_setting"
	"github.com/QuantumNous/new-api/setting/performance_setting"
	"github.com/QuantumNous/new-api/setting/ratio_setting"
	"github.com/QuantumNous/new-api/setting/system_setting"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type Option struct {
	Key   string `json:"key" gorm:"primaryKey"`
	Value string `json:"value"`
}

var errRetiredOption = errors.New("option has been retired")
var errPricingGroupOptionRequiresAtomicUpdate = errors.New("pricing group options must be updated together")
var pricingGroupConfigurationUpdateMutex sync.Mutex
var siteThemeCustomization = system_setting.DefaultSiteThemeCustomization()

const newUserQuotaIPWindowOptionKey = "NewUserQuotaIPWindowMinutes"

// Guarded by common.OptionMapRWMutex.
var newUserQuotaIPWindowMinutes int64

type preparedOptionUpdate struct {
	usdExchangeRate             float64
	fingerprintAliases          fingerprintModelAliasGroups
	siteTheme                   system_setting.SiteThemeCustomization
	newUserQuotaIPWindowMinutes int64
}

func GetSiteThemeCustomization() system_setting.SiteThemeCustomization {
	common.OptionMapRWMutex.RLock()
	defer common.OptionMapRWMutex.RUnlock()
	theme := siteThemeCustomization
	if theme.CustomColors != nil {
		colors := *theme.CustomColors
		theme.CustomColors = &colors
	}
	return theme
}

const (
	pricingGroupDisplayNameOptionKey    = "PricingGroupDisplayName"
	pricingGroupRemarkOptionKey         = "PricingGroupRemark"
	pricingGroupModelAllowlistOptionKey = "PricingGroupModelAllowlist"
)

var pricingGroupOptionKeys = []string{
	"PricingGroupLogoType",
	"GroupRatio",
	"PricingGroupEnabled",
	pricingGroupDisplayNameOptionKey,
	pricingGroupRemarkOptionKey,
	"PricingGroupOrder",
	"PricingGroupRetryPolicy",
	"PricingGroupRoutingStrategy",
	pricingGroupModelAllowlistOptionKey,
}

func isPricingGroupOptionKey(key string) bool {
	for _, pricingGroupKey := range pricingGroupOptionKeys {
		if key == pricingGroupKey {
			return true
		}
	}
	return false
}

func pricingGroupOptionValues(configuration *ratio_setting.PricingGroupConfiguration) (map[string]string, error) {
	displayNames := configuration.GroupDisplayNames
	if displayNames == nil {
		displayNames = map[string]string{}
	}
	ratioData, err := common.Marshal(configuration.GroupRatios)
	if err != nil {
		return nil, err
	}
	enabledData, err := common.Marshal(configuration.GroupEnabled)
	if err != nil {
		return nil, err
	}
	orderData, err := common.Marshal(configuration.GroupOrder)
	if err != nil {
		return nil, err
	}
	retryPolicyData, err := common.Marshal(configuration.RetryPolicies)
	if err != nil {
		return nil, err
	}
	routingStrategyData, err := common.Marshal(ratio_setting.PricingGroupRoutingConfiguration{
		Strategies:    configuration.RoutingStrategies,
		GroupBindings: configuration.RoutingStrategyBindings,
	})
	if err != nil {
		return nil, err
	}
	remarkData, err := common.Marshal(configuration.GroupRemarks)
	if err != nil {
		return nil, err
	}
	displayNameData, err := common.Marshal(displayNames)
	if err != nil {
		return nil, err
	}
	logos := make(map[string]int, len(configuration.GroupRatios))
	for group := range configuration.GroupRatios {
		logos[group] = configuration.GroupLogoTypes[group]
		if logos[group] == 0 {
			logos[group] = constant.ChannelTypeAdvancedCustom
		}
	}
	logoData, err := common.Marshal(logos)
	if err != nil {
		return nil, err
	}
	values := map[string]string{
		"PricingGroupLogoType":              string(logoData),
		"GroupRatio":                        string(ratioData),
		"PricingGroupEnabled":               string(enabledData),
		pricingGroupDisplayNameOptionKey:    string(displayNameData),
		"PricingGroupOrder":                 string(orderData),
		"PricingGroupRetryPolicy":           string(retryPolicyData),
		"PricingGroupRoutingStrategy":       string(routingStrategyData),
		pricingGroupRemarkOptionKey:         string(remarkData),
		pricingGroupModelAllowlistOptionKey: "{}",
	}
	if configuration.GroupModelAllowlist != nil {
		modelAllowlistData, err := common.Marshal(configuration.GroupModelAllowlist)
		if err != nil {
			return nil, err
		}
		values[pricingGroupModelAllowlistOptionKey] = string(modelAllowlistData)
	}
	return values, nil
}

var retiredOptionKeys = []string{
	"AutoGroups",
	"AutomaticEnableChannelEnabled",
	"BillingUSDToCNYRate",
	"DefaultUseAutoGroup",
	"GroupGroupRatio",
	"RetryTimes",
	"general_setting.docs_link",
	"group_ratio_setting.group_ratio",
	"group_ratio_setting.group_group_ratio",
	"group_ratio_setting.pricing_group_remark",
	"group_ratio_setting.pricing_group_retry_policy",
	"group_ratio_setting.group_special_usable_group",
	"monitor_setting.auto_test_channel_enabled",
	"monitor_setting.auto_test_channel_minutes",
	"monitor_setting.channel_test_mode",
	"UserUsableGroups",
	"PreferredModels",
}

func isRetiredOptionKey(key string) bool {
	for _, retiredKey := range retiredOptionKeys {
		if key == retiredKey {
			return true
		}
	}
	return false
}

func AllOption() ([]*Option, error) {
	var options []*Option
	var err error
	err = DB.Find(&options).Error
	return options, err
}

func InitOptionMap() {
	common.OptionMapRWMutex.Lock()
	common.OptionMap = make(map[string]string)
	common.SMTPVerificationSubject = common.DefaultSMTPVerificationSubject
	common.SMTPVerificationContent = common.DefaultSMTPVerificationContent
	common.SMTPPasswordResetSubject = common.DefaultSMTPPasswordResetSubject
	common.SMTPPasswordResetContent = common.DefaultSMTPPasswordResetContent

	// 添加原有的系统配置
	common.OptionMap["FileUploadPermission"] = strconv.Itoa(common.FileUploadPermission)
	common.OptionMap["FileDownloadPermission"] = strconv.Itoa(common.FileDownloadPermission)
	common.OptionMap["ImageUploadPermission"] = strconv.Itoa(common.ImageUploadPermission)
	common.OptionMap["ImageDownloadPermission"] = strconv.Itoa(common.ImageDownloadPermission)
	common.OptionMap["PasswordLoginEnabled"] = strconv.FormatBool(common.PasswordLoginEnabled)
	common.OptionMap["PasswordRegisterEnabled"] = strconv.FormatBool(common.PasswordRegisterEnabled)
	common.OptionMap["EmailVerificationEnabled"] = strconv.FormatBool(common.EmailVerificationEnabled)
	common.OptionMap["GitHubOAuthEnabled"] = strconv.FormatBool(common.GitHubOAuthEnabled)
	common.OptionMap["LinuxDOOAuthEnabled"] = strconv.FormatBool(common.LinuxDOOAuthEnabled)
	common.OptionMap["TelegramOAuthEnabled"] = strconv.FormatBool(common.TelegramOAuthEnabled)
	common.OptionMap["WeChatAuthEnabled"] = strconv.FormatBool(common.WeChatAuthEnabled)
	common.OptionMap["TurnstileCheckEnabled"] = strconv.FormatBool(common.TurnstileCheckEnabled)
	common.OptionMap["RegisterEnabled"] = strconv.FormatBool(common.RegisterEnabled)
	common.OptionMap["AutomaticDisableChannelEnabled"] = strconv.FormatBool(common.AutomaticDisableChannelEnabled)
	common.OptionMap["LogConsumeEnabled"] = strconv.FormatBool(common.LogConsumeEnabled)
	common.OptionMap["DisplayInCurrencyEnabled"] = strconv.FormatBool(common.DisplayInCurrencyEnabled)
	common.OptionMap["DisplayTokenStatEnabled"] = strconv.FormatBool(common.DisplayTokenStatEnabled)
	common.OptionMap["DrawingEnabled"] = strconv.FormatBool(common.DrawingEnabled)
	common.OptionMap["TaskEnabled"] = strconv.FormatBool(common.TaskEnabled)
	common.OptionMap["DataExportEnabled"] = strconv.FormatBool(common.DataExportEnabled)
	common.OptionMap["ChannelDisableThreshold"] = strconv.FormatFloat(common.ChannelDisableThreshold, 'f', -1, 64)
	common.OptionMap["EmailDomainRestrictionEnabled"] = strconv.FormatBool(common.EmailDomainRestrictionEnabled)
	common.OptionMap["EmailAliasRestrictionEnabled"] = strconv.FormatBool(common.EmailAliasRestrictionEnabled)
	common.OptionMap["EmailDomainWhitelist"] = strings.Join(common.EmailDomainWhitelist, ",")
	common.OptionMap["SMTPServer"] = ""
	common.OptionMap["SMTPFrom"] = ""
	common.OptionMap["SMTPPort"] = strconv.Itoa(common.SMTPPort)
	common.OptionMap["SMTPAccount"] = ""
	common.OptionMap["SMTPToken"] = ""
	common.OptionMap["SMTPVerificationSubject"] = common.EffectiveSMTPVerificationSubject()
	common.OptionMap["SMTPVerificationContent"] = common.EffectiveSMTPVerificationContent()
	common.OptionMap["SMTPPasswordResetSubject"] = common.EffectiveSMTPPasswordResetSubject()
	common.OptionMap["SMTPPasswordResetContent"] = common.EffectiveSMTPPasswordResetContent()
	common.OptionMap["SMTPSSLEnabled"] = strconv.FormatBool(common.SMTPSSLEnabled)
	common.OptionMap["SMTPStartTLSEnabled"] = strconv.FormatBool(common.SMTPStartTLSEnabled)
	common.OptionMap["SMTPInsecureSkipVerify"] = strconv.FormatBool(common.SMTPInsecureSkipVerify)
	common.OptionMap["SMTPForceAuthLogin"] = strconv.FormatBool(common.SMTPForceAuthLogin)
	common.OptionMap["Notice"] = ""
	common.OptionMap["About"] = ""
	common.OptionMap["HomePageContent"] = ""
	common.OptionMap["CustomerService"] = ""
	common.OptionMap["Footer"] = common.Footer
	common.OptionMap["SystemName"] = common.SystemName
	common.OptionMap["Logo"] = common.Logo
	common.OptionMap["ServerAddress"] = ""
	common.OptionMap[system_setting.SiteThemeCustomizationOptionKey] = "{}"
	siteThemeCustomization = system_setting.DefaultSiteThemeCustomization()
	common.OptionMap["WorkerUrl"] = system_setting.WorkerUrl
	common.OptionMap["WorkerValidKey"] = system_setting.WorkerValidKey
	common.OptionMap["WorkerAllowHttpImageRequestEnabled"] = strconv.FormatBool(system_setting.WorkerAllowHttpImageRequestEnabled)
	common.OptionMap["PayAddress"] = ""
	common.OptionMap["CustomCallbackAddress"] = ""
	common.OptionMap["EpayId"] = ""
	common.OptionMap["EpayKey"] = ""
	common.OptionMap["Price"] = strconv.FormatFloat(operation_setting.Price, 'f', -1, 64)
	common.OptionMap["USDExchangeRate"] = strconv.FormatFloat(operation_setting.USDExchangeRate, 'f', -1, 64)
	common.OptionMap["MinTopUp"] = strconv.Itoa(operation_setting.MinTopUp)
	common.OptionMap["StripeMinTopUp"] = strconv.Itoa(setting.StripeMinTopUp)
	common.OptionMap["StripeApiSecret"] = setting.StripeApiSecret
	common.OptionMap["StripeWebhookSecret"] = setting.StripeWebhookSecret
	common.OptionMap["StripePriceId"] = setting.StripePriceId
	common.OptionMap["StripeUnitPrice"] = strconv.FormatFloat(setting.StripeUnitPrice, 'f', -1, 64)
	common.OptionMap["StripePromotionCodesEnabled"] = strconv.FormatBool(setting.StripePromotionCodesEnabled)
	common.OptionMap["CreemApiKey"] = setting.CreemApiKey
	common.OptionMap["CreemProducts"] = setting.CreemProducts
	common.OptionMap["CreemTestMode"] = strconv.FormatBool(setting.CreemTestMode)
	common.OptionMap["CreemWebhookSecret"] = setting.CreemWebhookSecret
	common.OptionMap["WaffoEnabled"] = strconv.FormatBool(setting.WaffoEnabled)
	common.OptionMap["WaffoApiKey"] = setting.WaffoApiKey
	common.OptionMap["WaffoPrivateKey"] = setting.WaffoPrivateKey
	common.OptionMap["WaffoPublicCert"] = setting.WaffoPublicCert
	common.OptionMap["WaffoSandboxPublicCert"] = setting.WaffoSandboxPublicCert
	common.OptionMap["WaffoSandboxApiKey"] = setting.WaffoSandboxApiKey
	common.OptionMap["WaffoSandboxPrivateKey"] = setting.WaffoSandboxPrivateKey
	common.OptionMap["WaffoSandbox"] = strconv.FormatBool(setting.WaffoSandbox)
	common.OptionMap["WaffoMerchantId"] = setting.WaffoMerchantId
	common.OptionMap["WaffoNotifyUrl"] = setting.WaffoNotifyUrl
	common.OptionMap["WaffoReturnUrl"] = setting.WaffoReturnUrl
	common.OptionMap["WaffoSubscriptionReturnUrl"] = setting.WaffoSubscriptionReturnUrl
	common.OptionMap["WaffoCurrency"] = setting.WaffoCurrency
	common.OptionMap["WaffoUnitPrice"] = strconv.FormatFloat(setting.WaffoUnitPrice, 'f', -1, 64)
	common.OptionMap["WaffoMinTopUp"] = strconv.Itoa(setting.WaffoMinTopUp)
	common.OptionMap["WaffoPayMethods"] = setting.WaffoPayMethods2JsonString()
	common.OptionMap["WaffoPancakeMerchantID"] = setting.WaffoPancakeMerchantID
	common.OptionMap["WaffoPancakePrivateKey"] = setting.WaffoPancakePrivateKey
	common.OptionMap["WaffoPancakeReturnURL"] = setting.WaffoPancakeReturnURL
	common.OptionMap["WaffoPancakeUnitPrice"] = strconv.FormatFloat(setting.WaffoPancakeUnitPrice, 'f', -1, 64)
	common.OptionMap["WaffoPancakeMinTopUp"] = strconv.Itoa(setting.WaffoPancakeMinTopUp)
	common.OptionMap["WaffoPancakeStoreID"] = setting.WaffoPancakeStoreID
	common.OptionMap["WaffoPancakeProductID"] = setting.WaffoPancakeProductID
	common.OptionMap["TopupGroupRatio"] = common.TopupGroupRatio2JSONString()
	common.OptionMap["Chats"] = setting.Chats2JsonString()
	common.OptionMap["PayMethods"] = operation_setting.PayMethods2JsonString()
	common.OptionMap["GitHubClientId"] = ""
	common.OptionMap["GitHubClientSecret"] = ""
	common.OptionMap["TelegramBotToken"] = ""
	common.OptionMap["TelegramBotName"] = ""
	common.OptionMap["WeChatServerAddress"] = ""
	common.OptionMap["WeChatServerToken"] = ""
	common.OptionMap["WeChatAccountQRCodeImageURL"] = ""
	common.OptionMap["TurnstileSiteKey"] = ""
	common.OptionMap["TurnstileSecretKey"] = ""
	common.OptionMap["QuotaForNewUser"] = strconv.Itoa(common.QuotaForNewUser)
	common.OptionMap[newUserQuotaIPWindowOptionKey] = strconv.FormatInt(newUserQuotaIPWindowMinutes, 10)
	common.OptionMap[common.DefaultAPITokenGroupOptionKey] = ""
	common.OptionMap["QuotaRemindThreshold"] = strconv.Itoa(common.QuotaRemindThreshold)
	common.OptionMap["PreConsumedQuota"] = strconv.Itoa(common.PreConsumedQuota)
	common.OptionMap["ModelRequestRateLimitCount"] = strconv.Itoa(setting.ModelRequestRateLimitCount)
	common.OptionMap["ModelRequestRateLimitDurationMinutes"] = strconv.Itoa(setting.ModelRequestRateLimitDurationMinutes)
	common.OptionMap["ModelRequestRateLimitSuccessCount"] = strconv.Itoa(setting.ModelRequestRateLimitSuccessCount)
	common.OptionMap["ModelRequestRateLimitGroup"] = setting.ModelRequestRateLimitGroup2JSONString()
	common.OptionMap["ModelRatio"] = ratio_setting.ModelRatio2JSONString()
	common.OptionMap["ModelPrice"] = ratio_setting.ModelPrice2JSONString()
	common.OptionMap["CacheRatio"] = ratio_setting.CacheRatio2JSONString()
	common.OptionMap["CreateCacheRatio"] = ratio_setting.CreateCacheRatio2JSONString()
	common.OptionMap["GroupRatio"] = ratio_setting.GroupRatio2JSONString()
	common.OptionMap["PricingGroupEnabled"] = ratio_setting.PricingGroupEnabled2JSONString()
	common.OptionMap[pricingGroupDisplayNameOptionKey] = ratio_setting.PricingGroupDisplayName2JSONString()
	common.OptionMap[pricingGroupRemarkOptionKey] = ratio_setting.PricingGroupRemark2JSONString()
	common.OptionMap[pricingGroupModelAllowlistOptionKey] = ratio_setting.PricingGroupModelAllowlist2JSONString()
	common.OptionMap["PricingGroupOrder"] = ratio_setting.PricingGroupOrder2JSONString()
	common.OptionMap["PricingGroupRetryPolicy"] = ratio_setting.PricingGroupRetryPolicy2JSONString()
	common.OptionMap["PricingGroupRoutingStrategy"] = ratio_setting.PricingGroupRoutingStrategy2JSONString()
	common.OptionMap["UserGroupPricingGroups"] = setting.UserGroupPricingGroups2JSONString()
	common.OptionMap["CompletionRatio"] = ratio_setting.CompletionRatio2JSONString()
	common.OptionMap["ImageRatio"] = ratio_setting.ImageRatio2JSONString()
	common.OptionMap["AudioRatio"] = ratio_setting.AudioRatio2JSONString()
	common.OptionMap["AudioCompletionRatio"] = ratio_setting.AudioCompletionRatio2JSONString()
	common.OptionMap["TopUpLink"] = common.TopUpLink
	//common.OptionMap["ChatLink"] = common.ChatLink
	//common.OptionMap["ChatLink2"] = common.ChatLink2
	common.OptionMap["QuotaPerUnit"] = strconv.FormatFloat(common.QuotaPerUnit, 'f', -1, 64)
	common.OptionMap["DataExportInterval"] = strconv.Itoa(common.DataExportInterval)
	common.OptionMap["DataExportDefaultTime"] = common.DataExportDefaultTime
	common.OptionMap["DefaultCollapseSidebar"] = strconv.FormatBool(common.DefaultCollapseSidebar)
	common.OptionMap["MjNotifyEnabled"] = strconv.FormatBool(setting.MjNotifyEnabled)
	common.OptionMap["MjAccountFilterEnabled"] = strconv.FormatBool(setting.MjAccountFilterEnabled)
	common.OptionMap["MjModeClearEnabled"] = strconv.FormatBool(setting.MjModeClearEnabled)
	common.OptionMap["MjForwardUrlEnabled"] = strconv.FormatBool(setting.MjForwardUrlEnabled)
	common.OptionMap["MjActionCheckSuccessEnabled"] = strconv.FormatBool(setting.MjActionCheckSuccessEnabled)
	common.OptionMap["CheckSensitiveEnabled"] = strconv.FormatBool(setting.CheckSensitiveEnabled)
	common.OptionMap["DemoSiteEnabled"] = strconv.FormatBool(operation_setting.DemoSiteEnabled)
	common.OptionMap["SelfUseModeEnabled"] = strconv.FormatBool(operation_setting.SelfUseModeEnabled)
	common.OptionMap["ModelRequestRateLimitEnabled"] = strconv.FormatBool(setting.ModelRequestRateLimitEnabled)
	common.OptionMap["CheckSensitiveOnPromptEnabled"] = strconv.FormatBool(setting.CheckSensitiveOnPromptEnabled)
	common.OptionMap["StopOnSensitiveEnabled"] = strconv.FormatBool(setting.StopOnSensitiveEnabled)
	common.OptionMap["SensitiveWords"] = setting.SensitiveWordsToString()
	common.OptionMap["StreamCacheQueueLength"] = strconv.Itoa(setting.StreamCacheQueueLength)
	common.OptionMap["AutomaticDisableKeywords"] = operation_setting.AutomaticDisableKeywordsToString()
	common.OptionMap["AutomaticDisableStatusCodes"] = operation_setting.AutomaticDisableStatusCodesToString()
	common.OptionMap["AutomaticRetryStatusCodes"] = operation_setting.AutomaticRetryStatusCodesToString()
	common.OptionMap[fingerprintModelAliasesOptionKey] = "[]"
	fingerprintModelAliases = nil
	common.OptionMap["ExposeRatioEnabled"] = strconv.FormatBool(ratio_setting.IsExposeRatioEnabled())

	// 自动添加所有注册的模型配置
	modelConfigs := config.GlobalConfig.ExportAllConfigs()
	for k, v := range modelConfigs {
		if isRetiredOptionKey(k) {
			continue
		}
		common.OptionMap[k] = v
	}

	common.OptionMapRWMutex.Unlock()
	loadOptionsFromDatabase()
}

func loadOptionsFromDatabase() {
	pricingGroupConfigurationUpdateMutex.Lock()
	defer pricingGroupConfigurationUpdateMutex.Unlock()

	options, err := loadOptionsWithLogoImages()
	if err != nil {
		common.SysLog("failed to load options from database: " + err.Error())
		return
	}
	pricingGroupValues := map[string]string{
		"PricingGroupLogoType":              "{}",
		"GroupRatio":                        ratio_setting.GroupRatio2JSONString(),
		"PricingGroupEnabled":               "",
		pricingGroupDisplayNameOptionKey:    "{}",
		pricingGroupRemarkOptionKey:         "{}",
		pricingGroupModelAllowlistOptionKey: "{}",
		"PricingGroupOrder":                 ratio_setting.PricingGroupOrder2JSONString(),
		// These settings were introduced with the unified pricing-group editor.
		// An absent option is a fresh initialization, not a reason to reuse a
		// possibly stale in-memory snapshot.
		"PricingGroupRetryPolicy":     "{}",
		"PricingGroupRoutingStrategy": "",
	}
	for _, option := range options {
		if isRetiredOptionKey(option.Key) || option.Key == logoImagesOptionKey {
			continue
		}
		if IsModelLeaderboardOption(option.Key) {
			_ = applyOptionMap(option.Key, option.Value, preparedOptionUpdate{})
			continue
		}
		if isPricingGroupOptionKey(option.Key) {
			pricingGroupValues[option.Key] = option.Value
			continue
		}
		if err := updateOptionMap(option.Key, option.Value); err != nil {
			common.SysLog("failed to update option map: " + err.Error())
		}
	}

	configuration, err := ratio_setting.ParsePersistedPricingGroupConfiguration(
		pricingGroupValues["GroupRatio"],
		pricingGroupValues["PricingGroupEnabled"],
		pricingGroupValues["PricingGroupOrder"],
		pricingGroupValues["PricingGroupRetryPolicy"],
		pricingGroupValues["PricingGroupRoutingStrategy"],
		pricingGroupValues[pricingGroupRemarkOptionKey],
		pricingGroupValues[pricingGroupDisplayNameOptionKey],
		pricingGroupValues[pricingGroupModelAllowlistOptionKey],
		pricingGroupValues["PricingGroupLogoType"],
	)
	if err != nil {
		common.SysLog("failed to load pricing group configuration: " + err.Error())
		return
	}
	pricingGroupValues, err = pricingGroupOptionValues(configuration)
	if err != nil {
		common.SysLog("failed to marshal pricing group configuration: " + err.Error())
		return
	}

	common.OptionMapRWMutex.Lock()
	if common.OptionMap == nil {
		common.OptionMap = make(map[string]string)
	}
	for _, key := range pricingGroupOptionKeys {
		common.OptionMap[key] = pricingGroupValues[key]
	}
	ratio_setting.ApplyPricingGroupConfiguration(configuration)
	common.OptionMapRWMutex.Unlock()
}

func SyncOptions(frequency int) {
	for {
		time.Sleep(time.Duration(frequency) * time.Second)
		common.SysLog("syncing options from database")
		loadOptionsFromDatabase()
	}
}

func UpdateOption(key string, value string) error {
	prepared, err := prepareOptionUpdate(key, value)
	if err != nil {
		return err
	}
	if isPricingGroupOptionKey(key) {
		return errPricingGroupOptionRequiresAtomicUpdate
	}
	if key == "billing_setting.billing_expr" {
		if err := billing_setting.ValidateBillingExpressionsJSON(value); err != nil {
			return err
		}
	}

	// Save to database first
	option := Option{
		Key: key,
	}
	// https://gorm.io/docs/update.html#Save-All-Fields
	if err := DB.FirstOrCreate(&option, Option{Key: key}).Error; err != nil {
		return err
	}
	option.Value = value
	// Save is a combination function.
	// If save value does not contain primary key, it will execute Create,
	// otherwise it will execute Update (with all fields).
	if err := DB.Save(&option).Error; err != nil {
		return err
	}
	// Update OptionMap
	return applyOptionMap(key, value, prepared)
}

func UpdatePricingGroupConfiguration(groupRatioJSON, groupEnabledJSON, groupOrderJSON, retryPolicyJSON, routingStrategyJSON string, optionalJSON ...string) error {
	remarkJSON := ratio_setting.PricingGroupRemark2JSONString()
	displayNameJSON := ratio_setting.PricingGroupDisplayName2JSONString()
	if len(optionalJSON) > 0 {
		remarkJSON = optionalJSON[0]
	}
	if len(optionalJSON) > 1 {
		displayNameJSON = optionalJSON[1]
	}
	pricingGroupJSON := []string{remarkJSON, displayNameJSON}
	if len(optionalJSON) > 2 {
		pricingGroupJSON = append(pricingGroupJSON, optionalJSON[2:]...)
	}
	configuration, err := ratio_setting.ParsePricingGroupConfiguration(
		groupRatioJSON,
		groupEnabledJSON,
		groupOrderJSON,
		retryPolicyJSON,
		routingStrategyJSON,
		pricingGroupJSON...,
	)
	if err != nil {
		return err
	}
	pricingGroupConfigurationUpdateMutex.Lock()
	defer pricingGroupConfigurationUpdateMutex.Unlock()

	values, err := pricingGroupOptionValues(configuration)
	if err != nil {
		return err
	}

	if err := DB.Transaction(func(tx *gorm.DB) error {
		for _, key := range pricingGroupOptionKeys {
			if err := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&Option{
				Key:   key,
				Value: values[key],
			}).Error; err != nil {
				return err
			}
			var option Option
			if err := lockForUpdate(tx).Where(commonKeyCol+" = ?", key).First(&option).Error; err != nil {
				return err
			}
			if key == "PricingGroupLogoType" && configuration.GroupLogoTypes == nil {
				var saved map[string]int
				if err := common.UnmarshalJsonStr(option.Value, &saved); err != nil {
					return err
				}
				configuration.GroupLogoTypes = make(map[string]int, len(configuration.GroupRatios))
				for group := range configuration.GroupRatios {
					logo := saved[group]
					if logo == 0 {
						logo = constant.ChannelTypeAdvancedCustom
					}
					configuration.GroupLogoTypes[group] = logo
				}
				data, err := common.Marshal(configuration.GroupLogoTypes)
				if err != nil {
					return err
				}
				values[key] = string(data)
			}
			if key == pricingGroupModelAllowlistOptionKey && configuration.GroupModelAllowlist == nil {
				// Read the locked row so an update from another node survives
				// until this process next refreshes its in-memory options.
				allowlist, err := ratio_setting.ParsePricingGroupModelAllowlist(option.Value, nil)
				if err != nil {
					return err
				}
				for group := range allowlist {
					if _, exists := configuration.GroupRatios[group]; !exists {
						delete(allowlist, group)
					}
				}
				data, err := common.Marshal(allowlist)
				if err != nil {
					return err
				}
				configuration.GroupModelAllowlist = allowlist
				values[key] = string(data)
			}
			if err := tx.Model(&option).Update("value", values[key]).Error; err != nil {
				return err
			}
		}
		return DeleteChannelMonitorsOutsidePricingGroups(tx, configuration.GroupOrder)
	}); err != nil {
		return err
	}

	common.OptionMapRWMutex.Lock()
	if common.OptionMap == nil {
		common.OptionMap = make(map[string]string)
	}
	for _, key := range pricingGroupOptionKeys {
		common.OptionMap[key] = values[key]
	}
	ratio_setting.ApplyPricingGroupConfiguration(configuration)
	common.OptionMapRWMutex.Unlock()
	return nil
}

// UpdateOptionsBulk persists multiple key/value pairs in a single database
// transaction, then dispatches them through updateOptionMap in one pass. If
// any DB write fails the whole transaction rolls back and no in-memory state
// is touched — safe for callers that must commit a set of related options
// atomically (e.g. payment gateway binding).
func UpdateOptionsBulk(values map[string]string) error {
	if len(values) == 0 {
		return nil
	}
	if value, ok := values["billing_setting.billing_expr"]; ok {
		if err := billing_setting.ValidateBillingExpressionsJSON(value); err != nil {
			return err
		}
	}
	preparedOptions := make(map[string]preparedOptionUpdate, len(values))
	for key, value := range values {
		prepared, err := prepareOptionUpdate(key, value)
		if err != nil {
			return err
		}
		preparedOptions[key] = prepared
		if isPricingGroupOptionKey(key) {
			return errPricingGroupOptionRequiresAtomicUpdate
		}
	}
	err := DB.Transaction(func(tx *gorm.DB) error {
		for k, v := range values {
			option := Option{Key: k}
			if err := tx.FirstOrCreate(&option, Option{Key: k}).Error; err != nil {
				return err
			}
			option.Value = v
			if err := tx.Save(&option).Error; err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	for k, v := range values {
		if err := applyOptionMap(k, v, preparedOptions[k]); err != nil {
			return err
		}
	}
	return nil
}

func updateOptionMap(key string, value string) error {
	// Values reloaded from the database cross a separate validation boundary.
	prepared, err := prepareOptionUpdate(key, value)
	if err != nil {
		return err
	}
	return applyOptionMap(key, value, prepared)
}

func prepareOptionUpdate(key, value string) (preparedOptionUpdate, error) {
	var prepared preparedOptionUpdate
	if key == logoImagesOptionKey {
		return prepared, errors.New("请使用徽标图片管理接口")
	}
	if key == common.ChannelErrorWhitelistOptionKey {
		return prepared, console_setting.ValidateConsoleSettings(value, "ChannelErrorWhitelist")
	}
	if isRetiredOptionKey(key) {
		return prepared, errRetiredOption
	}
	if IsModelLeaderboardOption(key) {
		return prepared, errors.New("请使用模型排序榜单设置接口")
	}
	switch key {
	case "QuotaPerUnit":
		if value != "500000" {
			return prepared, errors.New("额度尺度固定为 500000 quota/USD")
		}
	case "USDExchangeRate":
		rate, err := strconv.ParseFloat(strings.TrimSpace(value), 64)
		if err != nil || rate <= 0 || math.IsNaN(rate) || math.IsInf(rate, 0) {
			return prepared, errors.New("美元兑人民币汇率必须是大于 0 的有限数值")
		}
		prepared.usdExchangeRate = rate
	case newUserQuotaIPWindowOptionKey:
		minutes, err := strconv.ParseInt(value, 10, 32)
		if err != nil || minutes < 0 {
			return prepared, errors.New("同 IP 赠送配额时间必须为 0 至 2147483647 分钟的整数")
		}
		prepared.newUserQuotaIPWindowMinutes = minutes
	case fingerprintModelAliasesOptionKey:
		aliases, err := parseFingerprintModelAliases(value)
		prepared.fingerprintAliases = aliases
		return prepared, err
	case system_setting.SiteThemeCustomizationOptionKey:
		theme, err := system_setting.ParseSiteThemeCustomization(value)
		prepared.siteTheme = theme
		return prepared, err
	}
	return prepared, nil
}

func applyOptionMap(key, value string, prepared preparedOptionUpdate) (err error) {
	common.OptionMapRWMutex.Lock()
	defer common.OptionMapRWMutex.Unlock()
	if common.OptionMap == nil {
		common.OptionMap = make(map[string]string)
	}
	common.OptionMap[key] = value
	switch key {
	case newUserQuotaIPWindowOptionKey:
		newUserQuotaIPWindowMinutes = prepared.newUserQuotaIPWindowMinutes
		return nil
	case fingerprintModelAliasesOptionKey:
		fingerprintModelAliases = prepared.fingerprintAliases
		return nil
	case system_setting.SiteThemeCustomizationOptionKey:
		siteThemeCustomization = prepared.siteTheme
		return nil
	}

	// 检查是否是模型配置 - 使用更规范的方式处理
	if handleConfigUpdate(key, value) {
		return nil // 已由配置系统处理
	}

	// 处理传统配置项...
	if strings.HasSuffix(key, "Permission") {
		intValue, _ := strconv.Atoi(value)
		switch key {
		case "FileUploadPermission":
			common.FileUploadPermission = intValue
		case "FileDownloadPermission":
			common.FileDownloadPermission = intValue
		case "ImageUploadPermission":
			common.ImageUploadPermission = intValue
		case "ImageDownloadPermission":
			common.ImageDownloadPermission = intValue
		}
	}
	if strings.HasSuffix(key, "Enabled") || key == "DefaultCollapseSidebar" || key == "SMTPForceAuthLogin" || key == "SMTPInsecureSkipVerify" {
		boolValue := value == "true"
		switch key {
		case "PasswordRegisterEnabled":
			common.PasswordRegisterEnabled = boolValue
		case "PasswordLoginEnabled":
			common.PasswordLoginEnabled = boolValue
		case "EmailVerificationEnabled":
			common.EmailVerificationEnabled = boolValue
		case "GitHubOAuthEnabled":
			common.GitHubOAuthEnabled = boolValue
		case "LinuxDOOAuthEnabled":
			common.LinuxDOOAuthEnabled = boolValue
		case "WeChatAuthEnabled":
			common.WeChatAuthEnabled = boolValue
		case "TelegramOAuthEnabled":
			common.TelegramOAuthEnabled = boolValue
		case "TurnstileCheckEnabled":
			common.TurnstileCheckEnabled = boolValue
		case "RegisterEnabled":
			common.RegisterEnabled = boolValue
		case "EmailDomainRestrictionEnabled":
			common.EmailDomainRestrictionEnabled = boolValue
		case "EmailAliasRestrictionEnabled":
			common.EmailAliasRestrictionEnabled = boolValue
		case "AutomaticDisableChannelEnabled":
			common.AutomaticDisableChannelEnabled = boolValue
		case "LogConsumeEnabled":
			common.LogConsumeEnabled = boolValue
		case "DisplayInCurrencyEnabled":
			// 兼容旧字段：同步到新配置 general_setting.quota_display_type（运行时生效）
			// true -> USD, false -> TOKENS
			newVal := "USD"
			if !boolValue {
				newVal = "TOKENS"
			}
			if cfg := config.GlobalConfig.Get("general_setting"); cfg != nil {
				_ = config.UpdateConfigFromMap(cfg, map[string]string{"quota_display_type": newVal})
			}
		case "DisplayTokenStatEnabled":
			common.DisplayTokenStatEnabled = boolValue
		case "DrawingEnabled":
			common.DrawingEnabled = boolValue
		case "TaskEnabled":
			common.TaskEnabled = boolValue
		case "DataExportEnabled":
			common.DataExportEnabled = boolValue
		case "DefaultCollapseSidebar":
			common.DefaultCollapseSidebar = boolValue
		case "MjNotifyEnabled":
			setting.MjNotifyEnabled = boolValue
		case "MjAccountFilterEnabled":
			setting.MjAccountFilterEnabled = boolValue
		case "MjModeClearEnabled":
			setting.MjModeClearEnabled = boolValue
		case "MjForwardUrlEnabled":
			setting.MjForwardUrlEnabled = boolValue
		case "MjActionCheckSuccessEnabled":
			setting.MjActionCheckSuccessEnabled = boolValue
		case "CheckSensitiveEnabled":
			setting.CheckSensitiveEnabled = boolValue
		case "DemoSiteEnabled":
			operation_setting.DemoSiteEnabled = boolValue
		case "SelfUseModeEnabled":
			operation_setting.SelfUseModeEnabled = boolValue
		case "CheckSensitiveOnPromptEnabled":
			setting.CheckSensitiveOnPromptEnabled = boolValue
		case "ModelRequestRateLimitEnabled":
			setting.ModelRequestRateLimitEnabled = boolValue
		case "StopOnSensitiveEnabled":
			setting.StopOnSensitiveEnabled = boolValue
		case "SMTPSSLEnabled":
			common.SMTPSSLEnabled = boolValue
		case "SMTPStartTLSEnabled":
			common.SMTPStartTLSEnabled = boolValue
		case "SMTPInsecureSkipVerify":
			common.SMTPInsecureSkipVerify = boolValue
		case "SMTPForceAuthLogin":
			common.SMTPForceAuthLogin = boolValue
		case "WorkerAllowHttpImageRequestEnabled":
			system_setting.WorkerAllowHttpImageRequestEnabled = boolValue
		case "ExposeRatioEnabled":
			ratio_setting.SetExposeRatioEnabled(boolValue)
		}
	}
	switch key {
	case "EmailDomainWhitelist":
		common.EmailDomainWhitelist = strings.Split(value, ",")
	case "SMTPServer":
		common.SMTPServer = value
	case "SMTPPort":
		intValue, _ := strconv.Atoi(value)
		common.SMTPPort = intValue
	case "SMTPAccount":
		common.SMTPAccount = value
	case "SMTPFrom":
		common.SMTPFrom = value
	case "SMTPToken":
		common.SMTPToken = value
	case "SMTPVerificationSubject":
		common.SMTPVerificationSubject = common.ResolveSMTPTemplate(value, common.DefaultSMTPVerificationSubject)
		common.OptionMap[key] = common.SMTPVerificationSubject
	case "SMTPVerificationContent":
		common.SMTPVerificationContent = common.ResolveSMTPTemplate(value, common.DefaultSMTPVerificationContent)
		common.OptionMap[key] = common.SMTPVerificationContent
	case "SMTPPasswordResetSubject":
		common.SMTPPasswordResetSubject = common.ResolveSMTPTemplate(value, common.DefaultSMTPPasswordResetSubject)
		common.OptionMap[key] = common.SMTPPasswordResetSubject
	case "SMTPPasswordResetContent":
		common.SMTPPasswordResetContent = common.ResolveSMTPTemplate(value, common.DefaultSMTPPasswordResetContent)
		common.OptionMap[key] = common.SMTPPasswordResetContent
	case "ServerAddress":
		system_setting.ServerAddress = value
	case "WorkerUrl":
		system_setting.WorkerUrl = value
	case "WorkerValidKey":
		system_setting.WorkerValidKey = value
	case "PayAddress":
		operation_setting.PayAddress = value
	case "Chats":
		err = setting.UpdateChatsByJsonString(value)
	case "CustomCallbackAddress":
		operation_setting.CustomCallbackAddress = value
	case "EpayId":
		operation_setting.EpayId = value
	case "EpayKey":
		operation_setting.EpayKey = value
	case "Price":
		operation_setting.Price, _ = strconv.ParseFloat(value, 64)
	case "USDExchangeRate":
		operation_setting.USDExchangeRate = prepared.usdExchangeRate
	case "MinTopUp":
		operation_setting.MinTopUp, _ = strconv.Atoi(value)
	case "StripeApiSecret":
		setting.StripeApiSecret = value
	case "StripeWebhookSecret":
		setting.StripeWebhookSecret = value
	case "StripePriceId":
		setting.StripePriceId = value
	case "StripeUnitPrice":
		setting.StripeUnitPrice, _ = strconv.ParseFloat(value, 64)
	case "StripeMinTopUp":
		setting.StripeMinTopUp, _ = strconv.Atoi(value)
	case "StripePromotionCodesEnabled":
		setting.StripePromotionCodesEnabled = value == "true"
	case "CreemApiKey":
		setting.CreemApiKey = value
	case "CreemProducts":
		setting.CreemProducts = value
	case "CreemTestMode":
		setting.CreemTestMode = value == "true"
	case "CreemWebhookSecret":
		setting.CreemWebhookSecret = value
	case "WaffoEnabled":
		setting.WaffoEnabled = value == "true"
	case "WaffoApiKey":
		setting.WaffoApiKey = value
	case "WaffoPrivateKey":
		setting.WaffoPrivateKey = value
	case "WaffoPublicCert":
		setting.WaffoPublicCert = value
	case "WaffoSandboxPublicCert":
		setting.WaffoSandboxPublicCert = value
	case "WaffoSandboxApiKey":
		setting.WaffoSandboxApiKey = value
	case "WaffoSandboxPrivateKey":
		setting.WaffoSandboxPrivateKey = value
	case "WaffoSandbox":
		setting.WaffoSandbox = value == "true"
	case "WaffoMerchantId":
		setting.WaffoMerchantId = value
	case "WaffoNotifyUrl":
		setting.WaffoNotifyUrl = value
	case "WaffoReturnUrl":
		setting.WaffoReturnUrl = value
	case "WaffoSubscriptionReturnUrl":
		setting.WaffoSubscriptionReturnUrl = value
	case "WaffoCurrency":
		setting.WaffoCurrency = value
	case "WaffoUnitPrice":
		setting.WaffoUnitPrice, _ = strconv.ParseFloat(value, 64)
	case "WaffoMinTopUp":
		setting.WaffoMinTopUp, _ = strconv.Atoi(value)
	case "WaffoPancakeMerchantID":
		setting.WaffoPancakeMerchantID = value
	case "WaffoPancakePrivateKey":
		setting.WaffoPancakePrivateKey = value
	case "WaffoPancakeReturnURL":
		setting.WaffoPancakeReturnURL = value
	case "WaffoPancakeStoreID":
		setting.WaffoPancakeStoreID = value
	case "WaffoPancakeProductID":
		setting.WaffoPancakeProductID = value
	case "WaffoPancakeUnitPrice":
		setting.WaffoPancakeUnitPrice, _ = strconv.ParseFloat(value, 64)
	case "WaffoPancakeMinTopUp":
		setting.WaffoPancakeMinTopUp, _ = strconv.Atoi(value)
	case "TopupGroupRatio":
		err = common.UpdateTopupGroupRatioByJSONString(value)
	case "GitHubClientId":
		common.GitHubClientId = value
	case "GitHubClientSecret":
		common.GitHubClientSecret = value
	case "LinuxDOClientId":
		common.LinuxDOClientId = value
	case "LinuxDOClientSecret":
		common.LinuxDOClientSecret = value
	case "LinuxDOMinimumTrustLevel":
		common.LinuxDOMinimumTrustLevel, _ = strconv.Atoi(value)
	case "Footer":
		common.Footer = value
	case "SystemName":
		common.SystemName = value
	case "Logo":
		common.Logo = value
	case "WeChatServerAddress":
		common.WeChatServerAddress = value
	case "WeChatServerToken":
		common.WeChatServerToken = value
	case "WeChatAccountQRCodeImageURL":
		common.WeChatAccountQRCodeImageURL = value
	case "TelegramBotToken":
		common.TelegramBotToken = value
	case "TelegramBotName":
		common.TelegramBotName = value
	case "TurnstileSiteKey":
		common.TurnstileSiteKey = value
	case "TurnstileSecretKey":
		common.TurnstileSecretKey = value
	case "QuotaForNewUser":
		common.QuotaForNewUser, _ = strconv.Atoi(value)
	case "QuotaRemindThreshold":
		common.QuotaRemindThreshold, _ = strconv.Atoi(value)
	case "PreConsumedQuota":
		common.PreConsumedQuota, _ = strconv.Atoi(value)
	case "ModelRequestRateLimitCount":
		setting.ModelRequestRateLimitCount, _ = strconv.Atoi(value)
	case "ModelRequestRateLimitDurationMinutes":
		setting.ModelRequestRateLimitDurationMinutes, _ = strconv.Atoi(value)
	case "ModelRequestRateLimitSuccessCount":
		setting.ModelRequestRateLimitSuccessCount, _ = strconv.Atoi(value)
	case "ModelRequestRateLimitGroup":
		err = setting.UpdateModelRequestRateLimitGroupByJSONString(value)
	case "DataExportInterval":
		common.DataExportInterval, _ = strconv.Atoi(value)
	case "DataExportDefaultTime":
		common.DataExportDefaultTime = value
	case "ModelRatio":
		err = ratio_setting.UpdateModelRatioByJSONString(value)
	case "GroupRatio":
		err = ratio_setting.UpdateGroupRatioByJSONString(value)
	case "PricingGroupEnabled":
		err = ratio_setting.UpdatePricingGroupEnabledByJSONString(value)
	case pricingGroupDisplayNameOptionKey:
		err = ratio_setting.UpdatePricingGroupDisplayNameByJSONString(value)
	case pricingGroupRemarkOptionKey:
		err = ratio_setting.UpdatePricingGroupRemarkByJSONString(value)
	case "PricingGroupOrder":
		err = ratio_setting.UpdatePricingGroupOrderByJSONString(value)
	case "PricingGroupRetryPolicy":
		err = ratio_setting.UpdatePricingGroupRetryPolicyByJSONString(value)
	case "PricingGroupRoutingStrategy":
		err = ratio_setting.UpdatePricingGroupRoutingStrategyByJSONString(value)
	case "UserGroupPricingGroups":
		err = setting.UpdateUserGroupPricingGroupsByJSONString(value)
	case "CompletionRatio":
		err = ratio_setting.UpdateCompletionRatioByJSONString(value)
	case "ModelPrice":
		err = ratio_setting.UpdateModelPriceByJSONString(value)
	case "CacheRatio":
		err = ratio_setting.UpdateCacheRatioByJSONString(value)
	case "CreateCacheRatio":
		err = ratio_setting.UpdateCreateCacheRatioByJSONString(value)
	case "ImageRatio":
		err = ratio_setting.UpdateImageRatioByJSONString(value)
	case "AudioRatio":
		err = ratio_setting.UpdateAudioRatioByJSONString(value)
	case "AudioCompletionRatio":
		err = ratio_setting.UpdateAudioCompletionRatioByJSONString(value)
	case "TopUpLink":
		common.TopUpLink = value
	//case "ChatLink":
	//	common.ChatLink = value
	//case "ChatLink2":
	//	common.ChatLink2 = value
	case "ChannelDisableThreshold":
		common.ChannelDisableThreshold, _ = strconv.ParseFloat(value, 64)
	case "SensitiveWords":
		setting.SensitiveWordsFromString(value)
	case "AutomaticDisableKeywords":
		operation_setting.AutomaticDisableKeywordsFromString(value)
	case "AutomaticDisableStatusCodes":
		err = operation_setting.AutomaticDisableStatusCodesFromString(value)
	case "AutomaticRetryStatusCodes":
		err = operation_setting.AutomaticRetryStatusCodesFromString(value)
	case "StreamCacheQueueLength":
		setting.StreamCacheQueueLength, _ = strconv.Atoi(value)
	case "PayMethods":
		err = operation_setting.UpdatePayMethodsByJsonString(value)
	case "WaffoPayMethods":
		// WaffoPayMethods is read directly from OptionMap via setting.GetWaffoPayMethods().
		// The value is already stored in OptionMap at the top of this function (line: common.OptionMap[key] = value).
		// No additional in-memory variable to update.
	}
	return err
}

// handleConfigUpdate 处理分层配置更新，返回是否已处理
func handleConfigUpdate(key, value string) bool {
	parts := strings.SplitN(key, ".", 2)
	if len(parts) != 2 {
		return false // 不是分层配置
	}

	configName := parts[0]
	configKey := parts[1]

	// 获取配置对象
	cfg := config.GlobalConfig.Get(configName)
	if cfg == nil {
		return false // 未注册的配置
	}

	// 更新配置
	configMap := map[string]string{
		configKey: value,
	}
	config.UpdateConfigFromMap(cfg, configMap)

	// 特定配置的后处理
	if configName == "performance_setting" {
		performance_setting.UpdateAndSync()
	} else if configName == "tool_price_setting" {
		operation_setting.RebuildToolPriceIndex()
	} else if configName == "billing_setting" {
		InvalidatePricingCache()
		ratio_setting.InvalidateExposedDataCache()
	}

	return true // 已处理
}
