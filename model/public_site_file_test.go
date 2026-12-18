package model

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/text/language"
	"gorm.io/gorm"
)

func TestValidatePublicSiteFilePath(t *testing.T) {
	cases := []struct {
		path  string
		valid bool
	}{
		{"/robots.txt", true},
		{"/docs/Guide-v1.2.md", true},
		{"/.well-known/agent.json", true},
		{"/.well-known/agent", true},
		{"/api-guide", true},
		{"/文档/使用指南", true},
		{"/docs/quick start", true},
		{"robots.txt", false},
		{"//robots.txt", false},
		{"/docs/../robots.txt", false},
		{"/docs/./robots.txt", false},
		{"/docs//guide.md", false},
		{"/docs/guide.md/", false},
		{"/docs/guide", true},
		{"/docs/guide.", true},
		{"/docs/story%2Fchapter.md", false},
		{"/robots.txt?hidden=false", false},
		{"/robots.txt#section.md", false},
		{"/api/option.json", false},
		{"/v1beta/routes.json", false},
		{"/sign-in", false},
		{"/agent/system-info", false},
		{"/WALLET", false},
		{"/docs/quick-start", true},
		{"/docs", true},
		{"/Docs", false},
		{"/docs/ai-model", false},
		{"/static/docs/manifest.json", false},
		{"/fast/mj/image/example.png", false},
		{"/pricing/model.v1", false},
		{"/favicon.png", false},
		{"/index.html", false},
	}
	for _, tc := range cases {
		t.Run(tc.path, func(t *testing.T) {
			assert.Equal(t, tc.valid, ValidatePublicSiteFilePath(tc.path) == nil)
		})
	}
}

func TestPublicSiteFileStorage(t *testing.T) {
	setupPostgresAnalyticsTestDB(t, &PublicSiteFile{})
	const robotsPath = "/robots.txt"
	files, err := ListPublicSiteFiles()
	require.NoError(t, err)
	assert.Empty(t, files)
	file := PublicSiteFile{Name: "robots.txt", Path: robotsPath, Content: "User-agent: *\n"}
	require.NoError(t, CreatePublicSiteFile(&file))
	require.Positive(t, file.ID)
	assert.ErrorIs(t, DB.Transaction(func(_ *gorm.DB) error {
		return CreatePublicSiteFile(&PublicSiteFile{Name: "other.txt", Path: robotsPath})
	}), ErrPublicSiteFilePathTaken)

	require.NoError(t, UpdatePublicSiteFileVisibility(file.ID, true))
	file.Name, file.Path, file.Content = "guide.md", "/docs/guide", ""
	require.NoError(t, UpdatePublicSiteFile(&file))
	_, err = GetPublicSiteFileByPath(robotsPath)
	assert.ErrorIs(t, err, gorm.ErrRecordNotFound)
	stored, err := GetPublicSiteFileByPath(file.Path)
	require.NoError(t, err)
	file.Hidden = true
	assert.Equal(t, file, *stored)
	require.NoError(t, UpdatePublicSiteFileVisibility(file.ID, false))
	files, err = ListPublicSiteFiles()
	require.NoError(t, err)
	file.Hidden = false
	assert.Equal(t, []PublicSiteFile{file}, files)
	require.NoError(t, DeletePublicSiteFile(file.ID))
	_, err = GetPublicSiteFileByPath(file.Path)
	assert.ErrorIs(t, err, gorm.ErrRecordNotFound)
}

func TestListPublicSiteFilesPage(t *testing.T) {
	setupPostgresAnalyticsTestDB(t, &PublicSiteFile{})
	order := PublicSiteDocumentOrder{
		Language:      language.SimplifiedChinese,
		OtherCategory: "其他",
	}
	for _, file := range []PublicSiteFile{
		{Name: "alpha.md", Path: "/alpha", Content: "alpha", Category: "API 集成", Priority: 4, ShowInDocs: true},
		{Name: "beta.txt", Path: "/route-beta", Content: "beta", Category: "API 集成", Priority: 4, ShowInDocs: true},
		{Name: "beta.md", Path: "/route-beta-2", Content: "beta", Category: "API 集成", Priority: 4, ShowInDocs: true},
		{Name: "beta.md", Path: "/route-beta-1", Content: "beta", Category: "API 集成", Priority: 4, ShowInDocs: true},
		{Name: "hidden.md", Path: "/hidden", Content: "hidden", Category: "API 集成", Priority: 999, Hidden: true, ShowInDocs: true},
		{Name: "a-low.md", Path: "/ali-low", Content: "low", Category: "阿里", Priority: 1, ShowInDocs: true},
		{Name: "z-high.md", Path: "/ali-high", Content: "high", Category: "阿里", Priority: 3, ShowInDocs: true},
		{Name: "not-in-docs.md", Path: "/not-in-docs", Content: "not listed", Priority: 100},
		{Name: "gamma.json", Path: "/special-gamma", Content: "gamma", Priority: 0, ShowInDocs: true},
		{Name: "zulu.md", Path: "/other-zulu", Content: "zulu", Category: "其他", Priority: 99, ShowInDocs: true},
		{Name: "alpha.md", Path: "/other-alpha", Content: "alpha", Priority: 7, ShowInDocs: true},
		{Name: "same.md", Path: "/route-z", Content: "same", Priority: 7, ShowInDocs: true},
		{Name: "same.md", Path: "/route-a", Content: "same", Category: "其他", Priority: 7, ShowInDocs: true},
		{Name: "epsilon.md", Path: "/other-low", Content: "low", Category: "其他", Priority: 0, ShowInDocs: true},
	} {
		require.NoError(t, CreatePublicSiteFile(&file))
	}

	expectedPaths := []string{
		"/hidden", "/alpha", "/route-beta-1", "/route-beta-2", "/route-beta",
		"/ali-high", "/ali-low",
		"/not-in-docs", "/other-zulu", "/other-alpha", "/route-a", "/route-z", "/other-low", "/special-gamma",
	}
	for page, expected := range [][]string{
		expectedPaths[0:3],
		expectedPaths[3:6],
		expectedPaths[6:9],
		expectedPaths[9:12],
		expectedPaths[12:14],
	} {
		files, total, err := ListPublicSiteFilesPage("", page*3, 3, order)
		require.NoError(t, err)
		assert.Equal(t, int64(len(expectedPaths)), total)
		require.Len(t, files, len(expected))
		for i, file := range files {
			assert.Equal(t, expected[i], file.Path)
		}
	}

	files, total, err := ListPublicSiteFilesPage("api", 0, 1, order)
	require.NoError(t, err)
	assert.Equal(t, int64(5), total)
	require.Len(t, files, 1)
	assert.Equal(t, "/hidden", files[0].Path)

	files, total, err = ListPublicSiteFilesPage("BETA.TXT", 0, 10, order)
	require.NoError(t, err)
	assert.Equal(t, int64(1), total)
	require.Len(t, files, 1)
	assert.Equal(t, "beta.txt", files[0].Name)

	files, total, err = ListPublicSiteFilesPage("special-gamma", 0, 10, order)
	require.NoError(t, err)
	assert.Equal(t, int64(1), total)
	require.Len(t, files, 1)
	assert.Equal(t, "/special-gamma", files[0].Path)

	files, total, err = ListPublicSiteFilesPage("其他", 0, 10, order)
	require.NoError(t, err)
	assert.Equal(t, int64(7), total)
	require.Len(t, files, 7)
	assert.Equal(t, []string{
		"/not-in-docs", "/other-zulu", "/other-alpha", "/route-a", "/route-z", "/other-low", "/special-gamma",
	}, []string{
		files[0].Path, files[1].Path, files[2].Path, files[3].Path, files[4].Path, files[5].Path, files[6].Path,
	})

	documents, err := ListPublicSiteDocuments(order)
	require.NoError(t, err)
	documentPaths := make([]string, 0, len(documents))
	for _, document := range documents {
		documentPaths = append(documentPaths, document.Path)
	}
	assert.Equal(t, []string{
		"/alpha", "/route-beta-1", "/route-beta-2", "/route-beta",
		"/ali-high", "/ali-low",
		"/other-zulu", "/other-alpha", "/route-a", "/route-z", "/other-low", "/special-gamma",
	}, documentPaths)
}

func TestSeedPublicSiteDocumentsPreservesExistingFiles(t *testing.T) {
	setupPostgresAnalyticsTestDB(t, &Option{}, &PublicSiteFile{}, &PublicSiteDocumentImage{})
	existing := PublicSiteFile{
		Name: "local.md", Path: "/docs/quick-start", Content: "# Customized guide", Hidden: true,
	}
	require.NoError(t, CreatePublicSiteFile(&existing))
	require.NoError(t, seedPublicSiteDocuments(DB))

	unchanged, err := GetPublicSiteFileByPath(existing.Path)
	require.NoError(t, err)
	assert.Equal(t, existing, *unchanged)
}
