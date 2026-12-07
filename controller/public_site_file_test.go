package controller

import (
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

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
	gin.SetMode(gin.TestMode)
	context, _ := gin.CreateTestContext(httptest.NewRecorder())
	context.Request = httptest.NewRequest("POST", "/", strings.NewReader(
		`{"name":"guide.md","path":"/guide","content":"# Guide","priority":2147483648}`,
	))

	_, ok := readPublicSiteFile(context)

	require.False(t, ok)
}
