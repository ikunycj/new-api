package router

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"testing/fstest"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/setting/system_setting"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestWebRouterStaticFallbackContract(t *testing.T) {
	gin.SetMode(gin.TestMode)
	indexPage := []byte(`<!doctype html><html lang="en"><head><!--new-api-bootstrap--></head><body><div id="root"></div></body></html>`)
	buildFS := fstest.MapFS{
		"web/default/dist/index.html": {Data: indexPage},
		"web/default/dist/static/js/app.0123abcdef.js": {
			Data: []byte("console.log('ok')"),
		},
	}
	router := gin.New()
	SetWebRouter(router, WebAssets{
		BuildFS:   buildFS,
		IndexPage: indexPage,
	})

	t.Run("serves an existing hashed asset", func(t *testing.T) {
		request := httptest.NewRequest(http.MethodGet, "/static/js/app.0123abcdef.js", nil)
		recorder := httptest.NewRecorder()
		router.ServeHTTP(recorder, request)

		require.Equal(t, http.StatusOK, recorder.Code)
		assert.Equal(t, "console.log('ok')", recorder.Body.String())
		assert.Equal(t, "public, max-age=31536000, immutable", recorder.Header().Get("Cache-Control"))
	})

	t.Run("returns a real 404 for a missing hashed asset", func(t *testing.T) {
		request := httptest.NewRequest(http.MethodGet, "/static/js/missing.0123abcdef.js", nil)
		recorder := httptest.NewRecorder()
		router.ServeHTTP(recorder, request)

		require.Equal(t, http.StatusNotFound, recorder.Code)
		assert.NotContains(t, recorder.Header().Get("Content-Type"), "text/html")
		assert.NotEqual(t, string(indexPage), recorder.Body.String())
	})

	t.Run("keeps SPA fallback for application routes", func(t *testing.T) {
		request := httptest.NewRequest(http.MethodGet, "/dashboard/example", nil)
		recorder := httptest.NewRecorder()
		router.ServeHTTP(recorder, request)

		require.Equal(t, http.StatusOK, recorder.Code)
		assert.Contains(t, recorder.Body.String(), `<div id="root"></div>`)
		assert.Contains(t, recorder.Body.String(), `<html dir="ltr" data-theme-mode="system" lang="en">`)
		assert.Contains(t, recorder.Body.String(), `data-theme-font="sans" data-theme-content-layout="full" data-theme-preset="ikun-love"`)
		assert.Contains(t, recorder.Body.String(), `window.__NEW_API_SITE_THEME__={"preset":"ikun-love","font":"default","radius":"default","scale":"default","contentLayout":"full","mode":"system","sidebar":"inset","layout":"default","direction":"ltr"}`)
		assert.Equal(t, "no-cache, must-revalidate", recorder.Header().Get("Cache-Control"))
	})

	t.Run("redirects direct index requests to the themed route", func(t *testing.T) {
		request := httptest.NewRequest(http.MethodGet, "/index.html", nil)
		recorder := httptest.NewRecorder()
		router.ServeHTTP(recorder, request)

		require.Equal(t, http.StatusMovedPermanently, recorder.Code)
		assert.Equal(t, "./", recorder.Header().Get("Location"))
	})
}

func TestWebRouterPublicSSRContract(t *testing.T) {
	gin.SetMode(gin.TestMode)
	originalSetup := constant.Setup
	originalSystemName := common.SystemName
	originalLogo := common.Logo
	originalServerAddress := system_setting.ServerAddress
	common.OptionMapRWMutex.Lock()
	originalOptionMap := common.OptionMap
	common.OptionMap = map[string]string{
		"HeaderNavModules": `{"docs":{"enabled":true}}`,
		"HomePageContent":  "",
		"CustomerService":  "Contact us <support@example.com>\nLine 2",
	}
	common.OptionMapRWMutex.Unlock()
	t.Cleanup(func() {
		constant.Setup = originalSetup
		common.SystemName = originalSystemName
		common.Logo = originalLogo
		system_setting.ServerAddress = originalServerAddress
		common.OptionMapRWMutex.Lock()
		common.OptionMap = originalOptionMap
		common.OptionMapRWMutex.Unlock()
	})

	constant.Setup = true
	common.SystemName = `Test </script><b> Gateway`
	common.Logo = `https://cdn.example/logo.png?x=1&y=2`
	system_setting.ServerAddress = "https://api.example.com/"

	page := func(locale, body string) []byte {
		return []byte(`<!doctype html><html lang="` + locale + `"><head><title>IKUN LOVE</title><meta name="title" content="IKUN LOVE" /><!--new-api-bootstrap--></head><body>` + body + ` __NEW_API_SYSTEM_NAME__ __NEW_API_LOGO__ __NEW_API_SERVER_ADDRESS__</body></html>`)
	}
	buildFS := fstest.MapFS{
		"web/default/dist/prerender/en/home.html": {
			Data: page("en", "english-home"),
		},
		"web/default/dist/prerender/zhCN/home.html": {
			Data: page("zhCN", "chinese-home"),
		},
	}
	indexPage := []byte(`<!doctype html><head><!--new-api-bootstrap--></head><body><div id="root"></div></body>`)
	engine := gin.New()
	SetWebRouter(engine, WebAssets{
		BuildFS:   buildFS,
		IndexPage: indexPage,
	})

	t.Run("selects locale and safely injects public bootstrap", func(t *testing.T) {
		request := httptest.NewRequest(http.MethodGet, "/", nil)
		request.Header.Set("Accept-Language", "zh-CN,zh;q=0.9,en;q=0.8")
		recorder := httptest.NewRecorder()
		engine.ServeHTTP(recorder, request)

		require.Equal(t, http.StatusOK, recorder.Code)
		body := recorder.Body.String()
		assert.Contains(t, body, "chinese-home")
		assert.Contains(t, body, `<title>Test &lt;/script&gt;&lt;b&gt; Gateway</title>`)
		assert.Contains(t, body, `<meta name="title" content="Test &lt;/script&gt;&lt;b&gt; Gateway" />`)
		assert.Contains(t, body, `"home_page_content_loaded":true`)
		assert.Contains(t, body, `"locale":"zhCN"`)
		assert.Contains(t, body, `<html dir="ltr" data-theme-mode="system" lang="zhCN">`)
		assert.Contains(t, body, `<body data-theme-font="sans" data-theme-content-layout="full" data-theme-preset="ikun-love">`)
		assert.Contains(t, body, `"site_theme_customization":{"preset":"ikun-love","font":"default","radius":"default","scale":"default","contentLayout":"full","mode":"system","sidebar":"inset","layout":"default","direction":"ltr"}`)
		assert.Contains(t, body, `"customer_service":"Contact us \u003csupport@example.com\u003e\nLine 2"`)
		assert.Contains(t, body, `Test \u003c/script\u003e\u003cb\u003e Gateway`)
		assert.NotContains(t, body, `window.__NEW_API_PUBLIC_BOOTSTRAP__={"home_page_content":"","home_page_content_loaded":true,"locale":"zhCN","setup":true,"status":{"HeaderNavModules":"{\"docs\":{\"enabled\":true}}","logo":"https://cdn.example/logo.png?x=1\u0026y=2","server_address":"https://api.example.com","system_name":"Test </script>`)
		assert.Equal(t, "no-cache, must-revalidate", recorder.Header().Get("Cache-Control"))
		assert.Equal(t, "Cookie, Accept-Language", recorder.Header().Get("Vary"))
	})

	t.Run("language cookie overrides request header", func(t *testing.T) {
		request := httptest.NewRequest(http.MethodGet, "/", nil)
		request.AddCookie(&http.Cookie{Name: "i18next", Value: "en"})
		request.Header.Set("Accept-Language", "zh-CN")
		recorder := httptest.NewRecorder()
		engine.ServeHTTP(recorder, request)

		require.Equal(t, http.StatusOK, recorder.Code)
		assert.Contains(t, recorder.Body.String(), "english-home")
	})

	t.Run("declares the primary domain only on IKUN homepages", func(t *testing.T) {
		const canonicalTag = `<link rel="canonical" href="https://ikun.love/">`
		for _, test := range []struct {
			url           string
			wantCanonical bool
		}{
			{"https://ikun.love/", true},
			{"https://api.ikun.love/?ref=search", true},
			{"https://www.ikun.love/", true},
			{"https://ikun.love/dashboard/example", false},
			{"https://example.com/", false},
		} {
			t.Run(test.url, func(t *testing.T) {
				request := httptest.NewRequest(http.MethodGet, test.url, nil)
				recorder := httptest.NewRecorder()
				engine.ServeHTTP(recorder, request)

				require.Equal(t, http.StatusOK, recorder.Code)
				if test.wantCanonical {
					assert.Contains(t, recorder.Body.String(), canonicalTag+"\n</head>")
				} else {
					assert.NotContains(t, recorder.Body.String(), `rel="canonical"`)
				}
			})
		}
	})

	t.Run("keeps custom homepage on the SPA path", func(t *testing.T) {
		common.OptionMapRWMutex.Lock()
		common.OptionMap["HomePageContent"] = "https://example.com/custom-home"
		common.OptionMapRWMutex.Unlock()
		t.Cleanup(func() {
			common.OptionMapRWMutex.Lock()
			common.OptionMap["HomePageContent"] = ""
			common.OptionMapRWMutex.Unlock()
		})

		request := httptest.NewRequest(http.MethodGet, "https://api.ikun.love/", nil)
		recorder := httptest.NewRecorder()
		engine.ServeHTTP(recorder, request)

		require.Equal(t, http.StatusOK, recorder.Code)
		assert.Contains(t, recorder.Body.String(), `<div id="root"></div>`)
		assert.Contains(t, recorder.Body.String(), `<link rel="canonical" href="https://ikun.love/">`+"\n</head>")
		assert.NotContains(t, recorder.Body.String(), `window.__NEW_API_PUBLIC_BOOTSTRAP__=`)
		assert.Contains(t, recorder.Body.String(), `window.__NEW_API_SITE_THEME__=`)
	})

	t.Run("redirects public pages while setup is incomplete", func(t *testing.T) {
		constant.Setup = false
		t.Cleanup(func() { constant.Setup = true })

		request := httptest.NewRequest(http.MethodGet, "/docs", nil)
		recorder := httptest.NewRecorder()
		engine.ServeHTTP(recorder, request)

		require.Equal(t, http.StatusTemporaryRedirect, recorder.Code)
		assert.Equal(t, "/setup", recorder.Header().Get("Location"))
	})
}

func TestWebSiteThemeAppliesConfiguredAppearanceBeforeScriptsRun(t *testing.T) {
	theme, err := system_setting.ParseSiteThemeCustomization(`{"preset":"anthropic","radius":"none","scale":"lg","contentLayout":"centered","mode":"dark","direction":"rtl"}`)
	require.NoError(t, err)
	page := applySiteThemeToHTML(`<!doctype html><html lang="fr"><body><main>Welcome</main></body></html>`, theme)
	assert.Contains(t, page, `<html dir="rtl" data-theme-mode="dark" class="dark" lang="fr">`)
	assert.Contains(t, page, `<body data-theme-font="serif" data-theme-content-layout="centered" data-theme-preset="anthropic" data-theme-radius="none" data-theme-scale="lg">`)
}

func TestWebCustomPaletteAppliesForActivePresetOnly(t *testing.T) {
	const light = `{"primary":"#172839","secondary":"#aaaabb","background":"#ffffff","foreground":"#000000","border":"#aabbcc","success":"#123456","warning":"#456789","destructive":"#990000","info":"#00aaaa"}`
	const dark = `{"primary":"#ABCDEF","secondary":"#bbbbbb","background":"#000000","foreground":"#ffffff","border":"#334455","success":"#123456","warning":"#456789","destructive":"#dd0000","info":"#00bbbb"}`
	theme, err := system_setting.ParseSiteThemeCustomization(`{"preset":"custom","customColors":{"light":` + light + `,"dark":` + dark + `}}`)
	require.NoError(t, err)
	const doc = `<!doctype html><html><body></body></html>`
	page := applySiteThemeToHTML(doc, theme)
	assert.Contains(t, page, `data-theme-preset="custom"`)
	assert.Contains(t, page, "--custom-light-primary:#172839;")
	assert.Contains(t, page, "--custom-dark-primary:#ABCDEF;")
	assert.Contains(t, page, "--custom-dark-info:#00bbbb;")
	theme.Preset = "ikun-love"
	assert.NotContains(t, applySiteThemeToHTML(doc, theme), "--custom-")
}
