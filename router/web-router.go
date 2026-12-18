package router

import (
	"html"
	"io/fs"
	"net/http"
	"net/url"
	"path"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/controller"
	"github.com/QuantumNous/new-api/middleware"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/service"
	"github.com/QuantumNous/new-api/setting/system_setting"
	"github.com/gin-contrib/gzip"
	"github.com/gin-contrib/static"
	"github.com/gin-gonic/gin"
	"golang.org/x/text/language"
)

var publicPageLocales = []string{"en", "zhCN", "zhTW", "fr", "ja", "ru", "vi"}

const (
	publicHomeFile     = "home.html"
	webBootstrapMarker = "<!--new-api-bootstrap-->"
)

var publicPageLanguageMatcher = language.NewMatcher([]language.Tag{
	language.English,
	language.SimplifiedChinese,
	language.TraditionalChinese,
	language.French,
	language.Japanese,
	language.Russian,
	language.Vietnamese,
})

type WebAssets struct {
	BuildFS   fs.FS
	IndexPage []byte
}

func applySiteThemeToHTML(pageHTML string, theme system_setting.SiteThemeCustomization) string {
	document := `<html dir="` + theme.Direction + `" data-theme-mode="` + theme.Mode + `"`
	if theme.Mode != "system" {
		document += ` class="` + theme.Mode + `"`
	}
	pageHTML = strings.Replace(pageHTML, "<html", document, 1)

	body := `<body data-theme-font="` + theme.ResolvedFont() + `" data-theme-content-layout="` + theme.ContentLayout + `" data-theme-preset="` + theme.Preset + `"`
	if theme.Preset == "custom" {
		body += ` style="` + theme.CustomColors.CSSVariables() + `"`
	}
	if theme.Radius != "default" {
		body += ` data-theme-radius="` + theme.Radius + `"`
	}
	if theme.Scale != "default" {
		body += ` data-theme-scale="` + theme.Scale + `"`
	}
	return strings.Replace(pageHTML, "<body>", body+">", 1)
}

func serveWebIndex(c *gin.Context, indexPage []byte, site model.AffiliateSiteValues) {
	theme := site.SiteThemeCustomization
	themeJSON, err := common.Marshal(theme)
	if err != nil {
		c.Status(http.StatusInternalServerError)
		return
	}
	pageHTML := applySiteThemeToHTML(string(indexPage), theme)
	name := html.EscapeString(site.SystemName)
	pageHTML = strings.Replace(pageHTML, "<title>"+common.DefaultSystemName+"</title>", "<title>"+name+"</title>", 1)
	pageHTML = strings.Replace(pageHTML, `<meta name="title" content="`+common.DefaultSystemName+`" />`, `<meta name="title" content="`+name+`" />`, 1)
	pageHTML = strings.Replace(pageHTML, webBootstrapMarker, "<script>window.__NEW_API_SITE_THEME__="+string(themeJSON)+"</script>", 1)
	serveWebHTML(c, pageHTML)
}

func serveWebHTML(c *gin.Context, pageHTML string) {
	if c.Request.URL.Path == "/" {
		host, _, _ := strings.Cut(strings.ToLower(c.Request.Host), ":")
		if host == "ikun.love" || strings.HasSuffix(host, ".ikun.love") {
			pageHTML = strings.Replace(pageHTML, "</head>", `<link rel="canonical" href="https://ikun.love/">`+"\n</head>", 1)
		}
	}
	if c.Writer.Header().Get("Cache-Control") != "no-store" {
		c.Header("Cache-Control", "no-cache, must-revalidate")
	}
	if c.Request.Method == http.MethodHead {
		c.Header("Content-Type", "text/html; charset=utf-8")
		c.Status(http.StatusOK)
		return
	}
	c.Data(http.StatusOK, "text/html; charset=utf-8", []byte(pageHTML))
}

func SetWebRouter(router *gin.Engine, assets WebAssets) {
	webFS := common.EmbedFolder(assets.BuildFS, "web/default/dist")
	prerenderPages := make(map[string][]byte, len(publicPageLocales))
	for _, locale := range publicPageLocales {
		page, err := fs.ReadFile(
			assets.BuildFS,
			path.Join("web/default/dist/prerender", locale, publicHomeFile),
		)
		if err == nil {
			prerenderPages[locale] = page
		}
	}

	router.Use(gzip.Gzip(gzip.DefaultCompression))
	router.Use(middleware.GlobalWebRateLimit())
	router.Use(middleware.Cache())
	router.Use(static.Serve("/", webFS))
	router.NoRoute(func(c *gin.Context) {
		c.Set(middleware.RouteTagKey, "web")
		requestPath := c.Request.URL.Path
		if requestPath == "/static" || strings.HasPrefix(requestPath, "/static/") || requestPath == "/assets" || strings.HasPrefix(requestPath, "/assets/") || requestPath == "/prerender" || strings.HasPrefix(requestPath, "/prerender/") {
			c.Status(http.StatusNotFound)
			return
		}
		canonicalPath := strings.TrimSuffix(requestPath, "/")
		if canonicalPath == "" {
			canonicalPath = "/"
		}
		isRelayFallback := strings.HasPrefix(requestPath, "/v1") || strings.HasPrefix(requestPath, "/api")
		lowerPath := strings.ToLower(canonicalPath)
		isDocsPath := lowerPath == "/docs" || strings.HasPrefix(lowerPath, "/docs/")
		if isDocsPath && !constant.Setup {
			c.Redirect(http.StatusTemporaryRedirect, "/setup")
			return
		}
		if model.ValidatePublicSiteFilePath(canonicalPath) == nil {
			name := path.Base(canonicalPath)
			ext := path.Ext(name)
			missingFileIs404 := isDocsPath || (!isRelayFallback && len(ext) > 1 && ext != name)
			if servePublicSiteFile(c, canonicalPath, missingFileIs404, assets.IndexPage) {
				return
			}
		}
		if isRelayFallback {
			controller.RelayNotFound(c)
			return
		}
		if canonicalPath == "/docs/ai-model" {
			c.Redirect(http.StatusTemporaryRedirect, "/docs/api/integration")
			return
		}
		if isDocsPath {
			c.Status(http.StatusNotFound)
			return
		}
		site, err := model.SiteValuesForHost(c.Request.Host)
		if err != nil {
			common.SysError("read site information: " + err.Error())
			c.Status(http.StatusInternalServerError)
			return
		}
		siteTheme := site.SiteThemeCustomization
		if canonicalPath == "/" {
			if !constant.Setup {
				c.Redirect(http.StatusTemporaryRedirect, "/setup")
				return
			}

			common.OptionMapRWMutex.RLock()
			headerNavModules := common.OptionMap["HeaderNavModules"]
			common.OptionMapRWMutex.RUnlock()
			if strings.TrimSpace(site.HomePageContent) != "" {
				serveWebIndex(c, assets.IndexPage, site)
				return
			}

			locale := selectPublicPageLocale(c)
			if template, ok := prerenderPages[locale]; ok {
				logo := strings.TrimSpace(site.Logo)
				if logo == "" || logo == "/logo.png" {
					logo = "/logo.webp"
				}
				serverAddress, webSocketAddress := service.PublicSiteAddresses(c.Request)

				bootstrap := map[string]any{
					"home_page_content":        "",
					"home_page_content_loaded": true,
					"locale":                   locale,
					"setup":                    true,
					"status": map[string]any{
						"HeaderNavModules":         headerNavModules,
						"customer_service":         site.CustomerService,
						"logo":                     logo,
						"server_address":           serverAddress,
						"site_theme_customization": siteTheme,
						"system_name":              site.SystemName,
					},
				}
				bootstrapJSON, err := common.Marshal(bootstrap)
				if err == nil {
					pageHTML := applySiteThemeToHTML(string(template), siteTheme)
					pageHTML = strings.ReplaceAll(pageHTML, "__NEW_API_SYSTEM_NAME__", html.EscapeString(site.SystemName))
					pageHTML = strings.ReplaceAll(pageHTML, "__NEW_API_LOGO__", html.EscapeString(logo))
					pageHTML = strings.NewReplacer(
						"__NEW_API_SERVER_ADDRESS__", html.EscapeString(serverAddress),
						"__NEW_API_WEBSOCKET_ADDRESS__", html.EscapeString(webSocketAddress),
					).Replace(pageHTML)
					pageHTML = strings.Replace(pageHTML, "<title>"+common.DefaultSystemName+"</title>", "<title>"+html.EscapeString(site.SystemName)+"</title>", 1)
					pageHTML = strings.Replace(pageHTML, `<meta name="title" content="`+common.DefaultSystemName+`" />`, `<meta name="title" content="`+html.EscapeString(site.SystemName)+`" />`, 1)
					pageHTML = strings.Replace(pageHTML, webBootstrapMarker, "<script>window.__NEW_API_PUBLIC_BOOTSTRAP__="+string(bootstrapJSON)+"</script>", 1)

					c.Header("Vary", "Cookie, Accept-Language")
					serveWebHTML(c, pageHTML)
					return
				}
			}
		}

		serveWebIndex(c, assets.IndexPage, site)
	})
}

func selectPublicPageLocale(c *gin.Context) string {
	if cookieValue, err := c.Cookie("i18next"); err == nil {
		if decoded, decodeErr := url.QueryUnescape(cookieValue); decodeErr == nil {
			cookieValue = decoded
		}
		if locale := normalizePublicPageLocale(cookieValue); locale != "" {
			return locale
		}
	}

	_, index := language.MatchStrings(publicPageLanguageMatcher, c.GetHeader("Accept-Language"))
	if index >= 0 && index < len(publicPageLocales) {
		return publicPageLocales[index]
	}
	return "en"
}

func normalizePublicPageLocale(value string) string {
	normalized := strings.ToLower(strings.ReplaceAll(strings.TrimSpace(value), "_", "-"))
	switch {
	case normalized == "zh-tw", normalized == "zhtw", normalized == "zh-hk", normalized == "zh-mo", strings.HasPrefix(normalized, "zh-hant"):
		return "zhTW"
	case normalized == "zh", normalized == "zh-cn", normalized == "zhcn", strings.HasPrefix(normalized, "zh-hans"):
		return "zhCN"
	case strings.HasPrefix(normalized, "en"):
		return "en"
	case strings.HasPrefix(normalized, "fr"):
		return "fr"
	case strings.HasPrefix(normalized, "ja"):
		return "ja"
	case strings.HasPrefix(normalized, "ru"):
		return "ru"
	case strings.HasPrefix(normalized, "vi"):
		return "vi"
	default:
		return ""
	}
}
