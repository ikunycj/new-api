package service

import (
	"bytes"
	"html"
	"net/http"
	"path"
	"strings"

	"github.com/QuantumNous/new-api/setting/system_setting"
	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/text"
)

var publicSiteMarkdown = goldmark.New(
	goldmark.WithExtensions(extension.GFM),
	goldmark.WithParserOptions(parser.WithAutoHeadingID(), parser.WithAttribute()),
)

func PublicSiteAddresses(r *http.Request) (serverAddress, websocketAddress string) {
	serverAddress = strings.TrimRight(strings.TrimSpace(system_setting.ServerAddress), "/")
	if serverAddress == "" {
		scheme := "http"
		if r.TLS != nil || strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https") {
			scheme = "https"
		}
		serverAddress = scheme + "://" + r.Host
	}
	websocketAddress = serverAddress
	if host, ok := strings.CutPrefix(serverAddress, "https://"); ok {
		websocketAddress = "wss://" + host
	} else if host, ok := strings.CutPrefix(serverAddress, "http://"); ok {
		websocketAddress = "ws://" + host
	}
	return serverAddress, websocketAddress
}

func ReplacePublicSiteMarkdownAddresses(r *http.Request, content string) string {
	serverAddress, websocketAddress := PublicSiteAddresses(r)
	return strings.NewReplacer(
		"__NEW_API_SERVER_ADDRESS__", serverAddress,
		"__NEW_API_WEBSOCKET_ADDRESS__", websocketAddress,
	).Replace(content)
}

// PublicSiteDocumentExtension recognizes explicit file formats without treating
// periods in a title (such as "API v1.2") as a file extension.
func PublicSiteDocumentExtension(name string) string {
	ext := path.Ext(name)
	switch strings.ToLower(ext) {
	case ".md", ".markdown", ".html", ".xml", ".json", ".yaml", ".yml", ".txt":
		if len(ext) < len(name) {
			return ext
		}
	}
	return ""
}

func RenderPublicSiteDocument(r *http.Request, name, content string) ([]byte, error) {
	switch strings.ToLower(PublicSiteDocumentExtension(name)) {
	case "", ".md", ".markdown":
		return RenderPublicSiteMarkdown(r, content)
	default:
		return []byte("<pre>" + html.EscapeString(content) + "</pre>"), nil
	}
}

func RenderPublicSiteMarkdown(r *http.Request, content string) ([]byte, error) {
	source := []byte(content)
	document := publicSiteMarkdown.Parser().Parse(text.NewReader(source))
	// Preserve existing custom anchor IDs without publishing arbitrary HTML attributes.
	if err := ast.Walk(document, func(node ast.Node, entering bool) (ast.WalkStatus, error) {
		if entering && len(node.Attributes()) > 0 {
			id, hasID := node.AttributeString("id")
			node.RemoveAttributes()
			if hasID && node.Kind() == ast.KindHeading {
				node.SetAttributeString("id", id)
			}
		}
		return ast.WalkContinue, nil
	}); err != nil {
		return nil, err
	}
	var rendered bytes.Buffer
	if err := publicSiteMarkdown.Renderer().Render(&rendered, source, document); err != nil {
		return nil, err
	}
	serverAddress, websocketAddress := PublicSiteAddresses(r)
	// Preserve Goldmark's URL filtering when inserting addresses into rendered links.
	if !strings.HasPrefix(serverAddress, "https://") && !strings.HasPrefix(serverAddress, "http://") {
		serverAddress, websocketAddress = "", ""
	}
	return []byte(strings.NewReplacer(
		"__NEW_API_SERVER_ADDRESS__", html.EscapeString(serverAddress),
		"__NEW_API_WEBSOCKET_ADDRESS__", html.EscapeString(websocketAddress),
	).Replace(rendered.String())), nil
}
