package uiapp

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// InkLightTheme matches Siyin's signature warm rice-paper and jade-teal aesthetic.
func InkLightTheme() *ui.Theme {
	t := ui.LightTheme()
	t.Background = s.Hex("#F4F3EC")
	t.Surface = s.Hex("#FFFFFF")
	t.SurfaceHover = s.Hex("#EDF1EC")
	t.SurfacePressed = s.Hex("#E1E8E0")
	t.Border = s.Hex("#D8E0D6")
	t.Text = s.Hex("#212A27")
	t.TextMuted = s.Hex("#63746B")
	t.Accent = s.Hex("#46786B")
	t.AccentHover = s.Hex("#39655A")
	t.AccentPressed = s.Hex("#2F554B")
	t.AccentText = s.Hex("#FFFFFF")
	t.Success = s.Hex("#2F7D57")
	t.Warning = s.Hex("#B87324")
	t.Danger = s.Hex("#C2413B")
	t.Selection = s.RGBA(70, 120, 107, 0.22)
	t.Focus = s.RGBA(70, 120, 107, 0.55)
	t.Radius = 10
	t.Spacing = 4
	return t
}

// InkDarkTheme provides a low-glare slate ink theme for night sessions.
func InkDarkTheme() *ui.Theme {
	t := ui.DarkTheme()
	t.Background = s.Hex("#131817")
	t.Surface = s.Hex("#1C2422")
	t.SurfaceHover = s.Hex("#242E2B")
	t.SurfacePressed = s.Hex("#2C3834")
	t.Border = s.Hex("#2F3E39")
	t.Text = s.Hex("#E9EFEA")
	t.TextMuted = s.Hex("#91A39A")
	t.Accent = s.Hex("#62A896")
	t.AccentHover = s.Hex("#73B8A6")
	t.AccentPressed = s.Hex("#4F9281")
	t.AccentText = s.Hex("#0E1412")
	t.Success = s.Hex("#64C592")
	t.Warning = s.Hex("#E6A954")
	t.Danger = s.Hex("#E86A63")
	t.Selection = s.RGBA(98, 168, 150, 0.28)
	t.Focus = s.RGBA(98, 168, 150, 0.60)
	t.Radius = 10
	t.Spacing = 4
	return t
}
