package controller

import (
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/QuantumNous/new-api/i18n"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/text/language"
)

func TestPublicSiteDocumentLocale(t *testing.T) {
	for _, tc := range []struct {
		query string
		tag   language.Tag
		other string
	}{
		{"", language.English, "Other"},
		{"?locale=", language.English, "Other"},
		{"?locale=xx", language.English, "Other"},
		{"?locale=zh-CN", language.SimplifiedChinese, "其他"},
		{"?locale=ja", language.Japanese, "その他"},
	} {
		c, _ := gin.CreateTestContext(httptest.NewRecorder())
		c.Request = httptest.NewRequest("GET", "/api/site-documents"+tc.query, nil)
		order := publicSiteDocumentOrder(c)
		assert.Equal(t, tc.tag, order.Language, tc.query)
		assert.Equal(t, tc.other, order.OtherCategory, tc.query)
	}
}

func TestReadPublicSiteFileDoesNotRewriteRoutesBasedOnDocsVisibility(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, test := range []struct {
		name         string
		fileName     string
		path         string
		showInDocs   bool
		expectedPath string
	}{
		{
			name: "public extensionless route", fileName: "robots.txt",
			path: "robots", expectedPath: "/robots",
		},
		{
			name: "listed document route", fileName: "guide.md",
			path: "guide", showInDocs: true, expectedPath: "/guide",
		},
		{
			name: "unlisted docs route remains accessible", fileName: "guide.md",
			path: "/docs/guide", expectedPath: "/docs/guide",
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			showInDocs := "false"
			if test.showInDocs {
				showInDocs = "true"
			}
			body := `{"name":"` + test.fileName + `","path":"` + test.path + `","content":"# Guide","show_in_docs":` + showInDocs + `}`
			context, _ := gin.CreateTestContext(httptest.NewRecorder())
			context.Request = httptest.NewRequest("POST", "/", strings.NewReader(body))

			file, ok := readPublicSiteFile(context)

			require.True(t, ok)
			require.Equal(t, test.expectedPath, file.Path)
		})
	}
}

func TestReadPublicSiteFileRejectsPriorityAboveDatabaseRange(t *testing.T) {
	require.NoError(t, i18n.Init())
	gin.SetMode(gin.TestMode)
	context, _ := gin.CreateTestContext(httptest.NewRecorder())
	context.Request = httptest.NewRequest("POST", "/", strings.NewReader(
		`{"name":"guide.md","path":"/guide","content":"# Guide","priority":2147483648}`,
	))

	_, ok := readPublicSiteFile(context)

	require.False(t, ok)
}

func TestPublicSiteFileRouteLanguage(t *testing.T) {
	require.NoError(t, i18n.Init())
	for _, tc := range []struct{ lang, want string }{
		{"", "Enter a route."},
		{"en", "Enter a route."},
		{"zh-CN", "请输入路由。"},
		{"zh-TW", "請輸入路由。"},
	} {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest("GET", "/api/site-files/check-path", nil)
		c.Request.Header.Set("Accept-Language", tc.lang)
		CheckPublicSiteFilePath(c)
		assert.JSONEq(t, `{"success":true,"message":"","data":{"message":"`+tc.want+`"}}`, w.Body.String(), tc.lang)
	}
}
