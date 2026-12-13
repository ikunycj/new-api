package system_setting

import (
	"strings"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestParseSiteThemeCustomization(t *testing.T) {
	for _, test := range []struct {
		name string
		raw  string
		want SiteThemeCustomization
	}{
		{
			name: "defaults",
			raw:  `{}`,
			want: DefaultSiteThemeCustomization(),
		},
		{
			name: "existing configuration uses defaults for new fields",
			raw:  `{"preset":"ikun-love","font":"sans","radius":"none","scale":"lg","contentLayout":"centered"}`,
			want: SiteThemeCustomization{
				Preset: "ikun-love", Font: "sans", Radius: "none", Scale: "lg", ContentLayout: "centered",
				Mode: "system", Sidebar: "inset", Layout: "default", Direction: "ltr",
			},
		},
		{
			name: "configured values",
			raw:  `{"preset":"anthropic","font":"serif","radius":"none","scale":"xl","contentLayout":"centered","mode":"dark","sidebar":"floating","layout":"offcanvas","direction":"rtl"}`,
			want: SiteThemeCustomization{
				Preset: "anthropic", Font: "serif", Radius: "none", Scale: "xl", ContentLayout: "centered",
				Mode: "dark", Sidebar: "floating", Layout: "offcanvas", Direction: "rtl",
			},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			got, err := ParseSiteThemeCustomization(test.raw)
			require.NoError(t, err)
			assert.Equal(t, test.want, got)
		})
	}

	for _, raw := range []string{
		``, `[]`, `null`, `true`, `{} {}`, `{"unknown":"default"}`, `{"font":null}`, `{"radius":12}`,
		`{"preset":"other"}`, `{"font":"mono"}`, `{"radius":"xs"}`, `{"scale":"md"}`, `{"contentLayout":"wide"}`,
		`{"mode":"auto"}`, `{"sidebar":"fixed"}`, `{"layout":"none"}`, `{"direction":"right"}`,
	} {
		t.Run(raw, func(t *testing.T) {
			_, err := ParseSiteThemeCustomization(raw)
			require.Error(t, err)
		})
	}
}

func TestParseCustomThemeColors(t *testing.T) {
	const palette = `{"primary":"#A1b2C3","secondary":"#222222","background":"#fafafa","foreground":"#101010","border":"#dddddd","success":"#00aa00","warning":"#ffee00","destructive":"#ff0000","info":"#0000ff"}`
	raw := `{"preset":"custom","customColors":{"light":` + palette + `,"dark":` + strings.Replace(palette, "#A1b2C3", "#112233", 1) + `}}`
	theme, err := ParseSiteThemeCustomization(raw)
	require.NoError(t, err)
	require.NotNil(t, theme.CustomColors)
	assert.Equal(t, "#A1b2C3", theme.CustomColors.Light.Primary)
	assert.Equal(t, "#112233", theme.CustomColors.Dark.Primary)
	encoded, err := common.Marshal(theme)
	require.NoError(t, err)
	reloaded, err := ParseSiteThemeCustomization(string(encoded))
	require.NoError(t, err)
	assert.Equal(t, theme, reloaded)

	builtin, err := ParseSiteThemeCustomization(strings.Replace(raw, `"custom"`, `"default"`, 1))
	require.NoError(t, err)
	assert.Equal(t, theme.CustomColors, builtin.CustomColors)

	for name, invalid := range map[string]string{
		"no colors":            `{"preset":"custom"}`,
		"null colors":          `{"customColors":null}`,
		"missing dark palette": `{"customColors":{"light":` + palette + `}}`,
		"unknown mode":         strings.Replace(raw, `"dark"`, `"other"`, 1),
		"missing color":        strings.Replace(raw, `,"info":"#0000ff"`, "", 1),
		"unknown color":        strings.Replace(raw, `"primary"`, `"other"`, 1),
		"extra color":          strings.Replace(raw, `"info":`, `"other":"#ffffff","info":`, 1),
		"non-string":           strings.Replace(raw, `"#A1b2C3"`, `123`, 1),
		"short hex":            strings.Replace(raw, "#A1b2C3", "#fff", 1),
		"CSS declaration":      strings.Replace(raw, "#A1b2C3", "#ffffff;color:red", 1),
	} {
		t.Run(name, func(t *testing.T) {
			_, err := ParseSiteThemeCustomization(invalid)
			require.Error(t, err)
		})
	}
}
