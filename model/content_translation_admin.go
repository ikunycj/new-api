package model

import (
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/setting/ratio_setting"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const contentTranslationMethodSource = "source"

type PricingGroupTranslationView struct {
	ResourceType string                                    `json:"resource_type"`
	ResourceID   string                                    `json:"resource_id"`
	Field        string                                    `json:"field"`
	Label        string                                    `json:"label"`
	Value        string                                    `json:"value"`
	SourceLocale string                                    `json:"source_locale"`
	Locale       string                                    `json:"locale"`
	Status       string                                    `json:"status"`
	Revision     string                                    `json:"revision"`
	Translations map[string]PricingGroupTranslationVersion `json:"translations"`
}

type PricingGroupTranslationVersion struct {
	Value      string `json:"value"`
	Method     string `json:"method"`
	Status     string `json:"status"`
	SourceHash string `json:"source_hash"`
}

type PricingGroupTranslationList struct {
	Items  []PricingGroupTranslationView `json:"items"`
	Total  int                           `json:"total"`
	Counts map[string]int                `json:"counts"`
}

func pricingGroupTranslationSource(group PricingGroup, field string) (string, error) {
	return pricingGroupSourceValue(&group, field)
}

func pricingGroupTranslationRevision(sourceLocale, field, source string, rows []ContentTranslation) (string, error) {
	sort.Slice(rows, func(i, j int) bool { return rows[i].Locale < rows[j].Locale })
	versions := make([][]any, 0, len(rows))
	for _, row := range rows {
		versions = append(versions, []any{row.Locale, row.Method, row.Value, row.SourceHash, row.UpdatedAt})
	}
	bytes, err := common.Marshal([]any{sourceLocale, field, source, versions})
	if err != nil {
		return "", err
	}
	return ContentSourceHash(sourceLocale, field, string(bytes))
}

func ListPricingGroupTranslations(locale string) (*PricingGroupTranslationList, error) {
	locale, err := NormalizeContentLocale(locale)
	if err != nil {
		return nil, err
	}
	if locale == "" {
		locale = "en"
	}
	var groups []PricingGroup
	if err := DB.Order("sort_order ASC, id ASC").Find(&groups).Error; err != nil {
		return nil, err
	}
	var rows []ContentTranslation
	if err := DB.Where("resource_type = ?", ContentResourcePricingGroup).Find(&rows).Error; err != nil {
		return nil, err
	}
	type resourceField struct {
		id    int
		field string
	}
	byField := make(map[resourceField][]ContentTranslation)
	for _, row := range rows {
		id, parseErr := strconv.Atoi(row.ResourceID)
		if parseErr != nil {
			continue
		}
		key := resourceField{id: id, field: row.Field}
		byField[key] = append(byField[key], row)
	}
	fields := ListContentTranslationFields()
	result := &PricingGroupTranslationList{Items: make([]PricingGroupTranslationView, 0, len(groups)*len(fields)), Counts: map[string]int{}}
	for _, group := range groups {
		for _, field := range fields {
			if field.ResourceType != ContentResourcePricingGroup {
				continue
			}
			source, sourceErr := pricingGroupTranslationSource(group, field.Field)
			if sourceErr != nil || strings.TrimSpace(source) == "" {
				continue
			}
			fieldRows := byField[resourceField{id: group.Id, field: field.Field}]
			view := PricingGroupTranslationView{ResourceType: ContentResourcePricingGroup, ResourceID: strconv.Itoa(group.Id), Field: field.Field, Label: field.Label, Value: source, Locale: locale, Translations: make(map[string]PricingGroupTranslationVersion)}
			for _, row := range fieldRows {
				if row.Method == contentTranslationMethodSource {
					view.SourceLocale = row.Locale
				}
			}
			expectedHash, hashErr := ContentSourceHash(view.SourceLocale, field.Field, source)
			if hashErr != nil {
				return nil, hashErr
			}
			for _, row := range fieldRows {
				if row.Method == contentTranslationMethodSource {
					continue
				}
				status := "synced"
				if row.Value == "" {
					status = "review"
				} else if row.SourceHash != expectedHash {
					status = "stale"
				}
				view.Translations[row.Locale] = PricingGroupTranslationVersion{Value: row.Value, Method: row.Method, Status: status, SourceHash: row.SourceHash}
			}
			switch {
			case view.SourceLocale == "":
				view.Status = "unassigned"
			case view.SourceLocale == locale:
				view.Status = "source"
			default:
				version, ok := view.Translations[locale]
				if !ok {
					view.Status = "missing"
				} else {
					view.Status = version.Status
				}
			}
			view.Revision, err = pricingGroupTranslationRevision(view.SourceLocale, field.Field, source, fieldRows)
			if err != nil {
				return nil, err
			}
			result.Items = append(result.Items, view)
			result.Counts[view.Status]++
		}
	}
	result.Total = len(result.Items)
	return result, nil
}

type PricingGroupTranslationChange struct {
	Action string `json:"action"`
	Value  string `json:"value"`
	Method string `json:"method"`
}

func SavePricingGroupTranslationChanges(id int, field, sourceLocale, revision string, changes map[string]PricingGroupTranslationChange) error {
	if id <= 0 {
		return errors.New("pricing group id must be positive")
	}
	if !IsRegisteredContentTranslationField(ContentResourcePricingGroup, field) {
		return fmt.Errorf("field %q is not translatable", field)
	}
	sourceLocale, err := NormalizeContentLocale(sourceLocale)
	if err != nil || sourceLocale == "" {
		return errors.New("source locale is required")
	}
	for locale := range changes {
		if _, err := NormalizeContentLocale(locale); err != nil || locale == "" || locale == sourceLocale {
			return fmt.Errorf("invalid translation target locale %q", locale)
		}
	}
	err = DB.Transaction(func(tx *gorm.DB) error {
		var group PricingGroup
		if err := lockForUpdate(tx).First(&group, id).Error; err != nil {
			return err
		}
		source, err := pricingGroupTranslationSource(group, field)
		if err != nil {
			return err
		}
		resourceID := strconv.Itoa(id)
		var rows []ContentTranslation
		if err := tx.Where("resource_type = ? AND resource_id = ? AND field = ?", ContentResourcePricingGroup, resourceID, field).Find(&rows).Error; err != nil {
			return err
		}
		oldSourceLocale := ""
		hasTranslations := false
		for _, row := range rows {
			if row.Method == contentTranslationMethodSource {
				oldSourceLocale = row.Locale
			} else {
				hasTranslations = true
			}
		}
		currentRevision, err := pricingGroupTranslationRevision(oldSourceLocale, field, source, rows)
		if err != nil {
			return err
		}
		if revision == "" || revision != currentRevision {
			return errors.New("翻译内容已发生变化，请刷新后重试")
		}
		if oldSourceLocale != "" && oldSourceLocale != sourceLocale && hasTranslations {
			return errors.New("已有译文时不能直接更改原文语言")
		}
		if oldSourceLocale != "" && oldSourceLocale != sourceLocale {
			if err := tx.Where("resource_type = ? AND resource_id = ? AND field = ? AND locale = ? AND method = ?", ContentResourcePricingGroup, resourceID, field, oldSourceLocale, contentTranslationMethodSource).Delete(&ContentTranslation{}).Error; err != nil {
				return err
			}
		}
		now := time.Now().Unix()
		sourceHash, err := ContentSourceHash(sourceLocale, field, source)
		if err != nil {
			return err
		}
		marker := ContentTranslation{ResourceType: ContentResourcePricingGroup, ResourceID: resourceID, Field: field, Locale: sourceLocale, Method: contentTranslationMethodSource, Value: "", SourceHash: sourceHash, UpdatedAt: now}
		if err := tx.Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "resource_type"}, {Name: "resource_id"}, {Name: "field"}, {Name: "locale"}}, DoUpdates: clause.AssignmentColumns([]string{"method", "value", "source_hash", "updated_at"})}).Create(&marker).Error; err != nil {
			return err
		}
		for locale, change := range changes {
			switch change.Action {
			case "save", "confirm":
				value, method := strings.TrimSpace(change.Value), change.Method
				if change.Action == "confirm" {
					for _, row := range rows {
						if row.Locale == locale && row.Method != contentTranslationMethodSource {
							value, method = row.Value, row.Method
							break
						}
					}
				}
				if value == "" {
					return fmt.Errorf("%s 翻译内容不能为空", locale)
				}
				maxLength := ratio_setting.MaxPricingGroupRemarkLength
				if field == ContentFieldGroupName {
					maxLength = ratio_setting.MaxPricingGroupDisplayNameLength
				}
				if utf8.RuneCountInString(value) > maxLength {
					return fmt.Errorf("%s 翻译内容不能超过 %d 个字符", locale, maxLength)
				}
				if method == "" {
					method = ContentTranslationMethodManual
				}
				if method != ContentTranslationMethodManual && method != ContentTranslationMethodAIAccepted {
					return fmt.Errorf("unsupported translation method %q", method)
				}
				row := ContentTranslation{ResourceType: ContentResourcePricingGroup, ResourceID: resourceID, Field: field, Locale: locale, Method: method, Value: value, SourceHash: sourceHash, UpdatedAt: now}
				if err := tx.Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "resource_type"}, {Name: "resource_id"}, {Name: "field"}, {Name: "locale"}}, DoUpdates: clause.AssignmentColumns([]string{"method", "value", "source_hash", "updated_at"})}).Create(&row).Error; err != nil {
					return err
				}
			case "delete":
				if err := tx.Where("resource_type = ? AND resource_id = ? AND field = ? AND locale = ? AND method <> ?", ContentResourcePricingGroup, resourceID, field, locale, contentTranslationMethodSource).Delete(&ContentTranslation{}).Error; err != nil {
					return err
				}
			default:
				return fmt.Errorf("unsupported translation action %q", change.Action)
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	return RefreshContentTranslationCache()
}
