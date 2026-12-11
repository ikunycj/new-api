package system_setting

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/QuantumNous/new-api/common"
)

const SiteThemeCustomizationOptionKey = "SiteThemeCustomization"

type SiteThemeCustomization struct {
	Preset        string                 `json:"preset"`
	Font          string                 `json:"font"`
	Radius        string                 `json:"radius"`
	Scale         string                 `json:"scale"`
	ContentLayout string                 `json:"contentLayout"`
	Mode          string                 `json:"mode"`
	Sidebar       string                 `json:"sidebar"`
	Layout        string                 `json:"layout"`
	Direction     string                 `json:"direction"`
	CustomColors  *SiteThemeCustomColors `json:"customColors,omitempty"`
}

type SiteThemeCustomColors struct {
	Light SiteThemePalette `json:"light"`
	Dark  SiteThemePalette `json:"dark"`
}

type SiteThemePalette struct {
	Primary     string `json:"primary"`
	Secondary   string `json:"secondary"`
	Background  string `json:"background"`
	Foreground  string `json:"foreground"`
	Border      string `json:"border"`
	Success     string `json:"success"`
	Warning     string `json:"warning"`
	Destructive string `json:"destructive"`
	Info        string `json:"info"`
}

type paletteField struct {
	name  string
	value *string
}

func (p *SiteThemePalette) fields() []paletteField {
	return []paletteField{
		{"primary", &p.Primary}, {"secondary", &p.Secondary},
		{"background", &p.Background}, {"foreground", &p.Foreground}, {"border", &p.Border},
		{"success", &p.Success}, {"warning", &p.Warning}, {"destructive", &p.Destructive}, {"info", &p.Info},
	}
}

var themeHexColor = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)

func parseSiteThemePalette(mode string, value any) (SiteThemePalette, error) {
	var palette SiteThemePalette
	fields := palette.fields()
	values, ok := value.(map[string]any)
	if !ok || len(values) != len(fields) {
		return SiteThemePalette{}, fmt.Errorf("自定义配色 %s 必须包含全部指定颜色", mode)
	}
	for _, field := range fields {
		color, ok := values[field.name].(string)
		if !ok || !themeHexColor.MatchString(color) {
			return SiteThemePalette{}, fmt.Errorf("自定义配色 %s.%s 必须为 #RRGGBB 颜色", mode, field.name)
		}
		*field.value = color
	}
	return palette, nil
}

// CSSVariables supplies both palettes to the page before the client resolves light or dark mode.
func (colors *SiteThemeCustomColors) CSSVariables() string {
	var css strings.Builder
	for _, mode := range []struct {
		name    string
		palette *SiteThemePalette
	}{{"light", &colors.Light}, {"dark", &colors.Dark}} {
		for _, field := range mode.palette.fields() {
			fmt.Fprintf(&css, "--custom-%s-%s:%s;", mode.name, field.name, *field.value)
		}
	}
	return css.String()
}

func DefaultSiteThemeCustomization() SiteThemeCustomization {
	return SiteThemeCustomization{
		Preset:        "ikun-love",
		Font:          "default",
		Radius:        "default",
		Scale:         "default",
		ContentLayout: "full",
		Mode:          "system",
		Sidebar:       "inset",
		Layout:        "default",
		Direction:     "ltr",
	}
}

func ParseSiteThemeCustomization(raw string) (SiteThemeCustomization, error) {
	var fields map[string]any
	if err := common.UnmarshalJsonStr(raw, &fields); err != nil || fields == nil {
		return SiteThemeCustomization{}, errors.New("站点主题必须为 JSON 对象")
	}

	theme := DefaultSiteThemeCustomization()
	for name, value := range fields {
		var field *string
		var allowed []string
		switch name {
		case "preset":
			field, allowed = &theme.Preset, []string{
				"default", "anthropic", "simple-large", "underground", "rose-garden", "lake-view",
				"sunset-glow", "forest-whisper", "ocean-breeze", "lavender-dream", "ikun-love", "custom",
			}
		case "customColors":
			modes, ok := value.(map[string]any)
			if !ok || len(modes) != 2 {
				return SiteThemeCustomization{}, errors.New("自定义配色必须包含 light 和 dark 两套颜色")
			}
			light, err := parseSiteThemePalette("light", modes["light"])
			if err != nil {
				return SiteThemeCustomization{}, err
			}
			dark, err := parseSiteThemePalette("dark", modes["dark"])
			if err != nil {
				return SiteThemeCustomization{}, err
			}
			theme.CustomColors = &SiteThemeCustomColors{Light: light, Dark: dark}
			continue
		case "font":
			field, allowed = &theme.Font, []string{"default", "sans", "serif"}
		case "radius":
			field, allowed = &theme.Radius, []string{"default", "none", "sm", "md", "lg", "xl"}
		case "scale":
			field, allowed = &theme.Scale, []string{"default", "sm", "lg", "xl"}
		case "contentLayout":
			field, allowed = &theme.ContentLayout, []string{"full", "centered"}
		case "mode":
			field, allowed = &theme.Mode, []string{"system", "light", "dark"}
		case "sidebar":
			field, allowed = &theme.Sidebar, []string{"inset", "floating", "sidebar"}
		case "layout":
			field, allowed = &theme.Layout, []string{"default", "icon", "offcanvas"}
		case "direction":
			field, allowed = &theme.Direction, []string{"ltr", "rtl"}
		default:
			return SiteThemeCustomization{}, fmt.Errorf("未知站点主题字段 %q", name)
		}
		option, ok := value.(string)
		if !ok || !slices.Contains(allowed, option) {
			return SiteThemeCustomization{}, fmt.Errorf("站点主题字段 %q 的值无效", name)
		}
		*field = option
	}
	if theme.Preset == "custom" && theme.CustomColors == nil {
		return SiteThemeCustomization{}, errors.New("自定义配色方案缺少 customColors")
	}
	return theme, nil
}

func (theme SiteThemeCustomization) ResolvedFont() string {
	if theme.Font != "default" {
		return theme.Font
	}
	if theme.Preset == "anthropic" {
		return "serif"
	}
	return "sans"
}
