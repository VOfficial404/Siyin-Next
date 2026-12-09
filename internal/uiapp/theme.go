package uiapp

import (
	"runtime"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// platformFontFamily returns a crisp native CJK UI font for the current OS.
func platformFontFamily() string {
	switch runtime.GOOS {
	case "windows":
		return "Microsoft YaHei UI"
	case "darwin":
		return "PingFang SC"
	default:
		return ""
	}
}

// ThemeMode selects automatic OS appearance tracking or an explicit override.
type ThemeMode int

const (
	ThemeAuto ThemeMode = iota
	ThemeLightMode
	ThemeDarkMode
)

// InkLightTheme renders a calm warm rice-paper neutral palette with restrained celadon accent.
func InkLightTheme() *ui.Theme {
	t := ui.LightTheme()
	t.Background = s.Hex("#F6F6F4")
	t.Surface = s.Hex("#FFFFFF")
	t.SurfaceHover = s.Hex("#F0F0EC")
	t.SurfacePressed = s.Hex("#E6E6E1")
	t.Border = s.Hex("#E6E6E2")
	t.BorderStrong = s.Hex("#D2D2CC")
	t.Text = s.Hex("#18191B")
	t.TextMuted = s.Hex("#6C7076")
	t.Accent = s.Hex("#387868")
	t.AccentHover = s.Hex("#2E6557")
	t.AccentPressed = s.Hex("#255347")
	t.AccentText = s.Hex("#FFFFFF")
	t.Success = s.Hex("#2B8A5B")
	t.Warning = s.Hex("#B8751F")
	t.Danger = s.Hex("#C4433E")
	t.Selection = s.RGBA(56, 120, 104, 0.18)
	t.Focus = s.RGBA(56, 120, 104, 0.45)
	t.Radius = 8
	t.Spacing = 4
	t.Font = platformFontFamily()
	return t
}

// InkDarkTheme renders a pure neutral graphite palette (Linear/native desktop craft) with restrained jade accent.
func InkDarkTheme() *ui.Theme {
	t := ui.DarkTheme()
	t.Background = s.Hex("#111214")
	t.Surface = s.Hex("#181A1D")
	t.SurfaceHover = s.Hex("#212428")
	t.SurfacePressed = s.Hex("#2A2E34")
	t.Border = s.Hex("#26292E")
	t.BorderStrong = s.Hex("#383D45")
	t.Text = s.Hex("#F2F3F5")
	t.TextMuted = s.Hex("#8E959E")
	t.Accent = s.Hex("#5AB29C")
	t.AccentHover = s.Hex("#6CC0AB")
	t.AccentPressed = s.Hex("#489B86")
	t.AccentText = s.Hex("#0D1412")
	t.Success = s.Hex("#4CC38A")
	t.Warning = s.Hex("#E5A94C")
	t.Danger = s.Hex("#E56660")
	t.Selection = s.RGBA(90, 178, 156, 0.24)
	t.Focus = s.RGBA(90, 178, 156, 0.48)
	t.Radius = 8
	t.Spacing = 4
	t.Font = platformFontFamily()
	return t
}

// applyThemeMode configures MyGo's native OS appearance tracking + Siyin palettes.
// setSource is mygo.Theme.SetSource in real apps and nil in headless unit tests.
func applyThemeMode(ctx *ui.Context, mode ThemeMode, setSource func(mygo.ThemeSource)) {
	light, dark := InkLightTheme(), InkDarkTheme()
	switch mode {
	case ThemeAuto:
		ctx.SetThemes(light, dark)
		if setSource != nil {
			setSource(mygo.ThemeSystem)
		}
	case ThemeLightMode:
		ctx.SetThemes(light, light)
		if setSource != nil {
			setSource(mygo.ThemeLight)
		}
	case ThemeDarkMode:
		ctx.SetThemes(dark, dark)
		if setSource != nil {
			setSource(mygo.ThemeDark)
		}
	}
}
