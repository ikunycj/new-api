package model

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func TestDeletePublicSiteDocumentImageIsScopedToItsFile(t *testing.T) {
	setupPostgresAnalyticsTestDB(t, &PublicSiteFile{}, &PublicSiteDocumentImage{})

	files := []PublicSiteFile{
		{Name: "first.md", Path: "/first", Content: "# First"},
		{Name: "second.md", Path: "/second", Content: "# Second"},
	}
	require.NoError(t, DB.Create(&files).Error)
	images := []PublicSiteDocumentImage{
		{FileID: files[0].ID, Name: "first.png", ContentType: "image/png", Content: []byte("first")},
		{FileID: files[1].ID, Name: "second.png", ContentType: "image/png", Content: []byte("second")},
	}
	require.NoError(t, DB.Create(&images).Error)

	err := DeletePublicSiteDocumentImage(files[1].ID, images[0].ID)
	require.ErrorIs(t, err, gorm.ErrRecordNotFound)
	_, err = GetPublicSiteDocumentImage(images[0].ID)
	require.NoError(t, err)

	require.NoError(t, DeletePublicSiteDocumentImage(files[0].ID, images[0].ID))
	_, err = GetPublicSiteDocumentImage(images[0].ID)
	assert.ErrorIs(t, err, gorm.ErrRecordNotFound)
	_, err = GetPublicSiteDocumentImage(images[1].ID)
	assert.NoError(t, err)
}
