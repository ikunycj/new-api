package router

import (
	"bytes"
	"fmt"
	"image"
	"image/png"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/i18n"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/setting/system_setting"
	"github.com/gin-contrib/sessions"
	"github.com/gin-contrib/sessions/cookie"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func TestPublicSiteFileRepresentation(t *testing.T) {
	markdown := "# API guide\n\n| Model | Protocol |\n| --- | --- |\n| Example | HTTP |\n\n## Sizing {#size style=\"position:fixed\"}\n\n<script>alert(1)</script>"
	html := `<div style="color:red">Notice</div>`
	for _, tt := range []struct {
		name        string
		fileName    string
		method      string
		url         string
		content     string
		contentType string
		body        string
	}{
		{"crawler rules", "robots.txt", http.MethodGet, "/robots.txt", "User-agent: *\n", "text/plain", "User-agent: *\n"},
		{"sitemap", "sitemap.xml", http.MethodGet, "/sitemap.xml", "<urlset/>", "application/xml", "<urlset/>"},
		{"JSON", "openapi.json", http.MethodGet, "/openapi.json", "{}", "application/json", "{}"},
		{"standalone HTML", "notice.HTML", http.MethodGet, "/notice", html, "text/html", html},
		{"raw HTML", "notice.html", http.MethodGet, "/notice?raw=1", html, "text/plain", html},
		{"HTML headers", "notice.html", http.MethodHead, "/notice", html, "text/html", ""},
		{"Markdown page", "guide.MD", http.MethodGet, "/docs/guide", markdown, "text/html", ""},
		{"free title", "API v1.2", http.MethodGet, "/guide", markdown, "text/html", ""},
		{"extensionless raw", "接入指南", http.MethodGet, "/guide?raw=1", markdown, "text/markdown", markdown},
		{"raw Markdown", "guide.md", http.MethodGet, "/docs/guide?raw=1", markdown, "text/markdown", markdown},
		{"no response body for HEAD", "guide.md", http.MethodHead, "/docs/guide.md", markdown, "text/html", ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			w := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(w)
			c.Request = httptest.NewRequest(tt.method, tt.url, nil)

			writePublicSiteFile(c, &model.PublicSiteFile{Name: tt.fileName, Content: tt.content})

			require.Equal(t, http.StatusOK, w.Code)
			assert.Equal(t, tt.contentType+"; charset=utf-8", w.Header().Get("Content-Type"))
			assert.Equal(t, "nosniff", w.Header().Get("X-Content-Type-Options"))
			if tt.method == http.MethodGet && tt.contentType == "text/html" && tt.body == "" {
				assert.Contains(t, w.Body.String(), `<h1 id="api-guide">API guide</h1>`)
				assert.Contains(t, w.Body.String(), `<h2 id="size">Sizing</h2>`)
				assert.Contains(t, w.Body.String(), "<table>")
				assert.NotContains(t, w.Body.String(), "<script>")
				assert.NotContains(t, w.Body.String(), "position:fixed")
				return
			}
			assert.Equal(t, tt.body, w.Body.String())
		})
	}
}

func TestWebRouterPublicSiteDocumentLifecycle(t *testing.T) {
	dsn := os.Getenv("TEST_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("set TEST_POSTGRES_DSN to run managed document route tests")
	}
	require.NoError(t, i18n.Init())
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	require.NoError(t, err)
	pool, err := db.DB()
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, pool.Close()) })
	tx := db.Begin()
	require.NoError(t, tx.Error)
	t.Cleanup(func() { assert.NoError(t, tx.Rollback().Error) })
	schema := fmt.Sprintf("public_site_document_test_%d", time.Now().UnixNano())
	require.NoError(t, tx.Exec(`CREATE SCHEMA "`+schema+`"`).Error)
	require.NoError(t, tx.Exec(`SET LOCAL search_path TO "`+schema+`"`).Error)
	require.NoError(t, tx.AutoMigrate(&model.PublicSiteFile{}, &model.PublicSiteDocumentImage{}, &model.User{}, &model.AffiliateUserOverride{}))
	require.NoError(t, tx.Create(&model.User{
		Id: 42, Username: "managed-docs-test", Role: common.RoleRootUser, Status: common.UserStatusEnabled,
	}).Error)

	previousDB, previousSetup, previousAddress := model.DB, constant.Setup, system_setting.ServerAddress
	model.DB, constant.Setup, system_setting.ServerAddress = tx, true, ""
	t.Cleanup(func() {
		model.DB, constant.Setup, system_setting.ServerAddress = previousDB, previousSetup, previousAddress
	})
	t.Setenv("FRONTEND_BASE_URL", "")
	gin.SetMode(gin.TestMode)
	engine := gin.New()
	engine.Use(sessions.Sessions("session", cookie.NewStore([]byte("managed-document-router-test"))))
	engine.Use(func(c *gin.Context) {
		// Exercise authenticated writes without starting the unrelated asynchronous audit worker.
		common.SetContextKey(c, constant.ContextKeyAuditLogged, true)
	})
	engine.GET("/test/sign-in/:role", func(c *gin.Context) {
		session := sessions.Default(c)
		session.Set("username", "managed-docs-test")
		session.Set("role", common.RoleRootUser)
		session.Set("id", 42)
		session.Set("status", common.UserStatusEnabled)
		require.NoError(t, session.Save())
		c.Status(http.StatusNoContent)
	})
	indexPage := []byte(`<!doctype html><html><head><title>IKUN LOVE</title><!--new-api-bootstrap--></head><body><div id="root" translate="no"></div></body></html>`)
	SetRouter(engine, WebAssets{IndexPage: indexPage, BuildFS: fstest.MapFS{
		"web/default/dist/index.html": {Data: indexPage},
	}})

	rootCookies := logoRouterSessionCookies(t, engine, common.RoleRootUser)
	var doc model.PublicSiteFile
	var guideID int
	for _, tc := range []struct {
		file model.PublicSiteFile
		path string
	}{
		{model.PublicSiteFile{Name: "guide.txt", Path: "guide", Content: "Plain guide"}, "/guide"},
		{model.PublicSiteFile{Name: "agent.json", Path: "/.well-known/agent", Content: "{}"}, "/.well-known/agent"},
		{
			model.PublicSiteFile{
				Name: "配置 / API v1.2", Path: "/docs/tools/getting-started", Category: "Guides", Priority: 5, ShowInDocs: true,
				Content: "## Start here {#setup}\n\n`__NEW_API_SERVER_ADDRESS__/v1`\n\n`__NEW_API_WEBSOCKET_ADDRESS__/v1/realtime`",
			},
			"/docs/tools/getting-started",
		},
	} {
		body, err := common.Marshal(tc.file)
		require.NoError(t, err)
		request := httptest.NewRequest(http.MethodPost, "/api/option/public-site-files", bytes.NewReader(body))
		request.Header.Set("Content-Type", "application/json")
		request.Header.Set("New-Api-User", "42")
		for _, signedCookie := range rootCookies {
			request.AddCookie(signedCookie)
		}
		response := httptest.NewRecorder()
		engine.ServeHTTP(response, request)
		var saved struct {
			Success bool                 `json:"success"`
			Data    model.PublicSiteFile `json:"data"`
		}
		require.Equal(t, http.StatusOK, response.Code)
		require.NoError(t, common.Unmarshal(response.Body.Bytes(), &saved))
		require.True(t, saved.Success, response.Body.String())
		require.Equal(t, tc.path, saved.Data.Path)
		if saved.Data.ShowInDocs {
			doc = saved.Data
		}
		if saved.Data.Path == "/guide" {
			guideID = saved.Data.ID
		}
	}
	require.Positive(t, doc.ID)
	t.Run("check route ownership before saving", func(t *testing.T) {
		require.NoError(t, model.CreatePublicSiteFile(&model.PublicSiteFile{
			Name: "隐藏文档", Path: "/hidden", Hidden: true,
		}))
		for _, tc := range []struct {
			query string
			want  string
		}{
			{"path=/agent/system-info", "系统"},
			{"path=/hidden", "隐藏文档"},
			{"path=/Pricing/model", "系统"},
			{"path=/docs", "文档首页"},
			{"path=docs/tools/getting-started/", doc.Name},
			{"path=/guide&id=" + fmt.Sprint(doc.ID), "guide.txt"},
			{"path=" + doc.Path + "&id=" + fmt.Sprint(doc.ID), ""},
			{"path=/docs/free", ""},
			{"path=/docs/../guide", "格式"},
		} {
			request := httptest.NewRequest(http.MethodGet, "/api/option/public-site-files/check-path?"+tc.query, nil)
			request.Header.Set("Accept-Language", i18n.LangZhCN)
			request.Header.Set("New-Api-User", "42")
			for _, signedCookie := range rootCookies {
				request.AddCookie(signedCookie)
			}
			response := httptest.NewRecorder()
			engine.ServeHTTP(response, request)
			var result struct {
				Success bool `json:"success"`
				Data    struct {
					Message string `json:"message"`
				} `json:"data"`
			}
			require.Equal(t, http.StatusOK, response.Code)
			require.NoError(t, common.Unmarshal(response.Body.Bytes(), &result))
			require.True(t, result.Success, response.Body.String())
			if tc.want == "" {
				assert.Empty(t, result.Data.Message, tc.query)
			} else {
				assert.Contains(t, result.Data.Message, tc.want, tc.query)
			}
		}
	})
	home := model.PublicSiteFile{
		Name: "docs.md", Path: "/docs", Content: "# Docs home", Priority: 10, ShowInDocs: true,
	}
	require.NoError(t, model.CreatePublicSiteFile(&home))
	unlisted := model.PublicSiteFile{Name: "unlisted.md", Path: "/docs/unlisted", Content: "# Unlisted", Category: "Guides"}
	require.NoError(t, model.CreatePublicSiteFile(&unlisted))
	t.Run("inline priority for an unlisted document", func(t *testing.T) {
		url := fmt.Sprintf("/api/option/public-site-files/%d/priority", unlisted.ID)
		for _, tc := range []struct {
			body     string
			success  bool
			priority int
		}{
			{`{"priority":2147483647}`, true, 2147483647},
			{`{}`, false, 2147483647},
			{`{"priority":2147483648}`, false, 2147483647},
			{`{"priority":-1}`, false, 2147483647},
			{`{"priority":1.5}`, false, 2147483647},
			{`{"priority":0}`, true, 0},
		} {
			request := httptest.NewRequest(http.MethodPatch, url, strings.NewReader(tc.body))
			request.Header.Set("Content-Type", "application/json")
			request.Header.Set("New-Api-User", "42")
			for _, signedCookie := range rootCookies {
				request.AddCookie(signedCookie)
			}
			response := httptest.NewRecorder()
			engine.ServeHTTP(response, request)
			var result struct {
				Success bool `json:"success"`
			}
			require.Equal(t, http.StatusOK, response.Code)
			require.NoError(t, common.Unmarshal(response.Body.Bytes(), &result))
			assert.Equal(t, tc.success, result.Success, tc.body)
			persisted, err := model.GetPublicSiteFileByPath(unlisted.Path)
			require.NoError(t, err)
			expected := unlisted
			expected.Priority = tc.priority
			assert.Equal(t, expected, *persisted, tc.body)
		}
	})
	require.NoError(t, model.CreatePublicSiteFile(&model.PublicSiteFile{
		Name: "robots.txt", Path: "/robots.txt", Content: "User-agent: *\n",
	}))
	require.NoError(t, model.CreatePublicSiteFile(&model.PublicSiteFile{
		Name: "schema.xml", Path: "/docs/schema", Content: "<root/>\n\n# Literal", ShowInDocs: true,
	}))
	t.Run("HTML under docs stays isolated from the application", func(t *testing.T) {
		const content = `<style>p { color: red }</style><p>Notice</p><script>alert(1)</script>`
		require.NoError(t, model.CreatePublicSiteFile(&model.PublicSiteFile{
			Name: "notice.html", Path: "/docs/notice", Content: content,
		}))
		request := httptest.NewRequest(http.MethodGet, "/docs/notice", nil)
		request.Header.Set("Accept", "text/html")
		response := httptest.NewRecorder()
		engine.ServeHTTP(response, request)
		require.Equal(t, http.StatusOK, response.Code)
		assert.Equal(t, content, response.Body.String())
		assert.Equal(t, "text/html; charset=utf-8", response.Header().Get("Content-Type"))
		policy := response.Header().Get("Content-Security-Policy")
		assert.Regexp(t, `(?:^|;)\s*sandbox\s*(?:;|$)`, policy)
		assert.Contains(t, policy, "default-src 'none'")
		assert.Contains(t, policy, "style-src 'unsafe-inline'")

		response = httptest.NewRecorder()
		engine.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/site-documents/page?path=/docs/notice", nil))
		require.Equal(t, http.StatusOK, response.Code)
		var page struct {
			Data struct {
				Path       string `json:"path"`
				Standalone bool   `json:"standalone"`
				HTML       string `json:"html"`
			} `json:"data"`
		}
		require.NoError(t, common.Unmarshal(response.Body.Bytes(), &page))
		assert.True(t, page.Data.Standalone)
		assert.Equal(t, "/docs/notice", page.Data.Path)
		assert.Empty(t, page.Data.HTML)
	})
	setDocsVisibility := func(fileID int, showInDocs bool) {
		body, err := common.Marshal(map[string]bool{"show_in_docs": showInDocs})
		require.NoError(t, err)
		request := httptest.NewRequest(http.MethodPatch, fmt.Sprintf("/api/option/public-site-files/%d/docs-visibility", fileID), bytes.NewReader(body))
		request.Header.Set("Content-Type", "application/json")
		request.Header.Set("New-Api-User", "42")
		for _, signedCookie := range rootCookies {
			request.AddCookie(signedCookie)
		}
		response := httptest.NewRecorder()
		engine.ServeHTTP(response, request)
		require.Equal(t, http.StatusOK, response.Code)
	}

	for _, tt := range []struct {
		path       string
		accept     string
		statusCode int
		body       string
	}{
		{"/docs", "text/html", http.StatusOK, `<h1 id="docs-home">Docs home</h1>`},
		{doc.Path, "text/html", http.StatusOK, `<title>配置 / API v1.2 |`},
		{doc.Path, "*/*", http.StatusOK, `<h2 id="setup">Start here</h2>`},
		{doc.Path + "?raw=1", "text/html", http.StatusOK, "https://gateway.example.com/v1"},
		{"/docs/unlisted", "text/html", http.StatusOK, `<h1 id="unlisted">Unlisted</h1>`},
		{"/docs/missing", "text/html", http.StatusNotFound, ""},
		{"/robots.txt", "text/html", http.StatusOK, "User-agent: *\n"},
		{"/guide", "text/html", http.StatusOK, "Plain guide"},
		{"/.well-known/agent", "application/json", http.StatusOK, "{}"},
		{"/docs/schema", "text/html", http.StatusOK, "<h1>schema</h1><pre>&lt;root/&gt;\n\n# Literal</pre>"},
		{"/docs/schema?raw=1", "text/html", http.StatusOK, "<root/>\n\n# Literal"},
	} {
		t.Run(tt.path+" "+tt.accept, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodGet, "https://gateway.example.com"+tt.path, nil)
			request.Header.Set("Accept", tt.accept)
			response := httptest.NewRecorder()
			engine.ServeHTTP(response, request)
			require.Equal(t, tt.statusCode, response.Code)
			assert.Contains(t, response.Body.String(), tt.body)
			assert.Equal(t, "no-store", response.Header().Get("Cache-Control"))
		})
	}

	require.Positive(t, guideID)
	update := httptest.NewRequest(http.MethodPut, fmt.Sprintf("/api/option/public-site-files/%d", guideID),
		strings.NewReader(`{"name":"guide.txt","path":"/guides/local/start","content":"Updated guide"}`))
	update.Header.Set("Content-Type", "application/json")
	update.Header.Set("New-Api-User", "42")
	for _, signedCookie := range rootCookies {
		update.AddCookie(signedCookie)
	}
	response := httptest.NewRecorder()
	engine.ServeHTTP(response, update)
	var updated struct {
		Success bool `json:"success"`
	}
	require.NoError(t, common.Unmarshal(response.Body.Bytes(), &updated))
	require.True(t, updated.Success, response.Body.String())
	response = httptest.NewRecorder()
	engine.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/guides/local/start", nil))
	require.Equal(t, http.StatusOK, response.Code)
	assert.Equal(t, "Updated guide", response.Body.String())
	assert.Equal(t, "text/plain; charset=utf-8", response.Header().Get("Content-Type"))

	response = httptest.NewRecorder()
	engine.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/site-documents", nil))
	var directory struct {
		Success bool                            `json:"success"`
		Data    []model.PublicSiteDocumentEntry `json:"data"`
	}
	require.Equal(t, http.StatusOK, response.Code)
	require.NoError(t, common.Unmarshal(response.Body.Bytes(), &directory))
	require.True(t, directory.Success)
	require.Len(t, directory.Data, 3)
	assert.Equal(t, []string{doc.Path, "/docs", "/docs/schema"}, []string{
		directory.Data[0].Path, directory.Data[1].Path, directory.Data[2].Path,
	})
	setDocsVisibility(home.ID, false)
	response = httptest.NewRecorder()
	engine.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/site-documents", nil))
	require.NoError(t, common.Unmarshal(response.Body.Bytes(), &directory))
	require.True(t, directory.Success)
	require.Len(t, directory.Data, 2)
	response = httptest.NewRecorder()
	homeRequest := httptest.NewRequest(http.MethodGet, "/docs", nil)
	homeRequest.Header.Set("Accept", "text/html")
	engine.ServeHTTP(response, homeRequest)
	require.Equal(t, http.StatusOK, response.Code)
	assert.Contains(t, response.Body.String(), `<h1 id="docs-home">Docs home</h1>`)
	response = httptest.NewRecorder()
	engine.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/site-documents/page?path=/docs", nil))
	var homePage struct {
		Success bool `json:"success"`
		Data    struct {
			HTML string `json:"html"`
		} `json:"data"`
	}
	require.NoError(t, common.Unmarshal(response.Body.Bytes(), &homePage))
	require.True(t, homePage.Success)
	assert.Contains(t, homePage.Data.HTML, `<h1 id="docs-home">Docs home</h1>`)
	setDocsVisibility(home.ID, true)

	response = httptest.NewRecorder()
	engine.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/site-documents/page?path=/docs/unlisted", nil))
	var unlistedPage struct {
		Success bool `json:"success"`
		Data    struct {
			HTML string `json:"html"`
		} `json:"data"`
	}
	require.NoError(t, common.Unmarshal(response.Body.Bytes(), &unlistedPage))
	require.True(t, unlistedPage.Success)
	assert.Contains(t, unlistedPage.Data.HTML, `<h1 id="unlisted">Unlisted</h1>`)

	setDocsVisibility(unlisted.ID, true)
	response = httptest.NewRecorder()
	engine.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/site-documents", nil))
	require.NoError(t, common.Unmarshal(response.Body.Bytes(), &directory))
	require.True(t, directory.Success)
	require.Len(t, directory.Data, 4)
	setDocsVisibility(unlisted.ID, false)
	response = httptest.NewRecorder()
	engine.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/site-documents", nil))
	require.NoError(t, common.Unmarshal(response.Body.Bytes(), &directory))
	require.True(t, directory.Success)
	require.Len(t, directory.Data, 3)
	response = httptest.NewRecorder()
	engine.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/site-documents/page?path=/docs/unlisted", nil))
	require.NoError(t, common.Unmarshal(response.Body.Bytes(), &unlistedPage))
	require.True(t, unlistedPage.Success)
	response = httptest.NewRecorder()
	engine.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/docs/unlisted", nil))
	require.Equal(t, http.StatusOK, response.Code)
	assert.Contains(t, response.Body.String(), `<h1 id="unlisted">Unlisted</h1>`)

	response = httptest.NewRecorder()
	engine.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "https://gateway.example.com/api/site-documents/page?path="+doc.Path, nil))
	var page struct {
		Success bool `json:"success"`
		Data    struct {
			HTML string `json:"html"`
		} `json:"data"`
	}
	require.NoError(t, common.Unmarshal(response.Body.Bytes(), &page))
	require.True(t, page.Success)
	assert.Contains(t, page.Data.HTML, "https://gateway.example.com/v1")
	assert.Contains(t, page.Data.HTML, "wss://gateway.example.com/v1/realtime")

	response = httptest.NewRecorder()
	engine.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/site-documents/page?path=/docs/schema", nil))
	require.NoError(t, common.Unmarshal(response.Body.Bytes(), &page))
	require.True(t, page.Success)
	assert.Equal(t, "<pre>&lt;root/&gt;\n\n# Literal</pre>", page.Data.HTML)

	var imageContent bytes.Buffer
	require.NoError(t, png.Encode(&imageContent, image.NewRGBA(image.Rect(0, 0, 1, 1))))
	var uploadBody bytes.Buffer
	multipartWriter := multipart.NewWriter(&uploadBody)
	part, err := multipartWriter.CreateFormFile("file", "sample.png")
	require.NoError(t, err)
	_, err = part.Write(imageContent.Bytes())
	require.NoError(t, err)
	require.NoError(t, multipartWriter.Close())
	uploadURL := fmt.Sprintf("/api/option/public-site-files/%d/images", doc.ID)
	request := httptest.NewRequest(http.MethodPost, uploadURL, &uploadBody)
	request.Header.Set("Content-Type", multipartWriter.FormDataContentType())
	request.Header.Set("New-Api-User", "42")
	for _, signedCookie := range rootCookies {
		request.AddCookie(signedCookie)
	}
	response = httptest.NewRecorder()
	engine.ServeHTTP(response, request)
	var uploaded struct {
		Success bool `json:"success"`
		Data    struct {
			ID  int    `json:"id"`
			URL string `json:"url"`
		} `json:"data"`
	}
	require.NoError(t, common.Unmarshal(response.Body.Bytes(), &uploaded))
	require.True(t, uploaded.Success, response.Body.String())
	require.True(t, strings.HasPrefix(uploaded.Data.URL, "/document-images/"))
	response = httptest.NewRecorder()
	engine.ServeHTTP(response, httptest.NewRequest(http.MethodGet, uploaded.Data.URL, nil))
	require.Equal(t, http.StatusOK, response.Code)
	assert.Equal(t, "image/png", response.Header().Get("Content-Type"))
	assert.Equal(t, imageContent.Bytes(), response.Body.Bytes())

	remainingImage := model.PublicSiteDocumentImage{
		FileID: doc.ID, Name: "remaining.png", ContentType: "image/png", Content: imageContent.Bytes(),
	}
	require.NoError(t, model.CreatePublicSiteDocumentImage(&remainingImage))
	deleteImageURL := fmt.Sprintf("/api/option/public-site-files/%d/images/%d", doc.ID, uploaded.Data.ID)
	deleteImageRequest := httptest.NewRequest(http.MethodDelete, deleteImageURL, nil)
	deleteImageRequest.Header.Set("New-Api-User", "42")
	for _, signedCookie := range rootCookies {
		deleteImageRequest.AddCookie(signedCookie)
	}
	response = httptest.NewRecorder()
	engine.ServeHTTP(response, deleteImageRequest)
	var deletedImage struct {
		Success bool `json:"success"`
	}
	require.Equal(t, http.StatusOK, response.Code)
	require.NoError(t, common.Unmarshal(response.Body.Bytes(), &deletedImage))
	require.True(t, deletedImage.Success, response.Body.String())
	response = httptest.NewRecorder()
	engine.ServeHTTP(response, httptest.NewRequest(http.MethodGet, uploaded.Data.URL, nil))
	assert.Equal(t, http.StatusNotFound, response.Code)
	_, err = model.GetPublicSiteDocumentImage(remainingImage.ID)
	require.NoError(t, err)

	require.NoError(t, model.UpdatePublicSiteFileVisibility(doc.ID, true))
	remainingImageURL := fmt.Sprintf("/document-images/%d", remainingImage.ID)
	for _, hiddenPath := range []string{doc.Path, "/api/site-documents/page?path=" + doc.Path, remainingImageURL} {
		response = httptest.NewRecorder()
		engine.ServeHTTP(response, httptest.NewRequest(http.MethodGet, hiddenPath, nil))
		assert.Equal(t, http.StatusNotFound, response.Code)
	}
	require.NoError(t, model.DeletePublicSiteFile(doc.ID))
	var imageCount int64
	require.NoError(t, tx.Model(&model.PublicSiteDocumentImage{}).Where("id = ?", uploaded.Data.ID).Count(&imageCount).Error)
	assert.Zero(t, imageCount)
	response = httptest.NewRecorder()
	engine.ServeHTTP(response, httptest.NewRequest(http.MethodGet, uploaded.Data.URL, nil))
	assert.Equal(t, http.StatusNotFound, response.Code)
	response = httptest.NewRecorder()
	engine.ServeHTTP(response, httptest.NewRequest(http.MethodGet, doc.Path, nil))
	assert.Equal(t, http.StatusNotFound, response.Code)

	require.NoError(t, model.UpdatePublicSiteFileVisibility(home.ID, true))
	response = httptest.NewRecorder()
	engine.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/docs", nil))
	require.Equal(t, http.StatusOK, response.Code)
	assert.Contains(t, response.Body.String(), `<div id="root" translate="no"></div>`)
	response = httptest.NewRecorder()
	engine.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/docs?raw=1", nil))
	assert.Equal(t, http.StatusNotFound, response.Code)
	require.NoError(t, model.DeletePublicSiteFile(home.ID))
	response = httptest.NewRecorder()
	engine.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/docs", nil))
	require.Equal(t, http.StatusOK, response.Code)
	assert.Contains(t, response.Body.String(), `<div id="root" translate="no"></div>`)
}
