package model

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/setting/ratio_setting"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const (
	ContentResourcePricingGroup        = "pricing_group"
	ContentFieldGroupName              = "name"
	ContentFieldGroupDescription       = "description"
	ContentTranslationMethodManual     = "manual"
	ContentTranslationMethodAIAccepted = "ai_accepted"
)

type ContentTranslation struct {
	ID           uint
	ResourceType string `gorm:"size:64;not null;uniqueIndex:idx_content_translation_identity,priority:1"`
	ResourceID   string `gorm:"size:128;not null;uniqueIndex:idx_content_translation_identity,priority:2"`
	Field        string `gorm:"size:64;not null;uniqueIndex:idx_content_translation_identity,priority:3"`
	Locale       string `gorm:"size:16;not null;uniqueIndex:idx_content_translation_identity,priority:4"`
	Method       string `gorm:"size:16;not null"`
	Value        string `gorm:"type:text;not null"`
	SourceHash   string `gorm:"size:64;not null"`
	CreatedAt    int64
	UpdatedAt    int64
}

type ContentTranslationField struct {
	ResourceType string
	Field        string
	Label        string
}

type contentTranslationIdentity struct {
	resourceType string
	resourceID   string
	field        string
	locale       string
}

type contentTranslationFieldIdentity struct {
	resourceType string
	resourceID   string
	field        string
}

type contentTranslationSnapshot struct {
	translations map[contentTranslationIdentity]ContentTranslation
	sourceLocale map[contentTranslationFieldIdentity]string
}

var contentTranslationCache atomic.Pointer[contentTranslationSnapshot]

func init() {
	contentTranslationCache.Store(&contentTranslationSnapshot{
		translations: map[contentTranslationIdentity]ContentTranslation{},
		sourceLocale: map[contentTranslationFieldIdentity]string{},
	})
}

func (ContentTranslation) TableName() string { return "content_translations" }

func ListContentTranslationFields() []ContentTranslationField {
	return []ContentTranslationField{
		{ResourceType: "site", Field: "SystemName", Label: "站点名称"},
		{ResourceType: "site", Field: "Footer", Label: "页脚"},
		{ResourceType: "site", Field: "About", Label: "关于"},
		{ResourceType: "site", Field: "HomePageContent", Label: "首页内容"},
		{ResourceType: "site", Field: "CustomerService", Label: "客服说明"},
		{ResourceType: ContentResourcePricingGroup, Field: ContentFieldGroupName, Label: "分组名称"},
		{ResourceType: ContentResourcePricingGroup, Field: ContentFieldGroupDescription, Label: "分组备注"},
	}
}

func IsRegisteredContentTranslationField(resourceType, field string) bool {
	return isRegisteredContentTranslationField(resourceType, field)
}

func isRegisteredContentTranslationField(resourceType, field string) bool {
	for _, item := range ListContentTranslationFields() {
		if item.ResourceType == resourceType && item.Field == field {
			return true
		}
	}
	return false
}

var supportedContentLocales = map[string]struct{}{
	"zh-CN": {}, "zh-TW": {}, "en": {}, "fr": {}, "ru": {}, "ja": {}, "vi": {},
}

func NormalizeContentLocale(locale string) (string, error) {
	locale = strings.TrimSpace(locale)
	if locale == "" {
		return "", nil
	}
	if _, ok := supportedContentLocales[locale]; !ok {
		return "", fmt.Errorf("unsupported content locale %q", locale)
	}
	return locale, nil
}

func ContentSourceHash(sourceLocale, field, value string) (string, error) {
	data, err := common.Marshal([]string{sourceLocale, field, value})
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:]), nil
}

type PricingGroupTranslation struct {
	Name        string
	Description string
}

func RefreshContentTranslationCache() error {
	if DB == nil || !DB.Migrator().HasTable(&ContentTranslation{}) {
		contentTranslationCache.Store(&contentTranslationSnapshot{
			translations: map[contentTranslationIdentity]ContentTranslation{},
			sourceLocale: map[contentTranslationFieldIdentity]string{},
		})
		return nil
	}
	var rows []ContentTranslation
	if err := DB.Find(&rows).Error; err != nil {
		return err
	}
	snapshot := &contentTranslationSnapshot{
		translations: make(map[contentTranslationIdentity]ContentTranslation, len(rows)),
		sourceLocale: make(map[contentTranslationFieldIdentity]string),
	}
	for _, row := range rows {
		fieldIdentity := contentTranslationFieldIdentity{row.ResourceType, row.ResourceID, row.Field}
		if row.Method == "source" {
			snapshot.sourceLocale[fieldIdentity] = row.Locale
			continue
		}
		identity := contentTranslationIdentity{row.ResourceType, row.ResourceID, row.Field, row.Locale}
		snapshot.translations[identity] = row
	}
	contentTranslationCache.Store(snapshot)
	return nil
}

func GetLocalizedContent(resourceType, resourceID, field, sourceValue, locale string) string {
	locale, err := NormalizeContentLocale(locale)
	if err != nil || locale == "" || !IsRegisteredContentTranslationField(resourceType, field) {
		return sourceValue
	}
	snapshot := contentTranslationCache.Load()
	if snapshot == nil {
		return sourceValue
	}
	fieldIdentity := contentTranslationFieldIdentity{resourceType, resourceID, field}
	sourceLocale := snapshot.sourceLocale[fieldIdentity]
	if sourceLocale == "" || locale == sourceLocale {
		return sourceValue
	}
	identity := contentTranslationIdentity{resourceType, resourceID, field, locale}
	translation, ok := snapshot.translations[identity]
	if !ok {
		return sourceValue
	}
	currentHash, err := ContentSourceHash(sourceLocale, field, sourceValue)
	if err != nil || currentHash != translation.SourceHash {
		return sourceValue
	}
	return translation.Value
}

func GetContentSource(resourceType, resourceID, field string) (string, bool) {
	if !IsRegisteredContentTranslationField(resourceType, field) {
		return "", false
	}
	switch resourceType {
	case "site":
		common.OptionMapRWMutex.RLock()
		defer common.OptionMapRWMutex.RUnlock()
		if resourceID != "main" {
			return "", false
		}
		value, ok := common.OptionMap[field]
		return value, ok && strings.TrimSpace(value) != ""
	case ContentResourcePricingGroup:
		id, err := strconv.Atoi(resourceID)
		if err != nil || id <= 0 || strconv.Itoa(id) != resourceID {
			return "", false
		}
		if field == ContentFieldGroupName {
			value := ratio_setting.GetPricingGroupDisplayNameOrName(resourceID)
			return value, strings.TrimSpace(value) != ""
		}
		if field == ContentFieldGroupDescription {
			value := ratio_setting.GetPricingGroupRemark(resourceID)
			return value, strings.TrimSpace(value) != ""
		}
	}
	return "", false
}

func SaveContentSourceLocale(resourceType, resourceID, field, locale string) error {
	if !IsRegisteredContentTranslationField(resourceType, field) {
		return fmt.Errorf("field %q is not translatable for %s", field, resourceType)
	}
	locale, err := NormalizeContentLocale(locale)
	if err != nil || locale == "" {
		if err != nil {
			return err
		}
		return errors.New("source locale is required")
	}
	source, ok := GetContentSource(resourceType, resourceID, field)
	if !ok {
		return errors.New("translation source content was not found or is empty")
	}
	sourceHash, err := ContentSourceHash(locale, field, source)
	if err != nil {
		return err
	}
	if err := DB.Transaction(func(tx *gorm.DB) error {
		var current ContentTranslation
		findErr := tx.Where("resource_type = ? AND resource_id = ? AND field = ? AND method = 'source'", resourceType, resourceID, field).First(&current).Error
		if findErr == nil && current.Locale != locale {
			var count int64
			if err := tx.Model(&ContentTranslation{}).
				Where("resource_type = ? AND resource_id = ? AND field = ? AND method <> 'source'", resourceType, resourceID, field).
				Count(&count).Error; err != nil {
				return err
			}
			if count > 0 {
				return errors.New("source locale cannot change while translations exist")
			}
		} else if findErr != nil && !errors.Is(findErr, gorm.ErrRecordNotFound) {
			return findErr
		}
		row := ContentTranslation{
			ResourceType: resourceType, ResourceID: resourceID, Field: field,
			Locale: locale, Method: "source", Value: "", SourceHash: sourceHash,
			UpdatedAt: time.Now().Unix(),
		}
		if err := tx.Clauses(clause.OnConflict{
			Columns:     []clause.Column{{Name: "resource_type"}, {Name: "resource_id"}, {Name: "field"}},
			TargetWhere: clause.Where{Exprs: []clause.Expression{clause.Expr{SQL: "method = 'source'"}}},
			DoUpdates:   clause.AssignmentColumns([]string{"locale", "value", "source_hash", "updated_at"}),
		}).Create(&row).Error; err != nil {
			return err
		}
		return nil
	}); err != nil {
		return err
	}
	return RefreshContentTranslationCache()
}

func SaveContentTranslation(resourceType, resourceID, field, locale, value, method string) error {
	if !IsRegisteredContentTranslationField(resourceType, field) {
		return fmt.Errorf("field %q is not translatable for %s", field, resourceType)
	}
	locale, err := NormalizeContentLocale(locale)
	if err != nil || locale == "" {
		if err != nil {
			return err
		}
		return errors.New("translation locale is required")
	}
	if method == "" {
		method = ContentTranslationMethodManual
	}
	if method != ContentTranslationMethodManual && method != ContentTranslationMethodAIAccepted {
		return fmt.Errorf("unsupported translation method %q", method)
	}
	value = strings.TrimSpace(value)
	if value == "" {
		return DeleteContentTranslation(resourceType, resourceID, field, locale)
	}
	snapshot := contentTranslationCache.Load()
	sourceLocale := snapshot.sourceLocale[contentTranslationFieldIdentity{resourceType, resourceID, field}]
	if sourceLocale == "" {
		return errors.New("translation source locale is not configured")
	}
	if locale == sourceLocale {
		return errors.New("source locale cannot be saved as a translation")
	}
	source, ok := GetContentSource(resourceType, resourceID, field)
	if !ok {
		return errors.New("translation source content was not found or is empty")
	}
	sourceHash, err := ContentSourceHash(sourceLocale, field, source)
	if err != nil {
		return err
	}
	if err := DB.Transaction(func(tx *gorm.DB) error {
		row := ContentTranslation{
			ResourceType: resourceType, ResourceID: resourceID, Field: field, Locale: locale,
			Method: method, Value: value, SourceHash: sourceHash, UpdatedAt: time.Now().Unix(),
		}
		if err := tx.Clauses(clause.OnConflict{
			Columns:   []clause.Column{{Name: "resource_type"}, {Name: "resource_id"}, {Name: "field"}, {Name: "locale"}},
			DoUpdates: clause.AssignmentColumns([]string{"method", "value", "source_hash", "updated_at"}),
		}).Create(&row).Error; err != nil {
			return err
		}
		return nil
	}); err != nil {
		return err
	}
	return RefreshContentTranslationCache()
}

func DeleteContentTranslation(resourceType, resourceID, field, locale string) error {
	if !IsRegisteredContentTranslationField(resourceType, field) {
		return fmt.Errorf("field %q is not translatable for %s", field, resourceType)
	}
	locale, err := NormalizeContentLocale(locale)
	if err != nil || locale == "" {
		if err != nil {
			return err
		}
		return errors.New("translation locale is required")
	}
	if err := DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("resource_type = ? AND resource_id = ? AND field = ? AND locale = ? AND method <> 'source'", resourceType, resourceID, field, locale).Delete(&ContentTranslation{}).Error; err != nil {
			return err
		}
		return nil
	}); err != nil {
		return err
	}
	return RefreshContentTranslationCache()
}

func GetPricingGroupTranslations(locale string, ids []int) (map[int]PricingGroupTranslation, error) {
	locale, err := NormalizeContentLocale(locale)
	if err != nil {
		return nil, err
	}
	result := make(map[int]PricingGroupTranslation)
	if locale == "" || len(ids) == 0 {
		return result, nil
	}
	for _, id := range ids {
		resourceID := strconv.Itoa(id)
		groupName := ratio_setting.GetPricingGroupDisplayNameOrName(resourceID)
		groupRemark := ratio_setting.GetPricingGroupRemark(resourceID)
		translation := PricingGroupTranslation{}
		translation.Name = GetLocalizedContent(ContentResourcePricingGroup, resourceID, ContentFieldGroupName, groupName, locale)
		translation.Description = GetLocalizedContent(ContentResourcePricingGroup, resourceID, ContentFieldGroupDescription, groupRemark, locale)
		if translation.Name != groupName || translation.Description != groupRemark {
			result[id] = translation
		}
	}
	return result, nil
}

func stringIDs(ids []int) []string {
	values := make([]string, len(ids))
	for i, id := range ids {
		values[i] = strconv.Itoa(id)
	}
	return values
}

func pricingGroupSourceValue(group *PricingGroup, field string) (string, error) {
	switch field {
	case ContentFieldGroupName:
		return group.Name, nil
	case ContentFieldGroupDescription:
		return group.Description, nil
	default:
		return "", fmt.Errorf("field %q is not translatable for pricing groups", field)
	}
}

func SavePricingGroupTranslation(id int, field, locale, value, method string) (*ContentTranslation, error) {
	if id <= 0 {
		return nil, errors.New("pricing group id must be positive")
	}
	if !isRegisteredContentTranslationField(ContentResourcePricingGroup, field) {
		return nil, fmt.Errorf("field %q is not translatable", field)
	}
	locale, err := NormalizeContentLocale(locale)
	if err != nil {
		return nil, err
	}
	if locale == "" {
		return nil, errors.New("translation locale is required")
	}
	if method == "" {
		method = ContentTranslationMethodManual
	}
	if method != ContentTranslationMethodManual && method != ContentTranslationMethodAIAccepted {
		return nil, fmt.Errorf("unsupported translation method %q", method)
	}
	value = strings.TrimSpace(value)
	var saved ContentTranslation
	err = DB.Transaction(func(tx *gorm.DB) error {
		var group PricingGroup
		if err := tx.First(&group, id).Error; err != nil {
			return err
		}
		source, err := pricingGroupSourceValue(&group, field)
		if err != nil {
			return err
		}
		if value == "" {
			return tx.Where("resource_type = ? AND resource_id = ? AND field = ? AND locale = ?", ContentResourcePricingGroup, strconv.Itoa(id), field, locale).Delete(&ContentTranslation{}).Error
		}
		sourceLocale := contentTranslationCache.Load().sourceLocale[contentTranslationFieldIdentity{ContentResourcePricingGroup, strconv.Itoa(id), field}]
		if sourceLocale == "" {
			return errors.New("translation source locale is not configured")
		}
		if locale == sourceLocale {
			return errors.New("source locale cannot be saved as a translation")
		}
		sourceHash, err := ContentSourceHash(sourceLocale, field, source)
		if err != nil {
			return err
		}
		saved = ContentTranslation{
			ResourceType: ContentResourcePricingGroup,
			ResourceID:   strconv.Itoa(id), Field: field, Locale: locale,
			Method: method, Value: value, SourceHash: sourceHash,
			UpdatedAt: time.Now().Unix(),
		}
		if err := tx.Clauses(clause.OnConflict{
			Columns:   []clause.Column{{Name: "resource_type"}, {Name: "resource_id"}, {Name: "field"}, {Name: "locale"}},
			DoUpdates: clause.AssignmentColumns([]string{"method", "value", "source_hash", "updated_at"}),
		}).Create(&saved).Error; err != nil {
			return err
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	if err := RefreshContentTranslationCache(); err != nil {
		return nil, err
	}
	return &saved, nil
}

func DeletePricingGroupTranslation(id int, field, locale string) error {
	locale, err := NormalizeContentLocale(locale)
	if err != nil {
		return err
	}
	if !isRegisteredContentTranslationField(ContentResourcePricingGroup, field) {
		return fmt.Errorf("field %q is not translatable", field)
	}
	if err := DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("resource_type = ? AND resource_id = ? AND field = ? AND locale = ?", ContentResourcePricingGroup, strconv.Itoa(id), field, locale).Delete(&ContentTranslation{}).Error; err != nil {
			return err
		}
		return nil
	}); err != nil {
		return err
	}
	return RefreshContentTranslationCache()
}
