package console_setting

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/QuantumNous/new-api/common"
)

var (
	urlRegex       = regexp.MustCompile(`^https?://(?:(?:[a-zA-Z0-9](?:[a-zA-Z0-9-]{0,61}[a-zA-Z0-9])?\.)*[a-zA-Z0-9](?:[a-zA-Z0-9-]{0,61}[a-zA-Z0-9])?|(?:(?:25[0-5]|2[0-4][0-9]|[01]?[0-9][0-9]?)\.){3}(?:25[0-5]|2[0-4][0-9]|[01]?[0-9][0-9]?))(?:\:[0-9]{1,5})?(?:/.*)?$`)
	dangerousChars = []string{"<script", "<iframe", "javascript:", "onload=", "onerror=", "onclick="}
	validColors    = map[string]bool{
		"blue": true, "green": true, "cyan": true, "purple": true, "pink": true,
		"red": true, "orange": true, "amber": true, "yellow": true, "lime": true,
		"light-green": true, "teal": true, "light-blue": true, "indigo": true,
		"violet": true, "grey": true, "slate": true,
	}
	slugRegex = regexp.MustCompile(`^[a-zA-Z0-9_-]+$`)
)

func parseJSONArray(jsonStr string, typeName string) ([]map[string]interface{}, error) {
	var list []map[string]interface{}
	if err := json.Unmarshal([]byte(jsonStr), &list); err != nil {
		return nil, fmt.Errorf("%s格式错误：%s", typeName, err.Error())
	}
	return list, nil
}

func validateURL(urlStr string, index int, itemType string) error {
	if !urlRegex.MatchString(urlStr) {
		return fmt.Errorf("第%d个%s的URL格式不正确", index, itemType)
	}
	if _, err := url.Parse(urlStr); err != nil {
		return fmt.Errorf("第%d个%s的URL无法解析：%s", index, itemType, err.Error())
	}
	return nil
}

func checkDangerousContent(content string, index int, itemType string) error {
	lower := strings.ToLower(content)
	for _, d := range dangerousChars {
		if strings.Contains(lower, d) {
			return fmt.Errorf("第%d个%s包含不允许的内容", index, itemType)
		}
	}
	return nil
}

func getJSONList(jsonStr string) []map[string]interface{} {
	if jsonStr == "" {
		return []map[string]interface{}{}
	}
	var list []map[string]interface{}
	json.Unmarshal([]byte(jsonStr), &list)
	return list
}

func ValidateConsoleSettings(settingsStr string, settingType string) error {
	if settingType == "ChannelErrorWhitelist" {
		return validateChannelErrorWhitelist(settingsStr)
	}
	if settingsStr == "" {
		return nil
	}

	switch settingType {
	case "ApiInfo":
		return validateApiInfo(settingsStr)
	case "Announcements":
		return validateAnnouncements(settingsStr)
	case "UptimeKumaGroups":
		return validateUptimeKumaGroups(settingsStr)
	default:
		return fmt.Errorf("未知的设置类型：%s", settingType)
	}
}

func validateChannelErrorWhitelist(raw string) error {
	var rules []ChannelErrorWhitelistRule
	if err := common.UnmarshalJsonStr(raw, &rules); err != nil {
		return fmt.Errorf("渠道错误白名单格式错误：%w", err)
	}
	if rules == nil {
		return fmt.Errorf("渠道错误白名单必须是数组，清空规则请保存 []")
	}
	if len(rules) > 200 {
		return fmt.Errorf("渠道错误白名单不能超过200条")
	}
	seen := make(map[string]struct{}, len(rules))
	for index, rule := range rules {
		matchType := rule.MatchType
		matchValue := rule.MatchValue
		responseMode := rule.ResponseMode
		if matchType != "status" && matchType != "error" {
			return fmt.Errorf("第%d条规则的匹配项必须是 status 或 error", index+1)
		}
		if strings.TrimSpace(matchValue) == "" || utf8.RuneCountInString(matchValue) > 512 {
			return fmt.Errorf("第%d条规则的匹配值不能为空且不能超过512字符", index+1)
		}
		if matchType == "status" {
			status, err := strconv.Atoi(strings.TrimSpace(matchValue))
			if err != nil || status < 400 || status > 599 {
				return fmt.Errorf("第%d条规则的 HTTP 状态码必须是400到599之间的整数", index+1)
			}
		}
		if responseMode != "passthrough" && responseMode != "custom" {
			return fmt.Errorf("第%d条规则的返回方式必须是 passthrough 或 custom", index+1)
		}
		if responseMode == "custom" {
			customFields := []struct {
				name  string
				value string
			}{
				{name: "custom_code", value: rule.CustomCode},
				{name: "custom_type", value: rule.CustomType},
				{name: "custom_message", value: rule.CustomMessage},
			}
			for _, field := range customFields {
				fieldName, value := field.name, field.value
				if strings.TrimSpace(value) == "" || utf8.RuneCountInString(value) > 2000 {
					return fmt.Errorf("第%d条规则的%s不能为空且不能超过2000字符", index+1, fieldName)
				}
			}
		} else if rule.CustomCode != "" || rule.CustomType != "" || rule.CustomMessage != "" {
			return fmt.Errorf("第%d条透传规则不能填写自定义 error 字段", index+1)
		}
		key := matchType + "\x00" + matchValue
		if _, exists := seen[key]; exists {
			return fmt.Errorf("第%d条规则与已有规则重复", index+1)
		}
		seen[key] = struct{}{}
	}
	return nil
}

func validateApiInfo(apiInfoStr string) error {
	apiInfoList, err := parseJSONArray(apiInfoStr, "API信息")
	if err != nil {
		return err
	}

	if len(apiInfoList) > 50 {
		return fmt.Errorf("API信息数量不能超过50个")
	}

	for i, apiInfo := range apiInfoList {
		urlStr, ok := apiInfo["url"].(string)
		if !ok || urlStr == "" {
			return fmt.Errorf("第%d个API信息缺少URL字段", i+1)
		}
		route, ok := apiInfo["route"].(string)
		if !ok || route == "" {
			return fmt.Errorf("第%d个API信息缺少线路描述字段", i+1)
		}
		description, ok := apiInfo["description"].(string)
		if !ok || description == "" {
			return fmt.Errorf("第%d个API信息缺少说明字段", i+1)
		}
		color, ok := apiInfo["color"].(string)
		if !ok || color == "" {
			return fmt.Errorf("第%d个API信息缺少颜色字段", i+1)
		}

		if err := validateURL(urlStr, i+1, "API信息"); err != nil {
			return err
		}

		if len(urlStr) > 500 {
			return fmt.Errorf("第%d个API信息的URL长度不能超过500字符", i+1)
		}
		if len(route) > 100 {
			return fmt.Errorf("第%d个API信息的线路描述长度不能超过100字符", i+1)
		}
		if len(description) > 200 {
			return fmt.Errorf("第%d个API信息的说明长度不能超过200字符", i+1)
		}

		if !validColors[color] {
			return fmt.Errorf("第%d个API信息的颜色值不合法", i+1)
		}

		if err := checkDangerousContent(description, i+1, "API信息"); err != nil {
			return err
		}
		if err := checkDangerousContent(route, i+1, "API信息"); err != nil {
			return err
		}
	}
	return nil
}

func GetApiInfo() []map[string]interface{} {
	return getJSONList(GetConsoleSetting().ApiInfo)
}

var legacyAnnouncementImportance = map[string]int{
	"default": 1, "ongoing": 2, "success": 3, "warning": 4, "error": 5,
}

func validateAnnouncements(announcementsStr string) error {
	list, err := parseJSONArray(announcementsStr, "系统公告")
	if err != nil {
		return err
	}
	if len(list) > 100 {
		return fmt.Errorf("系统公告数量不能超过100个")
	}
	for i, ann := range list {
		content, ok := ann["content"].(string)
		if !ok || content == "" {
			return fmt.Errorf("第%d个公告缺少内容字段", i+1)
		}
		publishDateAny, exists := ann["publishDate"]
		if !exists {
			return fmt.Errorf("第%d个公告缺少发布日期字段", i+1)
		}
		publishDateStr, ok := publishDateAny.(string)
		if !ok || publishDateStr == "" {
			return fmt.Errorf("第%d个公告的发布日期不能为空", i+1)
		}
		published, err := time.Parse(time.RFC3339, publishDateStr)
		if err != nil {
			return fmt.Errorf("第%d个公告的发布日期格式错误", i+1)
		}
		if value, exists := ann["expiresAt"]; exists {
			date, _ := value.(string)
			expires, err := time.Parse(time.RFC3339, date)
			if err != nil || !expires.After(published) {
				return fmt.Errorf("第%d个公告的下架时间必须晚于发布时间", i+1)
			}
		}
		for _, field := range []string{"pinned", "silent", "withdrawn"} {
			if value, exists := ann[field]; exists {
				if _, ok := value.(bool); !ok {
					return fmt.Errorf("第%d个公告的%s必须是布尔值", i+1, field)
				}
			}
		}
		if value, exists := ann["importance"]; exists {
			importance, ok := value.(float64)
			if !ok || importance < 1 || importance > 5 || importance != float64(int(importance)) {
				return fmt.Errorf("第%d个公告的重要程度必须是1到5之间的整数", i+1)
			}
		}
		if t, exists := ann["type"]; exists {
			if typeStr, ok := t.(string); ok {
				if _, ok := legacyAnnouncementImportance[typeStr]; !ok {
					return fmt.Errorf("第%d个公告的类型值不合法", i+1)
				}
			}
		}
		if len(content) > 500 {
			return fmt.Errorf("第%d个公告的内容长度不能超过500字符", i+1)
		}
		if extra, exists := ann["extra"]; exists {
			if _, ok := extra.(string); !ok {
				return fmt.Errorf("第%d个公告的正文必须是字符串", i+1)
			}
		}
	}
	return nil
}

func getPublishTime(item map[string]interface{}) time.Time {
	if v, ok := item["publishDate"]; ok {
		if s, ok2 := v.(string); ok2 {
			if t, err := time.Parse(time.RFC3339, s); err == nil {
				return t
			}
		}
	}
	return time.Time{}
}

func GetAnnouncements() []map[string]interface{} {
	return GetAnnouncementsForLocale("")
}

func announcementSourceHash(item map[string]interface{}) string {
	sourceLocale, _ := item["locale"].(string)
	content, _ := item["content"].(string)
	extra, _ := item["extra"].(string)
	data, err := common.Marshal([]string{sourceLocale, content, extra})
	if err != nil {
		return ""
	}
	return fmt.Sprintf("%x", sha256.Sum256(data))
}

func selectAnnouncementLocale(item map[string]interface{}, requestedLocale string) {
	item["_source_content"] = item["content"]
	if extra, exists := item["extra"]; exists {
		item["_source_extra"] = extra
	}
	translations, _ := item["translations"].(map[string]interface{})
	sourceLocale, _ := item["locale"].(string)
	candidates := []string{requestedLocale}
	if requestedLocale == "zh-TW" {
		candidates = append(candidates, "zh-CN")
	}
	if requestedLocale != "en" {
		candidates = append(candidates, "en")
	}
	if sourceLocale != "" {
		candidates = append(candidates, sourceLocale)
	}
	for _, locale := range candidates {
		if locale == "" || locale == sourceLocale {
			continue
		}
		version, ok := translations[locale].(map[string]interface{})
		if !ok || version["source_hash"] != announcementSourceHash(item) {
			continue
		}
		content, ok := version["content"].(string)
		if !ok || content == "" {
			continue
		}
		item["content"] = content
		if extra, ok := version["extra"].(string); ok {
			item["extra"] = extra
		} else {
			delete(item, "extra")
		}
		item["locale"] = locale
		break
	}
	delete(item, "translations")
}

func GetAnnouncementsForLocale(locale string) []map[string]interface{} {
	list := getJSONList(GetConsoleSetting().Announcements)
	now := time.Now()
	published := list[:0]
	for _, item := range list {
		withdrawn, _ := item["withdrawn"].(bool)
		if withdrawn || getPublishTime(item).After(now) {
			continue
		}
		if date, ok := item["expiresAt"].(string); ok {
			expiry, err := time.Parse(time.RFC3339, date)
			if err == nil && !expiry.After(now) {
				continue
			}
		}
		if _, exists := item["importance"]; !exists {
			legacyType, _ := item["type"].(string)
			importance := legacyAnnouncementImportance[legacyType]
			if importance == 0 {
				importance = 1
			}
			item["importance"] = importance
		}
		selectAnnouncementLocale(item, locale)
		published = append(published, item)
	}
	sort.SliceStable(published, func(i, j int) bool {
		return getPublishTime(published[i]).After(getPublishTime(published[j]))
	})
	return published
}

func validateUptimeKumaGroups(groupsStr string) error {
	groups, err := parseJSONArray(groupsStr, "Uptime Kuma分组配置")
	if err != nil {
		return err
	}

	if len(groups) > 20 {
		return fmt.Errorf("Uptime Kuma分组数量不能超过20个")
	}

	nameSet := make(map[string]bool)

	for i, group := range groups {
		categoryName, ok := group["categoryName"].(string)
		if !ok || categoryName == "" {
			return fmt.Errorf("第%d个分组缺少分类名称字段", i+1)
		}
		if nameSet[categoryName] {
			return fmt.Errorf("第%d个分组的分类名称与其他分组重复", i+1)
		}
		nameSet[categoryName] = true
		urlStr, ok := group["url"].(string)
		if !ok || urlStr == "" {
			return fmt.Errorf("第%d个分组缺少URL字段", i+1)
		}
		slug, ok := group["slug"].(string)
		if !ok || slug == "" {
			return fmt.Errorf("第%d个分组缺少Slug字段", i+1)
		}
		description, ok := group["description"].(string)
		if !ok {
			description = ""
		}

		if err := validateURL(urlStr, i+1, "分组"); err != nil {
			return err
		}

		if len(categoryName) > 50 {
			return fmt.Errorf("第%d个分组的分类名称长度不能超过50字符", i+1)
		}
		if len(urlStr) > 500 {
			return fmt.Errorf("第%d个分组的URL长度不能超过500字符", i+1)
		}
		if len(slug) > 100 {
			return fmt.Errorf("第%d个分组的Slug长度不能超过100字符", i+1)
		}
		if len(description) > 200 {
			return fmt.Errorf("第%d个分组的描述长度不能超过200字符", i+1)
		}

		if !slugRegex.MatchString(slug) {
			return fmt.Errorf("第%d个分组的Slug只能包含字母、数字、下划线和连字符", i+1)
		}

		if err := checkDangerousContent(description, i+1, "分组"); err != nil {
			return err
		}
		if err := checkDangerousContent(categoryName, i+1, "分组"); err != nil {
			return err
		}
	}
	return nil
}

func GetUptimeKumaGroups() []map[string]interface{} {
	return getJSONList(GetConsoleSetting().UptimeKumaGroups)
}
