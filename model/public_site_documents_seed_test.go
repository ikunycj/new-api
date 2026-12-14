package model

import (
	"crypto/sha256"
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/text/language"
	"gorm.io/gorm"
)

func TestSeedPublicSiteDocuments(t *testing.T) {
	setupPostgresAnalyticsTestDB(t, &Option{}, &PublicSiteFile{}, &PublicSiteDocumentImage{})

	robots := PublicSiteFile{Name: "robots.txt", Path: "/robots.txt", Content: "User-agent: *\n"}
	require.NoError(t, CreatePublicSiteFile(&robots))
	require.NoError(t, seedPublicSiteDocuments(DB))

	docs, err := ListPublicSiteDocuments(PublicSiteDocumentOrder{
		Language: language.SimplifiedChinese, OtherCategory: "其他",
	})
	require.NoError(t, err)
	paths := make([]string, 0, len(docs))
	for _, doc := range docs {
		paths = append(paths, doc.Path)
	}
	assert.ElementsMatch(t, []string{
		"/docs", "/docs/quick-start", "/docs/client-models", "/docs/model-pricing",
		"/docs/referral-rewards", "/docs/error-self-check", "/docs/integrations",
		"/docs/tools/cc-switch", "/docs/tools/codex", "/docs/tools/claude-code",
		"/docs/tools/openclaw", "/docs/tools/hermes", "/docs/tools/opencode", "/docs/tools/gemini",
		"/docs/api/integration", "/docs/api/text-chat", "/docs/api/multimodal", "/docs/api/compatibility",
	}, paths)

	compatibility, err := GetPublicSiteDocument("/docs/api/compatibility")
	require.NoError(t, err)
	assert.Contains(t, compatibility.Content, "```bash\ncurl \"__NEW_API_SERVER_ADDRESS__/v1/responses\"")
	assert.Contains(t, compatibility.Content, `"input": "你好"`)

	codex, err := GetPublicSiteDocument("/docs/tools/codex")
	require.NoError(t, err)
	images, err := ListPublicSiteDocumentImages(codex.ID)
	require.NoError(t, err)
	var screenshotID int
	for _, image := range images {
		if image.Name == "codex-step-01-1520.76aec47a3542.webp" {
			screenshotID = image.ID
			break
		}
	}
	require.Positive(t, screenshotID)
	imageURL := fmt.Sprintf("/document-images/%d", screenshotID)
	assert.Contains(t, codex.Content, "[![Codex 官网]("+imageURL+")]("+imageURL+")")
	assert.NotContains(t, codex.Content, "./images/")
	screenshot, err := GetPublicSiteDocumentImage(screenshotID)
	require.NoError(t, err)
	assert.Equal(t, codex.ID, screenshot.FileID)
	assert.Equal(t, "image/webp", screenshot.ContentType)
	assert.Equal(t, "76aec47a3542b3d881689846a8c404bf7892731862cf0a7016590e62bfc63532", fmt.Sprintf("%x", sha256.Sum256(screenshot.Content)))

	home, err := GetPublicSiteFileByPath("/docs")
	require.NoError(t, err)
	home.Content = "# 管理员编辑后的文档首页"
	home.Category = "站点指南"
	home.Priority = 42
	require.NoError(t, UpdatePublicSiteFile(home))
	quickStart, err := GetPublicSiteFileByPath("/docs/quick-start")
	require.NoError(t, err)
	require.NoError(t, DeletePublicSiteFile(quickStart.ID))
	require.NoError(t, DB.AutoMigrate(&Setup{}))
	require.NoError(t, CheckSetup())

	storedHome, err := GetPublicSiteFileByPath(home.Path)
	require.NoError(t, err)
	assert.Equal(t, home, storedHome)
	_, err = GetPublicSiteFileByPath(quickStart.Path)
	assert.ErrorIs(t, err, gorm.ErrRecordNotFound)
	storedRobots, err := GetPublicSiteFileByPath(robots.Path)
	require.NoError(t, err)
	assert.Equal(t, &robots, storedRobots)
}
