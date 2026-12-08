package uiapp

import (
	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// ThemeMode selects automatic OS appearance tracking or an explicit override.
type ThemeMode int

const (
	ThemeAuto ThemeMode = iota
	ThemeLightMode
	ThemeDarkMode
)

// InkLightTheme renders Siyin's celadon mist & warm rice-paper daylight palette.
func InkLightTheme() *ui.Theme {
	t := ui.LightTheme()
	t.Background = s.Hex("#F1F4EE")
	t.Surface = s.Hex("#FFFFFF")
	t.SurfaceHover = s.Hex("#EAF0EA")
	t.SurfacePressed = s.Hex("#DCE6DE")
	t.Border = s.Hex("#D9E2D7")
	t.BorderStrong = s.Hex("#B8C8B8")
	t.Text = s.Hex("#1E2825")
	t.TextMuted = s.Hex("#62746B")
	t.Accent = s.Hex("#437A6C")
	t.AccentHover = s.Hex("#35665A")
	t.AccentPressed = s.Hex("#2A5349")
	t.AccentText = s.Hex("#FFFFFF")
	t.Success = s.Hex("#2D7F57")
	t.Warning = s.Hex("#B67222")
	t.Danger = s.Hex("#C2423C")
	t.Selection = s.RGBA(67, 122, 108, 0.22)
	t.Focus = s.RGBA(67, 122, 108, 0.55)
	t.Radius = 11
	t.Spacing = 4
	return t
}

// InkDarkTheme renders Siyin's pine-smoke slate & luminous jade night palette.
func InkDarkTheme() *ui.Theme {
	t := ui.DarkTheme()
	t.Background = s.Hex("#111716")
	t.Surface = s.Hex("#18211F")
	t.SurfaceHover = s.Hex("#202C29")
	t.SurfacePressed = s.Hex("#273632")
	t.Border = s.Hex("#2A3834")
	t.BorderStrong = s.Hex("#3C504A")
	t.Text = s.Hex("#EAF0EC")
	t.TextMuted = s.Hex("#8FA399")
	t.Accent = s.Hex("#63B09B")
	t.AccentHover = s.Hex("#76C0AC")
	t.AccentPressed = s.Hex("#4F9884")
	t.AccentText = s.Hex("#0D1513")
	t.Success = s.Hex("#5FC490")
	t.Warning = s.Hex("#E7AA52")
	t.Danger = s.Hex("#E96D66")
	t.Selection = s.RGBA(99, 176, 155, 0.28)
	t.Focus = s.RGBA(99, 176, 155, 0.55)
	t.Radius = 11
	t.Spacing = 4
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
