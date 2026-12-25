package model

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPricingGroupTranslationManagementTracksSourceChanges(t *testing.T) {
	setupPricingGroupDB(t)
	require.NoError(t, DB.AutoMigrate(&ContentTranslation{}))
	group := PricingGroup{Id: 1}
	require.NoError(t, DB.First(&group, group.Id).Error)
	translations, err := ListPricingGroupTranslations("en")
	require.NoError(t, err)
	var nameView PricingGroupTranslationView
	for _, item := range translations.Items {
		if item.ResourceID == "1" && item.Field == ContentFieldGroupName {
			nameView = item
			break
		}
	}
	assert.Equal(t, "unassigned", nameView.Status)
	require.NotEmpty(t, nameView.Revision)

	require.NoError(t, SavePricingGroupTranslationChanges(group.Id, ContentFieldGroupName, "zh-CN", nameView.Revision, map[string]PricingGroupTranslationChange{
		"en": {Action: "save", Value: "Standard", Method: ContentTranslationMethodManual},
	}))
	translations, err = ListPricingGroupTranslations("en")
	require.NoError(t, err)
	for _, item := range translations.Items {
		if item.ResourceID == "1" && item.Field == ContentFieldGroupName {
			assert.Equal(t, "synced", item.Status)
			assert.Equal(t, "Standard", item.Translations["en"].Value)
			nameView = item
		}
	}

	require.NoError(t, DB.Model(&PricingGroup{}).Where("id = ?", group.Id).Update("name", "标准线路新版").Error)
	translations, err = ListPricingGroupTranslations("en")
	require.NoError(t, err)
	for _, item := range translations.Items {
		if item.ResourceID == "1" && item.Field == ContentFieldGroupName {
			assert.Equal(t, "stale", item.Status)
			nameView = item
		}
	}
	require.Error(t, SavePricingGroupTranslationChanges(group.Id, ContentFieldGroupName, "en", nameView.Revision, nil))
	require.NoError(t, SavePricingGroupTranslationChanges(group.Id, ContentFieldGroupName, "zh-CN", nameView.Revision, map[string]PricingGroupTranslationChange{
		"en": {Action: "confirm"},
	}))
	translations, err = ListPricingGroupTranslations("en")
	require.NoError(t, err)
	for _, item := range translations.Items {
		if item.ResourceID == "1" && item.Field == ContentFieldGroupName {
			assert.Equal(t, "synced", item.Status)
			nameView = item
		}
	}
	require.NoError(t, SavePricingGroupTranslationChanges(group.Id, ContentFieldGroupName, "zh-CN", nameView.Revision, map[string]PricingGroupTranslationChange{
		"en": {Action: "delete"},
	}))
	translations, err = ListPricingGroupTranslations("en")
	require.NoError(t, err)
	for _, item := range translations.Items {
		if item.ResourceID == "1" && item.Field == ContentFieldGroupName {
			assert.Equal(t, "missing", item.Status)
		}
	}
}

func TestDeletePricingGroupRemovesContentTranslations(t *testing.T) {
	setupPricingGroupDB(t)
	require.NoError(t, DB.AutoMigrate(&ContentTranslation{}))
	require.NoError(t, DB.Create(&[]ContentTranslation{
		{ResourceType: ContentResourcePricingGroup, ResourceID: "1", Field: ContentFieldGroupName, Locale: "zh-CN", Method: contentTranslationMethodSource},
		{ResourceType: ContentResourcePricingGroup, ResourceID: "1", Field: ContentFieldGroupName, Locale: "en", Method: ContentTranslationMethodManual, Value: "Standard"},
	}).Error)

	_, err := DeletePricingGroup(1)
	require.NoError(t, err)
	var count int64
	require.NoError(t, DB.Model(&ContentTranslation{}).Where("resource_type = ? AND resource_id = ?", ContentResourcePricingGroup, "1").Count(&count).Error)
	assert.Zero(t, count)
}
