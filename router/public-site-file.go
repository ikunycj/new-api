package router

import (
	"bytes"
	"errors"
	"html"
	"net/http"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/service"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

func servePublicSiteFile(c *gin.Context, filePath string, missingFileIs404 bool, indexPage []byte) bool {
	file, err := model.GetPublicSiteFileByPath(filePath)
	missing := errors.Is(err, gorm.ErrRecordNotFound)
	if missing && !missingFileIs404 {
		return false
	}

	c.Header("Cache-Control", "no-store")
	if c.Request.Method != http.MethodGet && c.Request.Method != http.MethodHead {
		c.Header("Allow", "GET, HEAD")
		c.Status(http.StatusMethodNotAllowed)
		return true
	}

	if filePath == "/docs" && c.Query("raw") != "1" && (missing || (err == nil && file.Hidden)) {
		site, err := model.SiteValuesForHost(c.Request.Host)
		if err != nil {
			common.SysError("read site information: " + err.Error())
			c.Status(http.StatusInternalServerError)
			return true
		}
		serveWebIndex(c, indexPage, site)
		return true
	}

	switch {
	case missing:
		c.Status(http.StatusNotFound)
	case err != nil:
		common.SysError("failed to read public site file: " + err.Error())
		c.Status(http.StatusInternalServerError)
	case file.Hidden:
		c.Status(http.StatusNotFound)
	case strings.EqualFold(service.PublicSiteDocumentExtension(file.Name), ".html"):
		// HTML must always use the standalone response's sandbox, including under /docs.
		writePublicSiteFile(c, file)
	case isPublicSiteDocumentPath(filePath) && c.Query("raw") != "1" && strings.Contains(c.GetHeader("Accept"), "text/html"):
		c.Writer.Header().Add("Vary", "Accept")
		servePublicSiteDocumentIndex(c, indexPage, file)
	default:
		if isPublicSiteDocumentPath(filePath) {
			c.Writer.Header().Add("Vary", "Accept")
		}
		writePublicSiteFile(c, file)
	}
	return true
}

func isPublicSiteDocumentPath(filePath string) bool {
	return filePath == "/docs" || strings.HasPrefix(filePath, "/docs/")
}

func servePublicSiteDocumentIndex(c *gin.Context, indexPage []byte, file *model.PublicSiteFile) {
	markup, err := service.RenderPublicSiteDocument(c.Request, file.Name, file.Content)
	if err != nil {
		common.SysError("failed to render public site document: " + err.Error())
		c.Status(http.StatusInternalServerError)
		return
	}
	page := string(indexPage)
	name := html.EscapeString(strings.TrimSuffix(file.Name, service.PublicSiteDocumentExtension(file.Name)))
	if root := strings.Index(page, `<div id="root"`); root >= 0 {
		if end := strings.IndexByte(page[root:], '>'); end >= 0 {
			offset := root + end + 1
			heading := ""
			if !bytes.Contains(markup, []byte("<h1")) {
				heading = "<h1>" + name + "</h1>"
			}
			page = page[:offset] + `<main class="mx-auto max-w-3xl px-5 py-8">` + heading + string(markup) + "</main>" + page[offset:]
		}
	}
	site, err := model.SiteValuesForHost(c.Request.Host)
	if err != nil {
		common.SysError("read site information: " + err.Error())
		c.Status(http.StatusInternalServerError)
		return
	}
	title := name + " | " + html.EscapeString(site.SystemName)
	page = strings.Replace(page, "<title>"+common.DefaultSystemName+"</title>", "<title>"+title+"</title>", 1)
	page = strings.Replace(page, `<meta name="title" content="`+common.DefaultSystemName+`" />`, `<meta name="title" content="`+title+`" />`, 1)
	serveWebIndex(c, []byte(page), site)
}

func writePublicSiteFile(c *gin.Context, file *model.PublicSiteFile) {
	c.Header("X-Content-Type-Options", "nosniff")
	c.Header("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; img-src 'self' https:; base-uri 'none'; form-action 'none'; frame-ancestors 'none'; sandbox")

	contentType := "text/plain; charset=utf-8"
	content := []byte(file.Content)
	switch strings.ToLower(service.PublicSiteDocumentExtension(file.Name)) {
	case ".html":
		if c.Query("raw") != "1" {
			contentType = "text/html; charset=utf-8"
		}
	case ".xml":
		contentType = "application/xml; charset=utf-8"
	case ".json":
		contentType = "application/json; charset=utf-8"
	case ".yaml", ".yml":
		contentType = "application/yaml; charset=utf-8"
	case "", ".md", ".markdown":
		contentType = "text/markdown; charset=utf-8"
		if c.Query("raw") == "1" {
			content = []byte(service.ReplacePublicSiteMarkdownAddresses(c.Request, file.Content))
		} else {
			markup, err := service.RenderPublicSiteMarkdown(c.Request, file.Content)
			if err != nil {
				common.SysError("failed to render public site Markdown: " + err.Error())
				c.Status(http.StatusInternalServerError)
				return
			}
			var page bytes.Buffer
			page.WriteString(markdownDocumentStart)
			page.WriteString(html.EscapeString(file.Name))
			page.WriteString(markdownDocumentBody)
			page.Write(markup)
			page.WriteString("</main></body></html>")
			contentType = "text/html; charset=utf-8"
			content = page.Bytes()
		}
	}

	c.Header("Content-Type", contentType)
	if c.Request.Method == http.MethodHead {
		c.Status(http.StatusOK)
		return
	}
	c.Data(http.StatusOK, contentType, content)
}

const markdownDocumentStart = `<!doctype html>
<html><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1"><title>`

const markdownDocumentBody = `</title>
<style>
  :root { color-scheme: light dark; }
  body { margin: 0; color: CanvasText; background: Canvas; font: 16px/1.65 system-ui, sans-serif; }
  main { max-width: 76ch; margin: 0 auto; padding: 2rem 1.25rem 4rem; overflow-wrap: anywhere; }
  h1, h2, h3, h4 { line-height: 1.25; }
  a { color: LinkText; }
  img { max-width: 100%; height: auto; }
  pre { overflow: auto; padding: 1rem; }
  pre, :not(pre) > code { background: color-mix(in srgb, CanvasText 8%, Canvas); border-radius: 0.25rem; }
  :not(pre) > code { padding: 0.1em 0.25em; }
  blockquote { margin-inline: 0; padding-inline: 1rem; border-inline-start: 3px solid GrayText; }
  table { display: block; overflow: auto; border-collapse: collapse; }
  th, td { padding: 0.4rem 0.65rem; border: 1px solid GrayText; }
</style></head><body><main>`
